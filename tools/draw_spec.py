# SPDX-License-Identifier: GPL-2.0-or-later
"""Reference version of engine/gsu/draw.gsu and sprites.gsu.

It repeats the GSU's 16-bit arithmetic exactly, so both must produce the same
bytes. It also counts the work done, for the speed report. A draw list is a list
of tuples here: the name of a command, then its words as described in
engine/include/draw.inc. "later" has the list of commands that it puts off in place
of their length, and the closing "next" is left out.
"""
import collections

import numpy as np

import tables

# The words after the name. In the packed list the name is the address of do_<name>.
COMMANDS = dict(wall=9, plain=5, bare=1, solid=2, top=2, bottom=2, top_lines=8, bottom_lines=8, close=0,
                ceiling=1, floor=1, ceiling_slope=3, floor_slope=3, upper=5, lower=5,
                flipped=6, masked=6, masked_flipped=6, later=2, window=0, sprite=8, next=0)
LIST_BYTES, LATER, LATER_COLUMNS = 8192, 48, 640        # limits of one list
UPPER, OPEN, LOWER = 6, 8, 10                           # R_UPPER, R_OPEN, R_LOWER in draw.inc
ROWS = {UPPER: "upper", OPEN: "open", LOWER: "lower"}


def check_later(names):
    """What is put off is one sprite, or do_window and then a piece: the GSU keeps no more than that."""
    pieces = sum(name in ("wall", "plain", "bare") for name in names)
    if names != ["sprite"] and (names[:1] != ["window"] or pieces > 1 or {"window", "sprite", "later"} & {*names[1:]}):
        raise ValueError(f"this cannot be put off: {', '.join(names)}")


def pack(commands, address):
    """The words of a draw list. address: name of a command -> address of its routine."""
    def words_of(commands):
        out = []
        for name, *words in [*commands, ("next",)]:
            if len(words) != COMMANDS[name]:
                raise ValueError(f"{name} takes {COMMANDS[name]} words, not {len(words)}")
            if name in ("wall", "plain", "bare", "later") and not words[0] >> 8:
                raise ValueError(f"{name} without a column")
            if name == "later":
                check_later([c[0] for c in words[-1]])
                put_off = words_of(words.pop())
                words += [2 * len(put_off), *put_off]
            out += [address[name], *words]
        return out
    out, later = words_of(commands), [c[1] >> 8 for c in commands if c[0] == "later"]
    for what, n, limit in (("bytes", 2 * len(out), LIST_BYTES), ("things to draw later", len(later), LATER),
                           ("columns of things to draw later", sum(later), LATER_COLUMNS)):
        if n > limit:
            raise ValueError(f"the draw list has {n} {what}, over the limit of {limit}")
    return out


