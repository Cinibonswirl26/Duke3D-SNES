; SPDX-License-Identifier: GPL-2.0-or-later
; Break the bus rules on purpose, a known number of times, while a GSU job runs.
; tests/emu/test_harness.py expects the emulator to count exactly these: a check
; that finds nothing in the other ROMs proves something only if it can find this.
.p816
.smart
.include "snes.inc"
.import gsu_start, spin
.import __GSU_LOAD__
.importzp gsu_mode, gsu_bank
.export main, irq_entry
.exportzp stage, rom_byte, ram_byte

ROM_READS  = 100
TOP_READS  = 10                 ; where interrupt vectors would be, but in another bank
RAM_READS  = 50
RAM_WRITES = 25

.segment "ZEROPAGE"
stage:    .res 1                ; 1 = GSU running, 2 = all done
rom_byte: .res 1
ram_byte: .res 1

.segment "ENGINE"
irq_entry:
  rti

main:
  rep #$10
  sep #$20
  .i16
  .a8
  lda #$5A
  sta f:$700100
  stz gsu_mode
  lda #^__GSU_LOAD__
  sta gsu_bank
  rep #$20
  .a16
  lda #.loword(spin)
  jsl gsu_start
  sep #$20
  .a8
  inc stage
  ldx #ROM_READS
@rom:
  lda f:$028001
  sta rom_byte
  dex
  bne @rom
  ldx #TOP_READS
@top:
  lda f:$02FFE1
  sta rom_byte
  dex
  bne @top
  ldx #RAM_READS
@ram:
  lda f:$700100
  sta ram_byte
  dex
  bne @ram
  ldx #RAM_WRITES
  lda #$A5
@write:
  sta f:$700100
  dex
  bne @write
  inc stage
@stop:
  bra @stop
