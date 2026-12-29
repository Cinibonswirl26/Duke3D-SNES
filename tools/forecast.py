#!/usr/bin/env python3
# SPDX-License-Identifier: GPL-2.0-or-later
"""Forecast how often the engine will reach 20 and 15 pictures a second in the levels of a game file.

    make rom build/lists
    SLIPWAY_GRP=/path/to/DUKE3D.GRP python3 tools/forecast.py [--views 600] [--save numbers.json]

The converter builds the levels, and the reference walk looks into each from random places where a player
can stand, half of the time with all doors open (converter/internal/views). Drawing is measured: every
list is drawn on the emulated GSU, and its picture must be the one of the reference. The 3D work in front
of it, which finds out what is in view, is not written yet. So the walk counts what it consists of, and
each kind of work gets a price from the list below. Only numbers are printed or saved.

A view takes the upload of the picture, then all GSU work and 10% on top of it. The GSU cannot draw while
a picture is on its way to the screen. 20 pictures a second allow 3 fields for a view, 15 allow 4.
Moving enemies, shots and waiting for the CPU are not counted.
"""
import argparse
import json
import os
import pathlib
import sys

import numpy as np

ROOT = pathlib.Path(__file__).resolve().parents[1]
sys.path[:0] = [str(ROOT / "tests/emu")]
import test_walk  # noqa: E402

FIELD = test_walk.test_draw.FIELD       # GSU clocks
RATES = {20: 3, 15: 4}                  # pictures a second -> fields for each
UPLOAD = dict(tall=0.35, wide=0.31)     # fields; measured, docs/results.md, M2
MARGIN = 1.1                            # guessed

# The trial did one simple job after the other, from the code cache, on the emulated GSU. It is not the
# code that will be used; see docs/results.md.
TRIAL = "measured on a trial program"
PARTS = "estimated from its parts"      # of the same trial
GUESS = "guessed"
# what the walk counts (spec.Work): clocks for each, where they come from, what it is
PRICES = {
    "walls": (2891, TRIAL, "piece of a side with a texture: projecting it, its edges, its texture position"),
    "plains": (1950, PARTS, "piece of a side without a texture"),
    "pieces": (315, TRIAL, "convex piece entered"),
    "sides": (112, TRIAL, "side of a piece entered: is it seen?"),
    "seen": (263, TRIAL, "side in view"),
    "openings": (146, TRIAL, "room beyond an opening looked at"),
    "slopes": (248, TRIAL, "sloping plane of a room entered or looked at"),
    "lines": (1360, GUESS, "command with sloping edges"),
    "fills": (1300, GUESS, "command for a sloping floor or ceiling"),
    "objects": (350, GUESS, "object looked at"),
    "things": (2500, GUESS, "object or see-through wall drawn"),
}
LOAD = 2700                             # PARTS: fill the code cache, 32 blocks of 80 clocks, and get there
VIEW = (25500, GUESS, "each view: the camera, the nearest opening each time")
VIEW_LOADS = 6                          # GUESS: how often code is loaded for a view, whatever is in it
COLLISION = 75000                       # GUESS: for each picture
OLD = dict(pieces=120, sides=130, walls=1000, plains=1000, lines=600, fills=400, objects=300, things=1000)


def old_guess(work):
    """The 3D work as docs/m3-plan.md guessed it."""
    return VIEW[0] + sum(clocks * work[name] for name, clocks in OLD.items())


def geometry(work, loads):
    """The 3D work of a view, if code is loaded so often for each piece entered."""
    return (VIEW[0] + VIEW_LOADS * LOAD + loads * LOAD * work["pieces"]
            + sum(price[0] * work[name] for name, price in PRICES.items()))


KINDS = {"guessed 3D prices": old_guess, "always in the code cache": lambda w: geometry(w, 0),
         "one load a piece": lambda w: geometry(w, 1), "two loads a piece": lambda w: geometry(w, 2)}


def fields(shape, views, clocks, work):
    """How long each view takes."""
    return np.array([UPLOAD[shape] + MARGIN * (work(v.work) + c + COLLISION) / FIELD for v, c in zip(views, clocks)])


def shares(times):
    return "/".join(f"{100 * (times <= most).mean():.1f}" for most in RATES.values())


def report(shape, views, clocks):
    """Print the shares of views that are in time. Returns them for one line of docs/results.md each."""
    level, opened = np.array([v.level for v in views]), np.array([v.open for v in views], bool)
    levels = range(level.max() + 1)
    print(f"\n{shape}: {(~opened).sum()} views with the doors as they are at the start, {opened.sum()} with all open. "
          f"Percent of views in time for {' / '.join(map(str, RATES))} fps")
    print(f"{'3D work':26}{'all':>12}" + "".join(f"{f'level {i + 1}':>12}" for i in levels)
          + f"{'doors open':>12}   fields: median, 95%, most")
    out = {}
    for name, work in KINDS.items():
        t = fields(shape, views, clocks, work)
        shut = t[~opened]
        print(f"{name:26}{shares(shut):>12}" + "".join(f"{shares(t[~opened & (level == i)]):>12}" for i in levels)
              + f"{shares(t[opened]):>12}   " + ", ".join(f"{x:.2f}" for x in np.percentile(shut, [50, 95, 100])))
        out[name] = {rate: float((shut <= most).mean()) for rate, most in RATES.items()}
    return out


def main():
    ap = argparse.ArgumentParser(description=__doc__.split("\n")[0])
    ap.add_argument("grp", nargs="?", default=os.environ.get("SLIPWAY_GRP"), help="the game file; or name it in SLIPWAY_GRP")
    ap.add_argument("--views", type=int, default=600, help="for each level and shape, half of them with all doors open")
    ap.add_argument("--seed", type=int, default=1)
    ap.add_argument("--save", help="write the counts and clocks of all views to this file")
    a = ap.parse_args()
    if not a.grp:
        ap.error("no game file is given")
    print("Clocks:")
    for name, (clocks, source, what) in dict(PRICES, view=VIEW).items():
        print(f"  {clocks:6,} {name:9} {source:28} {what}")
    print(f"  {LOAD:6,} {'load':9} {PARTS:28} filling the code cache; {VIEW_LOADS} for each view ({GUESS})\n"
          f"  {COLLISION:6,} {'collision':9} {GUESS}\nDrawing is measured. {MARGIN - 1:.0%} on top of all GSU work is {GUESS}.")
    saved = {}
    for shape, (views, wrong, bus, clocks) in test_walk.run(a.grp, a.views, seed=a.seed).items():
        if wrong or any(bus):
            sys.exit(f"{shape}: the pictures are not right, so the clocks may not be either: {wrong}, illegal bus accesses {bus}")
        report(shape, views, clocks)
        saved[shape] = [dict(level=v.level, open=v.open, bytes=v.bytes, work=v.work, drawn=v.drawn, clocks=c)
                        for v, c in zip(views, clocks)]
    if a.save:
        pathlib.Path(a.save).write_text(json.dumps(saved))


if __name__ == "__main__":
    main()
