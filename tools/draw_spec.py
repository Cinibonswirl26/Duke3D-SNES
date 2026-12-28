# SPDX-License-Identifier: GPL-2.0-or-later
"""Reference version of engine/gsu/draw.gsu and sprites.gsu.

It repeats the GSU's 16-bit arithmetic exactly, so both must produce the same
bytes. It also counts the work done, for the speed report. A draw list is a list
of tuples here: the name of a command, then its words as described in
engine/include/draw.inc.
"""
import collections

import numpy as np

import tables

# The words after the name. In the packed list the name is the address of do_<name>.
COMMANDS = dict(wall=9, plain=5, bare=1, solid=2, top=2, bottom=2, top_lines=8, bottom_lines=8, close=0,
                ceiling=1, floor=1, upper=5, lower=5, sprite=9, end=0)
LIST_BYTES = 8192


def pack(commands, address):
    """The words of a draw list. address: name of a command -> address of its routine."""
    out = []
    for name, *words in [*commands, ("end",)]:
        if len(words) != COMMANDS[name]:
            raise ValueError(f"{name} takes {COMMANDS[name]} words, not {len(words)}")
        out += [address[name], *words]
    if 2 * len(out) > LIST_BYTES:
        raise ValueError(f"the draw list has {2 * len(out)} bytes, over the limit of {LIST_BYTES}")
    return out


def unpack(words, address):
    names, out, at = {a: n for n, a in address.items()}, [], 0
    while names[words[at]] != "end":
        name = names[words[at]]
        out.append((name, *words[at + 1:at + 1 + COMMANDS[name]]))
        at += 1 + COMMANDS[name]
    return out


def s16(v):
    v &= 0xFFFF
    return v - 0x10000 if v & 0x8000 else v


def hi(a, b):
    """FMULT: the top 16 bits of a signed 16 x 16 product."""
    return (s16(a) * s16(b)) >> 16


def join(low, high):
    return high << 16 | low


def run32(start, step, n):
    """The high words of a 16.16 number that is stepped n - 1 times."""
    return [(start + i * step) >> 16 & 0xFFFF for i in range(n)]


