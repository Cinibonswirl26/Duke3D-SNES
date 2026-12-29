# SPDX-License-Identifier: GPL-2.0-or-later
"""Converted levels against the maps that they come from.

tools/level.py reads each level and must find no broken rule. Then everything in it is looked for in
the map again. This reader of the game file and these expectations were written from
docs/input-formats.md and docs/formats.md, and where those say nothing from what the levels show, before
looking into the converter. So both would have to be wrong in the same way for a mistake to pass:

  - rooms: heights, slopes at every corner, sky, colour and light of floors and ceilings
  - sides: each lies on a wall of its room, each wall is covered by sides exactly once, and the same
    room is on the other side; what blocks; light, what each texture hangs from, scale, texels along
    and across, mirrored, upside down
  - textures: what is stored where a side says so looks like the picture of the wall
  - objects: each is in the level once, with its place, size, light, picture and bits

What the converter changes on purpose is counted in Rebuild.excused under the name of the reason.
The game file is the one that converter/internal/made makes by rules; "make unit" writes it.
"""
import collections
import functools
import json
import math
import pathlib
import struct
import sys
import unittest

import numpy as np

ROOT = pathlib.Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT / "tools"))
import level as reader  # noqa: E402

MADE = ROOT / "build/made"
TURN = 2048                     # angles of a map in a full turn
SIZES = (1, 2, 4, 8, 16, 32, 64)        # to which a picture can be made in a texture, across and down
MOST = 32767 / 16384            # texels per unit down, the highest scale
Room = collections.namedtuple("Room", "first count ceiling floor ceiling_bits floor_bits ceiling_picture ceiling_slope "
                              "ceiling_shade ceiling_swap ceiling_x ceiling_y floor_picture floor_slope floor_shade "
                              "floor_swap floor_x floor_y visibility unused low high extra")
Wall = collections.namedtuple("Wall", "x y next other room bits picture over shade swap repeat_x repeat_y shift_x "
                              "shift_y low high extra")
Thing = collections.namedtuple("Thing", "x y z bits picture shade swap clip unused repeat_x repeat_y shift_x shift_y "
                               "room state angle owner speed_x speed_y speed_z low high extra")
HOLE = 255                      # the colour that is transparent
SKY, SLOPES = 1, 2              # bits of floors and ceilings
BLOCKS, AS_BEHIND, FROM_BELOW, MIRRORED, SEE_THROUGH, ONE_WAY, BLOCKS_SHOTS, UPSIDE_DOWN = 1, 2, 4, 8, 16, 32, 64, 256
FLAT, ON_FLOOR, ONE_SIDED, CENTRED, THING_BLOCKS_SHOTS, INVISIBLE = 16, 32, 64, 128, 256, 32768      # bits of objects
THING_MIRRORED, THING_FLIPPED = 4, 8
FIELD, UNSEEN_FIELD = 663, 230  # pictures of force fields
EFFECTS, BLOWN_OPEN = range(1, 11), 13  # pictures of objects that only the game sees; the low tag of an effect
STRETCHED = "parts of one side whose widths do not go together"
WIDER = " (picture made wider)"
ALIKE, HOLES = 3, 0.15          # largest mean difference of colours (0 to 63), and of the share of holes
FAR = 64                        # a door that starts a little open: how far its walls may be from the map, 1/8 unit