def unpack(words, address):
    names, at = {a: n for n, a in address.items()}, 0

    def commands():
        nonlocal at
        out = []
        while (name := names[words[at]]) != "next":
            n = COMMANDS[name] - (name == "later")
            put, at = (name, *words[at + 1:at + 1 + n]), at + 1 + n
            if name == "later":
                at += 1
                put += (commands(),)
            out.append(put)
        at += 1
        return out
    return commands()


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
        self.gradient = tables.gradient(view).reshape(-1)

    def clear(self, horizon):
        v = self.view
        if not 1 <= horizon + 1 <= 128:
            raise ValueError(f"the horizon cannot be at row {horizon + 1}")
        self.px = np.zeros((v.h + 1, v.w), np.uint8)     # row 0 is unused: rows are stored plus 1
        self.painted = np.zeros((v.h + 1, v.w), np.uint8)   # how often walls and floors drew each pixel
        self.masked = np.zeros((v.h + 1, v.w), bool)    # and what later things drew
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
        if not all(129 <= s <= 32700 for s in self.s):
            raise ValueError(f"the scale runs from {self.s[0]} to {self.s[-1]}, not within 129 to 32,700")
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
        self.count["close_columns"] += self.n
        columns = range(self.x0, self.x0 + self.n)
        self.rows["floor"] = [(self.top[x], self.bottom[x]) for x in columns]
        for x in columns:
            self.top[x] = self.bottom[x] = 0

    def do_ceiling(self, word):
        self.span("ceiling", word, (128 - self.horizon) << 8, 0)

    def do_floor(self, word):
        self.span("floor", word, (128 - self.horizon) << 8, 0)

    def do_ceiling_slope(self, word, start, step):
        self.span("ceiling", word, start, step)

    def do_floor_slope(self, word, start, step):
        self.span("floor", word, start, step)

    def span(self, part, word, start, step):
        self.count["spans"] += 1
        colour, page = word & 255, (word >> 8) - (tables.GRADIENT >> 8)
        for i, (a, b) in enumerate(self.rows[part]):
            k = (page ^ (i & 1)) * 256 + ((start + i * step & 0xFFFF) >> 8)
            self.count["span_columns"] += 1
            self.px[a:b, self.x0 + i] = self.gradient[k + a:k + b] - np.uint8(colour)
            self.painted[a:b, self.x0 + i] += 1
            self.count["span_pixels"] += b - a

    def do_upper(self, *words):
        self.texture(UPPER, *words)

    def do_lower(self, *words):
        self.texture(LOWER, *words)

    def do_flipped(self, *words):
        self.texture(*words, flipped=True)

    def do_masked(self, *words):
        self.texture(*words, masked=True)

    def do_masked_flipped(self, *words):
        self.texture(*words, masked=True, flipped=True)

    def texture(self, part, light_u, v_horizon, scale, per_texel, tex, masked=False, flipped=False):
        self.count["textures"] += 1
        bank, x1 = self.rom(tex & 0x7F), self.x0 + self.n
        if part == OPEN and x1 != self.later[0] + len(self.later[1]):
            raise ValueError("a see-through wall must go up to the last column of its window")
        rows = (list(zip(self.top[self.x0:x1], self.bottom[self.x0:x1])) if part == OPEN else
                self.rows[ROWS[part]])
        for i, (a, b) in enumerate(rows):
            self.count["wall_columns_seen"] += 1
            if a == b:
                continue
            s, u, near = self.s[i], self.u[i], self.s[i] >> 8 >= 15
            if near and s >= scale and not (masked or flipped):
                self.stretched(i, a, b, s, u, light_u, v_horizon, scale, per_texel, tex)
                continue
            if near:
                r = int(self.recip[s >> 3])
                u, r = (hi(r, u) & 0xFFFF) >> 3, r >> 3
            else:
                r = int(self.recip[s])
                u = hi(r, u)
            col = (u + light_u & 63) << 6
            page = (col | tex) & 0xFF00
            step = s16(r) * s16(scale) + 0x8000 >> 16
            v = (a - (v_horizon & 0xFF)) * step + (v_horizon >> 2) & 0x3FFF
            offset = (col & 0xFF) << 8
            shade = min(8, (r + light_u & 0xFFFF) >> self.view.light_shift) + masked
            repeat = hi(s, per_texel)
            until = hi(0x3FFF - v, repeat) + 1
            n, y, at, runs = b - a, a, (0x3FFF - v if flipped else v) + offset, 0
            step, back = (-step, -0x4000) if flipped else (step, 0x4000)
            self.count["wall_columns"] += 1
            self.count["wall_pixels"] += n
            while n > 0:
                m = min(until, n)
                low = ((at + step * np.arange(m)) & 0xFFFF) >> 8
                texel, out = bank[(page | low) & 0x7FFF], self.px[y:y + m, self.x0 + i]
                seen = texel >= shade if masked else np.ones(m, bool)
                out[seen] = (texel - np.uint8(shade))[seen]
                if masked:
                    self.masked[y:y + m, self.x0 + i] |= seen
                y, n, at, runs = y + m, n - m, at + step * m - back, runs + 1
                # texels left before it repeats again: 64, less what the last run went too far
                until = hi((s16(4 * (at if flipped else ~at)) >> 2) + 0x4000, repeat) + 1
            self.count["wall_repeats"] += runs - 1
            self.kinds[near, runs - 1] += 1
            if not masked:
                self.painted[a:b, self.x0 + i] += 1

    def stretched(self, i, a, b, s, u, light_u, v_horizon, scale, per_texel, tex):
        """A column whose texels are at least 4 rows high."""
        r, high = int(self.recip[s >> 3]), hi(s, per_texel)             # high: rows per texel, 8.8
        col = (((hi(r, u) & 0xFFFF) >> 3) + light_u & 63) << 6
        at, below, v_eye = tex & 0xFF00 | col, a - (v_horizon & 0xFF), v_horizon >> 8
        texel = s16(below * (hi(r, scale) >> 3) + (v_horizon >> 2) - 176) >> 8
        end = ((4 * (texel + 1) - v_eye) * high >> 2) + 255             # row of its lower edge, 8.8
        shade = (r >> 3) + light_u >> self.view.light_shift
        y, runs = a, 0
        while y < b:
            rows = (end >> 8) - below - (y - a) + 128 & 255             # -128 to 127, plus 128
            if rows > 128:
                m = min(rows - 128, b - y)
                self.px[y:y + m, self.x0 + i] = int(self.rom(tex & 0x7F)[(at | texel & 63) & 0x7FFF]) - shade & 0xFF
                y, runs = y + m, runs + 1
            texel, end = texel + 1, end + high
        self.painted[a:b, self.x0 + i] += 1
        self.count["wall_columns"] += 1
        self.count["wall_pixels"] += b - a
        self.count["stretched_columns"] += 1
        self.count["stretched_pixels"] += b - a
        self.count["stretched_texels"] += runs

    # -- what is drawn after the walls -------------------------------------------
    def do_later(self, columns, commands):
        x0, n = columns & 255, columns >> 8
        self.saved.append((x0, self.top[x0:x0 + n], self.bottom[x0:x0 + n], commands))

    def draw_later(self):
        for self.later in reversed(self.saved):
            for command in self.later[3]:
                self.run(command)

    def do_window(self):
        x0, tops, bottoms, _ = self.later
        self.top[x0:x0 + len(tops)], self.bottom[x0:x0 + len(tops)] = tops, bottoms

    def do_sprite(self, top, bottom, s, step, u, du, slot_row, shade_bank):
        x0, tops, bottoms, _ = self.later
        top, bottom = (s16(self.horizon - hi(h, s)) for h in (top, bottom))
        page, row, shade, bank = slot_row & 0x7000, slot_row & 0x3F, shade_bank & 0xFF, self.rom(shade_bank >> 8)
        for i, (a, b) in enumerate(zip(tops, bottoms)):
            a, b = max(a, top), min(b, bottom)
            col, u = (u >> 8) << 6, (u + du) & 0xFFFF
            self.count["sprite_columns"] += 1
            if a >= b:
                continue
            v = (a - top) * step & 0xFFFF
            at = (v + ((col & 0xFF | row) << 8) + step * np.arange(b - a)) & 0xFFFF
            texel = bank[(col | page) & 0x7F00 | at >> 8]
            seen = texel >= shade
            out = self.px[a:b, x0 + i]
            out[seen] = (texel - np.uint8(shade))[seen]
            self.masked[a:b, x0 + i] |= seen
            self.count["sprite_pixels"] += b - a

    # -- a whole list ------------------------------------------------------------
    def draw(self, horizon, commands):
        self.clear(horizon)
        for command in commands:
            self.run(command)
        self.draw_later()
        return self.px[1:]
