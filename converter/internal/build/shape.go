// SPDX-License-Identifier: GPL-2.0-or-later

package build

import (
	"cmp"
	"errors"
	"slices"

	"slipway/internal/cells"
	"slipway/internal/mapv7"
)

// shape is a level cut into convex pieces.
type shape struct {
	*geometry
	rings [][][]cells.Edge // the pieces of each room
	moves []mover          // movers that work
	stuck []mover          // movers that would break a piece; their rooms rise instead
	empty []int            // rooms that have no area
	lost  map[int]error    // rooms that cannot be cut into pieces

	endless int // rooms that turn for ever; they stand still
}

// split cuts all rooms. Movers that would break a piece are left out.
func split(m *mapv7.Map) *shape {
	s := &shape{}
	all, endless := movers(m)
	s.endless = endless
	slices.SortStableFunc(all, func(a, b mover) int { return cmp.Compare(a.with, b.with) })
	still := lay(m)
	laid := still
	for i := 0; i < len(all); { // what moves together works together or not at all
		n := i
		for n < len(all) && all[n].with == all[i].with {
			n++
		}
		if group := all[i:n]; laid.possible(group) {
			s.moves = append(s.moves, group...)
			laid = laid.with(group)
		} else {
			s.stuck = append(s.stuck, group...)
		}
		i = n
	}
	for !s.attempt(still.with(s.moves)) {
	}
	for r := range s.lost { // such a room cannot be entered, so what leads to it is solid
		for _, n := range s.of[r] {
			seg := &s.segments[n]
			if o := seg.other; o != none && !seg.gone {
				s.segments[o].other, s.segments[o].solid = none, true
			}
			seg.gone = true
		}
	}
	return s
}

// possible looks for a way in which some movers break no piece, while those work that have found theirs.
// So if two are in each other's way, the first one works. A door whose edge would vanish in the frame
// stops a little earlier.
func (g *geometry) possible(group []mover) bool {
	// only the rooms that they touch matter, and those next to them
	touched := make([]bool, len(g.m.Sectors))
	for _, v := range group {
		for _, i := range g.joined(v.walls) {
			touched[g.owner[i]] = true
		}
	}
	near := slices.Clone(touched)
	for i, o := range g.other {
		if o != none && touched[g.owner[i]] {
			near[g.owner[o]] = true
		}
	}
	for _, end := range []int64{0, 1, 4, fine / 16, fine / 8} {
		for _, begin := range []int64{0, 1, 4} {
			for i := range group {
				group[i].begin, group[i].end = begin, end
			}
			if g.with(group).works(touched, near) {
				return true
			}
		}
	}
	return false
}

// works tells whether movers break no piece of the rooms that they touch, and none next to them.
func (g *geometry) works(touched, near []bool) bool {
	if g.outside {
		return false
	}
	g.only = near
	g.cut()
	for r, counts := range near {
		if outline := g.outline(r); counts && len(g.moving(outline)) > 0 {
			if _, err := g.pieces(outline); err != nil && (touched[r] || !g.lostAnyway(r)) {
				return false
			}
		}
	}
	return true
}

// lostAnyway tells whether a room cannot be cut even while nothing moves. No mover beside it is to blame then.
func (g *geometry) lostAnyway(room int) bool {
	s := g.still
	if s.hopeless == nil {
		s.hopeless = map[int]bool{}
		s.cut()
	}
	lost, known := s.hopeless[room]
	if !known {
		if outline := s.outline(room); len(outline) > 0 {
			_, err := cells.Split(outline)
			lost = err != nil
		}
		s.hopeless[room] = lost
	}
	return lost
}

// moving returns which movers move the corners of these edges. See mover.with.
func (g *geometry) moving(edges []cells.Edge) (out []int) {
	for _, e := range edges {
		if w, ok := g.ways[e.From]; ok {
			out = append(out, w.with)
		}
	}
	return out
}

// pieces cuts an outline. Where something turns, the pieces have to stay convex between the moments, too.
// What goes straight ahead bends nothing there, apart from the rounding of places.
func (g *geometry) pieces(outline []cells.Edge) ([][]cells.Edge, error) {
	rings, err := cells.Split(outline)
	if err != nil {
		return nil, err
	}
	for _, ring := range rings {
		if !slices.ContainsFunc(ring, func(e cells.Edge) bool { return g.ways[e.From].turns }) {
			continue
		}
		for first := 0; first < finer*(cells.Poses-1); first += cells.Poses - 1 {
			at := func(c cells.Corner) cells.Corner {
				if w, ok := g.ways[c]; ok {
					return cells.Corner(w.at[first:][:cells.Poses])
				}
				return c
			}
			moved := make([]cells.Edge, len(ring))
			for i, e := range ring {
				moved[i] = cells.Edge{From: at(e.From), To: at(e.To), Wall: e.Wall}
			}
			if !cells.Convex(moved) {
				return nil, errors.New("one of its pieces is not convex all the way")
			}
		}
	}
	return rings, nil
}

// attempt cuts all rooms with the movers that are left. If a piece still breaks, in a room that possible
// did not look at, it takes out the last mover there and returns false.
func (s *shape) attempt(g *geometry) bool {
	s.geometry = g
	s.cut()
	s.rings, s.empty, s.lost = make([][][]cells.Edge, len(g.of)), nil, map[int]error{}
	goes := map[int]bool{}
	for r := range g.of {
		outline := s.outline(r)
		if len(outline) == 0 {
			s.empty = append(s.empty, r)
			continue
		}
		rings, err := s.pieces(outline)
		if err != nil {
			s.lost[r] = err
			there := s.moving(outline)
			if len(there) > 0 && !slices.ContainsFunc(there, func(v int) bool { return goes[v] }) && !s.lostAnyway(r) {
				goes[slices.Max(there)] = true
			}
		}
		s.rings[r] = rings
	}
	for _, v := range s.moves {
		if goes[v.with] {
			s.stuck = append(s.stuck, v)
		}
	}
	s.moves = slices.DeleteFunc(s.moves, func(v mover) bool { return goes[v.with] })
	return len(goes) == 0
}
