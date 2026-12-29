// SPDX-License-Identifier: GPL-2.0-or-later

package pictures

import (
	"bytes"
	"fmt"
	"math"
	"math/rand/v2"
	"reflect"
	"slices"
	"testing"

	"slipway/internal/art"
	"slipway/internal/palette"
)

// Colours of the test palette. The ramps of the tests hold them, so the right texels are known.
const (
	red   = 1 // of full brightness: ramp 1
	green = 2 // ramp 2
	dim   = 3 // a red of half the brightness, nearest to brightness 4
	white = 4 // ramp 11
	black = 5
	hole  = 255
)

func testPalette() *palette.Palette {
	p := &palette.Palette{Shades: make([][256]uint8, 1)}
	p.Colours[red], p.Colours[green], p.Colours[dim], p.Colours[white] = [3]uint8{56, 0, 0}, [3]uint8{0, 56, 0}, [3]uint8{28, 0, 0}, [3]uint8{56, 56, 56}
	for i := 16; i < 255; i++ { // many others
		p.Colours[i] = [3]uint8{uint8(i % 64), uint8(i * 7 % 64), uint8(i * 3 % 61)}
	}
	return p
}

func testRamps() *Ramps {
	return &Ramps{1: {56, 0, 0}, 2: {0, 56, 0}, 11: {56, 56, 56}}
}

func tile(w, h int, pixels ...byte) *art.Tile { return &art.Tile{W: w, H: h, Pixels: pixels} }

// flat is a picture of one colour.
func flat(w, h int, colour byte) *art.Tile {
	return tile(w, h, bytes.Repeat([]byte{colour}, w*h)...)
}

// data converts everything with the ramps of the tests.
func data(s *Store) []byte {
	s.Ramps = testRamps()
	return s.Data()
}

// texture returns a texture by its place.
func texture(all []byte, p Place) []byte { return all[int(p)*4096:][:4096] }

func TestColour(t *testing.T) {
	r := &Ramps{3: {63, 32, 1}}
	// 31 x ((step + 1) / 16)^3, rounded; the half as large ones come from 31 x 32 / 63 = 15.75
	reds := [16]int{0, 0, 0, 0, 1, 2, 3, 4, 6, 8, 10, 13, 17, 21, 26, 31}
	greens := [16]int{0, 0, 0, 0, 0, 1, 1, 2, 3, 4, 5, 7, 8, 11, 13, 16}
	for step := range 16 {
		if got, want := r.Shown(3, step), [3]int{reds[step], greens[step], 0}; got != want {
			t.Errorf("step %d is %v, not %v", step, got, want)
		}
	}
	for b, want := range [8][3]int{ // the last eight steps again, x 63 / 31
		{12, 6, 0}, {16, 8, 0}, {20, 10, 0}, {26, 14, 0}, {35, 16, 0}, {43, 22, 0}, {53, 26, 0}, {63, 33, 0}} {
		if got := r.Colour(3, b); got != want {
			t.Errorf("brightness %d is %v, not %v", b, got, want)
		}
	}
	if r[3] != [3]int{63, 32, 1} {
		t.Error("the ramp has changed")
	}
}

// The status bar and the hardware sprites have the colours of the other ramps.
func TestUsable(t *testing.T) {
	want := []int{0, 1, 2, 3, 4, 5, 6, 8, 9, 10, 11}
	if !slices.Equal(Usable, want) {
		t.Fatalf("textures have the ramps %v", Usable)
	}
	p, use := &palette.Palette{}, &[256]int{}
	for i := range p.Colours {
		p.Colours[i], use[i] = [3]uint8{uint8(1 + i%63), uint8(i * 7 % 64), uint8(i * 3 % 61)}, 1
	}
	r := NewRamps(p, use)
	for i := range r {
		if black := r[i] == [3]int{}; black == slices.Contains(want, i) {
			t.Errorf("ramp %d is %v", i, r[i])
		}
		r[i] = [3]int{63, 63, 63} // the others are not picked, even if they fit
	}
	for _, i := range want {
		r[i] = [3]int{}
	}
	if ramp, _ := r.Nearest([3]int{63, 63, 63}); ramp != 0 {
		t.Errorf("white gets ramp %d", ramp)
	}
}

func TestNearest(t *testing.T) {
	r := &Ramps{}
	for i := range r { // different ramps, all far from each other
		r[i] = [3]int{8 * (i % 8), 56, 56 * (i / 8)}
	}
	for _, ramp := range Usable {
		for b := range 8 {
			gr, gb := r.Nearest(r.Colour(ramp, b))
			if r.Colour(gr, gb) != r.Colour(ramp, b) {
				t.Errorf("ramp %d, brightness %d becomes %d, %d", ramp, b, gr, gb)
			}
		}
	}
	if d := distance([3]int{5, 5, 5}, [3]int{6, 3, 8}); d != 3*1+6*4+1*9 {
		t.Errorf("the distance is %d", d)
	}
}

// near tells whether two colours differ by rounding to 5 bits at most.
func near(a, b [3]int) bool {
	for k := range a {
		if a[k]-b[k] > 1 || b[k]-a[k] > 1 {
			return false
		}
	}
	return true
}

