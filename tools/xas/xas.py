#!/usr/bin/env python3
# SPDX-License-Identifier: GPL-2.0-or-later
"""xas: Super FX (GSU) front end for ca65.

Reads assembly that mixes GSU instructions with ordinary ca65 directives and
writes ca65 source in which every GSU instruction has become .byte/.word data.
Labels, expressions, segments and linking stay with ca65 and ld65, so GSU code
and 65816 code share symbols. Macros defined in the input are written out by xas
and may take registers.

    xas.py input.gsu -o output.s

xas also rejects code that assembles but misbehaves on the chip. Append the
comment "xas:ok" to a line to accept it on purpose.
"""
import argparse
import re
import sys

ALT1, ALT2, ALT3 = 0x3D, 0x3E, 0x3F

IMPLIED = {
    "stop": [0x00], "nop": [0x01], "cache": [0x02], "lsr": [0x03], "rol": [0x04],
    "loop": [0x3C], "alt1": [0x3D], "alt2": [0x3E], "alt3": [0x3F],
    "plot": [0x4C], "rpix": [ALT1, 0x4C], "swap": [0x4D],
    "color": [0x4E], "cmode": [ALT1, 0x4E], "not": [0x4F], "merge": [0x70],
    "sbk": [0x90], "sex": [0x95], "asr": [0x96], "div2": [ALT1, 0x96], "ror": [0x97],
    "lob": [0x9E], "fmult": [0x9F], "lmult": [ALT1, 0x9F], "hib": [0xC0],
    "getc": [0xDF], "ramb": [ALT2, 0xDF], "romb": [ALT3, 0xDF],
    "getb": [0xEF], "getbh": [ALT1, 0xEF], "getbl": [ALT2, 0xEF], "getbs": [ALT3, 0xEF],
}
BRANCH = {"bra": 0x05, "bge": 0x06, "blt": 0x07, "bne": 0x08, "beq": 0x09, "bpl": 0x0A,
          "bmi": 0x0B, "bcc": 0x0C, "bcs": 0x0D, "bvc": 0x0E, "bvs": 0x0F}
# name: (base opcode, register prefix or None, immediate prefix or None, lowest n)
ALU = {
    "add": (0x50, [], [ALT2], 0), "adc": (0x50, [ALT1], [ALT3], 0),
    "sub": (0x60, [], [ALT2], 0), "sbc": (0x60, [ALT1], None, 0),
    "cmp": (0x60, [ALT3], None, 0),
    "and": (0x70, [], [ALT2], 1), "bic": (0x70, [ALT1], [ALT3], 1),
    "mult": (0x80, [], [ALT2], 0), "umult": (0x80, [ALT1], [ALT3], 0),
    "or": (0xC0, [], [ALT2], 1), "xor": (0xC0, [ALT1], [ALT3], 1),
}
ONE_REG = {"to": (0x10, 0, 15), "with": (0x20, 0, 15), "from": (0xB0, 0, 15),
           "inc": (0xD0, 0, 14), "dec": (0xE0, 0, 14), "jmp": (0x90, 8, 13)}
MEM = {"stw": (0x30, []), "stb": (0x30, [ALT1]), "ldw": (0x40, []), "ldb": (0x40, [ALT1])}
OTHER = {"link", "ljmp", "move", "moves", "ibt", "iwt", "lm", "lms", "sm", "sms"}
MNEMONICS = set(IMPLIED) | set(BRANCH) | set(ALU) | set(ONE_REG) | set(MEM) | OTHER
# 65816 instructions that the GSU lacks. ca65 would take them without a word.
FOREIGN = set("""asl bit brk brl clc cld cli clv cop cpx cpy dex dey eor inx iny jml jsl jsr lda ldx ldy mvn mvp
ora pea pei per pha phb phd phk php phx phy pla plb pld plp plx ply rep rti rtl rts sec sed sei sep sta stp stx
sty stz tax tay tcd tcs tdc trb tsb tsc tsx txa txs txy tya tyx wai wdm xba xce""".split())

