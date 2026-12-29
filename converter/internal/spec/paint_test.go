// SPDX-License-Identifier: GPL-2.0-or-later

package spec

import (
	"math"
	"slices"

	"slipway/internal/level"
)

// A list is drawn four times with textures and gradients that say where they are read. A texel keeps
// brightness 15, which shading takes at most 9 off, so its ramp, 0 to 15, comes through.
const (
	columnProbe = iota // upper bits of the texel's column; a gradient of one colour
	rowProbe           // upper bits of its row; the page of the gradient
	lowProbe           // lower bits of both; the place in the page
	nameProbe          // which texture it is; a gradient of one colour
	probes
)

// probeBanks holds the banks for the first three, and one for each name of the last one.
var probeBanks = func() (banks [nameProbe][]byte) {
	for k := range banks {
		banks[k] = make([]byte, 0x8000)
		for i := range banks[k] {
			row, col := i&63, i>>6&63
			banks[k][i] = byte([]int{col >> 2, row >> 2, col&3<<2 | row&3}[k]<<4 | 15)
		}
	}
	return banks
}()

var nameBanks = func() (banks [64][]byte) {
	for n := range banks {
		banks[n] = make([]byte, 0x8000)
		for i := range banks[n] {
			banks[n][i] = byte(textureName(n, 8+i>>12)<<4 | 15)
		}
	}
	return banks
}()

// textureName is a number from 0 to 15 that changes with every bit of a bank or a slot.
func textureName(bank, slot int) int {
	n := bank<<3 | slot&7
	return (n ^ n>>4 ^ n>>8) & 15
}

func probeBank(k int) func(int) []byte {
	return func(n int) []byte {
		if k == nameProbe {
			return nameBanks[n]
		}
		return probeBanks[k]
	}
}

// probeViews returns a window with the gradients of each probe.
func probeViews(v *View) (out [probes]*View) {
	for k := range out {
		p := *v
		p.Tables = slices.Clone(v.Tables)
		for i := range p.Tables[gradientAt:] {
			p.Tables[gradientAt+i] = []byte{15, byte(i >> 8), byte(i), 15}[k]
		}
		out[k] = &p
	}
	return out
}

// pixels is what the four pictures show.
type pixels [probes][]byte

// probed holds them without the things that are drawn later, and with them.
type probed struct{ walls, all pixels }

func (s *shot) probe(views *[probes]*View) *probed {
	var out probed
	for k, v := range views {
		p := NewPicture(v, probeBank(k))
		p.Clear(s.cam.Horizon - 1)
		for i := range s.w.List {
			p.Run(&s.w.List[i])
		}
		out.walls[k] = slices.Clone(p.Pixels)
		p.DrawLater()
		out.all[k] = p.Pixels
	}
	return &out
}

