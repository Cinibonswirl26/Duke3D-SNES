# SPDX-License-Identifier: CC0-1.0
"""Test scene for milestone M2: a corner of Tidebreak Station.

A tiled service passage opens into a pump hall with a sunken basin, a control
room on the east side and an open deck over the sea to the north. Units: one wall
texel; a person is 56 units tall. Sector corners run clockwise seen from above.
"""
import math

import scuttler
from palette import CONCRETE, RUST, SEA, STEEL, TEAL, COPPER
from portal import Sector, link
from textures import NAMES

T = {n: i for i, n in enumerate(NAMES)}
EYE = 44


def rect(x0, y0, x1, y1):
    return [(x0, y0), (x0, y1), (x1, y1), (x1, y0)]     # west, north, east, south sides


def build(sprite_word):
    """sprite_word(frame) -> slot << 12 | bank of that picture."""
    out = []

    def add(points, floor, ceiling, **kw):
        s = Sector(points, floor, ceiling, **kw)
        out.append(s)
        return s

    tiled = dict(wall=T["tile"], floor_ramp=CONCRETE, ceiling_ramp=TEAL)
    hall = dict(wall=T["hull"], floor_ramp=CONCRETE, ceiling_ramp=STEEL, step=T["tread"], lintel=T["girder"])
    # Service passage, with a lamp-lit middle part
    add(rect(-64, -448, 64, -256), 0, 104, light=2, walls={3: T["hatch"]}, **tiled)
    add(rect(-64, -256, 64, -128), 0, 112, light=0, walls={0: T["pipes"]}, **tiled)
    add(rect(-64, -128, 64, 0), 0, 104, light=2, **tiled)
    add(rect(-48, 0, 48, 24), 0, 88, light=3, wall=T["girder"], floor_ramp=STEEL, ceiling_ramp=STEEL)
    # Pump hall: walkway in four parts around the basin, corners cut
    south = add([(-256, 128), (-128, 192), (192, 192), (320, 128), (224, 24), (-160, 24)], 0, 232, light=1,
                walls={3: T["louvre"], 5: T["louvre"]}, **hall)
    west = add([(-256, 128), (-256, 704), (-128, 640), (-128, 192)], 0, 232, light=1,
               walls={0: T["concrete"]}, **hall)
    north = add([(-128, 640), (-256, 704), (-160, 800), (224, 800), (320, 704), (192, 640)], 0, 232, light=0,
                walls={1: T["louvre"], 3: T["louvre"]}, **hall)
    east = add([(192, 192), (192, 640), (320, 704), (320, 128)], 0, 232, light=1,
               walls={2: T["brick"]}, **hall)
    basin = dict(wall=T["concrete"], step=T["concrete"], ceiling_ramp=STEEL, floor_ramp=SEA, water=True)
    add(rect(-128, 192, -32, 640), -48, 232, light=1, **basin)
    add(rect(96, 192, 192, 640), -48, 232, light=1, **basin)
    add(rect(-32, 192, 96, 352), -48, 232, light=1, **basin)
    add(rect(-32, 480, 96, 640), -48, 232, light=1, **basin)
    # The pump: a raised block in the basin, under a drop in the ceiling
    add(rect(-32, 352, 96, 480), 40, 168, light=0, wall=T["pipes"], step=T["pipes"], lintel=T["pipes"],
               floor_ramp=RUST, ceiling_ramp=RUST)
    # Stairs up to the control room
    for i in range(4):
        add(rect(320 + i * 32, 320, 352 + i * 32, 448), 12 * (i + 1), 160, light=2, wall=T["brick"],
            step=T["tread"], lintel=T["girder"], floor_ramp=STEEL, ceiling_ramp=STEEL)
    control = add([(448, 256), (448, 512), (640, 512), (704, 448), (704, 320), (640, 256)], 48, 176, light=1,
                  walls={1: T["console"], 3: T["porthole"], 5: T["console"], 2: T["porthole"], 4: T["porthole"]},
                  wall=T["hull"], floor_ramp=TEAL, ceiling_ramp=STEEL, step=T["tread"], lintel=T["girder"])
    # Deck and sea
    sky = dict(sky=True, ceiling_ramp=SEA)
    add(rect(-64, 800, 128, 832), 0, 128, light=1, wall=T["girder"], floor_ramp=STEEL, ceiling_ramp=STEEL)
    deck = add(rect(-256, 832, 320, 1120), 0, 320, light=0, wall=T["concrete"], step=T["concrete"],
               lintel=T["concrete"], floor_ramp=CONCRETE, **sky)
    add(rect(-256, 1120, 320, 1136), 24, 320, light=0, wall=T["concrete"], step=T["hull"], floor_ramp=CONCRETE, **sky)
    add(rect(-256, 1136, 320, 1700), -64, 36, light=0, wall=T["swell"], step=T["concrete"], water=True,
        floor_ramp=SEA, **sky)
    link(out)

    def put(sector, x, y, frame, base=None):
        sp = dict(x=x, y=y, width=scuttler.SIZE, height=scuttler.SIZE, texels=(scuttler.SIZE, scuttler.SIZE),
                  tex=sprite_word(frame))
        if base is not None:
            sp["base"] = base
        sector.sprites.append(sp)
    put(north, 20, 700, 0)
    put(west, -190, 420, 3)
    put(east, 250, 520, 5)
    put(south, 150, 110, 1)
    put(control, 590, 400, 4)
    put(deck, -80, 1000, 2)
    put(deck, 180, 1060, 0)
    return out


# Camera path: x, y, facing in degrees (90 = north), seconds to reach it
PATH = [(0, -400, 90, 0), (0, -200, 88, 1.6), (0, -40, 90, 1.2), (0, 70, 90, 0.8), (-60, 110, 100, 0.7),
        (-190, 220, 78, 1.2), (-200, 400, 40, 1.2), (-195, 560, 10, 1.1), (-140, 690, -25, 1.0),
        (40, 730, -90, 1.3), (180, 700, -100, 1.0), (250, 580, -95, 0.9), (256, 440, -40, 0.9),
        (300, 384, 0, 0.7), (440, 384, 0, 1.1), (540, 384, -20, 0.9), (560, 384, 150, 1.8),
        (440, 384, 180, 1.0), (300, 384, 170, 1.0), (250, 480, 110, 0.8), (230, 690, 115, 1.2),
        (60, 730, 90, 1.2), (32, 850, 95, 1.0), (20, 930, 100, 0.8), (0, 960, 70, 1.4)]


def camera(rate=20):
    """Positions along the path at `rate` views per second: x, y, eye above floor, angle."""
    out = []
    pts = [PATH[0]] + PATH + [PATH[-1]]
    for i in range(1, len(PATH)):
        p0, p1, p2, p3 = pts[i - 1], pts[i], pts[i + 1], pts[i + 2]
        n = max(1, round(p2[3] * rate))
        for k in range(n):
            t = k / n
            out.append([0.5 * (2 * b + (c - a) * t + (2 * a - 5 * b + 4 * c - d) * t * t
                               + (3 * b - a - 3 * c + d) * t ** 3) for a, b, c, d in zip(p0[:3], p1, p2, p3)])
    return [(x, y, math.radians(a)) for x, y, a in out]
