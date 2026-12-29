// SPDX-License-Identifier: GPL-2.0-or-later

package spec

import (
	"fmt"
	"math"
	"math/rand"
	"slices"

	"slipway/internal/cells"
	"slipway/internal/level"
)

// This is the walk once more in the plainest way there is: a ray for every pixel, with floating
// point numbers. It shares no code with the walk that it checks.

type exact struct {
	v     *View
	l     *level.Level
	cam   Camera
	up    float64                                           // added to the eye
	enter func(piece int, x, y, from, to float64)           // called for each piece that a ray crosses
	leave func(piece, side int, x, y, depth, share float64) // and for each side
}

// what a ray meets. part is Upper or Lower for the parts of a side, Ceiling or Floor.
type hit struct {
	piece, side int
	part        Op
	x, y, z     float64 // depth
	along       float64 // 0 to 1 along the side
}

func testView(name string) *View {
	v, err := WalkView(name)
	if err != nil {
		panic(err)
	}
	return v
}

func height(stored int, s *level.Slope, x, y float64) float64 {
	h := float64(stored) / 8
	if s != nil {
		h += ((x-float64(s.X)/8)*float64(s.East) + (y-float64(s.Y)/8)*float64(s.North)) / 4096
	}
	return h
}

func planeHeight(r *level.Room, ceiling bool, x, y float64) float64 {
	if ceiling {
		return height(r.Ceiling, r.CeilingSlope, x, y)
	}
	return height(r.Floor, r.FloorSlope, x, y)
}

// column follows the rays of a column. Each entry of the result is what a row shows, from the top.
func (e *exact) column(c float64) []hit {
	v := e.v
	t := (2*c + 1 - float64(v.W)) / float64(v.W)
	angle := float64(e.cam.Angle&^15) * 2 * math.Pi / 65536 // the engine has 4,096 directions
	sin, cos := math.Sincos(angle)
	dx, dy := cos+t*sin, sin-t*cos
	fy := float64(v.FocalY) / 65536
	x0, y0, z0 := float64(e.cam.X)/2048, float64(e.cam.Y)/2048, float64(e.cam.Z)/2048+e.up
	out := make([]hit, v.H)
	open := make([]bool, v.H)
	for i := range open {
		open[i] = true
	}
	left := v.H
	piece, from := e.cam.Piece, 0.0
	for steps := 0; left > 0; steps++ {
		if steps > 5000 {
			panic("a ray does not end")
		}
		p := &e.l.Pieces[piece]
		r := &e.l.Rooms[p.Room]
		// the side through which it leaves: its start is on the left of the ray, its end on the right
		best, depth, share := -1, math.Inf(1), 0.0
		for i, s := range p.Sides {
			b := p.Sides[(i+1)%len(p.Sides)].At
			ax, ay := float64(s.At.X)/8-x0, float64(s.At.Y)/8-y0
			bx, by := float64(b.X)/8-x0, float64(b.Y)/8-y0
			if !(dx*ay-dy*ax >= 0 && dx*by-dy*bx < 0) {
				continue
			}
			ex, ey := bx-ax, by-ay
			best, depth = i, (ax*ey-ay*ex)/(dx*ey-dy*ex)
			if math.Abs(ex) > math.Abs(ey) {
				share = (dx*depth - ax) / ex
			} else {
				share = (dy*depth - ay) / ey
			}
		}
		if best < 0 {
			panic(fmt.Sprintf("no side is behind piece %d", piece))
		}
		depth = math.Max(depth, from)
		x, y := x0+dx*depth, y0+dy*depth
		if e.enter != nil {
			e.enter(piece, dx, dy, from, depth)
			e.leave(piece, best, x, y, depth, share)
		}
		s := &p.Sides[best]
		var other *level.Room
		openSky, openVoid := false, false // between two skies nothing ends
		if s.Next != level.None {
			other = &e.l.Rooms[e.l.Pieces[s.Next].Room]
			both := r.Flags & other.Flags
			openSky, openVoid = both&level.SkyCeiling != 0, both&level.SkyFloor != 0
		}
		for i := range out {
			if !open[i] {
				continue
			}
			up := float64(e.cam.Horizon - (i + 1))
			h := z0 + up*depth/fy
			ceiling, floor := planeHeight(r, true, x, y), planeHeight(r, false, x, y)
			part := Next
			switch {
			case h > ceiling && !openSky:
				part = Ceiling
			case h <= floor && !openVoid:
				part = Floor
			case other == nil:
				part = Upper
			case h > planeHeight(other, true, x, y) && !openSky:
				part = Upper
			case h <= planeHeight(other, false, x, y) && !openVoid:
				part = Lower
			}
			if part == Next {
				continue
			}
			out[i], open[i] = hit{piece, best, part, x, y, depth, share}, false
			left--
		}
		from = depth
		piece = s.Next
	}
	return out
}

