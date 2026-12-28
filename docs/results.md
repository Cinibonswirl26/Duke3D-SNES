# Measured results

Everything here was measured in emulators. Nothing has run on a real console, so
speeds are what the emulators' chip timing predicts, not proof.

## M0: toolchain

- Every Super FX instruction form gives the hand-worked result in three unrelated
  emulators (bsnes-jg, Mesen-S, Mednafen Supafaust): `tests/emu/test_opcodes.py`.
- The data guard catches all 17 planted samples: `tests/unit/test_guard.py`.

## M1: display

Pass condition: 0 torn or wrong pixels over 3,600 fields. **Met in three emulators.**
`tests/emu/test_display.py` compares all 57,344 pixels of every field with a computed picture.

| | Tall, 112x128 | Wide, 128x88 |
|---|---|---|
| Wrong fields out of 3,600, each emulator | 0 | 0 |
| Pictures shown | 1,066 | 993 |
| Fields per picture (drawing time is varied on purpose) | 1-6 | 2-5 |
| Uploads end by scanline (limit) | 285 (291) | 258 (267) |
| Uploads while the GSU was running | 534 | 1,119 |
| Illegal bus accesses (bsnes-jg only, see below) | 0 | 0 |

Wide needs two blanking periods per picture, so it can never exceed 30 pictures a second.

**Correction.** When M1 and M2 were first reported, the count of illegal bus accesses missed
every read by the CPU: the emulator took a shortcut past the check, and only writes were seen.
That is fixed. `tests/emu/test_harness.py` now runs a ROM that breaks the rules 185 times and
expects a count of exactly 185 (the old check found 25). The results above and below were then
measured again and are still 0.

## M2: walls, floors and enemies

Pass conditions: at most 11.5 GSU clocks a wall pixel and 400 a wall column, and an enemy at
least 8 rows tall at 8 body-heights. **Met by both shapes; the wide one has no margin on
columns.** `tests/emu/test_draw.py` checks all of it, charging 5 clocks for every Game Pak
RAM byte read, which emulators leave out.

| | Tall, 112x128 | Wide, 128x88 |
|---|---|---|
| Views on the test path that differ from the reference by any byte | 0 of 516 | 0 of 516 |
| Random piece lists that differ | 0 of 150 | 0 of 150 |
| Wrong fields on screen along the path, in each of three emulators | 0 | 0 |
| Clocks per wall pixel (limit 11.5) | 10.0 | 11.0 |
| Clocks per wall column, average over the path (limit 400) | 390 | 399 |
| ... texture does not repeat, near / far wall | 355 / 340 | 366 / 350 |
| ... repeats once, near / far | 388 / 373 | 400 / 384 |
| ... each further repeat | +66 | +67 |
| Enemy at 8 body-heights, rows x columns of the picture | 16 x 8 | 9 x 8 |
| Fields to draw a view: median, 95%, most | 1.07, 1.41, 1.80 | 1.11, 1.48, 1.86 |
| Longest time the picture upload holds the RAM bus, fields per picture | 0.35 | 0.31 |

20 pictures a second allows 3 fields per picture. Drawing and uploading leave about 1.6 fields
in a typical view and 0.8 in the busiest one for the 3D geometry, which is not written yet: here
the piece lists are prepared on a PC by `tools/portal.py`. **So 20 pictures a second is still a
forecast until M4.**

The on-screen check compares every pixel, with the hand-held tool, the sight and the status bar.

## Changing the window shape while playing

One ROM holds both shapes and Select switches between them. **Pass condition, set for this
change: every field on screen is a whole picture in one shape, or black for exactly as long as
the first upload takes; no picture is left out; every press counts once. Met in three
emulators**, with Select pressed at random moments while random other buttons were held. In the
scene, 113 of the presses came while an earlier change was still under way.

| | Display test | Scene |
|---|---|---|
| Shape changes, all emulators together | 568 | 465 |
| Wrong fields | 0 | 0 |
| Longest time from pressing to the new shape (limit 15 fields) | 12 fields | 9 fields, 0.15 s |
| Black fields: to tall / to wide | 1 / 2 | 1 / 2 |

- The game looks for Select once per picture, so two presses during the same picture count as one.
  Presses at least 6 fields (0.1 s) apart were never lost in the scene.
- Cost: 32 KB of ROM for a second copy of the drawing code and tables, 20 KB of it used. Drawing
  speed did not change.
- The game starts in the wide shape. It does not remember the choice after power-off; that can
  come with saved games.
- **Both shapes must stay inside the speed limits in every later milestone.**
- The test emulator now empties the GSU code cache only when the documentation says so. The
  stock one also does it on every change of program bank, which hid a missing flush.

## How large the ROM can be

The largest cartridges sold for the console held 48 Mbit, 6 MB: Tales of Phantasia (1995) and
Star Ocean (1996). The largest Super FX games held 2 MB. Nintendo's manual (Book II, 2-3-1 to
2-3-4) gives a Super FX cartridge 2 MB that the CPU and the GSU share, and a separate area of up
to 6 MB that **only the CPU can read**. No game used that area.

So a 6 MB cartridge is 2 MB for everything the GSU reads (its code, wall textures, enemies, the
parts of a level it works on) plus 4 MB for the CPU: sound, music, speech, weapon sprites, menus.

What emulators make of the area beyond 2 MB, tested with marked ROMs:

| Emulator core | 4 MB file | 6 MB file |
|---|---|---|
| Mednafen Supafaust | all of it, at `$80-$DF` | all of it, at `$80-$FF` |
| Snes9x (current) | all of it, at `$C0-$FF` | the first 4 MB |
| Snes9x 2005, Mesen-S | first 2 MB only | first 2 MB only |
| Snes9x 2010 | first 2 MB only | does not load |
| bsnes-jg, bsnes-mercury | first 2 MB only | 0-2 and 4-6 MB, and banks `$40-$5F` move |

No emulator behaves exactly as the manual describes, and nobody appears to have measured a real
chip.

## First level statistics

Counts from one owner's own v1.4 GRP (44,348,015 bytes). Numbers only; no content.

| Level | Sectors | Walls | Sprites |
|---|---|---|---|
| E1L1 | 325 | 1,975 | 644 |
| E1L2 | 278 | 1,759 | 834 |
| E1L3 | 478 | 3,050 | 908 |
| E1L4 | 557 | 3,437 | 1,179 |
| E1L5 | 479 | 3,198 | 1,068 |
| E1L6 | 341 | 1,924 | 727 |

The planning guess was 400 sectors, 2,400 walls and 550 sprites, so the converter (M3)
must simplify more than planned. The episode uses 239 different wall and floor textures;
capped at 64x64 they hold 798,732 texels, against a planned texture budget of 458,752.
