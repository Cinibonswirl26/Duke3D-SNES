# SPDX-License-Identifier: GPL-2.0-or-later
"""One small interface over the emulators used for testing.

Bsnes     patched bsnes-jg: cycle counters, strict RAM-read cost, bus-violation traps
Libretro  any libretro core, used as an independent second opinion

Each emulator keeps global state, so create one per process (see `parallel`).
"""
import ctypes as C
import multiprocessing as mp
import os
import pathlib
import random
import reprlib

import numpy as np

EXT = pathlib.Path(os.environ.get("SLIPWAY_EXT", pathlib.Path.home() / ".cache/slipway-ext"))
BUTTONS = dict(B=0, Y=1, Select=2, Start=3, Up=4, Down=5, Left=6, Right=7, A=8, X=9, L=10, R=11)
NTSC_FIELD_CYCLES = 21_477_272.0 / (262 * 1364 - 2)       # fields per second
GSU_PER_FIELD = 21_440_000 / NTSC_FIELD_CYCLES            # GSU clocks per field


class Bsnes:
    name = "bsnes-jg"
    _bits = dict(B=15, Y=14, Select=13, Start=12, Up=11, Down=10, Left=9, Right=8, A=7, X=6, L=5, R=4)

    def __init__(self, rom, ram_read_cost=5):
        self.lib = lib = C.CDLL(str(EXT / "libslipbsnes.so"))
        lib.slip_video.restype = C.POINTER(C.c_uint32)
        lib.slip_mem.restype = C.c_void_p
        lib.slip_load.argtypes = [C.c_char_p, C.c_uint, C.c_char_p]
        lib.slip_mem.argtypes = [C.c_uint, C.POINTER(C.c_uint)]
        C.c_uint.in_dll(lib, "slip_ram_read_cost").value = ram_read_cost
        rom = pathlib.Path(rom).read_bytes()
        if not lib.slip_load(rom, len(rom), str(EXT / "bsnes-jg/Database").encode()):
            raise RuntimeError("bsnes-jg could not load the ROM")
        for name in ("gsu_clocks", "ram_reads", "bus_rom", "bus_ram", "go_count"):     # from an earlier ROM
            C.c_ulonglong.in_dll(lib, "slip_" + name).value = 0
        self.wram, self.vram, self.cart = self._mem(6), self._mem(7), self._mem(0)

    def _mem(self, kind):
        n = C.c_uint()
        p = self.lib.slip_mem(kind, C.byref(n))
        return np.ctypeslib.as_array((C.c_uint8 * n.value).from_address(p)) if p and n.value else None

    def run(self, fields=1):
        for _ in range(fields):
            self.lib.slip_run()

    def pad(self, *buttons):
        self.lib.slip_pad(0, sum(1 << self._bits[b] for b in buttons))

    def counter(self, name):
        """gsu_clocks, ram_reads, bus_rom, bus_ram, go_count"""
        return C.c_ulonglong.in_dll(self.lib, "slip_" + name).value

    def job_costs(self):
        """GSU clocks of every finished job so far (the last 4,095), oldest first.
        The newest job is left out: it may still be running."""
        n = self.counter("go_count")
        ring = (C.c_ulonglong * 4096).in_dll(self.lib, "slip_go_clocks")
        at = [ring[i & 4095] for i in range(max(0, n - 4096), n)]
        return [b - a for a, b in zip(at, at[1:])]

    def last_violation(self):
        return C.c_uint.in_dll(self.lib, "slip_bus_last").value

    def frame(self):
        w, h, p = C.c_uint(), C.c_uint(), C.c_uint()
        buf = self.lib.slip_video(C.byref(w), C.byref(h), C.byref(p))
        a = np.ctypeslib.as_array(buf, (h.value, p.value))[:, :w.value]
        out = np.empty(a.shape + (3,), np.uint8)
        out[..., 0], out[..., 1], out[..., 2] = a >> 16, a >> 8, a
        return out


class _GameInfo(C.Structure):
    _fields_ = [("path", C.c_char_p), ("data", C.c_void_p), ("size", C.c_size_t), ("meta", C.c_char_p)]


class _Variable(C.Structure):
    _fields_ = [("key", C.c_char_p), ("value", C.c_char_p)]


