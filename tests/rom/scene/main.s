; SPDX-License-Identifier: GPL-2.0-or-later
; Fly along a prepared path through an original scene. Every view is a piece list
; in ROM, so this measures drawing without 3D geometry. Select changes the window
; shape; the walk goes on from the same place.
;
; With `measure` set by the test harness, each GSU job starts in a fresh field
; with no upload pending, so its cost can be read from the emulator.
.p816
.smart
.include "snes.inc"
.include "view.inc"
.include "jobs.inc"
.include "art.inc"
.import gsu_start, gsu_wait, video_init, shape_poll, shape_show, oam_buf
.importzp fields, frame_ready, front_fb, draw_shape, view_top, hud_top
.export main, field_hook
.exportzp view_no, measure, shown, gun_x

PACE = 3                        ; at least this many fields for each view

.segment "ZEROPAGE"
view_no:  .res 2
measure:  .res 2
shown:    .res 2                ; pictures handed over so far
back_fb:  .res 2
started:  .res 2
gun_x:    .res 2
gun_y:    .res 2

.segment "ENGINE"
main:
  rep #$30
  .a16
  .i16
  lda #FB0
  sta back_fb
  lda #SHAPE_DEFAULT
  sta draw_shape
  jsl video_init
@settle:                        ; lets the test harness set view_no and measure, and
  lda fields                    ; press Select before the first picture
  cmp #2
  bcc @settle

next_view:
  lda fields
  sta started
  jsr fresh_field
  jsl shape_poll
  lda view_no
  sta f:$700000+GSU_PARAM
  lda back_fb
  sta f:$700000+GSU_PARAM+2
  lda #JOB_UNPACK
  jsl gsu_start
  jsl gsu_wait
  jsr fresh_field
  lda #JOB_DRAW
  jsl gsu_start
  jsl gsu_wait
@shown:
  lda frame_ready
  bne @shown
@pace:
  lda fields
  sec
  sbc started
  cmp #PACE
  bcc @pace
  jsl shape_show
  lda back_fb
  sta front_fb
  eor #(FB0 ^ FB1)
  sta back_fb
  inc frame_ready
  inc shown
  lda view_no
  inc
  cmp #VIEW_COUNT
  bcc @store
  lda #0
@store:
  sta view_no
  bra next_view

fresh_field:
  .a16
  lda measure
  beq @go
@upload:
  lda frame_ready
  bne @upload
  lda fields
@wait:
  cmp fields
  beq @wait
@go:
  rts

; Every field: the hand-held tool (16 sprites) and the sight.
field_hook:
  .a16
  .i16
  lda fields                    ; sway: 64 fields for a full stride
  lsr
  and #31
  tax
  lda f:sway,x                  ; this code runs with data bank 0
  and #$00FF
  clc
  adc #132
  sta gun_x
  txa                           ; twice as fast up and down
  asl
  and #31
  tax
  lda f:sway,x                  ; this code runs with data bank 0
  and #$00FF
  clc
  adc hud_top
  sec
  sbc #60
  sta gun_y

  ldy #0
  ldx #0
@tile:
  txa
  and #3
  asl
  asl
  asl
  asl
  clc
  adc gun_x
  and #$00FF
  sta oam_buf,y
  txa
  and #$000C
  asl
  asl
  clc
  adc gun_y
  xba
  and #$FF00
  ora oam_buf,y
  sta oam_buf,y
  txa                           ; tile = row * 32 + column * 2
  and #3
  asl
  sta oam_buf+2,y
  txa
  and #$000C
  asl
  asl
  asl
  ora oam_buf+2,y
  ora #$3800                    ; priority 3, palette 4
  sta oam_buf+2,y
  iny
  iny
  iny
  iny
  inx
  cpx #16
  bne @tile
  lda view_top                  ; the sight, in the middle of the window
  clc
  adc hud_top
  lsr
  sec
  sbc #9
  xba
  ora #120
  sta oam_buf,y
  lda #$3A08
  sta oam_buf+2,y
  ldx #68
  lda #$F0F0
@park:
  sta oam_buf,x
  inx
  inx
  cpx #512
  bne @park
  lda #$AAAA
@size:
  sta oam_buf,x
  inx
  inx
  cpx #544
  bne @size
  rtl

sway:
.repeat 32, i                   ; a rounded triangle wave, 0-7
  .if i < 16
    .byte (i * (31 - i) * 7 + 120) / 240
  .else
    .byte 7 - ((i - 16) * (47 - i) * 7 + 120) / 240
  .endif
.endrepeat
