// SPDX-License-Identifier: GPL-2.0-or-later

package spec

import (
	"math"
	"slices"

	"slipway/internal/level"
)

// meeting is an object or a see-through wall that a ray meets.
type meeting struct {
	label     int32
	object    *level.Object // nil for a see-through wall
	step      int           // of the way of the ray
	depth     float64
	low, high float64
	left      bool // a flat one is seen from its front
}

func (a *meeting) facing() bool { return a.object != nil && a.object.Flat == nil }

// before tells whether a hides b. Within a piece, an object that faces the viewer hides a flat one if its
// middle is on the viewer's side of it, and all objects hide the see-through walls behind the piece.
func (a *meeting) before(b *meeting) bool {
	switch {
	case a.step != b.step:
		return a.step < b.step
	case a.object == nil || b.object == nil:
		return a.object != nil
	case a.facing() == b.facing():
		return a.depth < b.depth
	case b.facing():
		return !b.before(a)
	}
	f := b.object
	d := (a.object.X-f.X)*f.DY - (a.object.Y-f.Y)*f.DX
	return d == 0 || (d > 0) == b.left
}

// noOrder tells whether two flat objects cross each other, or two that face the viewer are at the same distance,
// or nearly: then there is no right order.
func (a *meeting) noOrder(b *meeting) bool {
	if a.facing() && b.facing() {
		return a.step == b.step && math.Abs(a.depth-b.depth) < .05
	}
	if a.object == nil || b.object == nil || a.facing() || b.facing() {
		return false
	}
	// whether the line through one has ends of the other on both sides, or on it
	parts := func(o, p *level.Object) bool {
		length := math.Hypot(float64(o.DX), float64(o.DY))
		far := func(x, y int) float64 { return float64((x-o.X)*o.DY-(y-o.Y)*o.DX) / length / 8 }
		c, d := far(p.X, p.Y), far(p.X+p.DX, p.Y+p.DY)
		return min(c, d) < .1 && max(c, d) > -.1
	}
	return parts(a.object, b.object) && parts(b.object, a.object)
}

// ring tells whether two objects and a third one in the same piece hide each other in turn: then, too, there is
// no right order.
func (s *shot) ring(a, b *meeting, way []step) bool {
	if a.object == nil || b.object == nil || a.step != b.step {
		return false
	}
	if a.before(b) {
		a, b = b, a
	}
	columns := func(o *level.Object) (x0, x1 int) {
		t := thing{Object: o}
		if !s.w.find(&t) {
			return 0, 0
		}
		return t.line.x0, t.line.x1
	}
	a0, a1 := columns(a.object)
	b0, b1 := columns(b.object)
	return slices.ContainsFunc(s.w.Level.Pieces[way[a.step].piece].Objects, func(n int) bool {
		o := &s.w.Level.Objects[n]
		if o.Flat != nil && !(a.facing() && b.facing()) {
			return false // the order of two flat ones is not known without a ray
		}
		c0, c1 := columns(o)
		x, y := float64(o.X)/8-s.e.x, float64(o.Y)/8-s.e.y
		c := &meeting{object: o, step: a.step, depth: x*s.e.cos + y*s.e.sin, left: x*float64(o.DY)-y*float64(o.DX) < 0}
		return c0 < min(a1, b1) && c1 > max(a0, b0) && a.before(c) && c.before(b)
	})
}

// Positions are rounded, so an object may lie in a piece or not if it is less than 0.3 units from its edge.
var slacks = [3]float64{0, .3, -.3}

// meetings returns the objects and see-through walls that the rays of a column meet on their way, for each
// of the slacks. Each entry follows docs/formats.md.
//
// An object belongs to the first piece of a ray's way in whose list it is and in which it lies. One that
// faces the viewer lies in all of the piece that its middle is in: walls do not cut it there.
func (s *shot) meetings(e *exact, column float64, way []step) (met [len(slacks)][]meeting) {
	l := s.w.Level
	dx, dy := e.ahead(column)
	for i, at := range way {
		p := &l.Pieces[at.piece]
		room := &l.Rooms[p.Room]
		for _, n := range p.Objects {
			o := &l.Objects[n]
			m := meeting{label: label(n, 0, Sprite), object: o, step: i, low: float64(o.Low) / 8, high: float64(o.High) / 8}
			x, y := float64(o.X)/8-e.x, float64(o.Y)/8-e.y
			face, behind := 1.0, math.Inf(1) // how far the middle is behind a side
			if o.Flat == nil {
				m.depth = x*e.cos + y*e.sin
				if across := (dx*e.sin-dy*e.cos)*m.depth - (x*e.sin - y*e.cos); m.depth < 16 || math.Abs(across) > float64(o.DX)/8 {
					continue
				}
				behind = outOf(p, float64(o.X)/8, float64(o.Y)/8)
			} else {
				ex, ey := float64(o.DX)/8, float64(o.DY)/8
				turn := dx*ey - dy*ex
				m.depth, m.left = (x*ey-y*ex)/turn, turn < 0
				share := (x*dy - y*dx) / turn
				if turn == 0 || m.depth <= 0 || share < 0 || share > 1 || o.OneSided && turn > 0 {
					continue
				}
				face = math.Abs(turn) / math.Hypot(ex, ey)
				x, y := e.x+dx*m.depth, e.y+dy*m.depth
				m.low = max(m.low, planeHeight(room, false, x, y))
				if room.Flags&level.SkyCeiling == 0 {
					m.high = min(m.high, planeHeight(room, true, x, y))
				}
			}
			for k, slack := range slacks {
				known := slices.ContainsFunc(met[k], func(o meeting) bool { return o.label == m.label })
				if !known && (behind <= slack || m.depth <= at.to+slack/face) {
					met[k] = append(met[k], m)
				}
			}
		}
		side := &p.Sides[at.side]
		if side.Kind != level.Grate || side.Look[2].Scale == 0 || s.w.word(&side.Look[2]) == 0 {
			continue
		}
		// A see-through wall fills its opening. Between two skies the opening has no end, but the wall has.
		m := meeting{label: label(at.piece, at.side, Masked), step: i, depth: at.to, low: math.Inf(-1), high: math.Inf(1)}
		both := room.Flags & l.Rooms[l.Pieces[side.Next].Room].Flags
		if both&level.SkyCeiling != 0 {
			m.high = planeHeight(room, true, at.x, at.y)
		}
		if both&level.SkyFloor != 0 {
			m.low = planeHeight(room, false, at.x, at.y)
		}
		for k := range met {
			met[k] = append(met[k], m)
		}
	}
	return met
}

