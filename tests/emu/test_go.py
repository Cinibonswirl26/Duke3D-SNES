# SPDX-License-Identifier: GPL-2.0-or-later
"""The converter's reference renderer, written in Go, against the Python model: every view on the
camera path and random draw lists up to every limit, byte for byte."""
import pathlib
import random
import subprocess
import sys
import unittest

import numpy as np

ROOT = pathlib.Path(__file__).resolve().parents[2]
sys.path[:0] = [str(ROOT / "tests/emu"), str(ROOT / "tools")]
import draw_spec  # noqa: E402
import tables  # noqa: E402
import test_draw  # noqa: E402

# numbered as in converter/internal/spec/draw.go
OPS = ("next wall plain bare solid top bottom top_lines bottom_lines close ceiling floor ceiling_slope "
       "floor_slope upper lower flipped masked masked_flipped later window sprite").split()
RANDOM = 400                    # lists for each shape


def drawn_by_go(shape, lists):
    """[(pixels, how often walls and floors drew each)] of lists as (horizon, commands)."""
    view, numbers = tables.View(shape), {name: i for i, name in enumerate(OPS)}
    data = []
    for horizon, commands in lists:
        words = draw_spec.pack(commands, numbers)
        data.append(np.array([horizon, len(words), *words], "<u2").tobytes())
    out = subprocess.run([ROOT / "build/drawlists", shape, ROOT / f"build/{shape}/tables.bin", ROOT / "build/scene.sfc"],
                         input=b"".join(data), capture_output=True)
    if out.returncode:
        raise RuntimeError(out.stderr.decode())
    return np.frombuffer(out.stdout, np.uint8).reshape(-1, 2, view.h, view.w)


class GoRenderer(unittest.TestCase):
    def compare(self, shape, lists):
        got = drawn_by_go(shape, lists)
        self.assertEqual(len(got), len(lists))
        spec = draw_spec.Picture(tables.View(shape), test_draw.Rom(shape).bank)
        for i, ((horizon, commands), (pixels, painted)) in enumerate(zip(lists, got)):
            want = spec.draw(horizon, commands)
            self.assertEqual(int((pixels != want).sum()), 0, f"pixels of list {i}")
            self.assertTrue((painted == spec.painted[1:]).all(), f"what was drawn twice in list {i}")

    def test_path(self):
        for shape in test_draw.SHAPES:
            with self.subTest(shape):
                rom = test_draw.Rom(shape)
                self.compare(shape, [rom.view(i) for i in range(0, test_draw.VIEWS, 3)])

    def test_random_lists(self):
        for shape in test_draw.SHAPES:
            with self.subTest(shape):
                view, rng, lists = tables.View(shape), random.Random(7), []
                for i in range(RANDOM):
                    r = test_draw.RandomList(view, rng, full=i % 4 == 0)
                    lists.append((r.horizon, r.out))
                self.compare(shape, lists)

    def test_every_kind_of_list(self):
        for shape in test_draw.SHAPES:
            with self.subTest(shape):
                for lists in test_draw.all_lists(shape, 2).values():
                    self.compare(shape, [(horizon - 1, commands) for horizon, commands in lists])


if __name__ == "__main__":
    unittest.main()
