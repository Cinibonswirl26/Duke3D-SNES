# M3 plan: read the player's levels

Status: **done**. Every pass condition is met but one: a few edges are more than 1 pixel off, 1 in 616,000 of the
wall and plane pixels in the real levels. The results are in `docs/results.md`.

M3 makes the converter that turns level and texture data from a player's own GRP into data the
engine can draw. It also makes the exact software model that the 3D code of M4 is checked against.
It does not put a Duke level on the SNES; that is M7.

## What measuring the real levels showed

Two separately written programs measured one owner's v1.4 GRP. They agree on rooms, walls and
objects; their piece counts differ by up to 4% because they split differently. The forecast uses the
second one: 40,000 random standing places per level, random directions, only where the player can
get (it stops at blocking walls and follows lifts and teleporters).

| Level | Walls | Convex pieces | Level data, KB | 20 fps | 15 fps | 20 fps if 3D work costs double | 15 fps, the same |
|---|---|---|---|---|---|---|---|
| E1L1 | 1,975 | 575 | 49 | 91.2% | 99.6% | 78.5% | 96.0% |
| E1L2 | 1,759 | 538 | 47 | 92.5% | 98.7% | 85.6% | 94.1% |
| E1L3 | 3,050 | 833 | 73 | 95.1% | 99.4% | 87.5% | 97.4% |
| E1L4 | 3,437 | 943 | 84 | 95.9% | 99.5% | 92.1% | 97.1% |
| E1L5 | 3,198 | 999 | 80 | 93.1% | 98.1% | 87.3% | 95.1% |
| E1L6 | 1,924 | 502 | 48 | 95.7% | 99.1% | 93.5% | 97.0% |

The shares are the views drawn in time, for the wide shape, which is the slower one. **They were
made before part A and guess the 3D work too low.** The forecast with measured prices is in
`docs/results.md`: 83 to 92% of views at 20 fps and 92 to 98% at 15 fps, depending on how often the
3D code must be loaded into the code cache.

- **Measured:** M2's drawing code, and a trial that adds texture scale and sloping wall edges. The
  trial matched its model in 2,100 random piece lists. The upload adds 0.31 field.
- **Guessed:** the 3D work (120 clocks per piece entered, 130 per side tested, 300 per object in it,
  1,000 per wall, 25,500 per view), 4 clocks more per pixel of a sloped floor, collision (75,000 clocks
  per picture), and that 3 in 10 pieces change the texture scale. All GSU work is raised by 10%.
- **Not counted:** moving enemies, shots and waiting for the CPU.

Level data is an estimate from assumed record sizes.

What this changes:

1. **M2's drawing code cannot show most real walls yet.** 70% need a vertical texture scale that it
   lacks (a power of two is enough for 87% of those), 33% of rooms have a sloped floor or ceiling, 170
   walls are see-through (142) or one-way (28), and 737 objects lie flat on walls. This comes first.
2. **Levels probably need no simplifying for speed.** Lossless joining removes about 1% of the
   walls. The step becomes a fallback that M4 decides on.
3. **No precomputed visibility.** The walk only enters pieces that are in view. It enters the same
   piece two to three times in busy views; M4 should attack that.
4. **The 4 KB draw list is too short** for at least 1 to 3% of views, and 32 objects for up to 8%.
5. Geometry needs about 320 KB for the six levels, objects 62 KB more.
6. 45 of 2,458 rooms do not split cleanly: their outline runs back over itself, mostly at sliding
   or swinging doors that are stored folded. Removing the doubled walls mends 44; the last one has no area.

## Part A: prove the drawing, then fix the formats

Part A has two stops. At each one I show the result before going on.

**A1: scaled and sloping walls.** They decide how the code is laid out, and they cost the most.

1. **Move the engine to banks `$00-$3F`** in 32 KB windows. In a trial, all 516 views of both shapes
   were the same to the pixel and cost the same clocks.
2. **Add texture scale and sloping wall edges** to the GSU code and its Python model. M2's loops fill
   493 of the 512 bytes of code cache, so the code must be laid out anew. The trial tried two ways:

   | Wide shape, clocks | M2 | One cache load | Two cache loads |
   |---|---|---|---|
   | Set up a piece, mixed list | 2,086 | 2,408; 4,332 if the scale changes at every piece | 4,200 |
   | Wall column, average | 409 | 457 | 389 |

   I take one load: set-up matters more than columns. The forecast above uses it. The finished
   code sets up a piece in 1,735 clocks, and a column takes 442 (tall: 1,707 and 439).

