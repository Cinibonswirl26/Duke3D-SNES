# SPDX-License-Identifier: GPL-2.0-or-later
"""Turn a small sector map and a camera into the piece list that the GSU draws.

This is the host-side stand-in for the 3D geometry stage (milestone M4). Sectors
are convex polygons with corners listed clockwise. Walls shared by two sectors
become openings automatically.
"""
import math

import tables


class Sector:
    def __init__(self, points, floor, ceiling, light=0, floor_ramp=3, ceiling_ramp=0,
                 wall=0, step=None, lintel=None, sky=False, water=False, walls=()):
        """wall/step/lintel: texture slots for solid walls, rises in floor, drops in ceiling.
        walls: {edge index: texture} overrides."""
        self.points = [tuple(map(float, p)) for p in points]
        self.floor, self.ceiling, self.light = floor, ceiling, light
        self.floor_ramp, self.ceiling_ramp = floor_ramp, ceiling_ramp
        self.sky, self.water = sky, water
        self.wall, self.step = wall, wall if step is None else step
        self.lintel = wall if lintel is None else lintel
        self.own = dict(walls)
        self.sprites = []
        self.sides = []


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
                        parts.append((lo, hi, b))
            at = 0.0
            for lo, hi, b in sorted(parts, key=lambda e: e[0]) + [(length, length, None)]:
                for u0, u1, other in ((at, lo, None), (lo, hi, b)):
                    if u1 - u0 > 0.01:
                        ends = [(p[0] + d[0] * u, p[1] + d[1] * u) for u in (u0, u1)]
                        a.sides.append((*ends, u0, u1, other, a.own.get(i, a.wall)))
                at = hi


MIN_SCALE, MAX_SCALE = 129.0, 32700.0


def contains(sector, x, y):
    pts = sector.points
    return all((q[0] - p[0]) * (y - p[1]) - (q[1] - p[1]) * (x - p[0]) <= 1e-6
               for p, q in zip(pts, pts[1:] + pts[:1]))


def fixed(v):
    v = int(round(v * 65536)) & 0xFFFFFFFF
    return v & 0xFFFF, v >> 16


