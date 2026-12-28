# SPDX-License-Identifier: CC0-1.0
"""Wall textures for Tidebreak Station, drawn by formula: 64x64, a ramp and a
brightness 8-15 per texel."""
import numpy as np

from palette import (ALARM, AMBER, CERAMIC, CONCRETE, COPPER, GLOW, RUST, SEA, STEEL, TEAL, WEED)

N = 64
Y, X = np.mgrid[0:N, 0:N]
BAYER = np.array([[0, 8, 2, 10], [12, 4, 14, 6], [3, 11, 1, 9], [15, 7, 13, 5]]) / 16 + 1 / 32
NAMES = ["hull", "concrete", "tile", "louvre", "console", "hatch", "pipes", "brick",
         "girder", "crate", "tread", "porthole", "swell", "grate", "arrow", "wave"]


def noise(seed, *cells):
    """Smooth repeating noise, 0-1, from the sum of grids with the given cell sizes."""
    rng, out, total = np.random.default_rng(seed), np.zeros((N, N)), 0
    for c in cells:
        g = N // c
        grid = rng.random((g, g))
        fy, fx = Y / c, X / c
        y0, x0 = fy.astype(int), fx.astype(int)
        ty, tx = fy - y0, fx - x0
        ty, tx = ty * ty * (3 - 2 * ty), tx * tx * (3 - 2 * tx)
        at = lambda dy, dx: grid[(y0 + dy) % g, (x0 + dx) % g]            # noqa: E731
        layer = (at(0, 0) * (1 - tx) + at(0, 1) * tx) * (1 - ty) + (at(1, 0) * (1 - tx) + at(1, 1) * tx) * ty
        out, total = out + layer * c, total + c
    return out / total


class Tex:
    """A brightness map (0-1) and a ramp map."""

    def __init__(self, ramp, level=0.5):
        self.b, self.r = np.full((N, N), float(level)), np.full((N, N), ramp)

    def paint(self, mask, ramp=None, level=None, add=0.0):
        if ramp is not None:
            self.r[mask] = ramp
        if level is not None:
            self.b[mask] = level if np.isscalar(level) else level[mask]
        self.b[mask] += add if np.isscalar(add) else add[mask]
        return self

    def rivets(self, points, ramp=None):
        for y, x in points:
            for dy, dx, v in ((0, 0, .25), (0, 1, .1), (1, 0, -.05), (1, 1, -.3), (-1, 0, .12), (2, 1, -.12), (1, 2, -.12)):
                self.b[(y + dy) % N, (x + dx) % N] += v
            if ramp is not None:
                self.r[y, x] = ramp
        return self

    def done(self, dither=0.7):
        level = np.clip(self.b, 0, 0.999) * 8 + (BAYER[Y & 3, X & 3] - 0.5) * dither
        return (self.r * 16 + 8 + np.clip(np.floor(level), 0, 7)).astype(np.uint8)


def groove(t, mask_dark, mask_light, depth=0.3):
    t.b[mask_dark] -= depth
    t.b[mask_light] += depth * 0.55