// planes compares what floors and ceilings are filled with: colour, light, and the place in the gradient.
func (s *shot) planes(p *probed, t *tally) {
	e, v, cam := s.e, s.w.View, s.cam
	shade := e.fy * math.Exp2(float64(v.LightShift)) / 1024 // depth of a step of shade
	for i, l := range s.labels {
		piece, _, part := unlabel(l)
		if part != Ceiling && part != Floor {
			continue
		}
		r, up := &s.w.Level.Rooms[s.w.Level.Pieces[piece].Room], part == Ceiling
		paint, flag := painted(r, up)
		base := int(p.walls[columnProbe][i])
		page, place := (int(p.walls[rowProbe][i])-base+15)&255, (int(p.walls[lowProbe][i])-base+15)&255
		x, y := i%v.W, i/v.W
		t.exact(planePaint, base == paint.Ramp<<4|15-paint.Light && page&1 == x&1, s, i)
		class, slope := page>>1, r.FloorSlope
		if up {
			slope = r.CeilingSlope
		}
		switch {
		case flag == level.Water:
			t.exact(planeClass, class == waterClass+s.w.Phase&3, s, i)
		case flag != 0:
			t.exact(planeClass, class == skyClass, s, i)
			slope = nil // a sky hangs level
		}
		if slope == nil {
			t.exact(planeRow, place == 128-cam.Horizon+y+1, s, i)
		}
		if flag != 0 {
			continue
		}
		high := math.Abs(planeHeight(r, up, e.x, e.y) - e.z)
		// the 16 classes are heights of 8 to 512 units
		near := func(h float64) int { return int(math.Round(math.Log2(min(max(h, 8), 512)/8) * 2.5)) }
		if slope == nil {
			t.exact(planeClass, class == near(high*.99) || class == near(high*1.01), s, i)
			continue
		}
		// The gradient of a sloping plane is moved up or down, as far as its page goes.
		slant := func(x int) float64 { // rows by which the plane rises over a level one where it is infinitely far away
			dx, dy := e.ahead(float64(x))
			return (dx*float64(slope.East) + dy*float64(slope.North)) / 4096 * e.fy
		}
		fits := func(x int) bool {
			begin := float64(128-cam.Horizon) + slant(x)
			return begin >= 0 && begin <= float64(255-v.H)
		}
		if fits(0) && fits(v.W-1) {
			t.add(planeRow, math.Abs(float64(place-(128-cam.Horizon+y+1))-slant(x)), s, i)
			t.exact(planeClass, class == near(high*.99) || class == near(high*1.01), s, i)
			continue
		}
		// It does not go far enough. What the walk picks instead has the right shade in the middle only: halfway from
		// the horizon to the edge of a level view.
		depth := math.Abs(high * e.fy / (e.rise(y)*e.fy - slant(x)))
		drawn := 8 * math.Exp2(float64(class)*.4) * e.fy / math.Abs(float64(place)-127.5)
		off := math.Abs(min(depth/shade, 7) - min(drawn/shade, 7))
		t.add(steepShades, off, s, i)
		middle := cam.Horizon + v.H/4
		if up {
			middle = cam.Horizon - v.H/4
		}
		if max(y+1-middle, middle-y-1, x-v.W/2, v.W/2-x) < 2 {
			t.add(middleShades, off, s, i)
		}
	}
}

// surface is something flat with a texture on it.
type surface struct {
	kind          measure
	part          level.Part
	x, y, ex, ey  float64 // its left end and the way to its right end, units
	along, across float64 // texels
	tall          float64 // texels, of a flat object
	peg           float64 // height that the texture hangs from
	lights        []int   // an object is in the light of the piece in which it is drawn: one of these
	closest       float64 // a nearer place is drawn as if it were farther away
}

// surfaces finds what a label names. They are the same in all views of a level.
type surfaces struct {
	w      *Walker
	known  map[int32]*surface
	lights [][]int // for each object
}

func newSurfaces(w *Walker) *surfaces {
	s := &surfaces{w: w, known: map[int32]*surface{}, lights: make([][]int, len(w.Level.Objects))}
	for _, p := range w.Level.Pieces {
		for _, n := range p.Objects {
			light := min(max(w.Level.Objects[n].Light+w.Level.Rooms[p.Room].Light, 0), 7)
			if !slices.Contains(s.lights[n], light) {
				s.lights[n] = append(s.lights[n], light)
			}
		}
	}
	return s
}

