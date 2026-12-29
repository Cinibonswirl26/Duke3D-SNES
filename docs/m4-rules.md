# M4: exact rules for the 3D view

Status: **proposal, belongs to `docs/m4-plan.md`.** Step 0 puts these rules into the Go reference and into
`docs/formats.md`. From then on those two count, and this file goes away.

A trial in Go follows them, and the numbers in the plan come from it. It is kept in [`m4-trial`](m4-trial/README.md).
It differs in four things: it lacks the 8 more bits for the direction of short sides (they change 3 of 100 pictures, by
12 pixels on average), the full queue and the limit of sloping planes, neither of which any counted picture reaches,
and it does not need flat objects first in the lists. The count of the work, the choice of the next entry, the joining
and the limit of 512 columns were written a second time, from words alone. That gave the same picture in all of 225,600
views, and no pixel was left out or drawn twice.

The rules replace "nearest first by generations", the 8 KB list and the 256 pieces of today's reference. All of
them decide what the picture shows, even the sizes: another batch size joins other openings.

**Words.** A side of a piece is a *wall*, a *cut* (border of two pieces of one room), an *opening* (to another
room) or a *see-through wall* in an opening. An opening *waits* while its piece is not entered yet. *Depth* is
the distance along the direction of view.

A cut in view leads on like an opening: in sections 1, 4, 5 and 6 it waits, is joined, counts 48 and can be left out
just the same. Only the test for shut openings (section 2) is never made for it.

## 1. Queue

An entry has 6 bytes: piece with a bit for "see-through" (16 bits), first column, column after the last, and the
depth of the nearer end of its side (16 bits with sign, 1/2 unit, rounded down). There are 64 places. The columns
of entries never overlap.

1. The entry with the smallest depth comes first. While the work is 6,300 or more (section 4), it is the one with the
   most columns, whether they are open or not. This is asked anew before each piece: if the sum falls below 6,300 when
   a batch is done, the nearest comes first again. Of equal ones it is the older, the one that came earlier. The
   openings and cuts of a piece come into the queue from left to right. An entry whose turn it was, but whose piece no
   longer fits into the batch, keeps its place.
2. If none of its columns was open at the start of the batch, it is dropped. That happens when its turn comes, not
   earlier.
3. A new opening into a piece that already waits, whose columns touch those of that entry, is not added but
   widens it. The depth and the place of the entry stay; the bit for "see-through" is set if either has it. If two
   entries touch it, the younger one is widened.
4. If all places are taken, a new opening is *left out* like one that the limit of work leaves out. Its record
   says so and keeps its depth. While fewer than 32 places are free, every cut gets a record, too, for this.

## 2. Shut openings

An opening is shut if floor and ceiling of both rooms are level, the rooms share no open sky above or below, and
the lower of the two ceilings is not above the higher of the two floors. It is tested before it is queued or
joined; cuts are never tested.

Nobody enters a shut opening. So its side draws its own floor and ceiling up to it, also where they would go on
into the next room, and a see-through wall in it is not drawn. Nothing fills a gap there. So its upper and its
lower edge use the same kind of command: if one needs lines, both do. (Otherwise the two round the same height
differently, and in 1 of some 30,000 views from close by a few pixels stay unpainted.)

## 3. Batch

A batch enters pieces until 16 sides that are no cuts are in view, or nothing waits. It ends before a piece if

- it has 32 pieces, or
- the records so far + min(sides of the piece, columns of the entry) + its flat objects are more than 48, or
- it is not the first piece, and the objects in the lists of the batch and of this piece are more than 85, or
- more than 40 sloping planes are in use, or
- the sides in view that are no cuts have 512 columns together, or more. This and the 16 sides no longer count
  once the work has reached 7,100: then everything that waits is left out in the same batch.

There is one record for each side in view that is no cut, one for each cut in view if the piece has objects,
and one for each flat object in its list. The converter refuses a piece whose sides and flat objects are
more than 48; the most today is 40.

If one piece alone has more than 85 objects in view, the later ones of its list are left out.

Sloping planes are the floor and the ceiling, if they slope, of each room that the batch entered or sees behind a side
in view, each room once. The converter refuses a piece that could need more than 24 alone; the most today is 17. A left
out opening needs up to 2 more: if more than 62 are in use, the batch ends, and the opening waits for the next one. (At
most 24 of the 64 places were used in all pictures counted. The trial has no such limit; step 0 adds it.)

