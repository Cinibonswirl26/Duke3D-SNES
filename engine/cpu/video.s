; SPDX-License-Identifier: GPL-2.0-or-later
; Screen set-up, the three interrupts that build each field, and picture uploads.
;
;   TOP    two lines above the window: display on, then one line later show it.
;          (The PPU picks each line's sprites during the line before, so the
;          display must already be on for one line.)
;   SPLIT  last window line: switch from Mode 7 to the tiled status bar
;   END    last status bar line: display off, upload sprites and picture
;
; Uploads read Game Pak RAM, so they borrow that bus from a running GSU by
; clearing RAN; the GSU waits if it needs RAM meanwhile. The GSU keeps its
; cache, registers and the ROM bus.
;
; The window has two shapes, and Select switches between them. For each picture the
; main program calls, with the GSU stopped:
;
;   shape_poll   before drawing. Changes draw_shape if Select was pressed.
;   shape_show   once the previous picture is on screen (frame_ready = 0), before
;                handing over the new one. If that one has the other shape, the
;                screen goes black until it has been uploaded: 1 field for TALL and
;                2 for WIDE.
.p816
.smart
.include "snes.inc"
.include "view.inc"

.export video_init, irq_entry, shape_poll, shape_show
.exportzp fields, frame_ready, front_fb, pad1, pad_new, blank_end, loans, copy_len, copy_src, copy_dst
.exportzp shape, draw_shape, view_top, hud_top
.export oam_buf
.importzp gsu_scmr, gsu_bank
.import field_hook

.segment "ZEROPAGE"
irq_vec:     .res 2
fields:      .res 2             ; fields since start-up
frame_ready: .res 2             ; 1 = the picture at front_fb waits for upload
front_fb:    .res 2             ; address of that picture in bank $70
pad1:        .res 2             ; buttons held
pad_new:     .res 2             ; buttons pressed and not yet dealt with; clear with TRB
blank_end:   .res 2             ; latest scanline at which uploads finished
loans:       .res 2             ; uploads made while the GSU was running
copy_len:    .res 2             ; pending work RAM to Game Pak RAM copy; 0 = none
copy_src:    .res 2             ; bank $7E address
copy_dst:    .res 2             ; bank $70 address
brightness:  .res 2             ; for INIDISP: $80 = stay black until the next upload
shape:       .res 2             ; window shape on screen: SHAPE_TALL or SHAPE_WIDE
draw_shape:  .res 2             ; shape the GSU draws now
up_phase:    .res 2             ; WIDE: 0 = rows 0-39 next, 1 = rows 40-87 next
up_copy:     .res 2             ; WIDE: hidden copy of rows 0-39, 0 or 1
; Scanlines of the current shape, in the order of shape_table
view_top:    .res 2             ; first line of the window
hud_top:     .res 2             ; first line of the status bar
line_top:    .res 2             ; the three interrupts
line_split:  .res 2
line_end:    .res 2

.segment "BSS"
oam_buf:     .res 544

SELECT = $2000                  ; in JOY1

HPOS = 90                       ; dot at which interrupts fire; the handler needs
                                ; about 130 dots before it can write in HBlank

.segment "ENGINE"
.macro write_twice reg, value
  lda #<(value)
  sta reg
  lda #>(value)
  sta reg
.endmacro

.macro vram_from asset, len, vaddr, mode, port
  ldx #mode | (port << 8)
  stx DMAP0
  ldx #asset
  stx A1T0L
  lda #ASSET_BANK
  sta A1B0
  ldx #len
  stx DAS0L
  ldx #vaddr
  stx VMADDL
  lda #$01
  sta MDMAEN
.endmacro

.macro wait_hblank
  .local wait
wait:
  bit HVBJOY
  bvc wait
.endmacro

; For each shape: its scanlines, then the screen registers
.macro shape_record vtop, lines, ma, mb, mc, md, hofs, vofs
  .word vtop, vtop+lines, vtop-2, vtop+lines-1, vtop+lines+HUD_LINES-1
  .word ma, mb, mc, md, (hofs) & $1FFF, (vofs) & $1FFF, -(vtop+lines) & $03FF
.endmacro
SHAPE_LINES  = 10               ; bytes of scanlines
SHAPE_RECORD = 24
shape_table:
  shape_record TALL_TOP, TALL_LINES, $0080, 0, 0, $0100, -16, 256-TALL_TOP
  shape_record WIDE_TOP, WIDE_LINES, 0, $0080, $0080, 0, 0, -WIDE_TOP
.assert * - shape_table = 2*SHAPE_RECORD, error, "shape record size"
shape_banks: .byte TALL_GSU_BANK, WIDE_GSU_BANK
black:       .word 0

