# The hardware, as this engine uses it

What a programmer of this engine must know about the console and the Super FX 2 chip (GSU), and
where each fact comes from. Facts are in our own words. **Nothing here was measured on a real
console.** "Measured" means in the test emulator, a patched bsnes-jg (`tests/harness`).

Names used below for the sources, all public and opened for this page:

| Name | Document |
|---|---|
| Book II | Nintendo's SNES Development Manual, Book II, part 2: <https://archive.org/details/SNESDevManual>. Page numbers are the printed ones |
| fullsnes | <https://problemkaputt.de/fullsnes.htm> |
| SnesLab | <https://sneslab.net/wiki/GSU> |
| cycle table | <https://wiki.superfamicom.org/super-fx-cycle-times> |
| nesdev | <https://snes.nesdev.org/wiki/>, with the name of the page |

## Two processors, two buses

The cartridge has two memories, ROM and Game Pak RAM, each with a bus of its own. Each bus belongs
either to the 65816 (the CPU of the console) or to the GSU.

- **Two bits decide.** `RON` and `RAN` in the register SCMR (`$303A`) give the ROM and the RAM to the
  GSU when set and to the CPU when clear. (Book II, 2-4-8)
- **`gsu_start` sets both for every job, `gsu_wait` clears both when it is done** (`engine/cpu/gsu.s`).
  So as long as a job runs, the CPU has neither, except for what the next point allows.
- **The CPU can borrow a bus from a running GSU** by clearing its bit. The GSU goes on until it needs
  that memory, waits, and continues when the bit is set again (Book II, 2-5-4). It needs the ROM for
  code outside its cache, too; code in the cache goes on (2-6-1). The engine borrows the RAM for each
  picture upload. It never borrows the ROM, though that works in all five emulators
  (`tests/ci/bus_rules.py`).
- **While the GSU runs, the CPU may touch only its registers SFR, SCMR and VCR.** (fullsnes; Book II,
  2-4-1 names SFR and VCR, and 2-5-4 has the CPU write SCMR)
- **Interrupts keep working.** While the GSU owns the ROM, the chip answers every read of ROM with a
  byte that depends only on the last four bits of the address. For the interrupt vectors that makes
  `$0108` (NMI), `$010C` (IRQ), `$0104` (COP) and `$0100` (BRK), all in work RAM (Book II, 2-5-4 and
  2-5-5). The vectors in our ROM hold the same addresses, so the jumps at `$0100-$010F` serve both
  cases (`engine/cpu/boot.s`).

**Not every emulator enforces this.** What happens when the CPU uses the cartridge while a job runs,
from `python3 tests/ci/bus_rules.py` (after `make rom`):

| The CPU | bsnes-jg, our test build | bsnes | Mesen-S | Supafaust | Snes9x |
|---|---|---|---|---|---|
| reads the shared ROM | fixed bytes | fixed bytes | fixed bytes | **the data** | **the data** |
| reads the part of the ROM that only it can see | wrong bytes | wrong bytes | has no such part | **the data** | **the data** |
| reads Game Pak RAM | wrong bytes | wrong bytes | wrong bytes | **the data** | **the data** |
| writes Game Pak RAM | is ignored | **arrives** | is ignored | **arrives** | **arrives** |

So code that breaks the rules can look fine in Snes9x and Supafaust and fail in bsnes. Our test build
counts every such access, and `tests/emu/test_harness.py` proves that it does: a ROM that breaks the
rules 185 times gives a count of exactly 185. The display test demands 0 (`tests/emu/test_display.py`).

The manual does not say whether the CPU could read its own part of the ROM while the GSU draws. In
bsnes it cannot, so **the engine must not try**.

## Clocks and waits

| What | Clocks | Source |
|---|---|---|
| One field | 262 lines. 60.1 fields a second, calculated from the clocks | nesdev, "Timing" |
| One line | 1,364 clocks of 21.48 MHz. The CPU stands still for 40 of them | nesdev, "Timing" |
| GSU clock, with bit 0 of CLSR (`$3039`) set | 21.4 MHz. Our tests count with the emulator's 21.44 MHz, about 356,700 in a field | Book II, 2-7-1; `tests/emu/test_draw.py` |
| DMA | 8 clocks a byte, so at most 165 bytes in a line | fullsnes; the measured uploads below agree |

The CPU stops while DMA runs (nesdev, "DMA registers"). The GSU does not.

What our speed tests charge for GSU work, in GSU clocks:

