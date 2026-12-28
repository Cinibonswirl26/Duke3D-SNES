# SPDX-License-Identifier: GPL-2.0-or-later
"""Build the 64 KB video asset bank that engine/cpu/video.s loads (see view.inc)."""
import numpy as np

BANK = 0x10000
M7MAP, HUDCHR, HUDMAP, PALETTE, OBJ = 0x0000, 0x4000, 0x5000, 0x5800, 0x6000
HUD_PALETTE = 7


def m7map(wide):
    """Mode 7 tile map: 128x128 entries, matching the DMA tile order of each shape."""
    m = np.full((128, 128), 255, np.uint8)
    if wide:
        for x in range(16):
            for i in range(11):
                shared = i + 5                           # rows 40-87, stored once
                m[x, i] = (i if i < 5 else shared) * 16 + x
                m[x, 16 + i] = (i + 5 if i < 5 else shared) * 16 + x
    else:
        for x in range(14):
            for y in range(16):
                m[y, x] = x * 16 + y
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


def build(wide, hud, palette, obj):
    """hud: 32x256 array of 0-15; palette: 256 15-bit colours; obj: 128 wide, 0-15."""
    bank = bytearray(BANK)
    bank[M7MAP:M7MAP + 0x4000] = m7map(wide).tobytes()
    chars = tiles4(hud)
    bank[HUDCHR:HUDCHR + len(chars)] = chars
    entries = (np.arange(128) | HUD_PALETTE << 10).astype("<u2")
    bank[HUDMAP:HUDMAP + 256] = entries.tobytes()
    bank[PALETTE:PALETTE + 512] = np.asarray(palette, "<u2").tobytes()
    chars = tiles4(obj)
    if len(chars) > 0x4000:
        raise ValueError("sprite sheet is over 16 KB")
    bank[OBJ:OBJ + len(chars)] = chars
    return bytes(bank)
