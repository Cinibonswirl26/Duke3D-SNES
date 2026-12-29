// SPDX-License-Identifier: GPL-2.0-or-later

// Package palette reads and writes the colours of a game, how they darken, and how they are
// swapped. Layout: docs/input-formats.md.
package palette

import (
	"encoding/binary"
	"fmt"
)

type Palette struct {
	Colours [256][3]uint8 // red, green, blue, each 0 to 63
	Shades  [][256]uint8  // for each shade, bright to dark, what each colour turns into
}

// Read reads PALETTE.DAT. The table for translucent colours at its end is not used.
func Read(data []byte) (*Palette, error) {
	if len(data) < 770 {
		return nil, fmt.Errorf("PALETTE.DAT is cut off")
	}
	p := &Palette{}
	for i := range p.Colours {
		for c := range 3 {
			v := data[3*i+c]
			if v > 63 {
				return nil, fmt.Errorf("PALETTE.DAT is damaged: a colour is brighter than possible")
			}
			p.Colours[i][c] = v
		}
	}
	n := int(int16(binary.LittleEndian.Uint16(data[768:])))
	if n < 1 || 770+256*n > len(data) {
		return nil, fmt.Errorf("PALETTE.DAT is damaged: it claims to hold %d shades", n)
	}
	p.Shades = make([][256]uint8, n)
	for i := range p.Shades {
		copy(p.Shades[i][:], data[770+256*i:])
	}
	return p, nil
}

// Write is the reverse of Read, for tests.
func (p *Palette) Write() []byte {
	var out []byte
	for _, c := range p.Colours {
		out = append(out, c[:]...)
	}
	out = binary.LittleEndian.AppendUint16(out, uint16(len(p.Shades)))
	for _, s := range p.Shades {
		out = append(out, s[:]...)
	}
	return append(out, make([]byte, 65536)...)
}

// ReadSwaps reads the colour swaps in LOOKUP.DAT: number of the swap -> what each colour turns into.
func ReadSwaps(data []byte) (map[int]*[256]uint8, error) {
	if len(data) < 1 || 1+257*int(data[0]) > len(data) {
		return nil, fmt.Errorf("LOOKUP.DAT is cut off")
	}
	swaps := map[int]*[256]uint8{}
	for i := range int(data[0]) {
		entry := data[1+257*i:]
		swaps[int(entry[0])] = (*[256]uint8)(entry[1:257])
	}
	return swaps, nil
}
