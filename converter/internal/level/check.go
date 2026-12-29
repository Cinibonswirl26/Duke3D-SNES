// SPDX-License-Identifier: GPL-2.0-or-later

package level

import (
	"fmt"

	"slipway/internal/cells"
)

// Height is the height of a plane at a point, rounded down.
func Height(stored int, s *Slope, x, y int) int {
	if s == nil {
		return stored
	}
	return stored + ((x-s.X)*s.East+(y-s.Y)*s.North)>>12
}

// FloorAt and CeilingAt are the heights of a room at a point.
func (r *Room) FloorAt(x, y int) int   { return Height(r.Floor, r.FloorSlope, x, y) }
func (r *Room) CeilingAt(x, y int) int { return Height(r.Ceiling, r.CeilingSlope, x, y) }

// Edges are the sides of a piece.
func (p *Piece) Edges() []cells.Edge {
	out := make([]cells.Edge, len(p.Sides))
	for i, s := range p.Sides {
		next := p.Sides[(i+1)%len(p.Sides)]
		out[i] = cells.Edge{From: cells.At(s.At.X, s.At.Y), To: cells.At(next.At.X, next.At.Y), Wall: i}
	}
	return out
}

// Contains tells whether a point is in a piece or on its edge.
func (p *Piece) Contains(at cells.Point) bool {
	for i, s := range p.Sides {
		if cells.Turn(s.At, p.Sides[(i+1)%len(p.Sides)].At, at) < 0 {
			return false
		}
	}
	return true
}

// Check tells whether a level keeps to the rules in docs/formats.md.
func (l *Level) Check() error {
	c := checker{l: l}
	c.counts()
	for i := range l.Rooms {
		c.room(i)
	}
	if c.err != nil {
		return c.err // the rest relies on it
	}
	for i := range l.Pieces {
		c.piece(i)
	}
	for i := range l.Pieces {
		if c.err != nil {
			return c.err
		}
		c.partners(i)
	}
	c.overlaps()
	for i := range l.Objects {
		c.object(i)
	}
	c.start()
	return c.err
}

type checker struct {
	l   *Level
	err error
}

func (c *checker) need(ok bool, format string, values ...any) {
	if !ok && c.err == nil {
		c.err = fmt.Errorf(format, values...)
	}
}

// in checks that numbers are in a range.
func (c *checker) in(low, high int, what string, values ...int) {
	for _, v := range values {
		c.need(low <= v && v <= high, "%s is %d, not %d to %d", what, v, low, high)
	}
}

const far = 32767

func (c *checker) counts() {
	l := c.l
	c.in(1, MaxRooms, "the number of rooms", len(l.Rooms))
	c.in(1, MaxPieces, "the number of pieces", len(l.Pieces))
	c.in(0, MaxObjects, "the number of objects", len(l.Objects))
	c.in(0, MaxCorners, "the number of moving corners", len(l.Corners))
	c.in(0, MaxChanging, "the number of changing textures", len(l.Changing))
	for _, p := range l.Corners {
		c.in(-far-1, far, "a position", int(p.X), int(p.Y))
	}
	for _, x := range l.Changing {
		c.texture(x.First)
		c.need(x.First.Shift == 0, "a changing texture is shifted")
		c.in(1, 64, "the number of its pictures", x.Pictures)
		c.in(0, 255, "how long they are shown", x.Ticks)
	}
}

func (c *checker) texture(t Texture) {
	c.in(0, 63, "the bank of a texture", t.Bank)
	c.in(8, 15, "the slot of a texture", t.Slot)
	c.in(0, 63, "the shift of a texture", t.Shift)
}

