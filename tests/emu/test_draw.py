# SPDX-License-Identifier: GPL-2.0-or-later
"""Walls, floors and sprites drawn by the GSU against the reference renderer.

  * every view on the camera path, and random draw lists, byte for byte
  * the same path as a player would see it, on screen, in five emulators, in each
    shape and with Select pressed at random moments
  * what a wall pixel and a wall column cost, charging for RAM reads
  * how large an enemy is at a distance
"""
import collections
import functools
import pathlib
import random
import sys
import unittest

import numpy as np

ROOT = pathlib.Path(__file__).resolve().parents[2]
sys.path[:0] = [str(ROOT / "tests/harness"), str(ROOT / "tools"), str(ROOT / "content/original/gen")]
import build  # noqa: E402
import draw_spec  # noqa: E402
import emu  # noqa: E402
import portal  # noqa: E402
import scuttler  # noqa: E402
import statusbar  # noqa: E402
import tables  # noqa: E402

SHAPES = ("tall", "wide")
CORES = {"bsnes-jg": 5, "mesen-s": 0, "mednafen_supafaust": 0, "snes9x": 0, "bsnes": 0}   # charge for RAM reads
SHORTER = dict(bsnes=4)         # slow, and close kin to bsnes-jg: it plays a quarter of the path
FIELD = 356746                  # GSU clocks in one NTSC field
VIEWS = int((ROOT / "build/scene/art.inc").read_text().split("=")[1])
RANDOM_VIEWS = 150              # for each shape
SHAPE_KEYS = dict(tall=["Select"], wide=[])     # held from power-on to get that shape


class Rom:
    """The scene ROM, seen from one window shape. The views can be replaced."""

    def __init__(self, shape, views=None):
        self.path, self.first = ROOT / "build/scene.sfc", build.VIEWS[shape]
        self.data = np.fromfile(self.path, np.uint8)
        self.address = build.command_addresses(shape)
        if views:
            packed = np.frombuffer(build.pack_views(shape, views), np.uint8)
            at = self.first * build.BANK
            self.data[at:at + len(packed)] = packed

    def save(self, name):
        self.path = ROOT / f"build/tmp/{name}.sfc"
        self.path.parent.mkdir(exist_ok=True)
        self.data.tofile(self.path)
        return self

    def bank(self, n):
        """32 KB of ROM. The GSU sees them at $8000, so an address counts modulo 32 KB."""
        return self.data[n * build.BANK:(n + 1) * build.BANK]

    def view(self, i):
        """(horizon row, draw list) as stored in the ROM."""
        at = self.bank(self.first)[i * 4:i * 4 + 3]
        words = self.bank(int(at[2]))[(int(at[0]) | int(at[1]) << 8) - 0x8000:]
        n, horizon = words[:4].view("<u2")
        words = [int(w) for w in words[4:4 + 2 * int(n)].view("<u2")]
        return int(horizon) - 1, draw_spec.unpack(words, self.address)


def reference(shape, first, count, rom=None):
    """What the reference renderer makes of some views, and how much work they are."""
    rom, out = rom or Rom(shape), []
    spec = draw_spec.Picture(tables.View(shape), rom.bank)
    for i in range(first, first + count):
        horizon, commands = rom.view(i)
        out.append(dict(want=spec.draw(horizon, commands).copy(), kinds=dict(spec.kinds),
                        gaps=int((spec.painted[1:] != 1).sum()),
                        drawn=((spec.painted > 0) | spec.sprited)[1:], **spec.count))
    return out


PATH = {}                       # shape -> reference for the camera path; set before forking


def draw(shape, rom, first, count, want, cost=5):
    """Draw views on the GSU, each job in a field of its own, and add the pictures
    and the measured costs to the reference results in `want`."""
    view = tables.View(shape)
    lab = emu.labels(ROOT / "build/scene.lbl")
    m = emu.Bsnes(rom.path, ram_read_cost=cost)
    m.pad(*SHAPE_KEYS[shape])
    get = lambda n: int(m.wram[lab[n]]) | int(m.wram[lab[n] + 1]) << 8        # noqa: E731
    while m.counter("go_count") == 0:
        m.wram[lab["measure"]] = 1
        m.wram[lab["view_no"]], m.wram[lab["view_no"] + 1] = first & 255, first >> 8
        m.run()
    out = []
    for _ in range(count * 20):
        m.run()
        if get("shown") == len(out) or m.counter("go_count") < 2:
            continue
        fb = get("front_fb")
        got = m.cart[fb:fb + view.w * view.h].copy()
        got = got.reshape(view.h, view.w) if view.wide else got.reshape(view.w, view.h).T
        out.append(dict(want[len(out)], got=got))
        if len(out) == count:
            break
    else:
        raise RuntimeError(f"only {len(out)} of {count} views appeared")
    m.run(3)                                    # the next job starts, which closes our last one
    costs = m.job_costs()
    for i, o in enumerate(out):
        o["unpack"], o["draw"] = costs[2 * i:2 * i + 2]
    return out, (m.counter("bus_rom"), m.counter("bus_ram"))


