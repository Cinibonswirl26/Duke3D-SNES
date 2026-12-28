# SPDX-License-Identifier: GPL-2.0-or-later
"""Putting a ROM together: where the parts go, and what is refused."""
import pathlib
import sys
import unittest

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parents[2] / "tools"))
import mkrom  # noqa: E402

ENGINE = b"\x11" * 0x8000 + b"\xff" * 0x8000
ASSETS = b"\x22" * 0x8000 + b"\xff" * 0x8000
TALL, WIDE = b"\x33" * 0x8000, b"\x44" * 0x8000


class Mkrom(unittest.TestCase):
    def test_parts_land_where_the_engine_expects_them(self):
        rom = mkrom.build(ENGINE, [ASSETS, b"\x55" * 0x10000], [TALL, WIDE])
        self.assertEqual([rom[at] for at in (0, 0x8000, 0x10000, 0x18000, 0x20000, 0x30000)],
                         [0x11, 0x33, 0x22, 0x44, 0x55, 0xFF])
        self.assertEqual(len(rom), mkrom.ROM_SIZE)
        self.assertEqual(sum(rom) & 0xFFFF, int.from_bytes(rom[mkrom.CHECKSUM + 2:mkrom.CHECKSUM + 4], "little"))

    def test_a_gsu_image_never_replaces_something_else(self):
        for engine, assets in ((b"\x11" * 0x10000, ASSETS), (ENGINE, b"\x22" * 0x10000)):
            with self.assertRaisesRegex(ValueError, "already"):
                mkrom.build(engine, [assets], [TALL, WIDE])

    def test_a_gsu_image_of_the_wrong_size_is_refused(self):
        with self.assertRaisesRegex(ValueError, "32768"):
            mkrom.build(ENGINE, [ASSETS], [TALL, WIDE[:-1]])


if __name__ == "__main__":
    unittest.main()