// Labels: piece, side and part. The planes have side 31 and more than sides can have.
func label(piece, side int, part Op) int32 {
	if part == Sprite {
		return int32(piece + 1) // an object; no other label is this small
	}
	if side == level.None {
		side = 32
	}
	return int32((piece+1)<<11 | side<<5 | int(part))
}

func unlabel(l int32) (piece, side int, part Op) { return int(l>>11) - 1, int(l >> 5 & 63), Op(l & 31) }

// alike tells whether a drawn label shows the same as a ray. Planes that go on across a side may bear
// the name of either piece.
func (e *exact) alike(drawn int32, h *hit) bool {
	piece, side, part := unlabel(drawn)
	if part != h.part {
		return false
	}
	if part != Ceiling && part != Floor {
		return piece == h.piece && side == h.side
	}
	a, b := &e.l.Rooms[e.l.Pieces[piece].Room], &e.l.Rooms[e.l.Pieces[h.piece].Room]
	if a == b {
		return true
	}
	up := part == Ceiling
	paint := func(r *level.Room) (level.Paint, uint8) {
		if up {
			if r.Flags&level.SkyCeiling != 0 {
				return level.Paint{Ramp: r.CeilingPaint.Ramp}, level.SkyCeiling
			}
			return level.Paint{Ramp: r.CeilingPaint.Ramp, Light: min(max(r.CeilingPaint.Light+r.Light, 0), 7)}, 0
		}
		if r.Flags&level.SkyFloor != 0 {
			return level.Paint{Ramp: r.FloorPaint.Ramp}, level.SkyFloor
		}
		return level.Paint{Ramp: r.FloorPaint.Ramp, Light: min(max(r.FloorPaint.Light+r.Light, 0), 7)}, r.Flags & level.Water
	}
	pa, fa := paint(a)
	pb, fb := paint(b)
	if pa != pb || fa != fb {
		return false
	}
	if fa&(level.SkyCeiling|level.SkyFloor) != 0 {
		return true
	}
	return math.Abs(planeHeight(a, up, h.x, h.y)-planeHeight(b, up, h.x, h.y)) < 1
}

// camera picks a place in a piece and a direction to look in.
func camera(l *level.Level, v *View, rnd *rand.Rand) (Camera, bool) {
	piece := rnd.Intn(len(l.Pieces))
	p := &l.Pieces[piece]
	weight, sum, x, y := make([]float64, len(p.Sides)), 0.0, 0.0, 0.0
	for i := range weight {
		weight[i] = rnd.ExpFloat64()
		sum += weight[i]
	}
	for i, s := range p.Sides {
		x += float64(s.At.X) * weight[i] / sum
		y += float64(s.At.Y) * weight[i] / sum
	}
	cam := Camera{X: int64(x * 256), Y: int64(y * 256), Angle: uint16(rnd.Intn(65536)), Piece: piece}
	for i, s := range p.Sides {
		n := p.Sides[(i+1)%len(p.Sides)].At
		a, b := cells.Point{X: s.At.X << 8, Y: s.At.Y << 8}, cells.Point{X: n.X << 8, Y: n.Y << 8}
		if cells.Turn(a, b, cells.Point{X: cam.X, Y: cam.Y}) <= 0 {
			return cam, false
		}
	}
	r := &l.Rooms[p.Room]
	low, high := planeHeight(r, false, x/8, y/8), planeHeight(r, true, x/8, y/8)
	if high-low < 4 {
		return cam, false
	}
	eye := low + 1 + (high-low-2)*rnd.Float64()
	if rnd.Intn(4) > 0 {
		eye = math.Min(low+40, (low+high)/2)
	}
	cam.Z = int64(eye * 2048)
	cam.Horizon = v.H/2 + 1
	if rnd.Intn(3) == 0 {
		cam.Horizon = 1 + rnd.Intn(v.H)
	}
	return cam, true
}

