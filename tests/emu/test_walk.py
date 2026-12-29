# SPDX-License-Identifier: GPL-2.0-or-later
"""Levels made by the converter, walked by the Go reference, drawn by the GSU.

A Go program (converter/internal/views/lists) stands in random places of each level, half of the
time with all doors open, walks the level as the GSU will, and draws what it finds. The GSU draws
the same lists, with the textures that the converter stored, at the banks where it wants them. The
GSU, the Python model and the Go drawing must agree in every pixel; nothing may be drawn twice or
left out, and the GSU may not touch a bus that it was not given.

The levels are the six that are made by rules. With SLIPWAY_GRP=/path/to/DUKE3D.GRP the same is done
with those of that file. Of these, only counts are printed: their pictures never leave the memory of
this program. SLIPWAY_VIEWS sets the number of views for each level and shape, otherwise 90 of the made
levels and 30 of the player's.
"""
import collections
import os
import pathlib
import subprocess
import sys
import unittest

import numpy as np

ROOT = pathlib.Path(__file__).resolve().parents[2]
sys.path[:0] = [str(ROOT / "tests/emu"), str(ROOT / "tests/harness"), str(ROOT / "tools"), str(ROOT / "content/original/gen")]
import build  # noqa: E402
import draw_spec  # noqa: E402
import emu  # noqa: E402
import mkrom  # noqa: E402
import tables  # noqa: E402
import test_draw  # noqa: E402
from test_go import OPS  # noqa: E402

GRP = os.environ.get("SLIPWAY_GRP")
COUNTS = [int(os.environ.get("SLIPWAY_VIEWS") or n) for n in (90, 30)]
SEED, SHAPES = 1, test_draw.SHAPES
CHUNK, JOBS = 90, 8             # views for each process, and processes at a time
VIEW_BANK = build.VIEWS["wide"]         # of the test ROM; the converter's textures lie below
# numbers that the Go program gives for each view, in the order of spec.Work and spec.Counts
WORK = "pieces sides seen openings walls plains lines slopes fills objects things".split()
DRAWN = ("pieces flat_columns line_columns fills fill_columns fill_pixels wall_columns wall_pixels wall_repeats "
         "large_columns large_pixels later later_columns sprite_columns sprite_pixels").split()
View = collections.namedtuple("View", "level open horizon commands bytes work drawn picture")


class Views(collections.namedtuple("Views", "first textures views")):
    """Views, and the converter's textures with the number of their first bank."""
    def __repr__(self):         # an error names what it was called with, and must not show the player's data
        return f"{len(self.views)} views"


def look(grp, shape, count, seed=SEED, levels=()):
    """Views of the levels of a game file."""
    run = [ROOT / "build/lists", grp, shape, ROOT / f"build/{shape}/tables.bin", count, seed, *levels]
    out = subprocess.run(list(map(str, run)), capture_output=True)
    if out.returncode:
        raise RuntimeError(out.stderr.decode())
    data, names, window = out.stdout, dict(enumerate(OPS)), tables.View(shape)
    address, at = {name: i for i, name in names.items()}, 0

    def numbers(kind, n):
        nonlocal at
        at += np.dtype(kind).itemsize * n
        return np.frombuffer(data, kind, n, at - np.dtype(kind).itemsize * n)

    first, banks = map(int, numbers("<u4", 2))
    textures, views = numbers("u1", banks * build.BANK), []
    while at < len(data):
        level, opened, horizon, size = map(int, numbers("<u4", 4))
        work, drawn = (dict(zip(names, map(int, numbers("<u4", len(names))))) for names in (WORK, DRAWN))
        commands = draw_spec.unpack(numbers("<u2", size).tolist(), address)
        views.append(View(level, opened, horizon, commands, 2 * size, work, drawn,
                          numbers("u1", window.w * window.h).reshape(window.h, window.w)))
    return Views(first, textures, views)


