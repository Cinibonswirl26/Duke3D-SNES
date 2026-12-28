# SPDX-License-Identifier: CC0-1.0
"""The scuttler: a three-legged hull-scraping machine that has run wild.

A squat boiler on splayed legs, one round lamp for an eye, a spinning wire brush
on one arm and a scraper blade on the other. 64x64 texels, 56 units tall.
"""
import numpy as np

import solid
from palette import ALARM, AMBER, COPPER, GLOW, RUST, STEEL, TEAL

SIZE = 64
#            material -> (ramp, gain, floor)
MATERIALS = [(AMBER, 1.0, 0.0), (STEEL, 1.0, 0.0), (COPPER, 1.0, 0.0), (ALARM, 0.9, 0.25),
             (GLOW, 0.5, 0.62), (RUST, 0.95, 0.0), (TEAL, 1.0, 0.0), (STEEL, 0.35, 0.0)]
SHELL, METAL, BRASS, RED, EYE, WORN, PAINT, DARK = range(len(MATERIALS))


def model(p, step, spin):
    """Units: 1 texel. y = 0 is the floor. step: -1..1 leg swing."""
    s = solid
    body = s.egg(p, (0, 30, 0), (15.5, 12.5, 13))
    belt = s.ring(p, (0, 30, 0), (0, 1, 0), 14.6, 1.7)
    parts = [(body, SHELL), (belt, WORN),
             (s.drum(p, (0, 41, -1), (0, 46, -1), 7.5), PAINT),
             (s.drum(p, (5, 44, -5), (5, 56, -7), 2.4), WORN),
             (s.ring(p, (5, 56, -7), (0, 1, 0), 2.4, 0.9), METAL),
             (s.drum(p, (0, 32, 9), (0, 32, 14.5), 7.4), METAL),
             (s.ball(p, (0, 32, 12.2), 5.4), EYE),
             (s.rod(p, (-9, 39, 7), (9, 39, 7), 1.1), RED)]
    for k, (ax, az) in enumerate(((-1, 0.55), (1, 0.55), (0.1, -1))):
        swing = step * (1 if k == 0 else -1 if k == 1 else 0.4)
        hip = (ax * 11, 22, az * 8)
        knee = (ax * 22, 21 + 2.5 * swing, az * 13 + 4 * swing)
        foot = (ax * 19, 2.2 + max(0, swing) * 4, az * 14 + 7 * swing)
        parts += [(s.rod(p, hip, knee, 3.2, 2.6), METAL), (s.ball(p, knee, 3.6), BRASS),
                  (s.rod(p, knee, foot, 2.6, 1.8), METAL), (s.egg(p, foot, (4.4, 2.2, 5)), DARK)]
    # Left arm: brush. Right arm: scraper.
    parts += [(s.rod(p, (-14, 33, 4), (-23, 38, 10), 2.4), PAINT), (s.ball(p, (-23, 38, 10), 3.2), BRASS),
              (s.rod(p, (-23, 38, 10), (-24, 31, 18), 2.0), METAL)]
    a = np.radians(spin)
    hub = (-24, 30, 20)
    parts.append((s.drum(p, (-24, 30, 18.5), (-24, 30, 21.5), 4.2), RED))
    for k in range(8):
        t = a + k * np.pi / 4
        tip = (hub[0] + 7.6 * np.cos(t), hub[1] + 7.6 * np.sin(t), hub[2])
        parts.append((s.rod(p, hub, tip, 0.95), METAL if k % 2 else WORN))
    parts += [(s.rod(p, (14, 33, 4), (23, 35, 9), 2.4), PAINT), (s.ball(p, (23, 35, 9), 3.2), BRASS),
              (s.rod(p, (23, 35, 9), (23, 25, 18), 2.0), METAL),
              (s.box(p, (23, 20, 20), (5.5, 4.5, 0.9)), METAL)]
    return parts


def picture(turn, step, spin):
    lit, mat = solid.render(lambda p: model(solid.turn(p, turn), step, spin), SIZE, SIZE,
                            (0, 29.5, 120), (0, 0, -1), (1, 0, 0), (0, 1, 0), 1.0)
    out = np.zeros((SIZE, SIZE), np.uint8)
    for m, (ramp, gain, floor) in enumerate(MATERIALS):
        here = mat == m
        level = np.clip(np.floor(np.clip(lit * gain + floor, 0, 0.999) * 8), 0, 7)
        out[here] = (ramp * 16 + 8 + level + 1)[here]           # stored plus 1; 0 is clear
    return out


# name: (turn, leg swing, brush angle)
FRAMES = [(0, 0.0, 0), (0, 1.0, 22), (0, -1.0, 11), (45, 0.6, 5), (90, 0.8, 15), (-45, -0.6, 30)]


def build():
    return [picture(*f) for f in FRAMES]
