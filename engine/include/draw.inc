; SPDX-License-Identifier: GPL-2.0-or-later
; Data shared by the GSU drawing code and whatever prepares its piece list.
;
; A view is a list of pieces, nearest first. A wall piece covers columns
; x0..x0+n-1 and holds what the column loops need. Heights are relative to the
; eye, up is positive, times 16. Scale s = 4096 * focal rows / depth, so an edge
; at height H lies hi(H*s) rows above the horizon.
;
;   word  0      1 = wall piece, $8000 = sprite, 0 = end of list
;   word  1      x0 | n << 8
;   wall: 2-3    s (16.16)
;         4      s step per column, low half
;         5-8    heights: ceiling, opening top, opening bottom, floor
;                (a solid wall has opening top = floor; a ceiling that continues
;                into the next sector unchanged is given as 32767, no ceiling)
;         9      s step, high half
;        10      ceiling: colour | gradient page << 8, or 0 = none
;        11      floor: the same
;        12      0 = no wall texture: the piece ends here
;        13-16   u*s/32 (16.16) and its step per column
;        17-19   wall above the opening: slot << 12 | ROM bank (0 = none and no
;                more words); light << 10 | u offset * 16; v at the eye * 4 << 8 | horizon
;        20-22   wall below the opening, the same
;   sprite: see engine/gsu/sprites.gsu
;
; colour = light - ramp * 16, subtracted from a texel or gradient value 8-15.
.ifndef DRAW_INC
DRAW_INC = 1

TABLE_BANK  = GSU_BANK          ; the reciprocal and gradient tables sit beside the code

COLS        = GSU_WORK+16       ; 16 bytes per column, see draw.gsu
SPR_STACK   = COLS + 130*16     ; 4 bytes per visible sprite
SPR_WINDOWS = SPR_STACK + 128   ; 2 bytes per sprite column
LIST        = $A200             ; the piece list, up to 4 KB

; Short-address variables
V_HOR       = $00               ; horizon row + 1
V_GOFF      = $02               ; 128 - V_HOR
V_N         = $04               ; columns in this piece
V_CP        = $06               ; its first column record
V_DST       = $08               ; screen address of its first column, row -1
V_LP        = $0A               ; list pointer
V_RET       = $0C
V_VH        = $0E
V_SP        = $12               ; sprite stack pointer
V_SW        = $14               ; next free sprite window
S_TOP       = $16
S_BOT       = $18
S_TEX       = $1A
S_SHADE     = $1C
S_END       = $1E

P_VIEW      = GSU_PARAM         ; job parameters: view number
P_FB        = GSU_PARAM+2       ; picture address
.endif