LINE = re.compile(r"^\s*(?:((?:@|\.)?[A-Za-z_]\w*|):(?!:|=))?\s*(.*)$")
REG = re.compile(r"^[rR](\d{1,2})$")
HERE = re.compile(r"(?:^|[-(+*/<>=&|^~#])\*")            # "*" as an address, not as "times"
NAME = re.compile(r"""("[^"]*"|'[^']*'|[$%]\w+)|(?<![\w@.])([A-Za-z_]\w*)""")     # a name, or what looks like one


class XasError(Exception):
    pass


def reg(text, low=0, high=15):
    m = REG.match(text.strip())
    if not m:
        raise XasError(f"expected a register, found '{text}'")
    n = int(m.group(1))
    if not low <= n <= high:
        raise XasError(f"register r{n} is not allowed here (r{low}-r{high})")
    return n


def paren(text):
    text = text.strip()
    if not (text.startswith("(") and text.endswith(")")):
        raise XasError(f"expected an address in parentheses, found '{text}'")
    return text[1:-1].strip()


def split_operands(text):
    out, depth, cur = [], 0, ""
    for ch in text:
        depth += (ch == "(") - (ch == ")")
        if ch == "," and depth == 0:
            out.append(cur.strip())
            cur = ""
        else:
            cur += ch
    if cur.strip() or out:
        out.append(cur.strip())
    return out


def strip_comment(line):
    quote = None
    for i, ch in enumerate(line):
        if quote:
            quote = None if ch == quote else quote
        elif ch in "\"'":
            quote = ch
        elif ch == ";":
            return line[:i], line[i:]
    return line, ""


def nibble(text, low, base=0):
    """An opcode byte that ends in a 4-bit immediate: a number, or ca65 lines that work
    out an expression."""
    text = text.strip()
    try:
        v = int(text[1:], 16) if text.startswith("$") else int(text, 0)
    except ValueError:
        return [f".byte {base}+({text})", f".assert ({text}) >= {low} && ({text}) <= 15, error, "
                f"\"immediate is outside {low}-15\""]
    if not low <= v <= 15:
        raise XasError(f"immediate {v} is outside {low}-15")
    return [base + v]


def encode(op, args):
    """Return (list of output pieces, byte length). Pieces are ints or ca65 lines."""
    n = len(args)

    def need(count):
        if n != count:
            raise XasError(f"{op} takes {count} operand(s), found {n}")

    if any(HERE.search(a.replace(" ", "")) for a in args):
        raise XasError("'*' would be the address of a byte inside the instruction; use a label")
    if op in IMPLIED:
        need(0)
        return list(IMPLIED[op]), len(IMPLIED[op])
    if op in BRANCH:
        need(1)
        return [BRANCH[op], f".byte <(({args[0]})-*-1)",
                f".assert (({args[0]})-*) >= -128 && (({args[0]})-*) <= 127, error, "
                f"\"branch out of range\""], 2
    if op in ALU:
        need(1)
        base, rp, ip, low = ALU[op]
        if args[0].startswith("#"):
            if ip is None:
                raise XasError(f"{op} has no immediate form")
            return ip + nibble(args[0][1:], low, base), len(ip) + 1
        else:
            code = rp + [base + reg(args[0], low)]
        return code, len(code)
    if op in ONE_REG:
        need(1)
        base, low, high = ONE_REG[op]
        return [base + reg(args[0], low, high)], 1
    if op in MEM:
        need(1)
        base, prefix = MEM[op]
        code = prefix + [base + reg(paren(args[0]), 0, 11)]
        return code, len(code)
    if op == "link":
        need(1)
        if not args[0].startswith("#"):
            raise XasError("link takes an immediate 1-4")
        v = args[0][1:].strip()
        if v not in ("1", "2", "3", "4"):
            raise XasError("link takes an immediate 1-4")
        return [0x90 + int(v)], 1
    if op == "ljmp":
        need(1)
        return [ALT1, 0x90 + reg(args[0], 8, 13)], 2
    if op == "move":
        need(2)
        return [0x20 + reg(args[1]), 0x10 + reg(args[0])], 2
    if op == "moves":
        need(2)
        return [0x20 + reg(args[0]), 0xB0 + reg(args[1])], 2
    if op in ("ibt", "iwt"):
        need(2)
        r = reg(args[0])
        if not args[1].startswith("#"):
            raise XasError(f"{op} takes an immediate")
        e = args[1][1:].strip()
        if op == "ibt":                     # above 127 it loads a negative number: only as $80 to $FF
            top = 255 if re.fullmatch(r"\$[0-9A-Fa-f]{2}", e) else 127
            return [0xA0 + r, f".byte <({e})",
                    f".assert ({e}) >= -128 && ({e}) <= {top}, error, \"ibt out of range\""], 2
        return [0xF0 + r, f".word .loword({e})"], 3
    if op in ("lm", "sm", "lms", "sms"):
        need(2)
        load = op[0] == "l"
        r = reg(args[0] if load else args[1])
        e = paren(args[1] if load else args[0])
        if op in ("lm", "sm"):
            return [ALT1 if load else ALT2, 0xF0 + r, f".word .loword({e})"], 4
        return [ALT1 if load else ALT2, 0xA0 + r, f".byte <(({e})/2)",
                f".assert ({e}) >= 0 && ({e}) <= 510 && (({e}) & 1) = 0, error, "
                f"\"short address must be even and below 512\""], 3
    raise XasError(f"unknown instruction {op}")


