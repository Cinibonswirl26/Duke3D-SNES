# SPDX-License-Identifier: GPL-2.0-or-later
"""Encodings are written out by hand from the published opcode table, so they do
not share a source with the assembler's own tables."""
import pathlib
import subprocess
import sys
import tempfile
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT / "tools" / "xas"))
import xas  # noqa: E402

CASES = """
stop=00 nop=01 cache=02 lsr=03 rol=04 loop=3C plot=4C rpix=3D4C swap=4D color=4E cmode=3D4E
not=4F merge=70 sbk=90 sex=95 asr=96 div2=3D96 ror=97 lob=9E fmult=9F lmult=3D9F hib=C0 getc=DF
ramb=3EDF romb=3FDF getb=EF getbh=3DEF getbl=3EEF getbs=3FEF
to_r3=13 with_r12=2C from_r7=B7 inc_r14=DE dec_r1=E1 jmp_r11=9B ljmp_r8=3D98 link_#4=94
add_r5=55 add_#5=3E55 adc_r5=3D55 adc_#5=3F55 sub_r9=69 sub_#9=3E69 sbc_r9=3D69 cmp_r9=3F69
and_r2=72 and_#15=3E7F bic_r2=3D72 bic_#2=3F72 or_r6=C6 or_#6=3EC6 xor_r6=3DC6 xor_#6=3FC6
mult_r3=83 mult_#3=3E83 umult_r3=3D83 umult_#3=3F83
stw_(r10)=3A stb_(r1)=3D31 ldw_(r11)=4B ldb_(r0)=3D40
move_r2,r9=2912 moves_r2,r9=22B9 ibt_r4,#$7F=A47F ibt_r4,#-2=A4FE iwt_r15,#$1234=FF3412
lm_r6,($1234)=3DF63412 sm_($1234),r6=3EF63412 lms_r6,($20)=3DA610 sms_($20),r6=3EA610
""".split()


def build(source):
    text, errors = xas.assemble(source, "t")
    if errors:
        raise AssertionError(errors)
    with tempfile.TemporaryDirectory() as d:
        d = pathlib.Path(d)
        (d / "t.s").write_text(".setcpu \"65816\"\n.org $8000\n" + text)
        (d / "c.cfg").write_text("MEMORY{M:start=$8000,size=$1000,file=%O;}SEGMENTS{CODE:load=M;}")
        subprocess.run(["ca65", "-o", d / "t.o", d / "t.s"], check=True)
        subprocess.run(["ld65", "-C", d / "c.cfg", "-o", d / "t.bin", d / "t.o"], check=True)
        return (d / "t.bin").read_bytes()


class Encoding(unittest.TestCase):
    def test_every_form(self):
        src, want = [], ""
        for c in CASES:
            text, code = c.rsplit("=", 1)
            src.append("  " + text.replace("_", " ") + " ; xas:ok")
            want += code
        self.assertEqual(build("\n".join(src)).hex().upper(), want)

    def test_all_mnemonics_covered(self):
        seen = {c.split("=")[0].split("_")[0] for c in CASES}
        self.assertEqual(xas.MNEMONICS - seen - set(xas.BRANCH) - {"alt1", "alt2", "alt3"}, set())

    def test_branches(self):
        for name, op in zip("bra bge blt bne beq bpl bmi bcc bcs bvc bvs".split(), range(5, 16)):
            self.assertEqual(build(f"back: nop\n {name} back\n nop\n {name} fwd\n nop\nfwd: nop").hex(),
                             f"01{op:02x}fd01{op:02x}010101")

    def test_branch_range(self):
        with self.assertRaises(subprocess.CalledProcessError):
            build("back: nop\n .res 200,1\n bra back\n nop")


