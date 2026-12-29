# Plan

## Context

You want Duke Nukem 3D running on a SNES with a Super FX 2, a full episode in scope, with players building the ROM on their own PC from their own legally obtained `DUKE3D.GRP`. The repo is empty, so everything is new.

**What I will and won't make.** I am not recreating Duke Nukem 3D's content. Everything I author is original: engine, name, hero, enemies, art, maps, sound and music. Separately, the converter reads the documented file formats and works on the GRP the user supplies. No Duke data goes in the repo, releases, CI or screenshots.

**Your answers:** emulator-only testing, full episode, local builds. The GRP was given as v1.5, but the file supplied later is **v1.4** (44,348,015 bytes, CRC-32 F514A6AC), so v1.4 is now the first target.

**Feasible, but not yet proven.** All speeds below are calculated from documented chip timings. Nothing has run yet. Comparable shipped games ran at about 10-15 fps.

## What you'd get

- 3D view with a 32-line status bar; weapon and crosshair drawn sharp, as hardware sprites
- Forecast: **20 fps quiet, 15 in combat, 12 worst case**
- Kept: arbitrary wall angles, varying heights, doors, lifts, switches, keys, secrets, teleporters, water, jump/crouch/look, jetpack, breakables, one mid-level save
- Simplified: walls at most 64x64 textures, flat shaded floors, shaded slopes, fewer enemy angles, fewer sounds, simplified maps
- Dropped: mirrors, live camera monitors, room-over-room, multiplayer, cutscenes

The GRP is about 7 times larger than the 6 MB ROM limit, and most of it must fit the 2 MB the GSU can read, so heavy reduction is unavoidable. How much each level loses is unknown until the converter's `stats` command runs on your GRP.

## Architecture

**Display.** The GSU draws plain bytes, column by column, into Game Pak RAM. DMA with VMAIN `$8C` rearranges them into Mode 7 pixels for free, avoiding slow `PLOT` columns. The status bar is Mode 1, switched mid-screen by interrupts. Two window shapes come from one engine:

| Shape | On screen | Trade-off |
|---|---|---|
| 112x128 | 224x128 | Sharper; distant enemies nearly twice as tall; whole frame uploads in one blank |
| 128x88 (at start-up) | 256x176 | Larger and blockier; split upload |

The player switches between them at any time with Select.

**Work split**
- **GSU:** portal walk, walls, floors, sprites, and also collision, line of sight and hitscan. The CPU can't read ROM while the GSU owns it, and wall data doesn't fit in WRAM.
- **65816:** game logic at 30 Hz, running entirely from WRAM. Camera and movers interpolate between ticks to avoid judder.
- **SPC700:** 5 music voices, 3 effect voices, streamed speech.

**Converter.** Go, standard library only: one program per operating system with the engine embedded, so players install nothing else. `slipway build --grp DUKE3D.GRP --out game.sfc`. It parses GRP/ART/MAP/palette/CON/VOC/MIDI, simplifies, precomputes visibility, compiles CON scripts to bytecode, and fails with a clear message when a level is over budget.

**Hard limits**

| Resource | Limit | Notes |
|---|---|---|
| ROM the GSU can read | 2,048 KB | With everything in here: 448 textures, 320 enemies, 336 levels (6 x 56), 288 effects/speech, 144 weapons, 160 engine, 352 other incl. 64 reserve |
| ROM only the CPU can read | 2,048 KB | Sound, speech, music, weapons, menus. Stored twice in the 6 MB file, because emulators show different parts. The new split is in `docs/m3-plan.md` |
| Game Pak RAM | 64 KB, battery | 112x128 leaves 1,344 bytes spare with a 64-entry draw list |
| Resident CPU code | 48 KB | Tightest limit; checked in CI |
| CPU per tick | about 77,700 cycles | Start with 16 awake actors |

## Licensing rules

- Repo code: GPL-2.0-or-later. Original content: CC0.
- Game logic may derive from the released GPL game files, keeping their copyright lines.
- **Never copy the BUILD engine.** Its separate licence bans commercial use, which conflicts with the GPL. Renderer, collision and geometry code are written from documented behaviour and tests.
- The GPL release does not cover art, maps, sound, music or CON scripts. Those only ever come from the user's GRP.
- A built ROM contains Duke data, so nobody may share it. The converter and boot screen say so.
- Neutral names: `Slipway` (engine) and `Tidebreak Station` (original game) are placeholders. I recommend renaming the repo before any public release, and having a lawyer review it. This is not legal advice.

## Files to create

```
engine/cpu/*.s       boot, irq, gsujobs, tick, player, weapons, sectors, actors, script, hud, menu, save
engine/gsu/*.gsu     walk, setup, walls, floors, sprites, collide
engine/spc/driver.spc
engine/cfg/engine.cfg, engine/include/abi.inc
tools/xas/           small GSU + SPC700 assembler front end for ca65 (ca65 supports neither chip)
tools/guard/         blocks GRPs, ROMs and extracted data from commits
converter/cmd/slipway/, converter/internal/{grp,art,mapv7,palette,con,voc,midi,cells,pvs,bytecode,brr,seq,link,spec}/
content/original/gen/   generators for all original art, maps, audio and scripts
tests/{unit,fuzz,bench,golden,replays,harness}/
docs/{hardware,formats,input-formats,provenance,results}.md
```
Nothing exists yet to reuse. `converter/internal/spec` is a reference renderer in Go that the GSU output is checked against.

