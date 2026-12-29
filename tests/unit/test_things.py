# SPDX-License-Identifier: GPL-2.0-or-later
"""See-through walls, flat pictures, sprites, sky, water and sloping floors against exact rays.

Random groups of rooms are drawn with textures that spell out their number, column and row, and
with gradients that spell out their class and row. Rays, written without the code of portal.py,
list what lies in each pixel from front to back; the picture must show the first thing on that
list that is not transparent there. Each of the short tests below shows an error that this found."""
import collections
import functools
import math
import pathlib
import random
import sys
import unittest

import numpy as np

ROOT = pathlib.Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT / "tools"))
import draw_spec  # noqa: E402
import portal  # noqa: E402
import tables  # noqa: E402
from portal import Sector, Skin  # noqa: E402

SHAPES = dict(tall=(56, 128.0, 256.0), wide=(64, 512 / 7, 2048 / 7))    # focal columns, rows; depth of a step of shade
TEXEL, NORTH = np.arange(32768), math.pi / 2
PATTERNS = [lambda c, r: 0 * c + 0 * r == 0, lambda c, r: (c >> 3) + (r >> 3) & 1 == 0,
            lambda c, r: 0 * c + r & 16 == 0, lambda c, r: 0 * r + c & 16 == 0]     # which texels are opaque
Layer = collections.namedtuple("Layer", "kind valid depth slot u v du dv flip pattern room", defaults=[None] * 8)


def word(slot):
    return (slot & 7) << 12 | slot >> 3


def draw(shape, rooms, x, y, eye, angle, horizon, see=None):
    """What each pixel shows: slot (0: floor or ceiling), texture column and row, or gradient row
    and class, and its colour. see: {slot: which of PATTERNS}"""
    portal.link(rooms)
    view = tables.View(shape)
    pic, out = draw_spec.Picture(view, lambda bank: TEXEL * 0 + 100), {}
    commands = portal.Walker(view, rooms, pic, word).walk(x, y, eye, angle, horizon)
    for what in ("colour", "slot", "col", "row"):
        @functools.cache
        def bank(n, what=what):
            slots, col, row = range(n * 8, n * 8 + 8), np.arange(64)[:, None], np.arange(64)
            texels = [100 + 0 * (col + row) + dict(colour=0, slot=slot, col=col, row=row)[what] for slot in slots]
            seen = [PATTERNS[(see or {}).get(slot, 0)](col, row) for slot in slots]
            return np.where(seen, texels, 0).astype(np.uint8).reshape(-1)
        pic.rom = bank
        k = np.arange(tables.CLASSES * 512)
        pic.gradient = dict(col=k & 255, row=k >> 9).get(what, 0 * k).astype(np.uint8)
        out[what] = pic.draw(horizon, commands).astype(int)
    for what in ("slot", "col", "row"):
        out[what] = out[what] - out["colour"] & 255
    out["once"] = (pic.painted[1:] == 1).all()
    return out


# -- exact rays ---------------------------------------------------------------------
def z(room, up, p):
    h, g = (room.ceiling, room.ceiling_slope) if up else (room.floor, room.floor_slope)
    return h + g[0] * (p[0] - room.hinge[0]) + g[1] * (p[1] - room.hinge[1])


def cross(a, b):
    return a[0] * b[1] - a[1] * b[0]


def less(a, b):
    return a[0] - b[0], a[1] - b[1]


def edges(room):
    return list(zip(room.points, room.points[1:] + room.points[:1]))


def inside(room, p, slack=1e-9):
    return all(cross(less(b, a), less(p, a)) <= slack for a, b in edges(room))


def meet(o, d, a, b):
    """Depth at which the ray o + t d meets the line a b, units from a, and that per unit of a turn of d."""
    e = less(b, a)
    t = cross(less(a, o), e) / (cross(d, e) or 1e-30)
    return t, cross(less(a, o), d) / (cross(d, e) or 1e-30) * math.hypot(*e)


def front(d, a, b):
    """The ray leaves a clockwise room through a b, or looks at the front of a picture."""
    return cross(less(b, a), d) > 0


