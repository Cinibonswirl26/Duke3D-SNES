# SPDX-License-Identifier: GPL-2.0-or-later
"""M1: every pixel of every field, for both window shapes.

Each frame has a different pattern, so a picture that mixes two frames (tearing),
drops an upload or slips a line cannot match. SLIPWAY_FIELDS sets the length.
"""
import os
import pathlib
import sys
import unittest

import numpy as np

ROOT = pathlib.Path(__file__).resolve().parents[2]
sys.path[:0] = [str(ROOT / "tests/harness"), str(ROOT / "tests/rom/display")]
import emu  # noqa: E402
import picture  # noqa: E402

FIELDS = int(os.environ.get("SLIPWAY_FIELDS", 3600))


def labels(path):
    out = {}
    for line in path.read_text().splitlines():
        _, addr, name = line.split()
        out[name.lstrip(".")] = int(addr, 16)
    return out


def watch(shape_name, fields, ram_cost, core="bsnes-jg"):
    shape = picture.Shape(shape_name == "wide")
    lab = labels(ROOT / f"build/display_{shape_name}.lbl")
    rom = ROOT / f"build/display_{shape_name}.sfc"
    m = emu.Bsnes(rom, ram_read_cost=ram_cost) if core == "bsnes-jg" else emu.Libretro(rom, core)

    def word(name):             # None in an emulator that hides work RAM
        return None if m.wram is None else int(m.wram[lab[name]]) | int(m.wram[lab[name] + 1]) << 8

    pal = np.array([[c & 31, c >> 5 & 31, c >> 10 & 31] for c in picture.PALETTE])
    lookup = np.full(1 << 15, -1)
    lookup[pal[:, 0] | pal[:, 1] << 5 | pal[:, 2] << 10] = np.arange(256)

    def seen():
        f = m.frame()
        top = (f.shape[0] - 224) // 2       # row of scanline 1: 8, 7 or 0 by emulator
        f = emu.five_bit(f[top:top + 224, ::f.shape[1] // 256])
        return lookup[f[..., 0] | f[..., 1] << 5 | f[..., 2] << 10]

    # Find the first field that shows frame 0, and which sprite position it has.
    for _ in range(60):
        m.run()
        got = seen()
        near = got.any() and [k for k in range(60) if np.array_equal(got, picture.field(shape, 0, k))]
        if near:
            break
    else:
        return dict(error="frame 0 never appeared")
    frame, sprites, bad, changes, first_bad = 0, near[0], 0, [], None
    top = (m.frame().shape[0] - 224) // 2
    outside = m.frame()[:top].any() or m.frame()[top + 224:].any()
    for i in range(fields):
        m.run()
        sprites += 1
        got = seen()
        if np.array_equal(got, picture.field(shape, frame, sprites)):
            continue
        nxt = picture.field(shape, frame + 1, sprites)
        if np.array_equal(got, nxt):
            frame += 1
            changes.append(i)
            continue
        wrong = int((got != nxt).sum())
        bad += 1
        first_bad = first_bad or (i, frame, wrong)
    gaps = np.diff(changes)
    return dict(bad_fields=bad, first_bad=first_bad, frames=frame, outside=bool(outside),
                gaps={int(g): int(n) for g, n in zip(*np.unique(gaps, return_counts=True))},
                blank_end=word("blank_end"), loans=word("loans"),
                bus=(m.counter("bus_rom"), m.counter("bus_ram")) if core == "bsnes-jg" else None)


class Display(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        # bsnes-jg with strict and stock memory timing, then two unrelated emulators.
        runs = [("bsnes-jg", 5), ("bsnes-jg", 0), ("mesen-s", 0), ("mednafen_supafaust", 0)]
        jobs = [(watch, s, FIELDS, cost, core) for s in ("tall", "wide") for core, cost in runs]
        cls.got = {j[1:]: r for j, r in zip(jobs, emu.parallel(jobs, timeout=900))}
        for k, r in cls.got.items():
            print(k, r, file=sys.stderr)

    def check(self, test, needs="frames"):
        """Run a check on every emulator that reports the value it needs."""
        for (shape, _, cost, core), r in self.got.items():
            with self.subTest(shape=shape, core=core, ram_read_cost=cost):
                self.assertNotIn("error", r)
                if r[needs] is not None:
                    test(picture.Shape(shape == "wide"), r)

    def test_no_wrong_or_torn_pixels(self):
        def test(shape, r):
            self.assertEqual((r["bad_fields"], r["first_bad"], r["outside"]), (0, None, False))
            self.assertGreater(r["frames"], FIELDS // 8)
        self.check(test)

    def test_drawing_time_really_varied(self):
        self.check(lambda shape, r: self.assertGreaterEqual(len(r["gaps"]), 3))

    def test_bus_was_borrowed_from_a_running_gsu(self):
        self.check(lambda shape, r: self.assertGreater(r["loans"], FIELDS // 20), "loans")

    def test_no_bus_violations(self):
        self.check(lambda shape, r: self.assertEqual(r["bus"], (0, 0)), "bus")

    def test_uploads_finish_before_the_display_restarts(self):
        # The TOP interrupt fires at line VIEW_TOP-2 of the next field.
        self.check(lambda shape, r: self.assertLessEqual(r["blank_end"], 262 + shape.top - 4),
                   "blank_end")


if __name__ == "__main__":
    unittest.main()
