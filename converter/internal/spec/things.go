// SPDX-License-Identifier: GPL-2.0-or-later

package spec

import (
	"slices"

	"slipway/internal/cells"
	"slipway/internal/level"
)

// Objects are not drawn if they are nearer than this.
const nearest = 16 << 17 // 16 units, in the unit of turned

// later puts something off until the walls are drawn. It tells whether the limits leave room for it.
func (w *Walker) later(x0, x1 int, sub ...Command) bool {
	c := command(Later, columns(x0, x1))
	c.Sub = sub
	if w.Later == MaxLater || w.Columns+x1-x0 > LaterWidth || !w.fits(Bytes([]Command{c})-2) {
		w.LeftOut++
		return false
	}
	w.Later++
	w.Work.Things++
	w.Columns += x1 - x0
	w.add(c)
	return true
}

// grate puts a see-through wall into an opening.
func (w *Walker) grate(t *part, piece, side int, room, other *level.Room) {
	s := &w.Level.Pieces[piece].Sides[side]
	look := &s.Look[2]
	if look.Scale == 0 || w.word(look) == 0 {
		return
	}
	light := s.Light
	if !s.SameLight {
		light = min(max(light+room.Light, 0), 7)
	}
	m := w.mapping(t, 4*int64(s.Across), int64(s.Along))
	words := append([]int64{RowsOpen}, w.texture(t, m, look, w.hang(look.Hangs, room, other), light)...)
	w.label(piece, side, Masked)
	w.later(t.x0, t.x1, command(Window), w.head(t, m, false), masked(look, words))
}

func masked(look *level.Part, words []int64) Command {
	if look.Flipped {
		return command(MaskedFlipped, words...)
	}
	return command(Masked, words...)
}

// thing is an object that is in view.
type thing struct {
	number int
	*level.Object
	depth  int64 // of its middle
	near   float // its scale, if it faces the viewer
	line   line
	behind bool // a flat one that is seen from behind
	left   int64
}

// objects puts the objects of a piece into the list, the nearest first. sides are the sides that are
// seen, and lines are where.
func (w *Walker) objects(p *level.Piece, room *level.Room, planes *[2]plane, o opening, sides []int, lines []line) {
	var seen []thing
	w.Work.Objects += len(p.Objects)
	for _, n := range p.Objects {
		t := thing{number: n, Object: &w.Level.Objects[n]}
		if !w.find(&t) {
			continue
		}
		t.line.x0, t.line.x1 = max(t.line.x0, o.x0), min(t.line.x1, o.x1)
		if t.line.x0 >= t.line.x1 {
			continue
		}
		at := len(seen)
		for at > 0 && w.nearer(&t, &seen[at-1]) {
			at--
		}
		seen = slices.Insert(seen, at, t)
	}
	for i := range seen {
		t := &seen[i]
		// An object is in the list of every piece that it touches, but each column of it is drawn once.
		done := w.drawn[t.number]
		if done == nil {
			done = new([128]bool)
			w.drawn[t.number] = done
		}
		var here [128]bool
		for _, k := range sides {
			x0, x1 := w.before(t, p, k, &lines[k])
			for x := x0; x < x1; x++ {
				here[x] = !done[x]
			}
		}
		for x := t.line.x0; x < t.line.x1; {
			if !here[x] {
				x++
				continue
			}
			end := x
			for ; end < t.line.x1 && here[end]; end++ {
				done[end] = true
			}
			if w.Picture.Open(x, end) {
				w.label(t.number, level.None, Sprite)
				w.show(t, room, planes, x, end)
			}
			x = end
		}
	}
}

// before returns the columns of an object that belong to a piece, among those of one of its sides: all
// if the middle of the object is on the inner side of it, else those in which the object is nearer.
// The others are for the piece behind that side, or a wall hides them.
func (w *Walker) before(t *thing, p *level.Piece, side int, l *line) (x0, x1 int) {
	x0, x1 = max(t.line.x0, l.x0), min(t.line.x1, l.x1)
	if x0 >= x1 {
		return 0, 0
	}
	a, b := p.Sides[side].At, p.Sides[(side+1)%len(p.Sides)].At
	x, y := 2*int64(t.X), 2*int64(t.Y) // twice the middle
	if t.Flat != nil {
		x, y = x+int64(t.DX), y+int64(t.DY)
	}
	if (b.X-a.X)*(y-2*a.Y)-(b.Y-a.Y)*(x-2*a.X) <= 0 {
		return x0, x1
	}
	nearer := func(c int) bool { return t.scale(c).at(16) > l.scale(c).at(16) }
	first, last := nearer(x0), nearer(x1-1)
	if first && last {
		return x0, x1
	} else if !first && !last {
		return 0, 0
	}
	at := w.where(&line{x0: x0, x1: x1}, func(c int) bool { return nearer(c) == first })
	if first {
		return x0, at
	}
	return at, x1
}

func (t *thing) scale(c int) float {
	if t.Flat == nil {
		return t.near
	}
	return t.line.scale(c)
}

