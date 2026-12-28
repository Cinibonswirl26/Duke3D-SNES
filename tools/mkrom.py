#!/usr/bin/env python3
# SPDX-License-Identifier: GPL-2.0-or-later
"""Put a ROM together: engine image, GSU images, data, the CPU-only part, checksum.

    mkrom.py engine.bin -o game.sfc [--gsu tall.bin wide.bin] [--data d.bin ...] [--extra e.bin]

The first 2 MB are 64 banks of 32 KB that CPU and GSU share. The engine image fills
banks $00-$01 and data follows it. The two GSU images take one bank each, which the
other parts must leave blank ($FF).

After that comes a 2 MB part that only the CPU can read. Snes9x shows the CPU file
bytes 2-4 MB of a 6 MB ROM and bsnes shows bytes 4-6 MB, so the part is stored twice.
"""
import argparse
import pathlib

BANK = 0x8000
SHARED = 0x200000               # what CPU and GSU can both read
EXTRA = 0x200000                # what only the CPU can read
ROM_SIZE = SHARED + 2 * EXTRA
HEADER = 0x7FB0
CHECKSUM = 0x7FDC
MAP_MODE, SIZE_CODE = (0x7FD5, 0x20), (0x7FD7, 0x0D)    # other values break one emulator or another
GSU_BANKS = (0x01, 0x03)        # TALL and WIDE


def build(engine, data=(), gsu=(), extra=b""):
    if len(engine) != 2 * BANK:
        raise ValueError(f"engine image is {len(engine)} bytes, expected {2 * BANK}")
    for at, value in (MAP_MODE, SIZE_CODE):
        if engine[at] != value:
            raise ValueError(f"header byte ${0x8000 + at:04X} is ${engine[at]:02X}, but must be ${value:02X}")
    rom = bytearray(engine)
    for d in data:
        rom += d + b"\xff" * (-len(d) % (2 * BANK))
    if len(rom) > SHARED:
        raise ValueError(f"the shared part is {len(rom)} bytes, over the {SHARED} limit")
    if len(extra) > EXTRA:
        raise ValueError(f"the CPU-only part is {len(extra)} bytes, over the {EXTRA} limit")
    rom += b"\xff" * (SHARED - len(rom))
    for bank, image in zip(GSU_BANKS, gsu, strict=True) if gsu else ():
        at = bank * BANK
        if len(image) != BANK:
            raise ValueError(f"GSU image is {len(image)} bytes, expected {BANK}")
        if any(b != 0xFF for b in rom[at:at + BANK]):
            raise ValueError(f"something else is already in bank ${bank:02X}, where a GSU image goes")
        rom[at:at + BANK] = image
    rom += (extra + b"\xff" * (EXTRA - len(extra))) * 2
    rom[CHECKSUM:CHECKSUM + 4] = b"\xff\xff\x00\x00"
    # For 6 MB the last 2 MB count twice, as if the chip were 8 MB. Emulators only
    # check that the two numbers add up to $FFFF.
    total = (sum(rom) + sum(rom[-EXTRA:])) & 0xFFFF
    rom[CHECKSUM:CHECKSUM + 4] = (total ^ 0xFFFF).to_bytes(2, "little") + total.to_bytes(2, "little")
    return bytes(rom)


def main():
    ap = argparse.ArgumentParser(description=__doc__.split("\n")[0])
    ap.add_argument("engine")
    ap.add_argument("-o", "--output", required=True)
    ap.add_argument("--gsu", nargs=2, default=[], metavar=("TALL", "WIDE"))
    ap.add_argument("--data", action="append", default=[])
    ap.add_argument("--extra")
    a = ap.parse_args()
    read = lambda path: pathlib.Path(path).read_bytes()        # noqa: E731
    pathlib.Path(a.output).write_bytes(build(read(a.engine), map(read, a.data), [*map(read, a.gsu)],
                                             read(a.extra) if a.extra else b""))


if __name__ == "__main__":
    main()
