# Files of the player's game, as the converter reads them

The layouts come from public pages of the
[ModdingWiki](https://moddingwiki.shikadi.net/): [GRP](https://moddingwiki.shikadi.net/wiki/GRP_Format),
[ART](https://moddingwiki.shikadi.net/wiki/ART_Format_(Build)),
[MAP](https://moddingwiki.shikadi.net/wiki/MAP_Format_(Build)) and
[palette](https://moddingwiki.shikadi.net/wiki/Duke_Nukem_3D_Palette_Format). No engine source was
opened. What those pages leave open, or get wrong, was found out by experiment on the levels
of one owner's GRP. The experiments are in `converter/internal/rules` and print counts only:

    SLIPWAY_GRP=/path/to/DUKE3D.GRP go test -v ./internal/rules

All numbers are little-endian. "s" is signed, "u" unsigned, then the bits.

## GRP, the archive

12 bytes `KenSilverman`; number of files (u32); for each file 12 bytes of name, filled up with
zeros, and its size (u32). Then the files themselves, one after the other, in the same order.

## ART, the pictures

`TILES000.ART` and the numbers after it, until one is missing. Version 1 (u32); a number of pictures that is not to be trusted (u32); number of the first picture and
of the last (s32 each). Then for all of them the widths (s16), the heights (s16) and the extra words
(u32). Then the texels, a byte each, picture after picture, column after column, each from top to bottom.

| Bits of the extra word | Meaning |
|---|---|
| 0-5 | How many further pictures the animation has |
| 6-7 | 0 none, 1 back and forth, 2 forward, 3 backward |
| 8-15 | Shift of the middle across, signed |
| 16-23 | Shift of the middle up or down, signed |
| 24-27 | Speed |

Colour 255 is transparent. *Experiment:* 231 of 284 pictures of objects and see-through walls hold
it, 2 of 114 on solid walls.

## PALETTE.DAT and LOOKUP.DAT

`PALETTE.DAT`: 256 colours of 3 bytes, red, green, blue, 0 to 63 each. Number of shades (u16). For
each shade 256 bytes: what each colour turns into. Shade 0 is the brightest. A table for translucent
colours follows; it is not used.

`LOOKUP.DAT`: number of swaps (u8); for each its number (u8) and 256 bytes: what each colour turns
into. More palettes follow; they are not used yet.

## MAP, version 7

Header of 20 bytes, number of rooms (u16), rooms, number of walls (u16), walls, number of objects
(u16), objects.

| Header | Type | Meaning |
|---|---|---|
| 0 | s32 | Version, 7 |
| 4, 8, 12 | s32 | Start: x, y, z |
| 16 | s16 | Start: angle |
| 18 | s16 | Start: room |

| Room, 40 bytes | Type | Meaning |
|---|---|---|
| 0, 2 | s16 | First wall, number of walls |
| 4, 8 | s32 | Height of ceiling, of floor |
| 12, 14 | u16 | Bits of ceiling, of floor: 0 sky, 1 slopes; others are not used |
| 16, 18 | s16 | Ceiling: picture, slope |
| 20, 21 | s8, u8 | Ceiling: shade, colour swap |
| 22, 23 | u8 | Ceiling: shift of the picture |
| 24, 26 | s16 | Floor: picture, slope |
| 28, 29 | s8, u8 | Floor: shade, colour swap |
| 30, 31 | u8 | Floor: shift of the picture |
| 32, 33 | u8 | Visibility, which we do not use |
| 34, 36, 38 | s16 | Low tag, high tag, extra: used by the game |

| Wall, 32 bytes | Type | Meaning |
|---|---|---|
| 0, 4 | s32 | x, y where it begins |
| 8 | s16 | The wall that begins where it ends, in the same room |
| 10, 12 | s16 | The same wall seen from the other room, and that room; -1 if solid |
| 14 | u16 | Bits: 0 blocks, 1 lower part looks as on the other side, 2 hangs differently, 3 mirrored, 4 see-through, 5 one-way, 6 blocks shots, 7 translucent, 8 upside down, 9 translucent the other way round |
| 16, 18 | s16 | Picture, picture of the see-through or one-way wall |
| 20, 21 | s8, u8 | Shade, colour swap |
| 22, 23 | u8 | Repeat across, down |
| 24, 25 | u8 | Shift across, down |
| 26, 28, 30 | s16 | Low tag, high tag, extra |

| Object, 44 bytes | Type | Meaning |
|---|---|---|
| 0, 4, 8 | s32 | x, y, z |
| 12 | u16 | Bits: 0 blocks, 1 translucent, 2 mirrored, 3 upside down, 4 flat on a wall, 5 flat on the floor, 6 seen from one side, 7 z is its middle, 8 blocks shots, 9 translucent the other way round, 15 invisible |
| 14 | s16 | Picture |
| 16, 17 | s8, u8 | Shade, colour swap |
| 18, 19 | u8 | Size for collisions, which we do not use |
| 20, 21 | u8 | Repeat across, down |
| 22, 23 | s8 | Shift across, down |
| 24, 26 | s16 | Room, state |
| 28, 30 | s16 | Angle, owner |
| 32, 34, 36 | s16 | Speeds |
| 38, 40, 42 | s16 | Low tag, high tag, extra |

## What the numbers mean

Shares are of the cases where the experiment can tell the meanings apart. Many cases fit none,
because walls were not aligned by hand. The runner-up shows how clear the result is.

| Rule | Fits | Runner-up |
|---|---|---|
| Seen on a map whose y grows downwards, a room's first outline runs clockwise | 98% of 2,458 | |
| 2,048 angles make a turn; 0 is +x, and they turn towards +y | 92% of 611 | 42% |
| A slope of 4,096 is 45 degrees, measured from the room's first wall; the height at that wall is the stored one | 11% of 2,036 | 0.1% |
| Heights: 256 are as long as 16 along x or y, and a positive slope falls towards the right of the first wall (heights grow downwards) | the same test | 0% |
| A wall is 8 x repeat texels long, however long it is, and its shift counts texels | 31% of 3,657 | 6% |
| Mirrored: it runs from its end to its beginning; the shift is added | 36% of 11 | 9% |
| At repeat 8 a texel is 256 high; the shift counts 1/256 of the picture's height | 33% of 734 | 8% |
| A solid wall hangs from its ceiling; with bit 2 from its floor | 99% of 104 | 1% |
| The part above an opening hangs from the other ceiling; with bit 2 from its own | 73% of 143; 92% of 50 | 38%; 12% |
| The part below hangs from the other floor; with bit 2 from its own **ceiling** | 58% of 88; 85% of 46 | 42%; 24% |
| All of them hang from the stored height, also in sloping rooms | 100% of 52 | 0% |
| An object's z is its lower edge, unless bit 7 is set | 99% of 1,330 | |
| At repeat 64, a texel of an object is as large as one of a wall at repeat 8 on 1,024 | 53% of 92 | 2% |

The ModdingWiki says that angle 0 is north. In the levels it is +x.

**Still open:** which way the shift in a picture's extra word moves an object up or down. The levels
do not tell (54% against 46% of 83 cases). It will show when the first converted level is compared
with the original by eye, in M7.

## What the converter does with it

What the game's tags and effects do comes from public guides:
[room tags](https://wiki.eduke32.com/wiki/Sector_Tag_Reference_Guide),
[effects](https://wiki.eduke32.com/wiki/Sector_Effector_Reference_Guide),
[blasts](https://wiki.eduke32.com/wiki/Category:Editing_C-9_Effects),
[tags and effects](https://infosuite.duke4.net/index.php?page=references_tags) and
[special pictures](http://infosuite.duke4.net/index.php?page=references_special_textures).

- **Place.** A level is moved by whole units so that its middle lies at 0.
- **Light** is (shade + 2) / 4, rounded down, 0 to 7.
- **Rooms** are cut into convex pieces. Doors that are stored folded, with walls that lie on each other,
  start 1/64 of their way open or less, so that no piece is empty.
- **Moving walls** must keep every piece convex at five moments of their way, and what turns at three more
  between each two of them. If they do not, the converter tries a way that starts later or stops earlier.
  If that fails too, the door rises instead. Of two movers that are in each other's way, the one whose room
  comes first in the map works, and the other one rises. Two sliding doors that belong together share the
  line where they meet.
- **Rooms that turn for ever** stand still: no fixed set of convex pieces survives a whole turn. Only
  the quarter turn of tag 30 is tried.
- **Rooms that are blown open** are stored open. They start shut, at the height of their effect. A sky
  above them looks like the nearest ordinary ceiling until then.
- **Glass** (pictures 503, 510) and **force fields** (663) become see-through walls that can go. Fields stop
  everything, also where their bits do not say so. Field 230 stops everything and is never drawn.
- **Walls of one room that lie on each other** are left out, and openings lead on through them.
- **One-way walls** with a room behind them are solid and show the second picture.
- **"Lower part looks as on the other side"** takes picture, shade, swap, shift, hanging and upside down
  from the other wall, but repeat and mirroring from its own.
- **See-through parts** hang from the lower of the two ceilings, or with bit 2 from the higher floor.
- **Textures** get sides of 1 to 64 texels, and the transparent texels of a solid one the mean of the rest. All
  parts of a side share one number of texels across, so pictures whose widths do not go together are stretched.
  A wall shows at most 2 texels per unit. Across, a picture that would show more is halved. If the wall is
  at most 8 units long, or the halved picture would be coarser than needed because it is only up to 2.5
  texels per unit, the wall shows a part of the picture instead, at 2 texels per unit. Down, it is halved
  above 2.5 texels per unit and squeezed to 2 below that; it never shows less than 1/8.
- **Kept textures:** at most 224. A colour swap makes a texture of its own. As long as there are more, the one
  that would be missed least is shown by the one most like it: least seen, times how much the two differ.
- **Blasts** move the floor or the ceiling, whichever is nearer to the effect.
- **Objects** use the shift down, their own plus the picture's, but not the shift across. One whose size is 0
  or whose height is out of range is left out.
- **Objects flat on a wall** show their picture without the outer 1/4 texel, because pictures share textures.
- **Left out:** objects flat on the floor, and objects more than 3 units outside of their room. One that is
  nearer goes to the nearest place in its room. Walls within one room, with the same room on both sides, are
  left out too; `slipway stats` counts those that can be seen or block.