func TestNewRamps(t *testing.T) {
	// eleven full colours that are used each get their own ramp, whatever else is in the palette
	p, use := &palette.Palette{}, &[256]int{}
	for i := range p.Colours {
		p.Colours[i] = [3]uint8{uint8(i % 64), uint8(i / 5), 11}
	}
	for i := range 11 {
		p.Colours[10*i] = [3]uint8{63, uint8(6 * i), uint8(60 - 6*i)}
		use[10*i] = 1 + i*i
	}
	r := NewRamps(p, use)
	seen := map[int]bool{}
	for i := range 11 {
		c := [3]int{63, 6 * i, 60 - 6*i}
		ramp, b := r.Nearest(c)
		if got := r.Colour(ramp, b); !near(got, c) {
			t.Errorf("colour %v is shown as %v", c, got)
		}
		seen[ramp] = true
	}
	if len(seen) != 11 {
		t.Errorf("they use %d ramps", len(seen))
	}
	if *NewRamps(p, use) != *r {
		t.Error("the same colours give other ramps the second time")
	}
	// one colour, not full: its ramp has the same hue, and shows it as well as a ramp can
	use = &[256]int{}
	use[33] = 5
	p.Colours[33] = [3]uint8{10, 40, 20}
	r = NewRamps(p, use)
	if ramp, b := r.Nearest([3]int{10, 40, 20}); !near(r.Colour(ramp, b), [3]int{10, 40, 20}) {
		t.Errorf("it is shown as %v", r.Colour(ramp, b))
	}
	for i := range r {
		for _, v := range r[i] {
			if v < 0 || v > 63 {
				t.Errorf("ramp %d is %v", i, r[i])
			}
		}
	}
	NewRamps(p, &[256]int{}) // nothing is used
}

// With more hues than ramps, the one that is needed least has to do without.
func TestRampsForOftenUsed(t *testing.T) {
	var hues [][3]uint8
	for i := range 27 {
		if c := [3]uint8{[]uint8{0, 31, 63}[i%3], []uint8{0, 31, 63}[i/3%3], []uint8{0, 31, 63}[i/9]}; slices.Contains(c[:], 63) {
			hues = append(hues, c)
		}
	}
	for rare := range 12 {
		p, use := &palette.Palette{}, &[256]int{}
		for i := range 12 {
			p.Colours[i], use[i] = hues[i], 100_000
		}
		use[rare] = 1
		r := NewRamps(p, use)
		for i := range 12 {
			c := [3]int{int(hues[i][0]), int(hues[i][1]), int(hues[i][2])}
			if has := slices.Contains(r[:], c); has != (i != rare) {
				t.Errorf("colour %d is needed least, and colour %d, %v, has a ramp: %v", rare, i, c, has)
			}
		}
	}
}

// A ramp is where the squares of the differences to the colours that it shows are least. For one
// part of a colour that is the sum of use x colour x brightness, divided by that of use x brightness^2.
func TestRampsMove(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 1))
	shared, swinging := 0, 0
	for range 300 {
		p, use := &palette.Palette{}, &[256]int{}
		for i := range 18 + r.IntN(8) {
			p.Colours[i], use[i] = [3]uint8{uint8(r.IntN(64)), uint8(r.IntN(64)), uint8(r.IntN(64))}, 1+r.IntN(1000)
		}
		ramps := NewRamps(p, use)
		var above [16][3]float64
		var below [16]float64
		var count [16]int
		for i, u := range use {
			if u == 0 {
				continue
			}
			c := p.Colours[i]
			ramp, b := ramps.Nearest([3]int{int(c[0]), int(c[1]), int(c[2])})
			bright := math.Pow(float64(b+9)/16, 3)
			for k, v := range c {
				above[ramp][k] += float64(u) * float64(v) * bright
			}
			below[ramp] += float64(u) * bright * bright
			count[ramp]++
		}
		off := false
		for i := range ramps {
			for k, v := range ramps[i] {
				off = off || count[i] > 0 && math.Abs(float64(v)-min(63, above[i][k]/below[i])) > 0.51
			}
			if count[i] > 1 {
				shared++
			}
		}
		if off {
			swinging++
		}
	}
	// sometimes a colour changes for ever between two ramps, and what one of them shows with it
	if shared < 300 || swinging > 6 {
		t.Errorf("%d ramps show more than one colour; in %d palettes some are in the wrong place", shared, swinging)
	}
}

func TestFull(t *testing.T) {
	for c, want := range map[[3]int][3]int{{63, 10, 0}: {63, 10, 0}, {10, 20, 5}: {31, 63, 15}, {0, 0, 21}: {0, 0, 63}, {1, 0, 1}: {63, 0, 63}, {}: {}} {
		if got := full(c); got != want {
			t.Errorf("%v becomes %v, not %v", c, got, want)
		}
	}
}

// root is the square root, rounded up.
func TestRoot(t *testing.T) {
	for n, want := range map[int]int{0: 0, 1: 1, 2: 2, 4: 2, 5: 3, 9: 3, 10: 4, 1_000_000: 1000, 1_000_001: 1001} {
		if got := root(n); got != want {
			t.Errorf("the root of %d is %d, not %d", n, got, want)
		}
	}
}

func TestReduce(t *testing.T) {
	// the limits are at 2^k x the root of 2: 1.4, 2.8, 5.7, 11.3, 22.6, 45.3
	for n, want := range map[int]int{1: 1, 2: 2, 3: 4, 5: 4, 6: 8, 11: 8, 12: 16, 22: 16, 23: 32, 45: 32, 46: 64, 64: 64, 65: 64, 32767: 64} {
		if got := Reduce(n); got != want {
			t.Errorf("%d texels become %d, not %d", n, got, want)
		}
	}
}

