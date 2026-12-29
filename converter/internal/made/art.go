// SPDX-License-Identifier: GPL-2.0-or-later

package made

import (
	"fmt"

	"slipway/internal/art"
	"slipway/internal/grp"
	"slipway/internal/mapv7"
	"slipway/internal/palette"
)

// Numbers of pictures. From Patterns on there are PatternCount more, all different.
const (
	Bricks       = 20 // 64 x 64
	Plaster      = 21
	Tiles        = 22
	Grating      = 23 // with holes
	Cloud        = 24 // for a sky
	Tall         = 25 // 32 x 128
	Odd          = 26 // 48 x 96: no power of two
	Animated     = 30 // 4 pictures, forwards
	Swinging     = 34 // 3 pictures, back and forth
	Backwards    = 39 // 3 pictures, backwards: 39, 38, 37
	Crate        = 40 // objects
	Lamp         = 41
	Poster       = 42
	Tiny         = 43 // 1 x 1
	Shifted      = 44 // its middle is moved
	Large        = 45 // 100 x 128
	Glass        = 503
	OtherGlass   = 510
	Field        = 663 // a force field of 3 pictures
	UnseenField  = 230
	Patterns     = 1000
	PatternCount = 300
	files        = 6 // of 256 pictures
)

// Shades is how many shades the palette has.
const Shades = 32

// Colours makes a palette: 15 ramps of 16 brightnesses, then black.
func Colours() *palette.Palette {
	p := &palette.Palette{}
	for ramp := range 15 {
		for step := range 16 {
			for c := range 3 {
				full := 20 + (ramp*(7+4*c)+13*c)%44
				p.Colours[16*ramp+step][c] = uint8(full * (step + 1) / 16)
			}
		}
	}
	for s := range Shades {
		var t [256]uint8
		for i := range t {
			t[i] = uint8(i)
			if i < 240 {
				t[i] = uint8(i - i%16*s/Shades)
			}
		}
		p.Shades = append(p.Shades, t)
	}
	return p
}

// Swaps makes LOOKUP.DAT: swap 1 changes nothing, swap 2 moves each ramp on by one.
func Swaps() []byte {
	out := []byte{2, 1}
	for i := range 256 {
		out = append(out, byte(i))
	}
	out = append(out, 2)
	for i := range 256 {
		if i < 240 {
			i = (i + 16) % 240
		}
		out = append(out, byte(i))
	}
	return out
}

// draw makes a picture from a rule for every texel.
func draw(w, h int, at func(x, y int) int) *art.Tile {
	t := &art.Tile{W: w, H: h}
	for x := range w {
		for y := range h {
			t.Pixels = append(t.Pixels, byte(at(x, y)))
		}
	}
	return t
}

// pattern is one of many pictures that all look different.
func pattern(n int) func(x, y int) int {
	return func(x, y int) int {
		ramp := n % 15
		wide, tall := 4+n/15%7, 4+n/105*3
		step := 6 + (x/wide+y/tall)%2*4 + (x*(n%5+1)+y*(n%3+1))/8%4
		return 16*ramp + step
	}
}

func pictures() map[int]*art.Tile {
	brick := func(ramp int) func(x, y int) int {
		return func(x, y int) int {
			if y%16 == 15 || (x+y/16%2*16)%32 == 31 {
				return 16*ramp + 4
			}
			return 16*ramp + 9 + (x*7+y*3)%4
		}
	}
	round := func(ramp int, r2 int) func(x, y int) int {
		return func(x, y int) int {
			if d := (x-16)*(x-16) + (y-16)*(y-16); d <= r2 {
				return 16*ramp + 15 - d*8/r2
			}
			return art.Transparent
		}
	}
	bars := func(ramp, phase int) func(x, y int) int {
		return func(x, y int) int {
			if (x+phase)%8 < 3 || y%16 < 3 {
				return 16*ramp + 10
			}
			return art.Transparent
		}
	}
	out := map[int]*art.Tile{
		Bricks: draw(64, 64, brick(0)), Plaster: draw(64, 64, pattern(1)), Tiles: draw(64, 64, pattern(17)),
		Grating: draw(64, 64, bars(3, 0)), Cloud: draw(128, 128, pattern(4)), Tall: draw(32, 128, brick(5)),
		Odd: draw(48, 96, brick(6)), Crate: draw(32, 32, brick(7)), Lamp: draw(32, 32, round(8, 200)),
		Poster: draw(40, 24, pattern(9)), Tiny: draw(1, 1, pattern(10)),
		Shifted: draw(20, 48, round(12, 90)), Large: draw(100, 128, pattern(11)),
		Glass: draw(64, 64, bars(11, 2)), OtherGlass: draw(32, 32, bars(14, 5)), UnseenField: draw(64, 64, bars(12, 1)),
	}
	out[Shifted].X, out[Shifted].Y = 3, -7
	for i := range 4 {
		out[Animated+i] = draw(64, 64, func(x, y int) int { return pattern(2)(x+4*i, y) })
	}
	out[Animated].Frames, out[Animated].Kind, out[Animated].Speed = 3, art.Forward, 4
	for i := range 3 {
		out[Swinging+i] = draw(32, 32, func(x, y int) int { return pattern(3)(x, y+4*i) })
		out[Backwards-i] = draw(64, 32, func(x, y int) int { return pattern(5)(x+8*i, y) })
		out[Field+i] = draw(64, 64, bars(13, i))
	}
	out[Backwards].Frames, out[Backwards].Kind, out[Backwards].Speed = 2, art.Backward, 6
	out[Swinging].Frames, out[Swinging].Kind, out[Swinging].Speed = 2, art.BackAndForth, 5
	out[Field].Frames, out[Field].Kind, out[Field].Speed = 2, art.Forward, 3
	for i := range PatternCount {
		out[Patterns+i] = draw(64, 64, pattern(i))
	}
	return out
}

// GRP makes a game file. The levels are named E1L1.MAP and so on.
func GRP(levels ...*mapv7.Map) []byte {
	out := []grp.File{{Name: "PALETTE.DAT", Data: Colours().Write()}, {Name: "LOOKUP.DAT", Data: Swaps()}}
	all := pictures()
	for f := range files {
		tiles := make([]*art.Tile, 256)
		for i := range tiles {
			if tiles[i] = all[256*f+i]; tiles[i] == nil {
				tiles[i] = &art.Tile{}
			}
		}
		out = append(out, grp.File{Name: fmt.Sprintf("TILES%03d.ART", f), Data: art.Write(256*f, tiles)})
	}
	for i, l := range levels {
		out = append(out, grp.File{Name: fmt.Sprintf("E1L%d.MAP", i+1), Data: l.Write()})
	}
	return grp.Write(out)
}
