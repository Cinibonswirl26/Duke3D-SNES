; SPDX-License-Identifier: GPL-2.0-or-later
; The 3D window, in its two shapes, and the memory it uses. The player can change
; shape at any time, so CPU code reads the current one from work RAM (see
; engine/cpu/video.s). GSU code is assembled once for each shape, with -D TALL or
; -D WIDE; only then do the VIEW_ names below exist.
;
; TALL  112x128 source pixels, each 2 wide and 1 high on screen: 224x128
;       Drawn column by column: address = x*128 + y.
;       The whole picture uploads in one blanking period.
; WIDE  128x88 source pixels, each 2x2 on screen: 256x176
;       Address = y*128 + x. VRAM holds rows 0-39 twice and rows 40-87 once.
;       Blank 1 uploads rows 0-39 to the hidden copy; blank 2 uploads rows 40-87
;       and switches copies, so no half-updated picture is ever shown.
;
; Either way VMAIN's 10-bit rotation puts the bytes in Mode 7 tile order. In WIDE
; the tiles come out with X and Y swapped, and the matrix swaps them back.
.ifndef VIEW_INC
VIEW_INC = 1

SHAPE_TALL     = 0
SHAPE_WIDE     = 1
SHAPE_DEFAULT  = SHAPE_WIDE

TALL_W         = 112
TALL_H         = 128
TALL_LINES     = 128
TALL_TOP       = 33             ; first scanline of the window
TALL_SIZE      = TALL_W*TALL_H
TALL_GSU_BANK  = $01

WIDE_W         = 128
WIDE_H         = 88
WIDE_LINES     = 176
WIDE_TOP       = 9
WIDE_SIZE      = WIDE_W*WIDE_H
WIDE_SPLIT     = 40             ; rows held twice
WIDE_GSU_BANK  = $03

.ifdef TALL
VIEW_W      = TALL_W
VIEW_H      = TALL_H
STEP_X      = 128
STEP_Y      = 1
GSU_BANK    = TALL_GSU_BANK
.endif
.ifdef WIDE
VIEW_W      = WIDE_W
VIEW_H      = WIDE_H
STEP_X      = 1
STEP_Y      = 128
GSU_BANK    = WIDE_GSU_BANK
.endif

HUD_LINES   = 32

; Every GSU image starts its jobs from a table at this address, 8 bytes per job, so
; a job has the same address in both shapes
GSU_JOBS    = $FF00

; Game Pak RAM, bank $70
GSU_VARS    = $0000             ; 512 bytes in reach of LMS and SMS
SAVE_AREA   = $0200             ; 7.5 KB
FB0         = $2000
FB1         = FB0 + TALL_SIZE   ; room for the larger shape
GSU_PARAM   = $9000             ; 1 KB job parameters
GSU_WORK    = $9400

; VRAM word addresses. The Mode 7 picture fills $0000-$3FFF. One tile map serves
; both shapes: WIDE uses map rows 0-15 and TALL rows 32-47 (see tools/vidbank.py).
VRAM_HUDCHR = $4000
VRAM_HUDMAP = $5C00
VRAM_OBJ    = $6000

; Layout of the video asset half bank (CPU bank $41). The upper half of that bank
; is GSU bank $03, the code and tables for WIDE.
ASSET_BANK  = $41
ASSET_M7MAP = $0000             ; 16 KB, one byte per map entry
ASSET_HUDCHR = $4000            ; 4 KB
ASSET_HUDMAP = $5000            ; 2 KB
ASSET_PAL   = $5800             ; 512 bytes
ASSET_OBJ   = $6000             ; 8 KB
.endif
