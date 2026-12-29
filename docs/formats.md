# Level format, version 1

What the converter writes and the GSU reads. It is our own design, made for the drawing code in
`engine/gsu` and its limits in `engine/include/draw.inc`. Nothing in it comes from another engine.
How a player's own level becomes this format is described in `docs/input-formats.md`, which comes
with the converter.

Words: a **room** has one floor, one ceiling and one light. A **piece** is a convex part of a room. A
**side** is one edge of a piece. A **look** says how a side is textured.

## Numbers

All numbers are little-endian. "s" is signed (two's complement), "u" unsigned, then the bits. Bits
are counted from 0, the lowest. Every byte or bit that this document does not give a meaning is 0.

| Number | Type | Unit | Range |
|---|---|---|---|
| Position x, y and height z in a level | s16 | 1/8 unit | -32,768 to 32,767 |
| Angle | u16 | 1/65,536 of a turn | all; 0 is east, 16,384 is north |
| Slope: rise per unit to the east, to the north | s16 | 1/4,096 | -32,767 to 32,767 |
| Texture scale: texels per unit of height | u16 | 1/16,384 | 2,048 to 32,767 |
| Texels along a side | s16 | 1/16 texel | -32,767 to 32,767 |
| Texel position in a texture | u8 | 1/4 texel | 0 to 255 |
| Light | 3 bits | step | 0 (brightest) to 7 |
| Colour ramp | 4 bits | | 0 to 15 |

- One **unit** is the size of a texel at scale 1. x grows to the east, y to the north, z upwards.
- **Pointers** are 4 bytes: address u16 (`$8000`-`$FFFF`), ROM bank u8 (`$00`-`$3F`), 0. Byte *a* of
  bank *b* is at byte *b* x 32,768 + *a* - 32,768 of the ROM file. An **address** alone is a u16; the
  bank is given with the field.
- A **bank** is 32 KB. No table and no list crosses the end of its bank. Tables may lie anywhere and
  in any order, also in the same bank as another level's.

What the engine computes from these (not stored in a level):

| Number | Unit | Limits |
|---|---|---|
| Camera x, y, z | 1/2,048 unit, 24 bits signed | as positions |
| Difference between two positions | 1/8 unit | needs 17 bits |
| Depth | unit | walls: at least 16.1 (tall) or 9.2 (wide), at most 4,064 or 2,322; outside of that the nearest legal scale is used |
| Scale s = 4,096 x focal rows / depth | 16.16 | 129 to 32,700 |
| Height above the eye in a draw list | 1/16 unit, s16 | within 2,047 units. Farther up or down, the edge is outside the picture |
| Horizon | row | 1 to 128 |

Focal rows are 128 (tall) and 73.14 (wide).

## Header, 64 bytes

| At | Type | Meaning |
|---|---|---|
| `$00` | u16 | Version: 1 |
| `$02` | u16 | Number of rooms, 1 to 640 |
| `$04` | u16 | Number of pieces, 1 to 2,047 |
| `$06` | u16 | Number of objects in the object table, 0 to 2,047 |
| `$08` | pointer | Rooms |
| `$0C` | pointer | Planes |
| `$10` | pointer | Pieces |
| `$14` | pointer | Slopes. Only its bank counts; the planes hold the addresses |
| `$18` | pointer | Looks. Only its bank counts; the sides hold the addresses |
| `$1C` | pointer | Objects |
| `$20` | pointer | Object lists. Only its bank counts; the pieces hold the addresses |
| `$24` | pointer | Moving corners |
| `$28` | pointer | Changing textures |
| `$2C` | u16 | Number of moving corners, 0 to 256 |
| `$2E` | u16 | Number of changing textures, 0 to 256 |
| `$30` | s16 x 3 | Start: x, y, z of the eye |
| `$36` | u16 | Start: angle |
| `$38` | u16 | Start: piece |
| `$3A` | 6 bytes | 0 |

A pointer whose table is empty is all 0. The header itself is at any address that leaves it in one
bank; whoever loads a level knows where.

## Rooms, 8 bytes each

The table is copied to Game Pak RAM when the level starts. From then on only the copy counts.

| At | Type | Meaning |
|---|---|---|
| 0 | s16 | Height of the floor |
| 2 | s16 | Height of the ceiling |
| 4 | u8 | Floor paint: light in bits 0-2, ramp in bits 4-7 |
| 5 | u8 | Ceiling paint, the same |
| 6 | s8 | Light change, -7 to 7. Added to the light of the room's floor, ceiling, walls and objects; the sum is limited to 0 to 7 |
| 7 | u8 | Flags: bit 0 floor slopes, 1 ceiling slopes, 2 ceiling is sky, 3 floor is water, 4 floor is sky |

- A sky has light 0, whatever its paint and the light change say. Its ramp counts.
- Where the ceiling is not above the floor, the room is shut there and nothing of it is seen.
- Sky and water do not slope. A floor is not both sky and water.

## Planes, 4 bytes for each room

Address of the slope of its floor (u16), then of its ceiling (u16), in the bank of the slopes; 0 if it
does not slope. The flag in the room and an address other than 0 always go together.

## Slopes, 8 bytes each

| At | Type | Meaning |
|---|---|---|
| 0 | s16 | Rise per unit to the east |
| 2 | s16 | Rise per unit to the north |
| 4 | s16 | x and |
| 6 | s16 | y of a point where the plane has the height stored in the room |

With both rises g in 1/4,096, the height at (x, y) is the room's height + ((x - x0) g_east +
(y - y0) g_north) / 4,096. Several rooms may share a slope.