def trace(shape, rooms, x, y, eye, angle, horizon, see, column, rows):
    """The layers in the pixels of a column, front to back, up to the first solid ones."""
    (fx, fy, _), o = SHAPES[shape], (x, y)
    ahead, right = (math.cos(angle), math.sin(angle)), (math.sin(angle), -math.cos(angle))
    aim = lambda at: tuple(a + r * (at + 0.5 - fx) / fx for a, r in zip(ahead, right))      # noqa: E731
    d, rise, out = aim(column), (horizon - rows) / fy, []

    def textured(kind, valid, how, a, b, peg):
        t, along = meet(o, d, a, b)
        size = abs(meet(o, aim(column + 0.5), a, b)[1] - meet(o, aim(column - 0.5), a, b)[1]) * abs(how.across)
        return Layer(kind, valid, t, how.slot, along * how.across + how.x, (peg - eye - rise * t) * how.down + how.y,
                     size, t / fy * how.down, how.flip, (see or {}).get(how.slot))

    open_, last, room = np.ones(rows.shape, bool), None, next(r for r in rooms if inside(r, o, 1e-6))
    while open_.any():
        t, i = min((meet(o, d, a, b)[0], i) for i, (a, b) in enumerate(edges(room)) if front(d, a, b))
        (a, b), p, h = edges(room)[i], (x + d[0] * t, y + d[1] * t), eye + rise * t
        things = []
        for s in room.sprites:
            away = less((s["x"], s["y"]), o)
            depth, left = cross(right, away), away[0] * right[0] + away[1] * right[1] - s["width"] / 2
            at, (w, n), (u0, v0) = (column + 0.5 - fx) / fx * depth - left, s["texels"], s["at"]
            v = (s["base"] + s["height"] - eye - rise * depth) / s["height"] * n
            if depth >= 24 and 0 <= at < s["width"]:        # one that sticks out through a wall is drawn over it
                things.append((min(depth, t - 5), Layer(
                    "sprite", open_ & (v >= 0) & (v < n), depth, s["slot"], at / s["width"] * w + u0, v + v0,
                    depth / fx / s["width"] * w, depth / fy / s["height"] * n, False, see[s["slot"]])))
        for a2, b2, low, high, how in room.pictures:
            depth, along = meet(o, d, a2, b2)
            if front(d, a2, b2) and depth > 0 and 0 <= along < math.dist(a2, b2):
                on = (eye + rise * depth <= high) & (eye + rise * depth > low)
                things.append((depth, textured("picture", open_ & on, how, a2, b2, high)))
        out += [thing for _, thing in sorted(things, key=lambda e: e[0])]
        beyond = (p[0] + d[0] * 1e-7, p[1] + d[1] * 1e-7)
        other = next((r for r in rooms if r not in (room, last) and inside(r, beyond)), None)
        grate = other and next((how for r in (room, other) for j, how in r.grates.items()
                                if abs(cross(less(p, edges(r)[j][0]), less(*edges(r)[j]))) < 1e-3), None)
        both = bool(other) and room.sky and other.sky           # between two skies there is no wall above
        up, down = (h >= z(room, True, p)) & (not both or bool(grate)), h <= z(room, False, p)
        out += [Layer("ceiling", open_ & up, t, room=room), Layer("floor", open_ & down & ~up, t, room=room)]
        open_ = open_ & ~up & ~down
        if not other:
            return out + [textured("wall", open_, room.own.get(i, room.wall), a, b, z(room, True, a))]
        up, down = (h >= z(other, True, p)) & (not both), h <= z(other, False, p)
        out += [textured("lintel", open_ & up, room.lintel, a, b, z(other, True, a)),
                textured("step", open_ & down & ~up, room.step, a, b, z(other, False, a))]
        open_ = open_ & ~up & ~down
        if grate:                       # hangs from the lower ceiling, the same from both sides
            out.append(textured("grate", open_, grate, a, b, min(z(room, True, a), z(other, True, a))))
        room, last = other, room
    return out


def off(texel, exact, size):
    """How far a point is from a texel, in texels or, if they are smaller, in pixels."""
    return (np.abs((texel + 0.5 - exact + 32) % 64 - 32) - 0.5) / min(max(size, 1), 64)