## Milestones

Speed limits below charge 5 extra cycles per GSU RAM byte read, because emulators charge none.

| # | Deliverable | Pass test |
|---|---|---|
| **M0** | Repo skeleton, guard, `xas`, bootable ROM, headless emulator harness | Every GSU opcode form agrees in two emulators; guard catches all planted samples |
| **M1** | Display test: moving pattern, both window shapes, status bar, 40 sprites | 0 torn or wrong pixels over 3,600 fields |
| **M2** | Textured columns with graded floors, original art | At most 11.5 cycles per wall pixel and 400 per column; enemy at least 8 rows tall at 8 body-heights. **You pick the window shape from screenshots** |
| **M3** | Converter parsers, `stats`, map splitting, visibility, reference renderer, generated six-level stress pack | Identical output on repeat builds; no crashes in 1M fuzz inputs. You can run `stats` on your GRP (numbers only) |
| **M4** | Full 3D geometry on the GSU | At most 2.5 / 3.2 / 4.2 fields (typical / busy / cap); output matches the reference exactly |
| **M5** | Walkable world: collision, doors, lifts, switches, script interpreter | At most 70K CPU cycles per tick; GSU collision at most 50K per tick; 0 wall escapes in 1M moves; even motion |
| **M6** | **First playable original level:** 3 enemies, 3 weapons, status bar, sound, exit, save | Scripted input finishes it; 95% of frames within 4 fields. Main go/no-go |
| **M7** | One level from your GRP, built on your PC | Converts, loads, walkable, inside limits |
| **M8** | All systems: 6 weapons, 5 enemies, water, moving sectors, menus, automap, music | Test room per effect type; you can finish the M7 level |
| **M9** | Boss, level flow, original pack with boss arena | Original pack finishes start to end by replay; saves survive 100 random power cuts |
| **M10** | Six-level episode from your GRP | At most 6 MB; every level finishable; 10-hour soak with no overrun |
| **M11** | Release: docs, matching source, "emulator-tested only" label | Clean build from a fresh checkout |

**Order matters.** M1, M2 and M4 can each kill or change the design, so they come before any game code.

**Fallbacks**
- M1 fails: a 216x128 tiled view drawn through `PLOT`, which first needs its own memory budget.
- M4 fails (over 3.5 fields typical): halve the per-view limits.
- M5 fails (over 77K cycles): fewer active enemies.

**Approving this plan starts M0-M2 only.** I stop there with screenshots and measured numbers. Each later stage gets its own detailed plan, based on those results.

## Main risks

1. **3D geometry cost is an estimate.** It's the biggest unknown; M4 settles it.
2. **Emulator timing isn't exact.** With no hardware test, real-console speed stays unproven.
3. **Your levels may exceed the limits.** `stats` at M3 tells us before we depend on them.
4. **Picture may look too coarse.** You decide at M2, before art formats are fixed.
5. **CPU margin is about 10%** even with 16 active enemies.

## Verification

- `make test`: assembler, parser, bytecode and linker unit tests, plus every GSU routine against `spec` with random inputs
- `make rom && make golden`: builds the original pack, runs it headless in bsnes-jg (patched to charge RAM reads) with MesenCE as a second check, and compares raw framebuffers
- `make replay`: scripted playthroughs with game state hashed every 30 ticks
- `make bench`: fixed camera paths; fails on a regression over 3%
- `make guard`: runs on commit and in CI; every binary must be reproducible from a generator in the repo
- CI never needs Duke data. Tests with your GRP run only on your PC.

**M0 setup:** `apt-get install cc65` (2.19); emulator sources from GitLab, pinned by SHA-256 and cached outside the repo. Work goes on branch `claude/relaxed-goodall-ajrred`.

## Changes since approval

- First GRP target is v1.4, not v1.5 (see above).
- Measured level sizes exceed the planning guess of 400 sectors, 2,400 walls and 550 sprites; see `docs/results.md`.
- The SPC700 half of `xas` moves from M0 to the first milestone that needs sound (M6).
- The second emulator is a cached libretro build of Mesen-S, with Mednafen as a third, instead of MesenCE built from source.
- M1 is checked in five emulators, not just one.
- Both window shapes stay, and the player switches in game. Each later speed limit applies to both.
- The ROM limit is the largest size sold during the console's life, 6 MB, instead of 2 MB. The GSU
  can still read only 2 MB. The game must run in Snes9x and bsnes. Both show 2 MB more to the CPU,
  but different parts of the file, so that part is stored twice: 4 MB of different data.
- M3 has its own plan, `docs/m3-plan.md`. It adds missing drawing features first, and drops map
  simplification (now a fallback) and precomputed visibility.
