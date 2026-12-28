# SPDX-License-Identifier: GPL-2.0-or-later
"""The checks inside the test emulator work: a ROM that breaks the bus rules is caught."""
import pathlib
import sys
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[2]
sys.path[:0] = [str(ROOT / "tests/harness")]
import emu  # noqa: E402


class Harness(unittest.TestCase):
    def test_every_bus_violation_is_counted(self):
        lab = emu.labels(ROOT / "build/trespass.lbl")
        m = emu.Bsnes(ROOT / "build/trespass.sfc")
        for _ in range(20):
            m.run()
            if m.wram[lab["stage"]] == 2:
                break
        self.assertEqual(m.wram[lab["stage"]], 2, "the ROM did not finish")
        # The same numbers as in tests/rom/trespass/main.s
        self.assertEqual((m.counter("bus_rom"), m.counter("bus_ram")), (100 + 10, 50 + 25))
        self.assertEqual(m.cart[0x100], 0x5A, "a write to RAM the GSU owns must be dropped")


if __name__ == "__main__":
    unittest.main()
