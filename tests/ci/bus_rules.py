# SPDX-License-Identifier: GPL-2.0-or-later
"""What each emulator does when the CPU uses the cartridge while the GSU owns it: the table in
docs/hardware.md. Needs "make rom" and the emulators."""
import pathlib
import subprocess
import sys
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[2]
sys.path[:0] = [str(ROOT / "tests/harness"), str(ROOT / "tools")]
import emu  # noqa: E402
import mkrom  # noqa: E402

ROM_MARK, EXTRA_MARK = 0xC3, 0xE7               # the same numbers as in bus_rules.s
ANSWERS = ("still: ROM", "still: $C0", "still: $E0", "still: RAM", "ROM", "$C0", "$E0", "RAM", "dummy",
           "write arrives", "ROM on loan", "goes on", None, None, "finished")
ALWAYS = {"still: ROM", "still: RAM", "ROM on loan", "goes on", "finished"}
LETS_THROUGH = {"ROM", "RAM", "write arrives"}
EXPECTED = {
    "bsnes-jg": {"still: $C0", "dummy"},                        # tests/harness drops the write
    "bsnes": {"still: $C0", "dummy", "write arrives"},
    "mesen-s": {"dummy"},
    "mednafen_supafaust": LETS_THROUGH | {"still: $C0", "still: $E0", "$C0", "$E0"},
    "snes9x": LETS_THROUGH | {"still: $E0", "$E0"},
}


def build(out):
    """The ROM, from what "make rom" has left."""
    objects = [ROOT / "build" / name for name in ("engine/boot.o", "engine/gsu.o", "trespass/spin.gsu.o")]
    out.parent.mkdir(exist_ok=True)
    main, image = out.with_suffix(".o"), out.with_suffix(".bin")
    subprocess.run(["ca65", "--cpu", "65816", "-I", ROOT / "engine/include", "-o", main,
                    ROOT / "tests/ci/bus_rules.s"], check=True)
    subprocess.run(["ld65", "-C", ROOT / "engine/cfg/engine.cfg", "-o", image, objects[0], objects[1], main, objects[2]],
                   check=True)
    data, extra = bytearray(16), bytearray(0x1235)
    data[1] = data[14] = ROM_MARK
    extra[0x1234] = EXTRA_MARK
    out.write_bytes(mkrom.build(image.read_bytes(), [bytes(data)], (), bytes(extra)))


def answers(core, rom):
    m = emu.Bsnes(rom) if core == "bsnes-jg" else emu.Libretro(rom, core)
    for _ in range(60):
        m.run()
        f = m.frame()
        if f is None:
            continue
        r, g, b = (int(v) for v in emu.five_bit(f[f.shape[0] // 2, f.shape[1] // 2]))
        word = r | g << 5 | b << 10
        if word >> 14:
            return {name for i, name in enumerate(ANSWERS) if name and word >> i & 1}
    raise RuntimeError(f"{core}: the ROM did not finish")


class BusRules(unittest.TestCase):
    def test_what_each_emulator_does(self):
        rom = ROOT / "build/tmp/bus_rules.sfc"
        build(rom)
        for core, got in zip(EXPECTED, emu.parallel([(answers, core, rom) for core in EXPECTED])):
            with self.subTest(core):
                print(core, sorted(got), file=sys.stderr)
                self.assertEqual(got, ALWAYS | EXPECTED[core])


if __name__ == "__main__":
    unittest.main()
