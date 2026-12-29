# SPDX-License-Identifier: GPL-2.0-or-later
"""Plant one sample of everything the guard must stop. All samples are made here."""
import gzip
import io
import pathlib
import random
import struct
import sys
import tempfile
import unittest
import zipfile

ROOT = pathlib.Path(__file__).resolve().parents[2]
sys.path[:0] = [str(ROOT / "tools/guard"), str(ROOT / "tools")]
import guard  # noqa: E402
import mkrom  # noqa: E402

RNG = random.Random(1)


def noise(n):
    return bytes(RNG.randrange(256) for _ in range(n))


def make_grp(files):
    head = b"KenSilverman" + struct.pack("<I", len(files))
    head += b"".join(n.encode().ljust(12, b"\0") + struct.pack("<I", len(d)) for n, d in files)
    return head + b"".join(d for _, d in files)


def make_map(sectors=2, walls=8, sprites=1):
    return (struct.pack("<4i2h", 7, 0, 0, 0, 0, 0) + struct.pack("<H", sectors) + bytes(40 * sectors) +
            struct.pack("<H", walls) + bytes(32 * walls) + struct.pack("<H", sprites) + bytes(44 * sprites))


def make_art():
    return struct.pack("<4i", 1, 0, 0, 1) + struct.pack("<2h2h2i", 8, 4, 8, 2, 0, 0) + noise(72)


def go_input(data):
    text = "".join(chr(c) if 32 <= c < 127 and c not in b'\\"' else f"\\x{c:02x}" for c in data)
    return f'go test fuzz v1\n[]byte("{text}")\n'.encode()


def zipped(name, data):
    f = io.BytesIO()
    with zipfile.ZipFile(f, "w") as z:
        z.writestr(name, data)
    return f.getvalue()


def make_rom():
    engine = bytearray(65536)
    for at, value in (mkrom.MAP_MODE, mkrom.SIZE_CODE):
        engine[at] = value
    return mkrom.build(engine)


SAMPLES = {
    "grp": make_grp([("A.DAT", noise(600))]),
    "map": make_map(),
    "map with no sprites": make_map(sprites=0),
    "art": make_art(),
    "voc": b"Creative Voice File\x1a" + noise(40),
    "midi": b"MThd" + struct.pack(">IHHH", 6, 1, 1, 96) + noise(20),
    "anm": b"LPF " + bytes(12) + b"ANIM" + noise(20),
    "rom": make_rom(),
    "rom with copier header": bytes(512) + make_rom(),
    "rar": b"Rar!\x1a\x07\x01\x00" + noise(20),
    "7z": b"7z\xbc\xaf\x27\x1c" + noise(20),
    "exe": b"MZ" + noise(60),
    "grp in a zip": zipped("readme.txt", make_grp([("A", b"x")])),
    "map in a zip in a gzip": gzip.compress(zipped("a.txt", make_map())),
    "broken zip": b"PK\x03\x04" + noise(50),
    "grp in a test input of Go": go_input(make_grp([("A", b"x")])),
    "map in a test input of Go": go_input(make_map()),
    "unknown binary": noise(300),
    "script": b"definequote 1 X\ndefinelevelname 0 0 A\ndefinesound 1 a.voc\ngamestartup 1\nenda\n",
}


class Guard(unittest.TestCase):
    def test_catches_every_sample_under_a_harmless_name(self):
        for what, data in SAMPLES.items():
            with self.subTest(what):
                self.assertTrue(guard.check("docs/notes.txt", data), "not caught")

    def test_source_rules(self):
        self.assertTrue(guard.check("engine/cpu/x.s", b"; no licence\n nop\n"))
        self.assertFalse(guard.check("engine/cpu/x.s", b"; SPDX-License-Identifier: GPL-2.0-or-later\n"))
        self.assertTrue(guard.check("engine/cpu/x.s", b"; SPDX-License-Identifier: GPL-2.0-or-later\n"
                                                      b"; see BUILDLIC.TXT\n"))

    def test_strings_of_go(self):
        self.assertEqual(guard.go_string(rb'a\x41\n\"\\\u00e9\101'), 'aA\n"\\\u00e9A'.encode())
        self.assertEqual(guard.members(go_input(bytes(range(256))))[0][1], bytes(range(256)))

    def test_user_grp_content_in_any_wrapping(self):
        tile = noise(4000)
        with tempfile.TemporaryDirectory() as d:
            p = pathlib.Path(d) / "x"
            p.write_bytes(make_grp([("T.ART", tile), ("S.VOC", noise(900))]))
            user = guard.UserData([p])
        for what, data in {"whole entry": tile, "slice at an odd offset": b"zz" + tile[333:1200],
                           "inside a larger file": noise(77) + tile + noise(5)}.items():
            with self.subTest(what):
                self.assertIn("matches the contents of your own GRP", guard.check("a.txt", data, user))
        self.assertNotIn("matches the contents of your own GRP", guard.check("a.txt", noise(4000), user))

    def test_repository_is_clean(self):
        for name in guard.git("ls-files", "-z", "--cached", "--others", "--exclude-standard").split(b"\0"):
            p = ROOT / name.decode()
            if name and p.is_file():
                with self.subTest(name):
                    self.assertEqual(guard.check(name.decode(), p.read_bytes()), [])


if __name__ == "__main__":
    unittest.main()
