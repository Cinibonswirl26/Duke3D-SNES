# SPDX-License-Identifier: GPL-2.0-or-later
"""One small program per GSU instruction form, with results worked out by hand
from the published instruction descriptions (not from an emulator).

Case(name, code, inputs, expected registers, expected flags, expected RAM bytes)
Before each case, Game Pak RAM byte n holds (n * 7 + 1) & 255 for n < 48, and the
ROM test page holds (n * 5 + 3) & 255 at offset n.
"""
from collections import namedtuple

Case = namedtuple("Case", "name code inp out flags ram")
Z, C, S, V = 2, 4, 8, 16


def ram0(n):
    return (n * 7 + 1) & 255


def rom0(n):
    return (n * 5 + 3) & 255


def w(n):
    return ram0(n) | ram0(n + 1) << 8


CASES = []


def case(name, code, inp=None, out=None, flags=None, ram=None):
    CASES.append(Case(name, code, inp or {}, out or {}, flags, ram or {}))


def alu(name, op, a, b, res, flags):
    """r3 = r1 op r2 through FROM/TO, leaving the sources alone."""
    case(name, f"from r1 : to r3 : {op}", {1: a, 2: b}, {1: a, 2: b, 3: res}, flags)


# moves and prefixes
case("to", "with r1 : add r2 : from r1 : to r5 : add r2", {1: 5, 2: 6}, {1: 11, 5: 17})
case("move", "move r5,r9", {9: 0x8001}, {5: 0x8001})
case("moves_neg", "moves r5,r9", {9: 0x8081}, {5: 0x8081}, S | V)
case("moves_zero", "moves r5,r9", {9: 0, 5: 7}, {5: 0}, Z)
case("ibt_pos", "ibt r4,#$7F", {}, {4: 0x7F})
case("ibt_neg", "ibt r4,#$80", {}, {4: 0xFF80})
case("iwt", "iwt r6,#$BEEF", {}, {6: 0xBEEF})
case("nop", "nop", {0: 9}, {0: 9})
case("cache", "cache : inc r1", {1: 1}, {1: 2})
# prefixes where the drawing code relies on them: kept over a taken branch, and without
# effect on a MOVE
case("alt3_move", "alt3 : move r5,r9 : from r1 : sub r2", {9: 0x1234, 1: 9, 2: 3}, {5: 0x1234, 0: 6})
case("alt1_move", "alt1 : move r5,r9 : from r1 : add r2", {9: 0x1234, 1: 9, 2: 3}, {5: 0x1234, 0: 12})
case("with_with_to", "with r1 : with r2 : to r3 : add r1", {0: 1, 1: 5, 2: 6}, {0: 6, 1: 5, 2: 6, 3: 6})
case("alt3_over_branch", "from r1 : cmp r2 : bge @t : alt3 : nop : @t: sub r2", {0: 5, 1: 9, 2: 3}, {0: 5, 2: 3}, C)
case("from_over_branch", "from r1 : cmp r2 : bge @t : from r1 : nop : @t: sub r2", {0: 50, 1: 9, 2: 3}, {0: 6})
case("ldw_r15", "iwt r0,#@t : stw (r1) : to r15 : ldw (r1) : inc r3 : inc r3 : inc r3 : @t: inc r3",
     {1: 32, 3: 0}, {3: 2})