class Walker:
    def __init__(self, view, sectors, picture, texture_word):
        """texture_word: function slot -> slot << 12 | bank, as used in the list."""
        self.view, self.sectors, self.pic, self.tex = view, sectors, picture, texture_word
        self.out = []

    def walk(self, x, y, eye, angle, horizon, phase=0):
        """Return the list for a camera; the picture object is left fully drawn."""
        self.x, self.y, self.eye, self.phase = x, y, eye, phase
        self.cos, self.sin = math.cos(angle), math.sin(angle)
        self.out, self.saved = [], []
        self.pic.clear(horizon)
        home = next(s for s in self.sectors if contains(s, x, y))
        self.visit(home, 0, self.view.w, 0, None)
        for s in reversed(self.saved):
            self.pic.sprite(*s)
        return self.out + [0]

    def camera(self, p):
        dx, dy = p[0] - self.x, p[1] - self.y
        return dx * self.sin - dy * self.cos, dx * self.cos + dy * self.sin    # right, forward

    def flat(self, sector, ceiling, x0):
        height = (sector.ceiling if ceiling else sector.floor) - self.eye
        ramp = sector.ceiling_ramp if ceiling else sector.floor_ramp
        light = sector.light
        if ceiling and sector.sky:
            cls, light = tables.SKY, 0
        elif not ceiling and sector.water:
            cls = tables.WATER + self.phase % tables.WATER_PHASES
        else:
            cls = tables.plane_class(height)
        return (light - ramp * 16) & 0xFF | tables.page(cls, x0 & 1) << 8

    def visit(self, sector, wx0, wx1, depth, came_from):
        if depth > 24:
            return
        self.sprites(sector, wx0, wx1)
        for a, b, u0, u1, other, texture in sector.sides:
            if other is came_from and other is not None:
                continue
            span = None
            for piece in self.project(a, b, u0, u1, wx0, wx1):
                x0, x1 = piece[:2]
                if self.pic.is_open(x0, x1):
                    self.emit(sector, other, texture, *piece)
                    span = (min(x0, span[0]), max(x1, span[1])) if span else (x0, x1)
            if other and span and self.pic.is_open(*span):
                self.visit(other, *span, depth + 1, sector)

    def project(self, a, b, u0, u1, wx0, wx1):
        """Clip and project one side. Returns up to three pieces: where the side is
        closer than the scale can express (an opening the viewer stands in), a
        separate piece with the largest scale is used."""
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
            ends.append((v.w / 2 + x / z * v.fx, v.scale(z), u0 + (u1 - u0) * t))
        (sx0, s0, ua), (sx1, s1, ub) = ends
        x0, x1 = max(math.ceil(sx0 - 0.5), wx0), min(math.ceil(sx1 - 0.5), wx1)
        if x1 <= x0:
            return []
        ds = (s1 - s0) / (sx1 - sx0)
        org = ua if s0 >= s1 else ub                # measure u from the nearer end
        uz0, uz1 = (ua - org) * s0 / 32, (ub - org) * s1 / 32
        duz = (uz1 - uz0) / (sx1 - sx0)
        at = lambda x: s0 + ds * (x + 0.5 - sx0)                        # noqa: E731
        near_cols = [x for x in range(x0, x1) if at(x) > MAX_SCALE]
        cuts = [x0, x1]
        if near_cols:
            cuts = sorted({x0, near_cols[0], near_cols[-1] + 1, x1})
        out = []
        for a0, a1 in zip(cuts, cuts[1:]):
            first, last = (min(max(at(x), MIN_SCALE), MAX_SCALE) for x in (a0, a1 - 1))
            step = (last - first) / max(1, a1 - a0 - 1)
            out.append((a0, a1, first, step, uz0 + duz * (a0 + 0.5 - sx0), duz, org))
        return out

    def emit(self, sec, other, texture, x0, x1, s, ds, uz, duz, u_org):
        eye = self.eye
        height = lambda h: int(round(16 * (h - eye)))                    # noqa: E731
        ceiling, floor = height(sec.ceiling), height(sec.floor)
        ceiling_word, floor_word = self.flat(sec, True, x0), self.flat(sec, False, x0)
        upper = lower = None
        if other is None:
            top = bottom = floor
            upper = (texture, sec.ceiling)
        else:
            top = min(ceiling, height(other.ceiling))
            bottom = max(floor, height(other.floor))
            top = max(top, bottom)
            if sec.sky and other.sky:
                top = ceiling
            elif top < ceiling:
                upper = (sec.lintel, other.ceiling)         # pegged to the opening
            if bottom > floor:
                lower = (sec.step, other.floor)
            far = min(s, s + ds * (x1 - x0 - 1)) >= 256
            if far and top == ceiling and self.flat(other, True, x0) == ceiling_word:
                ceiling = top = 32767                       # the same ceiling goes on
                ceiling_word = 0
            if far and bottom == floor and self.flat(other, False, x0) == floor_word:
                floor = bottom = -32768
                floor_word = 0
        w = [1, x0 | (x1 - x0) << 8, *fixed(s), fixed(ds)[0]]
        w += [h & 0xFFFF for h in (ceiling, top, bottom, floor)]
        w += [fixed(ds)[1], ceiling_word, floor_word]
        if upper or lower:
            w += [1, *fixed(uz), *fixed(duz)]
            for part in (upper, lower):
                if not part:
                    w.append(0)
                    continue
                slot, peg = part
                v_eye = int(round(4 * (peg - eye))) & 0xFF
                w += [self.tex(slot), sec.light << 10 | int(round(16 * u_org)) & 0x3FF,
                      v_eye << 8 | self.pic.horizon]
        else:
            w.append(0)
        self.out += w
        self.pic.wall_piece(w)

    def sprites(self, sector, wx0, wx1):
        v, todo = self.view, []
        for sp in sector.sprites:
            x, z = self.camera((sp["x"], sp["y"]))
            if z >= 24:
                todo.append((z, x, sp))
        for z, x, sp in sorted(todo, key=lambda e: e[0]):
            half = sp["width"] / 2
            sx0, sx1 = (v.w / 2 + (x + e) / z * v.fx for e in (-half, half))
            x0, x1 = max(math.ceil(sx0 - 0.5), wx0), min(math.ceil(sx1 - 0.5), wx1)
            if x1 <= x0 or not self.pic.is_open(x0, x1):
                continue
            s = min(32700, int(v.scale(z)))
            cols = sp["texels"][0]
            du = cols / (sx1 - sx0)
            step = sp["texels"][1] / sp["height"] * z / v.fy
            shade = min(7, sector.light + int(z / v.shade_depth)) + 1
            base = sp.get("base", sector.floor) - self.eye
            w = [0x8000, x0 | (x1 - x0) << 8, int(16 * (base + sp["height"])) & 0xFFFF,
                 int(16 * base) & 0xFFFF, s, max(1, int(step * 256)),
                 int((x0 + 0.5 - sx0) * du * 256), int(du * 256), sp["tex"], shade]
            self.out += w
            self.saved.append(self.pic.save_window(w))
