# Level format, version 1

What the converter writes and the GSU reads. It is our own design, made for the drawing code in
`engine/gsu` and its limits in `engine/include/draw.inc`. Nothing in it comes from another engine.
What the converter knows about the player's own files is in `docs/input-formats.md`.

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
| Height of a sloping plane at the camera | 1/2,048 unit | 32 bits. It can be far outside of the range of a stored height: up to 8,191 units from its point, at a rise of up to 8 to the east and to the north |
| Depth | unit | walls: see "Limits of a view" |
| Scale s = 4,096 x focal rows / depth | 16.16 | 129 to 32,700 |
| Height that a texture hangs from, less the eye | 1/8 unit | needs 17 bits |
| Height above the eye in a draw list | 1/16 unit, s16 | within 2,047 units; an edge that is farther up or down goes to the command for sloping edges |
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

A pointer whose table is empty is all 0. Slopes, looks and object lists have no count: their pointers
lead to the record with the lowest address, and are all 0 if nothing names one. The header itself is at
any address that leaves it in one bank; whoever loads a level knows where.

## Rooms, 8 bytes each

The table is copied to Game Pak RAM when the level starts. From then on only the copy counts.

| At | Type | Meaning |
|---|---|---|
| 0 | s16 | Height of the floor |
| 2 | s16 | Height of the ceiling |
| 4 | u8 | Floor paint: light in bits 0-2, ramp in bits 4-7 |
| 5 | u8 | Ceiling paint, the same |
| 6 | s8 | Light change, -7 to 7. Added to the light of the room's floor, ceiling, walls and objects; the sum is limited to 0 to 7 |
| 7 | u8 | Flags: bit 0 floor slopes, 1 ceiling slopes, 2 ceiling is sky, 3 floor is water, 4 floor is sky. Bits 2 and 4 may change while the game runs |

- A sky has light 0, whatever its paint and the light change say. Its ramp counts.
- Where the ceiling is not above the floor, the room is shut there and nothing of it is seen.
- Sky and water may slope. A floor is not both sky and water.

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
(y - y0) g_north) / 4,096: the sum of both products is rounded down once, to a multiple of
1/2,048 unit. At every corner of the room the result is within the range of a height. The point is
at most 4,095 units in x and in y from every corner of every room that uses the slope, so that
products of 16 x 16 bits are enough there. Several rooms may share a slope. A slope does not move
with its room.

Two planes that meet at a side can differ by rounding. If at least one of them slopes and they differ by
at most 1/4 unit at both ends of the side, the engine treats them as equal there, and draws no wall
between them. Otherwise it uses both as they are.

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
| 11 | u8 | Light in bits 0-2; of an opening, light of the part below it in bits 3-5; bit 6: the light change of the room does not count here |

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
- **Cut** (1): both pieces belong to the same room, and there is nothing between them. It never blocks:
  bits 13 and 14 are 0.
- **Opening** (2, 3): above it is a wall if the other room's ceiling is lower, below it one if the
  other floor is higher. The opening is what is left between them. Between two sky ceilings there is no
  wall above, and the opening has no upper end: what is behind it can rise above the ceiling of this
  room. A see-through wall in it reaches up to the ceiling of the room that it is seen from. The same
  holds below between two sky floors. Both pieces may belong to the same room.

Kinds 0, 2 and 3 set bits 13 and 14 as the level wants. They count for whoever leaves the side's own piece
there, so partners may differ. A wall blocks both, even if its bits say no. In walls and cuts, bits
3-5 of byte 11 are 0.

## Looks, 6, 12 or 18 bytes each

A look is a row of parts. A wall has one. An opening has two: above, below. A see-through opening has
three: above, below, inside.

| At | Type | Meaning |
|---|---|---|
| 0 | u16 | Texture |
| 2 | u16 | Texture scale; 0 if this part can never be seen |
| 4 | u8 | Texel position down, at the height that it hangs from |
| 5 | u8 | Flags |

