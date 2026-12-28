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

So far nothing in the repository derives from the Duke Nukem 3D source.