class Lints(unittest.TestCase):
    def bad(self, src, text):
        _, errors = xas.assemble(src)
        self.assertTrue(any(text in e for e in errors), (src, errors))

    def good(self, src):
        self.assertEqual(xas.assemble(src)[1], [])

    def test_delay_slot(self):
        self.bad("bra x\n iwt r1,#5", "delay slot")
        self.bad("loop\n stb (r1)", "delay slot")
        self.bad("iwt r15,#5\n add #3", "delay slot")
        self.good("loop\n inc r1\n stb (r1)")
        self.good("bra x\n stb (r1) ; xas:ok")

    def test_cache_after_r14(self):
        self.bad("iwt r14,#5\n nop\n cache", "CACHE")
        self.bad("to r14\n merge\n cache", "CACHE")
        self.bad("move r14,r1\n cache", "CACHE")
        self.bad("with r1\n to r14\n cache", "CACHE")
        self.good("iwt r14,#5\n" + " nop\n" * 7 + " cache")

    def test_macro_state(self):
        define = ".macro fetch\n inc r14\n nop\n.endmacro\n"
        self.good(define + " cache")                    # a definition does not run
        self.bad(define + " fetch\n cache", "CACHE")    # its use does
        self.good(define + " fetch\n" + " nop\n" * 7 + " cache")
        self.bad(".macro m\n inc r14\n cache\n.endmacro\n m", "CACHE")
        self.bad(".macro jump\n loop\n.endmacro\n jump\n ibt r0,#1", "delay slot")

    def test_macro_operands(self):
        text = """.macro most reg, low
  .local fine
  cmp low                       ; low is named here, too
  bge fine
  nop
  move reg,low
fine:
.endmacro
start:
mine:
  most r0,r7
@on:  most r0,r8
  bra mine
  nop
"""
        out, errors = xas.assemble(text)
        self.assertEqual(errors, [])
        self.assertEqual([out.count(line) for line in ("$27,$10", "$28,$10", "\nmost_fine_1:", "\nmost_fine_2:", "\n@on:")],
                         [1] * 5)
        self.bad(".macro one reg\n inc reg\n.endmacro\n one r1,r2", "1 operand")
        self.bad(".macro again\n again\n.endmacro\n again", "uses itself")

    def test_macro_text(self):
        """Only names are replaced: not in numbers, strings or longer names. Case counts."""
        text = """.macro put a, b
  iwt r1,#$b+b
  .byte %1, "b"
.endmacro
.mac Put a, b
  iwt r2,#a_b+a
.endmac
a_b = 5
  put 1,7
  Put 1,7
"""
        self.assertEqual(build(text).hex(), "f1120001" + "62" + "f20600")

    def test_macro_definitions(self):
        body = " inc r1\n.endmacro\n"
        self.bad(".macro m\n" + body + ".macro m\n" + body, "defined twice")
        self.bad(".macro m\n inc r1\n nop", "never ends")
        self.bad(".ifdef WIDE\n.macro m\n" + body + ".endif", "on its own")
        self.bad(".macro m\n.macro n\n" + body, "on its own")
        self.bad("here: .macro m\n" + body, "on its own")
        self.bad(".endmacro", "without a macro")
        self.good(".ifdef WIDE\n nop\n.endif\n.macro m\n.ifdef WIDE\n nop\n.endif\n" + body + " m")

    def test_not_the_gsu(self):
        for line in ("asl", "clc", "sec", "rts", "xba", "lda #5"):
            self.bad(line, "not a GSU instruction")
        self.good("sec = 5\n ibt r1,#sec")
        self.bad("bra *", "use a label")
        self.bad("iwt r13,#*+3", "use a label")
        self.good("iwt r1,#SIZE * 4")

    def test_ibt_range(self):
        self.assertEqual(build("ibt r1,#$80\n ibt r1,#-128\n ibt r1,#127").hex(), "a180a180a17f")
        with self.assertRaises(subprocess.CalledProcessError):
            build("ibt r1,#200")

    def test_jump_by_loading_r15(self):
        self.good("to r15\n ldw (r10)\n inc r10")
        self.bad("to r15\n ldw (r10)\n iwt r1,#5", "delay slot")

    def test_named_immediates(self):
        out, _ = xas.assemble("add #SIZE-1")
        self.assertIn(".byte 80+(SIZE-1)", out)
        self.assertIn(".assert (SIZE-1) >= 0 && (SIZE-1) <= 15", out)

    def test_fmult_r4(self):
        self.bad("to r4\n fmult", "r4")
        self.bad("with r4\n lmult", "r4")
        self.good("to r5\n fmult")

    def test_operands(self):
        self.bad("ldw (r12)", "not allowed")
        self.bad("inc r15", "not allowed")
        self.bad("and #0", "outside")
        self.bad("cmp #3", "no immediate")
        self.bad("link #5", "1-4")


if __name__ == "__main__":
    unittest.main()