// jitters is how far rounding may move a corner, in columns, and an edge, in units. A sliver that lies
// between the middles of two columns can show then, or a floor at the height of the eye.
var jitters = [4]struct{ columns, height float64 }{{-0.03, 0}, {0.03, 0}, {0, -1. / 28}, {0, 1. / 28}}

// compare draws a view in both ways. off[n] counts pixels whose label is found n pixels away; the
// last entry counts the ones that are farther away than all others.
func compare(w *Walker, bank func(int) []byte, cam Camera, off []int) (*Picture, []hit, []bool) {
	v := w.View
	p := NewPicture(v, bank)
	p.Labels = make([]int32, v.W*v.H)
	w.LabelFor = label
	w.Walk(p, cam)
	e := exact{v: v, l: w.Level, cam: cam}
	rays := make([]hit, v.W*v.H)
	for c := range v.W {
		for y, h := range e.column(float64(c)) {
			rays[y*v.W+c] = h
		}
	}
	bad := make([]bool, v.W*v.H)
	for x := range v.W {
		var beside [len(jitters)][]hit
		for y := range v.H {
			away := len(off) - 1
			drawn := p.Labels[y*v.W+x]
			for d := 0; d < away; d++ {
				for yy := max(0, y-d); yy <= min(v.H-1, y+d) && d < away; yy++ {
					for xx := max(0, x-d); xx <= min(v.W-1, x+d); xx++ {
						if max(xx-x, x-xx, yy-y, y-yy) == d && e.alike(drawn, &rays[yy*v.W+xx]) {
							away = d
							break
						}
					}
				}
			}
			for k := 0; k < len(jitters) && away > 1; k++ {
				if beside[k] == nil {
					moved := e
					moved.up = jitters[k].height
					beside[k] = moved.column(float64(x) + jitters[k].columns)
				}
				for yy := max(0, y-1); yy <= min(v.H-1, y+1); yy++ {
					if e.alike(drawn, &beside[k][yy]) {
						away = 1
					}
				}
			}
			off[away]++
			bad[y*v.W+x] = away > 1
		}
	}
	return p, rays, bad
}

// Textures that say where they are read: every texel has brightness 15, which shading takes at most 8
// off, and the ramp is a part of its column and its row.
func probes() (banks [3][]byte) {
	for k := range banks {
		banks[k] = make([]byte, 0x8000)
		for i := range banks[k] {
			row, col := i&63, i>>6&63
			banks[k][i] = byte([]int{col >> 2, row >> 2, col&3<<2 | row&3}[k]<<4 | 15)
		}
	}
	return banks
}