// A texel is ramp x 16 + 8 to 15, column after column, and the picture is repeated.
func TestSolid(t *testing.T) {
	s := NewStore(map[int]*art.Tile{9: tile(2, 4, red, green, dim, black, white, red, hole, green)}, testPalette(), nil)
	k := Key{Picture: 9, W: 2, H: 4}
	s.Wall(k, 1)
	s.Arrange(0)
	place, n := s.Wall(k, 1)
	if place != 0 || n != 1 {
		t.Fatalf("it is at %d and has %d pictures", place, n)
	}
	got := data(s)
	if len(got) != 32768 {
		t.Fatalf("one texture takes %d bytes", len(got))
	}
	// black is the darkest step of the first ramp that has it, ramp 0; so is a hole in a solid picture
	want := [2][4]byte{{0x1F, 0x2F, 0x1C, 0x08}, {0xBF, 0x1F, 0x08, 0x2F}}
	for x := range 64 {
		for y := range 64 {
			if got[64*x+y] != want[x%2][y%4] {
				t.Fatalf("the texel at %d, %d is %02X, not %02X", x, y, got[64*x+y], want[x%2][y%4])
			}
		}
	}
	for i, v := range got[4096:] {
		if v != 0 {
			t.Fatalf("byte %d behind the texture is %02X", i, v)
		}
	}
}

// See-through textures are stored plus 1, and 0 is transparent.
func TestSeeThrough(t *testing.T) {
	for covered, want := range []byte{0, 0, 0, 0x20, 0x20, 0x20} { // of 5 texels that become one
		p := tile(5, 1, hole, hole, hole, hole, hole)
		for i := range covered {
			p.Pixels[i] = red
		}
		s := NewStore(map[int]*art.Tile{1: p}, testPalette(), nil)
		s.Wall(Key{Picture: 1, W: 1, H: 1, SeeThrough: true}, 1)
		s.Arrange(0)
		if got := data(s)[0]; got != want {
			t.Errorf("with %d of 5 texels, it is %02X, not %02X", covered, got, want)
		}
	}
	s := NewStore(map[int]*art.Tile{9: tile(2, 4, red, green, dim, black, white, red, hole, green)}, testPalette(), nil)
	k := Key{Picture: 9, W: 2, H: 4, SeeThrough: true}
	s.Wall(k, 1)
	s.Arrange(0)
	got := data(s)
	want := [2][4]byte{{0x20, 0x30, 0x1D, 0x09}, {0xC0, 0x20, 0, 0x30}}
	for x := range 64 {
		for y := range 64 {
			if got[64*x+y] != want[x%2][y%4] {
				t.Fatalf("the texel at %d, %d is %02X, not %02X", x, y, got[64*x+y], want[x%2][y%4])
			}
		}
	}
	// a texel is transparent if more than half of what it covers is; its colour is that of the rest
	s = NewStore(map[int]*art.Tile{9: tile(4, 2, red, hole, hole, hole, red, hole, red, hole)}, testPalette(), nil)
	k = Key{Picture: 9, W: 2, H: 1, SeeThrough: true}
	s.Wall(k, 1)
	s.Arrange(0)
	if got = data(s); got[0] != 0 || got[64] != 0x20 {
		t.Errorf("one of four becomes %02X, two of four %02X", got[0], got[64])
	}
}

// shades is a palette in which colour c is a red of brightness c, up to 63.
func shades() *palette.Palette {
	p := &palette.Palette{Shades: make([][256]uint8, 1)}
	for i := range 64 {
		p.Colours[i] = [3]uint8{uint8(i), 0, 0}
	}
	return p
}

// A smaller picture is made of averages, each texel weighed by how much of it is covered.
func TestAverage(t *testing.T) {
	s := NewStore(nil, shades(), map[int]*[256]uint8{3: {60: 30, 6: 0}})
	four := tile(4, 2, 0, 40, 20, 60, 8, 8, 9, 9) // columns: 0 40 | 20 60 | 8 8 | 9 9
	three := tile(3, 1, 60, 0, 6)
	some := tile(2, 2, 10, hole, 21, 40)
	for _, c := range []struct {
		t                      *art.Tile
		swap                   int
		x0, x1, xs, y0, y1, ys int
		want, covered, all     int
	}{
		{four, 0, 0, 1, 2, 0, 1, 1, 30, 4, 4},            // 0 40 20 60. The first texel alone would be 0
		{four, 0, 1, 2, 2, 0, 1, 1, 9, 4, 4},             // 8 8 9 9: 8.5, halves up
		{four, 0, 0, 1, 1, 0, 1, 1, 19, 8, 8},            // 154 / 8 = 19.25
		{four, 0, 1, 2, 4, 1, 2, 2, 60, 8, 8},            // one texel, made larger or as it is
		{three, 0, 0, 1, 2, 0, 1, 1, 40, 3, 3},           // all of 60, half of 0: (2 x 60 + 0) / 3
		{three, 0, 1, 2, 2, 0, 1, 1, 4, 3, 3},            // half of 0, all of 6: (0 + 2 x 6) / 3
		{three, 3, 0, 1, 2, 0, 1, 1, 20, 3, 3},           // the swap comes first
		{some, 0, 0, 1, 1, 0, 1, 1, 24, 3, 4},            // 10 21 40: 23.67. The hole does not count
		{tile(1, 1, hole), 0, 0, 1, 1, 0, 1, 1, 0, 0, 1}, // nothing but a hole
	} {
		got, covered, all := s.average(c.t, c.swap, c.x0, c.x1, c.xs, c.y0, c.y1, c.ys)
		// the areas are in parts of a texel, so only their share counts
		if got != [3]int{c.want, 0, 0} || covered*c.all != c.covered*all {
			t.Errorf("%+v: %v, %d of %d", c, got, covered, all)
		}
	}
	// whatever the sizes, all parts together cover the picture once
	r := rand.New(rand.NewPCG(1, 1))
	for range 300 {
		p := flat(1+r.IntN(90), 1+r.IntN(90), 7)
		w, h := 1<<r.IntN(7), 1<<r.IntN(7)
		sum := 0
		for x := range w {
			for y := range h {
				c, covered, all := s.average(p, 0, x, x+1, w, y, y+1, h)
				if c != [3]int{7, 0, 0} || covered != all || all != p.W*p.H {
					t.Fatalf("%d x %d becomes %d x %d: at %d, %d %v, %d of %d", p.W, p.H, w, h, x, y, c, covered, all)
				}
				sum += all
			}
		}
		if sum != w*h*p.W*p.H {
			t.Fatalf("%d x %d becomes %d x %d: its parts cover %d", p.W, p.H, w, h, sum)
		}
	}
}

