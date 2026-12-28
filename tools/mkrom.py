#!/usr/bin/env python3
# SPDX-License-Identifier: GPL-2.0-or-later
"""Append 64 KB data banks to a linked engine image, pad to 2 MB, set the checksum.

    mkrom.py engine.bin -o game.sfc [--bank data.bin ...]
"""
import argparse

ROM_SIZE = 0x200000
BANK = 0x10000
CHECKSUM = 0x7FDC


def build(engine, banks=()):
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
    rom[CHECKSUM:CHECKSUM + 4] = b"\xff\xff\x00\x00"
    total = sum(rom) & 0xFFFF
    rom[CHECKSUM:CHECKSUM + 4] = (total ^ 0xFFFF).to_bytes(2, "little") + total.to_bytes(2, "little")
    return bytes(rom)


def main():
    ap = argparse.ArgumentParser(description=__doc__.split("\n")[0])
    ap.add_argument("engine")
    ap.add_argument("-o", "--output", required=True)
    ap.add_argument("--bank", action="append", default=[])
    a = ap.parse_args()
    with open(a.engine, "rb") as f:
        engine = f.read()
    banks = []
    for path in a.bank:
        with open(path, "rb") as f:
            banks.append(f.read())
    with open(a.output, "wb") as f:
        f.write(build(engine, banks))


if __name__ == "__main__":
    main()