// textures compares where the textures of a view are read, and how dark they are. The results count
// pixels by how many texels they are off, beyond what one pixel more or less makes; the last entry
// counts all others. Walls that are too near to be drawn exactly are left out; it returns their pixels.
func textures(w *Walker, cam Camera, rays []hit, labels []int32, across, down, shades []int) (near int, err error) {
	v := w.View
	var pictures [3]*Picture
	for k, bank := range probes() {
		p := NewPicture(v, func(int) []byte { return bank })
		p.Clear(cam.Horizon - 1)
		for i := range w.List {
			if c := &w.List[i]; c.Op != Later {
				p.Run(c)
			}
		}
		pictures[k] = p
	}
	count := func(list []int, off float64) { list[min(int(math.Ceil(max(off, 0))), len(list)-1)]++ }
	apart := func(a, b float64) float64 { return math.Abs(math.Remainder(a-b, 64)) }
	for i := range rays {
		h := &rays[i]
		piece, side, part := unlabel(labels[i])
		if part != Upper && part != Lower || part != h.part || piece != h.piece || side != h.side {
			continue
		}
		s := &w.Level.Pieces[piece].Sides[side]
		n, light := 0, s.Light
		if part == Lower {
			n, light = 1, s.LightBelow
		}
		look := &s.Look[n]
		if look.Scale == 0 {
			return 0, fmt.Errorf("a part without texture is drawn")
		}
		if 4096*float64(v.FocalY)/65536/h.z > float64(int(MaxScale)<<closest(s.Look...))*.999 {
			near++
			continue
		}
		a, b, c := int(pictures[0].Pixels[i]), int(pictures[1].Pixels[i]), int(pictures[2].Pixels[i])
		column, row := float64(a>>4<<2|c>>6)+.5, float64(b>>4<<2|c>>4&3)+.5
		room := &w.Level.Rooms[w.Level.Pieces[piece].Room]
		var other *level.Room
		if s.Next != level.None {
			other = &w.Level.Rooms[w.Level.Pieces[s.Next].Room]
		}
		perPixel := h.z / (float64(v.FocalX) / 65536) // units
		next := w.Level.Pieces[piece].Sides[(side+1)%len(w.Level.Pieces[piece].Sides)].At
		length := math.Hypot(float64(next.X-s.At.X), float64(next.Y-s.At.Y)) / 8
		// how much of the side a pixel covers grows if it is seen at a flat angle
		x, y := h.x-float64(cam.X)/2048, h.y-float64(cam.Y)/2048
		face := math.Abs(x*float64(next.Y-s.At.Y)-y*float64(next.X-s.At.X)) / 8 / length / math.Hypot(x, y)
		along := float64(s.Along) / 16
		u := float64(s.Across)/4 + along*h.along + float64(look.Texture.Shift)
		count(across, apart(column, u)-.5-math.Abs(along)/length*perPixel/face)
		scale := float64(look.Scale) / 16384
		up := float64(cam.Horizon-(i/v.W+1)) - .5
		focal := float64(v.FocalY) / 65536
		t := float64(look.Down)/4 + (float64(w.hang(look.Hangs, room, other))/8-float64(cam.Z)/2048-up*h.z/focal)*scale
		if look.Flipped {
			t = 64 - t
		}
		count(down, apart(row, t)-.5-scale*h.z/focal)
		if !s.SameLight {
			light = min(max(light+room.Light, 0), 7)
		}
		dark := math.Min(8, float64(light)+1024*h.z/focal/float64(int(1)<<v.LightShift))
		count(shades, math.Max(float64(15-a&15)-dark, dark-1-float64(15-a&15))-.01)
	}
	return near, nil
}

