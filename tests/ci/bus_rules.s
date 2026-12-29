; SPDX-License-Identifier: GPL-2.0-or-later
; What the CPU gets when it reads or writes the cartridge while the GSU owns it. Each answer
; is a bit of the colour that fills the screen at the end, because one of the emulators shows
; nothing but its picture. tests/ci/bus_rules.py builds this and reads the colour.
.p816
.smart
.include "snes.inc"
.import gsu_start, spin
.import __GSU_LOAD__
.importzp gsu_mode, gsu_bank
.export main, irq_entry

ROM_MARK   = $C3                ; the same numbers as in bus_rules.py
EXTRA_MARK = $E7
RAM_MARK   = $5A

.segment "ZEROPAGE"
answers:  .res 2

.segment "ENGINE"
; Set a bit of the answers if a byte is what it should be
.macro expect address, value, answer
  .local other
  lda f:address
  cmp #value
  bne other
  ldx #(1 << answer)
  jsr yes
other:
.endmacro

irq_entry:
  rti

yes:
  .a8
  .i16
  rep #$20
  .a16
  txa
  tsb answers
  sep #$20
  .a8
  rts

main:
  rep #$10
  sep #$20
  .i16
  .a8
  lda #RAM_MARK
  sta f:$700100
  lda #0
  sta f:$700102

  expect $028001, ROM_MARK, 0   ; the GSU stands still
  expect $C01234, EXTRA_MARK, 1
  expect $E01234, EXTRA_MARK, 2
  expect $700100, RAM_MARK, 3

  stz gsu_mode
  lda #^__GSU_LOAD__
  sta gsu_bank
  rep #$20
  .a16
  lda #.loword(spin)            ; runs from ROM for ever, and owns both buses
  jsl gsu_start
  sep #$20
  .a8

  expect $028001, ROM_MARK, 4
  expect $C01234, EXTRA_MARK, 5
  expect $E01234, EXTRA_MARK, 6
  expect $700100, RAM_MARK, 7
  expect $02800E, $0C, 8        ; the number that the chip puts there instead of the ROM
  lda #$A5
  sta f:$700102

  lda #SCMR_RAN                 ; borrow the ROM
  sta GSU_SCMR
  expect $028001, ROM_MARK, 10
  lda #SCMR_RON|SCMR_RAN
  sta GSU_SCMR
  lda GSU_SFR
  and #SFR_GO
  beq :+
  ldx #(1 << 11)                ; it was not stopped by that
  jsr yes
:
  stz GSU_SFR                   ; stop the GSU
  stz GSU_SCMR
  expect $700102, $A5, 9        ; did the write arrive?
  ldx #(1 << 14)                ; finished
  jsr yes

  stz CGADD
  lda answers
  sta CGDATA
  lda answers+1
  sta CGDATA
  stz TM
  lda #$0F
  sta INIDISP
@stop:
  bra @stop