**You get:** the measured costs and the forecast run again with them.

**A2: everything else.**

3. **Add** sloped floors and ceilings (shaded, not textured), see-through walls, flat objects on
   walls, mirrored and dense textures. Each needs its own code load; that cost is not measured yet.
4. **`docs/formats.md`**: every record of a level byte by byte; unit, bits and range of every number
   (corner, camera, height, angle, depth, scale, texture position); near and far limits; which fields
   a door, lift or moving wall may change. Each rule names a public document or our own experiment.
   No engine source is opened.

What gets drawn how:

| Thing | Decision |
|---|---|
| See-through wall | kept with its column window, drawn back to front with the objects |
| One-way wall | solid |
| Object flat on a wall | drawn like a see-through wall |
| Object flat on the floor | left out: 59 in the six levels. 44 of them block the way; M5 keeps those for collision |
| Object wider than its piece | listed in every piece it touches; drawn in every opening that shows it, at most once per screen column |
| Sky | M2's gradient; no wall above an opening between two sky rooms |

The walk always enters the nearest opening that is still waiting. In a trial, a depth-first walk
that was cut short lost something nearer than what it drew in 41 of 46 views; this order did so in 1
of 92. At a limit it stops, and the openings still waiting are filled with the room's flat colour.
Space for those fills is kept free, so there is never a crash or a hole.

| Per view | Limit | Real views over it, worst level |
|---|---|---|
| Draw list | 8 KB | 0.60% |
| Objects and see-through walls | 48 | 2.9% (0.7% in the next worst level) |
| Their screen columns, added up | 640 | 0.07% |
| Pieces entered | 256 | 0.35% |
| Openings waiting | 128 | cannot be exceeded: they never share a column |

| Game Pak RAM | Bytes |
|---|---|
| `$0000` variables, saves | 8,192 |
| `$2000` two pictures | 28,672 |
| `$9000` job parameters, column work, object windows | 4,608 |
| `$A200` draw list | 8,192 |
| `$C200` changeable heights and light, 640 rooms | 5,120 |
| `$D600` objects that move or have changed, 352 | 4,224 |
| `$E680` which of them are in which piece | 2,688 |
| `$F100` openings waiting, 128 | 768 |
| `$F400` moved corners 1,024, changing textures 512, broken objects 256, collision 1,280 | 3,072 |

Objects that never change are listed in ROM. Counted: 240 to 466 objects per level can move or
change, so 352 places are too few in E1L2 and E1L5. Breakable objects that are still whole therefore
stay in ROM, with one bit each in RAM that says whether they are gone. That leaves at most 294 per level.
M5 decides the details.

**You get:** a clip of the original demo with slopes, a grate and scaled textures, in both shapes.

## Part B: the converter and the reference

5. **Readers** (Go, standard library only) for GRP, ART, palette and MAP version 7. Script, sound and
   music readers come with the milestones that use them.
6. **`slipway stats DUKE3D.GRP`**: numbers only, on the player's PC, including KB per row of the ROM
   table.
7. **Level builder**, integers only: halve the corner coordinates (272 of 8,088 are odd and move by one unit),
   unfold doors, split into convex pieces, mark everything that can change. Rooms whose walls move
   are checked at five moments of the movement, and at three more between each two of them if they turn;
   where a piece stops being convex, the door rises instead and the converter says so. Rooms that turn for
   ever stand still. Glass and force fields can go. Rooms that are blown open start shut. Starting heights that lifts take from their
   effects are the business of the game code in M5.
8. **Texture and object converter** to the engine's format.
9. **Reference renderer** in Go: walks with only the operations the GSU has, draws, obeys the limits.
10. **View check**: thousands of views per level; names places over a limit.
11. **Six generated original test levels**, made by rules, never by altering a real map.
12. **Checks on GitHub** on every change, without Duke data. `docs/hardware.md`, which also takes the
    bus schedule.

## The ROM: 6 MB file, 4 MB of different data

Snes9x and bsnes each show the program 2 MB beyond the shared 2 MB, but different parts of the file.
So the extra 2 MB is stored twice. One test program read every byte without an error; a second one,
written separately, checked marks in every 32 KB block and found the same places.