// of returns the part of a wall, the see-through wall or the flat object that a label names.
func (s *surfaces) of(l int32) *surface {
	if on := s.known[l]; on != nil {
		return on
	}
	var on *surface
	var parts []level.Part // which are drawn at the same scale
	if l < 1<<11 {
		o := &s.w.Level.Objects[l-1]
		on = &surface{kind: flats, part: o.Flat.Part, x: float64(o.X) / 8, y: float64(o.Y) / 8, ex: float64(o.DX) / 8, ey: float64(o.DY) / 8,
			along: float64(o.Flat.Along) / 16, across: float64(o.Flat.Across) / 4, peg: float64(o.High) / 8, lights: s.lights[l-1]}
		on.tall = float64(o.High-o.Low) / 8 * math.Abs(float64(o.Flat.Scale)) / 16384
		parts = []level.Part{o.Flat.Part}
	} else {
		piece, side, part := unlabel(l)
		p := &s.w.Level.Pieces[piece]
		at, next := &p.Sides[side], p.Sides[(side+1)%len(p.Sides)].At
		on = &surface{kind: walls, x: float64(at.At.X) / 8, y: float64(at.At.Y) / 8, ex: float64(next.X-at.At.X) / 8, ey: float64(next.Y-at.At.Y) / 8,
			along: float64(at.Along) / 16, across: float64(at.Across) / 4}
		n, light := 0, at.Light
		switch part {
		case Lower:
			n, light = 1, at.LightBelow
		case Masked:
			n, on.kind = 2, grates
		}
		room := &s.w.Level.Rooms[p.Room]
		if !at.SameLight {
			light = min(max(light+room.Light, 0), 7)
		}
		on.part, on.lights, parts = at.Look[n], []int{light}, at.Look
		heights := []int{level.OwnCeiling: room.Ceiling, level.OwnFloor: room.Floor}
		if at.Next != level.None {
			other := &s.w.Level.Rooms[s.w.Level.Pieces[at.Next].Room]
			heights = append(heights, other.Ceiling, other.Floor, min(room.Ceiling, other.Ceiling), max(room.Floor, other.Floor))
		}
		on.peg = float64(heights[on.part.Hangs]) / 8
	}
	on.closest = 4096 * float64(s.w.View.FocalY) / 65536 / float64(int(MaxScale)<<closest(parts...)) / .999
	s.known[l] = on
	return on
}

// texel is what the probes say about a pixel: the middle of a texel, how much is taken off its light, and the name
// of its texture. Texels of textures that can be seen through are stored plus 1.
func (p *pixels) texel(i, stored int) (column, row, shade float64, name int) {
	a, b, c := int(p[columnProbe][i]), int(p[rowProbe][i]), int(p[lowProbe][i])
	return float64(a>>4<<2|c>>6) + .5, float64(b>>4<<2|c>>4&3) + .5, float64(15 - a&15 - stored), int(p[nameProbe][i]) >> 4
}

// darker tells how far a shade is from the right ones. Steps of shade are rounded down, so all that is less than
// a step lighter is right.
func darker(shade float64, lights []int, steps, most float64) float64 {
	off := math.Inf(1)
	for _, light := range lights {
		dark := min(most, float64(light)+steps)
		off = min(off, max(shade-dark, dark-1-shade))
	}
	return off
}

// surface compares a pixel with the place where its ray meets a surface. How far a texel is off counts beyond
// half a texel and one row down, or a quarter of a column across. What is too near may be off by a whole column.
func (s *shot) surface(on *surface, p *pixels, stored, i int, t *tally) {
	e, v := s.e, s.w.View
	x, y := i%v.W, i/v.W
	dx, dy := e.ahead(float64(x))
	ax, ay, turn := on.x-e.x, on.y-e.y, dx*on.ey-dy*on.ex
	depth, share := (ax*on.ey-ay*on.ex)/turn, (ax*dy-ay*dx)/turn
	column, row, shade, name := p.texel(i, stored)
	tex := on.part.Texture
	if n := on.part.Changing; n != level.None {
		tex.Bank, tex.Slot = int(s.w.Now[n])&63, int(s.w.Now[n])>>12
	}
	t.exact(on.kind+names, name == textureName(tex.Bank, tex.Slot), s, i)
	t.add(on.kind+shades, darker(shade, on.lights, 1024*depth/e.fy/float64(int(1)<<v.LightShift), 8), s, i)
	apart := func(a, b float64) float64 { return math.Abs(math.Remainder(a-b, 64)) - .5 }
	scale := float64(on.part.Scale) / 16384
	below := (on.peg - e.z - e.rise(y)*depth) * scale // where the texture hangs from
	down := float64(on.part.Down)/4 + below
	if on.part.Flipped {
		down = 64 - down
	}
	per := scale * depth / e.fy // texels down in a row
	want := on.across + on.along*share + float64(tex.Shift)
	off := apart(column, want)
	if math.Abs(math.Remainder(down, 64)) < 1+2*per {
		// Rows are counted up to the repeat of a texture, and one too many is read from the next column: of
		// each four columns, the one after the last is the first.
		four := math.Floor(column/4) * 4
		for _, next := range []float64{1, 3} {
			off = min(off, apart(four+math.Mod(column-four+next, 4), want))
		}
	}
	wide := math.Abs(on.along * depth / e.fx / turn) // texels across in a column
	if depth < on.closest {
		t.add(nearAcross, (off-wide)/6, s, i)
		t.add(nearDown, apart(row, down)-per, s, i)
		return
	}
	t.add(on.kind+texelsAcross, off-wide/4, s, i)
	t.add(on.kind+texelsDown, apart(row, down)-per, s, i)
	if on.kind == flats {
		beside := on.beside(column, row)
		off := 2 * beside
		// The texels in a row are rounded by up to 1/512, which adds up with the rows from the horizon.
		edge := min(math.Abs(share), math.Abs(1-share))*math.Abs(on.along) <= wide ||
			min(math.Abs(below), math.Abs(on.tall-below)) <= per+math.Abs(e.rise(y))*e.fy/512
		if off > 0 && !edge {
			off++
		} else if off > 0 && beside <= math.Ceil(max(wide, per)) {
			off = 2
		}
		t.add(besideFlats, off, s, i)
	}
}

