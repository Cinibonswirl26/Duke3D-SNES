#!/usr/bin/env python3
# SPDX-License-Identifier: GPL-2.0-or-later
"""Put a ROM together: engine image, GSU images, 64 KB data banks, checksum.

    mkrom.py engine.bin -o game.sfc [--gsu tall.bin wide.bin] [--bank data.bin ...]

The engine image is 64 KB and data banks follow it. The two GSU images are 32 KB
each; they go into upper bank halves that the other parts must leave blank ($FF).
"""
import argparse
import pathlib

ROM_SIZE = 0x200000
BANK = 0x10000
CHECKSUM = 0x7FDC
GSU_AT = (0x08000, 0x18000)     # GSU banks $01 (TALL) and $03 (WIDE)
HALF = 0x8000


def build(engine, banks=(), gsu=()):
    if len(engine) != BANK:
        raise ValueError(f"engine image is {len(engine)} bytes, expected {BANK}")
    rom = bytearray(engine)
    for b in banks:
        if len(b) % BANK:
            b = b + b"\xff" * (BANK - len(b) % BANK)
        rom += b
    if len(rom) > ROM_SIZE:
        raise ValueError(f"ROM is {len(rom)} bytes, over the {ROM_SIZE} limit")
    rom += b"\xff" * (ROM_SIZE - len(rom))
    for at, image in zip(GSU_AT, gsu, strict=True) if gsu else ():
        if len(image) != HALF:
            raise ValueError(f"GSU image is {len(image)} bytes, expected {HALF}")
        if any(b != 0xFF for b in rom[at:at + HALF]):
            raise ValueError(f"something else is already at ${at:05X}, where a GSU image goes")
        rom[at:at + HALF] = image
    rom[CHECKSUM:CHECKSUM + 4] = b"\xff\xff\x00\x00"
    total = sum(rom) & 0xFFFF
    rom[CHECKSUM:CHECKSUM + 4] = (total ^ 0xFFFF).to_bytes(2, "little") + total.to_bytes(2, "little")
    return bytes(rom)


def main():
    ap = argparse.ArgumentParser(description=__doc__.split("\n")[0])
    ap.add_argument("engine")
    ap.add_argument("-o", "--output", required=True)
    ap.add_argument("--gsu", nargs=2, default=[], metavar=("TALL", "WIDE"))
    ap.add_argument("--bank", action="append", default=[])
    a = ap.parse_args()
    read = lambda path: pathlib.Path(path).read_bytes()        # noqa: E731
    pathlib.Path(a.output).write_bytes(build(read(a.engine), map(read, a.bank), [*map(read, a.gsu)]))


if __name__ == "__main__":
    main()
