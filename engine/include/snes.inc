; SPDX-License-Identifier: GPL-2.0-or-later
; SNES and Super FX register names.
.ifndef SNES_INC
SNES_INC = 1

INIDISP = $2100
OBSEL   = $2101
OAMADDL = $2102
OAMDATA = $2104
BGMODE  = $2105
MOSAIC  = $2106
BG2SC   = $2108
BG12NBA = $210B
BG1HOFS = $210D         ; also M7HOFS
BG1VOFS = $210E         ; also M7VOFS
BG2HOFS = $210F
BG2VOFS = $2110
VMAIN   = $2115
VMADDL  = $2116
VMDATAL = $2118
VMDATAH = $2119
M7SEL   = $211A
M7A     = $211B
M7B     = $211C
M7C     = $211D
M7D     = $211E
M7X     = $211F
M7Y     = $2120
CGADD   = $2121
CGDATA  = $2122
TM      = $212C
TS      = $212D
CGWSEL  = $2130
CGADSUB = $2131
SETINI  = $2133
APUIO0  = $2140
WMDATA  = $2180
WMADDL  = $2181
WMADDH  = $2183

NMITIMEN = $4200
HTIMEL  = $4207
VTIMEL  = $4209
MDMAEN  = $420B
HDMAEN  = $420C
MEMSEL  = $420D
RDNMI   = $4210
TIMEUP  = $4211
HVBJOY  = $4212
JOY1L   = $4218
DMAP0   = $4300
BBAD0   = $4301
A1T0L   = $4302
A1B0    = $4304
DAS0L   = $4305

GSU_R0  = $3000
GSU_R15 = $301E
GSU_SFR = $3030
GSU_PBR = $3034
GSU_ROMBR = $3036
GSU_CFGR = $3037
GSU_SCBR = $3038
GSU_CLSR = $3039
GSU_SCMR = $303A
GSU_VCR = $303B

SCMR_RAN = $08          ; GSU owns Game Pak RAM
SCMR_RON = $10          ; GSU owns ROM
SFR_GO   = $20

VMAIN_CHUNKY = $8C      ; 10-bit address rotation, step 1 after the high byte

.macro a8
  sep #$20
.endmacro
.macro a16
  rep #$20
.endmacro
.macro i16
  rep #$10
.endmacro
.macro ai16
  rep #$30
.endmacro
.endif
