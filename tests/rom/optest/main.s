; SPDX-License-Identifier: GPL-2.0-or-later
; Run every case in the table and leave the results in bank $7F, 128 bytes each,
; with a copy at $70:1000. $70:0FFE and $7F:FC00 hold $600D when complete.
; Each result is:
; 16 registers, SFR, then the first 48 bytes of Game Pak RAM.
.p816
.smart
.include "snes.inc"
.import gsu_start, case_table, ram_init
.importzp gsu_mode, gsu_scmr, gsu_bank
.import __GSU_LOAD__
.import case_count : absolute
.export main, irq_entry

.segment "ZEROPAGE"
index:  .res 2
src:    .res 2
dst:    .res 2

.segment "ENGINE"
irq_entry:
  rti

main:
  rep #$30
  .a16
  .i16
  lda #$0003                    ; 8 bits per pixel, 128 lines
  sta gsu_mode
  sep #$20
  .a8
  lda #^__GSU_LOAD__
  sta gsu_bank
  rep #$20
  .a16
  stz index
  stz src
  stz dst
next:
  ldx #46
@ram:
  lda f:ram_init,x
  sta f:$700000,x
  dex
  dex
  bpl @ram
  stz GSU_SFR
  stz GSU_ROMBR-0               ; read-only on hardware, harmless
  ldx src
  ldy #0
@regs:
  lda f:case_table+2,x
  sta GSU_R0,y
  inx
  inx
  iny
  iny
  cpy #30
  bne @regs
  ldx src
  lda f:case_table,x
  jsl gsu_start
  ldy #$4000
@wait:
  lda GSU_SFR
  and #SFR_GO
  beq @stopped
  dey
  bne @wait
  stz GSU_SFR                   ; hung: stop it and mark the result
  ldx dst
  lda #$DEAD
  sta f:$7F007E,x
@stopped:
  sep #$20
  .a8
  stz GSU_SCMR
  rep #$20
  .a16
  ldx dst
  ldy #0
@save:
  lda GSU_R0,y
  sta f:$7F0000,x
  inx
  inx
  iny
  iny
  cpy #32
  bne @save
  lda GSU_SFR
  sta f:$7F0000,x
  inx
  inx
  phx
  ldy #0
@saveram:
  tyx
  lda f:$700000,x
  plx
  sta f:$7F0000,x
  inx
  inx
  phx
  iny
  iny
  cpy #48
  bne @saveram
  plx
  lda src
  clc
  adc #32
  sta src
  lda dst
  clc
  adc #128
  sta dst
  inc index
  lda index
  cmp #case_count
  beq finished
  jmp next
finished:                       ; copy the results to $70:1000 for cores that hide work RAM
  ldx #0
@copy:
  lda f:$7F0000,x
  sta f:$701000,x
  inx
  inx
  cpx #case_count*128
  bne @copy
  lda #$600D
  sta f:$700FFE
  sta f:$7FFC00
@stop:
  bra @stop
