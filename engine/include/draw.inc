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
;     do_upper, do_lower     light << LIGHT_SHIFT | whole texels to add to u, 0-63;
;                            v at the eye * 4 << 8 | horizon; K; 2^26/K, at
;                            most 32767; slot << 12 | ROM bank
;
;   do_sprite   see engine/gsu/sprites.gsu
;   do_end      draws the sprites and stops
;
; Heights are relative to the eye, up is positive, times 16. Scale s = 4096 * focal
; rows / depth, so an edge at height H lies hi(H*s) rows above the horizon. K = texels
; per unit of height * 2^14, from 2,048 to 32,767. Rows here are counted from 1.
; colour = light - ramp * 16, subtracted from a texel or gradient value 8-15.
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
SPR_STACK   = COLS + 130*16     ; 4 bytes per visible sprite
SPR_WINDOWS = SPR_STACK + 128   ; 2 bytes per sprite column
LIST        = $A200             ; the draw list, up to 8 KB

.ifdef WIDE
LIGHT_SHIFT = 12
.else
LIGHT_SHIFT = 11
.endif

; Short-address variables
V_HOR       = $00               ; horizon row + 1
V_GOFF      = $02               ; 128 - V_HOR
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
