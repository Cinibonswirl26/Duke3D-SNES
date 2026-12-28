#!/usr/bin/env python3
# SPDX-License-Identifier: GPL-2.0-or-later
"""Generate the data banks of the M2 scene ROM.

    build.py art -o art.bin                      banks $02-$0F, and art.inc with the
                                                 number of views
    build.py {tall,wide} --art art.bin -o v.bin  the 24 banks of views for that shape

Banks are 32 KB. $02 video assets ($03 is GSU code), $04-$07 wall textures, $08-$0B
creatures, $10-$27 views for TALL, $28-$3F views for WIDE.
"""
import argparse
import collections
import pathlib
import sys

import numpy as np

HERE = pathlib.Path(__file__).resolve().parent
sys.path[:0] = [str(HERE), str(HERE.parents[2] / "tools")]
import draw_spec  # noqa: E402
import driver  # noqa: E402
import palette  # noqa: E402
import portal  # noqa: E402
import pump_hall  # noqa: E402
import scuttler  # noqa: E402
import statusbar  # noqa: E402
import supplies  # noqa: E402
import tables  # noqa: E402
import textures  # noqa: E402
import vidbank  # noqa: E402

BANK = 0x8000                   # each is seen at $8000-$FFFF
VIDEO, TEXTURES, CREATURES = 0x02, 0x04, 0x08
VIEWS, VIEW_BANKS = dict(tall=0x10, wide=0x28), 24      # the same numbers as in unpack.gsu


def word(first_bank, slot):
    return (8 | slot & 7) << 12 | first_bank + (slot >> 3)


def by_columns(pictures):
    """Pictures of 64x64 stored a column at a time, padded to whole banks."""
    data = b"".join(p.T.tobytes() for p in pictures)
    return data + b"\0" * (-len(data) % BANK)


def art_banks():
    """Banks $02 to $0F: everything that does not depend on the window shape. Takes a while."""
    gun, gun_colours = driver.build()
    cross, cross_colours = driver.crosshair()
    sheet = np.zeros((128, 128), np.uint8)
    sheet[:64, :64], sheet[:16, 64:80] = gun, cross
    pal = palette.build([gun_colours, cross_colours])
    out = vidbank.build(statusbar.build(), pal, sheet)
    for end, data in ((TEXTURES, by_columns(textures.build())), (CREATURES, by_columns([*scuttler.build(), supplies.build()])),
                      (VIEWS["tall"], b"")):
        room = (end - VIDEO) * BANK
        if len(out) > room:
            raise ValueError(f"the data before bank ${end:X} is {len(out) - room} bytes too long")
        out += b"\xff" * (room - len(out)) + data
    return out


class Scene:
    def __init__(self, shape, bank):
        """bank: gives the contents of a texture or creature bank by its number."""
        self.view = tables.View(shape)
        self.sectors = pump_hall.build(lambda slot: word(CREATURES, slot))
        self.picture = draw_spec.Picture(self.view, bank)
        self.walker = portal.Walker(self.view, self.sectors, self.picture, lambda slot: word(TEXTURES, slot))
        self.cameras = pump_hall.camera()

    def draw(self, x, y, angle, phase=0, eye=None):
        """Return (horizon + 1, draw list); the picture is in self.picture."""
        home = next(s for s in self.sectors if portal.contains(s, x, y))
        eye = home.z(False, (x, y)) + pump_hall.EYE if eye is None else eye
        commands = self.walker.walk(x, y, eye, angle, self.view.h // 2, phase)
        return self.view.h // 2 + 1, commands

    def views(self):
        """Every view on the camera path, with the eye height smoothed over steps."""
        eye, out = None, []
        for i, (x, y, a) in enumerate(self.cameras):
            home = next(s for s in self.sectors if portal.contains(s, x, y))
            target = home.z(False, (x, y)) + pump_hall.EYE
            eye = target if eye is None else eye + (target - eye) * 0.35
            out.append(self.draw(x, y, a, i // 3, eye))
        return out


def command_addresses(shape):
    """Where the routine of each command is, from the linked GSU image."""
    labels = (HERE.parents[2] / f"build/{shape}/draw.lbl").read_text().split()
    at = {name[1:]: int(a, 16) & 0xFFFF for a, name in zip(labels[1::3], labels[2::3])}
    return {name: at["do_" + name] for name in draw_spec.COMMANDS}


def pack_views(shape, views):
    """The banks of views as described in engine/gsu/unpack.gsu. No view crosses a bank."""
    address = command_addresses(shape)
    lists = [draw_spec.pack(commands, address) for _, commands in views]
    common = [w for w, _ in collections.Counter(w for words in lists for w in words).most_common(256)]
    common += [0] * (256 - len(common))
    number, start = {w: i for i, w in enumerate(common)}, np.array(common, "<u2").tobytes()
    banks = [bytearray(start) + bytearray(4 * len(views))]
    for i, ((horizon, _), words) in enumerate(zip(views, lists)):
        words += [common[0]] * (-len(words) % 8)                    # nobody reads past the end
        data = bytearray(np.array([len(words) // 8, horizon], "<u2").tobytes())
        for j in range(0, len(words), 8):
            group = words[j:j + 8]
            data.append(sum(1 << k for k, w in enumerate(group) if w in number))
            for w in group:
                data += bytes([number[w]]) if w in number else w.to_bytes(2, "little")
        if len(banks[-1]) + len(data) > BANK:
            banks.append(bytearray(start))
        at, bank = BANK + len(banks[-1]), VIEWS[shape] + len(banks) - 1
        banks[0][512 + i * 4:516 + i * 4] = bytes((at & 255, at >> 8, bank, 0))
        banks[-1] += data
    if len(banks) > VIEW_BANKS:
        raise ValueError(f"the views need {len(banks)} banks, over the {VIEW_BANKS} there are")
    return b"".join(bytes(b) + b"\xff" * (BANK - len(b)) for b in banks)


def unpack_view(rom_bank, shape, i):
    """(horizon + 1, words) of one view. rom_bank: gives a bank as bytes by its number."""
    first = rom_bank(VIEWS[shape])
    entry = first[512 + i * 4:515 + i * 4]
    bank, at = rom_bank(int(entry[2])), (int(entry[0]) | int(entry[1]) << 8) - BANK
    word = lambda at: int(bank[at]) | int(bank[at + 1]) << 8                        # noqa: E731
    groups, horizon, out = word(at), word(at + 2), []
    at += 4
    for _ in range(groups):
        flags, at = int(bank[at]), at + 1
        for k in range(8):
            known = flags >> k & 1
            out.append(word(2 * int(bank[at])) if known else word(at))
            at += 1 if known else 2
    return horizon, out


def main():
    ap = argparse.ArgumentParser(description=__doc__.split("\n")[0])
    ap.add_argument("part", choices=["art", "tall", "wide"])
    ap.add_argument("--art", help="the finished art banks")
    ap.add_argument("-o", "--output", required=True)
    a = ap.parse_args()
    out = pathlib.Path(a.output)
    if a.part == "art":
        out.write_bytes(art_banks())
        out.with_suffix(".inc").write_text(f"VIEW_COUNT = {len(pump_hall.camera())}\n")
    else:
        art = np.fromfile(a.art, np.uint8).reshape(-1, BANK)
        data = pack_views(a.part, Scene(a.part, lambda n: art[n - VIDEO]).views())
        out.write_bytes(data + b"\xff" * (VIEW_BANKS * BANK - len(data)))


if __name__ == "__main__":
    main()