class Libretro:
    OPTIONS = {b"bsnes_video_gamma": b"100"}    # its default changes every colour

    def __init__(self, rom, core):
        self.name = core
        self.lib = lib = C.CDLL(str(EXT / f"cores/{core}_libretro.so"))
        self._pad, self._fmt, self._frame = set(), 0, None
        self._dir = str(EXT).encode()
        CB = C.CFUNCTYPE
        self._keep = [
            CB(C.c_bool, C.c_uint, C.c_void_p)(self._env),
            CB(None, C.c_void_p, C.c_uint, C.c_uint, C.c_size_t)(self._video),
            CB(None, C.c_int16, C.c_int16)(lambda a, b: None),
            CB(C.c_size_t, C.c_void_p, C.c_size_t)(lambda p, n: n),
            CB(None)(lambda: None),
            CB(C.c_int16, C.c_uint, C.c_uint, C.c_uint, C.c_uint)(self._input)]
        for fn, cb in zip(("environment", "video_refresh", "audio_sample", "audio_sample_batch",
                           "input_poll", "input_state"), self._keep):
            getattr(lib, "retro_set_" + fn)(cb)
            if fn == "environment":
                lib.retro_init()        # some cores crash if this comes later
        self._data = pathlib.Path(rom).read_bytes()
        self._buf = C.create_string_buffer(self._data, len(self._data))
        info = _GameInfo(str(rom).encode(), C.cast(self._buf, C.c_void_p), len(self._data), None)
        lib.retro_load_game.argtypes = [C.POINTER(_GameInfo)]
        lib.retro_load_game.restype = C.c_bool
        if not lib.retro_load_game(C.byref(info)):
            raise RuntimeError(f"{core} could not load the ROM")
        lib.retro_get_system_av_info(C.create_string_buffer(256))     # some cores set up their picture here
        lib.retro_get_memory_data.restype = C.c_void_p
        lib.retro_get_memory_size.restype = C.c_size_t
        self.wram, self.cart = self._mem(2), self._mem(0)     # either may be None

    def _mem(self, kind):
        p, n = self.lib.retro_get_memory_data(kind), self.lib.retro_get_memory_size(kind)
        return np.ctypeslib.as_array((C.c_uint8 * n).from_address(p)) if p and n else None

    def _env(self, cmd, data):
        cmd &= 0xFFFF
        if cmd == 10:
            self._fmt = C.cast(data, C.POINTER(C.c_int))[0]
            return True
        if cmd in (9, 31):
            C.cast(data, C.POINTER(C.c_char_p))[0] = self._dir
            return True
        if cmd == 3:
            C.cast(data, C.POINTER(C.c_bool))[0] = True
            return True
        if cmd == 15:
            var = C.cast(data, C.POINTER(_Variable))[0]
            var.value = self.OPTIONS.get(var.key)
            return var.value is not None
        return False

    def _video(self, data, w, h, pitch):
        if data:
            raw = np.ctypeslib.as_array((C.c_uint8 * (pitch * h)).from_address(data)).reshape(h, pitch)
            if self._fmt == 1:
                px = raw.view(np.uint32)[:, :w]
                self._frame = np.stack([px >> 16 & 255, px >> 8 & 255, px & 255], -1).astype(np.uint8)
            else:
                px = raw.view(np.uint16)[:, :w].astype(np.uint32)
                shift = 11 if self._fmt == 2 else 10
                mid = 6 if self._fmt == 2 else 5
                five = np.stack([px >> shift & 31, px >> mid & 31, px & 31], -1)
                self._frame = (five << 3 | five >> 2).astype(np.uint8)

    def _input(self, port, device, index, ident):
        return int(port == 0 and ident in self._pad)

    def pad(self, *buttons):
        self._pad = {BUTTONS[b] for b in buttons}

    def run(self, fields=1):
        for _ in range(fields):
            self.lib.retro_run()

    def frame(self):
        return self._frame


def five_bit(rgb):
    """Reduce an RGB picture to 5 bits per channel, whatever expansion was used."""
    return (np.asarray(rgb).astype(np.uint16) * 31 + 127) // 255


def _child(conn, fn, args, kw):
    os.dup2(os.open(os.devnull, os.O_WRONLY), 1)      # some cores print to the terminal
    if not os.environ.get("SLIPWAY_VERBOSE"):
        os.dup2(1, 2)
    try:
        conn.send((True, fn(*args, **kw)))
    except BaseException as e:      # report every failure to the parent
        import traceback
        conn.send((False, f"{e!r}\n{traceback.format_exc()}"))
    conn.close()


def labels(path):
    """Addresses by name, from the label file ld65 writes."""
    return {n.lstrip("."): int(a, 16) for _, a, n in map(str.split, pathlib.Path(path).read_text().splitlines())}


class Presses:
    """Press Select at random moments, `least` to `most` fields apart, among random
    other buttons, which must make no difference. Call field() before every field.

    A program that looks for presses once per picture cannot tell two of them apart
    if both fall between two looks, so `least` must be longer than a picture takes.

    Snes9x ends a field one instruction late if a long DMA crosses the end of the
    picture, and then never shows the program the buttons of the next field. So there
    a press, and the pause after it, must last two fields."""

    OTHERS = sorted(set(BUTTONS) - {"Select"})

    def __init__(self, machine, seed, least, most):
        self.m, self.rng, self.least, self.most = machine, random.Random(seed), least, most
        self.shortest = 2 if getattr(machine, "name", None) == "snes9x" else 1
        self.count, self.next, self.held, self.others = 0, self.rng.randint(least, most), 0, []

    def field(self, last=False):
        """Returns whether Select went down. With `last`, no new press begins."""
        if self.rng.random() < 0.2:
            self.others = self.rng.sample(self.OTHERS, self.rng.randint(0, 4))
        self.next -= 1
        press = self.next <= 0 and not last
        if press:
            self.count += 1
            self.held = self.rng.randint(self.shortest, min(7, self.least - self.shortest))
            self.next = self.rng.randint(self.least, self.most)
        self.m.pad(*self.others, *["Select"][:self.held])
        self.held = max(0, self.held - 1)
        return press


def parallel(jobs, timeout=300):
    """Run [(function, args...)] at once, one process each, and return the results in order."""
    ctx = mp.get_context("fork")
    running = []
    for fn, *args in jobs:
        a, b = ctx.Pipe(False)
        p = ctx.Process(target=_child, args=(b, fn, args, {}))
        p.start()
        b.close()
        running.append((fn, args, p, a))
    out = []
    try:
        for fn, args, p, a in running:
            what = fn.__name__ + reprlib.repr(tuple(args))      # short: an argument may be a whole ROM
            try:
                if not a.poll(timeout):
                    raise TimeoutError(f"{what} took over {timeout} s")
                ok, value = a.recv()
            except EOFError:
                p.join()
                raise RuntimeError(f"{what}: emulator process died (exit {p.exitcode})") from None
            if not ok:
                raise RuntimeError(f"{what}: {value}")
            out.append(value)
    finally:
        for _, _, p, _ in running:
            p.join(2)
            if p.is_alive():
                p.terminate()
    return out
