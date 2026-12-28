# SPDX-License-Identifier: GPL-2.0-or-later
"""Build the 32 KB of video assets that engine/cpu/video.s loads (see view.inc)."""
import numpy as np

SIZE = 0x8000
M7MAP, HUDCHR, HUDMAP, PALETTE, OBJ = 0x0000, 0x4000, 0x5000, 0x5800, 0x6000
HUD_PALETTE = 7


TALL_ROW = 32                   # map row where the TALL picture starts


def m7map():
    """Mode 7 tile map: 128x128 entries, in the order DMA leaves the tiles.

    Both window shapes have their own place in it, so changing shape loads nothing.
    Tile 255 elsewhere: TALL shows some of it beside its window and keeps it blank."""
    m = np.full((128, 128), 255, np.uint8)
    for x in range(16):                                  # WIDE, two copies, axes swapped
        for i in range(11):
            shared = i + 5                               # rows 40-87, stored once
            m[x, i] = (i if i < 5 else shared) * 16 + x
            m[x, 16 + i] = (i + 5 if i < 5 else shared) * 16 + x
    for x in range(14):                                  # TALL
        for y in range(16):
            m[TALL_ROW + y, x] = x * 16 + y
    return m


def tiles4(pixels):
    """8x8 tiles, 4 bits per pixel, from an array whose sides are multiples of 8."""
    h, w = pixels.shape
    out = bytearray()
    for ty in range(0, h, 8):
        for tx in range(0, w, 8):
            t = pixels[ty:ty + 8, tx:tx + 8].astype(int)
            planes = [[sum(((int(t[y, x]) >> p) & 1) << (7 - x) for x in range(8)) for y in range(8)]
                      for p in range(4)]
            for a, b in ((0, 1), (2, 3)):
                for y in range(8):
                    out += bytes((planes[a][y], planes[b][y]))
    return bytes(out)


def colour(r, g, b):
    return r | g << 5 | b << 10


def build(hud, palette, obj):
    """hud: 32x256 array of 0-15; palette: 256 15-bit colours; obj: 128 wide, 0-15."""
    bank = bytearray(SIZE)
    bank[M7MAP:M7MAP + 0x4000] = m7map().tobytes()
    chars = tiles4(hud)
    bank[HUDCHR:HUDCHR + len(chars)] = chars
    entries = (np.arange(128) | HUD_PALETTE << 10).astype("<u2")
    bank[HUDMAP:HUDMAP + 256] = entries.tobytes()
    bank[PALETTE:PALETTE + 512] = np.asarray(palette, "<u2").tobytes()
    chars = tiles4(obj)
    if len(chars) > SIZE - OBJ:
        raise ValueError("sprite sheet is over 8 KB")
    bank[OBJ:OBJ + len(chars)] = chars
    return bytes(bank)
