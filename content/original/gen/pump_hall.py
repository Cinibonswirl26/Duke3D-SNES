# SPDX-License-Identifier: CC0-1.0
"""Test scene for the drawing code: a corner of Tidebreak Station.

A tiled service passage opens into a pump hall with a sunken basin, a control
room on the east side and an open deck over the sea to the north. Units: one wall
texel; a person is 56 units tall. Sector corners run clockwise seen from above.
"""
import math

import scuttler
import supplies
from palette import CONCRETE, RUST, SEA, STEEL, TEAL, COPPER
from portal import Sector, Skin, link
from textures import NAMES

T = {n: i for i, n in enumerate(NAMES)}
EYE = 44
SUPPLIES = len(scuttler.FRAMES)             # their slot comes after the creature's


def rect(x0, y0, x1, y1):
    return [(x0, y0), (x0, y1), (x1, y1), (x1, y0)]     # west, north, east, south sides


def build(sprite_word):
    """sprite_word(slot) -> slot << 12 | bank of that picture."""
    out = []

    def add(points, floor, ceiling, **kw):
        s = Sector(points, floor, ceiling, **kw)
        out.append(s)
        return s

    big = Skin(T["hull"], down=0.5, across=0.5)                         # plates twice as large
    tiled = dict(wall=T["tile"], floor_ramp=CONCRETE, ceiling_ramp=TEAL)
    hall = dict(wall=big, floor_ramp=CONCRETE, ceiling_ramp=STEEL, step=T["tread"], lintel=T["girder"])
    # Service passage, with a lamp-lit middle part and a store behind a grate
    first = add(rect(-64, -448, 64, -256), 0, 104, light=2, walls={3: T["hatch"]}, **tiled)
    add(rect(-64, -256, 64, -128), 0, 112, light=0, walls={0: T["pipes"]}, **tiled)
    entry = add(rect(-64, -128, 64, 0), 0, 104, light=2, ceiling_slope=(0, 0.25), hinge=(0, -128), **tiled)
    add(rect(-48, 0, 48, 24), 0, 88, light=3, wall=T["girder"], floor_ramp=STEEL, ceiling_ramp=STEEL)
    store = add(rect(64, -368, 176, -272), 16, 80, light=2, wall=Skin(T["concrete"], down=1.5, across=1.5),
                floor_ramp=STEEL, ceiling_ramp=RUST, grates={0: T["grate"]})
    first.step = Skin(T["tread"], flip=True)
    # Pump hall: walkway in four parts around the basin, corners cut. The roof over the two
    # long sides slopes down to the outer walls.
    south = add([(-256, 128), (-128, 192), (192, 192), (320, 128), (224, 24), (-160, 24)], 0, 232, light=1,
                walls={3: T["louvre"], 5: Skin(T["louvre"], mirror=True)}, **hall)
    west = add([(-256, 128), (-256, 704), (-128, 640), (-128, 192)], 0, 232, light=1,
               ceiling_slope=(0.45, 0), hinge=(-128, 0), walls={0: Skin(T["concrete"], down=0.5, across=0.5)}, **hall)
    north = add([(-128, 640), (-256, 704), (-160, 800), (224, 800), (320, 704), (192, 640)], 0, 232, light=0,
                walls={1: T["louvre"], 3: Skin(T["louvre"], mirror=True)}, **hall)
    east = add([(192, 192), (192, 640), (320, 704), (320, 128)], 0, 232, light=1,
               ceiling_slope=(-0.45, 0), hinge=(192, 0), walls={2: T["brick"]}, **hall)
    basin = dict(wall=T["concrete"], step=T["concrete"], ceiling_ramp=STEEL, floor_ramp=SEA, water=True)
    add(rect(-128, 192, -32, 640), -48, 232, light=1, **basin)
    add(rect(96, 192, 192, 640), -48, 232, light=1, **basin)
    add(rect(-32, 192, 96, 352), -48, 232, light=1, **basin)
    add(rect(-32, 480, 96, 640), -48, 232, light=1, **basin)
    # The pump: a raised block in the basin, under a drop in the ceiling
    add(rect(-32, 352, 96, 480), 40, 168, light=0, wall=T["pipes"], step=T["pipes"],
        lintel=Skin(T["pipes"], flip=True), floor_ramp=RUST, ceiling_ramp=RUST)
    # Stairs up to the control room, and a duct beside them with a grate at each end
    for i in range(4):
        add(rect(320 + i * 32, 320, 352 + i * 32, 448), 12 * (i + 1), 160, light=2, wall=T["brick"],
            step=T["tread"], lintel=T["girder"], floor_ramp=STEEL, ceiling_ramp=STEEL)
    add(rect(320, 456, 448, 504), 64, 128, light=3, wall=T["louvre"], step=T["louvre"], lintel=T["louvre"],
        floor_ramp=STEEL, ceiling_ramp=STEEL, grates={0: T["grate"], 2: T["grate"]})
    control = add([(448, 256), (448, 512), (640, 512), (704, 448), (704, 320), (640, 256)], 48, 176, light=1,
                  walls={1: T["console"], 3: T["porthole"], 5: T["console"], 2: T["porthole"], 4: T["porthole"]},
                  wall=T["hull"], floor_ramp=TEAL, ceiling_ramp=STEEL, step=T["tread"], lintel=T["girder"])
    # Deck and sea, with a slipway down to the water
    sky = dict(sky=True, ceiling_ramp=SEA)
    add(rect(-64, 800, 128, 832), 0, 128, light=1, wall=T["girder"], floor_ramp=STEEL, ceiling_ramp=STEEL)
    rough = Skin(T["concrete"], down=0.5, across=0.5)
    paved = dict(wall=rough, step=rough, lintel=rough, floor_ramp=CONCRETE)
    deck = add(rect(-256, 832, 320, 992), 0, 320, light=0, **paved, **sky)
    add(rect(-256, 992, -96, 1136), 0, 320, light=0, **paved, **sky)
    add(rect(160, 992, 320, 1136), 0, 320, light=0, **paved, **sky)
    slip = add(rect(-96, 992, 160, 1216), 0, 320, light=0, floor_slope=(0, -0.3), hinge=(0, 992), **paved, **sky)
    add(rect(-256, 1136, -96, 1216), -64, 36, light=0, wall=T["swell"], step=rough, water=True, floor_ramp=SEA, **sky)
    add(rect(160, 1136, 320, 1216), -64, 36, light=0, wall=T["swell"], step=rough, water=True, floor_ramp=SEA, **sky)
    add(rect(-256, 1216, 320, 1800), -64, 36, light=0, wall=T["swell"], step=rough, water=True, floor_ramp=SEA, **sky)
    link(out)

    def put(sector, x, y, frame, base=None):
        sp = dict(x=x, y=y, width=scuttler.SIZE, height=scuttler.SIZE, texels=(scuttler.SIZE, scuttler.SIZE),
                  tex=sprite_word(frame))
        if base is not None:
            sp["base"] = base
        sector.sprites.append(sp)

    def find(sector, x, y, name):
        sector.sprites.append(dict(x=x, y=y, width=24, height=24, texels=(32, 32), tex=sprite_word(SUPPLIES),
                                   at=supplies.NAMES[name]))

    def sign(sector, left, right, bottom, name, **kw):
        """A picture on a wall, from its left end to its right end as the viewer sees it."""
        width = math.dist(left, right)
        texels = 64 / width
        sector.pictures.append((left, right, bottom, bottom + width, Skin(T[name], texels, texels, **kw)))

    put(north, 20, 700, 0)
    put(west, -190, 420, 3)
    put(east, 250, 520, 5)
    put(south, 150, 110, 1)
    put(control, 590, 400, 4)
    put(deck, -80, 950, 2)
    put(slip, 100, 1100, 0)
    put(store, 130, -330, 2)
    find(store, 90, -300, "ration")
    find(entry, 40, -60, "lamp")
    find(south, -20, 60, "tank")
    find(control, 520, 300, "cell")
    find(deck, 100, 900, "tank")
    # Signs hang half a unit in front of their wall
    sign(entry, (-63.5, -96), (-63.5, -48), 36, "arrow")
    sign(west, (-255.5, 300), (-255.5, 380), 60, "wave")
    sign(east, (319.5, 300), (319.5, 252), 40, "arrow", mirror=True)
    sign(north, (-144, 799.5), (-96, 799.5), 40, "arrow")
    return out


# Camera path: x, y, facing in degrees (90 = north), seconds to reach it
PATH = [(0, -400, 60, 0), (0, -350, 45, 0.6), (0, -200, 88, 0.9), (0, -40, 100, 0.9), (0, 70, 90, 0.7), (-60, 110, 100, 0.6),
        (-218, 250, 108, 1.05), (-222, 400, 60, 1.05), (-195, 560, 10, 0.95), (-140, 690, -25, 0.9),
        (40, 730, -90, 1.15), (180, 700, -100, 0.9), (250, 580, -95, 0.8), (256, 440, -40, 0.8),
        (300, 384, 0, 0.6), (440, 384, 0, 0.95), (540, 384, -20, 0.8), (560, 384, 150, 1.6),
        (440, 384, 180, 0.9), (300, 384, 170, 0.9), (250, 480, 110, 0.7), (230, 690, 115, 1.05),
        (60, 730, 90, 1.05), (32, 850, 95, 0.9), (20, 930, 100, 0.7), (10, 1030, 80, 1.05), (30, 1130, 60, 1.05),
        (40, 1100, -60, 1.4), (30, 960, -90, 1.4)]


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
