; SPDX-License-Identifier: GPL-2.0-or-later
; Cartridge header, vectors and start-up.
;
; While the GSU owns the ROM, the 65816 cannot read it: interrupt vectors then
; come from the GSU as $0108 (NMI) and $010C (IRQ). The ROM vectors use the same
; addresses, so one set of WRAM stubs serves both cases. All code that runs after
; start-up lives in WRAM.
.p816
.smart
.include "snes.inc"

.import __ENGINE_LOAD__, __ENGINE_RUN__, __ENGINE_SIZE__
.import main, irq_entry
.export crash

.segment "HEADER"               ; $00FFB0
  .byte "SW"                    ; maker code (unlicensed homebrew)
  .byte "SLWY"                  ; game code
  .res 7, 0
  .byte $06                     ; $FFBD expansion RAM: 64 KB
  .byte 0, 0
  .byte "SLIPWAY ENGINE TEST  " ; $FFC0, 21 bytes
  .byte $20                     ; $FFD5 LoROM map, slow
  .byte $15                     ; $FFD6 Super FX + RAM + battery
  .byte $0D                     ; $FFD7 6 MB, given as the next power of two
  .byte $00                     ; $FFD8 RAM size is given at $FFBD
  .byte $01                     ; $FFD9 NTSC
  .byte $33                     ; $FFDA extended header present
  .byte $00                     ; $FFDB version
  .word $FFFF, $0000            ; checksum, filled in by mkrom.py
  .word 0, 0, $0104, $0100, $0100, $0108, 0, $010C      ; native vectors
  .word 0, 0, $0100, 0, $0100, $0100, .loword(reset), $0100 ; emulation vectors

.segment "BOOT"
zero: .word 0

; Fill or copy through a DMA channel 0 set-up: mode/B-address, source, length.
.macro dma0 mode_reg, src, bank, len
  ldx #mode_reg
  stx DMAP0
  ldx #src
  stx A1T0L
  lda #bank
  sta A1B0
  ldx #len
  stx DAS0L
  lda #$01
  sta MDMAEN
.endmacro

reset:
  sei
  clc
  xce
  rep #$38
  .a16
  .i16
  ldx #$1FFF
  txs
  lda #0
  tcd
  sep #$20
  .a8
  lda #0
  pha
  plb
  lda #$80
  sta INIDISP
  stz NMITIMEN
  stz MDMAEN
  stz HDMAEN
  stz MEMSEL
  ldx #$0033                    ; clear $2101-$2133 except the data ports
@ppu:
  stz $2100,x
  stz $2100,x
  dex
  bne @ppu
  lda #$80
  sta VMAIN

  stz GSU_SFR                   ; stop the GSU and drop its cache
  stz GSU_SFR+1
  stz GSU_SCMR
  lda #$80                      ; CFGR: no STOP interrupt, normal multiplier
  sta GSU_CFGR
  lda #$01                      ; 21.4 MHz
  sta GSU_CLSR

  ldx #0                        ; clear all work RAM
  stx WMADDL
  stz WMADDH
  dma0 $8008, .loword(zero), $00, 0
  lda #$01
  sta MDMAEN                    ; the length wrapped to 0, so this is 64 KB more
  ldx #0                        ; clear VRAM
  stx VMADDL
  dma0 $1809, .loword(zero), $00, 0
  stz CGADD
  dma0 $2208, .loword(zero), $00, 512
  ldx #0
  stx OAMADDL
  dma0 $0408, .loword(zero), $00, 544

  ldx #.loword(__ENGINE_RUN__)  ; copy the engine to work RAM
  stx WMADDL
  stz WMADDH
  dma0 $8000, .loword(__ENGINE_LOAD__), $00, .loword(__ENGINE_SIZE__)

  ldx #15                       ; interrupt stubs at $0100-$010F
@stubs:
  lda f:stubs,x
  sta $0100,x
  dex
  bpl @stubs
  jml main

stubs:
  jml crash                     ; $0100 BRK and unused
  jml crash                     ; $0104 COP
  jml crash                     ; $0108 NMI (not used)
  jml irq_entry                 ; $010C IRQ

.segment "ENGINE"
crash:                          ; stop with a red screen
  sei
  sep #$20
  .a8
  lda #0
  pha
  plb
  stz NMITIMEN
  stz CGADD
  lda #$1F
  sta CGDATA
  stz CGDATA
  stz TM
  lda #$0F
  sta INIDISP
@stop:
  bra @stop
