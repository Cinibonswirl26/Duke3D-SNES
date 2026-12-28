; SPDX-License-Identifier: GPL-2.0-or-later
; The 3D window, in both candidate shapes, and the memory it uses.
;
; TALL  112x128 source pixels, each 2 wide and 1 high on screen: 224x128
;       Drawn column by column: address = x*128 + y.
;       The whole picture uploads in one blanking period.
; WIDE  128x88 source pixels, each 2x2 on screen: 256x176 (assemble with -D WIDE)
;       Address = y*128 + x. VRAM holds rows 0-39 twice and rows 40-87 once.
;       Blank 1 uploads rows 0-39 to the hidden copy; blank 2 uploads rows 40-87
;       and switches copies, so no half-updated picture is ever shown.
;
; Either way VMAIN's 10-bit rotation puts the bytes in Mode 7 tile order. In WIDE
; the tiles come out with X and Y swapped, and the matrix swaps them back.
.ifndef VIEW_INC
VIEW_INC = 1

.ifdef WIDE
VIEW_W      = 128
VIEW_H      = 88
VIEW_LINES  = 176
VIEW_TOP    = 9                 ; first scanline of the window
FB_SIZE     = 88*128
STEP_X      = 1
STEP_Y      = 128
SPLIT_ROWS  = 40                ; rows held twice
.else
VIEW_W      = 112
VIEW_H      = 128
VIEW_LINES  = 128
VIEW_TOP    = 33
FB_SIZE     = 112*128
STEP_X      = 128
STEP_Y      = 1
.endif

HUD_LINES   = 32
HUD_TOP     = VIEW_TOP + VIEW_LINES
BLANK_TOP   = HUD_TOP + HUD_LINES

; Game Pak RAM, bank $70
GSU_VARS    = $0000             ; 512 bytes in reach of LMS and SMS
SAVE_AREA   = $0200             ; 7.5 KB
FB0         = $2000
FB1         = FB0 + FB_SIZE
GSU_PARAM   = $9000             ; 1 KB job parameters
GSU_WORK    = $9400

; VRAM word addresses. The Mode 7 picture fills $0000-$3FFF.
VRAM_HUDCHR = $4000
VRAM_HUDMAP = $5C00
VRAM_OBJ    = $6000

; Layout of the video asset bank (CPU bank $41)
ASSET_BANK  = $41
ASSET_M7MAP = $0000             ; 16 KB, one byte per map entry
ASSET_HUDCHR = $4000            ; 4 KB
ASSET_HUDMAP = $5000            ; 2 KB
ASSET_PAL   = $5800             ; 512 bytes
ASSET_OBJ   = $6000             ; 16 KB
.endif