class Picture:
    def __init__(self, view, rom):
        """rom: function (bank) -> 32 KB numpy bank."""
        self.view, self.rom = view, rom
        self.recip = tables.recip().astype(int)
        self.gradient = tables.gradient(view).reshape(-1, 256)

    def clear(self, horizon):
        v = self.view
        self.px = np.zeros((v.h + 1, v.w), np.uint8)     # row 0 is unused: rows are stored plus 1
        self.painted = np.zeros((v.h + 1, v.w), np.uint8)   # how often walls and floors drew each pixel
        self.sprited = np.zeros((v.h + 1, v.w), bool)
        self.top, self.bottom = [1] * v.w, [v.h + 1] * v.w
        self.horizon = horizon + 1
        self.count = collections.Counter()
        self.kinds = collections.Counter()      # wall columns by (near, texture repeats)
        self.saved = []

    def is_open(self, x0, x1):
        return any(self.top[x] < self.bottom[x] for x in range(x0, x1))

    def run(self, command):
        name, *words = command
        self.count[name] += 1
        getattr(self, "do_" + name)(*words)

    # -- a piece -----------------------------------------------------------------
    def do_bare(self, columns):
        self.x0, self.n = columns & 255, columns >> 8
        self.rows = {}                          # part -> (from, to) of each column
        self.count["pieces"] += 1

    def do_plain(self, columns, s_low, s_high, ds_low, ds_high):
        self.do_bare(columns)
        self.s = run32(join(s_low, s_high), join(ds_low, ds_high), self.n)
        self.count["s_columns"] += self.n

    def do_wall(self, columns, s_low, s_high, ds_low, ds_high, u_low, u_high, du_low, du_high):
        self.do_plain(columns, s_low, s_high, ds_low, ds_high)
        self.u = run32(join(u_low, u_high), join(du_low, du_high), self.n)

    def cut(self, first, second, parts):
        """Cut the open window of every column at two rows."""
        out = []
        for x, r0, r1 in zip(range(self.x0, self.x0 + self.n), first, second):
            low, high = self.top[x], self.bottom[x]
            r0 = min(max(s16(r0), low), high)
            r1 = min(max(s16(r1), r0), high)
            out.append(((low, r0), (r0, r1), (r1, high)))
            window = out[-1][parts.index("open")] if "open" in parts else (0, 0)
            self.top[x], self.bottom[x] = window
        for part, rows in zip(parts, zip(*out)):
            if part != "open":
                self.rows[part] = rows

    def flat_edges(self, first, second, *parts):
        self.count["flat_columns"] += self.n
        self.cut(*([self.horizon - hi(h, s) for s in self.s] for h in (first, second)), parts)

    def do_solid(self, ceiling, floor):
        self.flat_edges(ceiling, floor, "ceiling", "upper", "floor")

    def do_top(self, ceiling, opening):
        self.flat_edges(ceiling, opening, "ceiling", "upper", "open")

    def do_bottom(self, opening, floor):
        self.flat_edges(opening, floor, "open", "lower", "floor")

    def line_edges(self, w, *parts):
        self.count["line_columns"] += self.n
        self.cut(*(run32(join(*w[i:i + 2]), join(*w[i + 2:i + 4]), self.n) for i in (0, 4)), parts)

    def do_top_lines(self, *w):
        self.line_edges(w, "ceiling", "upper", "open")

    def do_bottom_lines(self, *w):
        self.line_edges(w, "open", "lower", "floor")

    def do_close(self):
        columns = range(self.x0, self.x0 + self.n)
        self.rows["floor"] = [(self.top[x], self.bottom[x]) for x in columns]
        for x in columns:
            self.top[x] = self.bottom[x] = 0

    def do_ceiling(self, word):
        self.span(self.rows["ceiling"], word)

    def do_floor(self, word):
        self.span(self.rows["floor"], word)

    def span(self, rows, word):
        colour, page = word & 255, (word >> 8) - (tables.GRADIENT >> 8)
        k = 128 - self.horizon
        for i, (a, b) in enumerate(rows):
            self.count["span_columns"] += 1
            self.px[a:b, self.x0 + i] = self.gradient[page ^ (i & 1)][a + k:b + k] - np.uint8(colour)
            self.painted[a:b, self.x0 + i] += 1
            self.count["span_pixels"] += b - a

    def do_upper(self, *words):
        self.texture(self.rows["upper"], *words)

    def do_lower(self, *words):
        self.texture(self.rows["lower"], *words)

    def texture(self, rows, light_u, v_horizon, scale, per_texel, tex):
        bank = self.rom(tex & 0x7F)
        for i, (a, b) in enumerate(rows):
            self.count["wall_columns_seen"] += 1
            if a == b:
                continue
            s, u, near = self.s[i], self.u[i], self.s[i] >> 8 >= 15
            if near:
                r = int(self.recip[s >> 3])
                u, r = (hi(r, u) & 0xFFFF) >> 3, r >> 3
            else:
                r = int(self.recip[s])
                u = hi(r, u)
            col = (u + light_u & 63) << 6
            page = (col | tex) & 0xFF00
            step = hi(r, scale) + 1
            twice = 2 * (a - (v_horizon & 0xFF)) + 1
            v = (((twice * step & 0xFFFF) >> 1) + (v_horizon >> 2)) & 0x3FFF
            offset = (col & 0xFF) << 8
            shade = min(8, (r + light_u & 0xFFFF) >> self.view.light_shift)
            repeat = hi(s, per_texel)
            until = hi(0x3FFF - v, repeat) + 1
            n, y, at, runs = b - a, a, v + offset, 0
            self.count["wall_columns"] += 1
            self.count["wall_pixels"] += n
            while n > 0:
                m = min(until, n)
                low = ((at + step * np.arange(m)) & 0xFFFF) >> 8
                self.px[y:y + m, self.x0 + i] = bank[(page | low) & 0x7FFF] - np.uint8(shade)
                y, n, at, until, runs = y + m, n - m, at + step * m - 0x4000, (repeat >> 2) + 1, runs + 1
            self.count["wall_repeats"] += runs - 1
            self.kinds[near, runs - 1] += 1
            self.painted[a:b, self.x0 + i] += 1

    # -- sprites ---------------------------------------------------------------
    def do_sprite(self, *w):
        x0, n = w[0] & 255, w[0] >> 8
        self.saved.append((w, self.top[x0:x0 + n], self.bottom[x0:x0 + n]))

    def draw_sprites(self):
        for sprite in reversed(self.saved):
            self.sprite(*sprite)

    def sprite(self, w, tops, bottoms):
        x0 = w[0] & 255
        top, bottom = (s16(self.horizon - hi(h, w[3])) for h in w[1:3])
        step, u, du, tex, shade = w[4:9]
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
            self.sprited[a:b, x0 + i] |= seen
            self.count["sprite_pixels"] += b - a

    # -- a whole list ------------------------------------------------------------
    def draw(self, horizon, commands):
        self.clear(horizon)
        for command in commands:
            self.run(command)
        self.draw_sprites()
        return self.px[1:]