.macro write_twice_from reg, field
  lda f:shape_table+field,x
  sta reg
  lda f:shape_table+field+1,x
  sta reg
.endmacro

; Load the asset bank and start the interrupts. The screen stays black until the
; first picture. Call with 16-bit registers, the GSU stopped and draw_shape set.
video_init:
  .a16
  .i16
  jsl shape_use
  php
  rep #$10
  sep #$20
  .i16
  .a8
  lda #$80
  sta INIDISP
  stz VMAIN                     ; step after the low byte: Mode 7 map
  vram_from ASSET_M7MAP, $4000, 0, 0, $18
  lda #$80
  sta VMAIN
  vram_from ASSET_HUDCHR, $1000, VRAM_HUDCHR, 1, $18
  vram_from ASSET_HUDMAP, $0800, VRAM_HUDMAP, 1, $18
  vram_from ASSET_OBJ, $2000, VRAM_OBJ, 1, $18
  stz CGADD
  vram_from ASSET_PAL, 512, 0, 2, $22

  lda #$80                      ; nothing outside the Mode 7 map
  sta M7SEL
  write_twice M7X, 0
  write_twice M7Y, 0
  write_twice BG2HOFS, 0
  lda #>VRAM_HUDMAP
  sta BG2SC
  lda #((VRAM_HUDCHR >> 12) << 4)
  sta BG12NBA
  lda #(VRAM_OBJ >> 13)         ; sprites 8x8 and 16x16
  sta OBSEL
  stz TM
  ldx #HPOS
  stx HTIMEL
  jsr shape_set
  plp
  cli
  rtl

; Change the shape to be drawn if Select was pressed since the last call.
shape_poll:
  .a16
  .i16
  lda #SELECT
  trb pad_new
  beq shape_used
  lda draw_shape
  eor #SHAPE_TALL ^ SHAPE_WIDE
  sta draw_shape
; Point GSU jobs at the code for draw_shape.
shape_use:
  .a16
  .i16
  ldx draw_shape
  sep #$20
  .a8
  lda f:shape_banks,x
  sta gsu_bank
  rep #$20
  .a16
shape_used:
  rtl

; Make the screen match draw_shape before a picture is handed over.
shape_show:
  .a16
  .i16
  lda draw_shape
  cmp shape
  beq @same
  lda fields                    ; let the last picture be seen, and change in the
@blank:                         ; blanking period after it
  cmp fields
  beq @blank
  sep #$20
  .a8
  jsr shape_set
  rep #$20
  .a16
@same:
  rtl

; Set up the screen for draw_shape, black until a picture has been uploaded.
; Starts the interrupts. Must run in blanking or with the display off, and with no
; picture waiting for upload.
shape_set:
  .a8
  .i16
  php
  sei
  lda #$01                      ; interrupts off; joypad reading must not be cut short
  sta NMITIMEN
  lda #$80
  sta brightness
  sta INIDISP
  rep #$20
  .a16
  lda draw_shape
  sta shape
  beq :+
  lda #SHAPE_RECORD
: tax
  lda f:shape_table+0,x
  sta view_top
  lda f:shape_table+2,x
  sta hud_top
  lda f:shape_table+4,x
  sta line_top
  sta VTIMEL
  lda f:shape_table+6,x
  sta line_split
  lda f:shape_table+8,x
  sta line_end
  stz blank_end
  lda #.loword(irq_top)
  sta irq_vec
  sep #$20
  .a8
  write_twice_from M7A, SHAPE_LINES
  write_twice_from M7B, SHAPE_LINES+2
  write_twice_from M7C, SHAPE_LINES+4
  write_twice_from M7D, SHAPE_LINES+6
  write_twice_from BG1HOFS, SHAPE_LINES+8
  write_twice_from BG1VOFS, SHAPE_LINES+10
  write_twice_from BG2VOFS, SHAPE_LINES+12
  ldx shape
  bne @no_border
  lda #$80                      ; TALL shows tile 255 beside its window, and WIDE
  sta VMAIN                     ; leaves part of a picture in it: clear it
  ldx #$1908                    ; one byte over and over, to $2119
  stx DMAP0
  ldx #.loword(black)
  stx A1T0L
  lda #^black
  sta A1B0
  ldx #64
  stx DAS0L
  ldx #255*64
  stx VMADDL
  lda #$01
  sta MDMAEN
@no_border:
  lda TIMEUP
  lda #$31                      ; H+V interrupt, joypad reading
  sta NMITIMEN
  plp
  rts

irq_entry:
  rep #$30
  .a16
  .i16
  pha
  phx
  phy
  phb
  phd
  lda #0
  tcd
  sep #$20
  .a8
  pha
  plb
  lda TIMEUP
  jmp (irq_vec)

