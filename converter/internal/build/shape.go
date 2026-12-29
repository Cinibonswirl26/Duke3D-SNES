// SPDX-License-Identifier: GPL-2.0-or-later

package build

import (
	"cmp"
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
	s := &shape{lost: map[int]error{}}
	all, endless := movers(m)
	s.endless = endless
	slices.SortStableFunc(all, func(a, b mover) int { return cmp.Compare(a.with, b.with) })
	for i := 0; i < len(all); { // what moves together works together or not at all
		n := i
		for n < len(all) && all[n].with == all[i].with {
			n++
		}
		if group := all[i:n]; possible(m, group) {
			s.moves = append(s.moves, group...)
		} else {
			s.stuck = append(s.stuck, group...)
		}
		i = n
	}
	for !s.attempt(m) {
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

// touches tells whether a mover moves a corner of a room.
func (g *geometry) touches(v mover, room int) bool {
	return slices.ContainsFunc(g.joined(v.walls), func(i int) bool { return g.owner[i] == room })
}

// possible looks for a way in which some movers break no piece, if nothing else moves. A door whose
// edge would vanish in the frame stops a little earlier.
func possible(m *mapv7.Map, group []mover) bool {
	// only the rooms that they touch matter, and those next to them
	var rooms []int
	near := make([]bool, len(m.Sectors))
	g := lay(m, nil)
	for r := range m.Sectors {
		if slices.ContainsFunc(group, func(v mover) bool { return g.touches(v, r) }) {
			rooms, near[r] = append(rooms, r), true
		}
	}
	for i, o := range g.other {
		if o != none && slices.Contains(rooms, g.owner[i]) {
			near[g.owner[o]] = true
		}
	}
	for _, end := range []int64{0, 1, 4, fine / 16, fine / 8} {
		for _, begin := range []int64{0, 1, 4} {
			for i := range group {
				group[i].begin, group[i].end = begin, end
			}
			g := lay(m, group)
			g.only = near
			g.cut()
			works := true
			for _, r := range rooms {
				if outline := g.outline(r); works && len(outline) > 0 {
					_, err := cells.Split(outline)
					works = err == nil
				}
			}
			if works {
				return true
			}
		}
	}
	return false
}

// attempt cuts all rooms with the movers that are left. If two of them get into each other's way,
// it takes them out and returns false.
func (s *shape) attempt(m *mapv7.Map) bool {
	s.geometry = lay(m, s.moves)
	s.cut()
	s.rings, s.empty = make([][][]cells.Edge, len(m.Sectors)), nil
	clear(s.lost)
	broken := map[int]bool{} // movers that have to go
	for r := range m.Sectors {
		outline := s.outline(r)
		if len(outline) == 0 {
			s.empty = append(s.empty, r)
			continue
		}
		rings, err := cells.Split(outline)
		if err == nil {
			s.rings[r] = rings
			continue
		}
		s.lost[r] = err
		for _, v := range s.moves {
			if s.touches(v, r) {
				broken[v.with] = true
			}
		}
	}
	keep := s.moves[:0:0]
	for _, v := range s.moves {
		if broken[v.with] {
			s.stuck = append(s.stuck, v)
		} else {
			keep = append(keep, v)
		}
	}
	s.moves = keep
	return len(broken) == 0
}