func (c *checker) room(i int) {
	r := &c.l.Rooms[i]
	what := fmt.Sprintf("room %d: ", i)
	c.in(-far-1, far, what+"a height", r.Floor, r.Ceiling)
	c.in(0, 15, what+"a ramp", r.FloorPaint.Ramp, r.CeilingPaint.Ramp)
	c.in(0, 7, what+"a light", r.FloorPaint.Light, r.CeilingPaint.Light)
	c.in(-7, 7, what+"the change of light", r.Light)
	c.need(r.Flags&^(SkyCeiling|Water|SkyFloor) == 0, "%sunknown flags", what)
	c.need(r.Flags&(Water|SkyFloor) != Water|SkyFloor, "%sits floor is both sky and water", what)
	for _, s := range []*Slope{r.FloorSlope, r.CeilingSlope} {
		if s != nil {
			c.in(-far, far, what+"a slope", s.East, s.North)
			c.in(-far-1, far, what+"a position", s.X, s.Y)
		}
	}
}

func (c *checker) piece(i int) {
	l, p := c.l, &c.l.Pieces[i]
	what := fmt.Sprintf("piece %d: ", i)
	c.in(0, len(l.Rooms)-1, what+"its room", p.Room)
	if c.err != nil {
		return
	}
	c.need(cells.Convex(p.Edges()), "%sit is not convex", what)
	for _, s := range p.Sides {
		c.in(-far-1, far, what+"a position", int(s.At.X), int(s.At.Y))
		c.corner(what, &l.Rooms[p.Room], int(s.At.X), int(s.At.Y))
		if s.Corner != None {
			c.in(0, len(l.Corners)-1, what+"a moving corner", s.Corner)
			c.need(c.err != nil || l.Corners[s.Corner] == s.At, "%sa moving corner is elsewhere", what)
		}
		parts, known := map[Kind]int{Wall: 1, Cut: 0, Opening: 2, Grate: 3}[s.Kind]
		c.need(known, "%s%d is no kind of side", what, s.Kind)
		c.need(len(s.Look) == parts, "%sa side of kind %d has %d parts", what, s.Kind, len(s.Look))
		c.need((s.Next == None) == (s.Kind == Wall), "%sa side of kind %d leads to %d", what, s.Kind, s.Next)
		c.need(s.Kind != Cut || !s.Blocks && !s.BlocksShots, "%sa cut blocks", what)
		c.in(None, len(l.Pieces)-1, what+"the piece on the other side", s.Next)
		c.in(-far, far, what+"the texels along a side", s.Along)
		c.in(0, 255, what+"the texel across", s.Across)
		c.in(0, 7, what+"a light", s.Light, s.LightBelow)
		c.need(s.LightBelow == 0 || s.Kind == Opening || s.Kind == Grate, "%sthere is nothing below its side", what)
		for _, part := range s.Look {
			c.part(what, part)
			most := HigherFloor
			if s.Kind == Wall {
				most = OwnFloor
			}
			c.in(0, most, what+"what a texture hangs from", part.Hangs)
		}
	}
	for _, o := range p.Objects {
		c.in(0, len(l.Objects)-1, what+"an object", o)
	}
}

// corner checks the slopes of a room at a corner: products of 16 x 16 bits must be enough.
func (c *checker) corner(what string, r *Room, x, y int) {
	for _, s := range []*Slope{r.FloorSlope, r.CeilingSlope} {
		if s != nil {
			c.in(-SlopeReach, SlopeReach, what+"the way from the point of a slope to a corner", x-s.X, y-s.Y)
		}
	}
	c.in(-far-1, far, what+"the height of a sloping plane", r.FloorAt(x, y), r.CeilingAt(x, y))
}

func (c *checker) part(what string, p Part) {
	if p == (Part{Changing: None}) {
		return // never seen
	}
	c.in(2048, far, what+"the scale of a texture", p.Scale)
	c.in(0, 255, what+"the texel down", p.Down)
	c.in(None, len(c.l.Changing)-1, what+"a changing texture", p.Changing)
	if p.Changing == None {
		c.texture(p.Texture)
	} else {
		c.in(0, 63, what+"the shift of a texture", p.Texture.Shift)
	}
}

type corner struct {
	at     cells.Point
	number int
}