// valid checks what engine/include/draw.inc asks of whoever writes a list.
func valid(v *View, horizon int, images []Image, list []Command) error {
	if n := Bytes(list); n > ListBytes {
		return fmt.Errorf("the list has %d bytes", n)
	}
	later, width := 0, 0
	var x0, n int
	var s, u []int
	var check func(c *Command, inside bool, from, to int) error
	check = func(c *Command, inside bool, from, to int) error {
		signed := func(k int) int { return int(int16(c.W[k])) }
		switch c.Op {
		case Wall, Plain, Bare:
			x0, n = int(c.W[0]&255), int(c.W[0]>>8)
			if n < 1 || x0 < from || x0+n > to {
				return fmt.Errorf("columns %d to %d of %d to %d", x0, x0+n-1, from, to-1)
			}
			s, u = nil, nil
			if c.Op != Bare {
				s = steps(c.W[1:], n)
				for _, k := range s {
					if k < MinScale || k > MaxScale {
						return fmt.Errorf("the scale is %d", k)
					}
				}
			}
			if c.Op == Wall {
				last := int64(int32(uint32(c.W[6])<<16|uint32(c.W[5]))) + int64(n-1)*int64(int32(uint32(c.W[8])<<16|uint32(c.W[7])))
				if last > 32767<<16 || last < -32768<<16 {
					return fmt.Errorf("u x s / 64 is %d", last>>16)
				}
				u = steps(c.W[5:], n)
			}
		case Solid, Top, Bottom:
			if s == nil {
				return fmt.Errorf("a flat edge has no scale")
			}
			if signed(0) < signed(1) {
				return fmt.Errorf("the edges of command %d are the wrong way round", c.Op)
			}
		case TopLines, BottomLines:
			for k := 0; k < 8; k += 4 {
				at, step := int64(int32(uint32(c.W[k+1])<<16|uint32(c.W[k]))), int64(int32(uint32(c.W[k+3])<<16|uint32(c.W[k+2])))
				if end := at + step*int64(n-1); end > 32767<<16 || end < -32768<<16 {
					return fmt.Errorf("an edge ends at row %d", end>>16)
				}
			}
		case Ceiling, Floor, CeilingSlope, FloorSlope:
			if p := int(c.W[0] >> 8); p < pageBase || p >= pageBase+42 || (p^x0)&1 != 0 {
				return fmt.Errorf("gradient page %#x at column %d", p, x0)
			}
			if c.Op >= CeilingSlope {
				for _, k := range []int{0, n - 1} {
					if at := (int(c.W[1]) + k*signed(2)) >> 8; at < 0 || at > 255-v.H {
						return fmt.Errorf("a gradient begins at row %d", at)
					}
				}
			}
		case Upper, Lower, Flipped, Masked, MaskedFlipped:
			w := c.W[:]
			if c.Op >= Flipped {
				w = w[1:]
			}
			if u == nil {
				return fmt.Errorf("a texture has no columns")
			}
			if int(w[1]&255) != horizon || w[2] < 2048 || w[2] > 32767 || int(w[3]) != min(32767, 1<<26/int(w[2])) || w[4]&0xFC0 != 0 || w[4] < 0x8000 {
				return fmt.Errorf("a texture has the words %v", w[:5])
			}
			if light := int(w[0]) >> v.LightShift; light > 7 || int(w[0])&(1<<v.LightShift-1) > 63 {
				return fmt.Errorf("a texture has light %d", light)
			}
		case Later:
			from, n := int(c.W[0]&255), int(c.W[0]>>8)
			later, width = later+1, width+n
			if inside || n < 1 || from+n > v.W {
				return fmt.Errorf("something is put off wrongly")
			}
			for i := range c.Sub {
				if err := check(&c.Sub[i], true, from, from+n); err != nil {
					return err
				}
			}
			width := n
			if len(c.Sub) == 1 && c.Sub[0].Op == Sprite {
				w := c.Sub[0].W
				top, bottom := high(int(w[0]), int(w[2])), high(int(w[1]), int(w[2]))
				found := false
				for _, img := range images {
					first, last := int(w[4]), int(w[4])+(width-1)*int(int16(w[5]))
					row := int(w[6]&63) + (top-bottom-1)*int(w[3])>>8
					found = found || int(w[6]>>12) == img.Slot && int(w[6]&63) == img.Row && top > bottom &&
						min(first, last)>>8 >= img.Column && max(first, last)>>8 < img.Column+img.Columns && row < img.Row+img.Rows
				}
				if !found {
					return fmt.Errorf("a picture is read outside of its place: %v in %d columns", w, width)
				}
			}
		case Window, Sprite:
			if !inside {
				return fmt.Errorf("command %d stands alone", c.Op)
			}
		}
		return nil
	}
	for i := range list {
		if err := check(&list[i], false, 0, v.W); err != nil {
			return fmt.Errorf("command %d: %w", i, err)
		}
	}
	if later > MaxLater || width > LaterWidth {
		return fmt.Errorf("%d things with %d columns are put off", later, width)
	}
	return nil
}

