# SPDX-License-Identifier: GPL-2.0-or-later
"""Turn a small sector map and a camera into the draw list that the GSU draws.

This is the host-side stand-in for the 3D geometry stage (milestone M4). Sectors
are convex polygons with corners listed clockwise. Walls shared by two sectors
become openings automatically.
"""
import math

import draw_spec
import tables


class Skin:
    """How a texture lies on a wall. down, across: texels per unit, below 2; x, y: texels to
    move it by; mirror: left and right swapped; flip: upside down."""

    def __init__(self, slot, down=1.0, across=1.0, x=0.0, y=0.0, mirror=False, flip=False):
        self.slot, self.down, self.x, self.y, self.flip = slot, down, x, y, flip
        self.across = -across if mirror else across


def skin(s):
    return s if s is None or isinstance(s, Skin) else Skin(s)


class Sector:
    def __init__(self, points, floor, ceiling, light=0, floor_ramp=3, ceiling_ramp=0,
                 wall=0, step=None, lintel=None, sky=False, water=False, walls=(), grates=(),
                 floor_slope=(0, 0), ceiling_slope=(0, 0), hinge=(0, 0)):
        """wall/step/lintel: skins or texture slots for solid walls, rises in floor, drops in
        ceiling. walls: {edge index: skin} overrides. grates: {edge index: skin} see-through
        walls that fill the opening there, seen from both sides. The slopes are rises per
        unit of x and y; the heights hold at the hinge."""
        self.points = [tuple(map(float, p)) for p in points]
        self.floor, self.ceiling, self.light = floor, ceiling, light
        self.floor_ramp, self.ceiling_ramp = floor_ramp, ceiling_ramp
        self.sky, self.water = sky, water
        self.wall, self.step = skin(wall), skin(wall if step is None else step)
        self.lintel = skin(wall if lintel is None else lintel)
        self.own = {i: skin(t) for i, t in dict(walls).items()}
        self.grates = {i: skin(t) for i, t in dict(grates).items()}
        self.floor_slope, self.ceiling_slope, self.hinge = floor_slope, ceiling_slope, hinge
        self.sprites = []       # pictures that face the viewer
        self.pictures = []      # flat ones on walls: (left end, right end, bottom, top, skin)
        self.sides = []

    def z(self, ceiling, p):
        """Height of the ceiling or the floor above a point."""
        height, slope = (self.ceiling, self.ceiling_slope) if ceiling else (self.floor, self.floor_slope)
        return height + slope[0] * (p[0] - self.hinge[0]) + slope[1] * (p[1] - self.hinge[1])


def link(sectors):
    """Split every edge where a neighbour touches it, and record that neighbour."""
    for a in sectors:
        a.sides = []
        for i, p in enumerate(a.points):
            q = a.points[(i + 1) % len(a.points)]
            length = math.dist(p, q)
            d = ((q[0] - p[0]) / length, (q[1] - p[1]) / length)
            parts = []
            for b in sectors:
                if b is a:
                    continue
                for j, r in enumerate(b.points):
                    t = b.points[(j + 1) % len(b.points)]
                    off = [abs((c[0] - p[0]) * d[1] - (c[1] - p[1]) * d[0]) for c in (r, t)]
                    if max(off) > 0.01:
                        continue
                    lo, hi = sorted((c[0] - p[0]) * d[0] + (c[1] - p[1]) * d[1] for c in (r, t))
                    lo, hi = max(lo, 0.0), min(hi, length)
                    if hi - lo > 0.01:
                        parts.append((lo, hi, b, b.grates.get(j)))
            at = 0.0
            for lo, hi, b, grate in sorted(parts, key=lambda e: e[0]) + [(length, length, None, None)]:
                for u0, u1, other in ((at, lo, None), (lo, hi, b)):
                    if u1 - u0 > 0.01:
                        ends = [(p[0] + d[0] * u, p[1] + d[1] * u) for u in (u0, u1)]
                        a.sides.append((*ends, u0, u1, other, a.own.get(i, a.wall), a.grates.get(i, grate)))
                at = hi


MIN_SCALE, MAX_SCALE = 129 + 1 / 128, 32700.0        # the lowest one with room for a rounded step
HIGHEST = 2047                  # units above or below the eye; an edge beyond that is off the picture
NEAREST = 24                    # sprites nearer than this are not drawn
LONGEST = 200                   # rooms in a row
MARGIN = 0.3                    # texels left out at each edge of a flat picture


