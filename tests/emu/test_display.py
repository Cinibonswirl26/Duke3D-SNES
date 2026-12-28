# SPDX-License-Identifier: GPL-2.0-or-later
"""M1: every pixel of every field, in both window shapes and while changing shape.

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
ROM = ROOT / "build/display.sfc"
# bsnes-jg with strict and stock memory timing, two unrelated emulators, and what players use.
RUNS = [("bsnes-jg", 5), ("bsnes-jg", 0), ("mesen-s", 0), ("mednafen_supafaust", 0), ("snes9x", 0), ("bsnes", 0)]
# Frames per field, just under what this ROM reaches: a driver that wastes time fails.
RATE = dict(tall=0.29, wide=0.27, both=0.27)
# Snes9x charges the GSU per instruction, not per clock, so the waiting loops of this
# ROM take longer there. (Drawing does not: docs/results.md.)
SLOWER = dict(snes9x=0.77)
SHORTER = dict(bsnes=4)         # slow, and close kin to bsnes-jg: a quarter of the fields


def rate(core, shape):
    return RATE[shape] * SLOWER.get(core, 1)


def length(core):
    return FIELDS // SHORTER.get(core, 1)


def start(core, ram_cost, tall):
    """An emulator at power-on, and a function that reads back its colour indices."""
    m = emu.Bsnes(ROM, ram_read_cost=ram_cost) if core == "bsnes-jg" else emu.Libretro(ROM, core)
    if tall:                    # and never let go: holding must not count as pressing again
        m.pad("Select")
    pal = np.array([[c & 31, c >> 5 & 31, c >> 10 & 31] for c in picture.PALETTE])
    lookup = np.full(1 << 15, -1)
    lookup[pal[:, 0] | pal[:, 1] << 5 | pal[:, 2] << 10] = np.arange(256)

    def seen():
        f = m.frame()
        top = (f.shape[0] - 224) // 2       # row of scanline 1: 8, 7 or 0 by emulator
        f = emu.five_bit(f[top:top + 224, ::f.shape[1] // 256])
        return lookup[f[..., 0] | f[..., 1] << 5 | f[..., 2] << 10]

    return m, seen


def first_frame(m, seen, shape):
    """Run until something is on screen. It must be frame 0, whole; returns its sprite
    position, or None."""
    for _ in range(60):
        m.run()
        got = seen()
        if got.any():
            return next((k for k in range(60) if np.array_equal(got, picture.field(shape, 0, k))), None)
    return None


def watch(shape_name, fields, ram_cost, core="bsnes-jg"):
    shape = picture.Shape(shape_name == "wide")
    lab = emu.labels(ROOT / "build/display.lbl")
    m, seen = start(core, ram_cost, not shape.wide)

    def word(name):             # None in an emulator that hides work RAM
        return None if m.wram is None else int(m.wram[lab[name]]) | int(m.wram[lab[name] + 1]) << 8

    sprites = first_frame(m, seen, shape)
    if sprites is None:
        return dict(error="frame 0 was not the first thing on screen")
    frame, bad, changes, first_bad = 0, 0, [], None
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
                blank_end=word("blank_end"), loans=word("loans"), fields=fields,
                bus=(m.counter("bus_rom"), m.counter("bus_ram")) if core == "bsnes-jg" else None)


def switch(fields, ram_cost, core):
    """Press Select at random moments. Every field must be a whole picture in one
    shape, or black for exactly as long as the new shape takes to upload; no frame
    may be left out, and every press must change the shape once."""
    shapes = picture.Shape(False), picture.Shape(True)
    m, seen = start(core, ram_cost, False)
    sprites = first_frame(m, seen, shapes[1])
    if sprites is None:
        return dict(error="frame 0 was not the first thing on screen")
    presses = emu.Presses(m, f"{core} {ram_cost}", 12, 40)      # test_draw has closer ones
    wide, frame, black, changes, wrong = 1, 0, 0, 0, []
    asked, waits = [], []                       # presses not yet answered; fields each one took
    for i in range(fields):
        if presses.field(last=i > fields - 30):
            asked.append(i)
        m.run()
        sprites += 1
        got = seen()
        if not got.any():
            black += 1
            continue
        if black:
            shape = shapes[not wide]
            if black != 1 + shape.wide or not np.array_equal(got, picture.field(shape, frame + 1, sprites)):
                wrong.append((i, frame, "after black", black))
            wide, frame, black, changes = int(shape.wide), frame + 1, 0, changes + 1
            if asked:
                waits.append(i - asked.pop(0))
            else:
                wrong.append((i, frame, "changed without a press"))
        elif np.array_equal(got, picture.field(shapes[wide], frame + 1, sprites)):
            frame += 1
        elif not np.array_equal(got, picture.field(shapes[wide], frame, sprites)):
            wrong.append((i, frame, "wide" if wide else "tall"))
    return dict(wrong=len(wrong), first_wrong=wrong[:3], presses=presses.count, changes=changes,
                slowest=max(waits, default=0), frames=frame, fields=fields,
                bus=(m.counter("bus_rom"), m.counter("bus_ram")) if core == "bsnes-jg" else None)


class Display(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        jobs = [(watch, s, length(core), cost, core) for s in ("tall", "wide") for core, cost in RUNS]
        both = [(switch, length(core), cost, core) for core, cost in RUNS]
        out = emu.parallel(jobs + both, timeout=900)
        cls.got = {j[1:]: r for j, r in zip(jobs, out)}
        cls.switched = {j[1:]: r for j, r in zip(both, out[len(jobs):])}
        for k, r in [*cls.got.items(), *cls.switched.items()]:
            print(k, r, file=sys.stderr)

    def check(self, test, needs="frames"):
        """Run a check on every emulator that reports the value it needs."""
        for (shape, _, cost, core), r in self.got.items():
            with self.subTest(shape=shape, core=core, ram_read_cost=cost):
                self.assertNotIn("error", r)
                if r[needs] is not None:
                    test(picture.Shape(shape == "wide"), r, core)

    def test_no_wrong_or_torn_pixels(self):
        def test(shape, r, core):
            self.assertEqual((r["bad_fields"], r["first_bad"], r["outside"]), (0, None, False))
            self.assertGreater(r["frames"], r["fields"] * rate(core, "wide" if shape.wide else "tall"))
        self.check(test)

    def test_changing_shape_at_any_moment(self):
        for (_, cost, core), r in self.switched.items():
            with self.subTest(core=core, ram_read_cost=cost):
                self.assertNotIn("error", r)
                self.assertEqual((r["wrong"], r["first_wrong"]), (0, []))
                self.assertIn(r["bus"], (None, (0, 0)))
                self.assertEqual(r["changes"], r["presses"])
                self.assertGreater(r["frames"], r["fields"] * rate(core, "both"))
                self.assertGreater(r["changes"], r["fields"] // 60)
                self.assertLessEqual(r["slowest"], 15)          # a quarter of a second

    def test_drawing_time_really_varied(self):
        self.check(lambda shape, r, core: self.assertGreaterEqual(len(r["gaps"]), 3))

    def test_bus_was_borrowed_from_a_running_gsu(self):
        self.check(lambda shape, r, core: self.assertGreater(r["loans"], r["fields"] // 20), "loans")

    def test_no_bus_violations(self):
        self.check(lambda shape, r, core: self.assertEqual(r["bus"], (0, 0)), "bus")

    def test_uploads_finish_before_the_display_restarts(self):
        # The TOP interrupt fires two lines above the window, in the next field.
        self.check(lambda shape, r, core: self.assertLessEqual(r["blank_end"], 262 + shape.top - 4),
                   "blank_end")


if __name__ == "__main__":
    unittest.main()
