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
| Illegal bus accesses (bsnes-jg only) | 0 | 0 |

Wide needs two blanking periods per picture, so it can never exceed 30 pictures a second.

## M2: walls, floors and enemies

Pass conditions: at most 11.5 GSU clocks a wall pixel and 400 a wall column, and an enemy at
least 8 rows tall at 8 body-heights. **Met by both shapes; the wide one has no margin on
columns.** `tests/emu/test_draw.py` checks all of it, charging 5 clocks for every Game Pak
RAM byte read, which emulators leave out.

| | Tall, 112x128 | Wide, 128x88 |
|---|---|---|
| Views on the test path that differ from the reference by any byte | 0 of 516 | 0 of 516 |
| Random piece lists that differ | 0 of 150 | 0 of 150 |
| Wrong 3D windows on screen along the path, in each of three emulators | 0 | 0 |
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

The on-screen check leaves out the areas behind the hand-held tool and the sight; hardware
sprites are checked by the M1 test.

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