def contains(sector, x, y):
    pts = sector.points
    return all((q[0] - p[0]) * (y - p[1]) - (q[1] - p[1]) * (x - p[0]) <= 1e-6
               for p, q in zip(pts, pts[1:] + pts[:1]))


def fixed(v):
    if abs(v) > 32767:
        raise ValueError(f"{v:.0f} does not fit into 16 bits")
    v = int(round(v * 65536)) & 0xFFFFFFFF
    return v & 0xFFFF, v >> 16


def word16(height):
    """A height above the eye as the list has it."""
    h = int(round(16 * height))
    if abs(h) > 32767:
        raise ValueError(f"a height of {height:.0f} units above the eye does not fit")
    return h & 0xFFFF


def crossing(d0, d1, x0, x1):
    """First column whose centre lies beyond the zero of a value that is d0 at x0 and d1 at x1."""
    return [math.ceil(x0 + (x1 - x0) * d0 / (d0 - d1) - 0.5)] if d0 * d1 < 0 else []


class Walker:
    def __init__(self, view, sectors, picture, texture_word):
        """texture_word: function slot -> slot << 12 | bank."""
        self.view, self.sectors, self.pic, self.word = view, sectors, picture, texture_word
        self.out = []

    def put(self, *command):
        self.out.append(command)
        self.pic.run(command)

    def walk(self, x, y, eye, angle, horizon, phase=0):
        """Return the list for a camera; the picture object is left fully drawn."""
        self.x, self.y, self.eye, self.phase = x, y, eye, phase
        self.cos, self.sin = math.cos(angle), math.sin(angle)
        self.out = []
        self.pic.clear(horizon)
        home = next(s for s in self.sectors if contains(s, x, y))
        self.visit(home, 0, self.view.w, 0, None)
        self.pic.draw_later()
        return self.out

    def camera(self, p):
        dx, dy = p[0] - self.x, p[1] - self.y
        return dx * self.sin - dy * self.cos, dx * self.cos + dy * self.sin    # right, forward

    # -- floors and ceilings -------------------------------------------------------
    def plane(self, sector, ceiling, x0):
        """The words that fill a floor or a ceiling, from column x0 on."""
        slope = sector.ceiling_slope if ceiling else sector.floor_slope
        height = sector.z(ceiling, (self.x, self.y)) - self.eye
        ramp = sector.ceiling_ramp if ceiling else sector.floor_ramp
        light, words = sector.light, []
        if ceiling and sector.sky:
            cls, light = tables.SKY, 0
        elif not ceiling and sector.water:
            cls = tables.WATER + self.phase % tables.WATER_PHASES
        else:
            if any(slope):
                height, words = self.tilt(height, ceiling, slope, x0)
            cls = tables.plane_class(height)
        return [(light - ramp * 16) & 0xFF | tables.page(cls, x0 & 1) << 8, *words]

    def tilt(self, height, ceiling, slope, x0):
        """Where a sloping plane is infinitely far away is a line on the screen that rises by
        the same amount in every column. The gradient is moved along with it."""
        v, hor = self.view, self.pic.horizon
        ahead = slope[0] * self.cos + slope[1] * self.sin
        aside = slope[0] * self.sin - slope[1] * self.cos
        rows = lambda x: v.fy * (ahead + aside * (x + 0.5 - v.w / 2) / v.fx)      # noqa: E731
        # A gradient page has 256 rows. If the line is too far off, it is drawn at the end of the
        # page, with the class whose depth is right in the middle of that half of the picture.
        ends = [min(max(128 - hor + rows(x), 0), 254.9 - v.h) for x in (0, v.w - 1)]
        half = -v.h / 4 if ceiling else v.h / 4
        true, drawn = half + rows(v.w / 2 - 0.5), half + sum(ends) / 2 - (128 - hor)
        if true * half > 0 and drawn * half > 0:
            height *= abs(drawn / true)
        step = (ends[1] - ends[0]) / (v.w - 1)
        return height, [round((ends[0] + step * x0) * 256) + 128 & 0xFFFF, round(step * 256) & 0xFFFF]

    # -- the walk -------------------------------------------------------------------
    def visit(self, sector, wx0, wx1, depth, came_from):
        if depth > LONGEST:
            raise ValueError(f"more than {LONGEST} rooms in a row")
        self.sprites(sector, wx0, wx1)
        self.pictures(sector, wx0, wx1)
        for a, b, u0, u1, other, texture, grate in sector.sides:
            if other is came_from and other is not None:
                continue
            span = None
            for piece in self.project(a, b, u0, u1, wx0, wx1, sector, other):
                if self.pic.is_open(piece.x0, piece.x1):
                    self.emit(sector, other, texture, grate, piece)
                    span = (min(piece.x0, span[0]), max(piece.x1, span[1])) if span else (piece.x0, piece.x1)
            if other and span and self.pic.is_open(*span):
                self.visit(other, *span, depth + 1, sector)

    def project(self, a, b, u0, u1, wx0, wx1, sector=None, other=None):
        """Clip and project one side. It is cut where it comes closer than the scale can
        express, and where two sloping edges cross."""
        v, near = self.view, 0.05
        (xa, za), (xb, zb) = self.camera(a), self.camera(b)
        t0, t1 = 0.0, 1.0
        for da, db in ((za - near, zb - near), (xa + za, xb + zb), (za - xa, zb - xb)):
            if da < 0 and db < 0:
                return []
            if da < 0:
                t0 = max(t0, da / (da - db))
            elif db < 0:
                t1 = min(t1, da / (da - db))
        if t1 - t0 < 1e-9:
            return []
        ends = []
        for t in (t0, t1):
            x, z = xa + (xb - xa) * t, za + (zb - za) * t
            p = (a[0] + (b[0] - a[0]) * t, a[1] + (b[1] - a[1]) * t)
            ends.append((v.w / 2 + x / z * v.fx, v.scale(z), u0 + (u1 - u0) * t, p))
        (sx0, s0, _, p0), (sx1, s1, _, p1) = ends
        x0, x1 = max(math.ceil(sx0 - 0.5), wx0), min(math.ceil(sx1 - 0.5), wx1)
        if x1 <= x0:
            return []
        near_cols = [x for x in range(x0, x1) if s0 + (s1 - s0) * (x + 0.5 - sx0) / (sx1 - sx0) > MAX_SCALE]
        cuts = {x0, x1}
        far_cols = [x for x in range(x0, x1) if s0 + (s1 - s0) * (x + 0.5 - sx0) / (sx1 - sx0) < MIN_SCALE]
        for cols in (near_cols, far_cols):
            if cols:
                cuts |= {cols[0], cols[-1] + 1}
        if other:
            for up in (False, True):
                d0, d1 = (s * (other.z(up, p) - sector.z(False, p)) for s, p in ((s0, p0), (s1, p1)))
                cuts |= {x for x in crossing(d0, d1, sx0, sx1) if x0 < x < x1}
        cuts = sorted(cuts)
        corner = [p - (q - p) * u0 / (u1 - u0) for p, q in zip(a, b)]       # where the whole edge starts
        return [Piece(self, ends, corner, *c) for c in zip(cuts, cuts[1:])]

    def emit(self, sec, other, texture, grate, piece):
        x0, z = piece.x0, sec.z
        ceiling, floor = ([z(up, p) - self.eye for p in piece.points] for up in (True, False))
        ceiling_words, floor_words = self.plane(sec, True, x0), self.plane(sec, False, x0)
        upper = lower = None
        if other is None:
            upper = (texture, z(True, piece.start))
        else:
            top, bottom = ([other.z(up, p) - self.eye for p in piece.points] for up in (True, False))
            opening = [top, bottom]
            top, bottom = ([mine if abs(their - mine) < 1e-6 else their for their, mine in zip(*e)]
                           for e in ((top, ceiling), (bottom, floor)))
            if sec.sky and other.sky:
                top = ceiling
            if piece.middle(top) < piece.middle(floor):                 # a pit: its ceiling is below this floor
                top = floor
            if any(t < c for t, c in zip(top, ceiling)):
                upper = (sec.lintel, other.z(True, piece.start))        # pegged to the opening
            if piece.middle(bottom) > piece.middle(floor):
                lower = (sec.step, other.z(False, piece.start))
            else:
                bottom = floor
            if not grate:                                               # the same plane goes on
                same = [abs(t - c) < 1e-6 for t, c in zip(opening[0], ceiling)]
                if all(same) and self.plane(other, True, x0) == ceiling_words or sec.sky and other.sky:
                    ceiling_words = None
                same = [abs(t - c) < 1e-6 for t, c in zip(opening[1], floor)]
                if all(same) and self.plane(other, False, x0) == floor_words:
                    floor_words = None
            if not (ceiling_words or floor_words):
                return
        if other is None:
            edges = [("solid", ceiling, floor)]
        else:
            edges = [("top", ceiling, top)] * bool(ceiling_words) + [("bottom", bottom, floor)] * bool(floor_words)
        edges = [piece.edges(*e) for e in edges]
        parts = [(row, *part) for row, part in ((draw_spec.UPPER, upper), (draw_spec.LOWER, lower)) if part]
        piece.head(self.put, [p[1] for p in parts], any(e[0] in ("solid", "top", "bottom") for e in edges))
        for e in edges:
            self.put(*e)
        if edges[0][0] == "top_lines" and other is None:
            self.put("close")
        for name, words in (("ceiling", ceiling_words), ("floor", floor_words)):
            if words:
                self.put(name + "_slope" * (len(words) > 1), *words)
        for part, how, peg in parts:
            piece.texture(self.put, part, how, peg, sec.light)
        if grate and self.pic.is_open(piece.x0, piece.x1):
            later = [("window",)]
            piece.head(lambda *c: later.append(c), [grate], False)
            peg = min(room.z(True, piece.start) for room in (sec, other))      # the same from both sides
            piece.texture(lambda *c: later.append(c), draw_spec.OPEN, grate, peg, sec.light, masked=True)
            self.put("later", piece.columns, later)

    # -- things drawn after the walls -------------------------------------------------
    def sprites(self, sector, wx0, wx1):
        v, todo = self.view, []
        for sp in sector.sprites:
            x, z = self.camera((sp["x"], sp["y"]))
            if z >= NEAREST:
                todo.append((z, x, sp))
        for z, x, sp in sorted(todo, key=lambda e: e[0]):
            half = sp["width"] / 2
            sx0, sx1 = (v.w / 2 + (x + e) / z * v.fx for e in (-half, half))
            x0, x1 = max(math.ceil(sx0 - 0.5), wx0), min(math.ceil(sx1 - 0.5), wx1)
            if x1 <= x0 or not self.pic.is_open(x0, x1):
                continue
            s = min(int(MAX_SCALE), int(v.scale(z)))
            cols, rows = sp["texels"]
            du = cols / (sx1 - sx0)
            shade = min(7, sector.light + int(z / v.shade_depth)) + 1
            base = sp.get("base", sector.z(False, (sp["x"], sp["y"]))) - self.eye
            top, bottom = word16(base + sp["height"]), word16(base)
            seen = draw_spec.hi(top, s) - draw_spec.hi(bottom, s)       # rows, some perhaps off the picture
            step = rows * 256 // max(1, seen)           # so rows are up to one off
            slot, bank = sp["tex"] & 0xF000, sp["tex"] & 0x7F
            at = sp.get("at", (0, 0))                   # first column and row in the slot
            self.put("later", x0 | (x1 - x0) << 8, [(
                "sprite", top, bottom, s, max(1, step), at[0] * 256 + int((x0 + 0.5 - sx0) * du * 256),
                min(65535, int(du * 256)), slot | at[1], shade | bank << 8)])

    def hides(self, one, two):
        """Whether a picture hides another: it is on the viewer's side of the line through the other."""
        def side(p, a, b):
            return (b[0] - a[0]) * (p[1] - a[1]) - (b[1] - a[1]) * (p[0] - a[0])
        (a, b), (c, d) = one[:2], two[:2]
        eye = side((self.x, self.y), c, d)
        if min(side(a, c, d) * eye, side(b, c, d) * eye) >= 0:
            return True
        eye = side((self.x, self.y), a, b)
        return max(side(c, a, b) * eye, side(d, a, b) * eye) <= 0

    def pictures(self, sector, wx0, wx1):
        """Flat pictures on the walls, as wide and as high as their 64 texels, the nearest first."""
        order = []
        for new in sector.pictures:
            at = next((i for i, old in enumerate(order) if self.hides(new, old) and not self.hides(old, new)), len(order))
            order.insert(at, new)
        for a, b, z0, z1, how in order:
            length = math.dist(a, b)
            # They show texels 0.3 to 63.7, or rounding would sometimes show the opposite edge
            m = 1 - 2 * MARGIN / 64
            how = Skin(how.slot, how.down * m, how.across * m, how.x + math.copysign(MARGIN, how.across), how.y + MARGIN,
                       flip=how.flip)
            for piece in self.project(a, b, 0, length, wx0, wx1):
                if not self.pic.is_open(piece.x0, piece.x1):
                    continue
                later = [("window",)]
                put = lambda *c: later.append(c)                        # noqa: B023, E731
                piece.head(put, [how], True)
                put(*piece.edges("solid", [z1 - self.eye] * 2, [z0 - self.eye] * 2))
                piece.texture(put, draw_spec.UPPER, how, z1, sector.light, masked=True)
                self.put("later", piece.columns, later)


