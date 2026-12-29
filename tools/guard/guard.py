#!/usr/bin/env python3
# SPDX-License-Identifier: GPL-2.0-or-later
"""Keep game data, built ROMs and incompatible source code out of the repository.

    guard.py             check every file git tracks or would add
    guard.py --staged    check what is about to be committed
    guard.py --install   run the staged check before every commit
    guard.py --user-grp FILE ...   also match against your own GRP's contents

Contents are inspected, never file names alone: renaming a file does not help it
through. Hashes made from --user-grp stay in memory and are never written anywhere.
"""
import argparse
import gzip
import hashlib
import io
import pathlib
import re
import struct
import subprocess
import sys
import tarfile
import zipfile
import zlib

ROOT = pathlib.Path(__file__).resolve().parents[2]
# Binary files are refused unless listed here with the generator that rebuilds them.
ALLOWED_BINARY = {}
MAX_DEPTH = 3
GO_INPUT = b"go test fuzz v1\n"          # a test input that Go has saved, as text
GO_ESCAPES = dict(zip(b"abfnrtv\\'\"", b"\a\b\f\n\r\t\v\\'\""))
CHUNK = 256
GPL_SOURCE_DIRS = ("engine/", "tools/", "converter/", "tests/", "content/")
SOURCE_SUFFIXES = (".s", ".gsu", ".spc", ".inc", ".py", ".go", ".cpp", ".sh")


def u16(b, o):
    return struct.unpack_from("<H", b, o)[0]


def is_grp(b):
    return b[:12] == b"KenSilverman"


def is_map(b):
    """BUILD map version 7: the three counts must account for every byte."""
    if len(b) < 26 or struct.unpack_from("<i", b)[0] not in (5, 6, 7, 8, 9):
        return False
    try:
        p = 20
        for size in (40, 32, 44):
            p += 2 + u16(b, p) * size
    except struct.error:
        return False
    return p == len(b)


def is_art(b):
    if len(b) < 16:
        return False
    version, _, first, last = struct.unpack_from("<4i", b)
    n = last - first + 1
    if version != 1 or not 0 < n <= 30720 or first < 0 or len(b) < 16 + 8 * n:
        return False
    xs = struct.unpack_from(f"<{n}h", b, 16)
    ys = struct.unpack_from(f"<{n}h", b, 16 + 2 * n)
    if min(xs) < 0 or min(ys) < 0:
        return False
    return len(b) == 16 + 8 * n + sum(x * y for x, y in zip(xs, ys))


def is_snes_rom(b):
    base = 512 if len(b) % 1024 == 512 else 0
    for h in (0x7FC0, 0xFFC0, 0x40FFC0):
        o = base + h
        if len(b) >= o + 0x40 and len(b) >= 0x8000:
            if u16(b, o + 0x1C) ^ u16(b, o + 0x1E) == 0xFFFF and u16(b, o + 0x1E) not in (0, 0xFFFF):
                return True
    return False


SIGNATURES = [
    (is_grp, "BUILD group file (GRP)"),
    (is_map, "BUILD map"),
    (is_art, "BUILD tile art"),
    (is_snes_rom, "SNES ROM"),
    (lambda b: b[:20] == b"Creative Voice File\x1a", "VOC sound"),
    (lambda b: b[:4] == b"MThd", "MIDI music"),
    (lambda b: b[:4] == b"LPF " and b[16:20] == b"ANIM", "ANM animation"),
    (lambda b: b[:4] == b"Rar!", "RAR archive"),
    (lambda b: b[:6] == b"7z\xbc\xaf\x27\x1c", "7z archive"),
    (lambda b: b[:2] == b"MZ", "DOS or Windows program"),
    (lambda b: b[:4] == b"SZDD", "compressed installer file"),
]
SCRIPT_WORDS = ("definequote", "gamestartup", "definelevelname", "definesound", "enda", "ends",
                "ifpdistl", "ifhitweapon", "useractor", "addlogvar")


def is_binary(b):
    if b"\0" in b[:65536]:
        return True
    try:
        b.decode("utf-8")
        return False
    except UnicodeDecodeError:
        return True


def go_string(b):
    """The bytes that a Go string literal stands for, without its quotes."""
    def one(m):
        code = m[1]
        if code[:1] in b"xuU":
            v = int(code[1:], 16)
            return bytes([v]) if code[:1] == b"x" else chr(v).encode("utf-8", "replace")
        return bytes([int(code, 8) & 255]) if code[:1].isdigit() else bytes([GO_ESCAPES[code[0]]])
    return re.sub(rb"\\(x[0-9a-fA-F]{2}|u[0-9a-fA-F]{4}|U00[01][0-9a-fA-F]{5}|[0-7]{3}|[abfnrtv\\'\"])", one, b)