// meeting is an object or a see-through wall that a ray meets.
type meeting struct {
	label      int32
	object     *level.Object // nil for a see-through wall
	step       int           // the how manieth piece on the way of the ray it belongs to
	depth      float64
	low, high  float64
	near, side float64 // of an object that faces the viewer: depth and place of its middle
	left       bool    // a flat one is seen from its front
}

// before tells whether a hides b. Within a piece, an object that faces the viewer hides a flat one if its
// middle is on the viewer's side of it, and all objects hide the see-through walls behind the piece.
func (a *meeting) before(b *meeting) bool {
	switch {
	case a.step != b.step:
		return a.step < b.step
	case a.object == nil || b.object == nil:
		return a.object != nil
	case (a.object.Flat == nil) == (b.object.Flat == nil):
		return a.depth < b.depth
	case a.object.Flat != nil:
		return !b.before(a)
	}
	f := b.object
	d := (a.object.X-f.X)*f.DY - (a.object.Y-f.Y)*f.DX
	return d == 0 || (d > 0) == b.left
}

// things draws the objects and see-through walls of a view, all of them opaque, and compares each
// pixel with rays. It counts pixels that show the same, the same a pixel away, and another thing or none.
//
// An object belongs to the first piece of a ray's way in whose list it is and in which it lies. One that
// faces the viewer lies in all of the piece that its middle is in: walls do not cut it there. Positions
// are rounded, so a flat object may lie in a piece or not if it is less than 0.3 units from its edge.
func things(w *Walker, cam Camera, rays []hit) (same, near, wrong int) {
	v := w.View
	solid := make([]byte, 0x8000)
	for i := range solid {
		solid[i] = 255
	}
	p := NewPicture(v, func(int) []byte { return solid })
	p.Things = make([]int32, v.W*v.H)
	w.LabelFor = label
	w.Walk(p, cam)
	slacks := []float64{0, .3, -.3}
	want := make([][3]int32, v.W*v.H)
	for c := range v.W {
		var met [3][]meeting
		steps := map[int]int{}
		e := exact{v: v, l: w.Level, cam: cam}
		x0, y0 := float64(cam.X)/2048, float64(cam.Y)/2048
		sin, cos := math.Sincos(float64(cam.Angle&^15) * 2 * math.Pi / 65536)
		e.enter = func(piece int, dx, dy, _, to float64) {
			steps[piece] = len(steps)
			for _, n := range w.Level.Pieces[piece].Objects {
				o := &w.Level.Objects[n]
				m := meeting{label: int32(n + 1), object: o, step: steps[piece], low: float64(o.Low) / 8, high: float64(o.High) / 8}
				x, y := float64(o.X)/8-x0, float64(o.Y)/8-y0
				face, home := 1.0, false
				if o.Flat == nil {
					m.depth = x*cos + y*sin
					if across := (dx*sin-dy*cos)*m.depth - (x*sin - y*cos); m.depth < 16 || math.Abs(across) > float64(o.DX)/8 {
						continue
					}
					home = w.Level.Pieces[piece].Contains(cells.Point{X: int64(o.X), Y: int64(o.Y)})
				} else {
					ex, ey := float64(o.DX)/8, float64(o.DY)/8
					turn := dx*ey - dy*ex
					m.depth, m.left = (x*ey-y*ex)/turn, turn < 0
					at := (x*dy - y*dx) / turn
					if turn == 0 || m.depth <= 0 || at < 0 || at > 1 || o.OneSided && turn > 0 {
						continue
					}
					face = math.Abs(turn) / math.Hypot(ex, ey)
					room := &w.Level.Rooms[w.Level.Pieces[piece].Room]
					x, y := x0+dx*m.depth, y0+dy*m.depth
					m.low = max(m.low, planeHeight(room, false, x, y))
					if room.Flags&level.SkyCeiling == 0 {
						m.high = min(m.high, planeHeight(room, true, x, y))
					}
				}
				for k, slack := range slacks {
					known := slices.ContainsFunc(met[k], func(o meeting) bool { return o.label == m.label })
					if !known && (home || m.depth <= to+slack/face) {
						met[k] = append(met[k], m)
					}
				}
			}
		}
		e.leave = func(piece, side int, x, y, depth, _ float64) {
			if s := &w.Level.Pieces[piece].Sides[side]; s.Kind == level.Grate {
				for k := range met {
					met[k] = append(met[k], meeting{label: label(piece, side, Masked), step: steps[piece], depth: depth, low: -1e9, high: 1e9})
				}
			}
		}
		e.column(float64(c))
		for i := range v.H {
			h := &rays[i*v.W+c]
			last, ok := steps[h.piece]
			if !ok {
				continue
			}
			up := float64(cam.Horizon-(i+1)) - .5
			for k := range met {
				var best *meeting
				for j := range met[k] {
					m := &met[k][j]
					at := float64(cam.Z)/2048 + up*m.depth/(float64(v.FocalY)/65536)
					// what a ray hits at the end of a piece is behind everything in it, but not behind its last side
					shown := m.step < last || m.step == last && m.object != nil
					if shown && at > m.low && at < m.high && (best == nil || m.before(best)) {
						best = m
					}
				}
				if best != nil {
					want[i*v.W+c][k] = best.label
				}
			}
		}
	}
	for y := range v.H {
		for x := range v.W {
			got := p.Things[y*v.W+x]
			if at := want[y*v.W+x]; got == at[0] || got == at[1] || got == at[2] {
				if got != 0 {
					same++
				}
				continue
			}
			found := false
			for yy := max(0, y-1); yy <= min(v.H-1, y+1); yy++ {
				for xx := max(0, x-1); xx <= min(v.W-1, x+1); xx++ {
					found = found || slices.Contains(want[yy*v.W+xx][:], got)
				}
			}
			if found {
				near++
			} else {
				wrong++
			}
		}
	}
	return same, near, wrong
}