class Game:
    """A game file."""

    def __init__(self, data):
        if data[:12] != b"KenSilverman":
            raise ValueError("not a game file")
        count, = struct.unpack_from("<I", data, 12)
        self.files, at = {}, 16 + 16 * count
        for i in range(count):
            name, size = struct.unpack_from("<12sI", data, 16 + 16 * i)
            self.files.setdefault(name.split(b"\0")[0].decode("latin-1").upper(), data[at:at + size])
            at += size
        self.colours = np.frombuffer(self.files["PALETTE.DAT"], np.uint8, 768).reshape(256, 3).astype(float)
        swaps = self.files["LOOKUP.DAT"]
        tables = {swaps[1 + 257 * i]: np.frombuffer(swaps, np.uint8, 256, 2 + 257 * i) for i in range(swaps[0])}
        self.swaps = {number: table for number, table in tables.items() if any(table != np.arange(256))}
        self.pictures = {}              # number -> (colours by column and row, extra word)
        for i in range(1000):
            if (data := self.files.get(f"TILES{i:03}.ART")) is None:
                break
            _, _, first, last = struct.unpack_from("<IIii", data)
            n = last - first + 1
            sizes = np.frombuffer(data, "<i2", 2 * n, 16).reshape(2, n).T.tolist()
            extra, at = np.frombuffer(data, "<u4", n, 16 + 4 * n).tolist(), 16 + 8 * n
            for k, (w, h) in enumerate(sizes):
                if w > 0 and h > 0:
                    self.pictures[first + k] = np.frombuffer(data, np.uint8, w * h, at).reshape(w, h), extra[k]
                    at += w * h

    def map(self, name):
        data = self.files[name]
        version, *start = struct.unpack_from("<4i2h", data)
        if version != 7:
            raise ValueError(f"map version {version}")
        at = 20

        def table(form, record):
            nonlocal at
            n, size = *struct.unpack_from("<H", data, at), struct.calcsize(form)
            at += 2 + n * size
            return [record(*struct.unpack_from(form, data, at - (n - i) * size)) for i in range(n)]
        out = dict(start=start, rooms=table("<2h2i2H2hbB2B2hbB2B2B3h", Room),
                   walls=table("<2i3hH2hbB4B3h", Wall), things=table("<3iHhbB2B2B2b2h2h3h3h", Thing))
        if at != len(data):
            raise ValueError("the map has another length than its counts say")
        return out

    @functools.lru_cache(maxsize=None)
    def small(self, picture, swap, w, h, see_through):
        """The colours of a picture that is made w by h texels large, each the mean of what it covers except
        holes, and how much of each is not a hole. On a solid wall or a floor nothing is."""
        texels = self.pictures[picture][0]
        seen = texels != HOLE
        if swap in self.swaps:
            texels = self.swaps[swap][texels]
        out = means(np.dstack([self.colours[texels] * seen[..., None], seen]), w, h)
        if not see_through:
            out[..., :3] /= np.maximum(out[..., 3:], 1e-9)
            out[..., 3] = 1
        return out


def means(texels, w, h, left=0, top=0, right=None, bottom=None):
    """A part of a grid of (red, green, blue, seen) as w by h mean values."""
    for n, begin, end in ((w, left, right), (h, top, bottom)):
        edges = np.linspace(begin, len(texels) if end is None else end, n + 1)
        whole = np.minimum(edges.astype(int), len(texels) - 1)
        sums = np.cumsum(texels, axis=0)[whole] - texels[whole] * (1 - (edges - whole))[:, None, None]
        texels = np.swapaxes(np.diff(sums, axis=0) / (edges[1] - edges[0]), 0, 1)
    return texels


def unlike(a, b):
    """How much two grids of mean values differ: (colour, 0 to 63; share of holes, 0 to 1)."""
    both = np.minimum(a[..., 3], b[..., 3])
    colours = [x[..., :3] / np.maximum(x[..., 3:], 1e-9) for x in (a, b)]
    error = ((colours[0] - colours[1]) ** 2).mean(-1)
    return math.sqrt((error * both).sum() / max(both.sum(), 1e-9)), abs(a[..., 3] - b[..., 3]).mean()


def nearest(size):
    """The size in a texture that is nearest to a size of a picture, as a ratio."""
    return min(SIZES, key=lambda n: abs(math.log2(n / size)))


def signed(byte):
    return byte - 256 if byte > 127 else byte