| Work | Charged | How sure |
|---|---|---|
| Instruction byte from the code cache | 1 | Cycle table, and Book II, 2-6-9: a cached byte is read six times as fast as one from ROM or RAM |
| Byte read from ROM, code or data | 5 | fullsnes, for data. **Not certain for code**: fullsnes has 3 with a question mark, and the cycle table 3 without naming the clock rate |
| Byte written to Game Pak RAM | 5 | fullsnes: 10 for a word. The GSU goes on meanwhile and waits only if it needs the RAM again (Book II, 2-7-3) |
| Byte read from Game Pak RAM | 5 | The manual's tables of clocks give 3 to 5, depending on the instruction (Book II, 2-9-64, 2-9-66, 2-7-5). We charge the most. Emulators charge nothing; our test build adds the 5 (`tests/harness/bsnes-jg-2.1.3.patch`). **Not measured on a chip** |

- A byte from ROM is fetched in the background as soon as R14 changes. Do other work before the `GETB`
  that picks it up, and it costs little or nothing. (Book II, 2-7-1)
- The fast multiplier (bit 5 of CFGR) stays off: it is said not to go together with 21.4 MHz (SnesLab).
- Snes9x counts GSU instructions, not clocks. See "Speed in Snes9x" in `docs/results.md`.

## The code cache

- **It holds 512 bytes, 32 blocks of 16, and only code.** (Book II, 2-6-9 and 2-6-10; fullsnes)
- `CACHE` makes it start at the next instruction, rounded down to 16 bytes. A block is loaded when it
  is first executed. Our test emulator charges 80 clocks for one, 2,560 for all 32.
- **Three things empty it:** `CACHE`, `LJMP`, and the CPU writing 0 to the GO bit (Book II, 2-6-10 and
  2-6-11). `STOP` does not, and neither does a new program bank. That is why `gsu_start` first writes 0 to
  SFR: otherwise a job in another bank could run old code of the last one. The stock bsnes-jg also
  empties it when the bank changes, which would hide such a mistake, so our patch takes that out.
- Loops that belong together must fit in it together. `engine/gsu/draw.gsu` checks its two groups of loops
  while it is assembled. What runs once per command stays in ROM.
- How much it matters: in a trial program, a piece of wall took 2,891 clocks of 3D work from the cache
  and 9,848 from ROM (`docs/results.md`).

## The ROM: 6 MB file, 4 MB of different data

| Bytes of the file | Content | Who can read it |
|---|---|---|
| 0-2 MB | Shared part: 64 banks of 32 KB | CPU and GSU, at `$00-$3F`, `$8000-$FFFF` |
| 2-4 MB | Extra part | only the CPU, at `$C0-$DF` or `$E0-$FF`, depending on the emulator |
| 4-6 MB | The same extra part again | the same |

The manual gives the chip 2 MB that both can read and up to 6 MB for the CPU alone (Book II, 2-3-1 to
2-3-4). Emulators place that second part in different ways, and none that we tested does it like the
manual. Storing it twice makes it show up in Snes9x from 1.62.3, in bsnes and in Supafaust. The tests behind this
and the table of emulators are in `docs/results.md`. Whether a real chip would show it is unknown.

Rules. `tools/mkrom.py`, which builds the file, sees to the last three:

1. **The shared part is used only at `$00-$3F`.** Emulators show other things at `$40-$5F` and `$80-$BF`.
2. **Look for the extra part at `$C0`, then at `$E0`.** Mesen-S has neither. Planned for M6; so far the
   part is only written.
3. Header byte `$FFD5` is `$20` and `$FFD7` is `$0D`. Other values break one emulator or another.
4. The checksum and its complement are right. Supafaust refuses the ROM otherwise.
5. A GSU image never replaces something else. Its bank is `$01` for the tall window and `$03` for the wide one.

Bank `$00` holds the start-up code, the engine's image and the header, `$02` the video data, and `$04`
and up everything else (`engine/cfg/engine.cfg`). Game Pak RAM is 64 KB at `$70`; `engine/include/view.inc`
says what lies where.

## How a picture gets to the screen

- **The GSU writes one byte per pixel into Game Pak RAM**, at x*128 + y in the tall shape and y*128 + x in
  the wide one. It does not use `PLOT`.
- **One DMA per part sends the bytes to the high half of video memory (`$2119`) with VMAIN = `$8C`.**
  Mode 7 takes its map from the low bytes and its pixels from the high ones (nesdev, "Tilemaps").
  `$8C` moves on after each high byte and rotates the lower 10 bits of the address by three (fullsnes), which
  turns our order into tiles of 8x8 pixels. In the wide shape x and y come out swapped, and the Mode 7
  matrix swaps them back.
- **Video memory accepts writes only while the picture is off**: in vertical blanking or when bit 7 of
  INIDISP forces it (nesdev, "PPU registers"). The window and the status bar need 160 lines (tall) or 208
  (wide). The rest is black, and that is where the uploads fit.
