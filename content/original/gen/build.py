#!/usr/bin/env python3
# SPDX-License-Identifier: GPL-2.0-or-later
"""Generate the data banks of the M2 scene ROM.

    build.py {tall,wide} -o banks.bin        banks $41 onwards, 64 KB each

Bank $41 video assets, $42-$43 wall textures, $44-$45 creatures, $48 on: views.
"""
import argparse
import functools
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
import tables  # noqa: E402
import textures  # noqa: E402
import vidbank  # noqa: E402

BANK = 0x10000
FIRST, TEXTURES, CREATURES, VIEWS = 0x41, 0x42, 0x44, 0x48


def word(first_bank, slot):
    return (slot & 15) << 12 | (first_bank + (slot >> 4))


def by_columns(pictures):
    """Pictures of 64x64 stored a column at a time, padded to whole banks."""
    data = b"".join(p.T.tobytes() for p in pictures)
    return data + b"\0" * (-len(data) % BANK)


@functools.lru_cache(None)
def art():
    """Everything that does not depend on the window shape."""
    gun, gun_colours = driver.build()
    cross, cross_colours = driver.crosshair()
    sheet = np.zeros((128, 128), np.uint8)
    sheet[:64, :64], sheet[:16, 64:80] = gun, cross
    pal = palette.build([gun_colours, cross_colours])
    return textures.build(), scuttler.build(), sheet, pal, statusbar.build()


class Scene:
    def __init__(self, shape):
        self.view = tables.View(shape)
        walls, creatures, self.sheet, self.palette, self.hud = art()
        self.banks = {}
        for first, pictures in ((TEXTURES, walls), (CREATURES, creatures)):
            data = by_columns(pictures)
            for i in range(0, len(data), BANK):
                self.banks[first + i // BANK] = np.frombuffer(data[i:i + BANK], np.uint8)
        self.sectors = pump_hall.build(lambda frame: word(CREATURES, frame))
        self.picture = draw_spec.Picture(self.view, self.banks.__getitem__)
        self.walker = portal.Walker(self.view, self.sectors, self.picture, lambda slot: word(TEXTURES, slot))
        self.cameras = pump_hall.camera()

    def draw(self, x, y, angle, phase=0, eye=None):
        """Return (horizon + 1, word list); the picture is in self.picture."""
        home = next(s for s in self.sectors if portal.contains(s, x, y))
        eye = home.floor + pump_hall.EYE if eye is None else eye
        words = self.walker.walk(x, y, eye, angle, self.view.h // 2, phase)
        return self.view.h // 2 + 1, words

    def views(self):
        """Every view on the camera path, with the eye height smoothed over steps."""
        eye, out = None, []
        for i, (x, y, a) in enumerate(self.cameras):
            home = next(s for s in self.sectors if portal.contains(s, x, y))
            target = home.floor + pump_hall.EYE
            eye = target if eye is None else eye + (target - eye) * 0.35
            out.append(self.draw(x, y, a, i // 3, eye))
            used = self.picture.count
            if used["sprites"] > 32 or used["sprite_columns"] > 680:
                raise ValueError(f"view {i} has more sprites than the GSU has room for")
        return out


def pack_views(views):
    """Directory of 4 bytes per view, then the views; none crosses a bank."""
    banks = [bytearray(len(views) * 4)]
    for i, (horizon, words) in enumerate(views):
        data = np.array([len(words), horizon, *words], "<u2").tobytes()
        if len(words) * 2 > 4096:
            raise ValueError(f"view {i} has {len(words)} words, over the 4 KB list")
        if len(banks[-1]) + len(data) > BANK:
            banks.append(bytearray())
        at, bank = len(banks[-1]), VIEWS + len(banks) - 1
        banks[0][i * 4:i * 4 + 4] = bytes((at & 255, at >> 8, bank, 0))
        banks[-1] += data
    return b"".join(bytes(b) + b"\xff" * (BANK - len(b)) for b in banks)


def image(scene, views):
    """All banks from $41 up."""
    out = bytearray(vidbank.build(scene.view.wide, scene.hud, scene.palette, scene.sheet))
    for b in range(TEXTURES, VIEWS):
        out += scene.banks[b].tobytes() if b in scene.banks else b"\xff" * BANK
    return bytes(out) + pack_views(views)


def main():
    ap = argparse.ArgumentParser(description=__doc__.split("\n")[0])
    ap.add_argument("shape", choices=["tall", "wide"])
    ap.add_argument("-o", "--output", required=True)
    a = ap.parse_args()
    scene = Scene(a.shape)
    views = scene.views()
    out = pathlib.Path(a.output)
    out.write_bytes(image(scene, views))
    out.with_suffix(".inc").write_text(f"VIEW_COUNT = {len(views)}\n")


if __name__ == "__main__":
    main()
