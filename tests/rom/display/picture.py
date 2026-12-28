#!/usr/bin/env python3
# SPDX-License-Identifier: GPL-2.0-or-later
"""Assets for the display test, and what each field must look like."""
import functools
import pathlib
import sys

import numpy as np

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parents[3] / "tools"))
import vidbank  # noqa: E402

# Every index has its own colour, so a screenshot can be turned back into indices.
PALETTE = [vidbank.colour(i & 31, i >> 5, (i * 7) & 31) for i in range(256)]
TILE = np.fromfunction(lambda y, x: (x ^ y) & 15, (16, 16), dtype=np.int16)
HUD = np.fromfunction(lambda y, x: ((y // 8 * 32 + x // 8) * 5 + x % 8 + y % 8 * 3) & 15, (32, 256), dtype=int)


class Shape:
    def __init__(self, wide):
        self.wide = wide
        self.w, self.h = (128, 88) if wide else (112, 128)
        self.top = 9 if wide else 33
        self.lines = 176 if wide else 128
        self.left = 0 if wide else 16
        self.hud = self.top + self.lines
        self.blank = self.hud + 32


@functools.lru_cache(maxsize=4)
def _window(wide, frame):
    """The picture and status bar without sprites, read-only."""
    shape = Shape(wide)
    out = np.zeros((224, 256), np.int16)
    x, y = np.arange(shape.w), np.arange(shape.h)
    c = (frame * 73 + x * 5) & 255
    view = y[:, None] ^ c[None, :]
    view = view.repeat(2, 1).repeat(shape.lines // shape.h, 0)
    t = shape.top - 1
    out[t:t + shape.lines, shape.left:shape.left + view.shape[1]] = view
    out[shape.hud - 1:shape.hud + 31] = np.where(HUD, 112 + HUD, 0)
    out.flags.writeable = False
    return out


def field(shape, frame, sprite_field):
    """Colour indices for scanlines 1-224: any pixel, exactly."""
    out = _window(shape.wide, frame).copy()
    for i in reversed(range(40)):                 # lower sprite numbers go on top
        sx = ((i & 7) * 32 + (i >> 3) * 8 + sprite_field) & 255
        sy = shape.top + 3 + (i >> 3) * 24
        px = TILE[:, :256 - sx]
        area = out[sy:sy + 16, sx:sx + 16]
        np.copyto(area, 192 + 16 * (i & 3) + px, where=px != 0)
    return out


def main(out):
    obj = np.zeros((128, 128), int)
    obj[:16, :16] = TILE
    for wide in (False, True):
        p = pathlib.Path(out) / ("assets_wide.bin" if wide else "assets_tall.bin")
        p.write_bytes(vidbank.build(wide, HUD, PALETTE, obj))


if __name__ == "__main__":
    main(sys.argv[1])