A part that can never be seen is six bytes of 0. All others have a scale in its range. A flat picture
always has a texture. If a changing texture has the current word 0 in Game Pak RAM, the parts that
use it are gone: a see-through wall is not drawn and blocks nothing.

Texture:

| Bits | Meaning |
|---|---|
| 0-5 | ROM bank |
| 6-11 | Whole texels, added to the position across. All parts of a side share the rest |
| 12-15 | Slot, 8 to 15: the texture is at address slot x 4,096 |

Flags:

| Bits | Meaning |
|---|---|
| 0-2 | Hangs from: 0 ceiling, 1 floor of its own room; 2 ceiling, 3 floor of the other room; 4 the lower of the two ceilings, 5 the higher of the two floors; 6 the upper edge of the object, always and only in flat pictures |
| 3 | Upside down |
| 4 | Changing texture: bits 0-5 of the texture word, plus 64 x bits 5-7 of these flags, are its number. Bits 6-11 of the word keep their meaning, bits 12-15 are 0 |
| 5-7 | See bit 4; otherwise 0 |

- The heights it hangs from are the ones **stored in the room**, also where the plane slopes.
- At height z the texel row is position down + (height it hangs from - z) x scale, modulo 64. Upside
  down, it is 63 minus the whole part of that.
- The texel column is position across + the whole texels of the part + the share of the texels along,
  modulo 64.
- If a part of six bytes of 0 is seen after all, the plane next to it covers it: the ceiling above an
  opening, the floor below one and on a wall.
- A see-through wall fills its opening. Its texture is stored as see-through (below).
- Along a side there are at most 2 texels per unit, wherever its corners move to; whoever writes a level
  rounds down. Along a flat picture, 32 texels are always allowed. Down, the scale keeps it below 2.
- At a repeat of a texture, up to 2 rows can show another texel column: the next one, or after the last of
  each four columns the first of them.

Sides may share a look. A side may begin at any part of one and reads as many parts as it needs from
there, so a wall can use a part of an opening's look.

## Changing textures, 4 bytes each

A changing texture is one that is animated, or that the game swaps (a switch, a broken window). The
current word of each is in Game Pak RAM. Every pane of glass and every force field has one of its own,
which its two sides share if they show the same texture, so it can go without the others.

| At | Type | Meaning |
|---|---|---|
| 0 | u16 | Texture word of its first picture; bits 6-11 are 0 |
| 2 | u8 | Number of pictures, 1 to 64, in bits 0-6. They lie in slots that follow each other; after slot 15 comes slot 8 of the next bank. Bit 7: they are shown forwards, then backwards, and so on |
| 3 | u8 | Ticks for which each picture is shown, at 30 a second; 0 if only the game changes it, to another one of these pictures (a switch has 2) or to 0 |

## Moving corners, 4 bytes each

x (s16), y (s16): where it is when the level starts. Copied to Game Pak RAM. All sides
that begin there, going from partner to partner around the corner, refer to the same number. A side of
another room that only has the same x and y does not have to. Pieces of different rooms may overlap.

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

The upper edge is above the lower one. The ends of a flat object differ, and its right end is within the
range of a position, too.

The front of a flat object is the side on which someone stands who sees its left end on the left. From
behind, it is seen mirrored.

## Flat pictures, 10 bytes each

A part of a look (6 bytes; hangs from 6, the object's upper edge), then texels along (s16, negative if
mirrored), texel position across at its left end (u8), 0 (u8). The texture is stored as see-through.
The picture may be a part of a 64x64 texture. Then a writer leaves out 1/4 texel at each edge, or
rounding shows a line of what is beside it: 40 texels are 632 along, not 640, from the texel position 1 on.
Even so, rounding can very rarely show what is beside it, at the edge of the picture only: one texel, or, where
the picture is seen so small that a pixel covers more than one, the texels of one pixel.

## Object lists

Object numbers (u16), then `$FFFF`. The order has no meaning. No list is empty or names an object twice.
Pieces may share a list or the end of one.