// The same through the whole way, from a picture to the bytes of a texture.
func TestShrink(t *testing.T) {
	s := NewStore(map[int]*art.Tile{1: tile(4, 2, red, black, black, red, black, black, black, black)}, testPalette(), nil)
	k := Key{Picture: 1, W: 2, H: 1}
	s.Wall(k, 1)
	s.Arrange(0)
	// half red is (28, 0, 0), nearest to brightness 4 of ramp 1; a sample would be all red, or black
	if got := data(s); got[0] != 0x1C || got[63] != 0x1C || got[64] != 0x08 || got[128] != 0x1C {
		t.Errorf("the texels are % X", []byte{got[0], got[63], got[64], got[128]})
	}
}

func animated(kind, frames int) map[int]*art.Tile {
	tiles := map[int]*art.Tile{}
	for i := range 20 {
		tiles[100+i] = flat(1, 1, []byte{red, green, dim, white}[i%4])
	}
	tiles[108].Kind, tiles[108].Frames, tiles[108].Speed = kind, frames, 4
	return tiles
}

func TestFrames(t *testing.T) {
	for _, c := range []struct {
		kind, frames int
		want         []int
		ticks        int
	}{
		{art.Still, 3, []int{108}, 0},
		{art.Forward, 0, []int{108}, 0},
		{art.Forward, 3, []int{108, 109, 110, 111}, 4},
		{art.BackAndForth, 2, []int{108, 109, 110}, 4}, // the level says that it runs back
		{art.Backward, 3, []int{108, 107, 106, 105}, 4},
		{art.Forward, 63, []int{108, 109, 110, 111, 112, 113, 114, 115, 116, 117, 118, 119}, 4}, // the next one is missing
		{art.Backward, 9, []int{108, 107, 106, 105, 104, 103, 102, 101, 100}, 4},
	} {
		s := NewStore(animated(c.kind, c.frames), testPalette(), nil)
		if got, ticks := s.Frames(108); !reflect.DeepEqual(got, c.want) || ticks != c.ticks {
			t.Errorf("kind %d with %d more: %v, %d ticks", c.kind, c.frames, got, ticks)
		}
	}
	// 2^speed / 120 s for each picture, in 1/30 s, at least one and at most what a byte holds
	for speed, want := range map[int]int{0: 1, 1: 1, 2: 1, 3: 2, 5: 8, 9: 128, 10: 255, 15: 255} {
		s := NewStore(animated(art.Forward, 1), testPalette(), nil)
		s.Tiles[108].Speed = speed
		if _, ticks := s.Frames(108); ticks != want {
			t.Errorf("speed %d: %d ticks, not %d", speed, ticks, want)
		}
	}
	s := NewStore(map[int]*art.Tile{1: {}}, testPalette(), nil)
	if got, _ := s.Frames(1); len(got) != 1 || s.Tile(1) != nil || s.Tile(2) != nil {
		t.Error("a picture without texels is one")
	}
}

// An animation ends where a picture is missing.
func TestFramesUpToGap(t *testing.T) {
	tiles := animated(art.Forward, 3)
	delete(tiles, 110)
	if frames, _ := NewStore(tiles, testPalette(), nil).Frames(108); !slices.Equal(frames, []int{108, 109}) {
		t.Errorf("the pictures are %v", frames)
	}
}

