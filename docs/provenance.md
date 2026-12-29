# Where code and data may come from

Not legal advice. Have a lawyer review the project before any public release.

| Source | May we use it? |
|---|---|
| Our own work | Yes |
| Duke Nukem 3D **game** source, released 2003 under GPL v2 or later | Yes. Keep the original copyright line, note the change and its date |
| BUILD **engine** source, and anything descended from it | **No.** Its own licence bans commercial use and restricts distribution, which conflicts with the GPL |
| Emulator source (bsnes-jg, Mesen, Mednafen) | Not in ROM or converter code. The test harness patches one, separately |
| Game data: art, maps, sound, music, scripts, quotes, names | **No.** The source release did not cover it. It only ever comes from the player's own files, on their own machine |
| File formats and documented behaviour | Yes, described in our own words |

Rules that follow:

- Renderer, collision and geometry code is written from documented behaviour and our own tests.
- Original content must not imitate characters, art, levels, music or lines from another game.
- Do not attach game files, built ROMs, or pictures of converted levels to issues or pull requests.
- `tools/guard/guard.py` checks file contents before each commit.

## What the converter knows about the game, and from where

- **File formats:** public descriptions, named in `docs/input-formats.md`. What they leave open was settled
  by experiments on the levels of one owner's file, which count how often each possible meaning makes sense
  (`converter/internal/rules`). They print counts only.
- **What tags and effects do** (doors, lifts, moving rooms, explosions, special pictures): public guides for
  people who make levels, linked in the last section of `docs/input-formats.md`, and how the
  levels use them. The code that follows the guides names them (`converter/internal/build`).
- **Numbers of pictures and effects** in the code, such as the picture that stands for glass, are facts
  from the same guides. No picture, level or text of the game is stored.
- **The hardware:** public documents and our own tests, named in `docs/hardware.md`.

So far nothing in the repository derives from the Duke Nukem 3D source, neither from the game's nor from
the engine's. The first is allowed, so this can change with the game logic (M5). A file that takes something
from it must then say so at its top, with the original copyright line, the change and its date.
