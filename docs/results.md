# Measured results

Everything here was measured in emulators. Nothing has run on a real console, so
speeds are what the emulators' chip timing predicts, not proof.

Since M3 the ROM is a 6 MB file and every on-screen test runs in five emulators: bsnes-jg, Mesen-S,
Mednafen Supafaust, and the two that players are most likely to use, Snes9x and bsnes. bsnes is slow
and close kin to bsnes-jg, so it plays a quarter of each test.

## M0: toolchain

- Every Super FX instruction form gives the hand-worked result in three unrelated
  emulators (bsnes-jg, Mesen-S, Mednafen Supafaust): `tests/emu/test_opcodes.py`.
- The data guard catches all 17 planted samples: `tests/unit/test_guard.py`.

## M1: display

Pass condition: 0 torn or wrong pixels over 3,600 fields. **Met in five emulators.**
`tests/emu/test_display.py` compares all 57,344 pixels of every field with a computed picture.

| | Tall, 112x128 | Wide, 128x88 |
|---|---|---|
| Wrong fields out of 3,600 (bsnes: 900), each emulator | 0 | 0 |
| Pictures shown (Snes9x: 822, 778) | 1,066 | 993 |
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

These are the numbers of M2's own code and scene. The next section has those of the code that
replaced it.

Pass conditions: at most 11.5 GSU clocks a wall pixel and 400 a wall column, and an enemy at
least 8 rows tall at 8 body-heights. **The tall shape meets all of them. The wide one misses the
column limit, with 409 clocks.** An earlier version of this page said 399 and 390: the test counted
one row too many for far walls. `tests/emu/test_draw.py` now allows the wide shape 410, so that it
cannot get worse unnoticed, and checks all of it, charging 5 clocks for every Game Pak
RAM byte read, which emulators leave out.

| | Tall, 112x128 | Wide, 128x88 |
|---|---|---|
| Views on the test path that differ from the reference by any byte | 0 of 516 | 0 of 516 |
| Random piece lists that differ | 0 of 150 | 0 of 150 |
| Wrong fields on screen along the path, in each of five emulators | 0 | 0 |
| Clocks per wall pixel (limit 11.5) | 10.0 | 11.0 |
| Clocks per wall column, average over the path (limit 400) | 398 | **409** |
| ... texture does not repeat, near / far wall | 355 / 350 | 366 / 361 |
| ... repeats once, near / far | 388 / 383 | 400 / 395 |
| ... each further repeat | +66 | +67 |
| Enemy at 8 body-heights, rows x columns of the picture | 16 x 8 | 9 x 8 |
| Fields to draw a view: median, 95%, most | 1.07, 1.41, 1.80 | 1.11, 1.48, 1.86 |
| Longest time the picture upload holds the RAM bus, fields per picture | 0.35 | 0.31 |

20 pictures a second allows 3 fields per picture. Drawing and uploading leave about 1.6 fields
in a typical view and 0.8 in the busiest one for the 3D geometry, which is not written yet: here
the draw lists are prepared on a PC by `tools/portal.py`. **So 20 pictures a second is still a
forecast until M4.**

The on-screen check compares every pixel, with the hand-held tool, the sight and the status bar.

## M3, part A: walls and floors as real levels need them

New: any texture scale, sloping wall edges, sloping floors and ceilings, see-through walls, flat
pictures on walls, mirrored and upside-down textures. **All pass conditions met.** The checks run
in `tests/emu/test_draw.py`, `tests/unit/test_portal.py` and `tests/unit/test_things.py`.

| | Tall | Wide | Limit |
|---|---|---|---|
| Views on the path that differ from the reference | 0 of 527 | 0 of 527 | 0 |
| Draw lists that differ: random, every pair of extremes, one kind at a time, crowded | 0 of 948 | 0 of 900 | 0 |
| Wrong fields on screen along the path, in each of five emulators | 0 | 0 | 0 |
| Clocks to set up a piece, average over the mix of the real levels | 1,707 | 1,735 | 3,000 |
| Clocks per wall column, average over the path | 439 | 442 | 450, 460 |
| ... more if its edges slope | +60 | +60 | |
| Clocks per wall pixel | 10 | 11 | 11.5 |
| Clocks more for a pixel of a sloped floor | 0 | 0 | 5 |
| See-through wall: set up / per column / per pixel | 3,342 / 373 / 12 | 3,387 / 384 / 13 | |
| Fields to draw a view: median, 95%, most | 1.13, 1.47, 1.90 | 1.18, 1.54, 1.92 | |

- **What a wall column includes:** its scale and texture position, both edges and one strip of
  texture, without the pixels. Extra strips, floor columns and what a view costs once come on top;
  they are 18 to 20% of a view. So do not multiply the two averages to get the cost of a view.
- **Some textures need a code load of their own** for each piece. Extra clocks, tall / wide: upside
  down 1,918 / 2,012, see-through 2,422 / 2,595, both 2,530 / 2,625, texels 8 rows high or more
  2,213 / 2,254. These were measured before the last changes, which made see-through columns faster.
