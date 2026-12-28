# SPDX-License-Identifier: CC0-1.0
"""Colours for Tidebreak Station. Eleven 16-step ramps for the world, one for the
status bar, four for hardware sprites."""
import numpy as np

STEEL, RUST, TEAL, CONCRETE, AMBER, SEA, ALARM = range(7)       # colours 0-111
GLOW, WEED, COPPER, CERAMIC = 8, 9, 10, 11                      # colours 128-191
HUD_BASE, OBJ_BASE = 112, 192

# (dark end, middle, bright end), 0-255
RAMPS = {
    STEEL: ((0, 0, 0), (88, 98, 112), (214, 222, 230)),
    RUST: ((14, 4, 2), (124, 62, 30), (228, 146, 84)),
    TEAL: ((2, 10, 14), (28, 96, 100), (134, 206, 190)),
    CONCRETE: ((10, 9, 10), (104, 98, 88), (212, 204, 184)),
    AMBER: ((20, 8, 0), (184, 118, 16), (255, 226, 92)),
    SEA: ((2, 4, 20), (22, 70, 120), (150, 204, 226)),
    ALARM: ((16, 0, 4), (160, 28, 34), (255, 138, 110)),
    GLOW: ((0, 14, 18), (18, 150, 160), (206, 255, 244)),
    WEED: ((4, 10, 4), (62, 92, 40), (160, 184, 96)),
    COPPER: ((14, 6, 8), (128, 72, 58), (236, 178, 138)),
    CERAMIC: ((12, 12, 16), (134, 136, 130), (244, 242, 226)),
}
HUD = [(0, 0, 0), (14, 18, 24), (30, 38, 48), (50, 62, 76), (78, 92, 106), (120, 134, 146),
       (176, 188, 194), (236, 242, 240), (52, 28, 14), (120, 70, 28), (196, 132, 48), (250, 210, 110),
       (150, 24, 30), (244, 80, 62), (20, 104, 104), (96, 228, 206)]


def snes(rgb):
    r, g, b = (int(round(min(255, max(0, c)) * 31 / 255)) for c in rgb)
    return r | g << 5 | b << 10


def ramp(ends):
    dark, mid, bright = (np.array(c, float) for c in ends)
    out = []
    for i in range(16):
        # Texels use steps 8-15, so the middle colour sits at step 10.
        out.append(dark + (mid - dark) * i / 10 if i < 10 else mid + (bright - mid) * (i - 10) / 5)
    return out


def build(obj_rows):
    """obj_rows: up to four lists of 16 RGB colours for hardware sprites."""
    pal = [0] * 256
    for r, ends in RAMPS.items():
        pal[r * 16:r * 16 + 16] = [snes(c) for c in ramp(ends)]
    pal[HUD_BASE:HUD_BASE + 16] = [snes(c) for c in HUD]
    for i, row in enumerate(obj_rows):
        pal[OBJ_BASE + i * 16:OBJ_BASE + i * 16 + len(row)] = [snes(c) for c in row]
    return pal