def members(b):
    """Files inside an archive, so that wrapping something does not hide it."""
    if b.startswith(GO_INPUT):
        strings = re.findall(rb'"((?:[^"\\\n]|\\.)*)"|`([^`]*)`', b)
        return [(f"(input {i})", raw or go_string(quoted)) for i, (quoted, raw) in enumerate(strings)]
    try:
        if b[:2] == b"PK":
            with zipfile.ZipFile(io.BytesIO(b)) as z:
                return [(i.filename, z.read(i)) for i in z.infolist() if not i.is_dir()]
        if b[:2] == b"\x1f\x8b":
            inner = gzip.decompress(b)
            return [("(gzip)", inner)]
        if len(b) > 262 and b[257:262] == b"ustar":
            with tarfile.open(fileobj=io.BytesIO(b)) as t:
                return [(m.name, t.extractfile(m).read()) for m in t.getmembers() if m.isfile()]
    except (zipfile.BadZipFile, tarfile.TarError, OSError, EOFError, RuntimeError, zlib.error):
        return None
    return []


class UserData:
    """Fingerprints of a player's own GRP, held in memory only."""

    def __init__(self, paths=()):
        self.whole, self.chunks = set(), set()
        for path in paths:
            d = pathlib.Path(path).read_bytes()
            if not is_grp(d):
                raise SystemExit(f"{path} is not a GRP file")
            self.whole.add(hashlib.sha256(d).digest())
            n, off = struct.unpack_from("<I", d, 12)[0], 0
            off = 16 + 16 * n
            for i in range(n):
                size = struct.unpack_from("<I", d, 28 + 16 * i)[0]
                body = d[off:off + size]
                off += size
                if size:
                    self.whole.add(hashlib.sha256(body).digest())
                for o in range(0, len(body) - CHUNK + 1, CHUNK):
                    c = body[o:o + CHUNK]
                    if len(set(c)) >= 24:           # skip flat fills
                        self.chunks.add(hash(c))

    def match(self, b):
        if hashlib.sha256(b).digest() in self.whole:
            return True
        if not self.chunks:
            return False
        view = bytes(b)
        return any(hash(view[o:o + CHUNK]) in self.chunks for o in range(len(view) - CHUNK + 1))


def check(name, data, user=None, depth=0):
    """Return a list of reasons why this file must not be committed."""
    why = [text for test, text in SIGNATURES if test(data)]
    if user and user.match(data):
        why.append("matches the contents of your own GRP")
    inner = members(data) if depth < MAX_DEPTH else None
    if inner is None:
        why.append("archive that cannot be inspected")
    for n, d in inner or []:
        why += [f"{n}: {w}" for w in check(n, d, user, depth + 1)]
    if is_binary(data):
        if not why and name not in ALLOWED_BINARY:
            why.append("binary file without a generator listed in guard.py")
        return why
    text = data.decode("utf-8")
    if name.endswith("guard.py") or name.startswith("tests/unit/test_guard"):
        return why
    low = text.lower()
    words = set(low.split())
    if sum(w in words for w in SCRIPT_WORDS) >= 4:
        why.append("looks like a game script (CON)")
    if "buildlic.txt" in low and name.endswith(SOURCE_SUFFIXES):
        why.append("carries the BUILD engine licence notice, which is incompatible with the GPL")
    if depth == 0 and name.startswith(GPL_SOURCE_DIRS) and name.endswith(SOURCE_SUFFIXES):
        if "SPDX-License-Identifier:" not in text[:400]:
            why.append("source file without an SPDX licence line")
    return why


def git(*args):
    return subprocess.run(["git", "-C", str(ROOT), *args], check=True, capture_output=True).stdout


def main():
    ap = argparse.ArgumentParser(description=__doc__.split("\n")[0])
    ap.add_argument("--staged", action="store_true")
    ap.add_argument("--install", action="store_true")
    ap.add_argument("--user-grp", action="append", default=[])
    a = ap.parse_args()
    if a.install:
        hook = ROOT / git("rev-parse", "--git-path", "hooks").decode().strip() / "pre-commit"
        hook.parent.mkdir(parents=True, exist_ok=True)
        if hook.exists() and "guard.py" not in hook.read_text():
            raise SystemExit(f"{hook} already exists; add 'python3 tools/guard/guard.py --staged' to it")
        hook.write_text("#!/bin/sh\nexec python3 \"$(git rev-parse --show-toplevel)/tools/guard/guard.py\" --staged\n")
        hook.chmod(0o755)
        print(f"installed {hook}")
        return 0
    user = UserData(a.user_grp)
    if a.staged:
        names = git("diff", "--cached", "--name-only", "--diff-filter=ACMR", "-z").split(b"\0")
        files = [(n.decode(), git("show", ":" + n.decode())) for n in names if n]
    else:
        names = git("ls-files", "-z", "--cached", "--others", "--exclude-standard").split(b"\0")
        files = [(n.decode(), (ROOT / n.decode()).read_bytes()) for n in names
                 if n and (ROOT / n.decode()).is_file()]
    bad = 0
    for name, data in files:
        for why in check(name, data, user):
            print(f"BLOCKED {name}: {why}", file=sys.stderr)
            bad += 1
    print(f"guard: {len(files)} files checked, {bad} problem(s)")
    return 1 if bad else 0


if __name__ == "__main__":
    sys.exit(main())