def compare(shape, first, count):
    """The camera path. Returns wrong views, bus violations and the work done."""
    out, bus = draw(shape, Rom(shape), first, count, PATH[shape][first:first + count])
    wrong = [(first + i, int((o["got"] != o["want"]).sum()), o["gaps"]) for i, o in enumerate(out)
             if o["gaps"] or not np.array_equal(o["got"], o["want"])]
    return wrong, bus, [{k: v for k, v in o.items() if k not in ("got", "want", "drawn")} for o in out]


def draw_list(shape, views, name):
    """Draw hand-made views."""
    rom = Rom(shape, views).save(f"{name}_{shape}")
    return draw(shape, rom, 0, len(views), reference(shape, 0, len(views), rom))[0]


# --- random lists -------------------------------------------------------------
def random_list(view, rng):
    """Any legal list: windows that narrow in random steps, and sprites between them."""
    horizon, out = rng.randint(10, view.h - 10), []
    word = lambda bank0, slots: build.word(bank0, rng.randrange(slots))        # noqa: E731
    some32 = lambda: (rng.randrange(65536), rng.randrange(65536))              # noqa: E731

    def heights():
        return [h & 0xFFFF for h in sorted((rng.choice([rng.randint(-6000, 6000), rng.randint(-600, 600)])
                                            for _ in "ab"), reverse=True)]

    def lines(n):
        """Two rows, 16.16, that move by any amount along the piece."""
        out = []
        for _ in "ab":
            a, b = (rng.choice([rng.uniform(-3000, 3000), rng.uniform(-20, view.h + 20)]) for _ in "ab")
            out += [*portal.fixed(a), *portal.fixed((b - a) / n * rng.choice([1, 0.1, 0]))]
        return out

    for layer in range(rng.randint(1, 4)):
        x = 0
        while x < view.w:
            n = rng.choice([1, 2, rng.randint(1, view.w), rng.randint(1, 24)])
            n = min(n, view.w - x)
            s0, s1 = (int(2 ** rng.uniform(7.1, 14.99)) for _ in "ab")
            scale = (*portal.fixed(s0), *portal.fixed((s1 - s0) / max(1, n)))
            sides = rng.choice(["solid", "top bottom", "top bottom", "top", "bottom"]).split()
            sloped = [rng.random() < 0.4 for _ in sides]
            walls = rng.random() < 0.85
            if walls:
                out.append(("wall", x | n << 8, *scale, *some32(), *some32()))
            elif all(sloped) and rng.random() < 0.5:
                out.append(("bare", x | n << 8))
            else:
                out.append(("plain", x | n << 8, *scale))
            parts = []
            for side, slope in zip(sides, sloped):
                if slope:
                    out.append((side.replace("solid", "top") + "_lines", *lines(n)))
                    out += [("close",)] * (side == "solid")
                else:
                    out.append((side, *heights()))
                parts += [["ceiling", "upper"], ["floor", "lower"], ["ceiling", "upper", "floor"]][
                    ("top", "bottom", "solid").index(side)]
            for part in parts:
                if rng.random() < 0.15:
                    continue                                    # nothing has to be drawn
                if part in ("ceiling", "floor"):
                    colour = (rng.randrange(8) - 16 * rng.randrange(7)) & 255
                    page = tables.page(rng.randrange(tables.WATER + tables.WATER_PHASES), x & 1)
                    out.append((part, colour | page << 8))
                elif walls:
                    k = rng.choice([16384, 2048 << rng.randrange(4), rng.randint(2048, 32767)])
                    out.append((part, rng.randrange(8) << view.light_shift | rng.randrange(64),
                                rng.randrange(256) << 8 | horizon + 1, k, min(32767, (1 << 26) // k),
                                word(build.TEXTURES, 12)))
            x += n
        for _ in range(rng.randint(0, 3)):
            x = rng.randrange(view.w)
            top = rng.randint(-2000, 4000)
            out.append(("sprite", x | rng.randint(1, view.w - x) << 8, top & 65535,
                        top - rng.randint(0, 3000) & 65535, int(2 ** rng.uniform(7.1, 14.99)),
                        rng.randint(1, 3000), rng.randrange(16384), rng.randint(1, 3000),
                        word(build.CREATURES, 6), rng.randint(1, 8)))
    return horizon + 1, out


def compare_random(shape, seed):
    rng = random.Random(seed)
    views = [random_list(tables.View(shape), rng) for _ in range(RANDOM_VIEWS)]
    return wrong_pixels(draw_list(shape, views, "random"))


def wrong_pixels(out):
    """[(view, wrong pixels)]. What a list leaves undrawn must still hold the picture that was
    drawn in the same buffer two views before."""
    counts = [((o["got"] != np.where(o["drawn"], o["want"], out[i - 2]["got"] if i > 1 else o["got"])).sum())
              for i, o in enumerate(out)]
    return [(i, int(n)) for i, n in enumerate(counts) if n]


# --- cost of setting up a piece -----------------------------------------------
# How often each kind of piece is drawn in converted levels, in percent: the walls of an
# opening, then the strips that show. "lines" and "_lines" mean sloping edges.
MIX = [(29, "solid"), (7, "solid_lines"), (13, "bottom"), (12, "bottom lower"), (11, "top bottom"),
       (5, "top bottom upper"), (5, "bottom_lines"), (4, "top bottom upper lower"), (4, "bottom_lines lower"),
       (3, "top bottom lower"), (2, "top"), (2, "top upper"), (1, "top_lines bottom"),
       (1, "top_lines bottom_lines"), (1, "top_lines bottom_lines upper lower")]
SETUP_LIMIT = 3000


def mixed_piece(view, kind, x, n, rng):
    """One piece of a kind in MIX with flat scale, so that both halves of it cost the same."""
    kind, horizon = kind.split(), view.h // 2 + 1
    s, k = int(2 ** rng.uniform(9, 14)), rng.choice([4096, 8192, 16384, 16384, 24576, 32767])
    head = (x | n << 8, *portal.fixed(s), 0, 0)
    steps = [part for part in kind if part in ("upper", "lower")]
    solid = kind[0].startswith("solid")
    needs_s = steps or solid or any(edge in ("top", "bottom") for edge in kind)
    out = [("wall", *head, *(rng.randrange(65536) for _ in "ab"), 0, 0) if solid or steps else
           ("plain", *head) if needs_s else ("bare", head[0])]
    rows = sorted(rng.randint(1, view.h) for _ in range(4))
    heights = [round((horizon - r) * 65536 / s) & 0xFFFF for r in rows]
    line = lambda r: (0x8000, r, 0, 0)                                          # noqa: E731
    fills = []
    if solid:
        if kind[0] == "solid":
            out.append(("solid", heights[0], heights[3]))
        else:
            out += [("top_lines", *line(rows[0]), *line(rows[3])), ("close",)]
        fills, steps = ["ceiling", "floor"], ["upper"]
    for edge, i, plane in (("top", 0, "ceiling"), ("bottom", 2, "floor")):
        if edge in kind:
            out.append((edge, *heights[i:i + 2]))
        elif edge + "_lines" in kind:
            out.append((edge + "_lines", *line(rows[i]), *line(rows[i + 1])))
        else:
            continue
        fills.append(plane)
    out += [(plane, tables.page(5, x & 1) << 8) for plane in fills]
    tex = build.word(build.TEXTURES, rng.randrange(12))
    out += [(step, rng.randrange(2) << view.light_shift | rng.randrange(64), rng.randrange(256) << 8 | horizon,
             k, min(32767, (1 << 26) // k), tex) for step in steps]
    return out


def setup_cost(shape):
    """Clocks to set up a piece, over the mix: the same picture drawn in pieces of 8 columns and
    again with every piece cut in half. Loading code is included, if there is any."""
    view, rng = tables.View(shape), random.Random(3)
    kinds = [kind for share, kind in MIX for _ in range(share)]
    rng.shuffle(kinds)
    views, count = [], view.w // 8
    for i in range(0, len(kinds) - count + 1, count):
        for cut in (1, 2):
            pieces = random.Random(i)
            commands = []
            for j, kind in enumerate(kinds[i:i + count]):
                state = pieces.getstate()
                for half in range(cut):
                    pieces.setstate(state)
                    commands += mixed_piece(view, kind, j * 8 + half * 8 // cut, 8 // cut, pieces)
            views.append((view.h // 2 + 1, commands))
    out = draw_list(shape, views, "setup")
    if wrong := wrong_pixels(out):
        raise RuntimeError(f"wrong pixels in the set-up lists: {wrong}")
    return [(b["draw"] - a["draw"]) / (b["pieces"] - a["pieces"]) for a, b in zip(out[::2], out[1::2])]


# --- cost of a wall -----------------------------------------------------------
COLUMN_LIMIT = dict(tall=450, wide=460)      # with any texture scale; M2 could do only one


def wall(view, s, rows, v_eye, n=None):
    """A flat solid wall about `rows` high around the horizon, n columns wide."""
    h = rows * 32768 // s
    return view.h // 2 + 1, [("wall", (n or view.w) << 8, 0, s, 0, 0, 0, 0, 0, 0), ("solid", h, -h & 65535),
                             ("upper", 0, v_eye << 8 | view.h // 2 + 1, 16384, 4096, build.word(build.TEXTURES, 0))]


def wall_costs(shape):
    """Clocks per wall pixel, and per column by (near, texture repeats)."""
    view = tables.View(shape)
    kinds = [((True, 0), 0x4000, 16, 128), ((True, 1), 0x4000, 16, 0), ((False, 0), 0xA00, 16, 128),
             ((False, 1), 0xA00, 16, 0), ((False, 2), 0x500, 24, 128)]
    views = []
    for _, s, rows, v in kinds:
        views += [wall(view, s, rows, v), wall(view, s, rows + 8, v), wall(view, s, rows, v, view.w // 2)]
    out = draw_list(shape, views, "cost")
    pixel, column = [], {}
    for i, (kind, *_) in enumerate(kinds):
        full, taller, half = out[3 * i:3 * i + 3]
        for o in (full, half):
            if o["kinds"] != {kind: o["wall_columns"]}:
                raise RuntimeError(f"{kind}: the test wall came out as {o['kinds']}")
        pixel.append((taller["draw"] - full["draw"]) / (taller["wall_pixels"] - full["wall_pixels"]))
        rows = full["wall_pixels"] / full["wall_columns"]         # really drawn: far walls lose one
        column[kind] = (full["draw"] - half["draw"]) / (view.w - view.w // 2) - rows * pixel[-1]
    return max(pixel), column


def average_column(column, work):
    """Mean cost of a wall column over the camera path, from its mix of columns."""
    mix = collections.Counter()
    for w in work:
        mix.update(w["kinds"])
    more = column[False, 2] - column[False, 1]
    return sum(n * (column[near, min(r, 1)] + max(0, r - 1) * more) for (near, r), n in mix.items()) / mix.total()


# --- size of an enemy ---------------------------------------------------------
def enemy_size(shape, body_heights):
    """Rows and columns an enemy covers at a distance of so many of its own heights."""
    bank = Rom(shape).bank
    scene = build.Scene(shape, bank)
    art = bank(build.CREATURES)[:4096].reshape(64, 64).T
    body = int(np.ptp(np.nonzero(art.any(1))[0]) + 1) * scuttler.SIZE // 64
    views = []
    for present in (True, False):
        room = portal.Sector([(-400, -100), (-400, 2000), (400, 2000), (400, -100)], 0, 256)
        portal.link([room])
        if present:
            room.sprites.append(dict(x=0, y=body * body_heights, width=scuttler.SIZE, height=scuttler.SIZE,
                                     texels=(64, 64), tex=build.word(build.CREATURES, 0)))
        scene.walker.sectors = [room]
        views.append((scene.view.h // 2 + 1, scene.walker.walk(0, 0, 44, np.pi / 2, scene.view.h // 2)))
    out = draw_list(shape, views, "enemy")
    y, x = np.nonzero(out[0]["got"] != out[1]["got"])
    return dict(body=body, rows=int(np.ptp(y)) + 1, columns=int(np.ptp(x)) + 1)


# --- on screen ----------------------------------------------------------------
def sprite_tile(chars, n):
    """A 16x16 sprite as colour numbers, from the 4-bit tiles in the ROM."""
    def tile(n):
        bits = np.unpackbits(chars[n * 32:n * 32 + 32].reshape(2, 8, 2), axis=2).reshape(2, 8, 2, 8)
        return bits[0, :, 0] + 2 * bits[0, :, 1] + 4 * bits[1, :, 0] + 8 * bits[1, :, 1]
    return np.block([[tile(n), tile(n + 1)], [tile(n + 16), tile(n + 17)]])


def scene_picture(shape, rom):
    """A function giving scanlines 1-224, exactly, for a view and a field number."""
    view, video = tables.View(shape), rom.bank(build.VIDEO)
    palette = video[0x5800:0x5A00].view("<u2").astype(int)
    top, lines, left = (9, 176, 0) if view.wide else (33, 128, 16)
    end = top - 1 + lines                       # row of the first status bar line
    hud = statusbar.build()
    chars = video[0x6000:0x8000]
    tool = np.block([[sprite_tile(chars, row * 32 + col * 2) for col in range(4)] for row in range(4)])
    sight = sprite_tile(chars, 8)

    @functools.lru_cache(maxsize=4)
    def still(i):
        out = np.zeros((224, 256), int)
        out[top - 1:end, left:left + view.w * 2] = \
            palette[PATH[shape][i % VIEWS]["want"]].repeat(2, 1).repeat(lines // view.h, 0)
        out[end:end + 32] = palette[np.where(hud, 112 + hud, 0)]
        return out

    def sway(i):                                # 0 to 7 and back in 32 steps
        return (i * (31 - i) * 7 + 120) // 240 if i < 16 else 7 - ((i - 16) * (47 - i) * 7 + 120) // 240

    def picture(i, field):
        out, step = still(i).copy(), field // 2 % 32
        for px, colours, x, y in ((sight, 208, 120, (top - 1 + end) // 2 - 8),
                                  (tool, 192, 132 + sway(step), end + 1 - 60 + sway(2 * step % 32))):
            area = out[y:min(y + len(px), end), x:x + len(px)]          # none over the status bar
            px = px[:len(area)]
            np.copyto(area, palette[colours + px], where=px != 0)
        return out

    return picture


def screen(shape, core, cost, count):
    """Play the path normally and compare every pixel of every field.

    Uploads and bus loans now fall anywhere in a drawing job. With shape "both",
    Select is pressed at random moments, also during a change, and the path must go
    on without a gap."""
    both = shape == "both"
    now = "wide" if both else shape
    rom = Rom(now)
    pictures = {s: scene_picture(s, rom) for s in (SHAPES if both else (shape,))}
    m = emu.Bsnes(rom.path, ram_read_cost=cost) if core == "bsnes-jg" else emu.Libretro(rom.path, core)
    m.pad(*SHAPE_KEYS[now])

    def got():
        f = m.frame()
        at = (f.shape[0] - 224) // 2
        f = emu.five_bit(f[at:at + 224, ::f.shape[1] // 256])
        return f[..., 0] | f[..., 1] << 5 | f[..., 2] << 10

    t, phases = 0, list(range(64))              # the sway may be anywhere in its cycle at first

    def shows(i):
        fit = [p for p in phases if np.array_equal(pic, pictures[now](i, p + t))]
        phases[:] = fit or phases
        return bool(fit)

    for _ in range(80):
        m.run()
        pic = got()
        if pic.any():
            break
    if not shows(0):
        return dict(error="the first view, whole, was not the first thing on screen")
    presses = emu.Presses(m, core, 6, 16) if both else None
    done, wrong, since, black, changes, gaps = 0, [], 0, 0, 0, collections.Counter()
    asked, waits, during = [], [], 0            # presses not yet answered; fields each one took
    while done < count:
        t += 1
        if both and presses.field(last=done > count - 10):
            during += bool(asked)
            asked.append(t)
        m.run()
        since += 1
        pic = got()
        if both and not pic.any():
            black += 1
            continue
        if black:
            now = "tall" if now == "wide" else "wide"
            if black != 1 + (now == "wide") or not shows(done + 1):
                wrong.append((done, f"{now} after {black} black fields"))
            changes, black = changes + 1, 0
            if asked:
                waits.append(t - asked.pop(0))
            else:
                wrong.append((done, "changed without a press"))
        elif not shows(done + 1):               # tested first: a still camera repeats a view
            if not shows(done):
                wrong.append((done, now))
            if since > 12:
                wrong.append((done, "the picture stopped changing"))
                break
            continue
        done += 1
        gaps[since] += 1
        since = 0
    out = dict(wrong=len(wrong), first_wrong=wrong[:3], views=done, gaps=dict(gaps),
               bus=(m.counter("bus_rom"), m.counter("bus_ram")) if core == "bsnes-jg" else None)
    if both:
        out.update(changes=changes, slowest=max(waits, default=0), presses=presses.count, during=during)
    return out


def played(core):
    """How many views of the path a core shows on screen, after the first one."""
    return (VIEWS - 1) // SHORTER.get(core, 1)


class Draw(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        half = VIEWS // 2
        refs = emu.parallel([(reference, s, f, n) for s in SHAPES
                             for f, n in ((0, half), (half, VIEWS - half))], timeout=600)
        PATH.update(zip(SHAPES, (refs[0] + refs[1], refs[2] + refs[3])))
        jobs = {}
        for s in SHAPES:
            jobs[s, "path 1"] = (compare, s, 0, half)
            jobs[s, "path 2"] = (compare, s, half, VIEWS - half)
            jobs[s, "random"] = (compare_random, s, 1)
            jobs[s, "cost"] = (wall_costs, s)
            jobs[s, "setup"] = (setup_cost, s)
            jobs[s, "enemy"] = (enemy_size, s, 8)
        for s in (*SHAPES, "both"):
            for core, cost in CORES.items():
                jobs[s, core] = (screen, s, core, cost, played(core))
        cls.got = dict(zip(jobs, emu.parallel(list(jobs.values()), timeout=600)))

    def each(self, test):
        for s in SHAPES:
            with self.subTest(shape=s):
                test(s, lambda name, s=s: self.got[s, name])

    def test_path_matches_reference(self):
        def test(s, got):
            for part in ("path 1", "path 2"):
                wrong, bus, work = got(part)
                self.assertEqual((wrong, bus), ([], (0, 0)))
            self.assertEqual(len(got("path 1")[2]) + len(got("path 2")[2]), VIEWS)
        self.each(test)

    def test_random_lists_match_reference(self):
        self.each(lambda s, got: self.assertEqual(got("random"), []))

    def check_screen(self, shape, core):
        r = self.got[shape, core]
        print(shape, core, r, file=sys.stderr)
        self.assertEqual((r.get("error"), r.get("first_wrong")), (None, []))
        self.assertIn(r["bus"], (None, (0, 0)))
        self.assertEqual(r["views"], played(core))
        return r

    def test_screen_in_every_emulator(self):
        def test(s, got):
            for core in CORES:                  # 20 pictures a second, no more and no less
                self.assertEqual(self.check_screen(s, core)["gaps"], {3: played(core)})
        self.each(test)

    def test_changing_shape_on_the_way(self):
        for core in CORES:
            with self.subTest(core=core):
                r = self.check_screen("both", core)
                self.assertEqual(r["changes"], r["presses"])
                self.assertGreater(r["changes"], played(core) // 8)
                self.assertGreater(r["during"], played(core) // 25)     # pressed again during a change
                self.assertLessEqual(r["slowest"], 15)          # a quarter of a second
                self.assertLessEqual(set(r["gaps"]), {3, 5})    # changing to wide costs two fields

    def test_wall_cost(self):
        def test(s, got):
            pixel, column = got("cost")
            work = got("path 1")[2] + got("path 2")[2]
            mean = average_column(column, work)
            fields = np.array([w["draw"] for w in work]) / FIELD
            print(f"{s}: {pixel:.2f} clocks a wall pixel, {mean:.1f} a wall column on average "
                  f"{ {k: round(v, 1) for k, v in column.items()} }; fields to draw a view: median "
                  f"{np.median(fields):.2f}, 95% {np.percentile(fields, 95):.2f}, most {fields.max():.2f}",
                  file=sys.stderr)
            self.assertLessEqual(pixel, 11.5)
            self.assertLessEqual(mean, COLUMN_LIMIT[s])
        self.each(test)

    def test_setup_cost(self):
        def test(s, got):
            print(f"{s}: {np.mean(got('setup')):.0f} clocks to set up a piece", file=sys.stderr)
            self.assertLessEqual(np.mean(got("setup")), SETUP_LIMIT)
        self.each(test)

    def test_enemy_is_readable_at_a_distance(self):
        def test(s, got):
            print(s, "enemy at 8 body-heights:", got("enemy"), file=sys.stderr)
            self.assertGreaterEqual(got("enemy")["rows"], 8)
        self.each(test)


if __name__ == "__main__":
    unittest.main()
