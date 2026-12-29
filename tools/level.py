# SPDX-License-Identifier: GPL-2.0-or-later
"""Reads levels of format 1 and checks them. It follows docs/formats.md and shares no code with the converter."""

import json
import math
import re
import struct
import sys

BANK = 0x8000
LOW, HIGH = -4096, 4095.875  # range of positions and heights, in units
REACH = 4095  # a slope's point is at most so far from the corners of its rooms, along x and y
BEHIND = 3  # an object may lie so many units behind the wall that it hangs on
KINDS = ("wall", "cut", "opening", "see-through opening")
PARTS = {"wall": ("wall",), "cut": (), "opening": ("above", "below"),
         "see-through opening": ("above", "below", "inside")}
HANGS = ("own ceiling", "own floor", "other ceiling", "other floor", "lower ceiling",
         "higher floor", "upper edge of the object")
MAY_HANG = {"wall": (0, 1), "flat picture": (6,)}  # every other part: 0 to 5
ROOM_FLAGS = ("floor slopes", "ceiling slopes", "ceiling is sky", "floor is water", "floor is sky")
SIDE_FLAGS = ("blocks walkers", "blocks shots", "corner moves")
OBJECT_FLAGS = ("flat", "mirrored", "front only", "blocks walkers", "blocks shots")
HEADER = "<4H" + "HBB" * 9 + "2H3h2H6s"
POINTERS = ("rooms", "planes", "pieces", "slopes", "looks", "objects", "object lists",
            "moving corners", "changing textures")
SLOPE, PART, ENTRY = "a slope", "a part of a look", "an entry of an object list"
COUNTS = {"rooms": (1, 640), "pieces": (1, 2047), "objects": (0, 2047),
          "moving corners": (0, 256), "changing textures": (0, 256)}


