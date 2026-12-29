# SPDX-License-Identifier: GPL-2.0-or-later
"""The level reader against a level typed by hand. One person wrote tools/level.py and another one the
level and what is in it (tests/formats/hand.*), both from docs/formats.md, without seeing each other's
work. The two agreed at once. What the document had left open was then decided, and both follow that."""
import json
import math
import pathlib
import random
import sys
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT / "tools"))
import level  # noqa: E402

HAND = ROOT / "tests" / "formats"
ROM, AT, NAMED = level.text_to_rom((HAND / "hand.txt").read_text(encoding="utf-8"))
WANT = json.loads((HAND / "hand.json").read_text(encoding="utf-8"))
PARTS = {"wall": ["wall"], "opening": ["above", "below"], "see-through": ["above", "below", "inside"]}

# name: (place, bytes that replace the ones there, one of the problems that the check must list)
DAMAGES = {
    "version": ("10:9000", "02", "header: version 2 instead of 1"),
    "one room too many": ("10:9002", "07", "$10:9070: rooms begins inside of planes"),
    "one moving corner too many": ("10:902C", "03", "$10:90C8: moving corners begins inside of changing textures"),
    "pointer to the looks": ("10:9018", "06", "header: the pointer to the looks is not $12:8000"),
    "start outside": ("10:9030", "00 05", "start: is not inside piece 1"),
    "point of a slope too far away": ("13:8104", "00 80", "piece 2: the point of the slope of its ceiling is more"
                                      " than 4,095 units from one of its corners"),
    "light below a wall": ("11:800B", "0A", "piece 0, side 0: a wall has a light for a part below it"),
    "slope without a flag": ("10:9070", "00 81", "room 0: the floor slopes by its flag or by its address,"
                                                 " but not by both"),
    "address inside of a slope": ("10:9074", "04", "$13:8104: a slope begins inside of a slope"),
    "slope too high": ("10:9048", "00 7F", "piece 2: the floor is out of range at one of its corners"),
    "piece not convex": ("11:8065", "C0 FB C0 FF", "piece 1: is not convex"),
    "cut to another room": ("11:8028", "02", "piece 0, side 3: a cut leads into another room, in piece 2"),
    "cut that blocks": ("11:8076", "28", "piece 1, side 4: a cut blocks"),
    "fixed corner instead of a moving one": ("11:8158", "00 04 00 FC FF 07", "piece 5, side 1: its partner in piece 6"
                                             " does not name the same moving corners"),
    "too many texels": ("11:8014", "01 10", "piece 0, side 1: more than 2 texels per unit along it"),
    "address inside of a look": ("11:815E", "1B", "$12:801B: a part of a look begins inside of a part of a look"),
    "wall hangs from another room": ("12:8005", "02", "look part at $12:8000 (wall): hangs from 2,"
                                                      " allowed are 0 to 1"),
    "part that is half empty": ("12:800F", "40", "look part at $12:800C (above): slot 0, allowed are 8 to 15"),
    "flat object without a texture": ("12:8072", "00 " * 6, "look part at $12:8072 (flat picture): has no texture"),
    "object upside down": ("13:8006", "00 02", "object 0: its upper edge is not above its lower edge"),
    "object missing in a list": ("14:FFF8", "02", "object 1: touches piece 0, but is not in its list"),
    "object in a wrong list": ("14:FFF8", "02", "object 2: is in the list of piece 0, but not in it"),
}


def place(bank, slot):
    return f"${bank}:{slot * 4096:04X}"


def names(**flags):
    return {name.replace("_", " ") for name, on in flags.items() if on}


def part(want, hangs_at):
    """A part of a look as the reader gives it, from the one in hand.json."""
    if want is None:
        return None
    number, first = want["changing"], want
    if number is not None:
        first = WANT["changing_textures"][number]["pictures"][0]
    return {"texture": place(first["bank"], first["slot"]), "changing_texture": number,
            "texels_across": want["columns_to_add"], "scale": want["scale"], "texel_down": want["position_down"],
            "hangs_from": want["hangs_from"].replace("object top", "upper edge of the object"), "hangs_at": hangs_at,
            "flags": names(upside_down=want["upside_down"], changing_texture=number is not None)}


