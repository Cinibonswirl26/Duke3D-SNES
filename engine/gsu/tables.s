; SPDX-License-Identifier: GPL-2.0-or-later
; Lookup tables made by tools/tables.py for this window shape. They must start
; at $8000 in the GSU bank, because the gradient page numbers are fixed.
.p816
.export recip
.segment "GSUTAB"
recip:
  .incbin "tables.bin"
.assert .loword(recip) = $8000, lderror, "tables.bin must start the GSU bank"