// The pictures of an animation follow each other, also from one bank to the next.
func TestAnimated(t *testing.T) {
	s := NewStore(animated(art.Backward, 3), testPalette(), nil)
	still := func(i int) Key { return Key{Picture: 100 + i, W: 1, H: 1} }
	moving := Key{Picture: 108, W: 1, H: 1}
	for range 2 {
		for i := range 6 {
			s.Wall(still(i), 1)
		}
		s.Wall(moving, 1)
		s.Wall(still(7), 1) // also the second picture of the animation, but a texture of its own
		if s.Ramps == nil {
			s.Arrange(0)
		}
	}
	if place, n := s.Wall(moving, 1); place != 6 || n != 4 {
		t.Fatalf("the animation is at %d and has %d pictures", place, n)
	}
	if place, n := s.Wall(still(7), 1); place != 10 || n != 1 {
		t.Fatalf("the next texture is at %d and has %d pictures", place, n)
	}
	got := data(s)
	if len(got) != 2*32768 || s.Banks() != 2 {
		t.Fatalf("11 textures take %d bytes in %d banks", len(got), s.Banks())
	}
	for i, want := range []byte{0x1F, 0x2F, 0x1C, 0xBF, 0x1F, 0x2F /* still */, 0x1F, 0xBF, 0x1C, 0x2F /* 108, 107, 106, 105 */, 0xBF, 0} {
		if one := texture(got, Place(i)); one[0] != want || one[4095] != want {
			t.Errorf("texture %d is %02X, not %02X", i, one[0], want)
		}
	}
	for p, want := range map[Place][2]int{0: {40, 8}, 7: {40, 15}, 8: {41, 8}, 23: {42, 15}} {
		if bank, slot := At(p, 40); bank != want[0] || slot != want[1] {
			t.Errorf("place %d is slot %d of bank %d", p, slot, bank)
		}
	}
	if s.Check(40, 41) != nil || s.Check(40, 40) == nil {
		t.Error("they need two banks")
	}
}

func TestSwap(t *testing.T) {
	swaps := map[int]*[256]uint8{7: {red: green, green: white}}
	s := NewStore(map[int]*art.Tile{1: tile(1, 2, red, green)}, testPalette(), swaps)
	for range 2 {
		for i, swap := range []int{0, 7, 9} { // there is no swap 9
			if place, _ := s.Wall(Key{Picture: 1, Swap: swap, W: 1, H: 2}, 1); s.Ramps != nil && place != Place(i) {
				t.Errorf("swap %d is at %d", swap, place)
			}
			s.Object(1, swap, 1, 2)
		}
		if s.Ramps == nil {
			s.Arrange(0)
		}
	}
	got := data(s)
	for i, want := range [][2]byte{{0x1F, 0x2F}, {0x2F, 0xBF}, {0x1F, 0x2F}} {
		if one := texture(got, Place(i)); one[0] != want[0] || one[1] != want[1] {
			t.Errorf("texture %d is % X, not % X", i, one[:2], want)
		}
	}
	// objects are stored plus 1
	for i, want := range [][2]byte{{0x20, 0x30}, {0x30, 0xC0}, {0x20, 0x30}} {
		r := s.Object(1, []int{0, 7, 9}[i], 1, 2)
		if one := texture(got, r.Place)[64*r.Column+r.Row:]; one[0] != want[0] || one[1] != want[1] {
			t.Errorf("object %d is % X, not % X", i, one[:2], want)
		}
	}
}

// Floors have one colour: that of their picture's mean.
func TestFloor(t *testing.T) {
	s := NewStore(map[int]*art.Tile{1: flat(3, 3, green), 2: tile(2, 1, red, black), 3: flat(1, 1, white)}, testPalette(), map[int]*[256]uint8{7: {green: red}})
	floors := []struct{ picture, swap, ramp, dark int }{{1, 0, 2, 0}, {1, 7, 1, 0}, {2, 0, 1, 3}, {3, 0, 11, 0}, {99, 0, 0, 0}}
	for _, f := range floors { // announced, as in the first of the two passes of the converter
		s.Floor(f.picture, f.swap)
	}
	s.Arrange(0)
	s.Ramps = testRamps()
	for range 2 {
		for _, f := range floors {
			if ramp, dark := s.Floor(f.picture, f.swap); ramp != f.ramp || dark != f.dark {
				t.Errorf("picture %d with swap %d has ramp %d, %d steps down, not %d, %d", f.picture, f.swap, ramp, dark, f.ramp, f.dark)
			}
		}
	}
}

// Four pictures of 32 x 32 fill a texture. Lower ones go below or beside higher ones.
func TestPackByHand(t *testing.T) {
	tiles := map[int]*art.Tile{}
	for i := range 6 {
		tiles[i] = flat(1, 1, red)
	}
	s := NewStore(tiles, testPalette(), nil)
	sizes := [][2]int{{16, 8}, {32, 32}, {32, 32}, {32, 32}, {24, 32}, {8, 32}}
	for i, z := range sizes {
		if n := s.Number(i, 0, z[0], z[1]); n != i {
			t.Errorf("picture %d has number %d", i, n)
		}
	}
	s.Arrange(0)
	want := []Region{{1, 0, 0, 16, 8}, {0, 0, 0, 32, 32}, {0, 32, 0, 32, 32}, {0, 0, 32, 32, 32}, {0, 32, 32, 24, 32}, {0, 56, 32, 8, 32}}
	for i, z := range sizes {
		if got := s.Object(i, 0, z[0], z[1]); got != want[i] {
			t.Errorf("picture %d lies at %+v, not %+v", i, got, want[i])
		}
	}
	if w, o := s.Textures(); w != 0 || o != 2 || s.Pictures() != 6 {
		t.Errorf("%d textures of walls, %d of objects, %d pictures", w, o, s.Pictures())
	}
	// first row and slot, bank, first column, columns, rows, 0
	if got, want := fmt.Sprintf("% X", s.Table(0x3F)), "00 90 3F 00 10 08 00 00 00 80 3F 00 20 20 00 00 00 80 3F 20 20 20 00 00 "+
		"20 80 3F 00 20 20 00 00 20 80 3F 20 18 20 00 00 20 80 3F 38 08 20 00 00"; got != want {
		t.Errorf("the table is %s\ninstead of     %s", got, want)
	}
}

