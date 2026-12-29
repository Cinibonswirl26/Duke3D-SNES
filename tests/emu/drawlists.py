# SPDX-License-Identifier: GPL-2.0-or-later
"""Draw lists from the whole language of engine/include/draw.inc, for the GSU against the reference.

  - things put off for later at any place: before the first piece, between the edges and fills of one
  - every kind of piece among them, also with R_OPEN filled after its edges
  - fills in any order, several in one part, masked and flipped ones on every part
  - pieces without an edge or a fill, pieces that overlap or leave columns out, empty lists
  - values at and next to every limit: random ones, and every pair of extremes (limit_views)
  - lists of exactly 640 columns, 48 things and 8,192 bytes (full_views)
"""
import collections
import itertools
import pathlib
import random
import sys

ROOT = pathlib.Path(__file__).resolve().parents[2]
sys.path[:0] = [str(ROOT / "tools"), str(ROOT / "content/original/gen")]
import build  # noqa: E402
import draw_spec as spec  # noqa: E402
import tables  # noqa: E402

R = {name: row for row, name in spec.ROWS.items()}
NAMES = dict.fromkeys(spec.COMMANDS, 0)         # addresses, where they do not matter


def words(v):
    return v & 0xFFFF, v >> 16 & 0xFFFF


class Gen:
    def __init__(self, view, rng):
        self.view, self.rng = view, rng
        self.hor = rng.choice([1, 2, 64, 127, 128, view.h, view.h // 2 + 1, *[rng.randint(1, 128)] * 7])
        self.later = self.later_columns = 0
        self.in_later = False
        self.out = self.layers(rng.choice([0, 1, 1, 2, 2, 3, 4]))

    # -- numbers ---------------------------------------------------------------
    def pick(self, *values):
        return self.rng.choice(values)

    def scale(self):
        r = self.rng
        return r.choice([129, 130, 32700, 32699, 3839, 3840, 3841, 3847, 3848, r.randint(3800, 3900),
                         *[max(129, min(32700, int(2 ** r.uniform(7, 15))))] * 9,
                         *[max(129, min(32700, self.k + r.randint(-2, 2)))] * 3])

    def run_of(self, a, b, n):
        """Start and step, 16.16, of a number that goes from a to b (whole numbers) in n columns."""
        r = self.rng
        low, high = sorted((a, b))
        start = (a << 16) + r.choice([0, 1, 0xFFFF, r.randrange(65536)])
        end = (b << 16) + r.choice([0, 1, 0xFFFF, r.randrange(65536)])
        step = int((end - start) / max(1, n - 1)) if n > 1 else r.randrange(-1 << 31, 1 << 31)
        while n > 1 and not (low << 16 <= start + (n - 1) * step < high + 1 << 16):
            step -= (step > 0) - (step < 0)
        return start, step

    def head(self, x, n):
        s0 = self.scale()
        s1 = self.pick(s0, self.scale(), self.scale(), max(129, min(32700, s0 + self.rng.randint(-9, 9))))
        s, ds = self.run_of(s0, s1, n)
        assert all(129 <= v <= 32700 for v in spec.run32(s, ds, n)), (s, ds, n)
        return x | n << 8, *words(s), *words(ds)

    def u(self, n):
        r = self.rng
        if r.random() < 0.3:                    # anything: it wraps the same way on both sides
            return r.randrange(65536), r.randrange(65536), r.randrange(65536), r.randrange(65536)
        ends = [r.choice([0, -1, 32767, -32767, r.randint(-32767, 32767), r.randint(-2000, 2000)]) for _ in "ab"]
        u, du = self.run_of(*ends, n)
        return *words(u), *words(du)

    def height(self):
        r = self.rng
        return r.choice([0, 32752, -32752, 32751, r.randint(-32752, 32752), *[r.randint(-6000, 6000)] * 3,
                         *[r.randint(-500, 500)] * 3])

    def heights(self):
        a, b = self.height(), self.height()
        if self.rng.random() < 0.85:
            a, b = max(a, b), min(a, b)
        if self.rng.random() < 0.1:
            b = a
        return a & 0xFFFF, b & 0xFFFF

    def line(self, n):
        r, h = self.rng, self.view.h
        a, b = (r.choice([32767, -32767, 0, 1, 2, h, h + 1, h + 2, -1, r.randint(-32767, 32767), r.randint(-3000, 3000),
                          *[r.randint(-10, h + 10)] * 5]) for _ in "ab")
        if r.random() < 0.2:
            b = a
        row, step = self.run_of(a, b, n)
        return *words(row), *words(step)

    def lines(self, n):
        a, b = self.line(n), self.line(n)
        if self.rng.random() < 0.6 and spec.s16(a[1]) > spec.s16(b[1]):
            a, b = b, a
        return *a, *b

    def texture(self, masked=False):
        r = self.rng
        if r.random() < 0.6:
            k = self.k
        else:
            k = r.choice([2048, 2049, 32767, 32766, 16384, 8192, r.randint(2048, 32767)])
        tex = (build.word(build.CREATURES, r.randrange(6)) if r.random() < (0.85 if masked else 0.2) else
               build.word(build.TEXTURES, r.randrange(12)))
        return (r.choice([0, 7, r.randrange(8)]) << self.view.light_shift | r.choice([0, 63, r.randrange(64)]),
                r.choice([0, 255, r.randrange(256)]) << 8 | self.hor, k, min(32767, (1 << 26) // k), tex)

    def gradient_row(self):
        most = (255 - self.view.h << 8) + 255
        return self.rng.choice([0, 1, 255, most, most - 1, most & 0xFF00, self.rng.randint(0, most)])

    # -- a piece ---------------------------------------------------------------
    def fill(self, part, x, n):
        r = self.rng
        if part in ("ceiling", "floor"):
            page = tables.page(r.randrange(tables.CLASSES), x & 1)
            word = r.randrange(256) | page << 8
            if r.random() < 0.5:
                return part, word
            a, b = self.gradient_row(), self.gradient_row()
            step = int((b - a) / max(1, n - 1)) if n > 1 else r.randrange(65536)
            return part + "_slope", word, a, step & 0xFFFF
        kinds = ["flipped", "masked", "masked_flipped"] + [part] * 3 * (part != "open")
        kind = r.choice(kinds)
        if kind == part:
            return kind, *self.texture()
        return kind, R[part], *self.texture("masked" in kind)

    def piece(self, x, n, open_end=False):
        """open_end: the piece may fill R_OPEN."""
        r = self.rng
        self.k = r.choice([2048, 32767, 4096, 8192, 16384, r.randint(2048, 32767), r.randint(2048, 32767)])
        edges = r.choice([[], ["solid"], ["solid"], ["top_lines", "close"], ["top_lines", "close"], ["top"], ["bottom"],
                          ["top_lines"], ["bottom_lines"], ["top", "bottom"], ["top_lines", "bottom_lines"],
                          ["top_lines", "bottom_lines"], ["top", "bottom_lines"], ["top_lines", "bottom"]])
        heads = ["wall"] * 6 + ["plain"] + ["bare"] * all("lines" in e or e == "close" for e in edges)
        head = r.choice(heads)
        out = [dict(wall=lambda: ("wall", *self.head(x, n), *self.u(n)), plain=lambda: ("plain", *self.head(x, n)),
                    bare=lambda: ("bare", x | n << 8))[head]()]
        parts = []
        for e in edges:
            self.maybe_later(out)
            out.append((e, *self.lines(n)) if "lines" in e else (e,) if e == "close" else (e, *self.heights()))
            parts += dict(solid=["ceiling", "upper", "floor"], top=["ceiling", "upper"], bottom=["lower", "floor"],
                          close=["floor"])[e.replace("_lines", "")]
        if open_end:
            parts.append("open")
        if head != "wall":
            parts = [p for p in parts if p in ("ceiling", "floor")]
        r.shuffle(parts)
        if parts and r.random() < 0.3:
            parts += r.choices(parts, k=r.randint(1, 3))        # a part may be filled more than once
        for p in parts:
            if r.random() < 0.85:
                self.maybe_later(out)
                out.append(self.fill(p, x, n))
        return out

    # -- later -----------------------------------------------------------------
    def maybe_later(self, out, chance=0.07):
        if not self.in_later and self.rng.random() < chance:
            self.put_later(out)

    def put_later(self, out):
        r, w = self.rng, self.view.w
        x = r.choice([0, w - 1, r.randrange(w)])
        n = min(r.choice([1, 2, w - x, r.randint(1, w - x)]), w - x, spec.LATER_COLUMNS - self.later_columns)
        if self.later >= spec.LATER or n < 1:
            return
        self.later, self.later_columns, self.in_later = self.later + 1, self.later_columns + n, True
        out.append(("later", x | n << 8, self.sprite(n) if r.random() < 0.5 else self.on_wall(x, n)))
        self.in_later = False

    def sprite(self, n):
        r = self.rng
        s = r.choice([129, 32700, max(129, min(32700, int(2 ** r.uniform(7, 15))))])
        top, bottom = self.heights()
        bank_slot = r.choice([build.CREATURES] * 3 + [build.TEXTURES])
        texrow = r.choice([0, 63, r.randrange(64)])
        rows = max(1, spec.hi(top, s) - spec.hi(bottom, s))
        if r.random() < 0.5:                    # as the rules want it: the last row is inside the picture
            step = min(65535, (64 - texrow) * 256 // rows)
            u0, u1 = r.randrange(64 * 256), r.randrange(64 * 256)
            du = int((u1 - u0) / max(1, n - 1)) & 0xFFFF
        else:
            step = r.choice([0, 1, 255, 256, 257, 16384, 32767, 32768, 65535, r.randrange(65536)])
            u0, du = r.choice([0, 65535, r.randrange(65536)]), r.choice([0, 1, 32767, 32768, 65535, r.randrange(65536)])
        return [("sprite", top, bottom, s, step, u0, du, r.randrange(8, 14) << 12 | texrow,
                 r.choice([1, 8, r.randint(1, 8)]) | bank_slot << 8)]

    def on_wall(self, x, n):
        r = self.rng
        at = r.choice([0, n - 1, r.randrange(n)])
        m = n - at if r.random() < 0.6 else r.randint(1, n - at)
        return [("window",), *self.piece(x + at, m, at + m == n)]

    # -- a list ----------------------------------------------------------------
    def layers(self, count):
        r, w, out = self.rng, self.view.w, []
        self.k = 16384
        self.maybe_later(out, 0.3)
        for _ in range(count):
            x, style = 0, r.choice(["mixed", "mixed", "wide", "narrow"])
            while x < w:
                n = dict(wide=lambda: r.randint(w // 2, w), narrow=lambda: r.randint(1, 5),
                         mixed=lambda: r.choice([1, 2, r.randint(1, w), r.randint(1, 24)]))[style]()
                n = min(n, w - x)
                if r.random() < 0.05:                   # columns left out, or drawn again by the next one
                    x = max(0, min(w - 1, x + r.randint(-9, 9)))
                    n = min(n, w - x)
                out += self.piece(x, n)
                x += n
                self.maybe_later(out)
        self.maybe_later(out, 0.5)
        return out


def legal_size(commands):
    try:
        spec.pack(commands, NAMES)
        return True
    except ValueError:
        return False


def random_views(shape, rng, count):
    view, out = tables.View(shape), []
    while len(out) < count:
        g = Gen(view, rng)
        if legal_size(g.out):
            out.append((g.hor, g.out))
    return out


# --- pairs of limits ------------------------------------------------------------
def limit_views(shape):
    """A solid wall, the same upside down, transparent and both, and a sloping floor, for every pair of extremes."""
    view, pieces = tables.View(shape), collections.defaultdict(list)
    scales = [129, 130, 2048, 3839, 3840, 3847, 3848, 32700]
    ks = [2048, 2049, 3840, 3848, 16384, 32766, 32767]
    heights = [(32752, -32752), (32752, 32752), (0, -32752), (32752, 0), (20, -20), (0, 0), (1, -1), (-32752, 32752)]
    fills = [lambda *w: ("upper", *w), *[lambda *w, k=k: (k, 6, *w) for k in ("flipped", "masked", "masked_flipped")]]
    rows = [-32767, 0, 1, 2, view.h, view.h + 1, 32767]
    lights = [0, 7 << view.light_shift | 63, 63, 7 << view.light_shift]
    turn = itertools.count()
    for hor in (1, 2, view.h // 2 + 1, view.h, 127, 128):
        for s, k in itertools.product(scales, ks):
            i = next(turn)
            for h in heights:
                i = next(turn)
                tex = build.word(build.TEXTURES, i % 12) if i % 3 else build.word(build.CREATURES, i % 6)
                for f in fills:
                    pieces[hor].append(lambda x, n, s=s, k=k, h=h, f=f, i=i, tex=tex, hor=hor: [
                        ("wall", x | n << 8, 0, s, 0, 0, i * 77 & 0xFFFF, i * 7919 & 0xFFFF, 0, i % 5000),
                        ("solid", h[0] & 0xFFFF, h[1] & 0xFFFF),
                        f(lights[i % 4], (0, 255, 128, 1)[i // 4 % 4] << 8 | hor, k, min(32767, (1 << 26) // k), tex),
                        ("ceiling", tables.page(i % 21, x & 1) << 8 | 9), ("floor", tables.page(i % 20, x & 1) << 8)])
        for a, b in itertools.product(rows, repeat=2):
            for low in (0, 0xFFFF):
                i = next(turn)
                most = (255 - view.h << 8) + 255
                g = (0, most, 255, most & 0xFF00)[i % 4]
                pieces[hor].append(lambda x, n, a=a, b=b, low=low, g=g, i=i: [
                    ("bare", x | n << 8), ("top_lines", low, a & 0xFFFF, 0, 0, low, b & 0xFFFF, 0, 0), ("close",),
                    ("ceiling_slope", tables.page(i % 21, x & 1) << 8, g, 0),
                    ("floor_slope", tables.page(i % 20, x & 1) << 8 | 255, most - g, 0)])
                pieces[hor].append(lambda x, n, a=a, b=b, low=low, g=g, i=i: [
                    ("bare", x | n << 8), ("bottom_lines", low, a & 0xFFFF, 0, 0, low, b & 0xFFFF, 0, 0),
                    ("floor_slope", tables.page(i % 20, x & 1) << 8 | 1, g, 0)])
    out = []
    for hor, makes in pieces.items():
        for n in (1, 3):
            i = 0
            while i < len(makes):
                commands = []
                for x in range(0, view.w - n + 1, n):
                    if i == len(makes):
                        break
                    more = commands + makes[i](x, n)
                    if not legal_size(more):
                        break
                    commands, i = more, i + 1
                out.append((hor, commands))
    return out


def full_views(shape):
    """Lists at the exact size limits: 640 columns in as few parts as fit, 48 parts of one column, 8,192 bytes."""
    view, r, out = tables.View(shape), random.Random(5), []
    w = view.w
    for hor in (1, view.h // 2 + 1, 128):
        def sprite(x, n):
            return [("sprite", 3000, -3000 & 65535, r.choice([129, 4096, 32700]), r.choice([1, 64, 128]),
                     r.randrange(16384), 256, 8 << 12, r.randint(1, 8) | build.CREATURES << 8)]

        def grate(x, n):
            return [("window",), ("wall", x | n << 8, 0, 4096, 0, 0, 0, 0, 0, 300),
                    ("masked", R["open"], 0, 128 << 8 | hor, 16384, 4096, build.word(build.TEXTURES, 3))]
        room = [("wall", w << 8, 0, 4096, 0, 0, 0, 0, 0, 0), ("solid", 500, -500 & 65535),
                ("upper", 0, 128 << 8 | hor, 16384, 4096, build.word(build.TEXTURES, 0))]
        for what, size in itertools.product((sprite, grate), (w, 64, 14)):
            left, later = spec.LATER_COLUMNS, []
            while left:
                n = min(size, left)
                x = r.choice([0, w - n])
                later.append(("later", x | n << 8, what(x, n)))
                left -= n
            out += [(hor, later + room), (hor, room + later), (hor, later)]
        for xs in ([0] * 48, [w - 1] * 48, [r.randrange(w) for _ in range(48)]):
            out.append((hor, [("later", x | 1 << 8, (sprite, grate)[i % 2](x, 1)) for i, x in enumerate(xs)] + room))
        long = list(room)
        size = lambda commands: len(spec.pack(commands, NAMES))                       # noqa: E731
        while (left := spec.LIST_BYTES // 2 - size(long)) > 24 or left % 2:         # 11 words each, then 2
            x = r.randrange(w)
            long += [("bare", x | r.randint(1, w - x) << 8),
                     ("bottom_lines", 0, r.randint(1, view.h), 0, 0, 0, view.h + 1, 0, 0)]
        long += [("bare", w - 1 | 1 << 8)] * (left // 2)
        if 2 * size(long) != spec.LIST_BYTES:
            raise RuntimeError("the full list has the wrong size")
        out.append((hor, long))
    return out
