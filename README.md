# Slipway

A shooter engine for the Super Nintendo with a Super FX 2, and a converter that is to let players
build a ROM on their own PC from game files they already own.

**What is in this repository is original.** The engine, the test content and the small
game that will ship with it have their own name, characters, art, maps, sound and music.
The repository contains no Duke Nukem 3D data and never will. The converter reads
documented file formats from the player's own copy, on the player's own machine. A ROM
built that way contains someone else's copyrighted data: do not share it.

"Slipway" is a working name.

## Status

There is no game yet, and nothing has run on a real console: all results come from emulators.

| Works | Missing |
|---|---|
| A picture on screen without torn frames, in two window shapes that Select switches | 3D geometry on the console. The scene that you can watch shows views prepared on a PC |
| Drawing on the GSU: textured walls, sloping floors, see-through walls, objects | Walking, doors, enemies, weapons, sound, saving |
| Reading the player's file and converting the first six levels in memory; numbers about them | **Writing a ROM from the player's file.** There is no command for it yet |
| A reference renderer on the PC that walks the converted levels the way the GSU will | |

`docs/plan.md` has the milestones, `docs/results.md` what has been measured, and `docs/hardware.md` what
to know about the console before changing the engine. `docs/formats.md` describes the level format, and
`docs/input-formats.md` the files that are read.

## Numbers about your own game file

Needs Go 1.24 or newer and nothing else. Its tests pass on Windows, macOS and Linux. With a real game file
it has run on Linux only.

    cd converter
    go build ./cmd/slipway
    ./slipway stats /path/to/DUKE3D.GRP

On Windows the last line starts with `.\slipway.exe`. The program prints how large the levels get in the
engine, what is changed or left out, which doors do not open as in the original, and how many views go
over a limit. It prints only numbers and writes no file. `./slipway help` lists the options.

## Building the test ROMs

Needs `ca65`/`ld65` (package `cc65`) and Python 3 with NumPy and Pillow. The tests also need Go, and the
emulators a C++ compiler, git, curl, unzip and Linux on x86-64.

    make emulators   # once: fetch and build the test emulators outside the repository
    make rom         # build the test ROMs into build/
    make test        # all tests, with the emulator tests; takes minutes
    make guard       # check that no game data or incompatible code has crept in
    python3 tools/guard/guard.py --install   # run that check before every commit

`build/scene.sfc` is the one to look at: a walk through a small test room. It moves by
itself; **Select** switches between the wide and the tall window at any time.

## Tests

No test needs a commercial game. The levels in them are made by rules (`converter/internal/made`).

    cd converter
    go test ./...                                    # the converter alone; needs only Go
    SLIPWAY_GRP=/path/to/DUKE3D.GRP go test ./...    # the same, and your own levels

With `SLIPWAY_GRP`, more tests run on your own file. They print counts only and store nothing.
Without it they skip themselves.

The places from which the tests look are random but always the same. `SLIPWAY_SEED=2` and other numbers give
other places. Anyone who changes how the view is made should try at least 10.

If you change what the converter makes, `TestSameBytes` fails. If the change was meant, store the new
hashes: `go test ./internal/made -run SameBytes -update`, in `converter/`.

GitHub runs these checks on every push and pull request (`.github/workflows/checks.yml`):

- the converter's tests on Linux (x86-64 and ARM), Windows and macOS, and that it makes the same bytes on all;
- on Linux the guard, the Python tests, the ROMs, and the emulator tests.

Once a week, each reader of files gets 1,000,000 damaged inputs and the whole converter 20,000
(`.github/workflows/weekly.yml`). Of the five emulators, only bsnes-jg is a fixed version. The others are
the newest nightly builds at the time when GitHub last fetched them, so a failure there can come from a
new emulator.

## Licence

Code: GPL-2.0-or-later (`LICENSE`). Original art, maps and audio under `content/original/`: CC0-1.0.
`tests/harness/shim.cpp` and its patch are GPL-3.0-or-later because they link to an emulator with
that licence; they are test tools and never become part of a ROM. See `docs/provenance.md` before contributing.
