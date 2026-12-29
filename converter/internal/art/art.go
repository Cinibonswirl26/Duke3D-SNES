// SPDX-License-Identifier: GPL-2.0-or-later

// Package art reads and writes the files that hold a game's pictures.
// Layout: docs/input-formats.md.
package art

import (
	"encoding/binary"
	"fmt"

	"slipway/internal/grp"
)

// MaxTiles is the number of pictures that a game can have.
const MaxTiles = 32768

// Transparent is the colour that is not drawn in see-through pictures.
const Transparent = 255

// How the pictures of an animation follow each other.
const (
	Still = iota
	BackAndForth
	Forward
	Backward
)

type Tile struct {
	W, H   int
	Pixels []byte // column by column, each from top to bottom; nil if the picture is empty
	Frames int    // further pictures of the animation
	Kind   int
	Speed  int // each is shown for 2^Speed clock ticks
	X, Y   int // how far the middle is moved
}

func (t *Tile) At(x, y int) byte { return t.Pixels[x*t.H+y] }

// Read adds the pictures of one file to tiles, which is indexed by picture number.
func Read(data []byte, tiles map[int]*Tile) error {
	if len(data) < 16 {
		return fmt.Errorf("an ART file is cut off")
	}
	word := func(at int) int { return int(int32(binary.LittleEndian.Uint32(data[at:]))) }
	if v := word(0); v != 1 {
		return fmt.Errorf("an ART file has version %d, but only version 1 is known", v)
	}
	first, last := word(8), word(12)
	if first < 0 || last < first-1 || last >= MaxTiles {
		return fmt.Errorf("an ART file is damaged: it claims to hold pictures %d to %d", first, last)
	}
	n := last - first + 1
	at := 16 + 8*n
	if at > len(data) {
		return fmt.Errorf("an ART file is cut off")
	}
	for i := range n {
		w := int(int16(binary.LittleEndian.Uint16(data[16+2*i:])))
		h := int(int16(binary.LittleEndian.Uint16(data[16+2*n+2*i:])))
		bits := binary.LittleEndian.Uint32(data[16+4*n+4*i:])
		if w < 0 || h < 0 || w*h > len(data)-at {
			return fmt.Errorf("an ART file is damaged: picture %d is cut off", first+i)
		}
		t := &Tile{W: w, H: h, Frames: int(bits & 63), Kind: int(bits >> 6 & 3),
			X: int(int8(bits >> 8)), Y: int(int8(bits >> 16)), Speed: int(bits >> 24 & 15)}
		if w*h > 0 {
			t.Pixels = data[at : at+w*h : at+w*h]
			at += w * h
		}
		tiles[first+i] = t
	}
	return nil
}

// ReadAll reads TILES000.ART and the files that follow it, up to the first number that is missing.
func ReadAll(a *grp.Archive) (map[int]*Tile, error) {
	tiles := map[int]*Tile{}
	for i := range 1000 {
		name := fmt.Sprintf("TILES%03d.ART", i)
		data := a.Get(name)
		if data == nil {
			if i == 0 {
				return nil, fmt.Errorf("the GRP file holds no %s", name)
			}
			break
		}
		if err := Read(data, tiles); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
	}
	return tiles, nil
}

// Write is the reverse of Read, for tests. The pictures get the numbers from first on.
func Write(first int, tiles []*Tile) []byte {
	le := binary.LittleEndian
	out := le.AppendUint32(nil, 1)
	for _, v := range []int{len(tiles), first, first + len(tiles) - 1} {
		out = le.AppendUint32(out, uint32(v))
	}
	for _, t := range tiles {
		out = le.AppendUint16(out, uint16(t.W))
	}
	for _, t := range tiles {
		out = le.AppendUint16(out, uint16(t.H))
	}
	for _, t := range tiles {
		out = le.AppendUint32(out, uint32(t.Frames&63|t.Kind&3<<6|int(uint8(t.X))<<8|int(uint8(t.Y))<<16|t.Speed&15<<24))
	}
	for _, t := range tiles {
		out = append(out, t.Pixels...)
	}
	return out
}