| Emulator | Shared 0-2 MB, CPU and GSU | Extra part, CPU |
|---|---|---|
| Snes9x 1.63 and newer | `$00-$3F` | `$E0-$FF` |
| Snes9x 1.62.3 | `$00-$3F` | `$C0-$DF` |
| bsnes, bsnes HD, bsnes-jg, bsnes-mercury | `$00-$3F` | `$C0-$DF` |
| Mednafen Supafaust | `$00-$3F` | `$C0-$DF` |
| Mesen-S | `$00-$3F` | none |
| Snes9x 1.61 and Snes9x 2010 | do not run it | |

Rules: never use `$40-$5F` or `$80-$BF` for the shared part; header bytes `$FFD5` = `$20` and `$FFD7`
= `$0D`, valid checksum pair, checked by the build; look for the extra part at `$C0`, then `$E0`. M3
only writes the file this way. Looking for the extra part comes with sound and weapons in M6.

| Shared 2,048 KB | KB | Extra 2,048 KB | KB |
|---|---|---|---|
| Wall textures up to 64x64: 188, or 224 with animation, 4 KB each | 896 | Effects and speech | 1,024 |
| Broken and switched looks, 16 | 64 | Weapons | 144 |
| Objects placed in the maps, up to 32x32: 404 pictures in 41 textures | 176 | Music | 80 |
| Enemies and boss | 320 | Scripts, object lists, text | 160 |
| Level geometry (352.5 needed so far) | 384 | Screens and menus | 64 |
| Engine and tables, both shapes, and the table of the objects' pictures (1.2) | 160 | | |
| **Free** | **48** | **Free** | **576** |

The shared part is nearly full, and explosions, shots and debris are not counted yet. With
colour swaps and narrow walls counted, the real levels ask for more than 224 wall textures. The
converter keeps those that are seen most and shows 101 others, on 0.8% of all wall, by a similar one.

## Pass conditions

Part A
- Random pieces with every scale, flag and slope match the Python model on the GSU, pixel by pixel.
- A1: setting up a piece costs at most 3,000 clocks, code loading included, averaged over a list that
  mixes solid walls, openings and texture scales as the real levels do. A wall column costs at most
  460 clocks (wide) and 450 (tall), averaged over the M2 path.
- A2: a pixel of a sloped floor costs at most 5 clocks more than a flat one.
- The M1 and M2 tests pass from the new banks, also in Snes9x and bsnes.
- A small Python reader, written only from `docs/formats.md`, reads one hand-made level.

Part B
- Every room with an area, in the six test levels and the six real ones, splits into convex pieces
  with equal area and every opening matched from both sides, also with each mover at its start,
  middle and end. The converter lists every door it had to replace.
- An independent reader written only from `docs/formats.md` rebuilds every wall, opening and texture
  setting of the test levels.
- The Go drawing stage matches the Python model byte for byte. The Go walk is compared with a
  double-precision one over thousands of views: every edge within 1 row and 1 column, no gap, no
  pixel drawn twice by walls and floors.
- The test levels reach at least the largest measured value of rooms (557), walls (3,437), pieces
  (999), walls in one room (81), extent (128,512), sloped rooms (45%), see-through walls (46), and
  hold movers, folded doors and outlines that touch themselves.
- The test levels hold views that go over each limit on its own. The Go model draws them without a
  gap, and nothing outside each table is written.
- 0 crashes in 1,000,000 damaged inputs for each reader.
- Linux, Windows and macOS builds on GitHub give the same bytes.
- By hand, on the owner's data: all six levels fit the ROM table and the limits above.
- The guard also reads Go's saved test inputs, and those come from generated files only.

## Risks

- **The cost of 3D work is known only from a trial program.** A piece of wall costs 2,891 clocks from the
  code cache and 9,848 from ROM. So M4 must cut the 3D code into stages of less than 512 bytes that each
  handle many pieces. If it can only do that per piece, the worst level reaches 20 fps in 77% of views
  and 15 fps in 86%.
- **New drawing features may cost more than allowed.** Part A finds out before anything depends on it.
- **The shared 2 MB is nearly full**, and enemies are only an allowance until they are converted.
- **bsnes blocks every CPU read of ROM while the GSU draws**, also of the extra part. Snes9x does not,
  so testing only there would hide a mistake.
- **The doubled ROM depends on emulators**, not on a real cartridge.
