# M4 plan: the console draws the 3D view itself

Status: **waiting for the owner's approval.** Nothing of it is built. All speeds below are forecasts.

Today a program on the PC decides what is in view and writes a draw list; the GSU only draws it. In M4 the GSU does
both. The result is a ROM in which you move at eye height through the original test levels. Solid walls and shut
doors stop you; steps, objects and gravity come with M5. A level from your own file on the console stays M7. Until
then I check your levels in the emulator only, and report counts.

The first half of this page is for deciding. The second half is for building. The exact rules are in
[`m4-rules.md`](m4-rules.md), and the trial behind the numbers is in [`m4-trial`](m4-trial/README.md).

## How fast

One field is one screen refresh, 1/60 second. 3 fields for a picture are 20 pictures a second, 4 are 15. A picture
costs its upload (0.35 field tall, 0.31 wide) and the clocks of the GSU / 356,746, with 5 clocks for every byte read
from RAM. M4 has to stay within these limits:

| Fields for a picture, tall / wide | Limit | Forecast | If all guessed prices are 1.5 times too low |
|---|---|---|---|
| Random places in your levels: the middle one | 2.5 | 1.51 / 1.47 | 1.61 / 1.56 |
| ... 95% of them | 3.2 | 2.81 / 2.83 | 3.10 / 3.13 |
| Walks that begin in the busiest places: 95% of the pictures | 3.5 | 3.24 / 3.15 | **3.65 / 3.55** |
| The slowest of 1.1 million pictures in your levels | 4.2 | 3.89 / 3.81 | **4.37 / 4.41** |

"Your levels" are the six of the first episode, with the doors as they are at the start. Only the last row also holds
79,000 pictures with every door open and 11,000 with other eye heights; without them it is 3.83 / 3.74 and 4.37 / 4.28.
A program that searches for the worst places found pictures with 4.03 / 3.87 fields, so there is little room to spare.

**If the guesses are 1.5 times too low, two of the four limits break** (bold). Then the limit of work, which the next
chapter explains, goes down from 7,100 to 6,000. All four hold again (3.25 / 3.14 and 4.12 / 3.87 in the last two rows),
but more is left out. The prices from the trial programs can be too low, too. If they are 1.3 times too low as well,
three of the four limits break with 7,100, and with 6,000 all four hold, but only just (3.16 / 3.11, 3.44 / 3.32 and
4.18 / 4.11).

**The finished game is slower**, because it also needs the GSU for collision. With 75,000 clocks for that and 10% on
top, both guessed:

| Pictures a second in the game, tall / wide | 20 or more | 15 or more |
|---|---|---|
| Random places | 91% / 91% | 99.8% / 99.9% |
| Ordinary walks | 93% / 92% | 99.8% / 99.9% |
| Walks that begin in the busiest places | **75% / 75%** | 99.3% / 99.7% |

In the slowest level, the fifth, busy walks reach 20 in 61% / 62%, in the first in 68% / 70%. The slowest picture takes
4.5 / 4.4 fields; it stays for 5, so 12 pictures a second. If the guesses are 1.5 times too low, busy walks reach 20
in 68% / 69% and 15 in 91% / 93%. Moving enemies, shots and waiting for the main processor are not in there. M4 prints
these numbers, but does not promise them.

**Where the numbers come from.** *Counted* with a model of the final rules: how many pieces, walls and objects each
view has, in 1.7 million pictures. *Measured on the emulated GSU:* the drawing, two thirds of the clocks on average
and half in slow views. 38,000 pictures were drawn there, among them the slowest of each set; for the others the
time is computed from what they draw. *From trial programs that are not complete:* finding what is in view, and the
arithmetic of walls. *Guessed:* objects, slopes and the choice of wall parts, 16% of the clocks on average and 25%
in slow views.

## What you give up

Without a limit the slowest pictures would take 6.44 / 6.47 fields. So the walk through the rooms counts its work.
When it reaches the limit, no more parts of rooms are entered. What is still open then shows the floor and the ceiling
of the room there and one flat wall in the mean colour of that room's walls. Mostly it is a room of which another part
is drawn in detail; in about 2 of 100 pictures of busy walks it is the room you stand in.

**This is not only about far things.** In busy places it looks like this:

- In 5 / 6 of 100 pictures a plain wall stands behind an opening closer than 512 units, less than two seconds of
  walking away.
- **Everything that stands in a left out part of a room, or behind it, is missing, too, enemies and items included.**
  5.5 / 7.6 of 100 pictures miss at least one object that would be seen. In most of them only 1 or 2 columns of it would
  be seen; in 1.3 / 2.5 of 100 it is 3 or more. Flat pictures are not counted.