Seen from above, a flat object is the line between its ends, and one that faces the viewer is the circle
around its middle with half its width as radius. An object is in the list of the piece in which its middle
lies, and of all pieces that are reached from there through cuts and openings that it touches. One shared
point is enough, and heights do not count. It is in no other list, because the engine draws whatever a list
names. The middle may lie up to 3 units behind a wall. In each piece, an object takes the light change
of that piece's room.

An object that is partly in a wall is drawn in front of it if its middle is on the room's side of the
wall. A flat object is cut at the floor and at the ceiling of the room in which it is drawn, but not at a
sky. One that faces the viewer is not cut. Nor is it hidden by a nearer part of the floor or the ceiling
that goes on into its room, from another piece or from another room: the engine paints such a floor or
ceiling only where it ends, so the object is drawn whole. A flat object still shows if it hangs up to
about 0.2 units behind its wall.

What is in the way of what, within a piece, goes by the lines of the objects as seen from above. Of two
flat ones, that is in front which lies on the viewer's side of the other's line, or has the other one
behind its own. One that faces the viewer is in front of a flat one if its middle is on the viewer's side
of that line. For all others the nearer middle counts. Two flat objects that cross each other, or overlap
at the same distance from their wall, have no right order. Nor have two that face the viewer from the same
distance, or three or more of which each hides the next and the last one the first.

## Pictures, 8 bytes each

One table for the whole ROM, not for a level. Whoever loads a level knows where it is and how many
pictures it has.

| At | Type | Meaning |
|---|---|---|
| 0 | u16 | First row in the texture in bits 0-5; slot, 8 to 15, in bits 12-15 |
| 2 | u8 | ROM bank |
| 3 | u8 | First column in the texture |
| 4 | u8 | Columns, 1 to 64 |
| 5 | u8 | Rows, 1 to 64 |
| 6 | u16 | 0; animation comes with M6 |

The picture is stretched over the whole object: its first column at the left edge as the viewer sees it,
or at the right edge if the object is mirrored, its first row at the upper edge. First column + columns and
first row + rows are at most 64.

## Textures, 4,096 bytes each

64 columns of 64 texels, each column from top to bottom, columns from left to right. A texel is ramp x 16
+ step, and its step is 8 (dark) to 15. Light and distance take up to 8 off.

See-through textures and pictures of objects are stored plus 1, and 0 is transparent.

## Colours

The window can show all 256 colours of the console: 16 ramps of 16 steps. It shares them:

| Ramps | Colours | Who |
|---|---|---|
| 0 to 6, 8 to 11 | 0 to 111, 128 to 191 | Textures, floors, ceilings, skies |
| 7 | 112 to 127 | Status bar |
| 12 to 15 | 192 to 255 | Hardware sprites: weapon, crosshair |

In a converted level, step i shows ((i + 1) / 16)^3 of the full colour of its ramp. *Experiment:* the
original's own table of shades darkens almost evenly down to black. With whole steps taken off a texel, the
third power comes closest to that. Over the textures and the light of the six levels its error is 2.4 of
63, and they are 5% darker than the original; with even steps it is 4.3, and they are 37% darker.

## Game Pak RAM

| Address | Bytes | What |
|---|---|---|
| `$C200` | 5,120 | Rooms, 8 bytes each, as in ROM |
| `$F400` | 1,024 | Moving corners, 4 bytes each, as in ROM |
| `$F800` | 512 | Changing textures, u16 each: the current texture word |

What a door, lift, moving wall or lamp may change while the game runs:

| Thing | May change | What must stay true |
|---|---|---|
| Room | both heights, both paints, light change, both sky flags | heights stay in range, also at the corners if it slopes |
| Moving corner | x, y | every piece that uses it stays convex and clockwise |
| Changing texture | the word | it names a stored texture, or is 0 |

Everything else is fixed. In particular the other flags, slopes, links and looks never change. A room
with a moving corner may slope, but its slope stays where it is; the converter makes such rooms level.
A texture stretches with a side whose corner moves.

## What every level keeps to

1. All counts, ranges and "is 0" above hold, and every address points at a whole record of its kind.
   Records do not overlap, but several can name the same one.