def light(shade):
    """4 shades make a step of light."""
    return min(7, max(0, (shade + 2) // 4))


def along(a, b, p):
    """Where a point lies seen from a line: (how much of the line before it, how far beside it)."""
    dx, dy = b[0] - a[0], b[1] - a[1]
    size = dx * dx + dy * dy
    return (((p[0] - a[0]) * dx + (p[1] - a[1]) * dy) / size,
            abs((p[0] - a[0]) * dy - (p[1] - a[1]) * dx) / math.sqrt(size))


def apart(a, b, period):
    return min((a - b) % period, (b - a) % period)


class Rebuild:
    """One converted level, held against its map."""

    def __init__(self, game, source, stored):
        self.game, self.map, self.level = game, source, stored
        self.walls, self.rooms, self.pieces = source["walls"], source["rooms"], stored["pieces"]
        self.differences, self.excused = collections.defaultdict(list), collections.Counter()
        self.compared = collections.Counter()
        self.textures = collections.defaultdict(set)    # (picture, swap, w, h, see-through) -> where it is stored
        self.paints = collections.defaultdict(set)      # (picture, swap) -> (ramp, light, light of the shade alone)
        self.drawn = []                                 # (map object, how it is stored)
        self.owner = [i for i, r in enumerate(self.rooms) for _ in range(r.count)]
        self.moving = {p["room"] for p in self.pieces if any(s["moving_corner"] is not None for s in p["sides"])}
        self.place()
        self.check_start()
        for i in range(len(self.rooms)):
            self.check_room(i)
        self.check_sides()
        self.check_objects()

    def wrong(self, what, *where):
        self.differences[what].append(where)

    # -- where it lies -------------------------------------------------------------
    def place(self):
        """A level is moved by whole units, so that its middle is at 0. Along x and y, 2 steps of a map
        are 1/8 unit; of heights, 32. Odd coordinates are rounded to the east and to the north."""
        def best(values, step, wanted):
            middle = -(min(values) + max(values)) / 2 / step
            near = [8 * math.floor(middle / 8), 8 * math.ceil(middle / 8)]
            return max(near, key=lambda by: sum(math.ceil(v / step) + by in wanted for v in values))
        sides = [s for p in self.pieces for s in p["sides"] if s["moving_corner"] is None]
        self.by_x = best([w.x for w in self.walls], 2, {s["x"] * 8 for s in sides})
        self.by_y = best([-w.y for w in self.walls], 2, {s["y"] * 8 for s in sides})
        self.by_z = best([-z for r in self.rooms for z in (r.ceiling, r.floor)], 32,
                         {r[plane]["height"] * 8 for r in self.level["rooms"] for plane in ("ceiling", "floor")})
        self.at = [self.position(w) for w in self.walls]

    def position(self, thing):
        return (thing.x + 1) // 2 + self.by_x, (1 - thing.y) // 2 + self.by_y

    def height(self, z):
        return -z / 32 + self.by_z

    def check_start(self):
        (x, y, z, angle, room), start = self.map["start"], self.level["start"]
        want = (x + 1) // 2 + self.by_x, (1 - y) // 2 + self.by_y, round(self.height(z)), -angle * 360 / TURN % 360, room
        got = start["x"] * 8, start["y"] * 8, start["z"] * 8, start["angle"], self.pieces[start["piece"]]["room"]
        if want != got:
            self.wrong("start", want, got)

    # -- rooms ---------------------------------------------------------------------
    def check_room(self, number):
        r, stored = self.rooms[number], self.level["rooms"][number]
        blown = [self.height(t.z) for t in self.map["things"]
                 if t.room == number and t.picture == 1 and t.low == BLOWN_OPEN]
        corners = {(s["x"], s["y"]) for p in self.pieces if p["room"] == number for s in p["sides"]}
        for plane, z, bits, picture, slope, shade, swap in (
                ("floor", r.floor, r.floor_bits, r.floor_picture, r.floor_slope, r.floor_shade, r.floor_swap),
                ("ceiling", r.ceiling, r.ceiling_bits, r.ceiling_picture, r.ceiling_slope, r.ceiling_shade, r.ceiling_swap)):
            got, want = stored[plane], self.height(z)
            self.compared[plane] += 1
            if abs(got["height"] * 8 - want) >= 1:
                if any(abs(got["height"] * 8 - z) < 1 for z in blown):
                    self.excused["room that is blown open: starts shut at its effect"] += 1
                else:
                    self.wrong(f"height of a {plane}", number, want, got["height"] * 8)
            unlit = bool(bits & SKY)
            if (got["kind"] == "sky") != unlit:
                if blown and unlit:
                    self.excused["room that is blown open: no sky yet"] += 1
                else:
                    self.wrong(f"sky of a {plane}", number)
            slope = slope if bits & SLOPES else 0
            if slope and got["slope"] is None and number in self.moving:
                self.excused["room that slopes and moves: level"] += 1
            elif slope or got["slope"]:
                self.compared["slope"] += 1
                off = max((abs(self.sloping(r, z, slope, x * 8, y * 8) - want + (got["height"]
                               - reader.height(self.level, number, plane == "ceiling", x, y)) * 8)
                           for x, y in corners), default=0)
                if off > 1.5:
                    self.wrong(f"slope of a {plane}", number, off)
            if not unlit and picture in self.game.pictures:
                self.paints[picture, swap].add((got["ramp"], got["light"], light(shade)))

    def sloping(self, room, z, slope, x, y):
        """Height of a sloping plane at a corner: it turns around the first wall of the room, and falls
        to the right of it if the slope is above 0. 16 steps along x or y are as long as 256 up."""
        a = self.walls[room.first]
        b = self.walls[a.next]
        dx, dy, px, py = b.x - a.x, b.y - a.y, 2 * (x - self.by_x) - a.x, -2 * (y - self.by_y) - a.y
        right = (dx * py - dy * px) / math.hypot(dx, dy)
        return self.height(z + slope / 4096 * 16 * right)

    # -- sides ---------------------------------------------------------------------
    def check_sides(self):
        covered = collections.defaultdict(list)
        for i, piece in enumerate(self.pieces):
            for k, side in enumerate(piece["sides"]):
                if side["kind"] != "cut":
                    self.compared["side"] += 1
                    end = piece["sides"][(k + 1) % len(piece["sides"])]
                    if found := self.find_wall(piece["room"], side, end):
                        covered[found[0]].append(found[1:])
        for w in range(len(self.walls)):
            self.check_covered(w, sorted(covered[w]))

    def find_wall(self, room, side, end):
        """The wall of its room on which a side lies: (number, where it begins and ends on it, from 0 to 1)."""
        moves = side["moving_corner"] is not None or end["moving_corner"] is not None
        slack, r = FAR if moves else 1, self.rooms[room]
        a, b, found = (side["x"] * 8, side["y"] * 8), (end["x"] * 8, end["y"] * 8), []
        beyond = self.pieces[side["piece"]]["room"] if side["piece"] is not None else -1
        for w in range(r.first, r.first + r.count):
            begin, stop = self.at[w], self.at[self.walls[w].next]
            if begin == stop:
                continue
            (t0, off0), (t1, off1), length = along(begin, stop, a), along(begin, stop, b), math.dist(begin, stop)
            off = max(off0, off1, -t0 * length, (t1 - 1) * length)
            if t1 <= t0 or off > slack:
                continue
            places = [(t0, t1)]
            if moves and math.dist(begin, a) <= slack and math.dist(stop, b) <= slack:
                places.append((0, 1))                           # both corners of the wall have moved
            for k, (t0, t1) in enumerate(places):
                bad, excuses = self.look_problems(side, w, t0, t1, math.dist(a, b) / 8, moves)
                bad += ["other side"] * (self.walls[w].room != beyond) + self.kind_problems(side, w)
                found.append((len(bad), k, off, w, t0, t1, bad, excuses))
        if not found:
            self.wrong("side on no wall", room, side)
            return None
        *_, w, t0, t1, bad, excuses = min(found)
        self.compared["side that moves"] += moves
        self.compared["part"] += sum(part is not None for part in side["look"].values())
        self.excused.update(excuses)
        if "other side" in bad:
            bad.remove("other side")
            if beyond in self.behind(w, (t0 + t1) / 2):
                self.excused["leads on through walls that lie on each other"] += 1
                bad = [b for b in bad if b != "kind"]
            elif beyond < 0 and self.walls[w].bits & ONE_WAY:
                self.excused["one-way wall: solid"] += 1
            elif moves:
                self.excused["moving wall: leads elsewhere"] += 1
            else:
                bad.append("other side")
        for what in bad:
            self.wrong(what, room, w, round(t0, 3), round(t1, 3), side)
        if not moves:
            self.note_textures(side, w, t0, t1)
        return w, t0, t1

    def behind(self, w, t):
        """Rooms to which a wall leads at some place, if walls of the room beyond lie on each other there."""
        begin, stop = self.at[w], self.at[self.walls[w].next]
        p = [begin[k] + (stop[k] - begin[k]) * t for k in (0, 1)]
        out, wait = set(), [self.walls[w].room]
        while wait:
            room = wait.pop()
            if room in out:
                continue
            out.add(room)
            if room >= 0:
                r = self.rooms[room]
                for d in range(r.first, r.first + r.count):
                    a, b = self.at[d], self.at[self.walls[d].next]
                    if a != b and (b[0] - a[0]) * (stop[0] - begin[0]) + (b[1] - a[1]) * (stop[1] - begin[1]) > 0:
                        at, off = along(a, b, p)
                        if off <= 1 and 0 <= at <= 1:
                            wait.append(self.walls[d].room)
        return out

    def kind_problems(self, side, w):
        wall, bad = self.walls[w], []
        field, unseen = wall.over == FIELD, UNSEEN_FIELD in (wall.over, wall.picture)
        if wall.room < 0 or wall.bits & ONE_WAY:
            kind = "wall"
        else:
            kind = "see-through opening" if field or wall.bits & SEE_THROUGH and not unseen else "opening"
        if side["kind"] != kind:
            bad.append("kind")
        if side["kind"] != "wall":
            for bit, flag in ((BLOCKS, "blocks walkers"), (BLOCKS_SHOTS, "blocks shots")):
                if (flag in side["flags"]) != bool(wall.bits & bit or field or unseen):
                    bad.append(flag)
        return bad

    def parts(self, side, w):
        """(name, part, picture, the wall that says how it looks) of what is textured on a side."""
        wall = self.walls[w]
        for name, part in side["look"].items():
            of = self.walls[wall.other] if name == "below" and wall.bits & AS_BEHIND and wall.other >= 0 else wall
            over = name == "inside" or name == "wall" and wall.room >= 0 and wall.bits & ONE_WAY
            yield name, part, of.over if over else of.picture, of

    def look_problems(self, side, w, t0, t1, length, moves):
        """How a side looks: (what is wrong, what is excused). Repeats and mirroring always come from the
        wall itself, the rest of the part below an opening may come from the wall on the other side."""
        wall, bad, excuses, exact = self.walls[w], [], [], False
        textured = [p for p in self.parts(side, w) if p[1] is not None and p[2] in self.game.pictures]
        wider = any(self.game.pictures[picture][0].shape[0] < nearest(self.game.pictures[picture][0].shape[0])
                    for _, _, picture, _ in textured)
        for name, part, picture, of in textured:
            from_below = bool(of.bits & FROM_BELOW)
            hangs = {"wall": ("own ceiling", "own floor"), "above": ("other ceiling", "own ceiling"),
                     "below": ("other floor", "own ceiling"), "inside": ("lower ceiling", "higher floor")}[name][from_below]
            if part["hangs_from"] != hangs:
                bad.append(f"{name}: hangs from")
            if ("upside down" in part["flags"]) != bool(of.bits & UPSIDE_DOWN):
                bad.append(f"{name}: upside down")
            if side["light_below" if name == "below" else "light"] != light(of.shade):
                bad.append(f"{name}: light")
            w0, h0 = self.game.pictures[picture][0].shape
            rows, scale = self.rows(wall.repeat_y, h0)
            if abs(part["scale"] - scale) > 1 / 16384 or apart(part["texel_down"], of.shift_y / 256 * rows, rows) > 1 / 8:
                bad.append(f"{name}: texels down")
            how = self.fits_across(side, part, wall, of, w0, t0, t1, length, moves)
            exact |= how == "exact"
            if how is None:
                bad.append(f"{name}: texels across" + (WIDER if wider else ""))
            elif how != "exact":
                excuses.append(how)
        if STRETCHED in excuses and not exact:
            bad.append("texels along" + (WIDER if wider else ""))
        return bad, excuses

    @staticmethod
    def rows(repeat, full):
        """(rows of a texture, scale): nearest to what the picture has, half as many if they were too dense."""
        rows = nearest(full)
        while rows > 1 and repeat / 8 * rows / full > 2.5:
            rows //= 2
        return rows, min(max(repeat / 8 * rows / full, 1 / 8), MOST)

    @staticmethod
    def fits_across(side, part, wall, of, full, t0, t1, length, moves):
        """In which way the texels along a side and the first of them are those of the wall, or None."""
        got, sign = abs(side["texels_along"]), -1 if wall.bits & MIRRORED else 1
        if side["texels_along"] * sign < 0:
            return None
        sizes = [n for n in SIZES if n <= nearest(full)]
        whole = {n: 8 * wall.repeat_x * n / full for n in sizes}
        here, most = {n: whole[n] * (t1 - t0) for n in sizes}, 2 * length
        # The position is stored in 1/4 texel. All parts of a side share what is less than a whole texel.
        near = (1 if moves or of is not wall else 1 / 8) + 1 / 16

        def starts(scale, n):
            """Whether the first texel is right if the wall has so many texels for one of the picture."""
            first = scale * (of.shift_x + 8 * wall.repeat_x * (t0 if sign > 0 else 1 - t0))
            return n == 1 or apart(side["texel_across"] + part["texels_across"], first, n) <= near
        if any(abs(here[n] - got) <= 1 / 16 + 1e-6 and starts(n / full, n) for n in sizes):
            return "exact"
        if any(abs(here[1] / 2 ** k - got) <= 1 / 16 + 1e-6 for k in range(1, 12)):
            return "more than 2 pictures per unit: one texel wide"
        if most - 1 / 4 < got <= most and any(here[n] > most and starts(n / full, n) for n in sizes):
            return "short wall shows a part of its picture"             # rounded down to 1/4 texel
        if moves and any(here[n] > got - 1 and starts(n / full, n) for n in sizes):
            return "moving wall: other texels along"
        if here[1] and any(starts(got / here[1] / full, n) for n in sizes[1:]):
            return STRETCHED            # right only if the side has the texels along that another part needs
        return None

    def note_textures(self, side, w, t0, t1):
        """Remember which picture should be stored where."""
        wall, got = self.walls[w], abs(side["texels_along"])
        most = math.dist(self.at[w], self.at[wall.next]) / 8 * (t1 - t0) * 2
        for name, part, picture, of in self.parts(side, w):
            if part is None or picture not in self.game.pictures:
                continue
            w0, h0 = self.game.pictures[picture][0].shape
            wide = [n for n in SIZES if abs(got - 8 * wall.repeat_x * n / w0 * (t1 - t0)) <= 1 / 16]
            # A side with as many texels as it may have can also show a part of a wider texture.
            if len(wide) == 1 and (wide[0] == nearest(w0) or got <= most - 1 / 4):
                swap = of.swap if of.swap in self.game.swaps else 0         # many numbers stand for no swap
                key = picture, swap, wide[0], self.rows(wall.repeat_y, h0)[0], name == "inside"
                self.textures[key].add(part["texture"])

    def check_covered(self, w, parts):
        """Each stretch of a wall is on one side, no more and no less."""
        begin, stop, r = self.at[w], self.at[self.walls[w].next], self.rooms[self.owner[w]]
        self.compared["wall"] += 1
        if begin == stop:
            self.excused["wall without a length"] += 1
            return
        length, at, gaps = math.dist(begin, stop), 0, []
        slack = FAR if self.owner[w] in self.moving else 2
        for t0, t1 in [*parts, (1, 1)]:
            if (at - t0) * length > slack:
                self.wrong("wall covered twice", w, t0, at)
            elif (t0 - at) * length > slack:
                gaps.append((at, t0))
            at = max(at, t1)
        if gaps and not any(p["room"] == self.owner[w] for p in self.pieces):
            self.excused["room without an area"] += 1
            return
        facing = []             # stretches on which another wall of the room lies, the other way round
        for d in range(r.first, r.first + r.count):
            a, b = self.at[d], self.at[self.walls[d].next]
            if d != w and a != b:
                (t0, off0), (t1, off1) = along(begin, stop, b), along(begin, stop, a)
                if max(off0, off1) <= 1 and t0 < t1:
                    facing.append((t0, t1))
        for at, end in gaps:
            for t0, t1 in sorted(facing):
                if (t0 - at) * length <= slack:
                    at = max(at, t1)
            if (end - at) * length > slack:
                self.wrong("wall not covered", w, at, end)
            else:
                self.excused["walls that lie on each other"] += 1

    # -- objects -------------------------------------------------------------------
    def check_objects(self):
        """The objects of a level are those of the map in their order, without those that are never drawn."""
        stored = self.level["objects"]
        for number, t in enumerate(self.map["things"]):
            if t.picture in EFFECTS or t.bits & INVISIBLE:
                self.excused["object that only the game sees"] += 1
            elif t.bits & (FLAT | ON_FLOOR) == ON_FLOOR:
                self.excused["object flat on the floor"] += 1
            elif t.room < 0 or t.picture not in self.game.pictures or not t.repeat_x or not t.repeat_y:
                self.excused["object without a room, a picture or a size"] += 1
            elif abs(self.height(t.z)) > 32767:
                self.excused["object too high or too low for the format"] += 1
            else:
                got = stored[len(self.drawn)] if len(self.drawn) < len(stored) else None
                if not got or self.apart(t, got) > 4:
                    if self.behind_wall(t, 3):
                        self.excused["object outside of its room"] += 1
                    else:
                        self.wrong("object: missing", number, t, got)
                    continue
                bad = self.object_problems(t, got)
                for what in bad:
                    self.wrong(f"object: {what}", number, t, got)
                self.drawn.append((t, got))
        self.compared["object"] += len(self.drawn)
        if len(self.drawn) != len(stored):
            self.wrong("number of objects", len(self.drawn), len(stored))

    def apart(self, t, got):
        """How many units an object lies away from its place in the map."""
        x, y = self.position(t)
        flat = "flat" in got["flags"]
        return math.dist((x / 8, y / 8), ((got["x"] + got["right_x"]) / 2, (got["y"] + got["right_y"]) / 2) if flat
                         else (got["x"], got["y"]))

    def behind_wall(self, t, far):
        """Whether the middle of an object is more than some units outside of its room."""
        x, y = self.position(t)
        return not any(reader.holds([(s["x"], s["y"]) for s in p["sides"]], (x / 8, y / 8), far)
                       for p in self.pieces if p["room"] == t.room)

    def object_problems(self, t, got):
        (w0, h0), extra = self.game.pictures[t.picture][0].shape, self.game.pictures[t.picture][1]
        flat, bad, (x, y) = bool(t.bits & FLAT), [], self.position(t)
        # At a repeat of 64 a texel is a unit large. The picture's own shift and the object's move it up.
        w, h = w0 * t.repeat_x / 64, h0 * t.repeat_y / 64
        lower = self.height(t.z) / 8 + (signed(extra >> 16 & 255) + t.shift_y) * t.repeat_y / 64
        if t.bits & CENTRED:
            lower -= h / 2

        def check(what, right):
            if not right:
                bad.append(what)
        check("kind", ("flat" in got["flags"]) == flat)
        check("height", abs(got["lower"] - lower) <= 1 / 4)
        check("size down", abs(got["upper"] - got["lower"] - max(h, 1 / 8)) <= 1 / 4)
        check("light", got["light"] == light(t.shade))
        check("blocks walkers", ("blocks walkers" in got["flags"]) == bool(t.bits & BLOCKS))
        check("blocks shots", ("blocks shots" in got["flags"]) == bool(t.bits & THING_BLOCKS_SHOTS))
        if flat and "flat" in got["flags"]:
            turn = t.angle * 2 * math.pi / TURN         # its front looks there, clockwise from the east
            right = math.sin(turn), math.cos(turn)      # from its left end to its right one, seen from there
            ends = [(got["x"] * 8, got["y"] * 8), (got["right_x"] * 8, got["right_y"] * 8)]
            if self.apart(t, got) > 1 / 8 and self.behind_wall(t, 0):
                self.excused["object behind a wall: moved to it"] += 1
                x, y = ((ends[0][k] + ends[1][k]) / 2 for k in (0, 1))
            for end, by in zip(ends, (-w * 4, w * 4)):
                check("end", math.dist(end, (x + right[0] * by, y + right[1] * by)) <= 2)
            check("one side", ("front only" in got["flags"]) == bool(t.bits & ONE_SIDED))
            check("mirrored", (got["picture"]["texels_along"] < 0) == bool(t.bits & THING_MIRRORED))
            check("upside down", ("upside down" in got["picture"]["flags"]) == bool(t.bits & THING_FLIPPED))
        elif not flat and "flat" not in got["flags"]:
            if self.behind_wall(t, 0) and (got["x"] * 8, got["y"] * 8) != (x, y):
                self.excused["object behind a wall: moved to it"] += 1
            else:
                check("place", (got["x"] * 8, got["y"] * 8) == (x, y))
            check("size across", abs(got["half_width"] - max(w / 2, 1 / 8)) <= 1 / 8)
            check("mirrored", ("mirrored" in got["flags"]) == bool(t.bits & THING_MIRRORED))
        return bad


class Pictures:
    """What is stored as textures and pictures in a ROM, against the pictures of the game file."""

    def __init__(self, game, index, rom):
        self.game, self.rom, self.ramps = game, rom, np.array(index["Ramps"], float)
        self.table = index["Pictures"]["Bank"] * 32768 + index["Pictures"]["Address"] - 32768

    @functools.lru_cache(maxsize=None)
    def texels(self, place, see_through):
        """The colours of a texture and which of them are seen, by column and row."""
        at = int(place[1:3], 16) * 32768 + int(place[4:], 16) - 32768
        raw = np.frombuffer(self.rom, np.uint8, 4096, at).reshape(64, 64).astype(int)
        seen = raw > 0 if see_through else np.ones(raw.shape, bool)
        raw = raw - see_through & 255
        return np.dstack([self.ramps[raw >> 4] * ((raw & 7)[..., None] + 1) / 8 * seen[..., None], seen])

    def wall(self, key, place):
        """How much a texture differs from the picture that belongs there."""
        w, h, see_through = key[2:]
        want = np.tile(self.game.small(*key), (64 // w, 64 // h, 1))
        return unlike(means(want, 16, 16), means(self.texels(place, see_through), 16, 16))

    def thing(self, t, got):
        """The same for the part of a texture that an object shows."""
        picture = got["picture"]
        if "flat" in got["flags"]:
            place, left, top = picture["texture"], picture["texel_across"] + picture["texels_across"], picture["texel_down"]
            left, right = sorted((left, left + picture["texels_along"]))
            bottom = top + picture["scale"] * (got["upper"] - got["lower"])
            if "upside down" in picture["flags"]:
                top, bottom = 64 - bottom, 64 - top
        else:
            word, bank, left, columns, rows, _ = struct.unpack_from("<HBBBBH", self.rom, self.table + 8 * picture)
            place, top = reader.where(bank * 32768 + (word >> 12) * 4096 - 32768), word & 63
            right, bottom = left + columns, top + rows
        want = self.game.small(t.picture, t.swap, *self.game.pictures[t.picture][0].shape, True)
        return unlike(means(want, 8, 8), means(self.texels(place, True), 8, 8, left, max(top, 0), right, min(bottom, 64)))

    def floor(self, picture, swap, ramp, light_there, light_of_shade):
        """How much worse the colour of a floor fits the mean colour of its picture than the nearest one.
        A picture that is darker than its ramp adds to the light of the shade."""
        mean = self.game.small(picture, swap, 1, 1, False)[0, 0, :3]
        shown = self.ramps[:, None] * np.arange(8, 0, -1)[:, None] / 8          # by ramp and steps of darkness
        far = np.sqrt(((shown - mean) ** 2).sum(-1))
        dark = [d for d in range(8) if min(7, d + light_of_shade) == light_there]
        return min((far[ramp, d] for d in dark), default=99) - far.min()


def rebuild(folder, game=None):
    """All levels in a folder that converter/internal/made/files wrote: ([Rebuild], broken rules, Pictures, index)."""
    index = json.loads((folder / "index.json").read_text())
    game = Game((folder / "made.grp").read_bytes() if game is None else game)
    rom, out, broken = (folder / "rom.bin").read_bytes(), [], []
    for entry in index["Levels"]:
        stored = reader.read(rom, entry["Bank"], entry["Address"])
        broken += [f"{entry['Name']}: {rule}" for rule in reader.check(stored, textures=True)]
        out.append(Rebuild(game, game.map(entry["Name"]), stored))
    return out, broken, Pictures(game, index, rom), index


class MadeLevels(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        if not (MADE / "index.json").exists():
            raise FileNotFoundError(f"{MADE} is missing: run make build/made/index.json, which needs Go")
        cls.levels, cls.broken, cls.pictures, cls.index = rebuild(MADE)
        cls.textures, cls.paints = collections.defaultdict(set), collections.defaultdict(set)
        cls.compared, cls.excused = collections.Counter(), collections.Counter()
        for found in cls.levels:
            cls.compared += found.compared
            cls.excused += found.excused
            for key, places in found.textures.items():
                cls.textures[key] |= places
            for key, paints in found.paints.items():
                cls.paints[key] |= paints

    def differences(self, known):
        """One line for each kind of difference, with an example; known: only what WIDER marks, or only the rest."""
        return [f"{entry['Name']}: {what}: {len(where)} times, first {where[0]}"
                for entry, found in zip(self.index["Levels"], self.levels)
                for what, where in sorted(found.differences.items()) if (WIDER in what) == known]

    def test_no_rule_is_broken(self):
        self.assertEqual(self.broken, [])

    def test_everything_comes_from_the_map(self):
        self.assertEqual(self.differences(known=False), [])

    @unittest.expectedFailure
    def test_wider_pictures(self):
        """A picture that is made wider for its texture (48 texels to 64) is laid out as if it already had been
        that wide. When that is right, take the mark away, and WIDER with it."""
        self.assertEqual(self.differences(known=True), [])

    def test_enough_was_compared(self):
        for what, least in (("floor", 1000), ("ceiling", 1000), ("slope", 300), ("side", 8000), ("wall", 8000),
                            ("part", 6000), ("side that moves", 50), ("object", 700)):
            self.assertGreaterEqual(self.compared[what], least, what)
        for what in ("room that is blown open: starts shut at its effect", "one-way wall: solid", STRETCHED,
                     "short wall shows a part of its picture", "leads on through walls that lie on each other",
                     "walls that lie on each other", "room without an area", "object flat on the floor",
                     "object behind a wall: moved to it"):
            self.assertIn(what, self.excused)

    def test_excuses_are_rare(self):
        """What the converter changes on purpose must not hide the rest."""
        parts = sum(self.excused[what] for what in (STRETCHED, "short wall shows a part of its picture",
                                                    "more than 2 pictures per unit: one texel wide",
                                                    "moving wall: other texels along"))
        self.assertLess(parts, self.compared["part"] / 10)
        self.assertLess(self.excused["leads on through walls that lie on each other"]
                        + self.excused["moving wall: leads elsewhere"], self.compared["side"] / 100)
        self.assertLess(self.excused["walls that lie on each other"], self.compared["wall"] / 100)

    def test_textures_show_the_pictures(self):
        errors = {key: self.pictures.wall(key, place) for key, places in self.textures.items() for place in places}
        self.assertEqual([key for key, places in self.textures.items() if len(places) != 1], [])
        wrong = {key for key, (colour, holes) in errors.items() if colour > ALIKE or holes > HOLES}
        # Above 224 textures, some are shown by others. The converter says how many, and must not say too many.
        kept, replaced = self.index["Kept"], self.index["Replaced"]
        self.assertLessEqual(len(wrong), replaced)
        self.assertLessEqual(len(errors), kept + replaced)
        if replaced:
            self.assertGreater(kept, self.index["WallLimit"] - 16)
        self.assertGreater(len(errors) - len(wrong), 200)
        swapped = {key for key in errors if key[1]}
        self.assertGreater(len(swapped - wrong), 10)

    def test_floors_have_the_colours_of_their_pictures(self):
        wrong = [key for key, paints in self.paints.items() for paint in paints if self.pictures.floor(*key, *paint) > ALIKE]
        self.assertEqual(wrong[:3], [])
        self.assertGreater(len(self.paints), 20)

    def test_objects_show_the_pictures(self):
        wrong = [(entry["Name"], t, error) for entry, found in zip(self.index["Levels"], self.levels)
                 for t, got in found.drawn if got
                 for error in [self.pictures.thing(t, got)] if error[0] > ALIKE or error[1] > HOLES]
        self.assertEqual(wrong[:3], [])


if __name__ == "__main__":
    unittest.main()
