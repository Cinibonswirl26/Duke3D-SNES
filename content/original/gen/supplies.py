# SPDX-License-Identifier: CC0-1.0
"""Small things to find in Tidebreak Station: four pictures of 32x32 in one 64x64 slot."""
import numpy as np

from palette import ALARM, AMBER, CERAMIC, COPPER, GLOW, STEEL

Y, X = np.mgrid[0:32, 0:32]
NAMES = {"tank": (0, 0), "lamp": (32, 0), "ration": (0, 32), "cell": (32, 32)}   # first column, first row


def shaded(ramp, level):
    return ramp * 16 + 8 + np.clip(np.floor(np.clip(level, 0, 0.999) * 8), 0, 7).astype(int)


def paint(out, mask, ramp, level):
    out[mask] = shaded(ramp, np.broadcast_to(level, out.shape))[mask] + 1       # 0 is transparent


def barrel(left, right):
    """Light from the upper left on something round and upright."""
    c = (X - left + 0.5) / (right - left)
    return np.where((c > 0) & (c < 1), 0.3 + 0.6 * np.exp(-((c - 0.3) / 0.28) ** 2), 0)


def tank():
    out = np.zeros((32, 32), int)
    paint(out, (X >= 9) & (X < 23) & (Y >= 8) & (Y < 32), ALARM, barrel(9, 23))
    paint(out, (X >= 9) & (X < 23) & (Y >= 17) & (Y < 21), CERAMIC, barrel(9, 23) + 0.1)
    paint(out, (X >= 12) & (X < 20) & (Y >= 4) & (Y < 8), STEEL, barrel(12, 20))
    paint(out, (X >= 8) & (X < 24) & (Y >= 1) & (Y < 4), STEEL, barrel(8, 24) + 0.1)
    return out


def lamp():
    out = np.zeros((32, 32), int)
    d = np.hypot(X - 15.5, Y - 13)
    paint(out, d < 9, GLOW, 1.05 - d / 14)
    paint(out, (np.abs(X - 15.5) < 10) & (np.abs(Y - 13) < 1), COPPER, 0.5)
    paint(out, (np.abs(d - 9.5) < 1.2), COPPER, 0.6 - (Y - 13) / 40)
    paint(out, (X >= 11) & (X < 21) & (Y >= 22) & (Y < 32), STEEL, barrel(11, 21))
    paint(out, (X >= 8) & (X < 24) & (Y >= 29), STEEL, barrel(8, 24) + 0.15)
    return out


def ration():
    out = np.zeros((32, 32), int)
    paint(out, (X >= 4) & (X < 28) & (Y >= 14), AMBER, 0.62 - (Y - 14) / 50)
    paint(out, (X >= 3) & (X < 29) & (Y >= 11) & (Y < 15), AMBER, 0.85)
    paint(out, (X >= 11) & (X < 21) & (Y >= 18) & (Y < 28), CERAMIC, 0.9)
    paint(out, (np.abs(X - 15.5) < 1.5) & (Y >= 19) & (Y < 27) | (np.abs(Y - 22.5) < 1.5) & (X >= 12) & (X < 20),
          GLOW, 0.35)
    return out


def cell():
    out = np.zeros((32, 32), int)
    for x in (4, 17):
        paint(out, (X >= x) & (X < x + 11) & (Y >= 10), STEEL, barrel(x, x + 11))
        paint(out, (X >= x) & (X < x + 11) & (Y >= 15) & (Y < 26), GLOW, barrel(x, x + 11))
        paint(out, (X >= x + 3) & (X < x + 8) & (Y >= 7) & (Y < 10), COPPER, barrel(x + 3, x + 8))
    return out


def build():
    """One 64x64 slot."""
    sheet = np.zeros((64, 64), np.uint8)
    for name, (x, y) in NAMES.items():
        sheet[y:y + 32, x:x + 32] = globals()[name]()
    return sheet