irq_top:
  .a8
  .i16
  lda brightness
  wait_hblank
  sta INIDISP
  lda #$11                      ; picture and sprites
@visible:
  bit HVBJOY
  bvs @visible
  wait_hblank
  sta TM
  ldx #.loword(irq_split)
  stx irq_vec
  ldx line_split
  stx VTIMEL
  rep #$20
  .a16
  lda JOY1L                     ; read long after auto-read has finished
  tax
  eor pad1
  stx pad1
  and pad1                      ; held now, but not a field ago
  tsb pad_new
  jsl field_hook
  jmp irq_done

irq_split:
  .a8
  .i16
  lda #$01
  ldx #$0002
  wait_hblank
  sta BGMODE
  stx TM                        ; status bar only; also clears TS
  ldx #.loword(irq_end)
  stx irq_vec
  ldx line_end
  stx VTIMEL
  rep #$20
  .a16
  jmp irq_done

irq_end:
  .a8
  .i16
  lda #$80
  wait_hblank
  sta INIDISP
  stz TM
  lda #$07
  sta BGMODE
  ldx #.loword(irq_top)
  stx irq_vec
  ldx line_top
  stx VTIMEL

  ldx #0                        ; sprites, every field
  stx OAMADDL
  ldx #$0400                    ; mode 0 to $2104
  stx DMAP0
  ldx #.loword(oam_buf)
  stx A1T0L
  stz A1B0
  ldx #544
  stx DAS0L
  lda #$01
  sta MDMAEN

  ldx frame_ready
  bne @borrow
  ldx copy_len
  beq @no_loan
@borrow:
  lda GSU_SFR
  and #SFR_GO
  beq @idle
  rep #$20
  inc loans
  sep #$20
@idle:
  lda gsu_scmr                  ; borrow the RAM bus
  and #<~SCMR_RAN
  sta GSU_SCMR
  jsr upload
  jsr copy_state
  lda gsu_scmr                  ; and give it back
  sta GSU_SCMR
@no_loan:
  lda $2137                     ; latch the scanline for the timing check
  lda $213F
  lda $213D
  xba
  lda $213D
  and #$01
  xba
  rep #$20
  .a16
  cmp line_end                  ; lines after the wrap count on from 262
  bcs @same_field
  adc #262
@same_field:
  cmp blank_end
  bcc @not_later
  sta blank_end
@not_later:
  inc fields
irq_done:
  .a16
  pld
  plb
  ply
  plx
  pla
  rti

; Send the waiting picture, or the next part of it, to VRAM.
upload:
  .a8
  .i16
  ldx frame_ready
  bne @go
  rts
@go:
  lda #VMAIN_CHUNKY
  sta VMAIN
  ldx #$1900                    ; mode 0 to $2119
  stx DMAP0
  lda #$70
  sta A1B0
  ldx shape
  bne @wide
  ldx front_fb
  stx A1T0L
  ldx #TALL_SIZE
  stx DAS0L
  ldx #0
  stx VMADDL
  lda #$01
  sta MDMAEN
  bra @shown
@wide:
  ldx up_phase
  bne @second
  ldx front_fb                  ; blank 1: rows 0-39 to the hidden copy
  stx A1T0L
  ldx #WIDE_SPLIT*128
  stx DAS0L
  ldx up_copy
  beq :+
  ldx #WIDE_SPLIT*128
: stx VMADDL
  lda #$01
  sta MDMAEN
  sta up_phase
  rts
@second:                        ; blank 2: rows 40-87, then show the new copy
  rep #$20
  .a16
  lda front_fb
  clc
  adc #WIDE_SPLIT*128
  sta A1T0L
  sep #$20
  .a8
  ldx #WIDE_SIZE-WIDE_SPLIT*128
  stx DAS0L
  ldx #2*WIDE_SPLIT*128
  stx VMADDL
  lda #$01
  sta MDMAEN
  ldx up_copy
  beq :+
  write_twice BG1VOFS, ((256 - WIDE_TOP) & $1FFF)
  bra :++
: write_twice BG1VOFS, (-WIDE_TOP & $1FFF)
: lda up_copy
  eor #$01
  sta up_copy
  stz up_phase
@shown:
  lda #$0F
  sta brightness
  ldx #0
  stx frame_ready
  rts

; Work RAM to Game Pak RAM, through the $2180 port.
copy_state:
  .a8
  .i16
  ldx copy_len
  beq @none
  stx DAS0L
  ldx copy_src
  stx WMADDL
  stz WMADDH
  ldx #$8080                    ; B-bus to A-bus, mode 0, $2180
  stx DMAP0
  ldx copy_dst
  stx A1T0L
  lda #$70
  sta A1B0
  lda #$01
  sta MDMAEN
  ldx #0
  stx copy_len
@none:
  rts
