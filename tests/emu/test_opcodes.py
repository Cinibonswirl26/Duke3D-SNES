# SPDX-License-Identifier: GPL-2.0-or-later
"""Every GSU instruction form, in four emulators, against hand-worked results."""
import pathlib
import sys
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[2]
sys.path[:0] = [str(ROOT / "tests/harness"), str(ROOT / "tests/rom/optest"), str(ROOT / "tools/xas")]
import emu  # noqa: E402
import xas  # noqa: E402
from cases import CASES  # noqa: E402

ROM = ROOT / "build/optest.sfc"
# The bsnes core shows no memory to look at; test_draw.py runs it.
CORES = ("bsnes-jg", "mesen-s", "mednafen_supafaust", "snes9x")


def results(core):
    m = emu.Bsnes(ROM) if core == "bsnes-jg" else emu.Libretro(ROM, core)
    for _ in range(600):
        m.run()
        # Cores differ in which memory they expose, so the ROM leaves two copies.
        if m.cart is not None:
            end, data = m.cart[0xFFE:0x1000], m.cart[0x1000:]
        else:
            end, data = m.wram[0x1FC00:0x1FC02], m.wram[0x10000:]
        if end.tobytes() == b"\x0D\x60":
            return data[:128 * len(CASES)].tobytes()
    raise RuntimeError(f"{core}: test ROM did not finish")


class Opcodes(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.got = dict(zip(CORES, emu.parallel([(results, c) for c in CORES])))

    def test_hand_worked_results(self):
        for core, data in self.got.items():
            for i, c in enumerate(CASES):
                r = data[i * 128:i * 128 + 128]
                word = lambda n: r[n] | r[n + 1] << 8        # noqa: E731
                with self.subTest(core=core, case=c.name):
                    self.assertNotEqual(word(126), 0xDEAD, "never stopped")
                    self.assertEqual({n: hex(word(2 * n)) for n in c.out},
                                     {n: hex(v) for n, v in c.out.items()})
                    if c.flags is not None:
                        self.assertEqual(word(32) & 0x1E, c.flags, "flags")
                    self.assertEqual({a: r[34 + a] for a in c.ram}, c.ram)

    def test_emulators_agree_on_everything(self):
        """All registers, flags and RAM, not only the values listed in the case."""
        ref = self.got[CORES[0]]
        for core in CORES[1:]:
            for i, c in enumerate(CASES):
                a, b = (bytearray(d[i * 128:i * 128 + 82]) for d in (ref, self.got[core]))
                a[33] = b[33] = 0                   # SFR high byte: prefix and IRQ state
                a[32] &= 0x1E
                b[32] &= 0x1E
                with self.subTest(core=core, case=c.name):
                    self.assertEqual(a.hex(), b.hex())

    def test_every_form_is_covered(self):
        used = set()
        for c in CASES:
            for part in c.code.split(" : "):
                words = part.strip().split(None, 1)
                if words and words[0].endswith(":"):
                    words = words[1].split(None, 1)
                used.add((words[0], len(words) > 1 and "#" in words[1]))
        names = {n for n, _ in used}
        self.assertEqual(xas.MNEMONICS - names - {"alt1", "alt2", "alt3", "stop"}, set())
        for op, (_, _, imm, _) in xas.ALU.items():
            self.assertIn((op, False), used)
            if imm is not None:
                self.assertIn((op, True), used)


if __name__ == "__main__":
    unittest.main()