class WalkRom(test_draw.Rom):
    """The scene ROM with other views, and with the converter's textures at the banks that its levels
    name. They need the room of the views for the tall shape, so both shapes use that of the wide one."""

    def __init__(self, shape, first, textures, views):
        old, build.VIEWS = build.VIEWS, dict.fromkeys(build.VIEWS, VIEW_BANK)   # run() forks: nobody else sees it
        super().__init__(shape, [(v.horizon, v.commands) for v in views])
        if first < build.TEXTURES or first * build.BANK + len(textures) > VIEW_BANK * build.BANK:
            raise ValueError(f"{len(textures)} bytes of textures from bank {first} on do not fit into the test ROM")
        self.data[first * build.BANK:][:len(textures)] = textures
        at = emu.labels(ROOT / f"build/{shape}/draw.lbl")["unpack_view"] % build.BANK + 4
        code = self.bank(mkrom.GSU_BANKS[SHAPES.index(shape)])
        if [*code[at:at + 3]] != [0xF0, old[shape], 0]:                         # iwt r0,#VIEW_BANK
            raise ValueError("unpack.gsu does not begin as this test expects")
        code[at + 1] = VIEW_BANK


def draw(shape, looked, begin):
    """Draw some views on the GSU. Returns what is wrong, illegal bus accesses, and the clocks of each view."""
    views = looked.views[begin:begin + CHUNK]
    rom = WalkRom(shape, looked.first, looked.textures, views)
    with open(os.memfd_create("rom"), "wb") as file:            # a file that is never on a disk
        rom.data.tofile(file)
        file.flush()
        rom.path = f"/proc/self/fd/{file.fileno()}"
        out, bus = test_draw.draw(shape, rom, 0, len(views), test_draw.reference(shape, 0, len(views), rom))
    wrong = collections.Counter()
    for o, v in zip(out, views):
        for name, pixels in (("GSU and Python differ", o["got"] != o["want"]), ("Go and Python differ", v.picture != o["want"]),
                             ("walls and floors do not cover it once", o["gaps"])):
            wrong[name] += bool(np.any(pixels))
    return {name: n for name, n in wrong.items() if n}, bus, [o["draw"] for o in out]


def run(grp, count, shapes=SHAPES, seed=SEED, levels=()):
    """Look and draw. Returns shape -> (views, what is wrong in how many of them, illegal bus accesses, clocks)."""
    looks = dict(zip(shapes, emu.parallel([(look, grp, shape, count, seed, levels) for shape in shapes], timeout=600)))
    jobs = [(draw, shape, looked, i) for shape, looked in looks.items() for i in range(0, len(looked.views), CHUNK)]
    parts = []
    for i in range(0, len(jobs), JOBS):
        parts += zip(jobs[i:i + JOBS], emu.parallel(jobs[i:i + JOBS], timeout=600))
    results = {}
    for shape, looked in looks.items():
        wrong, bus, clocks = zip(*(part for job, part in parts if job[1] == shape))
        results[shape] = (looked.views, dict(sum(map(collections.Counter, wrong), collections.Counter())),
                          tuple(map(sum, zip(*bus))), sum(clocks, []))
    return results


class Walk(unittest.TestCase):
    def compare(self, grp, name, count):
        for shape, (views, wrong, bus, clocks) in run(grp, count).items():
            levels = 1 + max(v.level for v in views)
            most = dict(bytes=max(v.bytes for v in views), things=max(v.drawn["later"] for v in views),
                        columns=max(v.drawn["later_columns"] for v in views), pieces=max(v.work["pieces"] for v in views))
            print(f"{name}, {shape}: {len(views)} views of {levels} levels, most of each: {most}; fields to draw one: median "
                  f"{np.median(clocks) / test_draw.FIELD:.2f}, most {max(clocks) / test_draw.FIELD:.2f}", file=sys.stderr)
            with self.subTest(shape):
                self.assertEqual((wrong, bus), ({}, (0, 0)))
                self.assertEqual(len(views), levels * count)
                self.assertEqual(sum(v.open for v in views), levels * (count // 2))

    def test_made_levels(self):
        self.compare(ROOT / "build/made/made.grp", "made levels", COUNTS[0])

    @unittest.skipUnless(GRP, "SLIPWAY_GRP does not name a file")
    def test_levels_of_the_player(self):
        self.compare(GRP, "the player's levels", COUNTS[1])


if __name__ == "__main__":
    unittest.main()