def hull():
    t = Tex(TEAL, 0.52)
    t.b += (noise(1, 16, 8, 4) - 0.5) * 0.35 + (32 - Y % 32) / 32 * 0.12
    seam_x = (X + (Y // 32) * 32) % 64
    groove(t, (Y % 32 == 31) | (seam_x == 0), (Y % 32 == 0) | (seam_x == 1), 0.4)
    t.rivets([(y, x) for y in (4, 27, 36, 59) for x in range(5, 64, 9)])
    streak = noise(2, 4)[0][None, :] * np.clip(1.25 - (Y % 32) / 26, 0, 1) + noise(3, 8, 4) * 0.35
    t.paint(streak > 0.78, RUST, add=-0.05)
    return t.done()


def concrete():
    t = Tex(CONCRETE, 0.55)
    t.b += (noise(4, 32, 16, 8) - 0.5) * 0.4 + (noise(5, 2) - 0.5) * 0.12
    groove(t, (X % 64 == 63) | (Y == 20), (X % 64 == 0) | (Y == 21), 0.22)
    for x in (8, 40):
        t.rivets([(10, x), (32, x)])
        t.b[8:12, x - 1:x + 3] -= 0.1
    tide = 47 + (noise(6, 16, 8)[0] * 9).astype(int)
    t.paint(Y >= tide[None, :], WEED, add=-0.12 + (noise(7, 4) - 0.5) * 0.4)
    t.paint(Y == tide[None, :] - 1, None, add=0.16)
    t.b -= np.clip((Y - 24) / 40, 0, 1) * 0.12
    return t.done()


def tile():
    t = Tex(CERAMIC, 0.72)
    col, row = X % 16, Y % 16
    rng = np.random.default_rng(8)
    t.b += (rng.random((4, 4))[Y // 16, X // 16] - 0.5) * 0.16 - (col + row) / 32 * 0.12
    t.b[(col <= 1) | (row <= 1)] += 0.12
    t.paint((col == 15) | (row == 15), CONCRETE, 0.22)
    band = (Y // 16 == 2)
    t.paint(band & (col != 15) & (row != 15), TEAL, add=-0.12)
    grime = noise(9, 16, 8)
    t.b -= np.clip(grime - 0.55, 0, 1) * 0.9
    chip = [(5, 18), (6, 19), (6, 18), (52, 44), (53, 44), (53, 45), (54, 45)]
    for y, x in chip:
        t.r[y, x], t.b[y, x] = CONCRETE, 0.3
    return t.done()


def louvre():
    t = Tex(STEEL, 0.42)
    frame = (X < 5) | (X > 58) | (Y < 5) | (Y > 58)
    slat = (Y - 5) % 9
    t.b = np.where(frame, 0.5, np.choose(np.minimum(slat, 8), [.72, .62, .54, .46, .38, .28, .14, .05, .02]))
    t.b += (noise(10, 8, 4) - 0.5) * 0.16
    t.b[(Y == 5) & ~((X < 5) | (X > 58))] -= 0.3
    t.b[(X == 5) & (Y > 4) & (Y < 59)] -= 0.25
    t.b[(X == 0) | (Y == 0)] += 0.2
    t.b[(X == 63) | (Y == 63)] -= 0.25
    t.rivets([(2, 2), (2, 60), (60, 2), (60, 60), (2, 31), (60, 31)])
    t.paint(frame & (noise(11, 8, 4) > 0.62), RUST)
    return t.done()


def console():
    t = Tex(STEEL, 0.4)
    t.b += (noise(12, 16, 8) - 0.5) * 0.12
    groove(t, (X % 32 == 31) | (Y == 63), (X % 32 == 0) | (Y == 0), 0.3)
    screen = (X >= 4) & (X < 28) & (Y >= 8) & (Y < 26)
    t.paint(screen, SEA, 0.06)
    wave = np.round(17 - 5 * np.sin(X / 3.2) * np.exp(-((X - 16) / 9.0) ** 2)).astype(int)
    t.paint(screen & (np.abs(Y - wave) <= 0), GLOW, 0.9)
    t.paint(screen & ((Y - 8) % 6 == 0) & (X % 2 == 0), GLOW, 0.2)
    for cy, cx in ((15, 40), (15, 55)):                         # dials
        d = np.hypot(Y - cy, X - cx)
        t.paint(d < 6.5, CERAMIC, 0.85)
        t.paint((d >= 6.5) & (d < 7.6), STEEL, 0.1)
        t.paint((np.abs((Y - cy) + (X - cx) * 0.7) < 0.7) & (d < 5) & (X >= cx), ALARM, 0.45)
    for i, x in enumerate(range(5, 62, 6)):                      # keys and lamps
        lit = [GLOW, None, AMBER, None, ALARM, None, None, GLOW, AMBER, None][i]
        spot = (X >= x) & (X < x + 4) & (Y >= 33) & (Y < 37)
        t.paint(spot, lit, 0.92 if lit is not None else 0.18)
    for y in (43, 48, 53):
        t.b[(Y == y) & (X > 4) & (X < 60)] -= 0.25
        t.b[(Y == y + 1) & (X > 4) & (X < 60)] += 0.15
    return t.done(0.5)


def hatch():
    t = Tex(STEEL, 0.5)
    t.b += (noise(13, 16, 8, 4) - 0.5) * 0.2
    edge = np.minimum.reduce([X, 63 - X])
    t.paint((edge < 4), STEEL, 0.28)
    t.b[edge == 4] += 0.25
    band = (Y >= 44) & (Y < 56) & (edge >= 5)
    stripe = ((X + Y) // 6) % 2 == 0
    t.paint(band & stripe, AMBER, 0.68)
    t.paint(band & ~stripe, STEEL, 0.08)
    d = np.hypot(Y - 22, X - 32)
    t.paint((np.abs(d - 12) < 2.2), ALARM, 0.62 - (d - 12) * 0.08)
    spoke = (d < 12) & ((np.abs(X - 32) < 1.6) | (np.abs(Y - 22) < 1.6))
    t.paint(spoke, ALARM, 0.45)
    t.paint(d < 3.2, STEEL, 0.75)
    t.b[(d > 13.5) & (d < 16) & (Y > 22)] -= 0.18
    t.rivets([(y, x) for y in (6, 38, 60) for x in (9, 54)])
    return t.done()


def pipes():
    t = Tex(STEEL, 0.12)
    for x0, w, ramp, lvl in ((3, 16, COPPER, .5), (22, 9, STEEL, .52), (34, 9, STEEL, .46), (47, 14, TEAL, .5)):
        c = (X - x0 + 0.5) / w
        inside = (c > 0) & (c < 1)
        round_ = np.sqrt(np.clip(1 - (2 * c - 1) ** 2, 0, 1))
        light = lvl * (0.25 + 0.75 * round_) + 0.42 * np.exp(-((c - 0.32) / 0.13) ** 2)
        t.paint(inside, ramp, light)
        for y in ((14, 46) if ramp == COPPER else (30,)):
            flange = (np.abs(Y - y) < 3) & (c > -0.12) & (c < 1.12)
            t.paint(flange, STEEL, light * 0.6 + 0.3)
            t.b[(Y == y + 3) & (c > -0.1) & (c < 1.1)] -= 0.25
    t.b += (noise(14, 8, 4) - 0.5) * 0.14
    t.paint((noise(15, 16, 4) > 0.66) & (X < 20), WEED)
    return t.done()


def brick():
    t = Tex(RUST, 0.36)
    row = Y // 8
    col = (X + (row % 2) * 8) % 16
    rng = np.random.default_rng(16)
    t.b += (rng.random((8, 5))[row, ((X + (row % 2) * 8) // 16)] - 0.5) * 0.26 + (noise(17, 4, 2) - 0.5) * 0.2
    t.b[(Y % 8 == 0) | (col == 0)] += 0.12
    t.paint((Y % 8 == 7) | (col == 15), CONCRETE, 0.14)
    t.paint(noise(18, 16, 8) > 0.68, WEED)
    return t.done()


def girder():
    t = Tex(RUST, 0.45)
    t.b += (noise(19, 16, 8, 4) - 0.5) * 0.25
    y = Y % 32
    t.paint(y < 6, None, 0.62)
    t.paint(y >= 26, None, 0.5)
    t.b[(y == 6) | (y == 31)] -= 0.4
    t.b[(y == 0) | (y == 26)] += 0.2
    t.b[(np.abs(y - 16 - (X % 32 - 16) * 0.6) < 1.8) & (y > 6) & (y < 26)] += 0.2
    t.rivets([(yy, x) for yy in (2, 28, 34, 60) for x in range(4, 64, 8)])
    t.paint(noise(20, 8, 4) > 0.74, STEEL)
    return t.done()


def crate():
    t = Tex(AMBER, 0.4)
    t.b += (noise(21, 16, 8) - 0.5) * 0.14 - ((X // 8) % 2) * 0.06
    t.b[X % 8 == 7] -= 0.14
    edge = np.minimum.reduce([X, 63 - X, Y, 63 - Y])
    t.paint(edge < 6, STEEL, 0.5)
    t.b[(edge == 6)] -= 0.3
    t.b[(X == 0) | (Y == 0)] += 0.2
    t.b[(X == 63) | (Y == 63)] -= 0.3
    for k in (0, 1, 2):                                          # three stencilled waves
        w = 26 + k * 7 + np.round(2.2 * np.sin(X / 3.6)).astype(int)
        t.paint(((Y == w) | (Y == w + 1)) & (X > 16) & (X < 48), CERAMIC, 0.62)
    t.rivets([(3, 3), (3, 60), (60, 3), (60, 60)])
    t.paint((noise(22, 8, 4) > 0.68) & (edge < 6), RUST)
    return t.done()


def tread():
    t = Tex(STEEL, 0.4)
    t.b += (noise(23, 16, 8) - 0.5) * 0.14
    y = Y % 16
    t.paint(y < 3, AMBER, 0.7)
    t.b[y == 3] -= 0.35
    diamond = ((X + Y) % 8 < 2) ^ ((X - Y) % 8 < 2)
    t.b[diamond & (y > 4)] += 0.16
    t.b[y == 15] -= 0.25
    return t.done()


def porthole():
    t = Tex(TEAL, 0.44)
    t.b += (noise(24, 16, 8, 4) - 0.5) * 0.25
    d = np.hypot(Y - 30, X - 32)
    t.paint((d < 19), COPPER, 0.35 + 0.5 * np.clip((40 - Y + 32 - X) / 50, 0, 1))
    t.b[(d >= 19) & (d < 21)] -= 0.22
    t.paint(d < 14, GLOW, 0.3 + 0.3 * np.sin(X / 7 + Y / 11) ** 2 + (30 - Y) / 60)
    t.b[(d < 14) & (np.abs((X - Y) + 6) < 3)] += 0.2
    a = np.arange(8) * np.pi / 4 + 0.39
    t.rivets([(int(30 + 16.5 * np.sin(v)), int(32 + 16.5 * np.cos(v))) for v in a])
    groove(t, (Y == 63) | (X == 63), (Y == 0) | (X == 0), 0.3)
    return t.done()


def swell():
    """Far water, for the edge of the sea."""
    t = Tex(SEA, 0.35)
    t.b += (noise(25, 16, 8, 4) - 0.5) * 0.3 + (np.sin(Y / 1.6 + 2 * np.sin(X / 9)) > 0.8) * 0.2
    return t.done()


def cut_out(texels, seen):
    """See-through pictures: texels are stored plus 1, and 0 is transparent."""
    return np.where(seen, texels + 1, 0).astype(np.uint8)


def grate():
    """A heavy lattice; the holes are see-through."""
    t = Tex(STEEL, 0.5)
    t.b += (noise(26, 16, 8) - 0.5) * 0.2
    a, b = (X + Y) % 16, (X - Y) % 16
    bar = (a < 4) | (b < 4)
    t.b[(a == 0) | (b == 0)] += 0.25
    t.b[(a == 3) | (b == 3)] -= 0.3
    frame = (X < 4) | (X > 59) | (Y < 4) | (Y > 59)
    t.paint(frame, RUST, 0.45)
    t.b[(X == 0) | (Y == 0)] += 0.25
    t.b[(X == 63) | (Y == 63)] -= 0.2
    t.rivets([(1, 1), (1, 61), (61, 1), (61, 61)])
    return cut_out(t.done(), bar | frame)


def arrow():
    """An enamel sign with an arrow, corners cut."""
    t = Tex(AMBER, 0.78)
    t.b += (noise(27, 16, 8) - 0.5) * 0.12
    edge = np.minimum.reduce([X, 63 - X, Y - 16, 47 - Y])
    corner = X + Y - 16 < 7, 63 - X + Y - 16 < 7, X + 47 - Y < 7, 63 - X + 47 - Y < 7
    seen = (edge >= 0) & ~np.logical_or.reduce(corner)
    t.paint(edge < 3, STEEL, 0.2)
    shaft = (np.abs(Y - 31.5) < 4) & (X > 10) & (X < 38)
    head = (X >= 36) & (np.abs(Y - 31.5) < (53 - X) * 0.75)
    t.paint(shaft | head, STEEL, 0.08)
    return cut_out(t.done(0.4), seen)


def wave():
    """The station's mark: a round plate with three waves."""
    d = np.hypot(X - 31.5, Y - 31.5)
    t = Tex(CERAMIC, 0.8)
    t.b += (noise(28, 16, 8) - 0.5) * 0.12 + (31.5 - Y) / 260
    t.paint(d > 26, TEAL, 0.5 + (31.5 - Y) / 90)
    for k in range(3):
        w = 21 + k * 10 + 3 * np.sin(X / 5.2 + k)
        t.paint((np.abs(Y - w) < 2.6) & (d < 23), TEAL, 0.28)
    t.rivets([(4, 31), (58, 31), (31, 4), (31, 58)])
    return cut_out(t.done(0.4), d < 31)


def build():
    """Slots follow NAMES."""
    return [globals()[n]() for n in NAMES]