// beside tells how many texels a texel is outside of the picture of a flat object. Several pictures can
// share a texture.
func (on *surface) beside(column, row float64) float64 {
	out := func(at, first, last float64) float64 { // around the texture, on the shorter way
		after := math.Mod(math.Floor(at)-math.Floor(first)+128, 64)
		if wide := math.Floor(last) - math.Floor(first); after > wide {
			return min(after-wide, 64-after)
		}
		return 0
	}
	top := float64(on.part.Down) / 4
	if on.part.Flipped {
		top = 64 - top - on.tall
	}
	return max(out(column, min(on.across, on.across+on.along), max(on.across, on.across+on.along)), out(row, top, top+on.tall))
}

// sprite compares a pixel of an object that faces the viewer.
func (s *shot) sprite(n int, lights []int, p *pixels, i int, t *tally) {
	e, v, o := s.e, s.w.View, &s.w.Level.Objects[n]
	img := &s.w.Images[o.Picture]
	x, y := float64(o.X)/8-e.x, float64(o.Y)/8-e.y
	depth := x*e.cos + y*e.sin
	wide, tall := float64(o.DX)/4, float64(o.High-o.Low)/8
	column, row, shade, name := p.texel(i, 1)
	t.exact(sprites+names, name == textureName(img.Bank, img.Slot), s, i)
	t.add(sprites+shades, darker(shade, lights, 1024*depth/e.fy/float64(int(1)<<v.LightShift), 7), s, i)
	right := (float64(2*(i%v.W)+1)/float64(v.W) - 1) * depth // of the middle of the picture
	at := (right-(x*e.sin-y*e.cos))/wide + .5                // 0 to 1 across the object
	if o.Mirrored {
		at = 1 - at
	}
	per := float64(img.Columns) / wide
	t.add(sprites+texelsAcross, math.Abs(column-float64(img.Column)-at*float64(img.Columns))-.5-depth/e.fx*per/4, s, i)
	per = float64(img.Rows) / tall
	below := float64(o.High)/8 - e.z - e.rise(i/v.W)*depth // the upper edge
	// Its edges are rounded to whole rows, and the picture is stretched between them. How many texels a row
	// has is rounded to 1/256, which adds up if the upper edge is far above the window. The scale is rounded to
	// 1/4,096 row for each unit of depth, which adds up with the height above the eye.
	rows := 1.5 + math.Abs(float64(o.High)/8-e.z)/4096
	t.add(sprites+texelsDown, math.Abs(row-float64(img.Row)-below*per)-.5-rows*depth/e.fy*per-below*e.fy/depth/256, s, i)
}

// textures compares all pixels of walls, and then all of what is drawn over them.
func (s *shot) textures(p *probed, known *surfaces, t *tally) {
	for i, l := range s.labels {
		if _, _, part := unlabel(l); part == Upper || part == Lower {
			s.surface(known.of(l), &p.walls, 0, i, t)
		}
	}
	for i, l := range s.over {
		switch {
		case l == 0:
		case l < 1<<11 && s.w.Level.Objects[l-1].Flat == nil:
			s.sprite(int(l-1), known.lights[l-1], &p.all, i, t)
		default:
			s.surface(known.of(l), &p.all, 1, i, t)
		}
	}
}