def text_to_rom(text):
    """Turn a level typed as text into (ROM bytes, (bank, address) of its header, bytes that it names).

    Raises ValueError with the number of the line if the text breaks its own rules.
    """
    named, first, place = {}, None, None
    for number, line in enumerate(text.splitlines(), 1):
        for word in line.split(";")[0].split():
            if match := re.fullmatch(r"@([0-9A-Fa-f]{2}):([0-9A-Fa-f]{4})", word):
                bank, address = (int(part, 16) for part in match.groups())
                if bank > 0x3F or address < BANK:
                    raise ValueError(f"line {number}: {word} is not a place in the ROM")
                place = bank * BANK + address - BANK
                end = (bank + 1) * BANK
                first = first or (bank, address)
            elif not re.fullmatch(r"[0-9A-Fa-f]{2}", word):
                raise ValueError(f"line {number}: {word!r} is neither a byte nor a place")
            elif place is None:
                raise ValueError(f"line {number}: a byte comes before the first place")
            elif place == end:
                raise ValueError(f"line {number}: the bytes run past the end of their bank")
            elif place in named:
                raise ValueError(f"line {number}: {where(place)} is given twice")
            else:
                named[place] = int(word, 16)
                place += 1
    if first is None:
        raise ValueError("the text names no place, so it has no header")
    rom = bytearray((max(named, default=first[0] * BANK) // BANK + 1) * BANK)
    for place, value in named.items():
        rom[place] = value
    return bytes(rom), first, set(named)


def where(place):
    """Name a byte of the ROM file by bank and address."""
    return f"${place // BANK:02X}:{place % BANK + BANK:04X}"


def words(bits, names):
    """The names of the bits that are set."""
    return {name for i, name in enumerate(names) if bits >> i & 1}


class Source:
    """The ROM, what was read from it, and a note of everything in it that breaks a rule."""

    def __init__(self, rom):
        self.rom, self.notes, self.used = rom, {}, set()  # used: (first byte, size, kind) of each record

    def note(self, broken, text):
        """Keep the text if something is broken. Tells whether it is."""
        if broken:
            self.notes[text] = True
        return bool(broken)

    def table(self, bank, address, count, form, what, kind=None):
        """Unpack as many of the records as lie in the ROM and in the bank."""
        size = struct.calcsize(form)
        start, fit = bank * BANK + address - BANK, 0
        if 0 <= bank <= 0x3F and BANK <= address < 2 * BANK:
            fit = max(0, min(2 * BANK - address, len(self.rom) - start) // size)
        self.note(fit < count, f"{what}: ${bank:02X}:{address:04X} has room for {fit} of {count}"
                               f" records of {size} bytes before its bank or the ROM ends")
        places = [start + i * size for i in range(min(fit, count))]
        self.used |= {(place, size, kind or what) for place in places}
        return [struct.unpack_from(form, self.rom, place) for place in places]

    def record(self, bank, address, form, what, kind=None):
        """Unpack one record. None if it does not lie in the ROM."""
        return next(iter(self.table(bank, address, 1, form, what, kind)), None)

    def check_use(self, named):
        """No byte is in two records. If it is known which bytes a text names, they are the ones in use."""
        records = sorted(self.used)
        for (first, size, kind), (second, _, other) in zip(records, records[1:]):
            self.note(second < first + size, f"{where(second)}: {other} begins inside of {kind}")
        if named is not None:
            used = {place + i for place, size, _ in records for i in range(size)}
            for places, what in ((used - named, "is used, but the text does not name it"),
                                 (named - used, "is in the text, but in no record")):
                for place in sorted(places):
                    self.note(place - 1 not in places, f"{where(place)}: {what}")


def read(rom, bank, address, named=None):
    """Read the level whose header is at this place. named is what text_to_rom() says about a text.

    The result is made of dicts and lists. Lengths are in units, angles in degrees, and what cannot
    be read is None. Rules that only the stored bytes show are checked here; check() passes them on.
    """
    src = Source(rom)
    level = {"at": f"${bank:02X}:{address:04X}", "version": None, "start": None, "rooms": [],
             "pieces": [], "objects": [], "moving_corners": [], "changing_textures": [],
             "textures_not_in_rom": set(), "notes": []}
    head = src.record(bank, address, HEADER, "header")
    if head:
        read_level(src, level, head)
        src.check_use(named)
    level["notes"] = list(src.notes)
    return level


def read_level(src, level, head):
    """Fill in everything that the header leads to."""
    level["version"] = head[0]
    src.note(head[0] != 1, f"header: version {head[0]} instead of 1")
    src.note(any(head[-1]), "header: the last 6 bytes are not 0")
    counts = dict(zip(COUNTS, (*head[1:4], *head[31:33])))
    pointers = {name: head[4 + 3 * i:7 + 3 * i] for i, name in enumerate(POINTERS)}
    for name, (low, high) in COUNTS.items():
        src.note(not low <= counts[name] <= high,
                 f"header: {counts[name]} {name}, allowed are {low} to {high}")
    for name, (address, bank, zero) in pointers.items():
        given = address or bank or zero
        if counts.get(name) == 0:
            src.note(given, f"header: there are no {name}, but their pointer is not 0")
        elif given:
            src.note(address < BANK or bank > 0x3F or zero,
                     f"header: ${zero:02X}{bank:02X}{address:04X} is not a pointer ({name})")

    def table(name, form, count=None):
        address, bank, _ = pointers[name]
        count = counts[name] if count is None else count
        return src.table(bank, address, count, form, name) if count else []

    def bank_of(name):
        src.note(not any(pointers[name]), f"header: the pointer to the {name} is 0, but they are used")
        return pointers[name][1]

    level["moving_corners"] = [{"x": x / 8, "y": y / 8} for x, y in table("moving corners", "<hh")]
    level["changing_textures"] = [read_changing(src, level, f"changing texture {i}", *row)
                                  for i, row in enumerate(table("changing textures", "<HBB"))]
    planes = table("planes", "<HH", counts["rooms"])
    level["rooms"] = [read_room(src, f"room {i}", row, planes[i] if i < len(planes) else None, bank_of)
                      for i, row in enumerate(table("rooms", "<hhBBbB"))]
    level["objects"] = [read_object(src, level, f"object {i}", row, bank_of)
                        for i, row in enumerate(table("objects", "<6hHBB"))]
    rows = table("pieces", "<HBBHH")
    for i, row in enumerate(rows):
        src.note(row[3] >= len(level["rooms"]), f"piece {i}: there is no room {row[3]}")
    owners = [level["rooms"][row[3]] if row[3] < len(level["rooms"]) else None for row in rows]
    lists = {0: []}
    for i, (address, bank, count, room, objects) in enumerate(rows):
        src.note(not 3 <= count <= 32, f"piece {i}: {count} sides, allowed are 3 to 32")
        if objects not in lists:
            lists[objects] = read_list(src, len(level["objects"]), bank_of("object lists"), objects)
        level["pieces"].append({
            "room": room if owners[i] else None, "objects": lists[objects],
            "sides": read_sides(src, level, f"piece {i}", address, bank, count, i, owners, bank_of)})
    for name, kind in (("slopes", SLOPE), ("looks", PART), ("object lists", ENTRY)):
        first = min((place for place, _, of in src.used if of == kind), default=None)
        address, bank, _ = pointers[name]
        src.note(any(pointers[name]) if first is None else bank * BANK + address - BANK != first,
                 f"header: the pointer to the {name} is not {where(first) if first is not None else 0}")
    x, y, z, angle, piece = head[33:38]
    src.note(piece >= len(rows), f"start: there is no piece {piece}")
    level["start"] = {"x": x / 8, "y": y / 8, "z": z / 8, "angle": angle * 360 / 65536,
                      "piece": piece if piece < len(rows) else None}


def read_room(src, what, row, planes, bank_of):
    """A room with both of its planes, their slopes and the light that one sees."""
    floor, ceiling, floor_paint, ceiling_paint, change, flags = row
    src.note(flags >> 5, f"{what}: unknown flags")
    src.note(not -7 <= change <= 7, f"{what}: light change {change}, allowed are -7 to 7")
    src.note(flags & 24 == 24, f"{what}: its floor is both sky and water")
    room = {"light_change": change, "flags": words(flags, ROOM_FLAGS)}
    kinds = ("sky" if flags & 16 else "water" if flags & 8 else "solid", "sky" if flags & 4 else "solid")
    for i, (name, height, paint) in enumerate((("floor", floor, floor_paint),
                                               ("ceiling", ceiling, ceiling_paint))):
        flag, address, slope = flags >> i & 1, planes[i] if planes else 0, None
        src.note(paint & 8, f"{what}: bit 3 of the {name} paint is not 0")
        src.note(planes and flag != bool(address),
                 f"{what}: the {name} slopes by its flag or by its address, but not by both")
        if address and (row := src.record(bank_of("slopes"), address, "<4h", f"slope at ${address:04X}", SLOPE)):
            src.note(-32768 in row[:2], f"slope at ${address:04X}: a rise of -32,768")
            slope = {"east": row[0] / 4096, "north": row[1] / 4096, "x": row[2] / 8, "y": row[3] / 8}
        light = paint & 7
        room[name] = {"height": height / 8, "kind": kinds[i], "ramp": paint >> 4, "light": light,
                      "light_seen": 0 if kinds[i] == "sky" else min(7, max(0, light + change)),
                      "slope": slope if flag else None}
    return room


def read_changing(src, level, what, word, count, ticks):
    """A changing texture with the place of each picture."""
    back, count = bool(count >> 7), count & 127
    src.note(word & 0xFC0, f"{what}: bits 6-11 of its word are not 0")
    src.note(word < BANK, f"{what}: slot {word >> 12}, allowed are 8 to 15")
    src.note(not 1 <= count <= 64, f"{what}: {count} pictures, allowed are 1 to 64")
    slots = [(word & 63) * 8 + (word >> 12) - 8 + i for i in range(count)] if word >= BANK else []
    src.note(slots and slots[-1] >= 64 * 8, f"{what}: its pictures run past the last bank")
    return {"pictures": [texture(src, level, slot) for slot in slots if slot < 64 * 8],
            "back_and_forth": back, "ticks": ticks, "seconds": ticks / 30 if ticks else None}


def texture(src, level, slot):
    """Name the place of a texture; slot counts from bank 0. Remember it if the ROM lacks it."""
    name = where(slot * 4096)
    if (slot + 1) * 4096 > len(src.rom):
        level["textures_not_in_rom"].add(name)
    return name


def read_part(src, level, bank, address, role):
    """One part of a look, or of a flat picture. None if it is never seen. The caller adds hangs_at."""
    what = f"look part at ${bank:02X}:{address:04X} ({role})"
    if not (row := src.record(bank, address, "<HHBB", what, PART)):
        return None
    if not any(row):
        src.note(role == "flat picture", f"{what}: has no texture")
        return None
    word, scale, down, flags = row
    changing, place = None, None
    if flags & 16:
        changing = word & 63 | flags >> 5 << 6
        src.note(word >> 12, f"{what}: bits 12-15 of a changing texture are not 0")
        if not src.note(changing >= len(level["changing_textures"]),
                        f"{what}: there is no changing texture {changing}"):
            place = next(iter(level["changing_textures"][changing]["pictures"]), None)
    else:
        src.note(flags >> 5, f"{what}: bits 5-7 of the flags are not 0")
        if not src.note(word < BANK, f"{what}: slot {word >> 12}, allowed are 8 to 15"):
            place = texture(src, level, (word & 63) * 8 + (word >> 12) - 8)
    src.note(not 2048 <= scale <= 32767, f"{what}: texture scale {scale}, allowed are 2,048 to 32,767")
    hang = flags & 7
    allowed = MAY_HANG.get(role, range(6))
    src.note(hang not in allowed, f"{what}: hangs from {hang}, allowed are {allowed[0]} to {allowed[-1]}")
    return {"texture": place, "changing_texture": changing, "texels_across": word >> 6 & 63,
            "scale": scale / 16384, "texel_down": down / 4,
            "hangs_from": HANGS[hang] if hang < 7 else None,
            "flags": words(flags >> 3, ("upside down", "changing texture"))}


def read_sides(src, level, what, address, bank, count, piece, owners, bank_of):
    """The sides of a piece, with their looks. Stops at the first one that the ROM lacks."""
    sides, start = [], address
    for i in range(count):
        name = f"{what}, side {i}"
        if not (row := src.record(bank, address, "<hhH", name)):
            break
        x, y, link = row
        address += 6
        kind, target = KINDS[link >> 11 & 3], link & 2047
        side = {"x": x / 8, "y": y / 8, "moving_corner": None, "kind": kind,
                "piece": target if kind != "wall" and target < len(owners) else None,
                "flags": words(link >> 13, SIDE_FLAGS)}
        if link >> 15:
            src.note(y, f"{name}: its corner moves, but the word after its number is not 0")
            known = 0 <= x < len(level["moving_corners"])
            src.note(not known, f"{name}: there is no moving corner {x}")
            side |= level["moving_corners"][x] if known else {"x": None, "y": None}
            side["moving_corner"] = x
        if kind == "wall":
            src.note(target != 2047, f"{name}: a wall names piece {target} instead of 2,047")
        else:
            src.note(target >= len(owners), f"{name}: there is no piece {target}")
        src.note(kind == "cut" and link >> 13 & 3, f"{name}: a cut blocks")
        if kind != "cut":
            if not (row := src.record(bank, address, "<HhBB", name)):
                break
            address += 6
            look, along, across, light = row
            src.note(along == -32768, f"{name}: -32,768 for the texels along it")
            src.note(light >> 7, f"{name}: bit 7 of its light is not 0")
            src.note(kind == "wall" and light >> 3 & 7, f"{name}: a wall has a light for a part below it")
            own = owners[piece]
            other = owners[side["piece"]] if side["piece"] is not None else None
            parts = {}
            for j, role in enumerate(PARTS[kind]):
                parts[role] = part = read_part(src, level, bank_of("looks"), look + 6 * j, role)
                if part:
                    part["hangs_at"] = hang_height(part["hangs_from"], own, other)
            side |= {"look": parts, "texels_along": along / 16, "texel_across": across / 4,
                     "light": light & 7, "light_below": light >> 3 & 7, "keeps_light": bool(light & 64)}
        sides.append(side)
    src.note(len(sides) < count, f"{what}: only {len(sides)} of {count} sides at"
                                 f" ${bank:02X}:{start:04X} can be read")
    return sides


def hang_height(name, own, other):
    """The height that a part hangs from. None if there is no such room."""
    if name not in HANGS[:6]:
        return None
    which, plane = name.split()
    rooms = {"own": [own], "other": [other]}.get(which, [own, other])
    if None in rooms:
        return None
    return (max if which == "higher" else min)(room[plane]["height"] for room in rooms)


def read_object(src, level, what, row, bank_of):
    """An object, flat or facing the viewer."""
    x, y, lower, upper, wide, high, picture, light, flags = row
    flat = flags & 1
    src.note(light >> 3, f"{what}: bits 3-7 of its light are not 0")
    src.note(flags >> 5, f"{what}: unknown flags")
    src.note(flat and flags & 2, f"{what}: it is flat, but flagged as mirrored")
    src.note(not flat and flags & 4, f"{what}: it faces the viewer, but is seen from its front only")
    src.note(upper <= lower, f"{what}: its upper edge is not above its lower edge")
    thing = {"x": x / 8, "y": y / 8, "lower": lower / 8, "upper": upper / 8, "light": light & 7,
             "flags": words(flags, OBJECT_FLAGS)}
    if not flat:
        src.note(wide <= 0, f"{what}: half its width is {wide}, not above 0")
        src.note(high, f"{what}: the word after half its width is not 0")
        return thing | {"half_width": wide / 8, "picture": picture}
    thing |= {"right_x": (x + wide) / 8, "right_y": (y + high) / 8, "picture": None}
    src.note(not wide and not high, f"{what}: its ends are the same point")
    src.note(not LOW <= min(thing["right_x"], thing["right_y"]) <= max(thing["right_x"], thing["right_y"]) <= HIGH,
             f"{what}: its right end is out of range")
    bank = bank_of("looks")
    part = read_part(src, level, bank, picture, "flat picture")
    row = part and src.record(bank, picture + 6, "<hBB", f"{what}, its flat picture", "the rest of a flat picture")
    if row:
        src.note(row[0] == -32768, f"{what}: -32,768 for the texels along it")
        src.note(row[2], f"{what}: the last byte of its flat picture is not 0")
        src.note(abs(row[0]) > 32 * 16 and dense(row[0] / 16, wide / 8, high / 8),
                 f"{what}: more than 32 texels along it, and more than 2 per unit")
        thing["picture"] = part | {"hangs_at": upper / 8, "texels_along": row[0] / 16,
                                   "texel_across": row[1] / 4}
    return thing


def read_list(src, objects, bank, address):
    """The numbers in an object list, without those of objects that do not exist."""
    what, found = f"object list at ${bank:02X}:{address:04X}", []
    for i in range(objects + 1):
        row = src.record(bank, address + 2 * i, "<H", what, ENTRY)
        if row is None or row[0] == 0xFFFF:
            src.note(not i, f"{what}: it is empty")
            return found
        if not src.note(row[0] >= objects, f"{what}: there is no object {row[0]}"):
            src.note(row[0] in found, f"{what}: object {row[0]} is in it twice")
            found.append(row[0])
    src.note(True, f"{what}: it has more entries than there are objects")
    return found


def height(level, room, ceiling, x, y):
    """Height of the floor or the ceiling of a room (given by number) at a point, in units.

    The rise is rounded down to 1/2,048 unit, as in the engine.
    """
    plane = level["rooms"][room]["ceiling" if ceiling else "floor"]
    slope = plane["slope"]
    if not slope:
        return plane["height"]
    rise = (x - slope["x"]) * slope["east"] + (y - slope["y"]) * slope["north"]
    return plane["height"] + math.floor(rise * 2048) / 2048


def cross(a, b, p):
    """Above 0 if p lies left of the line from a to b, 0 if on it."""
    return (b[0] - a[0]) * (p[1] - a[1]) - (b[1] - a[1]) * (p[0] - a[0])


def edges(corners):
    """The sides of a polygon as pairs of corners."""
    return list(zip(corners, corners[1:] + corners[:1]))


def bad_shape(corners):
    """What keeps a piece from being convex and clockwise. None if nothing does."""
    if len(corners) < 3:
        return "has fewer than 3 corners"
    for i, (a, b) in enumerate(edges(corners)):
        if a == b:
            return f"side {i} has length 0"
    area = sum(a[0] * b[1] - a[1] * b[0] for a, b in edges(corners))
    if area >= 0:
        return "has its corners counterclockwise" if area else "has no area"
    if len(set(corners)) < len(corners) or any(cross(a, b, p) > 0 for a, b in edges(corners) for p in corners):
        return "is not convex"
    return None


def overlap(p, q):
    """Whether two convex clockwise polygons share more than their border."""
    return not any(all(cross(a, b, c) >= 0 for c in other)
                   for one, other in ((p, q), (q, p)) for a, b in edges(one))


def holds(corners, p, far):
    """Whether a point is in a piece, on its edge, or at most so far outside of it."""
    sides = edges(corners)
    return all(cross(a, b, p) <= 0 for a, b in sides) or any(close(p, a, b, far) for a, b in sides)


def dense(texels, dx, dy):
    """Whether so many texels are more than 2 per unit of a line."""
    return texels ** 2 > 4 * (dx * dx + dy * dy)


def close(p, a, b, far):
    """Whether a point is at most so far from the line that ends at a and b."""
    dx, dy, x, y = b[0] - a[0], b[1] - a[1], p[0] - a[0], p[1] - a[1]
    along, size = x * dx + y * dy, dx * dx + dy * dy
    if 0 < along < size:
        return cross(a, b, p) ** 2 <= far ** 2 * size
    if along > 0:
        x, y = p[0] - b[0], p[1] - b[1]
    return x * x + y * y <= far ** 2


def touches(thing, a, b):
    """Whether an object shares a point with a side, seen from above."""
    p = thing["x"], thing["y"]
    if "half_width" in thing:
        return close(p, a, b, thing["half_width"])
    q = thing["right_x"], thing["right_y"]
    return (cross(a, b, p) * cross(a, b, q) < 0 and cross(p, q, a) * cross(p, q, b) < 0
            or close(p, a, b, 0) or close(q, a, b, 0) or close(a, p, q, 0) or close(b, p, q, 0))


def check(level, textures=False):
    """List every broken rule in plain words.

    A level typed as text does not hold its textures, so the ones that lie outside of the ROM are
    reported only if asked for. They are in level["textures_not_in_rom"].
    """
    found = list(level["notes"])
    if textures:
        found += [f"texture {name} is not in the ROM" for name in sorted(level["textures_not_in_rom"])]
    if not level["start"]:
        return found
    rooms, pieces = level["rooms"], level["pieces"]
    shapes = {}
    for i, piece in enumerate(pieces):
        corners = [(side["x"], side["y"]) for side in piece["sides"]]
        if not corners or (None, None) in corners:
            continue  # noted when the level was read
        if problem := bad_shape(corners):
            found.append(f"piece {i}: {problem}")
        else:
            shapes[i] = corners
    for i, piece in enumerate(pieces):
        found += check_sides(pieces, i)
        room = piece["room"]
        for plane in ("floor", "ceiling"):
            if room is not None and (slope := rooms[room][plane]["slope"]):
                if any(max(abs(x - slope["x"]), abs(y - slope["y"])) > REACH for x, y in shapes.get(i, ())):
                    found.append(f"piece {i}: the point of the slope of its {plane} is more than {REACH:,} units"
                                 " from one of its corners")
                heights = [height(level, room, plane == "ceiling", x, y) for x, y in shapes.get(i, ())]
                if heights and not LOW <= min(heights) <= max(heights) <= HIGH:
                    found.append(f"piece {i}: the {plane} is out of range at one of its corners")
    found += check_overlap(pieces, shapes)
    found += check_start(level, shapes)
    return found + check_objects(level, shapes)


def check_sides(pieces, number):
    """Partners, corners and texels of the sides of one piece."""
    def corner(side):
        return (side["x"], side["y"]) if side["moving_corner"] is None else side["moving_corner"]

    def partners(name):
        return [other for other, other_end in edges(pieces[side["piece"]]["sides"])
                if name(other) == name(end) and name(other_end) == name(side)]

    found, piece = [], pieces[number]
    for i, (side, end) in enumerate(edges(piece["sides"])):
        what = f"piece {number}, side {i}"
        if side["kind"] != "cut" and None not in (side["x"], end["x"]):
            if dense(side["texels_along"], end["x"] - side["x"], end["y"] - side["y"]):
                found.append(f"{what}: more than 2 texels per unit along it")
        if side["piece"] is None:
            continue
        to = f"piece {side['piece']}"
        if side["kind"] == "cut" and piece["room"] != pieces[side["piece"]]["room"]:
            found.append(f"{what}: a cut leads into another room, in {to}")
        matching = partners(corner)
        if len(matching) != 1:
            if not matching and side["x"] is not None and len(partners(lambda s: (s["x"], s["y"]))) == 1:
                found.append(f"{what}: its partner in {to} does not name the same moving corners")
            else:
                found.append(f"{what}: has {len(matching)} partners in {to} instead of 1")
            continue
        other = matching[0]
        if other["kind"] == "wall" and side["kind"] != "cut":
            continue  # seen through from this side only
        if (other["kind"] == "cut") != (side["kind"] == "cut"):
            found.append(f"{what}: is of kind {side['kind']}, its partner in {to} of kind {other['kind']}")
        elif other["piece"] != number:
            found.append(f"{what}: its partner in {to} does not link back")
    return found


def check_overlap(pieces, shapes):
    """Pairs of pieces of one room that lie on each other."""
    found, groups = [], {}
    for i, corners in shapes.items():
        xs, ys = zip(*corners)
        groups.setdefault(pieces[i]["room"], []).append((min(xs), max(xs), min(ys), max(ys), i))
    groups.pop(None, None)
    for room, boxes in groups.items():
        boxes.sort()
        for k, (_, right, bottom, top, i) in enumerate(boxes):
            for left, _, bottom2, top2, j in boxes[k + 1:]:
                if left >= right:
                    break
                if bottom < top2 and bottom2 < top and overlap(shapes[i], shapes[j]):
                    found.append(f"room {room}: pieces {min(i, j)} and {max(i, j)} overlap")
    return found


def check_start(level, shapes):
    """The start lies in its piece or on its edge, above the floor and below the ceiling."""
    start, found = level["start"], []
    number = start["piece"]
    if number in shapes:
        if any(cross(a, b, (start["x"], start["y"])) > 0 for a, b in edges(shapes[number])):
            found.append(f"start: is not inside piece {number}")
    if number is not None and (room := level["pieces"][number]["room"]) is not None:
        floor, ceiling = (height(level, room, c, start["x"], start["y"]) for c in (False, True))
        if not floor < start["z"] < ceiling:
            found.append(f"start: height {start['z']} is not between floor {floor} and ceiling {ceiling}")
    return found


def check_objects(level, shapes):
    """An object is in the list of the piece in which its middle lies, and of the ones that are reached
    from there through cuts and openings that it touches. It is in no other list."""
    found, pieces, lists = [], level["pieces"], [set() for _ in level["objects"]]
    for i, piece in enumerate(pieces):
        for number in piece["objects"]:
            lists[number].add(i)
    for number, (thing, listed) in enumerate(zip(level["objects"], lists)):
        x, y = (thing[k] / 2 + thing.get("right_" + k, thing[k]) / 2 for k in "xy")
        reached = {i for i in listed if i in shapes and holds(shapes[i], (x, y), BEHIND)}
        if not reached:
            found.append(f"object {number}: is not in the list of a piece that holds its middle")
            continue
        wait = list(reached)
        while wait:
            i = wait.pop()
            for side, (a, b) in zip(pieces[i]["sides"], edges(shapes[i])):
                if side["piece"] in shapes and side["piece"] not in reached and touches(thing, a, b):
                    reached.add(side["piece"])
                    wait.append(side["piece"])
        found += [f"object {number}: touches piece {i}, but is not in its list" for i in sorted(reached - listed)]
        found += [f"object {number}: is in the list of piece {i}, but not in it" for i in sorted(listed - reached)]
    return found


def main(arguments):
    """Print a level as JSON and its problems. The result is the exit status."""
    if len(arguments) != 1:
        print("usage: level.py file.txt", file=sys.stderr)
        return 2
    try:
        with open(arguments[0], encoding="utf-8", errors="replace") as file:
            rom, place, named = text_to_rom(file.read())
    except OSError as error:
        print(error, file=sys.stderr)
        return 2
    except ValueError as error:
        print(error, file=sys.stderr)
        return 1
    level = read(rom, *place, named)
    problems = check(level)
    del level["notes"]
    print(json.dumps(level, indent=2, default=sorted))
    for problem in problems:
        print(problem, file=sys.stderr)
    return 1 if problems else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