def room(want):
    flags = zip(("floor_slopes", "ceiling_slopes", "ceiling_sky", "floor_water", "floor_sky"), level.ROOM_FLAGS)
    out = {"light_change": want["light_change"], "flags": {text for flag, text in flags if want["flags"][flag]}}
    for plane in ("floor", "ceiling"):
        kinds = [kind for kind in ("sky", "water") if want["flags"].get(f"{plane}_{kind}")]
        slope = want[plane + "_slope"]
        out[plane] = {"height": want[plane], "kind": (kinds or ["solid"])[0], "ramp": want[plane + "_ramp"],
                      "light": want[plane + "_light"], "light_seen": want[plane + "_light_shown"],
                      "slope": slope and {k: slope[k] for k in ("east", "north", "x", "y")}}
    return out


def side(piece, number):
    want = WANT["pieces"][piece]["sides"][number]
    x, y = WANT["pieces"][piece]["corners"][number]
    out = {"x": x, "y": y, "moving_corner": want["moving_corner"], "piece": want["neighbour"],
           "kind": want["kind"].replace("see-through", "see-through opening"),
           "flags": names(blocks_walkers=want["blocks_walkers"], blocks_shots=want["blocks_shots"],
                          corner_moves=want["moving_corner"] is not None)}
    if want["kind"] != "cut":
        look = WANT["looks"][want["look"]]
        use = look["used_by"].index([piece, number])
        out |= {"texels_along": want["texels_along"], "texel_across": want["texel_at_start"],
                "light": want["light"], "light_below": want["light_below"], "keeps_light": want["keeps_light"], "look": {role: part(p, p and p["hangs_at"][use])
                                                 for role, p in zip(PARTS[want["kind"]], look["parts"])}}
    return out


def thing(want):
    flat = want["kind"] == "flat"
    flags = {k: want[k] for k in ("mirrored", "front_only", "blocks_walkers", "blocks_shots")}
    out = {"lower": want["z_low"], "upper": want["z_high"], "light": want["light"], "flags": names(flat=flat, **flags)}
    if not flat:
        x, y = want["middle"]
        return out | {"x": x, "y": y, "half_width": want["half_width"], "picture": want["picture"]}
    (x, y), (right_x, right_y) = want["left_end"], want["right_end"]
    picture = next(p for p in WANT["flat_pictures"] if p["at"] == want["flat_picture"])
    texels = {"texels_along": picture["texels_along"], "texel_across": picture["texel_at_left_end"]}
    return out | {"x": x, "y": y, "right_x": right_x, "right_y": right_y,
                  "picture": part(picture, picture["hangs_at"]) | texels}


def damaged(where, data):
    """The problems of the level after some bytes were replaced."""
    bank, address = (int(n, 16) for n in where.split(":"))
    rom, at, data = bytearray(ROM), bank * 32768 + address - 32768, bytes.fromhex(data)
    rom[at:at + len(data)] = data
    return level.check(level.read(bytes(rom), *AT, NAMED))