// Many pictures of any size, behind the textures of walls: none lies on another one, and each shows
// what it should.
func TestPackMany(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	tiles := map[int]*art.Tile{500: flat(1, 1, white)}
	colours := []byte{red, green, dim, white}
	texels := []byte{0x20, 0x30, 0x1D, 0xC0}
	type object struct{ picture, w, h int }
	var objects []object
	for i := range 400 {
		tiles[i] = flat(1, 1, colours[i%4])
		objects = append(objects, object{i, 1 + r.IntN(32), 1 + r.IntN(32)})
	}
	objects = append(objects, object{0, 64, 64}, object{1, 1, 64}, object{2, 64, 1})
	s := NewStore(tiles, testPalette(), nil)
	wall := Key{Picture: 500, W: 1, H: 1}
	for range 2 {
		s.Wall(wall, 1)
		for _, o := range objects {
			s.Number(o.picture, 0, o.w, o.h)
		}
		if s.Ramps == nil {
			s.Arrange(0)
		}
	}
	got := data(s)
	owner := make([]int, len(got))
	area := 0
	for i, o := range objects {
		g := s.Object(o.picture, 0, o.w, o.h)
		if g.Across != o.w || g.Down != o.h || g.Column < 0 || g.Row < 0 || g.Column+o.w > 64 || g.Row+o.h > 64 || g.Place < 1 {
			t.Fatalf("%+v lies at %+v", o, g)
		}
		area += o.w * o.h
		for x := range o.w {
			for y := range o.h {
				at := int(g.Place)*4096 + (g.Column+x)*64 + g.Row + y
				if owner[at] != 0 {
					t.Fatalf("objects %d and %d lie on each other", owner[at]-1, i)
				}
				owner[at] = i + 1
				if got[at] != texels[o.picture%4] {
					t.Fatalf("object %d: the texel at %d, %d is %02X", i, x, y, got[at])
				}
			}
		}
	}
	for at, v := range got[4096:] {
		if owner[4096+at] == 0 && v != 0 {
			t.Fatalf("something is drawn at %d, where nothing lies", at)
		}
	}
	_, sheets := s.Textures()
	if area < sheets*4096*3/4 {
		t.Errorf("%d texels take %d textures", area, sheets)
	}
	if n := len(s.Table(0)); n != 8*len(objects) {
		t.Errorf("the table of %d pictures has %d bytes", len(objects), n)
	}
}

// Four textures of the same size: two reds that look much alike, a green, a white.
func replaceable(limit int) (*Store, []Key) {
	p := testPalette()
	p.Colours[10] = [3]uint8{50, 0, 0}
	s := NewStore(map[int]*art.Tile{0: flat(1, 1, red), 1: flat(1, 1, 10), 2: flat(1, 1, green), 3: flat(1, 1, white)}, p, nil)
	var keys []Key
	for i, area := range []int64{1000, 90, 10, 900} {
		keys = append(keys, Key{Picture: i, W: 1, H: 1})
		s.Wall(keys[i], area)
	}
	s.Arrange(limit)
	return s, keys
}

// The one that goes is the one where area x difference to the most similar other one is least.
func TestReplace(t *testing.T) {
	places := func(s *Store, keys []Key) (out []Place) {
		for _, k := range keys {
			p, _ := s.Wall(k, 0)
			out = append(out, p)
		}
		return out
	}
	// Differences: reds 3 x 6^2 + 1 = 109; green to the darker red 3 x 50^2 + 6 x 56^2 + 1 = 26,317;
	// green to white 3 x 56^2 + 56^2 + 1 = 12,545. So the darker red costs 9,810, the green 125,450.
	for _, c := range []struct {
		limit  int
		want   []Place
		n      int
		shares int64 // thousandths of all wall
	}{
		{0, []Place{0, 1, 2, 3}, 0, 0}, {4, []Place{0, 1, 2, 3}, 0, 0},
		{3, []Place{0, 0, 1, 2}, 1, 45}, // 90 of 2,000
		{2, []Place{0, 0, 1, 1}, 2, 50}, // the green becomes white
		// white has 910 now, red 1,090: the white costs least, and takes the green with it
		{1, []Place{0, 0, 0, 0}, 3, 500},
	} {
		s, keys := replaceable(c.limit)
		got := places(s, keys)
		n, shares := s.Replaced()
		if !reflect.DeepEqual(got, c.want) || n != c.n || shares != c.shares {
			t.Errorf("limit %d: places %v, %d replaced, on %d thousandths; not %v, %d, %d", c.limit, got, n, shares, c.want, c.n, c.shares)
		}
		if stored, _ := s.Textures(); c.limit > 0 && stored > c.limit {
			t.Errorf("limit %d: %d are stored", c.limit, stored)
		}
	}
}