// outOf tells how far a place is behind the sides of a piece, units; 0 or less if it is inside.
func outOf(p *level.Piece, x, y float64) float64 {
	out := math.Inf(-1)
	for i, s := range p.Sides {
		n := p.Sides[(i+1)%len(p.Sides)].At
		ex, ey := float64(n.X-s.At.X), float64(n.Y-s.At.Y)
		out = max(out, (ex*(y-float64(s.At.Y)/8)-ey*(x-float64(s.At.X)/8))/math.Hypot(ex, ey))
	}
	return out
}

// shows tells whether a ray that ends at h gets as far as something that it meets. What a ray hits at the
// end of a piece is behind everything in it, but not behind its last side. An object that faces the
// viewer is not cut by the floor and the ceiling of its room, also not where they are nearer or belong to
// another room into which they go on.
func (m *meeting) shows(h *hit, way []step) bool {
	return m.step < h.step || m.step == h.step && m.object != nil ||
		m.facing() && (h.part == Ceiling && way[m.step].on[0] == way[h.step].on[0] ||
			h.part == Floor && way[m.step].on[1] == way[h.step].on[1])
}

// first returns what a ray shows that ends at h: the nearest thing that it meets, or nil. rise is how much
// it rises for each unit of depth.
func first(met []meeting, h *hit, way []step, z, rise float64) (best *meeting) {
	for i := range met {
		m := &met[i]
		if at := z + rise*m.depth; at > m.low && at < m.high && m.shows(h, way) && (best == nil || m.before(best)) {
			best = m
		}
	}
	return best
}

// things compares each pixel with what its ray meets on its way. The result is -1 where nothing is drawn
// and nothing should be, 0 where the walk is right, 1 where it is a pixel off, and 2 elsewhere.
func (s *shot) things() []int {
	v, e := s.w.View, s.e
	met := make([][len(slacks)][]meeting, v.W)
	want := make([][len(slacks)]*meeting, len(s.rays))
	named := func(m *meeting, l int32) bool { return m == nil && l == 0 || m != nil && m.label == l }
	for x := range v.W {
		met[x] = s.meetings(e, float64(x), s.ways[x])
		for y := range v.H {
			for k := range slacks {
				want[y*v.W+x][k] = first(met[x][k], &s.rays[y*v.W+x], s.ways[x], e.z, e.rise(y))
			}
		}
	}
	out := make([]int, len(s.rays))
	for x := range v.W {
		var beside [len(jitters)]*[]*meeting
		for y := range v.H {
			i := y*v.W + x
			got := s.over[i]
			right := func(m *meeting) bool { return named(m, got) }
			if slices.ContainsFunc(want[i][:], right) {
				if got == 0 {
					out[i] = -1
				}
				continue
			}
			out[i] = 2
			for yy := max(0, y-1); yy <= min(v.H-1, y+1); yy++ {
				for xx := max(0, x-1); xx <= min(v.W-1, x+1); xx++ {
					if slices.ContainsFunc(want[yy*v.W+xx][:], right) {
						out[i] = 1
					}
				}
			}
			for k := 0; k < len(jitters) && out[i] > 1; k++ {
				if beside[k] == nil {
					beside[k] = s.jittered(x, k)
				}
				for yy := max(0, y-1); yy <= min(v.H-1, y+1); yy++ {
					if right((*beside[k])[yy]) {
						out[i] = 1
					}
				}
			}
			if out[i] > 1 && slices.ContainsFunc(s.outside(x, y), func(n beyond) bool {
				return right(first(s.meetings(e, n.column, n.way)[1], &n.hit, n.way, e.z, n.rise))
			}) {
				out[i] = 1
			}
			for j := 0; j < len(met[x][1]) && out[i] > 1; j++ {
				m := &met[x][1][j]
				at, row := e.z+e.rise(y)*m.depth, m.depth/e.fy
				if m.label == got && at > m.low-row && at < m.high+row && want[i][1] != nil &&
					(m.noOrder(want[i][1]) || s.ring(m, want[i][1], s.ways[x])) {
					out[i] = 0
				}
			}
		}
	}
	return out
}

// jittered returns what the rays of a column show if rounding has moved everything a little.
func (s *shot) jittered(x, k int) *[]*meeting {
	e := *s.e
	e.z += jitters[k].height
	column := float64(x) + jitters[k].columns
	rows, way := e.column(column)
	met := s.meetings(&e, column, way)
	out := make([]*meeting, len(rows))
	for y := range rows {
		out[y] = first(met[1], &rows[y], way, e.z, e.rise(y))
	}
	return &out
}