- Parts switch between detailed and plain while you walk. Of the 1,200 pictures of a minute, 140 / 160 have such a
  switch. In 41 / 51 of them more than 1% of the picture changes clearly, in 4 / 5 more than a tenth.

| Of 100 pictures, tall / wide | Random places | Ordinary walks | Walks that begin in the busiest places |
|---|---|---|---|
| something is left out and one sees a clear change | 1.1 / 1.8 | 0.4 / 0.7 | **5.3 / 7.2** |
| more than a quarter of the picture is plain | 0.2 / 0.3 | 0.2 / 0.2 | 1.2 / 1.5 |
| an object seen in 3 columns or more is missing | 0.4 / 0.7 | 0.2 / 0.4 | 1.3 / 2.5 |

"Clear" means that more than 1% of the pixels have a clearly different colour. Most of it is in two of the six
levels, the fifth and the sixth: there 12 to 17 of 100 pictures of a busy walk change clearly. In the third it is
6 / 8, in the other three at most 2.3. In the worst single walk it is 37 / 45 of 100.

The clip shows it in a made-up level, in the wide shape and in real time: each side gets a new picture only when the
console would have it ready. The way is chosen to be hard. Without the limit 24 of 100 pictures there are slower than
15 a second, in the busy walks of your levels 7. Clear changes are about twice as frequent there. Missing objects can
hardly be seen in it.

**The choice is yours.** What the limit buys in the walks that begin in the busiest places, forecast for the game, of
100 pictures, tall / wide:

| | No limit | 7,100 | 6,000 |
|---|---|---|---|
| 20 pictures a second or more | 75 / 75 | 75 / 75 | 76 / 78 |
| slower than 15 a second | 6 / 7 | 0.7 / 0.3 | under 0.1 |
| slowest picture, in fields | 7.3 / 7.3 | 4.4 / 4.3 | 4.1 / 4.0 |
| pictures with a clear change | none | 5.3 / 7.2 | 11 / 13 |
| *If the guesses are 1.5 times too low:* slower than 15 | 12 / 13 | 9 / 7 | 0.7 / 0.2 |
| ... slowest picture, in fields | 8.4 / 8.5 | 4.9 / 4.9 | 4.7 / 4.5 |

So the limit does not make busy places faster in general. Without it 5 / 6 of 100 pictures in busy walks run at 12 a
second, and 1 of 100 at 7.5 to 10. With 7,100, 0.7 / 0.3 run at 12 and none is slower. The price is 5 / 7 of 100
pictures in which one sees that something is missing.

**I recommend a limit, and to begin with 7,100.** I expect a drop to disturb aiming more than a plain wall. That is my
opinion; nobody has tried it in play. If the guesses turn out too low, 7,100 no longer takes the pictures at 12 a
second away, and 6,000 becomes the better number. Stop 1 shows which case it is, and you get the numbers then.

If you would rather see everything, M4 works without a limit, too. Then the third and the fourth limit of the first
table and the speed condition for the made levels are given up. The limit is two numbers in the source (the limit, and
the point from which the widest opening comes first), so you can also change your mind after you have walked through
the ROM at Stop 2.

The game rules must know about it: an enemy that is not drawn because of the limit must not shoot you. That is
decided in M5 or M6.

*Tried and dropped:* showing left out parts dark (as many clear changes, but stronger ones), a limit that follows
the last picture, leaving out narrow openings, always taking the nearest room first (twice as many pictures with
large plain parts), a table of what can be seen from where (up to 431 KB for 0.08 field).

## What changes against the first plan

- "Typical", "busy" and "cap" now have a meaning: the first, second and fourth row of the first table.
  The third row is new: walks that begin in the busiest places may take 3.5 fields, not 3.2. With 7,100 they would miss
  3.2 in the tall shape (3.24 / 3.15); with 6,000 they would keep it (2.91 / 2.81).
- The old way out, to halve all limits, is gone. It hardly helps the slow views. The list under "If a step fails"
  takes its place.
- Levels are not simplified for speed. The limit of work does that job.
- Today's reference draws the same convex piece again and again: 61% of the pieces in busy views had been entered
  before. Now openings that lead into the same piece and touch become one. That halves the pieces near the 95% view,
  and changes how the texture of a joined wall is rounded (0.2% of the pixels).

---

## How the work is cut up

