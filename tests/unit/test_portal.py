# SPDX-License-Identifier: GPL-2.0-or-later
"""The walker and the reference renderer against rays followed in plain geometry.

A room with sloping floor and ceiling is drawn with two textures that spell out the
column and the row of each texel. Every pixel is then compared with the exact point
its ray hits, from places all over the room, also right beside a wall."""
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

COLUMNS = ((np.arange(32768) >> 6) & 63).astype(np.uint8)
ROWS = (np.arange(32768) & 63).astype(np.uint8)
CORNERS = [(-150, -100), (-220, 90), (-40, 200), (180, 130), (140, -120)]


class Picture(draw_spec.Picture):
    """Also notes the rows of the wall in each column (from, to) and its shade."""

    def clear(self, horizon):
        super().clear(horizon)
        self.walls, self.shades = {}, {}

    def texture(self, part, light_u, *words):
        super().texture(part, light_u, *words)
        for x, s, rows in zip(range(self.x0, self.x0 + self.n), self.s, self.rows["upper"]):
            self.walls[x] = rows
            r = int(self.recip[s >> 3]) >> 3 if s >= 3840 else int(self.recip[s])
            self.shades[x] = min(8, r + light_u >> self.view.light_shift)


def far(a, b):
    """Distance on a texture that repeats after 64 texels."""
    return np.abs((a - b + 32) % 64 - 32)


def look(shape, room, skin, x, y, eye, angle, horizon):
    """The parts of the picture as drawn and as they should be: for each column the rows of
    the two edges, and for each wall pixel the texture column and row."""
    view = tables.View(shape)
    pictures = []
    for texture in (COLUMNS, ROWS):
        walker = portal.Walker(view, [room], Picture(view, lambda bank, t=texture: t), lambda slot: slot << 12)
        walker.walk(x, y, eye, angle, horizon)
        pictures.append((walker.pic.px[1:].astype(int), walker.pic))
    pic = pictures[0][1]
    out = []
    for column in range(view.w):
        ahead, right = 1.0, (column + 0.5 - view.w / 2) / view.fx
        dx = math.cos(angle) * ahead + math.sin(angle) * right
        dy = math.sin(angle) * ahead - math.cos(angle) * right
        hits = []
        for (ax, ay), (bx, by) in zip(CORNERS, CORNERS[1:] + CORNERS[:1]):
            ex, ey = bx - ax, by - ay
            det = dx * ey - dy * ex
            t = ((ax - x) * ey - (ay - y) * ex) / det if det else -1
            k = ((ax - x) * dy - (ay - y) * dx) / det if det else -1
            if t > 0 and -1e-9 <= k <= 1 + 1e-9:
                hits.append((t, k * math.hypot(ex, ey), (ax, ay)))
        depth, along, start = min(hits)
        point = (x + dx * depth, y + dy * depth)
        top, bottom = (horizon - (room.z(up, point) - eye) * view.fy / depth for up in (True, False))
        rows = np.arange(max(0, math.ceil(top)), min(view.h, math.ceil(bottom)))
        peg = room.z(True, start) - eye
        v = peg * skin.down + (rows - horizon) * depth / view.fy * skin.down
        out.append((column, depth, top, bottom, along * skin.across, rows, v))
    return view, pic, [p for p, _ in pictures], out


class Rays(unittest.TestCase):
    def test_room(self):
        rng, seen, near, strays = random.Random(4), 0, 0, 0
        worst = dict(edge=0, across=0, down=0, across_near=0, down_near=0)
        for case in range(120):
            shape = ("tall", "wide")[case % 2]
            down, across = rng.choice([0.25, 0.5, 1, 1.5]), rng.choice([0.5, 1, 1.5])
            skin = portal.Skin(0, down=down, across=across)
            slopes = [(rng.uniform(-0.3, 0.3), rng.uniform(-0.3, 0.3)) if rng.random() < 0.5 else (0, 0) for _ in "ab"]
            room = portal.Sector(CORNERS, 0, 150, wall=skin, floor_slope=slopes[0], ceiling_slope=slopes[1])
            portal.link([room])
            while True:
                x, y = rng.uniform(-200, 180), rng.uniform(-120, 200)
                gaps = [((q[0] - p[0]) * (y - p[1]) - (q[1] - p[1]) * (x - p[0])) / -math.dist(p, q)
                        for p, q in zip(CORNERS, CORNERS[1:] + CORNERS[:1])]
                if min(gaps) > 10 and (case % 3 or min(gaps) < 14):        # often right beside a wall
                    break
            eye = room.z(False, (x, y)) + 44
            view = tables.View(shape)
            horizon = rng.randint(view.h // 4, view.h * 3 // 4)
            angle = rng.uniform(0, 2 * math.pi)
            view, pic, (cols, texels), rays = look(shape, room, skin, x, y, eye, angle, horizon)
            self.assertTrue((pic.painted[1:] == 1).all())
            for i, (column, depth, top, bottom, u, rows, v) in enumerate(rays):
                first, last = pic.walls[column]
                # an exact edge at row r shows from row ceil(r) on; one row of rounding is allowed
                for got, want in ((first - 1, top), (last - 1, bottom)):
                    want = min(max(want, 0), view.h)
                    worst["edge"] = max(worst["edge"], got - want - 1, want - got)
                rows, v = rows[1:-1], v[1:-1]
                if not len(rows):
                    continue
                close = "_near" * (depth < 4096 * view.fy / portal.MAX_SCALE)
                seen, near = seen + len(rows), near + len(rows) * bool(close)
                got_u = cols[rows, column] + pic.shades[column] & 63
                whole = np.bincount(got_u).argmax()
                # one texture column from top to bottom, but a row or two may stray where it repeats:
                # to the column before or after, counted round within a page of four
                stray = np.flatnonzero(got_u != whole)
                strays += len(stray)
                for k in stray:
                    self.assertIn(got_u[k], [whole // 4 * 4 + (whole + d) % 4 for d in (1, -1)])
                    rows_off = min(v[k] % 64, 64 - v[k] % 64) * view.fy / depth / down
                    self.assertLess(rows_off, 3)
                got_v = texels[rows, column] + pic.shades[column] & 63
                beside = rays[i - 1 if i else 1]                # a column may cover several texels
                size = max(1.0, min(abs(beside[4] - u), 64))
                name = "across" + close
                worst[name] = max(worst[name], (far(whole + 0.5, u % 64) - 0.5) / size)
                size = max(1.0, depth / view.fy * down)
                name = "down" + close
                worst[name] = max(worst[name], (far(got_v + 0.5, v % 64).max() - 0.5) / size)
        print(f"{seen} wall pixels, {near} of them nearer than the scale can express, {strays} "
              f"from the next texture column; worst errors in texels or columns or rows "
              f"{ {k: round(float(v), 2) for k, v in worst.items()} }", file=sys.stderr)
        self.assertGreater(near, 5000)
        self.assertLess(strays, seen / 300)
        # near: a wall drawn farther away and larger is exact only in the middle of its piece
        for what, limit in dict(edge=0.1, across=0.5, down=0.5, across_near=4, down_near=6).items():
            self.assertLess(worst[what], limit, what)


if __name__ == "__main__":
    unittest.main()