case("moves_self", "moves r5,r5", {5: 0xFFFF}, {5: 0xFFFF}, S | V)
# arithmetic
alu("add", "add r2", 0x7FFF, 1, 0x8000, S | V)
alu("add_carry", "add r2", 0xFFFF, 1, 0, Z | C)
alu("add_imm", "add #15", 1, 0, 16, 0)
alu("sub", "sub r2", 5, 5, 0, Z | C)
alu("sub_borrow", "sub r2", 0, 1, 0xFFFF, S)
alu("sub_imm", "sub #15", 0x8000, 0, 0x7FF1, C | V)
case("adc", "from r1 : add r2 : from r3 : to r5 : adc r4", {1: 0xFFFF, 2: 1, 3: 10, 4: 20}, {5: 31})
case("adc_imm", "from r1 : add r2 : from r3 : to r5 : adc #9", {1: 0xFFFF, 2: 1, 3: 10}, {5: 20})
case("sbc", "from r1 : sub r2 : from r3 : to r5 : sbc r4", {1: 0, 2: 1, 3: 10, 4: 3}, {5: 6}, C)
case("cmp_eq", "from r1 : cmp r2", {1: 9, 2: 9, 0: 77}, {0: 77, 1: 9}, Z | C)
case("cmp_lt", "from r1 : cmp r2", {1: 3, 2: 9}, {1: 3}, S)
case("inc", "inc r7", {7: 0xFFFF}, {7: 0}, Z)
case("dec", "dec r7", {7: 0}, {7: 0xFFFF}, S)
# logic
alu("and", "and r2", 0xF0F0, 0x3C3C, 0x3030, 0)
alu("and_imm", "and #6", 0x000F, 0, 6, 0)
alu("bic", "bic r2", 0xF0F0, 0x3C3C, 0xC0C0, S)
alu("bic_imm", "bic #15", 0x000F, 0, 0, Z)
alu("or", "or r2", 0xF000, 0x000F, 0xF00F, S)
alu("or_imm", "or #9", 0x0100, 0, 0x0109, 0)
alu("xor", "xor r2", 0xFFFF, 0x0F0F, 0xF0F0, S)
alu("xor_imm", "xor #5", 0x0005, 0, 0, Z)
case("not", "from r1 : to r3 : not", {1: 0x00FF}, {3: 0xFF00}, S)
# shifts and byte operations
case("lsr", "from r1 : to r3 : lsr", {1: 0x8001}, {3: 0x4000}, C)
case("asr", "from r1 : to r3 : asr", {1: 0x8001}, {3: 0xC000}, C | S)
case("asr_m1", "from r1 : to r3 : asr", {1: 0xFFFF}, {3: 0xFFFF}, C | S)
case("div2_m1", "from r1 : to r3 : div2", {1: 0xFFFF}, {3: 0}, C | Z)
case("rol", "from r2 : sub r2 : from r1 : to r3 : rol", {1: 0x8000, 2: 1}, {3: 1}, C)
case("ror", "from r2 : sub r2 : from r1 : to r3 : ror", {1: 0x0001, 2: 1}, {3: 0x8000}, C | S)
case("swap", "from r1 : to r3 : swap", {1: 0x1280}, {3: 0x8012}, S)
case("sex", "from r1 : to r3 : sex", {1: 0x1280}, {3: 0xFF80}, S)
case("lob", "from r1 : to r3 : lob", {1: 0x1280}, {3: 0x0080}, S)
case("hib", "from r1 : to r3 : hib", {1: 0x1280}, {3: 0x0012}, 0)
case("merge", "to r3 : merge", {7: 0x12FF, 8: 0x34FF}, {3: 0x1234})
# multiplication
alu("mult", "mult r2", 0x00FE, 0x0003, 0xFFFA, S)
alu("mult_imm", "mult #7", 0x00FF, 0, 0xFFF9, S)
alu("umult", "umult r2", 0x00FE, 0x0003, 0x02FA, 0)
alu("umult_imm", "umult #7", 0x00FF, 0, 0x06F9, 0)
case("fmult", "from r1 : to r3 : fmult", {1: 0x4000, 6: 0x4000, 4: 1}, {3: 0x1000, 4: 1}, 0)
case("fmult_neg", "from r1 : to r3 : fmult", {1: 0x8000, 6: 0x4001}, {3: 0xDFFF}, C | S)
case("lmult", "from r1 : to r3 : lmult", {1: 0x1234, 6: 0x0010}, {3: 0x0001, 4: 0x2340}, 0)
case("lmult_carry", "from r1 : to r3 : lmult", {1: 0x1234, 6: 0x0018}, {3: 0x0001, 4: 0xB4E0}, C)
# branches: r3 counts the path taken; the delay slot always runs
for op, setup, taken in (
        ("bra", "nop", 1),
        ("beq", "from r0 : sub r0", 1), ("bne", "from r0 : sub r0", 0),
        ("bcs", "from r0 : sub r0", 1), ("bcc", "from r0 : sub r0", 0),
        ("bmi", "dec r0", 1), ("bpl", "dec r0", 0),
        ("bvs", "from r1 : add r2", 1), ("bvc", "from r1 : add r2", 0),
        # r1+r2 overflows to negative: S=1 V=1, so "greater or equal" holds
        ("bge", "from r1 : add r2", 1), ("blt", "from r1 : add r2", 0),
        # 3 - 9: S=1 V=0, so "less than" holds
        ("blt", "from r5 : cmp r6", 1), ("bge", "from r5 : cmp r6", 0)):
    case(f"{op}_{'taken' if taken else 'not'}_{len(CASES)}",
         f"{setup} : {op} @t : inc r3 : with r3 : add #8 : @t: inc r3",
         {0: 0, 1: 0x7FFF, 2: 1, 3: 0, 5: 3, 6: 9}, {3: 2 if taken else 10})