Two planes that meet at a side can differ by rounding. The engine treats heights that differ by at
most 1/4 unit there as equal, and draws no wall between them.

## Pieces, 8 bytes each

| At | Type | Meaning |
|---|---|---|
| 0 | u16 | Address of its first side |
| 2 | u8 | ROM bank of its sides |
| 3 | u8 | Number of its sides, 3 to 32 |
| 4 | u16 | Its room |
| 6 | u16 | Address of its object list, 0 if it has none |

## Sides, 6 or 12 bytes each

The sides of a piece follow each other clockwise, seen from above. So the piece lies to the right of
someone who walks along them. A side goes from its own corner to the corner of the next side; the last one goes to the
corner of the first.

| At | Type | Meaning |
|---|---|---|
| 0 | s16 | x of its corner; if bit 15 of the link is set, the number of a moving corner |
| 2 | s16 | y of its corner; if bit 15 is set, 0 |
| 4 | u16 | Link |
| | | *A side of kind 1 ends here. All others go on:* |
| 6 | u16 | Address of its look |
| 8 | s16 | Texels along the side, from its corner to the next. Negative: the texture runs backwards, so it is seen mirrored |
| 10 | u8 | Texel position across, at its corner |
| 11 | u8 | Light in bits 0-2 |

Link:

| Bits | Meaning |
|---|---|
| 0-10 | Piece on the other side; 2,047 if none |
| 11-12 | Kind: 0 wall, 1 cut, 2 opening, 3 opening with a see-through wall in it |
| 13 | Blocks whoever walks |
| 14 | Blocks shots |
| 15 | Its corner moves |

- **Wall** (0): solid. Nothing is seen through it, and there is no piece on the other side. A wall
  that can be seen through from one side only is kind 0 on its solid side and kind 2 or 3 on the
  other one.
- **Cut** (1): both pieces belong to the same room, and there is nothing between them. It never blocks.
- **Opening** (2, 3): above it is a wall if the other room's ceiling is lower, below it one if the
  other floor is higher. There is none above between two sky ceilings, and none below between two sky
  floors.

Kinds 0, 2 and 3 set bits 13 and 14 as the level wants. A wall blocks both, even if its bits say no.

## Looks, 6, 12 or 18 bytes each

A look is a row of parts. A wall has one. An opening has two: above, below. A see-through opening has
three: above, below, inside.

| At | Type | Meaning |
|---|---|---|
| 0 | u16 | Texture; 0 if this part can never be seen |
| 2 | u16 | Texture scale |
| 4 | u8 | Texel position down, at the height that it hangs from |
| 5 | u8 | Flags |

Texture:

| Bits | Meaning |
|---|---|
| 0-5 | ROM bank |
| 6-11 | Whole texels, added to the position across. All parts of a side share the rest |
| 12-15 | Slot, 8 to 15: the texture is at address slot x 4,096 |

Flags:

| Bits | Meaning |
|---|---|
| 0-2 | Hangs from: 0 ceiling, 1 floor of its own room; 2 ceiling, 3 floor of the other room; 4 the lower of the two ceilings, 5 the higher of the two floors |
| 3 | Upside down |
| 4 | Changing texture: bits 0-5 of the texture word, plus 64 x bits 5-7 of these flags, are its number. Bits 6-11 of the word keep their meaning, bits 12-15 are 0 |
| 5-7 | See bit 4; otherwise 0 |

- The heights it hangs from are the ones **stored in the room**, also where the plane slopes.
- At height z the texel row is position down + (height it hangs from - z) x scale, modulo 64. Upside
  down, it is 63 minus the whole part of that.
- The texel column is position across + the whole texels of the part + the share of the texels along,
  modulo 64.
- If a part with texture 0 is seen after all, the engine fills it with the ramp of the room's floor.
- A see-through wall fills its opening. Its texture is stored as see-through (below).
- Up to 2 texels per unit are allowed along a side, as well as down.

Sides may share a look, also between walls and openings if the parts at its start fit.

## Changing textures, 4 bytes each

A changing texture is one that is animated, or that the game swaps (a switch, a broken window). The
current word of each is in Game Pak RAM.

| At | Type | Meaning |
|---|---|---|
| 0 | u16 | Texture word of its first picture; bits 6-11 are 0 |
| 2 | u8 | Number of pictures, 1 to 64. They lie in slots that follow each other; after slot 15 comes slot 8 of the next bank |
| 3 | u8 | Ticks for which each picture is shown, at 30 a second; 0 if only the game changes it |

## Moving corners, 4 bytes each

