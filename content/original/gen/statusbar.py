# SPDX-License-Identifier: CC0-1.0
"""The status bar: 256x32, colours 0-15 of the HUD palette (see palette.HUD)."""
import numpy as np

BLACK, D0, D1, D2, S0, S1, S2, WHITE, B0, B1, B2, B3, R0, R1, G0, G1 = range(16)
FONT = {
    "A": "010101111101101", "B": "110101110101110", "C": "011100100100011", "E": "111100110100111",
    "G": "011100101101011", "H": "101101111101101", "I": "111010010010111", "K": "101110100110101",
    "L": "100100100100111", "N": "110101101101101", "O": "010101101101010", "R": "110101110101101",
    "S": "011100010001110", "T": "111010010010010", "U": "101101101101111", "V": "101101101101010",
    "Y": "101101010010010", " ": "000000000000000"}
DIGITS = {                      # 7 strokes: top, upper left, upper right, middle, lower left, lower right, bottom
    0: "1110111", 1: "0010010", 2: "1011101", 3: "1011011", 4: "0111010",
    5: "1101011", 6: "1101111", 7: "1010010", 8: "1111111", 9: "1111011"}


class Bar:
    def __init__(self):
        self.p = np.full((32, 256), D2, np.uint8)
        y, x = np.mgrid[0:32, 0:256]
        self.y, self.x = y, x
        rng = np.random.default_rng(40)
        self.p[(rng.random((32, 1)) < 0.3).repeat(256, 1) & ((x // 7 + y) % 5 > 1)] = D1     # brushed metal
        self.p[0], self.p[1], self.p[30], self.p[31] = S1, S0, D1, BLACK

    def well(self, x0, x1, y0=4, y1=28):
        self.p[y0:y1, x0:x1] = BLACK
        self.p[y0, x0:x1] = D0
        self.p[y1 - 1, x0:x1], self.p[y0:y1, x1 - 1] = S0, S0
        self.p[y0:y1, x0] = D0

    def text(self, x, y, s, colour):
        for ch in s:
            g = np.array(list(FONT[ch])).reshape(5, 3) == "1"
            self.p[y:y + 5, x:x + 3][g] = colour
            x += 4

    def number(self, x, y, value, places, on, off):
        """Lamp-style digits, 10x16."""
        for ch in str(value).rjust(places):
            on_strokes = DIGITS[int(ch)] if ch != " " else "0000000"
            boxes = [(0, 1, 2, 8), (1, 0, 7, 2), (1, 7, 7, 9), (7, 1, 9, 8), (9, 0, 15, 2), (9, 7, 15, 9), (14, 1, 16, 8)]
            for lit, (y0, x0, y1, x1) in zip(on_strokes, boxes):
                if lit == "0":
                    self.p[y + y0:y + y1, x + x0:x + x1] = off
            for lit, (y0, x0, y1, x1) in zip(on_strokes, boxes):
                if lit == "1":
                    self.p[y + y0:y + y1, x + x0:x + x1] = on
            x += 11

    def rivet(self, x, y):
        self.p[y:y + 2, x:x + 2] = [[S2, S1], [S0, D0]]


def build(hull=100, air=80, bolts=48):
    b = Bar()
    b.well(5, 65)
    b.number(9, 9, hull, 3, R1, D0)
    b.text(44, 8, "HULL", S2)
    for i in range(5):
        b.p[16:24, 44 + i * 4:47 + i * 4] = (R1 if i < round(hull / 20) else D1)
    # Air gauge: a brass dial and a segmented tube
    d = np.hypot(b.y - 15.5, b.x - 84.5)
    b.p[d < 13] = B1
    b.p[(d < 13) & (b.y + b.x < 97)] = B2
    b.p[d < 10.6] = WHITE
    ang = np.degrees(np.arctan2(15.5 - b.y, b.x - 84.5))
    b.p[(d > 7.4) & (d < 10.6) & (ang > -45) & (ang < 25)] = G1
    b.p[(d > 7.4) & (d < 10.6) & (ang > 165)] = R1
    a = np.radians(210 - 240 * air / 100)
    for r in np.arange(0, 8.5, 0.25):
        b.p[int(round(15.5 - r * np.sin(a))), int(round(84.5 + r * np.cos(a)))] = BLACK
    b.p[14:17, 83:86] = B0
    b.text(100, 6, "AIR", S2)
    b.well(101, 110, 13, 27)
    for y0, x0 in ((23, 104), (19, 106), (15, 103)):             # rising bubbles
        b.p[y0:y0 + 2, x0:x0 + 2] = G1
    # The diver's helmet in the middle
    d = np.hypot((b.y - 16) * 1.0, b.x - 128)
    b.p[(d < 14.5) & (b.y < 31) & (b.y > 1)] = B1
    b.p[(d < 14.5) & (b.y > 1) & ((b.y - 16) + (b.x - 128) < -6)] = B2
    b.p[(d < 14.5) & (b.y > 1) & ((b.y - 16) + (b.x - 128) < -15)] = B3
    b.p[(d >= 13.2) & (d < 14.5) & (b.y > 1) & (b.y < 31)] = B0
    b.p[(d < 9) & (b.y > 1)] = B0
    b.p[(d < 7.6) & (b.y > 1)] = G0
    b.p[(d < 7.6) & (np.abs((b.y - 16) + (b.x - 128) + 4) < 1.6)] = G1
    b.p[(np.abs(b.x - 128) < 1) & (d < 7.6)] = B1
    b.p[15:17, 110 + 1:114] = B2
    b.p[15:17, 143:146] = B2
    # Tool and bolts
    b.well(152, 194)
    b.text(156, 7, "BOLTS", S2)
    for i in range(8):
        lit = i < round(bolts / 6.25)
        b.p[15:24, 156 + i * 4 + (i // 4) * 3:158 + i * 4 + (i // 4) * 3] = S1 if lit else D1
        b.p[14, 155 + i * 4 + (i // 4) * 3:159 + i * 4 + (i // 4) * 3] = S2 if lit else D1
    b.well(197, 225)
    b.number(201, 9, bolts, 2, B3, D0)
    b.well(229, 251)
    b.text(232, 7, "KEYS", S2)
    for i, c in enumerate((B2, D1, D1)):
        x = 232 + i * 6
        b.p[15:18, x:x + 4], b.p[16, x + 1:x + 3] = c, BLACK
        b.p[18:24, x + 1] = c
        b.p[21, x + 2], b.p[23, x + 2] = c, c
    for x in (1, 67, 146, 253):
        b.rivet(x, 3)
        b.rivet(x, 27)
    return b.p