// find tells whether an object is in view, and where.
func (w *Walker) find(t *thing) bool {
	if t.Flat == nil {
		x, z := w.turned(int64(t.X)<<8-w.cam.X, int64(t.Y)<<8-w.cam.Y)
		half := int64(t.DX) << 14
		if z < nearest {
			return false
		}
		t.depth, t.left = z, x-half
		t.near = norm(w.View.FocalY).times(w.View.inverse(norm(z)))
		t.near.e += 12 + 17 - 16
		t.line.x0, t.line.x1 = w.column(x-half, z), w.column(x+half, z)
		return true
	}
	a := cells.Point{X: int64(t.X), Y: int64(t.Y)}
	b := cells.Point{X: a.X + int64(t.DX), Y: a.Y + int64(t.DY)}
	_, t.depth = w.turned((a.X+b.X)<<7-w.cam.X, (a.Y+b.Y)<<7-w.cam.Y)
	ok := false
	if t.line, ok = w.project(a, b, false); ok || t.OneSided {
		return ok
	}
	t.behind = true
	t.line, ok = w.project(b, a, false)
	return ok
}

// nearer tells whether a hides b, not the other way round.
func (w *Walker) nearer(a, b *thing) bool {
	switch {
	case a.Flat != nil && b.Flat == nil:
		return !a.behindOf(b)
	case a.Flat == nil && b.Flat != nil:
		return b.behindOf(a)
	}
	return a.depth < b.depth
}

// behindOf tells whether a flat object is behind one that faces the viewer: that one stands on the
// viewer's side of its line, or on it.
func (flat *thing) behindOf(o *thing) bool {
	d := int64(o.Y-flat.Y)*int64(flat.DX) - int64(o.X-flat.X)*int64(flat.DY)
	return d == 0 || (d < 0) != flat.behind
}

// show puts some columns of an object into the list.
func (w *Walker) show(t *thing, room *level.Room, planes *[2]plane, x0, x1 int) {
	light := min(max(t.Light+room.Light, 0), 7)
	if t.Flat != nil {
		w.showFlat(t, planes, light, x0, x1)
		return
	}
	v, img := w.View, &w.Images[t.Picture]
	s := int(min(t.near.at(0), MaxScale))
	top, bottom := w.above(t.High), w.above(t.Low)
	rows := high(int(top), s) - high(int(bottom), s)
	if rows <= 0 {
		return
	}
	down := norm(int64(img.Rows) << 8).times(v.inverse(norm(int64(rows)))).at(0)
	// texel = columns x ((2 x + 1 - w) x depth - w x left) / (w x width)
	wide := int64(v.W)
	k := norm(int64(img.Columns) << 8).times(v.inverse(norm(wide * int64(t.DX) << 15)))
	across := k.times(norm(2 * t.depth)).at(0)
	last := int64(img.Columns)<<8 - 1
	u := min(max(k.times(norm((2*int64(x0)+1-wide)*t.depth-wide*t.left)).at(0), 0), last)
	for u+int64(x1-1-x0)*across > last {
		across--
	}
	if t.Mirrored {
		u, across = last-u, -across
	}
	var d int
	if s>>8 < stretchFrom {
		d = v.reciprocal(s)
	} else {
		d = v.reciprocal(s>>3) >> 3
	}
	shade := min(7, light+d>>v.LightShift) + 1
	w.later(x0, x1, command(Sprite, top, bottom, int64(s), down, int64(img.Column)<<8+u, across,
		int64(img.Slot<<12|img.Row), int64(shade|img.Bank<<8)))
}

// above is a height above the eye as the list has it.
func (w *Walker) above(height int) int64 {
	return min(max((int64(height)<<8-w.cam.Z+64)>>7, -32767), 32767)
}

// showFlat draws a flat object as far as it is between the floor and the ceiling.
func (w *Walker) showFlat(t *thing, planes *[2]plane, light, x0, x1 int) {
	l := t.line
	l.x0, l.x1 = x0, x1
	at, along := 4*int64(t.Flat.Across), int64(t.Flat.Along)
	if t.behind {
		at, along = at+along, -along
	}
	upper := plane{height: int64(t.High)<<8 - w.cam.Z, level: true}
	lower := plane{height: int64(t.Low)<<8 - w.cam.Z, level: true}
	near := closest(t.Flat.Part)
	cuts := w.cuts(&l, near)
	for i := range len(cuts) - 1 {
		if !w.Picture.Open(cuts[i], cuts[i+1]) {
			continue
		}
		p := w.span(&l, cuts[i], cuts[i+1], near)
		middle := (p.x0 + p.x1 - 1) / 2
		top, bottom := &upper, &lower
		if c := &planes[0]; c.class < 0 && c.rowAt(&l, middle) < top.rowAt(&l, middle) {
			top = c
		}
		if f := &planes[1]; f.rowAt(&l, middle) > bottom.rowAt(&l, middle) {
			bottom = f
		}
		if top.rowAt(&l, middle) <= bottom.rowAt(&l, middle) {
			continue
		}
		m := w.mapping(&p, at, along)
		words := append([]int64{RowsUpper}, w.texture(&p, m, &t.Flat.Part, int64(t.High), light)...)
		w.later(p.x0, p.x1, command(Window), w.head(&p, m, true), w.edges(&p, Top, top, bottom)[0], masked(&t.Flat.Part, words))
	}
}