x (s16), y (s16): where it is when the level starts. Copied to Game Pak RAM. Every side that begins
at such a corner refers to the same number.

## Objects, 16 bytes each

Only objects that never change are in this table. Those that move are in Game Pak RAM; their record
comes with M5.

| At | Type | Facing the viewer | Flat |
|---|---|---|---|
| 0 | s16 | x of its middle | x of its left end, seen from its front |
| 2 | s16 | y of its middle | y of its left end |
| 4 | s16 | z of its lower edge | the same |
| 6 | s16 | z of its upper edge | the same |
| 8 | s16 | half its width, above 0 | x of its right end minus x of its left end |
| 10 | s16 | 0 | y of its right end minus y of its left end |
| 12 | u16 | number of its picture | address of its flat picture, in the bank of the looks |
| 14 | u8 | light in bits 0-2 | the same |
| 15 | u8 | flags | flags |

Flags: bit 0 flat, 1 mirrored (only if facing the viewer), 2 seen from its front only (only if flat),
3 blocks whoever walks, 4 blocks shots.

The front of a flat object is the side on which someone stands who sees its left end on the left. From
behind, it is seen mirrored.

## Flat pictures, 10 bytes each

A part of a look (6 bytes; hangs from 6, the object's upper edge), then texels along (s16, negative if
mirrored), texel position across at its left end (u8), 0 (u8). The texture is stored as see-through.
The picture may be a part of a 64x64 texture.

## Object lists

Object numbers (u16), then `$FFFF`. Each piece lists every object that touches it, so one object can
be in several lists. The order has no meaning.

## Pictures, 8 bytes each

One table for the whole ROM, not for a level.

| At | Type | Meaning |
|---|---|---|
| 0 | u16 | First row in the texture in bits 0-5; slot, 8 to 15, in bits 12-15 |
| 2 | u8 | ROM bank |
| 3 | u8 | First column in the texture |
| 4 | u8 | Columns, 1 to 64 |
| 5 | u8 | Rows, 1 to 64 |
| 6 | u16 | 0; animation comes with M6 |

## Textures, 4,096 bytes each

64 columns of 64 texels, each column from top to bottom, columns from left to right. A texel is ramp x 16 + brightness, 8 (dark) to 15.

See-through textures and pictures of objects are stored plus 1, and 0 is transparent. So their ramps
are 0 to 14, or 15 without its brightest step.

## Game Pak RAM

| Address | Bytes | What |
|---|---|---|
| `$C200` | 5,120 | Rooms, 8 bytes each, as in ROM |
| `$F400` | 1,024 | Moving corners, 4 bytes each, as in ROM |
| `$F800` | 512 | Changing textures, u16 each: the current texture word |

What a door, lift, moving wall or lamp may change while the game runs:

| Thing | May change | What must stay true |
|---|---|---|
| Room | both heights, both paints, light change | heights stay in range |
| Moving corner | x, y | every piece that uses it stays convex and clockwise |
| Changing texture | the word | it names a stored texture |

Everything else is fixed. In particular flags, slopes, links and looks never change. A room with a
moving corner does not slope. A texture stretches with a side whose corner moves.

## What every level keeps to

1. All counts, ranges and "is 0" above hold, and every address points at a whole record of its kind.
2. Every piece is convex and has an area above 0, with its corners clockwise. Three corners in a row
   may lie on one line. No side has length 0.
3. A side of kind 1, 2 or 3 from A to B has exactly one partner from B to A in the piece that its
   link names. That partner links back. Cuts pair with cuts, kind 3 with kind 3, kind 2 with kind 2.
   The exception is a wall that is seen through from one side: its partner is of kind 0 and links to
   none.
4. Partners share their corners exactly, moving corners by number.
5. The pieces of one room do not overlap.
6. A look has as many parts as each side that uses it needs. A wall hangs from 0 or 1 only.
7. The start is inside its piece, and between its floor and its ceiling.
8. Every object is in the list of each piece that it touches.

## Levels as text, for tests

`tests/formats/*.txt` hold levels typed by hand. `;` starts a comment that runs to the end of the
line. `@10:8000` says that what follows starts at address `$8000` of bank `$10`. Everything else is bytes, two hexadecimal
digits each, separated by spaces. The header is at the first place named.

## Where the choices come from

| Choice | Reason |
|---|---|
| Limits of scale, texture scale, light, heights in a draw list | `engine/include/draw.inc`; the tests in `tests/emu/test_draw.py` reach them |
| 1/8 unit for heights | One real level spans 5,248 units, which 1/16 does not hold in 16 bits. All 4,916 floors and ceilings of the six levels lie on whole units |
| Slope up to 8 | Steepest one measured: 6 |
| 640 rooms, 2,047 pieces, 32 sides, 256 moving corners | Most measured: 557, 999, 16, 188 |
| Textures hang from the stored height, not from the corner of a sloping wall | Measured: of 52 pairs of neighbouring walls under sloping ceilings, all have the shift that this needs |
| One scale across for all parts of a side | 51 of 9,702 openings would need two; the converter resizes a texture for them |

With these records the six levels take 349 KB of the 352 KB set aside for them.