- **The random lists reach every limit**: 8,192 bytes, 48 things to draw later, 640 columns
  of them, edges at the largest and smallest rows. They also show that nothing outside the picture
  and the engine's own memory is written.
- **1.1 million wall pixels were compared with the exact point their ray hits**, in rooms with
  sloping floors, drawn by the reference renderer, which the GSU matches byte for byte. Edges are
  never a row off, and textures at most half a texel or, in the distance, half a pixel. Objects and
  see-through walls were compared the same way; a picture that faces the viewer can be 1 row off.
- **Where a texture repeats**, up to 2 rows can show another texture column: the next one, or after the
  last of each four columns the first of them.
- **Walls nearer than 16 units (tall) or 9 (wide)** are more than the numbers can express. They are
  drawn a little farther away and larger, with textures up to 6 texels off across and 2 down in the
  tests. Less than 1 unit from a wall whose texture cannot be enlarged it was up to 19. Objects that face
  the viewer are left out when they are nearer than 16 units.
- **Ordering objects** takes 5 comparisons per view on average, 438 in the worst of 3,600 views of the
  real levels.
- **Steep floors have wrong shades near the horizon.** Where the gradient can be moved far enough, every
  pixel is within 1 row of the right one. Where it cannot, 2.8% of the pixels in the real levels are more
  than 1 step of shade off, up to 7 steps, mostly too dark. In the worst level it is 1 pixel in 16.

Separate agents tried to break the code, the tests and these claims, twice. The first time they found
three picture errors: textures drifting by up to 13 texels close to a wall, a wrong last row on over
half of the walls whose texture ends at the floor, and stretches of up to 22 wrong rows at texture
repeats. The ray comparison found a fourth: textures hanging too high or low in sloping rooms. All are
fixed in the numbers above. One agent changed the drawing code in 4,005 single places: 3,665 changes
gave wrong pictures, hung, or did not assemble; 335 make no difference to any picture; the other
5 got past the tests, which now catch them too.

### The level format, checked by reading it

`docs/formats.md` was given to agents who had not seen the code. One wrote a reader from it, one typed
a level by hand, and one held the format against the six real levels. That led to 35 corrections. Now
`tools/level.py`, written from the document alone, finds 0 broken rules in the hand-made level and in
all six converted ones. Of 6,000 random damages inside records it noticed every one that broke a rule.

## M3, part B: the converter and the reference walk

`make test` runs all tests of the project, in about 5 minutes on 4 cores. The levels made by rules
(`converter/internal/made`) reach the largest values measured in the real ones, so nobody needs a game
file for the tests.

| | Result |
|---|---|
| Views of made levels and rooms in which every pixel was compared with its ray, 77 sets of random places | 570,000 |
| ... of the six real levels, 300 per level and shape in each set | 277,200 |
| Gaps, pixels painted twice or never, in all of these | 0 |
| Wall and plane pixels more than 1 pixel off, real levels | 5,755 of 3.5 billion, worst set of one level 1 in 22,000 |
| Object pixels more than 1 pixel off, real levels | 8,544 of 280 million, worst set of one level 1 in 2,600 |
| Wall texels more than 1 texel off, or shades more than 0.1 step; without walls that are too near and the rows at texture repeats | 0 of 2.7 billion |
| Pictures drawn by the emulated GSU from the walk's lists that differ from the reference | 0 of 1,440 |
| Crashes in 1,000,000 damaged inputs for each of the four readers, and 20,000 for the whole converter | 0 |
| Real levels that fit the format and the ROM table | 6 of 6 |
| Colours of the six levels, textures and light together: error, and how much darker than the original | 2.4 of 63, 5% |
| Systems on which GitHub builds the converter, tests it and gets the same bytes from the made levels | Linux on x86-64 and ARM, Windows, macOS |

- **The first version of this table was measured in one set of random places, and the tests passed only
  there.** With other places 11 checks failed. Nearly all of it was the check, not the picture: it did not know
  that an object can show through a floor that goes on, counted edges at the border of the picture as wrong,
  and demanded an order of objects that have none. One fault was real: a wall shorter than 1 unit, seen end
  on, was up to 19% too high or too low, in a single column. It is fixed. `SLIPWAY_SEED` now picks other places.
- **Flat pictures:** 103 of 58 million pixels show what is beside the picture in its texture, each at the edge.
- **Rooms whose floor and ceiling meet:** in a room made for this test, 1 in 31 pixels shows the ceiling where
  the floor should be, in front of the line where they meet.
- **At a limit** the walk stops and fills what is open. That happened in 1 of 200 real views.
- **Doors and other movers:** 32 work in the real levels. 40 would break a piece, so their floor or ceiling
  moves instead: 20 of 23 swinging doors, all 12 turning platforms, all 4 trains, 2 of 10 stretching rooms and
  2 of 15 sliding doors. The 8 halves of parting doors work. `slipway stats` names the rooms.
- **What tests cannot see:** separate agents changed the walk in 218 single places that alter a result, and the
  tests noticed 195. Then the tests were tightened, and now they notice 12 more. In the converter 43 of 50
  were noticed, and 2 more since. What still slips through is mostly rounding.

### Forecast for the real levels, with measured prices

