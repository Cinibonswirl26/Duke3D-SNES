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
.p816
.smart
.include "snes.inc"
.include "view.inc"

.export video_init, irq_entry
.exportzp fields, frame_ready, front_fb, pad1, blank_end, loans, copy_len, copy_src, copy_dst
.export oam_buf
.importzp gsu_scmr
.import field_hook

.segment "ZEROPAGE"
irq_vec:     .res 2
fields:      .res 2             ; fields since start-up
frame_ready: .res 2             ; 1 = the picture at front_fb waits for upload
front_fb:    .res 2             ; address of that picture in bank $70
pad1:        .res 2
blank_end:   .res 2             ; latest scanline at which uploads finished
loans:       .res 2             ; uploads made while the GSU was running
copy_len:    .res 2             ; pending work RAM to Game Pak RAM copy; 0 = none
copy_src:    .res 2             ; bank $7E address
copy_dst:    .res 2             ; bank $70 address
.ifdef WIDE
up_phase:    .res 2             ; 0 = rows 0-39 next, 1 = rows 40-87 next
up_copy:     .res 2             ; hidden copy of rows 0-39: 0 or 1
.endif

.segment "BSS"
oam_buf:     .res 544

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

; Load the asset bank and start the interrupts. Call with the GSU stopped.
video_init:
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
  vram_from ASSET_OBJ, $4000, VRAM_OBJ, 1, $18
  stz CGADD
  vram_from ASSET_PAL, 512, 0, 2, $22

  lda #$80                      ; nothing outside the Mode 7 map
  sta M7SEL
.ifdef WIDE
  write_twice M7A, 0
  write_twice M7B, $0080
  write_twice M7C, $0080
  write_twice M7D, 0
  write_twice BG1HOFS, 0
  write_twice BG1VOFS, (-VIEW_TOP & $1FFF)
.else
  write_twice M7A, $0080
  write_twice M7B, 0
  write_twice M7C, 0
  write_twice M7D, $0100
  write_twice BG1HOFS, (-16 & $1FFF)
  write_twice BG1VOFS, (-VIEW_TOP & $1FFF)
.endif
  write_twice M7X, 0
  write_twice M7Y, 0
  write_twice BG2HOFS, 0
  write_twice BG2VOFS, (-HUD_TOP & $03FF)
  lda #>VRAM_HUDMAP
  sta BG2SC
  lda #((VRAM_HUDCHR >> 12) << 4)
  sta BG12NBA
  lda #(VRAM_OBJ >> 13)         ; sprites 8x8 and 16x16
  sta OBSEL
  stz TM

  ldx #.loword(irq_top)
  stx irq_vec
  ldx #HPOS
  stx HTIMEL
  ldx #VIEW_TOP-2
  stx VTIMEL
  lda TIMEUP
  lda #$31                      ; H+V interrupt, joypad reading
  sta NMITIMEN
  plp
  cli
  rtl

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
  lda #$0F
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
  ldx #HUD_TOP-1
  stx VTIMEL
  ldx JOY1L                     ; read long after auto-read has finished
  stx pad1
  rep #$20
  .a16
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
  ldx #BLANK_TOP-1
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
  ldx #VIEW_TOP-2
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
  cmp #BLANK_TOP-1              ; lines after the wrap count on from 262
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
  beq @none
  lda #VMAIN_CHUNKY
  sta VMAIN
  ldx #$1900                    ; mode 0 to $2119
  stx DMAP0
  lda #$70
  sta A1B0
.ifdef WIDE
  ldx up_phase
  bne @second
  ldx front_fb                  ; blank 1: rows 0-39 to the hidden copy
  stx A1T0L
  ldx #SPLIT_ROWS*128
  stx DAS0L
  ldx up_copy
  beq :+
  ldx #SPLIT_ROWS*128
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
  adc #SPLIT_ROWS*128
  sta A1T0L
  sep #$20
  .a8
  ldx #FB_SIZE-SPLIT_ROWS*128
  stx DAS0L
  ldx #2*SPLIT_ROWS*128
  stx VMADDL
  lda #$01
  sta MDMAEN
  ldx up_copy
  beq :+
  write_twice BG1VOFS, ((256 - VIEW_TOP) & $1FFF)
  bra :++
: write_twice BG1VOFS, (-VIEW_TOP & $1FFF)
: lda up_copy
  eor #$01
  sta up_copy
  stz up_phase
.else
  ldx front_fb
  stx A1T0L
  ldx #FB_SIZE
  stx DAS0L
  ldx #0
  stx VMADDL
  lda #$01
  sta MDMAEN
.endif
  ldx #0
  stx frame_ready
@none:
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
