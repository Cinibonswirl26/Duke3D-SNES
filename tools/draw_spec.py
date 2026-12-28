# SPDX-License-Identifier: GPL-2.0-or-later
"""Reference version of engine/gsu/draw.gsu and sprites.gsu.

It repeats the GSU's 16-bit arithmetic exactly, so both must produce the same
bytes. It also counts the work done, for the speed report. The list format is
described in engine/include/draw.inc.
"""
import collections

import numpy as np

import tables


def s16(v):
    v &= 0xFFFF
    return v - 0x10000 if v & 0x8000 else v


def hi(a, b):
    """FMULT: the top 16 bits of a signed 16 x 16 product."""
    return (s16(a) * s16(b)) >> 16


class Picture:
    def __init__(self, view, rom):
        """rom: function (bank, address) -> 64 KB numpy bank and offset base."""
        self.view, self.rom = view, rom
        self.recip = tables.recip().astype(int)
        self.gradient = tables.gradient(view).reshape(-1, 256)

    def clear(self, horizon):
        v = self.view
        self.px = np.zeros((v.h + 1, v.w), np.uint8)     # row 0 is unused: rows are stored plus 1
        self.painted = np.zeros((v.h + 1, v.w), np.uint8)
        self.top, self.bottom = [1] * v.w, [v.h + 1] * v.w
        self.horizon = horizon + 1
        self.count = collections.Counter()
        self.kinds = collections.Counter()      # wall columns by (near, texture repeats)

    def is_open(self, x0, x1):
        return any(self.top[x] < self.bottom[x] for x in range(x0, x1))

    # -- one piece -----------------------------------------------------------
    def wall_piece(self, w):
        x0, n = w[1] & 255, w[1] >> 8
        s, ds = w[3] << 16 | w[2], w[9] << 16 | w[4]
        ceiling, open_top, open_bottom, floor = w[5:9]
        cols = []
        self.count["pieces"] += 1
        self.count["piece_columns"] += n
        for x in range(x0, x0 + n):
            sh, t, b = s >> 16 & 0xFFFF, self.top[x], self.bottom[x]
            s = (s + ds) & 0xFFFFFFFF
            if t >= b:
                cols.append(None)
                self.count["closed_columns"] += 1
                continue

            def edge(h, low):
                return min(max(s16(self.horizon - hi(h, sh)), low), b)
            r0 = edge(ceiling, t)
            r1 = edge(open_top, r0)
            if open_top == floor:
                r2 = r3 = r1
            else:
                r2 = edge(open_bottom, r1)
                r3 = edge(floor, r2)
            self.top[x], self.bottom[x] = r1, r2
            cols.append((sh, (t, r0), (r0, r1), (r2, r3), (r3, b)))
        if w[10]:
            self.span(x0, cols, 1, w[10])
        if w[11]:
            self.span(x0, cols, 4, w[11])
        if not w[12]:
            return 13
        uz, duz = w[14] << 16 | w[13], w[16] << 16 | w[15]
        at = 17
        for part in (2, 3):
            if not w[at]:
                at += 1
                continue
            self.wall(x0, cols, part, uz, duz, *w[at:at + 3])
            at += 3
        return at

    def span(self, x0, cols, part, word):
        colour, page = word & 255, (word >> 8) - (tables.GRADIENT >> 8)
        for i, c in enumerate(cols):
            self.count["span_columns"] += 1
            if c is None or c[part][0] == c[part][1]:
                continue
            a, b = c[part]
            k = 128 - self.horizon
            self.px[a:b, x0 + i] = self.gradient[page ^ (i & 1)][a + k:b + k] - np.uint8(colour)
            self.painted[a:b, x0 + i] += 1
            self.count["span_pixels"] += b - a

    def wall(self, x0, cols, part, uz, duz, tex, light_u, v_hor):
        bank, base = self.rom(tex & 0x7F), tex & 0xF000
        light = light_u >> 10
        v_eye = v_hor >> 2
        for i, c in enumerate(cols):
            u16 = uz >> 16 & 0xFFFF
            uz = (uz + duz) & 0xFFFFFFFF
            self.count["wall_columns_seen"] += 1
            if c is None or c[part][0] == c[part][1]:
                continue
            s, (a, b) = c[0], c[part]
            if s >> 8 >= 15:
                r = int(self.recip[s >> 3])
                u, step = hi(r, u16), (r >> 5) + 1
            else:
                r = int(self.recip[s])
                u, step = hi(r, u16) << 3, (r >> 2) + 1
            col = ((u + light_u) << 2) & 0x0FC0
            page = (col | tex) & 0xFF00
            twice = 2 * (a - self.horizon) + 1
            v = (((twice * step & 0xFFFF) >> 1) + v_eye) & 0x3FFF
            offset = (col & 0xFF) << 8
            until = (hi(0x3FFF - v, s) >> 4) + 1
            shade = min(8, light + (step >> self.view.shade_shift))
            n, y, at = b - a, a, v + offset
            repeat, runs = (s >> 6) + 1, 0
            self.count["wall_columns"] += 1
            self.count["wall_pixels"] += n
            while n > 0:
                m = min(until, n)
                low = ((at + step * np.arange(m)) & 0xFFFF) >> 8
                self.px[y:y + m, x0 + i] = bank[(page | low) & 0x7FFF] - np.uint8(shade)
                y, n, at, until, runs = y + m, n - m, at + step * m - 0x4000, repeat, runs + 1
            self.count["wall_repeats"] += runs - 1
            self.kinds[s >> 8 >= 15, runs - 1] += 1
            self.painted[a:b, x0 + i] += 1

    # -- sprites ---------------------------------------------------------------
    def save_window(self, w):
        x0, n = w[1] & 255, w[1] >> 8
        self.count["sprites"] += 1
        return w, self.top[x0:x0 + n], self.bottom[x0:x0 + n]

    def sprite(self, w, tops, bottoms):
        x0 = w[1] & 255
        top, bottom = (s16(self.horizon - hi(h, w[4])) for h in w[2:4])
        step, u, du, tex, shade = w[5:10]
        bank = self.rom(tex & 0x7F)
        for i, (a, b) in enumerate(zip(tops, bottoms)):
            a, b = max(a, top), min(b, bottom)
            col, u = (u >> 8) << 6, (u + du) & 0xFFFF
            self.count["sprite_columns"] += 1
            if a >= b:
                continue
            v = ((2 * (a - top) + 1) * step & 0xFFFF) >> 1
            at = (v + ((col & 0xFF) << 8) + step * np.arange(b - a)) & 0xFFFF
            texel = bank[(col | tex) & 0x7F00 | at >> 8]
            seen = texel >= (shade & 0xFF)
            out = self.px[a:b, x0 + i]
            out[seen] = (texel - np.uint8(shade))[seen]
            self.count["sprite_pixels"] += b - a

    # -- a whole list ------------------------------------------------------------
    def draw(self, horizon, words):
        self.clear(horizon)
        at, sprites = 0, []
        while words[at]:
            if words[at] & 0x8000:
                sprites.append(self.save_window(words[at:at + 10]))
                at += 10
            else:
                at += self.wall_piece(words[at:])
        for sprite in reversed(sprites):
            self.sprite(*sprite)
        return self.px[1:]
