#!/usr/bin/env python3
# SPDX-License-Identifier: GPL-2.0-or-later
"""Write the GSU programs and the 65816 case table for the opcode test ROM."""
import pathlib
import sys

sys.path.insert(0, str(pathlib.Path(__file__).parent))
from cases import CASES, ram0, rom0  # noqa: E402


def main(out):
    out = pathlib.Path(out)
    g = ['.p816', '.export testpage', '.export ' + ", ".join(f"op_{i}" for i in range(len(CASES))),
         '.segment "GSU"', '.align 256', 'testpage:',
         "  .byte " + ",".join(str(rom0(i)) for i in range(256))]
    t = ['.p816', '.export case_count : absolute, case_table, ram_init', '.import testpage',
         '.import ' + ", ".join(f"op_{i}" for i in range(len(CASES))),
         '.segment "RODATA"', f"case_count = {len(CASES)}",
         "ram_init: .byte " + ",".join(str(ram0(i)) for i in range(48)), "case_table:"]
    for i, c in enumerate(CASES):
        g += [".align 16", f"op_{i}:  ; {c.name}"] + ["  " + p.strip() for p in c.code.split(" : ")]
        g += ["  stop", "  nop"]
        regs = [c.inp.get(r, 0) for r in range(15)]
        t.append(f"  .word .loword(op_{i})," + ",".join(
            f".loword({v})" if isinstance(v, str) else str(v) for v in regs))
    (out / "optest.gsu").write_text("\n".join(g) + "\n")
    (out / "optable.s").write_text("\n".join(t) + "\n")


if __name__ == "__main__":
    main(sys.argv[1])