The GSU runs fast only from its 512-byte code cache, and loading that costs about 2,700 clocks. So the 3D code is cut
into stages of at most 512 bytes that each handle a whole batch: it takes pieces until 16 walls and openings are in
view (at most 28 were seen; together with flat pictures there is room for 48). A view has 1.7 batches on average and
3.6 near the 95% view. This works because openings that wait at the same time never share a screen column.

| Stage | What it does |
|---|---|
| 0 MOVE | finds the piece the camera is in, from the last one on, and refuses a step through a solid side |
| 1 FIND | takes openings from the queue, enters pieces, turns corners, finds the sides in view, counts the work |
| 2 SLOPES | heights of sloping planes, only if there are any |
| 3 OBJECTS A | finds the objects in view; flat ones go on as walls do |
| 4 LINE | columns and scales of walls |
| 5 CUTS | splits walls whose scale leaves its range |
| 6 OBJECTS B | order of the objects, and what hides them |
| 7 DECIDE | which parts of a wall are seen, colours, see-through walls, far walls |
| 8 EDGES | sloping edges, only if there are any |
| 9 MAP | texture mapping |
| 10 LOOK | which texture, how bright |
| 11 DRAW | today's code, with a start that keeps the open columns and a command that ends a batch |

After the last batch, objects and see-through walls are drawn, the farthest first.

**Memory.** M4 uses `$A200-$C1FF` and `$F100-$F3FF` of the Game Pak RAM and 768 bytes of the job parameters at
`$9100`. The rest belongs to the pictures and to M5, which gets exactly what was planned for it. Of all pictures
counted:

| Table | Places | Most used, your levels / made levels |
|---|---|---|
| Wall list; drawn and begun again when full | 2,048 bytes | 1918 / 1628 |
| Things drawn later | 48, 640 columns | 48 / 48 things, 401 / 531 columns; what finds no place is left out, as today |
| Walls, openings and flat pictures of a batch | 48 | 48 / 48; a batch ends before it is too full |
| Openings that wait | 64 | 22 / 22 |
| Pieces of a batch | 32 | 32 / 32 |
| Objects found in a batch | 85 | 74 / 85 |
| Sloping planes of a batch | 64 | 24 / 20 |

**Changes of the level format.** One byte for each room with the mean colour of its walls, and a 2-byte head for each
list of objects: 5.2 KB for all six levels, 357.7 of 384 KB. The converter refuses a piece with more than 48 sides
and flat pictures; the most today is 40.

## Order of work

The dearest and least certain parts come first. "Near the 95% view" is the average of the views between 94 and 96% of
all random views of the six levels, all seeds together.

| Step | What | Goes on only if |
|---|---|---|
| 0 | The rules in the Go reference and `docs/formats.md`; one file that describes all records; the new level format in the converter | with joining and the limit switched off, batches change no pixel in any view in which nothing is left out for want of a place; all tests against exact rays pass with at least 10 seeds, no tolerance is raised, and the wrong pixels of all seeds together are at most 5% more than today; no pixel stays unpainted, also from right beside a shut door and right beside a long wall |
| 1 | MOVE and FIND, complete, with both queue loops, the work count and moving corners. What later stages leave behind comes from the reference | the same records as the reference in every test view; near the 95% view at most 215,000 clocks (forecast 170,000 / 167,000); 1 million random steps never leave the level |
| 2 | Trial of the object stages | with input from the reference, the same objects, order and parts as the reference in every test view; near the 95% view at most 125,000 clocks (forecast 82,000 / 78,000) |
| 3 | Trial of SLOPES and EDGES | with input from the reference, the same edges as the reference in every test view; at most 2,700 clocks for a command with two sloping edges (forecast 1,360) |
| **Stop 1** | The weights of the work limit are fitted again, now to measured prices, with at least 5 sets of walks and 5 of random places, in your levels and in the made ones, for fitting, as many fresh ones for checking, and a new search for the slowest places. A price counts as measured only if its stage gave the right result. You get the numbers, and I say whether M4 will hold its limits | the limits of the first table hold with what is still guessed 1.5 times dearer |
| 4 | LINE, CUTS, DECIDE, MAP, LOOK, DRAW for level rooms | list and picture equal to the reference in all made views without slopes, objects and see-through walls, with the limit of work switched off in both |
| 5 | Slopes, skies, water, objects, see-through walls, half-open doors, changing textures | the same, in all made levels, the limit still switched off in both |
| 6 | The limit of work with the far wall, and every table when it is full; pieces with 86 and with 255 objects; the converter refuses 256 | the same with the limit switched on, one below and one above every limit |
| 7 | The ROM, and the proof below | the pass conditions |
| **Stop 2** | You get the ROM, a clip from the console code and the table of times | your approval of M5 |

