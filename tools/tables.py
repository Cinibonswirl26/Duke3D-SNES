#!/usr/bin/env python3
# SPDX-License-Identifier: GPL-2.0-or-later
"""Lookup tables for the GSU drawing code, and the window geometry they depend on.

    tables.py {tall,wide} -o tables.bin

Table bank layout (GSU bank $01, from $8000):
  $8000  reciprocals: 4,096 words, R[m] = 2^22 / m rounded up, at most 32767
  $A000  floor and ceiling gradients: 512 bytes per class, one page for even and
         one for odd columns; byte k is the brightness 8-15 at row (horizon + k - 128)
"""
import argparse
import math

import numpy as np

RECIP, GRADIENT = 0x8000, 0xA000
PLANES = 16                     # classes by height above or below the eye
SKY, WATER, WATER_PHASES = 16, 17, 4
CLASSES = WATER + WATER_PHASES
PIXEL_ASPECT = 8 / 7            # a SNES pixel is wider than it is high


class View:
    """Window size and focal lengths; the horizontal field of view is 90 degrees."""

    def __init__(self, name):
        self.name = name
        self.wide = name == "wide"
        self.w, self.h = (128, 88) if self.wide else (112, 128)
        self.fx = self.w / 2
        rows = 2 if self.wide else 1                    # scanlines per picture row
        self.fy = self.fx * 2 * PIXEL_ASPECT / rows     # each column is 2 dots wide
        self.step_x, self.step_y = (1, 128) if self.wide else (128, 1)
        self.light_shift = 12 if self.wide else 11      # LIGHT_SHIFT in draw.inc

    def scale(self, depth):
        return 4096 * self.fy / depth

    @property
    def shade_depth(self):      # each this much depth darkens by one step
        return (1 << self.light_shift - 2) * self.fy / 256


def recip():
    m = np.arange(4096)
    m[0] = 1
    return np.minimum(32767, -(-(1 << 22) // m)).astype("<u2")


def plane_height(c):
    return 8 * 2 ** (c * 6 / (PLANES - 1))              # 8 to 512 units


def plane_class(height):
    h = max(8.0, min(512.0, abs(height)))
    return round(math.log2(h / 8) * (PLANES - 1) / 6)


DITHER = np.array([[0.125, 0.625], [0.875, 0.375]])     # [column parity][row parity]


def gradient(view):
    k = np.arange(256)
    away = np.abs(k - 128 + 0.5)
    out = np.zeros((CLASSES, 2, 256), np.uint8)
    for parity in range(2):
        t = DITHER[parity][k & 1]
        for c in range(PLANES):
            depth = plane_height(c) * view.fy / away
            out[c, parity] = 15 - np.minimum(7, np.floor(depth / view.shade_depth + t))
        # Sky: bright at the horizon, darker higher up, with thin cloud bands.
        up = (128 - k) / (view.h / 2)
        cloud = 1.2 * np.exp(-((up - 0.42) / 0.05) ** 2) + 0.9 * np.exp(-((up - 0.7) / 0.03) ** 2)
        out[SKY, parity] = np.clip(np.floor(14.5 - 5.5 * np.clip(up, 0, 1.2) + cloud + t), 8, 15)
        # Water: ripples that get finer with distance, in four phases.
        depth = 48 * view.fy / away
        for p in range(WATER_PHASES):
            ripple = (np.sin(depth / 9 + p * math.pi / 2) + np.sin(depth / 23 - p * math.pi / 2)) * 1.1
            ripple *= np.clip(260 / depth, 0, 1)
            out[WATER + p, parity] = np.clip(np.floor(12.6 - depth / view.shade_depth / 1.6 + ripple + t), 8, 15)
    return out


def page(cls, parity=0):
    return (GRADIENT >> 8) + cls * 2 + parity


def main():
    ap = argparse.ArgumentParser(description=__doc__.split("\n")[0])
    ap.add_argument("shape", choices=["tall", "wide"])
    ap.add_argument("-o", "--output", required=True)
    a = ap.parse_args()
    with open(a.output, "wb") as f:
        f.write(recip().tobytes() + gradient(View(a.shape)).tobytes())


if __name__ == "__main__":
    main()
