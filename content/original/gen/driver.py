# SPDX-License-Identifier: CC0-1.0
"""The rivet driver: the diver's own tool, held in a heavy rubber glove. Drawn as
hardware sprites, 64x64 dots, 15 colours."""
import numpy as np

import solid

METAL, BRASS, GLOVE, HOSE, TANK, DARK = range(6)
TONES = {METAL: (120, 138, 152), BRASS: (200, 140, 58), GLOVE: (52, 96, 66), HOSE: (60, 54, 62),
         TANK: (176, 52, 44), DARK: (38, 42, 52)}


def model(p):
    s = solid
    return [
        (s.drum(p, (2, 9, 0), (-9, 21, 44), 5.2), METAL),               # barrel
        (s.drum(p, (-7.6, 19.4, 38), (-9.2, 21.2, 45), 7.2), BRASS),    # nose ring
        (s.drum(p, (-9.1, 21.1, 44.6), (-9.6, 21.6, 46.4), 3.4), DARK),
        (s.drum(p, (-2.2, 13.6, 17), (-3.4, 15, 22), 7.0), DARK),
        (s.box(p, (5, 6, -6), (8.2, 8.4, 13), 3), METAL),               # body
        (s.drum(p, (6, 18, -14), (1.5, 20.5, 10), 4.6), TANK),          # air bottle
        (s.ring(p, (5.0, 18.6, -8), (-0.25, 0.14, 0.95), 4.7, 0.8), BRASS),
        (s.ring(p, (2.6, 19.9, 4), (-0.25, 0.14, 0.95), 4.7, 0.8), BRASS),
        (s.rod(p, (9, 14, -16), (22, 2, -12), 2.6), HOSE), (s.rod(p, (22, 2, -12), (27, -22, -8), 2.8), HOSE),
        (s.drum(p, (-4.4, 9, -8), (-6.2, 9, -8), 3.8), BRASS),          # pressure dial
        (s.egg(p, (7, -8, -6), (10.5, 9.5, 11)), GLOVE),                # glove
        (s.rod(p, (-2.5, -3, 3), (6, -3.5, 5), 4.0), GLOVE),
        (s.rod(p, (-3, -9, 1), (6, -10, 4), 3.9), GLOVE),
        (s.rod(p, (-1.5, -14.5, -1), (7, -16, 2), 3.7), GLOVE),
        (s.rod(p, (10, -14, -10), (22, -38, -22), 8.5, 10.5), GLOVE),   # sleeve
        (s.ring(p, (14.6, -23, -14.6), (0.45, -0.8, -0.4), 9.8, 1.7), DARK),
    ]


def build():
    """Return (64x64 array of 0-15, 16 RGB colours). 0 is clear."""
    lit, mat = solid.render(model, 64, 64, (38, 52, -112), (-0.27, -0.33, 0.9), (-0.96, 0, -0.29), (0, 0.94, 0.34),
                            1.02, light=(0.55, 0.8, -0.45))
    # A few tones per material, shared where they are close.
    levels = {METAL: 4, BRASS: 3, GLOVE: 3, HOSE: 1, TANK: 2, DARK: 2}
    out, colours, index = np.zeros((64, 64), np.uint8), [(0, 0, 0)], 1
    for m, n in levels.items():
        for k in range(n):
            f = 0.75 if n == 1 else 0.34 + 1.12 * k / (n - 1)
            base = np.array(TONES[m], float)
            colours.append(tuple(np.clip(base * f + max(0, f - 1) * 70, 0, 255)))
        level = np.clip(np.floor(np.clip(lit * 1.02, 0, 0.999) * n), 0, n - 1).astype(int)
        here = mat == m
        out[here] = (index + level)[here]
        index += n
    assert index == 16
    return out, colours


def crosshair():
    """16x16, colour 1 outline and colour 2 centre of its own palette."""
    y, x = np.mgrid[0:16, 0:16]
    d = np.hypot(y - 7.5, x - 7.5)
    out = np.zeros((16, 16), np.uint8)
    gap = (np.minimum(abs(y - 7.5), abs(x - 7.5)) > 1.6)
    out[(np.abs(d - 5.5) < 0.75) & gap] = 2
    out[7:9, 7:9] = 1
    return out, [(0, 0, 0), (255, 240, 170), (120, 236, 214)]