## 4. Limit of work

The walk counts its work in units of 100 clocks, as a sum without sign of 16 bits. Every addition stops at 65,535.
The weights are fitted to a list of prices that is partly guessed. **Stop 1 fits them again to measured prices.**
What is counted, and when, stays.

**When a piece is entered,** so that the test before the next piece sees it:

- 2 for each column of each side in view that is no cut, inside the opening; shut openings and closed columns count
- 48 for each opening that gets a new place in the queue, also through cuts; not for the first one of a view, and
  not for one that widens another
- 4 for each object in the list of the piece, seen or not
- for an entry with the bit for "see-through": the open pixels in all its columns, as the last batch left them.
  They are added up for the batch, times 3/16, rounded down once: 3 x (P >> 4) + (3 x (P & 15) >> 4)

**When a batch is done,** so for the next one:

- 24 for each texture command in the wall list, and 2 for each of its columns
- 24 for each command with lines in the wall list, also if its planes are level and only a number did not fit
- 48 for each thing that is put off, and 8 for each of its columns; not for one that found no place
- half of the comparisons of two objects, added up for the batch, rounded down once. They are counted in this loop:
  take the objects of a piece that are in view, in the order of its list. Compare each of the others in turn, from
  number 2 on to the last one, with the one that is first at that moment; if their columns overlap and the other one
  is nearer, swap the two. Repeat whole rounds until one changes nothing, but not more often than there are objects.
  Then the first one is done, and the rest is a new list. Each pair that is looked at counts, also if the columns do
  not overlap

**Only for the batch at work:** 64 for each side in view that is no cut. It is taken off again when the batch is
done, because its textures are known then. So the sum can fall.

**Before each piece,** in this order:

1. Choose the entry (section 1).
2. If none of its columns is open, drop it and choose again.
3. If the work has reached **7,100**, and this is not the first piece of the view, leave it out (section 5). That
   adds no work, so all others that wait follow, and the view ends with this batch.
4. Otherwise see whether the batch ends (section 3). If not, enter the piece.

While the work is 6,300 or more, the widest entry comes first, so that the last pieces fill as much of the picture as
they can. That halves the pictures of which more than a quarter is plain. If FIND has no room for it, the nearest entry
goes on coming first; the same weights and the same limit hold then, too.

The two numbers belong together. If the limit is lowered to 6,000, 5,200 takes the place of 6,300; all numbers for 6,000
in the plan were counted that way. Without a limit neither counts, and the nearest entry always comes first.

## 5. What a left out opening shows

Floor, ceiling and sky of the room behind, as usual, and one flat wall.

- **Place:** at d = twice the depth in the entry, but at least 1,024, both in 1/2 unit; 2 x depth needs 16 bits
  without sign. The scale is about 8,192 x focal rows / d, kept within 129 to 32,700, and the same in all columns. Exact
  is `norm(FocalY).times(inverse(norm(d))).at(-3)`, with the table of reciprocals and one step of correction, and
  FocalY = focal rows x 65,536 (8,388,608 tall, 4,793,490 wide). For d = 1,024 it is 1,023 (tall) or 585 (wide).
- **Height:** from the floor to the ceiling of that room. Where the floor is higher, the lower edge counts for both.
- **Colour:** the mean colour of the walls of the room, a new byte for each room: ramp in bits 4-7, step 8 to 15
  in bits 0-3. It is made darker by the shade of its distance and the light change of the room, together 0
  to 8 steps, but not below step 0.
- **How:** cut at the ceiling, fill the ceiling, cut at the floor, fill what is left as a ceiling with a new gradient
  page that has step 15 everywhere (512 bytes for each shape), fill the floor. Each cut uses lines if a plane slopes
  or a number does not fit. DECIDE makes the commands after those of all pieces of the batch, in the order in which
  the openings were left out. One without an open column is skipped.

Nothing else of that piece is drawn in these columns, nor what lies behind it, objects included. Other pieces of the
same room are drawn as usual.

## 6. Order

1. Piece by piece, as entered. First the objects of the piece, the nearest first; then its sides from left to
   right, each in parts from left to right. After each part comes its see-through wall. Left out openings are last.
   A part without an open column is skipped together with its see-through wall: it makes no commands and takes no
   place. Open is what was open when the wall list was last drawn.
2. Objects and see-through walls are *put off*: 48 places, 640 columns together. In a batch, all objects get their
   places before all see-through walls. What finds no place is left out.