- **Tall: 14,336 bytes in one black period.**
- **Wide: 11,264 bytes in two.** The first takes rows 0-39 to a hidden copy, the second takes rows 40-87 and
  switches to that copy, so a half-new picture is never seen.
- **The status bar is Mode 1.** Three interrupts per field, at a line of our choice, do the switching. HDMA and
  NMI are not used (`engine/cpu/video.s`).

## Bus schedule

One picture at 20 pictures a second takes three fields. A field is counted here from the start of its
black period. Scanline 262 is line 0 of the next field, so 285 means line 23.

### Every field

| Lines, tall | Lines, wide | What happens |
|---|---|---|
| 192 | 216 | Interrupt: display off |
| 193-196 | 217-220 | DMA: 544 bytes of sprites from work RAM. No bus of the cartridge is needed |
| 196-285 | 220-258 | Uploads, if there is something to upload. **The CPU holds the RAM bus** |
| up to 291 | up to 267 | Last line at which uploads may end |
| 31 (= 293) | 7 (= 269) | Interrupt: display on, buttons read, sprites prepared |
| 33-160 | 9-184 | The 3D window |
| 160 | 184 | Interrupt: Mode 7 off, status bar on |
| 161-192 | 185-216 | The status bar |

### One picture

Picture 1 is finished and picture 2 is drawn. Measured over 507 pictures in each shape with the scene
(`tests/rom/scene`), whose draw lists come from ROM: there is no 3D geometry yet. The measurement was made
once, with a copy of the scene that writes down the scanline before and after each job; no test repeats it.

| Field | Lines, tall | Lines, wide | GSU | RAM bus | ROM bus |
|---|---|---|---|---|---|
| 1 | 193-197 | 217-221 | stands still | CPU | CPU |
| 1 | 198 | 222 | Picture 1 is handed over. The job for picture 2 starts | GSU | GSU |
| 1 | to 192 | to 216 | draws | GSU | GSU |
| 2 | 196-285 | 220-253 | draws until it needs the RAM. DMA uploads picture 1, in the wide shape rows 0-39 | **CPU** | GSU |
| 2 | from 285 | from 253 | draws on, and is done 403 (tall) or 359 (wide) lines after its start in the median picture, 511 or 475 in 95% | GSU | GSU |
| 2-3 | then | then | stands still | CPU | CPU |
| 3 | 193-196 | 220-258 | usually stands still. Wide: DMA uploads rows 40-87 and shows picture 1 | CPU | CPU |
| 3 | to 192 | to 216 | stands still until the third field is over | CPU | CPU |

- The longest drawing took 654 lines (tall) and 608 (wide), 2.5 and 2.3 fields. In 22 of 507 tall pictures
  and 8 of 507 wide ones the GSU still drew when the black period of field 3 began. In the wide shape that
  upload then borrows the RAM, too.
- **The GSU had a job in 47% (tall) and 43% (wide) of the time.**
- An upload stops the GSU for at most the time it takes: 0.35 of a field per picture in the tall shape and
  0.31 in the wide one (`docs/results.md`).
- The lines 285 and 258 are the latest ever seen in 3,600 fields, and `tests/emu/test_display.py` checks the
  limits 291 and 267.

**Planned, not measured.** The 3D geometry comes with M4. `docs/plan.md` sets its limits: 2.5 fields for a
typical view, 3.2 for a busy one. The forecast in `docs/results.md`, which includes the upload and an
allowance for collision, expects less for a typical view and more for the busiest ones. So in many
pictures the GSU will stand still for part of the three fields, and in busy views not at all. No code may
count on a pause.

### What follows from it

- **Every routine and table that the CPU uses after start-up lives in work RAM.** That holds for all of
  today's code; `engine/cfg/engine.cfg` gives it 48 KB at `$7E2000`. The game logic (M5, planned) must keep
  to it, too, because it will run while the GSU draws.
- **The CPU may read ROM or Game Pak RAM only between `gsu_wait` and the next `gsu_start`**, in the main
  program. Never in an interrupt, which can come in the middle of a job.
- What the GSU needs from the CPU goes to Game Pak RAM before `gsu_start`. During a job it can go only
  through `copy_len`: the next black period then copies it while it has the RAM anyway.
- **What is left of the black periods**, calculated at 165 bytes a line: after a picture upload 6 lines
  (tall) or 9 (wide, second part), so about 1,000 or 1,500 bytes. In the two of three fields in which the
  tall shape uploads no picture, 95 lines or 15,700 bytes. All other changes of video memory, such as
  weapons and the status bar, must fit in there. They are not written yet.
- DMA cannot copy from work RAM to work RAM and cannot cross a bank (nesdev, "DMA registers").