# -- random rooms --------------------------------------------------------------------
def split(rng, poly):
    """Cut a convex polygon in two."""
    c, turn = [sum(p[k] for p in poly) / len(poly) + rng.uniform(-60, 60) for k in (0, 1)], rng.uniform(0, 7)
    side = [(p[0] - c[0]) * math.cos(turn) + (p[1] - c[1]) * math.sin(turn) for p in poly]
    parts = [], []
    for p, q, s, t in zip(poly, poly[1:] + poly[:1], side, side[1:] + side[:1]):
        parts[s < 0].append(p)
        if s * t < 0:
            for part in parts:
                part.append(tuple(a + (b - a) * s / (s - t) for a, b in zip(p, q)))
    return parts


def scene(rng, shape):
    """Rooms with everything in them, their see-through slots, and a camera."""
    turn, slots, see = rng.uniform(0, 7), iter(range(1, 128)), {}
    cells = [[(500 * math.cos(turn - k * math.pi / 3), 500 * math.sin(turn - k * math.pi / 3)) for k in range(6)]]
    while len(cells) < 6:
        poly = cells.pop(rng.randrange(len(cells)))
        parts = split(rng, poly)
        area = [sum(cross(q, p) for p, q in zip(c, c[1:] + c[:1])) for c in parts]
        short = [math.dist(p, q) for c in parts for p, q in zip(c, c[1:] + c[:1])]
        cells += parts if min(area) > 20000 and min(short) > 40 else [poly]

    def skin(pattern=None, **how):
        slot = next(slots)
        if pattern is not None:
            see[slot] = pattern
        how = dict(down=rng.uniform(0.13, 1.5), across=rng.uniform(0.13, 1.9), x=rng.uniform(0, 64),
                   y=rng.uniform(0, 64)) | how
        return Skin(slot, mirror=rng.random() < 0.3, flip=rng.random() < 0.3, **how)

    rooms = []
    for i, points in enumerate(cells):
        middle = [sum(p[k] for p in points) / len(points) for k in (0, 1)]
        slopes = [(rng.uniform(-0.3, 0.3), rng.uniform(-0.3, 0.3)) if rng.random() < 0.5 else (0, 0) for _ in "ab"]
        kw = rng.choice([{}, {}, {}, dict(sky=True), dict(sky=True), dict(water=True)])
        step = skin()
        room = Sector(points, rng.choice([0, 0, rng.uniform(-30, 30)]), rng.uniform(110, 200), light=rng.randrange(8),
                      floor_ramp=1 + i, ceiling_ramp=15 if "sky" in kw else 8 + i, wall=skin(), step=step,
                      lintel=skin(across=abs(step.across), x=step.x), floor_slope=slopes[0], ceiling_slope=slopes[1],
                      hinge=middle, **kw,
                      grates={k: skin(rng.randrange(4)) for k in range(len(points)) if rng.random() < 0.4})
        room.lintel.across = step.across
        gap = min(z(room, True, p) - z(room, False, p) for p in points)
        if gap < 60 or kw:
            room.floor_slope = room.ceiling_slope = (0, 0)
        for a, b in edges(room):
            if rng.random() < 0.7:
                size, wide = math.dist(a, b), rng.uniform(34, 38)
                e, at = [c / size for c in less(b, a)], rng.uniform(1, size - wide - 1)
                ends = [(a[0] + e[0] * u + e[1] / 2, a[1] + e[1] * u - e[0] / 2) for u in (at, at + wide)]
                low = max(z(room, False, p) for p in ends) + rng.uniform(0, 10)
                if low + 34 < min(z(room, True, p) for p in ends):
                    how = skin(rng.randrange(4), down=64 / 34, across=64 / wide, x=0, y=0)
                    room.pictures.append((*ends, low, low + 34, how))
        for _ in range(rng.randrange(5)):
            part = [rng.random() for _ in points]
            x, y = (sum(p[k] * w for p, w in zip(points, part)) / sum(part) for k in (0, 1))
            texels, slot = [rng.randint(8, 64) for _ in "xy"], next(slots)
            see[slot] = rng.randrange(4)
            room.sprites.append(dict(
                x=x, y=y, width=rng.uniform(16, 64), height=rng.uniform(16, 64), texels=texels, slot=slot,
                tex=word(slot), base=z(room, False, (x, y)) + rng.choice([0, rng.uniform(-10, 40)]),
                at=[rng.randint(0, 64 - n) for n in texels]))
        rooms.append(room)
    home = rooms[0]
    while True:
        part = [rng.random() ** 3 for _ in home.points]
        x, y = (sum(p[k] * w for p, w in zip(home.points, part)) / sum(part) for k in (0, 1))
        if min(abs(cross(less(b, a), less((x, y), a))) / math.dist(a, b) for a, b in edges(home)) > 17:
            break
    h, eye = tables.View(shape).h, z(home, False, (x, y)) + rng.uniform(20, 60)
    camera = (x, y, eye, rng.uniform(0, 7), rng.randint(h // 4, h * 3 // 4))
    return [home, *(r for r in rooms[1:] if rng.random() < 0.85)], see, camera


def rect(x0, y0, x1, y1):
    return [(x0, y0), (x0, y1), (x1, y1), (x1, y0)]


def one(*rooms, shape="tall", at=(0, 0), eye=44, angle=NORTH, see=None):
    """A simple view, the horizon in the middle: the picture and a function for the layers of a column."""
    h = tables.View(shape).h
    camera = (*at, eye, angle, h // 2)
    return (draw(shape, rooms, *camera, see),
            lambda column: trace(shape, rooms, *camera, see, column, np.arange(h) + 0.0))


class Things(unittest.TestCase):
    def test_random(self):
        """Order, holes, edges to a tenth of a row, texels to half a texel or pixel, gradient rows."""
        seen, wrong = collections.Counter(), []
        for case in range(300):
            rng, shape = random.Random(case), ("tall", "wide")[case % 2]
            rooms, see, camera = scene(rng, shape)
            (fx, fy, _), (x, y, eye, angle, horizon) = SHAPES[shape], camera
            got = draw(shape, rooms, *camera, see)
            self.assertTrue(got["once"], case)
            height, width = got["slot"].shape
            ahead, right = (math.cos(angle), math.sin(angle)), (math.sin(angle), -math.cos(angle))
            corners = [cross(less(p, (x, y)), ahead) / t * fx + fx - 0.5 for r in rooms for p in r.points
                       if (t := cross(right, less(p, (x, y)))) > 0]
            for column in range(case % 6, width, 6):
                if min(abs(c - column) for c in corners) < 0.01:
                    continue
                slot, col, row, colour = (got[k][:, column] for k in ("slot", "col", "row", "colour"))
                rows = np.arange(height) + np.array([0, -0.01, 0.01, -0.03, 0.03, -0.1, 0.1])[:, None]
                fits, hidden, behind = np.zeros(rows.shape, bool), np.zeros(rows.shape, bool), []
                layers = trace(shape, rooms, *camera, see, column, rows)
                for n in layers:
                    if n.room:
                        up, r = n.kind == "ceiling", n.room
                        flat, ramp = up and r.sky or not up and r.water, r.ceiling_ramp if up else r.floor_ramp
                        slope, high = r.ceiling_slope if up else r.floor_slope, z(r, up, (x, y)) - eye
                        shift, *ends = (fy * sum(g * (a + b * s) for g, a, b in zip(slope, ahead, right))
                                        for s in ((column + 0.5 - fx) / fx, -1, 1))
                        cls = (16 if up else 17) if flat else round(math.log2(min(max(abs(high), 8), 512) / 8) * 2.5)
                        row0 = 128 - horizon                        # if it leaves the page, see test_steep_slope
                        exact = min(ends) + row0 > 1 and max(ends) + row0 < 254 - height
                        match = (slot == 0) & (colour == (ramp * 16 - (0 if up and r.sky else r.light)) % 256)
                        # any class if this is nearly 0, otherwise one off: see test_gradient_while_turning
                        middle = sum(ends) / 2 + (-height if up else height) / 4
                        if exact:
                            match &= (abs(row - cls) <= any(slope) * (1 if abs(middle) > 8 else 16))
                            match &= abs(col - row0 - rows[0] - shift) < 0.75
                        maybe = sure = n.valid
                    else:
                        texel = 63 - row if n.flip else row
                        # sprites: see test_sprite_rows; walls nearer than the scale can express: up to 6 texels
                        reach = 1.2 if n.kind == "sprite" else 6 if n.depth < fy / 7.98 else 0.5
                        wide = 0.5 if n.kind == "sprite" else reach
                        match = (slot == n.slot) & (off(texel, n.v[0], n.dv) < reach)
                        across = off(col, n.u, n.du) < wide
                        # where a texture repeats, the column beside the right one, also round a group of four
                        turn = np.minimum(n.v % 64, -n.v % 64) / n.dv < (0 if n.kind == "sprite" else 2)
                        for step in (1, -1):
                            across = across | turn & (off(col // 4 * 4 + (col + step) % 4, n.u, n.du) < wide)
                        match = match & across
                        maybe = sure = n.valid
                        if n.pattern is not None:
                            u, v = (np.linspace(-r, r, k) * min(max(size, 1), 64)
                                    for r, k, size in ((wide, 5, n.du), (reach, 7, n.dv)))
                            c, t = np.floor(n.u + u).astype(int), np.floor(n.v[0] + v[:, None]).astype(int)
                            some = PATTERNS[n.pattern](c[:, None, None] & 63, (63 - t if n.flip else t) & 63)
                            maybe, sure = n.valid & (some.any((0, 1)) | turn), n.valid & some.all((0, 1)) & ~turn
                    new = (maybe & ~hidden & match).any(0) & ~fits.any(0)
                    seen[n.kind] += new.sum()
                    for k, was in behind:
                        seen[f"{n.kind} through {k}"] += (new & was).sum()
                    if n.pattern is not None:
                        behind.append((n.kind, n.valid[0]))
                    fits |= maybe & ~hidden & match
                    hidden |= sure
                wrong += [(case, shape, column, int(r)) for r in np.flatnonzero(~fits.any(0))]
        print(f"{sum(v for k, v in seen.items() if ' ' not in k)} pixels: {dict(seen)}", file=sys.stderr)
        for pair in ("grate through grate", "sprite through grate", "picture through grate", "grate through sprite",
                     "sprite through sprite", "wall through picture", "picture", "step", "lintel"):
            self.assertGreater(seen[pair], 200, pair)
        self.assertEqual(len(wrong), 0, wrong[:9])

    def test_near(self):
        """Grates and pictures 10 to 16 units from the viewer, cut by the edge of the screen: up to 6 texels off."""
        for shape, turn, gap in ((s, t, g) for s in SHAPES for t in (0.3, 0.8, 1.57) for g in (10, 13, 16)):
            grate, sign = Skin(2, 1, 1), Skin(3, 1.6, 1.6, flip=True)
            rooms = (Sector(rect(-200, -99, gap, 200), 0, 100, wall=1, grates={2: grate}),
                     Sector(rect(gap, -99, 200, 200), 0, 100, wall=4))
            rooms[0].pictures = [((gap - 0.5, 50), (gap - 0.5, 10), 20, 60, sign)]
            got, layers = one(*rooms, shape=shape, angle=NORTH - turn, see={2: 1})
            for column in range(0, got["slot"].shape[1], 3):
                for n in layers(column):
                    if n.kind in ("grate", "picture"):
                        rows = np.flatnonzero(n.valid & (got["slot"][:, column] == n.slot))
                        texel = got["row"][rows, column]
                        self.assertLess(off(63 - texel if n.flip else texel, n.v[rows], n.dv).max(initial=0), 6)
                        self.assertLess(off(got["col"][rows, column], n.u, n.du).max(initial=0), 6)

    def test_sky_beside_sky(self):
        """No wall above the opening, and the higher wall behind it shows."""
        got, _ = one(Sector(rect(-99, -50, 99, 100), 0, 60, sky=True, ceiling_ramp=15, wall=1, lintel=2),
                     Sector(rect(-99, 100, 99, 200), 0, 50, sky=True, ceiling_ramp=15, wall=3, lintel=4),
                     Sector(rect(-99, 200, 99, 300), 0, 150, sky=True, ceiling_ramp=15, wall=5))
        self.assertEqual(sorted(set(got["slot"][:, 56])), [0, 5])
        self.assertEqual(np.flatnonzero(got["slot"][:, 56])[0], math.ceil(64 - 106 * 128 / 300))

    def test_mirrored_and_upside_down(self):
        for how, sign in ((dict(), (1, 1)), (dict(mirror=True), (-1, 1)), (dict(flip=True), (1, -1))):
            got, _ = one(Sector(rect(-30, -50, 30, 100), 0, 60, wall=Skin(1, 0.5, 0.5, **how)))
            across, down = np.diff(got["col"][64, 40:72]), np.diff(got["row"][50:78, 56])
            self.assertEqual((np.sign(np.median(across[across != 0])), np.sign(np.median(down[down != 0]))), sign)

    def test_picture_edges(self):
        """The first and last row of a picture never show the texels of its opposite edge."""
        wrong = []
        for shape, distance in ((s, d) for s in SHAPES for d in range(24, 300, 3)):
            room = Sector(rect(-300, -99, 300, distance + 0.5), 0, 128, wall=1)
            room.pictures = [((-32, distance), (32, distance), 40, 104, Skin(2))]
            got, layers = one(room, shape=shape, at=(3, 0))
            column = got["slot"].shape[1] // 2
            rows = np.flatnonzero(got["slot"][:, column] == 2)
            v = next(n.v for n in layers(column) if n.kind == "picture")
            wrong += [(shape, distance, int(r)) for r in rows if abs(got["row"][r, column] + 0.5 - v[r]) > 32]
        self.assertEqual(len(wrong), 0, wrong[:5])

    def test_sprite_rows(self):
        """The rows of a sprite are at most one pixel off: its first and last always show, however it lies."""
        worst = (0,)
        for shape, distance in ((s, d) for s in SHAPES for d in range(25, 400, 7)):
            room = Sector(rect(-400, -99, 400, 500), 0, 200, wall=1)
            room.sprites = [dict(x=0, y=distance, width=96, height=96, base=0, texels=(64, 64), at=(0, 0), slot=2,
                                 tex=word(2))]
            got, layers = one(room, shape=shape, see={2: 0})
            column = got["slot"].shape[1] // 2
            n = next(n for n in layers(column) if n.kind == "sprite")
            rows = np.flatnonzero(got["slot"][:, column] == 2)
            worst = max(worst, (off(got["row"][rows, column], n.v[rows], n.dv).max(), shape, distance))
        self.assertLess(worst[0], 1.01, worst)

    def test_room_below_the_floor(self):
        """A wall that goes down to the ceiling of a room wholly below ends at the floor in front of it."""
        got, _ = one(Sector(rect(-99, -50, 99, 100), 0, 100, wall=1),
                     Sector(rect(-99, 100, 99, 200), -80, -20, wall=2))
        self.assertEqual(np.flatnonzero(got["slot"][:, 56])[-1], math.floor(64 + 44 * 128 / 100))

    def test_edges_near_the_viewer(self):
        """A level edge nearer than the scale can express still slopes on the screen."""
        got, _ = one(Sector(rect(-99, -99, 10, 200), 0, 100, wall=1, step=2),
                     Sector(rect(10, -99, 99, 200), 40, 100, wall=1))
        for column in range(70, 112):
            row = np.flatnonzero(got["slot"][:, column] == 2)[0]
            self.assertLess(abs(row - (64 + 4 * 128 * (column + 0.5 - 56) / 56 / 10)), 2, column)

    def test_legal_scenes(self):
        """None of these reaches a limit."""
        slope = dict(floor_slope=(-0.2, 0), floor_ramp=1)
        speck = Sector(rect(-99, -50, 99, 4000), 0, 100)
        speck.sprites = [dict(x=x, y=3500, width=8, height=8, base=40, texels=(64, 64), tex=0)
                         for x in range(-90, 90, 7)]
        for name, *rooms in (
                ("one slope, two hinges", Sector(rect(-100, -50, 100, 100), 0, 150, **slope),
                 Sector(rect(-100, 100, 100, 200), -12.8, 140, hinge=(64, 0), **slope)),
                ("a wall that ends beyond the far limit", Sector(rect(-128, -50, 128, 5000), 0, 100)),
                ("1.99 texels per unit", Sector(rect(-300, -50, 300, 100), 0, 100, wall=Skin(1, across=1.99))),
                ("a sky 2,100 units up", Sector(rect(-99, -50, 99, 100), 0, 2100, sky=True)),
                ("small and far sprites", speck)):
            for shape in SHAPES:
                with self.subTest(name, shape=shape):
                    view = tables.View(shape)
                    portal.link(rooms)
                    pic = draw_spec.Picture(view, lambda bank: TEXEL.astype(np.uint8))
                    out = portal.Walker(view, rooms, pic, word).walk(0, 0, 44, NORTH, view.h // 2)
                    words = draw_spec.pack(out, {name: i for i, name in enumerate(draw_spec.COMMANDS)})
                    self.assertLess(max(words), 65536)

    def test_gradient_while_turning(self):
        """A sloping floor keeps its class while the viewer turns."""
        classes = collections.Counter()
        for i in range(-40, 41):
            room = Sector(rect(-400, -400, 400, 400), 0, 600, floor_ramp=1, floor_slope=(0.2, -0.25))
            got, _ = one(room, angle=NORTH + i / 1000)
            classes[int(got["row"][127, 56])] += 1
        self.assertEqual(list(classes), [6])

    def test_steep_slope(self):
        """A floor that rises by up to 0.4 (tall) or 0.8 (wide) ahead of the viewer has the right shade
        everywhere. Beyond that its line in the distance does not fit on the gradient page, and the top rows
        of the picture get up to 6 steps too dark: docs/results.md says so."""
        for shape, slope in (("wide", 0.8), ("tall", 0.4)):
            (_, fy, step), h = SHAPES[shape], tables.View(shape).h
            ramp = Sector(rect(-99, 20, 99, 200), 0, 500, floor_ramp=1, floor_slope=(0, slope), hinge=(0, 20))
            got, _ = one(Sector(rect(-99, -20, 99, 20), 0, 500), ramp, shape=shape)
            rows = np.flatnonzero(got["colour"][:h // 2 + 20, 56] == 16)
            exact = (44 + 20 * slope) / (slope + (rows + 0.5 - h // 2) / fy)
            drawn = 8 * 2 ** (got["row"][rows, 56] * 0.4) * fy / abs(got["col"][rows, 56] - 127.5)
            with self.subTest(shape, slope=slope):
                self.assertLess(abs(np.minimum(exact / step, 7) - np.minimum(drawn / step, 7)).max(), 1)

    def test_picture_before_picture(self):
        """Of two pictures the nearer one is in front, however they are listed."""
        far, near = ((-32, 99), (32, 99), 20, 84, Skin(2)), ((-16, 98), (16, 98), 36, 68, Skin(3, 2, 1.9))
        for pictures in ([near, far], [far, near]):
            room = Sector(rect(-99, -50, 99, 100), 0, 100, wall=1)
            room.pictures = pictures
            self.assertEqual(one(room)[0]["slot"][60, 56], 3)

    def test_repeating_texture(self):
        """Up to two rows of a wrong texture column at each repeat, and no more after many repeats."""
        room, longest = Sector(rect(-300, -300, 300, 300), 0, 320, wall=Skin(1, 2, 0.25)), 0
        for angle in np.arange(0, 6, 0.4):
            got, layers = one(room, at=(100, 50), eye=100, angle=angle)
            for column in range(0, 112, 3):
                n = next(n for n in layers(column) if n.kind == "wall")
                wrong = n.valid & (off(got["col"][:, column], n.u, n.du) > 0.5)
                longest = max([longest, *(len(run) for run in "".join(" x"[int(w)] for w in wrong).split())])
        self.assertLessEqual(longest, 2)

    def test_long_chain(self):
        """More rooms in a row than any other test has."""
        got, _ = one(*(Sector(rect(-60, 40 * i - 5, 60, 40 * i + 35), 0, 100 - i / 2, light=i % 8, wall=1)
                       for i in range(100)))
        self.assertTrue(got["once"])

    def test_grate_from_both_sides(self):
        """A see-through wall does not move when the viewer walks through it."""
        rooms = (Sector(rect(-99, -100, 99, 0), 0, 100, wall=1, grates={1: Skin(2)}),
                 Sector(rect(-99, 0, 99, 100), 0, 80, wall=1))
        south, north = (one(*rooms, at=(0, y), angle=a)[0]["row"][64, 56] for y, a in ((-50, NORTH), (50, -NORTH)))
        self.assertEqual(south, north)


if __name__ == "__main__":
    unittest.main()