3. Objects are tested against the rows that are open at the start of the batch. An object in the lists of
   several pieces is drawn once in each column.
4. The wall list has 2,048 bytes; the 2 bytes of the end mark always count as used. It is drawn and begun again before a
   side if fewer than 106 bytes for each part of it are free, before a put-off command if fewer than 6 are, before the
   fill of a piece without a side in view if fewer than 10 are, and before a far wall if fewer than 160 are.
5. After the last batch the put-off things are drawn, the last one first.

There is no limit for the commands or the pieces of a whole view any more.

## 7. Numbers

This list names the widths and what is new, not every formula. The exact arithmetic is that of the trial, in `walk.go`,
`enter.go` and `things.go`. Step 0 takes it over and adds the 8 more bits for short sides.

- **Way between two places** (viewer to corner, object or point of a slope; corner to corner; object to
  corner): 16 bits each, 1/8 unit. If x or y needs more, both are halved and the way is marked. A
  turned corner always has its full size again: 32 bits, 1/131,072 unit.
- **Seen from inside:** from.y x to.x - from.x x to.y is above 0, in whole 1/8 units. Only if neither way is halved,
  and the result without its sign is not larger than |x| + |y| of the side, the fraction f of the viewer's place
  (1/2,048 unit) counts, too: then 256 x result - (f.y x side.x - f.x x side.y) must be above 0. In the first piece of
  a view exactly 0 counts as inside, too.
- **Direction of a side:** 8 more bits if it is shorter than 16 units in x and in y (as in the reference now).
- **Scale of a side:** the scale in its first column in view, and a step for each column. 32 bits, 12 behind the
  point, or fewer if it would not fit. A part of a side has 16.16.
- **Texture:** counted from the nearer end of the *part*, so from its first or its last column. The share of the
  side to the left of a column has 16 bits, at most +-32,767.
- **A part or picture of one column** has step 0.
- **Upper edge of an opening:** if the ceiling behind is not lower than the own one at either end of the part, the own
  ceiling counts for both lines, as the floor does already. (Beside a long wall that is seen end on, the scale can
  run past the end of the wall and below zero. Then the two lines change places and leave a gap. Today's reference
  has this fault, too: in 1 of some 40,000 views from less than 1/30 unit beside a wall.)
- **Planes:** two level ones are compared by height only; if one slopes, by their rows on the side. Rows stay
  within +-32,000, the height of a sloping plane above the eye within +-2^30 (1/2,048 unit).
- **Wide products:** 37 bits for the distance times the length of a line with all of the viewer's place (LINE),
  and 39 bits for the height that a texture hangs from, less the eye, times the scale of the texture (LOOK).

These numbers change the reference. In 8 of 10 views some pixels show another texel of the same surface, 0.3 to 0.9%
of all pixels. An edge moves by one pixel in 0.003%.

## 8. Level format, version 2

- The mean wall colour of each room: a table of its own, one byte for each room, with its pointer in the free bytes of
  the header (`$3A`). It is the mean (red, green, blue) of the textures of all walls and of the steps above and below
  openings in the room, weighted by length x height. Changing textures and see-through walls do not count. Of this the
  nearest colour of a ramp is taken, step 8 to 15, and made darker by the mean light of these walls and steps,
  weighted alike, but not below step 8. A room without walls takes the mean of the whole level.
- Each object list begins with 2 bytes: number of flat objects, number of all, one byte each. Flat ones come first, and
  `$FFFF` still ends the list. Pieces may share whole lists only. The converter refuses a list of more than 255 objects;
  the longest today has 119.

Both together are 5.2 KB for the six levels: 357.7 of 384 KB.

## 9. Memory

| At | Table | Size | Bytes |
|---|---|---|---|
| `$A200-$C1FF` | Wall list. Before DECIDE begins, it holds the objects found in the batch, 85 of 24 bytes | | 2,048 |
| | Things put off: the commands | 48 of 56 | 2,688 |
| | Records of the batch: walls, openings, flat objects | 48 of 64 | 3,072 |
| | Openings that wait | 64 of 6 | 384 |
| `$F100-$F3FF` | Pieces of the batch | 32 of 16 | 512 |
| | Things put off: columns and object number | 48 of 4 | 192 |
| | free | | 64 |
| `$9100-$93FF` | Sloping planes of the batch, in the unused part of the job parameters | 64 of 12 | 768 |

One include file describes every record. The assembler checks it, and the Go test reads it.