case("loop", "iwt r13,#@l : nop : @l: inc r3 : loop : inc r4", {12: 5}, {3: 5, 4: 5, 12: 0})
case("link_jmp", "link #4 : iwt r15,#@sub : nop : bra @end : nop : @sub: inc r3 : jmp r11 : nop : @end: inc r3",
     {}, {3: 2})
case("ljmp", "iwt r9,#@far : ibt r8,#$01 : from r9 : ljmp r8 : nop : stop : nop : @far: iwt r3,#$55", {}, {3: 0x55})
# Game Pak RAM
case("ldw", "to r3 : ldw (r1)", {1: 6}, {3: w(6)})
case("ldw_odd", "to r3 : ldw (r1)", {1: 7}, {3: ram0(7) | ram0(6) << 8})
case("ldb", "to r3 : ldb (r1)", {1: 9}, {3: ram0(9)})
case("stw", "from r3 : stw (r1)", {1: 10, 3: 0xABCD}, {}, None, {10: 0xCD, 11: 0xAB, 12: ram0(12)})
case("stb", "from r3 : stb (r1)", {1: 10, 3: 0xABCD}, {}, None, {10: 0xCD, 11: ram0(11)})
case("lm", "lm r3,($0010)", {}, {3: w(16)})
case("sm", "sm ($0012),r3", {3: 0x1122}, {}, None, {18: 0x22, 19: 0x11})
case("lms", "lms r3,($0014)", {}, {3: w(20)})
case("sms", "sms ($0016),r3", {3: 0x3344}, {}, None, {22: 0x44, 23: 0x33})
case("sbk", "to r3 : ldw (r1) : inc r3 : from r3 : sbk", {1: 24}, {3: (w(24) + 1) & 0xFFFF}, None,
     {24: (w(24) + 1) & 255, 25: (w(24) + 1) >> 8})
case("ramb", "ibt r0,#1 : ramb : ibt r0,#0 : ramb : to r3 : ldb (r1)", {1: 3}, {3: ram0(3)})
# ROM buffer. The test page is 256-byte aligned in the GSU bank.
ROMSET = "ibt r0,#$01 : romb : iwt r14,#testpage+{0} : "
case("getb", ROMSET.format(4) + "to r3 : getb", {}, {3: rom0(4)})
case("getbh", ROMSET.format(5) + "from r1 : to r3 : getbh", {1: 0x1234}, {3: rom0(5) << 8 | 0x34})
case("getbl", ROMSET.format(6) + "from r1 : to r3 : getbl", {1: 0x1234}, {3: 0x1200 | rom0(6)})
case("getbs", ROMSET.format(30) + "to r3 : getbs", {}, {3: 0xFF00 | rom0(30)})
case("r14_merge", "ibt r0,#$01 : romb : to r14 : merge : to r3 : getb",
     {7: "testpage", 8: 0x1100}, {3: rom0(0x11)})
# bitmap: colour 0x5A at x=3, y=2 in 8bpp mode (screen base 0, 128 lines)
case("plot_rpix", "from r5 : color : plot : dec r1 : to r3 : rpix",
     {1: 3, 2: 2, 5: 0x5A}, {1: 3, 3: 0x5A})
case("getc", ROMSET.format(9) + "getc : plot : dec r1 : to r3 : rpix", {1: 3, 2: 2}, {1: 3, 3: rom0(9)})
case("cmode", "from r4 : cmode : from r5 : color : plot : dec r1 : ibt r4,#0 : from r4 : cmode : to r3 : rpix",
     {1: 5, 2: 1, 4: 1, 5: 0}, {1: 5, 3: 0})