CYCLES_SKIP = 7   # CACHE must not run within this many cycles of an R14 change


class Lint:
    """Straight-line checks for documented hazards."""

    def __init__(self):
        self.slot = None        # name of the jump whose delay slot comes next
        self.since_r14 = CYCLES_SKIP      # instructions since R14 last changed
        self.dreg = 0
        self.with_pending = False

    def label(self):
        self.dreg = 0
        self.with_pending = False

    def check(self, op, args, size, waived):
        problems = []
        if self.slot and size > 1:
            problems.append(f"{size}-byte '{op}' in the delay slot of '{self.slot}': only its "
                            f"first byte would run before the jump")
        if op == "cache" and self.since_r14 < CYCLES_SKIP:
            problems.append("CACHE within 7 cycles of an R14 change corrupts the ROM buffer")
        if op in ("fmult", "lmult") and self.dreg == 4:
            problems.append(f"{op} must not write to r4")
        if op == "stop" and self.slot:
            problems.append("STOP in a delay slot")

        jumps = op in BRANCH or op in ("loop", "jmp", "ljmp")
        writes_r15 = (op in ("iwt", "ibt", "lm", "lms", "move", "moves") and
                      REG.match(args[0]) and reg(args[0]) == 15)
        self.slot = op if jumps or writes_r15 else None

        r14 = (op in ("iwt", "ibt", "lm", "lms", "move", "moves", "inc", "dec") and
               args and REG.match(args[0]) and reg(args[0]) == 14)
        if op not in ("to", "with", "from", "alt1", "alt2", "alt3") and self.dreg == 14:
            r14 = True
        self.since_r14 = 0 if r14 else self.since_r14 + 1

        if op == "to":
            if self.with_pending:           # WITH a / TO b is a MOVE and resets prefixes
                if reg(args[0]) == 14:
                    self.since_r14 = 0
                self.dreg, self.with_pending = 0, False
            else:
                self.dreg = reg(args[0])
        elif op == "with":
            self.dreg, self.with_pending = reg(args[0]), True
        elif op in ("from", "alt1", "alt2", "alt3") or op in BRANCH:
            pass
        else:
            if self.dreg == 15:             # TO R15, then a load: a jump
                self.slot = op
            self.dreg, self.with_pending = 0, False
        return [] if waived else problems