// Of a texture, 4 x 4 texels are compared at once, or the whole picture if that is smaller.
func TestThumbnail(t *testing.T) {
	// a quarter each of red, black, green with 8 of 16 holes, and white with 9
	p := tile(8, 8)
	for x := range 8 {
		for y := range 8 {
			c := []byte{red, black, green, white}[x/4*2+y/4]
			if n := x%4*4 + y%4; c == green && n < 8 || c == white && n < 9 {
				c = hole
			}
			p.Pixels = append(p.Pixels, c)
		}
	}
	s := NewStore(map[int]*art.Tile{1: p, 2: tile(1, 2, red, black)}, testPalette(), map[int]*[256]uint8{7: {red: green, white: white}})
	colour := func(c byte) [3]int {
		if c == hole {
			return [3]int{-20, -20, -20}
		}
		v := s.Palette.Colours[c]
		return [3]int{int(v[0]), int(v[1]), int(v[2])}
	}
	for _, c := range []struct {
		key  Key
		want func(x, y int) byte
	}{
		{Key{Picture: 1, W: 8, H: 8}, func(x, y int) byte { return []byte{red, black, green, hole}[x%2*2+y%2] }},
		{Key{Picture: 1, W: 64, H: 64}, func(x, y int) byte { return p.Pixels[x/2*8+y/2] }},
		{Key{Picture: 2, W: 1, H: 8, Swap: 7}, func(x, y int) byte { return []byte{green, 0}[y%2] }},
		{Key{Picture: 2, W: 32, H: 64}, func(x, y int) byte { return []byte{red, black}[y/8] }},
	} {
		got := s.thumbnail(c.key)
		if len(got) != 256 {
			t.Fatalf("%+v has %d texels", c.key, len(got))
		}
		for i, v := range got {
			if want := colour(c.want(i/16, i%16)); v != want {
				t.Errorf("%+v: texel %d, %d is %v, not %v", c.key, i/16, i%16, v, want)
				break
			}
		}
	}
	for i, v := range s.thumbnail(Key{Picture: 1, W: 4, H: 2}) {
		if c, _, _ := s.average(p, 0, 0, 1, 1, 0, 1, 1); v != c {
			t.Fatalf("texel %d of a small texture is %v, not the mean %v", i, v, c)
		}
	}
}

// The same rule as in replace, without any shortcut: as long as there are too many textures, look
// at every pair, and give up the one where area x difference / pictures is least.
func TestReplaceByTheRule(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 5))
	for round := range 40 {
		tiles := map[int]*art.Tile{}
		for i := range 100 {
			tiles[i] = tile(2, 2, byte(1+r.IntN(5)), byte(1+r.IntN(5)), byte(1+r.IntN(5)), byte(1+r.IntN(5)))
			if i%7 == 0 {
				tiles[i].Kind, tiles[i].Frames = art.Forward, 1+r.IntN(3)
			}
		}
		n := 2 + r.IntN(40)
		s := NewStore(tiles, testPalette(), nil)
		stored := 0
		for i := range n {
			k := Key{Picture: r.IntN(20) * 5, Swap: i, W: 2, H: 2, SeeThrough: r.IntN(4) == 0} // the swaps do nothing
			_, frames := s.Wall(k, 100_000+r.Int64N(1_000_000))
			stored += frames
		}
		type texture struct {
			small      [][3]int
			own, area  int64 // of what shows it from the start, and of what does now
			as, frames int
			hole       bool
		}
		var all []texture
		total := int64(0)
		for i, w := range s.walls {
			all = append(all, texture{s.thumbnail(w.key), w.area, w.area, i, len(w.frames), w.key.SeeThrough})
			total += w.area
		}
		limit := 1 + r.IntN(n)
		count := 0
		for stored > limit {
			least, from, to := int64(-1), 0, 0
			for i, a := range all {
				for j, b := range all {
					if i == j || a.as != i || b.as != j || a.hole != b.hole {
						continue
					}
					sum := int64(0)
					for k := range a.small {
						sum += int64(distance(a.small[k], b.small[k]))
					}
					if cost := a.area * (sum/256 + 1) / int64(a.frames); least < 0 || cost < least {
						least, from, to = cost, i, j
					}
				}
			}
			if least < 0 {
				break
			}
			stored -= all[from].frames
			all[to].area += all[from].area
			count++
			for i := range all {
				if all[i].as == from {
					all[i].as = to
				}
			}
		}
		s.Arrange(limit)
		shown := int64(0)
		for i, w := range s.walls {
			if w.as != all[i].as {
				t.Fatalf("round %d: of %d textures, %d are stored, and texture %d is shown by %d, not %d", round, n, limit, i, w.as, all[i].as)
			}
			if w.as != i {
				shown += all[i].own
			}
		}
		if m, share := s.Replaced(); m != count || share != shown*1000/total {
			t.Errorf("round %d: %d are said to be replaced, on %d thousandths, not %d, %d", round, m, share, count, shown*1000/total)
		}
	}
}

// Each texel counts, those of small pictures more. A picture of 4 counts 4 x 1,025.
func TestUse(t *testing.T) {
	tiles := map[int]*art.Tile{1: tile(2, 2, red, red, hole, green), 2: flat(64, 64, dim), 3: flat(1, 1, white), 4: flat(1, 2, black)}
	tiles[3].Kind, tiles[3].Frames = art.Forward, 1
	s := NewStore(tiles, testPalette(), map[int]*[256]uint8{7: {green: white, red: red}})
	s.Wall(Key{Picture: 1, W: 2, H: 2}, 1)
	s.Wall(Key{Picture: 3, W: 2, H: 2}, 1) // with picture 4
	s.Object(1, 7, 2, 2)
	s.Floor(2, 0)
	s.Floor(99, 0) // there is none
	want := [256]int{red: 4 * 1025, green: 1025, white: 1025 + 4097, dim: 4096 * 2, black: 2 * 2049}
	if got := s.use(); *got != want {
		for c, n := range got {
			if n != want[c] {
				t.Errorf("colour %d is needed %d times, not %d", c, n, want[c])
			}
		}
	}
}

