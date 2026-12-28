; SPDX-License-Identifier: GPL-2.0-or-later
; Starting and waiting for GSU jobs. Runs from work RAM.
.p816
.smart
.include "snes.inc"
.export gsu_start, gsu_wait
.exportzp gsu_scmr, gsu_mode
.import __GSU_LOAD__

.segment "ZEROPAGE"
gsu_scmr: .res 1                ; bus ownership to restore after a bus loan
gsu_mode: .res 1                ; colour depth and height bits, OR-ed into SCMR

.segment "ENGINE"
; A (16-bit) = job entry point in the GSU bank. Returns at once.
gsu_start:
  .a16
  .i16
  pha
  sep #$20
  .a8
  lda #^__GSU_LOAD__
  sta GSU_PBR
  lda #SCMR_RON|SCMR_RAN
  ora gsu_mode
  sta gsu_scmr
  sta GSU_SCMR
  rep #$20
  .a16
  pla
  sta GSU_R15                   ; the high byte write sets GO
  rtl

; Wait for STOP, then hand both buses back to the 65816.
gsu_wait:
  .a16
  .i16
@busy:
  lda GSU_SFR
  and #SFR_GO
  bne @busy
  sep #$20
  .a8
  stz gsu_scmr
  stz GSU_SCMR
  rep #$20
  .a16
  rtl