2. Every piece is convex and has an area above 0, with its corners clockwise. Any number of corners
   in a row may lie on one line. No side has length 0 or runs back over another one.
3. A side of kind 1, 2 or 3 from A to B has exactly one partner from B to A in the piece that its
   link names. That partner links back. Cuts pair with cuts only; kinds 2 and 3 pair with either.
   The exception is a wall that is seen through from one side: its partner is of kind 0 and links to
   none.
4. Partners share their corners exactly, moving corners by number.
5. The pieces of one room do not overlap.
6. Each side finds as many parts as it needs from the address of its look on. A wall hangs from 0 or 1 only.
7. The start is inside its piece or on its edge, above its floor and below its ceiling.
8. Every object is in the lists that "Object lists" says, and in no other.
9. The rules that stand only in the text above hold, too: on sky and water, slope flags, cuts,
   texels per unit, the point of a slope and computed heights.

## Limits of a view

The engine draws every view, but not always exactly:

- Walls are drawn at depths from 16.1 units (tall) or 9.2 (wide) to 4,064 or 2,322. A nearer wall is
  drawn 2, 4 or 8 times as far away and as large, as long as that leaves its texture scale at 2,048
  or more. So at 1 texel per unit it is exact down to 2.0 (tall) or 1.15 (wide) units. Outside of
  this, the nearest legal scale is used: the outline is right, the texture is not.
- Objects that face the viewer are not drawn if their middle is nearer than 16 units.
- Directions are rounded to 1/4,096 of a turn.
- Where the floor and the ceiling of a room meet inside of a piece, a strip in front of that line can show
  the ceiling where the floor should be.
- On a steep slope the shade can be up to 7 steps wrong, mostly too dark near the horizon, because the
  gradient that is drawn there cannot be moved far enough.
- A draw list has 8 KB; a view has at most 48 things that are drawn later (objects and see-through
  walls) with 640 columns together, and enters at most 256 pieces. What is over a limit is left out,
  and what stays open is filled with one dark colour.

## What the format leaves out

Things of the player's levels that have no place in it:

- Pictures that lie flat on a floor (59 in the six levels, 44 of them block the way)
- Objects that hang upside down and face the viewer (13); they are drawn upright
- A visibility for each room (51% of the rooms have one)
- Rooms that turn for ever; they stand still
- Rooms that slope and move sideways; they are level
- Colour swaps: a swapped texture is stored as a texture of its own

## Levels as text, for tests

`tests/formats/*.txt` hold levels typed by hand. `;` starts a comment that runs to the end of the
line. `@10:8000` says that what follows starts at address `$8000` of bank `$10`. Everything else is bytes, two hexadecimal
digits each, separated by spaces or line ends. Letters may be small. The header is at the first place named.

No byte is named twice, and none lies past the end of its bank. Every byte that is named is in a record.
All others are 0 and in none. The ROM ends with the last bank named. Textures and pictures are left out;
a check of such a level does not ask for them.

## Where the choices come from

| Choice | Reason |
|---|---|
| Limits of scale, texture scale, light, heights in a draw list | `engine/include/draw.inc`; the tests in `tests/emu/test_draw.py` reach them |
| 1/8 unit for heights | One real level spans 5,248 units, which 1/16 does not hold in 16 bits. All 4,916 floors and ceilings of the six levels lie on whole units |
| Slope up to 8 | Steepest one measured: 6 |
| 640 rooms, 2,047 pieces, 32 sides, 256 moving corners | Most measured: 557, 997, 16, 32 |
| Textures hang from the stored height, not from the corner of a sloping wall | Measured: of 52 pairs of neighbouring walls under sloping ceilings, all have the shift that this needs |
| One scale across for all parts of a side | Up to 66 of 9,702 openings would need two; the converter resizes a texture for them |
| 12 bytes for a side | Tried: all corners of a piece first, then links and looks. It would save less than 5% of the 3D work |

With these records the six levels take 352.5 of the 384 KB set aside for them.