From `tools/forecast.py --views 600` on the owner's file: 1,800 random places per shape where a player can
stand, doors as they are when the level starts.

| | Tall: 20 fps | 15 fps | Wide: 20 fps | 15 fps |
|---|---|---|---|---|
| Earlier forecast, guessed 3D prices | 98% | 99.8% | 97% | 99.7% |
| 3D code always in the GSU's code cache | 92% | 98% | 91% | 98% |
| ... and one code load for each piece entered | 88% | 95% | 87% | 95% |
| ... and two code loads for each piece entered | 84% | 93% | 83% | 92% |

With two loads, the worst level reaches 20 fps in 77% of views (E1L3) and 15 fps in 86% (E1L5). A typical
view takes 1.7 to 1.8 fields, the slowest 5% take 3.9 to 4.7 or more with one or two loads. With every
door open at once, the shares are 1 to 2 points lower.

- **Measured:** drawing. All 7,200 lists, doors shut and open, ran on the emulated GSU, and every
  picture matched the reference.
- **Measured on a trial program, not the real one:** 3D work. A piece of wall takes 2,891 clocks, not
  the 1,000 that were guessed. Run from ROM instead of the code cache it takes 9,848.
- **Still guessed:** sloping edges and planes (about 1,400 clocks each), objects, collision (75,000 clocks
  a picture) and 10% on top of everything. Not counted: moving enemies, shots, waiting for the CPU.
- **What decides it now** is how well the 3D code fits into the 512-byte code cache. That is the first
  question of M4.
- **Sloping edges are common in one level**: 56% of all pieces in E1L5, 4 to 21% in the others.

### Speed in Snes9x

Snes9x does not count GSU clocks. It runs a fixed number of GSU instructions, about 200,000 to
245,000 a field, whatever they cost on the chip. Measured with loops of one kind of instruction:
plain ones run 15% slower than in bsnes-jg, RAM reads 1.9 times and multiplies 2.3 times as fast.
**Whole views of the test path take 5% longer on average than in bsnes-jg with the charge for RAM
reads** (70 views, wide shape, from 9% shorter to 40% longer). So the speeds on this page roughly
hold there too. The 3D geometry has a different mix and must be measured again in M4.

## Changing the window shape while playing

One ROM holds both shapes and Select switches between them. **Pass condition, set for this
change: every field on screen is a whole picture in one shape, or black for exactly as long as
the first upload takes; no picture is left out; every press counts once. Met in five
emulators**, with Select pressed at random moments while random other buttons were held. In the
scene, about 1 in 4 presses came while an earlier change was still under way.

| | Display test | Scene |
|---|---|---|
| Shape changes, all emulators together | 737 | 656 |
| Wrong fields | 0 | 0 |
| Longest time from pressing to the new shape (limit 15 fields) | 15 fields | 9 fields, 0.15 s |
| Black fields: to tall / to wide | 1 / 2 | 1 / 2 |

- The game looks for Select once per picture, so two presses during the same picture count as one.
  Presses at least 6 fields (0.1 s) apart were never lost in the scene.
- **Snes9x can miss a press that lasts a single field** (1/60 s). It ends a field one instruction late
  when a picture upload crosses the end of the picture, and then the buttons of the next field never
  reach the program. Presses of two fields and more always arrive. This is how the emulator divides
  time, so the ROM cannot fix it; nobody taps that briefly.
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

What emulators make of the area beyond 2 MB, tested with marked ROMs. "Extra" is where the CPU
finds data beyond the shared 2 MB:

| Emulator core | 4 MB file | 6 MB file |
|---|---|---|
| Mednafen Supafaust | extra at `$C0-$DF` | 2-4 MB at `$C0-$DF`, 4-6 MB at `$E0-$FF` |
| Snes9x 1.63 and the code of December 2026 | extra at `$E0-$FF` | 2-4 MB at `$E0-$FF`; 4-6 MB nowhere |
| Snes9x 1.62.3 | not tested | 2-4 MB at `$80-$BF`, 4-6 MB at `$C0-$DF` |
| bsnes 115, bsnes HD, bsnes-jg, bsnes-mercury | none | 4-6 MB at `$C0-$DF`; 2-4 MB nowhere |
| Snes9x 2005, Mesen-S | none | none |
| Snes9x 2010 | none | does not load |
| Snes9x 1.61 | not tested | starts without the GSU |

**A 6 MB file that stores the same extra 2 MB at 2-4 MB and again at 4-6 MB therefore works in
Snes9x from 1.62.3, in every bsnes tested and in Supafaust.** One test program read every byte of
both parts, by CPU and by DMA, and the shared part also by the GSU, with no error. A second,
separately written one checked marks in every 32 KB block and found the same places. All of the
emulators show the shared 2 MB at `$00-$3F`. Banks `$40-$5F` move in bsnes with a 6 MB file.

An earlier version of this table said that bsnes can use only 2 MB. That holds for a 4 MB file.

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
has more to handle than planned. All eight `E1` maps together use 239 different wall and floor
textures. These six levels use 188 on walls, or 224 with animation frames: 896 KB in the engine's
format. The forecast of memory is in `docs/m3-plan.md`.