func (c *checker) ends(p *Piece, side int) (a, b corner) {
	s, n := &p.Sides[side], &p.Sides[(side+1)%len(p.Sides)]
	return corner{s.At, s.Corner}, corner{n.At, n.Corner}
}

func (c *checker) partners(i int) {
	p := &c.l.Pieces[i]
	for k, s := range p.Sides {
		if s.Kind == Wall {
			continue
		}
		q := &c.l.Pieces[s.Next]
		a, b := c.ends(p, k)
		found := 0
		for j, t := range q.Sides {
			from, to := c.ends(q, j)
			if from != b || to != a {
				continue
			}
			found++
			oneWay := s.Kind != Cut && t.Kind == Wall
			c.need(oneWay || t.Next == i && (t.Kind == Cut) == (s.Kind == Cut), "piece %d: the other side of its side %d does not fit", i, k)
		}
		c.need(found == 1, "piece %d: its side %d has %d partners in piece %d", i, k, found, s.Next)
		c.need(s.Kind != Cut || p.Room == q.Room, "piece %d: a cut leads to another room", i)
	}
}

// overlaps: two convex pieces are apart if a side of one of them has the other one behind it.
func (c *checker) overlaps() {
	of := map[int][]*Piece{}
	for i := range c.l.Pieces {
		p := &c.l.Pieces[i]
		for _, q := range of[p.Room] {
			c.need(apart(p, q) || apart(q, p), "two pieces of room %d overlap", p.Room)
		}
		of[p.Room] = append(of[p.Room], p)
	}
}

func apart(p, q *Piece) bool {
	for _, e := range p.Edges() {
		behind := true
		for _, s := range q.Sides {
			behind = behind && cells.Turn(e.From[0], e.To[0], s.At) <= 0
		}
		if behind {
			return true
		}
	}
	return false
}

func (c *checker) object(i int) {
	o, what := &c.l.Objects[i], fmt.Sprintf("object %d: ", i)
	c.in(-far-1, far, what+"a position", o.X, o.Y, o.Low, o.High)
	c.need(o.Low < o.High, "%sit has no height", what)
	c.in(0, 7, what+"its light", o.Light)
	for _, p := range c.l.Pieces {
		if n := count(p.Objects, i); n > 0 {
			c.need(n == 1, "%sa piece names it twice", what)
		}
	}
	if o.Flat == nil {
		c.in(1, far, what+"half its width", o.DX)
		c.need(o.DY == 0 && !o.OneSided, "%sit is not flat", what)
		c.in(0, 65535, what+"its picture", o.Picture)
		return
	}
	c.in(-far, far, what+"its width", o.DX, o.DY)
	c.need(o.DX != 0 || o.DY != 0, "%sit has no width", what)
	c.in(-far-1, far, what+"the position of its right end", o.X+o.DX, o.Y+o.DY)
	c.need(!o.Mirrored, "%sit is flat and mirrored", what)
	c.part(what, o.Flat.Part)
	c.need(o.Flat.Hangs == UpperEdge, "%sits picture hangs from something else", what)
	c.in(-far, far, what+"the texels along it", o.Flat.Along)
	c.in(0, 255, what+"the texel across", o.Flat.Across)
}

func (c *checker) start() {
	s := &c.l.Start
	c.in(0, len(c.l.Pieces)-1, "the piece at the start", s.Piece)
	c.in(-far-1, far, "the start", s.X, s.Y, s.Z)
	if c.err != nil {
		return
	}
	p := &c.l.Pieces[s.Piece]
	r := &c.l.Rooms[p.Room]
	c.need(p.Contains(cells.Point{X: int64(s.X), Y: int64(s.Y)}), "the start is not in its piece")
	c.need(r.FloorAt(s.X, s.Y) < s.Z && s.Z < r.CeilingAt(s.X, s.Y), "the start is not between floor and ceiling")
}

func count(list []int, n int) (out int) {
	for _, v := range list {
		if v == n {
			out++
		}
	}
	return out
}
