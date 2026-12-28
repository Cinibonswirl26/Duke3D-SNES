; SPDX-License-Identifier: GPL-2.0-or-later
; Display test: a new pattern every frame, 40 moving sprites, a fixed status bar.
; Select changes the window shape.
.p816
.smart
.include "snes.inc"
.include "view.inc"
.import gsu_start, gsu_wait, video_init, shape_poll, shape_show, oam_buf
.importzp fields, frame_ready, front_fb, copy_len, copy_src, copy_dst, draw_shape, view_top
.export main, field_hook

.segment "ZEROPAGE"
frame_no: .res 2
back_fb:  .res 2
tmp:      .res 2
sprite_n: .res 2

.segment "BSS"
params:   .res 260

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
@settle:                        ; read the joypad before the first picture, so that a
  lda fields                    ; test can choose its shape
  cmp #2
  bcc @settle

next_frame:
  jsl shape_poll
  lda frame_no                  ; c[x] = frame*73 + x*5
  asl
  asl
  asl
  clc
  adc frame_no                  ; *9
  sta tmp
  asl
  asl
  asl
  clc
  adc frame_no                  ; *73
  ldx #0
@fill:
  sta params,x
  clc
  adc #5
  inx
  inx
  cpx #WIDE_W*2                 ; TALL ignores the last 16
  bne @fill
  lda back_fb
  sta params+256
  lda frame_no                  ; drawing time varies from under 1 to over 3 fields
  asl
  asl
  eor frame_no
  and #$0007
  xba
  ora #1                        ; up to 7,172 empty loops per column, 2 cycles each
  asl
  asl
  sta params+258

  lda frame_no                  ; odd frames: store the parameters directly and start
  lsr                           ; at once, so the last picture uploads while the GSU
  bcc @by_dma                   ; is drawing. Even frames: use the blanking copy.
  ldx #258
@store:
  lda params,x
  sta f:$700000+GSU_PARAM,x
  dex
  dex
  bpl @store
  bra @copied
@by_dma:
  lda #.loword(params)
  sta copy_src
  lda #GSU_PARAM
  sta copy_dst
  lda #260
  sta copy_len
@copied:
  lda copy_len                  ; done during the next blank
  bne @copied

  lda #GSU_JOBS
  jsl gsu_start
  jsl gsu_wait
@shown:
  lda frame_ready               ; the previous picture must be on its way out
  bne @shown
  jsl shape_show
  lda back_fb
  sta front_fb
  eor #(FB0 ^ FB1)
  sta back_fb
  inc frame_ready
  inc frame_no
  jmp next_frame

; Called every field: place sprites for the next one from the field number.
field_hook:
  .a16
  .i16
  stz sprite_n
  ldy #0
@sprite:
  lda sprite_n
  and #7
  asl
  asl
  asl
  asl
  asl
  sta tmp                       ; column * 32
  lda sprite_n
  and #$38                      ; + row * 8
  clc
  adc tmp
  adc fields
  and #$00FF
  sta tmp
  lda sprite_n
  and #$38                      ; row * 24
  pha
  asl
  adc 1,s
  adc #3                        ; shown one line below its Y value
  adc view_top
  xba
  ora tmp
  sta oam_buf,y
  pla
  lda sprite_n
  and #3
  ora #$1C                      ; priority 3, palettes 4-7
  asl
  xba
  and #$FF00
  sta oam_buf+2,y
  iny
  iny
  iny
  iny
  inc sprite_n
  lda sprite_n
  cmp #40
  bne @sprite
  lda #$F0F0                    ; park the rest off screen
@park:
  sta oam_buf,y
  iny
  iny
  cpy #512
  bne @park
  lda #$AAAA                    ; all 16x16, X bit 8 clear
@high:
  sta oam_buf,y
  iny
  iny
  cpy #544
  bne @high
  rtl
