; SPDX-License-Identifier: GPL-2.0-or-later
; Data shared by the GSU drawing code and whatever prepares its draw list.
;
; A view is a list of commands, nearest piece of wall first. The first word of a
; command is the address of its routine in the drawing code; the routine reads its
; own words and then jumps to the next command. "32" marks a 16.16 number, low word
; first. A piece covers columns x0 to x0+n-1:
;
;   first, one of
;     do_wall    x0 | n << 8; s 32; its step per column 32; u*s/64 32; its step 32
;     do_plain   x0 | n << 8; s 32; its step per column 32     no wall texture
;     do_bare    x0 | n << 8                                   and no flat edge either
;   then the edges, top before bottom. What is left out stays open and undrawn.
;     do_solid        heights of ceiling and floor             a wall without opening
;     do_top          heights of ceiling and opening top
;     do_bottom       heights of opening bottom and floor
;     do_top_lines    the same edges when one of them slopes: row 32, step 32 for
;     do_bottom_lines each of the two
;     do_close        after do_top_lines: a wall without opening
;   then what fills the rows between them, in any order
;     do_ceiling, do_floor   colour | gradient page << 8
;     do_ceiling_slope, do_floor_slope   the same; gradient row at the top of the
;                            picture, 8.8, for x0; its step per column, 8.8. Without a
;                            slope that is 128 - horizon. From 0 to 255 - VIEW_H.
;     do_upper, do_lower     light << LIGHT_SHIFT | whole texels to add to u, 0-63;
;                            v at the eye * 4 << 8 | horizon; K; 2^26/K, at
;                            most 32767; slot << 12 | ROM bank
;     do_flipped, do_masked, do_masked_flipped
;                            the rows to fill: R_UPPER, R_LOWER, or R_OPEN after
;                            do_window; then the same words as do_upper
;
;   do_later   x0 | n << 8; number of bytes that follow, up to and with their do_next.
;              Puts off what follows: do_sprite, or do_window and a piece. The piece may
;              use columns x0 to x0+n-1 and is drawn inside what is open there now. If it
;              fills the rows R_OPEN, it must go up to the last of these columns.
;              It stands before the first command of a piece or after the last one, never
;              inside of a piece, and what it puts off holds no other do_later. What stands
;              first in the list is drawn last, in front of the others.
;   do_next    ends such a part and the whole list: draws the part put off last, and
;              stops when none is left
;   do_window  makes the rows that were open at do_later the open window again
;   do_sprite  a picture that faces the viewer, in all columns of do_later:
;              heights of its top and bottom; s; texels per row, 8.8; texture column
;              at x0, 8.8; its step per column, 8.8; slot << 12 | texture row at the top;
;              shade + 1 | ROM bank << 8
;
; flipped: upside down, texel row 63 - v. masked: texels are stored plus 1, and 0 is
; transparent; so are those of do_sprite.
;
; Heights are relative to the eye, up is positive, times 16. Scale s = 4096 * focal
; rows / depth, so an edge at height H lies hi(H*s) rows above the horizon. K = texels
; per unit of height * 2^14. Rows here are counted from 1. colour = light - ramp * 16,
; subtracted from a texel or gradient value 8-15; textured walls also darken with distance.
;
; What whoever writes the list must keep to. The GSU checks none of it.
;   - n is at least 1, x0+n at most VIEW_W, the horizon 1 to 128.
;   - s from 129 to 32,700, so nothing is nearer than 16.1 units (TALL) or 9.2 (WIDE).
;     K from 2,048 to 32,767. Light 0 to 7. Heights within 2,047 units of the eye.
;   - u*s/64 stays within +-32,767. Count u from the end nearer to the viewer and put whole
;     texels into the offset of do_upper; then up to 2 texels per unit always fit.
;   - v at the eye * 4 is rounded after taking off horizon/256: the drawing code finds the
;     horizon in the bits below it.
;   - A flat edge falls on the exact row rounded up, a sloping one on the row it is given,
;     rounded down. So add 65535/65536 to the rows of sloping edges, and keep them within
;     +-32,767.
;   - A part can be filled only after the edges of the same piece that make it: do_solid
;     makes ceiling, upper and floor; do_top ceiling and upper; do_bottom lower and floor;
;     do_close, after do_top_lines, floor.
;   - The gradient page is the one for the parity of x0.
;   - Texels per row of do_sprite are rounded down so far that the last row still falls
;     inside the picture.
.ifndef DRAW_INC
DRAW_INC = 1

TABLE_BANK  = GSU_BANK          ; the reciprocal and gradient tables sit beside the code

; Each screen column has a record of 16 bytes at COLS + x*16. After the last column of
; a piece, "from" > "to" marks the end of the rows of each part.
COLS        = GSU_WORK+16
R_S         = 0                 ; s
R_U         = 2                 ; u*s/64
R_CEILING   = 4                 ; rows (from, to) of each part, a byte each
R_UPPER     = 6
R_OPEN      = 8                 ; the open window: what a later piece can still fill
R_LOWER     = 10
R_FLOOR     = 12
LIST        = $A200             ; the draw list, up to 8 KB
SPR_STACK   = COLS + 130*16     ; 4 bytes for each do_later, up to 48
SPR_WINDOWS = SPR_STACK + 48*4  ; 2 bytes for each of their columns, up to 640
.assert SPR_WINDOWS + 640*2 <= LIST, error, "the object windows reach into the list"

.ifdef WIDE
LIGHT_SHIFT = 12
.else
LIGHT_SHIFT = 11
.endif

; Short-address variables
V_HOR       = $00               ; horizon row + 1
V_GOFF      = $02               ; (128 - V_HOR) << 8
V_N         = $04               ; columns in this piece
V_CP        = $06               ; its first column record
V_DST       = $08               ; screen address of its first column, row -1
V_LP        = $0A               ; list pointer
V_K         = $0C               ; of the wall part being drawn: K,
V_IK        = $0E               ; 2^26/K,
V_VH        = $10               ; v at the eye and horizon (WIDE),
V_ROWS      = $12               ; and 4 * rows per repeat of the texture in this column
V_SP        = $14               ; sprite stack pointer
V_SW        = $16               ; next free sprite window
S_TOP       = $18
S_BOT       = $1A
S_TEX       = $1C
S_SHADE     = $1E
S_END       = $20

P_VIEW      = GSU_PARAM         ; job parameters: view number
P_FB        = GSU_PARAM+2       ; picture address

; Go on to the next command. r10 = list pointer; every routine starts with INC R10.
.macro next_command
  .byte $1F,$4A                 ; to r15 : ldw (r10)
  .byte $DA                     ; inc r10, in the delay slot
.endmacro
.endif