class Piece:
    """Columns x0 to x1 - 1 of a projected side. A piece nearer than the scale can express is
    drawn farther away and as much larger; that is exact in its middle column."""

    def __init__(self, walker, ends, start, x0, x1):
        self.walker, self.x0, self.x1, self.columns = walker, x0, x1, x0 | (x1 - x0) << 8
        (self.sx0, self.s0, self.u0, p0), (self.sx1, self.s1, self.u1, p1) = ends
        self.points, self.start = (p0, p1), start       # textures hang from the height at the start
        self.first, self.last = (min(max(self.scale(x), MIN_SCALE), MAX_SCALE) for x in (x0, x1 - 1))
        self.step = (self.last - self.first) / max(1, x1 - x0 - 1)
        self.larger = max(1.0, self.scale((x0 + x1 - 1) / 2) / MAX_SCALE)

    def along(self, a, b, x):
        """At the centre of a column, a value that is a and b at the ends and linear on screen."""
        return a + (b - a) * (x + 0.5 - self.sx0) / (self.sx1 - self.sx0)

    def scale(self, x):
        return self.along(self.s0, self.s1, x)

    def middle(self, heights):
        """The height in the middle column of one that is given at both ends."""
        x = (self.x0 + self.x1 - 1) / 2
        return self.along(heights[0] * self.s0, heights[1] * self.s1, x) / self.scale(x)

    def head(self, put, skins, flat):
        """The first command of the piece. All its textures share u*s/64, so they must agree on
        the texels per unit across; whole texels are added by each part."""
        scale = (*fixed(self.first), *fixed(self.step))
        if not skins:
            put("plain", self.columns, *scale) if flat else put("bare", self.columns)
            return
        k, x = skins[0].across, skins[0].x
        texel = [k * u + x for u in (self.u0, self.u1)]
        self.origin = math.floor(texel[0 if self.s0 >= self.s1 else 1])     # the nearer end
        uz0, uz1 = ((t - self.origin) * s / 64 for t, s in zip(texel, (self.s0, self.s1)))
        at = [self.along(uz0, uz1, x) * s / self.scale(x)
              for x, s in ((self.x0, self.first), (self.x1 - 1, self.last))]
        if max(map(abs, at)) > 32700 or any(t.across != k or t.x != x for t in skins):
            raise ValueError("a wall texture is too dense, or two parts of a wall differ")
        put("wall", self.columns, *scale, *fixed(at[0]), *fixed((at[1] - at[0]) / max(1, self.x1 - self.x0 - 1)))

    def edges(self, name, upper, lower):
        """The two edges of a part, from their heights above the eye at both ends of the side."""
        if upper[0] == upper[1] and lower[0] == lower[1] and self.larger == 1:
            low = min(upper[0], lower[0]) if name != "bottom" else lower[0]
            high = upper[0] if name != "bottom" else max(upper[0], lower[0])
            high, low = (min(max(h, -HIGHEST), HIGHEST) for h in (high, low))
            return (name, word16(high), word16(low))
        out = []
        for h in (upper, lower):
            rows = []
            for x in (self.x0, self.x1 - 1):
                y = self.along(h[0] * self.s0, h[1] * self.s1, x) / 4096
                rows.append(min(max(self.walker.pic.horizon + 65535 / 65536 - y, -32000), 32000))
            out += [*fixed(rows[0]), *fixed((rows[1] - rows[0]) / max(1, self.x1 - self.x0 - 1))]
        return ("top_lines" if name == "solid" else name + "_lines", *out)

    def texture(self, put, part, how, peg, light, masked=False):
        w = self.walker
        k = min(32767, max(2048, round(how.down * 16384 / self.larger)))
        if not 0.125 <= how.down <= 2:
            raise ValueError("a texture is too dense or too large")
        v_eye = int(round(4 * ((peg - w.eye) * how.down + how.y) - w.pic.horizon / 256)) & 0xFF
        words = (light << w.view.light_shift | self.origin & 63, v_eye << 8 | w.pic.horizon,
                 k, min(32767, (1 << 26) // k), w.word(how.slot))
        kind = "_".join(["masked"] * masked + ["flipped"] * how.flip)
        put(kind, part, *words) if kind else put({draw_spec.UPPER: "upper", draw_spec.LOWER: "lower"}[part], *words)