class Hand(unittest.TestCase):
    maxDiff = None

    def setUp(self):
        self.level = level.read(ROM, *AT, NAMED)

    def test_no_rule_is_broken(self):
        self.assertEqual(level.check(self.level), [])

    def test_every_value_is_as_it_was_meant(self):
        got, start = self.level, WANT["start"]
        self.assertEqual((got["at"], got["version"]), ("$" + WANT["header"]["at"], 1))
        self.assertEqual(got["start"], {k: start[k] for k in ("x", "y", "z", "piece")} | {"angle": start["degrees"]})
        self.assertEqual(got["rooms"], [room(r) for r in WANT["rooms"]])
        self.assertEqual(got["pieces"], [{"room": p["room"], "objects": p["objects"], "sides": [
            side(i, k) for k in range(len(p["sides"]))]} for i, p in enumerate(WANT["pieces"])])
        self.assertEqual(got["objects"], [thing(o) for o in WANT["objects"]])
        self.assertEqual(got["moving_corners"], [{"x": c["x"], "y": c["y"]} for c in WANT["moving_corners"]])
        self.assertEqual(got["changing_textures"], [
            {"pictures": [place(**p) for p in t["pictures"]], "back_and_forth": t["back_and_forth"], "ticks": t["ticks"], "seconds": t["ticks"] / 30 or None}
            for t in WANT["changing_textures"]])

    def test_lights_of_sides(self):
        for i, piece in enumerate(self.level["pieces"]):
            change = self.level["rooms"][piece["room"]]["light_change"]
            for side, want in zip(piece["sides"], WANT["pieces"][i]["sides"]):
                if side["kind"] != "cut":
                    light = side["light"] if side["keeps_light"] else min(7, max(0, side["light"] + change))
                    self.assertEqual(light, want["light_shown"])

    def heights(self, piece, at):
        """Floor and ceiling of the room of a piece at some point."""
        room = self.level["pieces"][piece]["room"]
        return [level.height(self.level, room, ceiling, at["x"], at["y"]) for ceiling in (False, True)]

    def test_heights_of_slopes_and_openings(self):
        rooms = self.level["rooms"]
        for i, want in enumerate(WANT["rooms"]):
            for plane in ("floor", "ceiling"):
                for at in (want[plane + "_slope"] or {}).get("samples", []):
                    self.assertEqual(level.height(self.level, i, plane == "ceiling", at["x"], at["y"]), at["height"])
        for want in WANT["walls_seen_at_openings"]["sides"]:
            piece, number = want["side"]
            sides = self.level["pieces"][piece]["sides"]
            side, end = sides[number], sides[(number + 1) % len(sides)]
            both = [rooms[self.level["pieces"][i]["room"]] for i in (piece, side["piece"])]
            for name, at in (("at_start", side), ("at_end", end)):
                (floor, ceiling), (low, high) = self.heights(piece, at), self.heights(side["piece"], at)
                # between two skies the opening reaches as far as the room that it is seen from
                low = floor if all(r["floor"]["kind"] == "sky" for r in both) else low
                high = ceiling if all(r["ceiling"]["kind"] == "sky" for r in both) else high
                got = {"above": [high, ceiling] if high < ceiling else None, "below": [floor, low] if low > floor else None}
                if "inside" in side["look"]:
                    got["inside"] = [max(low, floor), min(high, ceiling)]
                self.assertEqual(got, want[name], want["side"])

    def test_texels(self):
        for want in WANT["texel_samples"]["points"]:
            piece, number = want["side"]
            sides = self.level["pieces"][piece]["sides"]
            a, b = sides[number], sides[(number + 1) % len(sides)]
            look = list(a["look"].values())[want["part"]]
            share = want["along"] / math.dist((a["x"], a["y"]), (b["x"], b["y"]))
            column = (a["texel_across"] + look["texels_across"] + a["texels_along"] * share) % 64
            row = (look["texel_down"] + (look["hangs_at"] - want["z"]) * look["scale"]) % 64
            if "upside down" in look["flags"]:
                row = 63 - math.floor(row)
            self.assertEqual((column, row), (want["column"], want["row"]), want)

    def test_damages_are_noticed(self):
        for name, (where, data, problem) in DAMAGES.items():
            with self.subTest(name):
                self.assertIn(problem, damaged(where, data))

    def test_random_damage_does_not_crash(self):
        rng = random.Random(1)
        for _ in range(500):
            rom = bytearray(ROM)
            for at in rng.sample(sorted(NAMED), rng.choice((1, 1, 2, 5, 30))):
                rom[at] = rng.randrange(256)
            rom = bytes(rom[:rng.choice((len(rom), rng.randrange(len(rom))))])
            level.check(level.read(rom, *AT, NAMED))

    def test_wrong_text_is_refused(self):
        for text, why in {"": "no place", "00": "before the first place", "@40:8000 00": "not a place",
                          "@00:8000 0G": "neither", "@00:FFFF 00 00": "past the end",
                          "@00:8000 00 00 @00:8001 00": "given twice"}.items():
            with self.subTest(text), self.assertRaisesRegex(ValueError, why):
                level.text_to_rom(text)


if __name__ == "__main__":
    unittest.main()