Each number is a limit for its part alone: one part at its limit, with the others as forecast, still keeps the slowest
picture within 4.2 fields. All three at their limits together would not (4.4 / 4.5). After every step the measured price
goes into the forecast. Work goes on if the limits of the first table hold with the other prices as forecast, and, with
the limit of work at 6,000, also with those still guessed 1.5 times dearer. (At 7,100 this second test would fail after
step 1 even if every forecast is right.)

**If a step fails**, in this order, and each only after asking you:

1. A lower limit of work: 6,000, with the widest opening first from 5,200.
2. At most 48 objects in view for each piece. That matters only if objects cost twice the guess. A lower limit of work
   does not help then (the slowest picture stays at 4.87 / 4.56 fields). The cap alone takes it to 4.5 / 4.4, and
   together with the limit of 6,000 to 4.1 / 4.2. 3 / 5 of 10,000 busy pictures lose an object.
3. The front end in two stages. A trial exists, but it is not complete and has errors in large levels. It cannot take
   the nearest opening first, so the rules would change again, and it is about 0.7 field slower in busy views.
4. Far walls without texture.
5. Higher limits: 95% of the busy pictures in 3.7 fields. Then about 60 to 67 of 100 pictures of busy walks still come
   at 20 a second in the game (today's forecast: 75), and 11 to 16 of 100 come slower than 15.

## Pass conditions

- **Equal:** the draw list and the picture are equal to the reference, byte for byte, in all made levels and in 3,600
  real views in each shape with two seeds; also with doors half open and fully open, moved corners, a viewer exactly
  on a side, textures that are gone, and random eye heights and horizons.
- **Speed:** the limits of the first table hold on the emulated GSU, with seeds that were never used for fitting. The
  slowest pictures of each set are drawn, not computed. Of the made levels, whose fifth one is built to be too much
  for any engine, at most 1 of 1,000 pictures takes more than 4.2 fields and none more than 5.
- **What is left out:** clear changes in at most 2.5% of the random places, 2% of the pictures of ordinary walks and
  9% of the walks that begin in busy places, counted over at least 5 fresh sets of each kind together, each shape for
  itself. With the limit at 6,000 it is 5%, 3.5% and 16%. If the limit has to go below 6,000, these numbers go to you
  first.
- **Tests that notice:** every stage is tested alone against the reference, with random and extreme input. In each
  stage every instruction is changed once. At least 95% of the changes are noticed; each one that is not is
  explained or gets a test.
- **Emulators:** on a recorded path with one input for each picture, the ROM shows the same pictures in Snes9x, bsnes,
  bsnes HD, Mednafen and Mesen-S. Snes9x is timed, too, on the same path: the middle picture at most 2.5 fields, 95%
  at most 3.2.
- Every stage fits in 512 bytes, or runs its rare parts from ROM. Nothing outside M4's tables is written. Interrupts
  keep running while the GSU works.
- GitHub checks all of this without game data, except your levels.

## What M5 gets

A camera that follows any place, angle, height and horizon; doors, lifts and corners that move when the game changes
the tables in RAM; textures that change; a stage that knows which piece a point is in. Open for M5: the starting
heights that lifts take from their effects, 44 flat objects that block the way, one bit for each thing that can break,
and what the game does with things that are not drawn.

## Risks

- **The limit is fitted to guesses.** Two versions held in the views they were fitted to and broke in others (up to
  4.7 and 5.4 fields, both in made levels). This is the third. It was attacked with fresh seeds and a search for the
  slowest places. That search still finds places in your levels with 4.6 / 4.5 fields if the guesses are 1.5 times too
  low. Stop 1 fits it again.
- **FIND may not fit.** The trial already has 528 bytes (tall) and 514 (wide), plus 451 that run from ROM, and finds
  the right sides in only 57 of 64 test views. It still lacks the queue, the work count, the choice of the widest
  opening, the test for shut openings before they wait, the limits of a batch, records for cuts, and moving and far
  corners. How many bytes these need is not known. If the queue runs from ROM, that costs about 0.03 field near the
  95% view. If the choice of the widest does not fit, the nearest goes on coming first; the limits hold then, too.
- **Objects may cost more than guessed.** At twice the guess single pictures take up to 4.87 / 4.56 fields. Step 2
  finds out before most of the code exists.
- **The memory tables are full:** 64 bytes are free.
- **No real console.** The clocks come from emulators, with a surcharge for RAM that no emulator counts.