class Macro:
    """A ca65 macro, expanded here so that its parameters may be registers. Labels named
    in .local get a new name at each use. Like any label they end the reach of @labels."""

    def __init__(self, head):
        name, _, params = head.partition(" ")
        self.name, self.params = name, [p.strip() for p in params.split(",") if p.strip()]
        self.lines, self.uses = [], 0

    def expand(self, args):
        if len(args) != len(self.params):
            raise XasError(f"{self.name} takes {len(self.params)} operand(s), found {len(args)}")
        self.uses += 1
        swap = dict(zip(self.params, args))
        out = []
        for line in self.lines:
            code, comment = strip_comment(line)
            if code.split()[:1] == [".local"]:
                swap.update({n.strip(): f"{self.name}_{n.strip()}_{self.uses}"
                             for n in code.split(None, 1)[1].split(",")})
                continue
            out.append(NAME.sub(lambda m: m[1] or swap.get(m[2], m[2]), code) + comment)
        return out


def expand_macros(source, name):
    """(line number, text) of the source with its own macros written out."""
    macros, current, out, errors, begun, conditions = {}, None, [], [], 0, 0

    def put(no, raw, depth):
        label, rest = LINE.match(strip_comment(raw)[0]).groups()
        word = rest.split(None, 1)
        macro = macros.get(word[0]) if word else None
        if macro is None:
            out.append((no, raw))
            return
        if label is not None:
            out.append((no, f"{label}:"))
        if depth > 20:
            raise XasError(f"{macro.name} uses itself")
        for line in macro.expand(split_operands(word[1] if len(word) > 1 else "")):
            put(no, line, depth + 1)

    for no, raw in enumerate(source.splitlines(), 1):
        label, rest = LINE.match(strip_comment(raw)[0]).groups()
        word = rest.split(None, 1)
        op = word[0].lower() if word else ""
        try:
            if op in (".macro", ".mac"):
                if current or conditions or label is not None or len(word) < 2:
                    raise XasError("a macro must be defined on its own: not inside another one or an .if, no label")
                current, begun = Macro(word[1].strip()), no
                if current.name in macros:
                    raise XasError(f"macro {current.name} is defined twice")
            elif op in (".endmacro", ".endmac"):
                if current is None:
                    raise XasError(f"{op} without a macro")
                macros[current.name], current = current, None
            elif current:
                current.lines.append(raw)
            else:
                conditions += op.startswith(".if") - (op == ".endif")
                put(no, raw, 0)
        except XasError as e:
            errors.append(f"{name}:{no}: error: {e}")
    if current:
        errors.append(f"{name}:{begun}: error: macro {current.name} never ends")
    return out, errors


def assemble(source, name="<input>"):
    lines, errors = expand_macros(source, name)
    out, lint = [f"; generated by xas from {name}; do not edit"], Lint()
    for no, raw in lines:
        code, comment = strip_comment(raw)
        label, rest = LINE.match(code).groups()
        word = rest.split(None, 1)
        op = word[0].lower() if word else ""
        named = re.match(r"^\S+\s*(=|:=)", rest)
        if op in FOREIGN and not named:
            errors.append(f"{name}:{no}: error: {op} is not a GSU instruction")
            continue
        if op not in MNEMONICS or named:
            out.append(raw)
            if label is not None:
                lint.label()
            continue
        if label is not None:
            out.append(f"{label}:")
            lint.label()
        try:
            args = split_operands(word[1] if len(word) > 1 else "")
            pieces, size = encode(op, args)
            for p in lint.check(op, args, size, "xas:ok" in comment):
                raise XasError(p)
        except XasError as e:
            errors.append(f"{name}:{no}: error: {e}")
            continue
        run = []
        for p in pieces + [None]:
            if isinstance(p, int):
                run.append(f"${p:02X}")
                continue
            if run:
                out.append("  .byte " + ",".join(run) + f"  ; {rest.strip()}")
                run = []
            if p:
                out.append("  " + p)
    return "\n".join(out) + "\n", errors


def main():
    ap = argparse.ArgumentParser(description=__doc__.split("\n")[0])
    ap.add_argument("input")
    ap.add_argument("-o", "--output", required=True)
    a = ap.parse_args()
    with open(a.input, encoding="utf-8") as f:
        text, errors = assemble(f.read(), a.input)
    if errors:
        print("\n".join(errors), file=sys.stderr)
        return 1
    with open(a.output, "w", encoding="utf-8") as f:
        f.write(text)
    return 0


if __name__ == "__main__":
    sys.exit(main())