// 8 textures fill a bank of 32 KB.
func TestBanks(t *testing.T) {
	for n, banks := range map[int]int{1: 1, 7: 1, 8: 1, 9: 2, 16: 2, 17: 3} {
		s := NewStore(map[int]*art.Tile{1: flat(1, 1, red)}, testPalette(), nil)
		s.Object(1, 0, 1, 1)
		for i := range n - 1 {
			s.Wall(Key{Picture: 1, W: 1 << i % 64, H: 1, Swap: i}, 1)
		}
		s.Arrange(0)
		if got := s.Banks(); got != banks {
			t.Errorf("%d textures fill %d banks, not %d", n, got, banks)
		}
		if err := s.Check(10, 10+banks-1); err != nil {
			t.Errorf("%d textures: %v", n, err)
		}
		want := fmt.Sprintf("the textures need %d KB, but only %d KB are free", 32*banks, 32*(banks-1))
		if err := s.Check(10, 10+banks-2); err == nil || err.Error() != want {
			t.Errorf("%d textures: %v, not %q", n, err, want)
		}
	}
}

// Whatever is asked for: the limit holds as far as that is possible, and a see-through texture is
// never shown by a solid one, nor the other way round.
func TestReplaceMany(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 3))
	tiles := map[int]*art.Tile{}
	for i := range 200 {
		tiles[i] = tile(4, 4)
		for range 16 {
			tiles[i].Pixels = append(tiles[i].Pixels, byte(1+r.IntN(255)))
		}
		if i%10 == 0 {
			tiles[i].Kind, tiles[i].Frames = art.Forward, r.IntN(4)
		}
	}
	var keys []Key
	seen := map[Key]bool{}
	for range 120 {
		k := Key{Picture: r.IntN(200), W: 1 << r.IntN(7), H: 1 << r.IntN(7), SeeThrough: r.IntN(4) == 0}
		if !seen[k] {
			seen[k] = true
			keys = append(keys, k)
		}
	}
	for _, limit := range []int{100, 40, 9, 2, 1} {
		s := NewStore(tiles, testPalette(), nil)
		for _, k := range keys {
			s.Wall(k, 1+r.Int64N(1000))
		}
		s.Arrange(limit)
		all := data(s)
		used := map[Place]bool{}
		for _, k := range keys {
			first, n := s.Wall(k, 0)
			for i := range n {
				used[first+Place(i)] = true
				for _, v := range texture(all, first+Place(i)) {
					// a solid texel has bit 3; plus 1, it is 9 to 16 in its lower four bits, or 0
					if solid := v&15 >= 8; !k.SeeThrough && !solid || k.SeeThrough && v != 0 && (v-1)&15 < 8 {
						t.Fatalf("limit %d: %+v shows texel %02X", limit, k, v)
					}
				}
			}
			own := &s.walls[s.wallAt[k]]
			if as := &s.walls[own.as]; as.key.SeeThrough != k.SeeThrough || as.as != own.as {
				t.Fatalf("limit %d: %+v is shown by %+v", limit, k, as.key)
			}
		}
		stored, _ := s.Textures()
		if stored != len(used) {
			t.Errorf("limit %d: %d textures are stored, but %d are shown", limit, stored, len(used))
		}
		// an animation can take the last place of the solid ones, or of the others
		if stored > max(limit, 2*4) {
			t.Errorf("limit %d: %d are stored", limit, stored)
		}
	}
}

func TestSameTwice(t *testing.T) {
	tiles, r := map[int]*art.Tile{}, rand.New(rand.NewPCG(1, 4))
	for i := range 60 {
		tiles[i] = tile(1+r.IntN(50), 1+r.IntN(50))
		for range tiles[i].W * tiles[i].H {
			tiles[i].Pixels = append(tiles[i].Pixels, byte(1+r.IntN(255)))
		}
	}
	convert := func() ([]byte, []byte, Ramps) {
		s := NewStore(tiles, testPalette(), nil)
		for pass := range 2 {
			for i := range 60 {
				s.Wall(Key{Picture: i, W: 16, H: 32, SeeThrough: i%3 == 0}, int64(1+i*i%17))
				s.Number(i, 0, 1+i%32, 1+i*7%32)
				s.Floor(i, 0)
			}
			if pass == 0 {
				s.Arrange(40)
			}
		}
		return s.Data(), s.Table(10), *s.Ramps
	}
	a, b, c := convert()
	for range 3 {
		x, y, z := convert()
		if !bytes.Equal(a, x) || !bytes.Equal(b, y) || c != z {
			t.Fatal("the same pictures give other bytes the second time")
		}
	}
}

// What was not asked for before everything got its place cannot have one.
func TestNotAnnounced(t *testing.T) {
	for name, ask := range map[string]func(s *Store){
		"a texture": func(s *Store) { s.Wall(Key{Picture: 1, W: 2, H: 1}, 1) },
		"a picture": func(s *Store) { s.Object(1, 0, 2, 1) },
	} {
		s := NewStore(map[int]*art.Tile{1: flat(1, 1, red)}, testPalette(), nil)
		s.Wall(Key{Picture: 1, W: 1, H: 1}, 1)
		s.Object(1, 0, 1, 1)
		s.Arrange(0)
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s that nobody announced has a place", name)
				}
			}()
			ask(s)
		}()
	}
}
