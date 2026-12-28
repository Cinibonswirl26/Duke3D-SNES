# Slipway

A shooter engine for the Super Nintendo with a Super FX 2, plus (later) a converter
that lets players build a ROM on their own PC from game files they already own.

**What is in this repository is original.** The engine, the test content and the small
game that will ship with it have their own name, characters, art, maps, sound and music.
The repository contains no Duke Nukem 3D data and never will. The planned converter reads
documented file formats from the player's own copy, on the player's own machine. A ROM
built that way contains someone else's copyrighted data: do not share it.

"Slipway" is a working name.

## Status

Early. See `docs/plan.md` for the milestones and `docs/results.md` for what has been measured.

## Building

Needs `ca65`/`ld65` (package `cc65`), Python 3 with NumPy and Pillow, a C++ compiler, git, curl and unzip.

    make emulators   # once: fetch and build the test emulators outside the repository
    make rom         # build the test ROMs into build/
    make test        # unit tests, then the emulator tests
    make guard       # check that no game data or incompatible code has crept in
    python3 tools/guard/guard.py --install   # run that check before every commit

`build/scene.sfc` is the one to look at: a walk through a small test room. It moves by
itself; **Select** switches between the wide and the tall window at any time.

## Licence

Code: GPL-2.0-or-later (`LICENSE`). Original art, maps and audio under `content/original/`: CC0-1.0.
`tests/harness/shim.cpp` and its patch are GPL-3.0-or-later because they link to an emulator with
that licence; they are test tools and never become part of a ROM. See `docs/provenance.md` before contributing.