// beside counts the pixels of flat pictures, and those that show a texel beside the picture: several
// pictures share a texture. The view must have been drawn by things, for the labels.
func beside(w *Walker, cam Camera) (all, wrong int) {
	v := w.View
	labels := w.Picture.Things
	var pictures [3]*Picture
	for k, bank := range probes() {
		p := NewPicture(v, func(int) []byte { return bank })
		p.Clear(cam.Horizon - 1)
		for i := range w.List {
			p.Run(&w.List[i])
		}
		p.DrawLater()
		pictures[k] = p
	}
	for i, l := range labels {
		if l <= 0 || l >= 1<<11 || w.Level.Objects[l-1].Flat == nil {
			continue
		}
		f, object := w.Level.Objects[l-1].Flat, &w.Level.Objects[l-1]
		// nearer than the texture can be enlarged
		if t := (thing{number: int(l - 1), Object: object}); w.find(&t) && t.line.scale(i%v.W).at(0) >= int64(MaxScale)<<closest(f.Part) {
			continue
		}
		// texels of see-through textures are stored plus 1
		a, b, c := int(pictures[0].Pixels[i])+1, int(pictures[1].Pixels[i])+1, int(pictures[2].Pixels[i])+1
		column, row := a>>4<<2|c>>6, b>>4<<2|c>>4&3
		left, wide := f.Across, f.Along/4 // 1/4 texel
		if wide < 0 {
			left, wide = left+wide, -wide
		}
		top := f.Down
		tall := (object.High - object.Low) * f.Scale >> 15
		if f.Flipped {
			top = 256 - top - tall
		}
		all++
		if column < left>>2 || column > (left+wide)>>2 || row < top>>2 || row > (top+tall)>>2 {
			wrong++
		}
	}
	return all, wrong
}
