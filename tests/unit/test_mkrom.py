# SPDX-License-Identifier: GPL-2.0-or-later
"""Putting a ROM together: where the parts go, and what is refused."""
import pathlib
import sys
import unittest

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parents[2] / "tools"))
import mkrom  # noqa: E402

MB = 0x100000


def engine(**header):
    e = bytearray(b"\x11" * 0x8000 + b"\xff" * 0x8000)
    e[0x7FD5], e[0x7FD7] = header.get("mode", 0x20), header.get("size", 0x0D)
    return bytes(e)


ASSETS = b"\x22" * 0x8000 + b"\xff" * 0x8000
TALL, WIDE = b"\x33" * 0x8000, b"\x44" * 0x8000


class Mkrom(unittest.TestCase):
    def test_parts_land_where_the_engine_expects_them(self):
        rom = mkrom.build(engine(), [ASSETS, b"\x55" * 0x10000], [TALL, WIDE], b"\x66" * 5)
        self.assertEqual([rom[at] for at in (0, 0x8000, 0x10000, 0x18000, 0x20000, 0x30000)],
                         [0x11, 0x33, 0x22, 0x44, 0x55, 0xFF])
        self.assertEqual(len(rom), 6 * MB)
        self.assertEqual(rom[2 * MB:2 * MB + 6], b"\x66" * 5 + b"\xff")
        self.assertEqual(rom[2 * MB:4 * MB], rom[4 * MB:])

    def test_checksum(self):
        rom = mkrom.build(engine(), [ASSETS], [TALL, WIDE], b"\x66" * 5)
        flipped, total = (int.from_bytes(rom[at:at + 2], "little") for at in (0x7FDC, 0x7FDE))
        self.assertEqual(flipped ^ total, 0xFFFF)           # Supafaust refuses the ROM otherwise
        self.assertEqual((sum(rom) + sum(rom[4 * MB:])) & 0xFFFF, total)

    def test_a_gsu_image_never_replaces_something_else(self):
        full = engine()[:0x8000] + b"\x11" * 0x8000
        for e, assets in ((full, ASSETS), (engine(), b"\x22" * 0x10000)):
            with self.assertRaisesRegex(ValueError, "already"):
                mkrom.build(e, [assets], [TALL, WIDE])

    def test_wrong_sizes_are_refused(self):
        for data, gsu, extra in (([ASSETS], [TALL, WIDE[:-1]], b""), ([b"1" * 2 * MB], [], b""),
                                 ([], [], b"1" * (2 * MB + 1))):
            with self.assertRaisesRegex(ValueError, "bytes"):
                mkrom.build(engine(), data, gsu, extra)

    def test_a_header_that_some_emulator_misreads_is_refused(self):
        for wrong in (dict(mode=0x30), dict(size=0x0B)):    # fast ROM; 2 MB
            with self.assertRaisesRegex(ValueError, "header"):
                mkrom.build(engine(**wrong))


if __name__ == "__main__":
    unittest.main()
