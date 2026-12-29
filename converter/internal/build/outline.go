// SPDX-License-Identifier: GPL-2.0-or-later

package build

import (
	"cmp"
	"maps"
	"slices"

	"slipway/internal/cells"
	"slipway/internal/mapv7"
)

// segment is a part of a wall between two corners.
type segment struct {
	room, wall int
	edge       cells.Edge // its Wall is the number of the segment
	begin, end share      // where on its wall it lies
	other      int        // the same segment seen from the other room, or none
	gone       bool
	solid      bool // its other side is gone
	piece      int  // whose side it is
}

const none = -1

// share is a part of a wall's length: of out of all.
type share struct{ part, all int64 }

type geometry struct {
	m        *mapv7.Map
	frame    frame
	corner   []cells.Corner       // where each wall begins
	other    []int                // the wall on the other side, or none
	before   [][]int              // the walls that end where each wall begins
	owner    []int                // room of each wall
	ways     map[cells.Corner]way // of the corners that move
	outside  bool                 // a corner leaves the range of positions
	segments []segment
	of       [][]int      // segments of each room
	folded   [][2]int     // both sides of walls within a room, which are gone
	only     []bool       // if not nil, the rooms that count; the others stay empty
	still    *geometry    // the same rooms while nothing moves, if something does here
	hopeless map[int]bool // see lostAnyway
}

// finer is how many steps of a way are looked at for each step between two of the moments that rooms
// are cut for. What turns can be inside of its room at both of them, and outside in between.
const finer = 4

// way is where a moving corner is after each step.
type way struct {
	at    [finer*(cells.Poses-1) + 1]cells.Point
	with  int // see mover
	turns bool
}

func (g *geometry) counts(room int) bool { return g.only == nil || g.only[room] }

// lay places all corners where they are when the level starts.
func lay(m *mapv7.Map) *geometry {
	g := &geometry{m: m, frame: newFrame(m), corner: make([]cells.Corner, len(m.Walls)),
		other: make([]int, len(m.Walls)), owner: make([]int, len(m.Walls)), of: make([][]int, len(m.Sectors))}
	for r, s := range m.Sectors {
		for i := int(s.FirstWall); i < int(s.FirstWall)+int(s.Walls); i++ {
			g.owner[i] = r
		}
	}
	g.before = make([][]int, len(m.Walls))
	for i, w := range m.Walls {
		g.before[w.Next] = append(g.before[w.Next], i)
		p := g.frame.point(int64(w.X), int64(w.Y))
		g.corner[i] = cells.At(p.X, p.Y)
	}
	for i, w := range m.Walls {
		g.other[i] = none
		if w.OtherWall >= 0 {
			// both rooms must agree on it
			o := &m.Walls[w.OtherWall]
			if int(o.OtherWall) == i && g.corner[i] == g.corner[o.Next] && g.corner[w.Next] == g.corner[w.OtherWall] {
				g.other[i] = int(w.OtherWall)
			}
		}
	}
	return g
}

// with returns the same rooms, not cut yet, with some more movers at work.
func (g *geometry) with(movers []mover) *geometry {
	out := &geometry{m: g.m, frame: g.frame, corner: slices.Clone(g.corner), other: g.other, before: g.before, owner: g.owner,
		of: make([][]int, len(g.of)), ways: map[cells.Corner]way{}, still: cmp.Or(g.still, g)}
	maps.Copy(out.ways, g.ways)
	for _, v := range movers {
		// Two walls may begin a step apart and still at the same place in the frame. They stay together.
		same := map[cells.Corner]*mapv7.Wall{}
		for _, i := range g.joined(v.walls) {
			w := &g.m.Walls[i]
			if first, ok := same[out.corner[i]]; ok {
				w = first
			}
			same[out.corner[i]] = w
			to, moves := way{with: v.with, turns: v.turns}, false
			for k := range to.at {
				to.at[k] = g.frame.point(v.moment(k, len(to.at)-1, int64(w.X), int64(w.Y)))
				moves = moves || to.at[k] != to.at[0]
				out.outside = out.outside || !fits(to.at[k])
			}
			for k := range cells.Poses {
				out.corner[i][k] = to.at[finer*k]
			}
			if moves { // a hinge does not
				out.ways[out.corner[i]] = to
			}
		}
	}
	return out
}

// joined returns all walls that begin at the same corners, going from room to room around each.
func (g *geometry) joined(walls []int) []int {
	seen := map[int]bool{}
	var out []int
	for todo := slices.Clone(walls); len(todo) > 0; {
		i := todo[0]
		todo = todo[1:]
		if seen[i] {
			continue
		}
		seen[i] = true
		out = append(out, i)
		if o := g.other[i]; o != none { // the next wall of the other room begins here, too
			todo = append(todo, int(g.m.Walls[o].Next))
		}
		for _, k := range g.before[i] { // and so does the other side of the wall that ends here
			if g.other[k] != none {
				todo = append(todo, g.other[k])
			}
		}
	}
	slices.Sort(out)
	return out
}

// between tells whether c lies on the line from a to b at every moment.
func between(a, b, c cells.Corner) bool {
	for k := range c {
		if !cells.Between(a[k], b[k], c[k]) {
			return false
		}
	}
	return true
}

// A room with more corners than this on its walls is not cut any further: its outline then has more
// than cells.MaxEdges edges, so Split refuses it. Without a limit, walls that all lie on one line
// need memory for the square of their number.
const mostCuts = 4 * cells.MaxEdges

// cut cuts every wall where a corner of the rooms on its two sides lies on it. Then it drops walls
// that run out and straight back, and joins what lies on both sides of them.
func (g *geometry) cut() {
	m := g.m
	// Corners have numbers here: many walls on one line have many corners on them.
	numbers, places := map[cells.Corner]int32{}, []cells.Corner(nil)
	on := make([]map[int32]bool, len(m.Walls)) // corners on each wall
	corners := make([][]int32, len(m.Sectors))
	known := make([]map[int32]bool, len(m.Sectors))
	learn := func(room int, c int32) {
		if known[room] == nil {
			known[room] = map[int32]bool{}
		}
		if !known[room][c] {
			known[room][c] = true
			corners[room] = append(corners[room], c)
		}
	}
	// Rooms next to one that counts are laid out too, as their walls lie on its walls.
	wanted := make([]bool, len(m.Sectors))
	for i, r := range g.owner {
		if g.counts(r) {
			wanted[r] = true
			if o := g.other[i]; o != none {
				wanted[g.owner[o]] = true
			}
		}
	}
	var walls []int
	for i := range m.Walls {
		if wanted[g.owner[i]] {
			n, ok := numbers[g.corner[i]]
			if !ok {
				n = int32(len(places))
				numbers[g.corner[i]], places = n, append(places, g.corner[i])
			}
			learn(g.owner[i], n)
		}
		if g.counts(g.owner[i]) {
			walls = append(walls, i)
		}
	}
	end := func(i int) cells.Corner { return g.corner[m.Walls[i].Next] }
	cuts := make([]int, len(m.Sectors)) // corners on the walls of each room
	tangled := func(room int) bool { return cuts[room] > mostCuts }
	for changed := true; changed; {
		changed = false
		for _, i := range walls {
			rooms := []int{g.owner[i]}
			if g.other[i] != none {
				rooms = append(rooms, g.owner[g.other[i]])
			}
			if slices.ContainsFunc(rooms, tangled) {
				continue
			}
			for _, r := range rooms {
				for _, c := range corners[r] {
					if on[i][c] || !between(g.corner[i], end(i), places[c]) {
						continue
					}
					for _, k := range []int{i, g.other[i]} {
						if k == none {
							continue
						}
						if on[k] == nil {
							on[k] = map[int32]bool{}
						}
						on[k][c] = true
						cuts[g.owner[k]]++
						learn(g.owner[k], c)
					}
					changed = true
				}
			}
		}
	}
	first := make([]int, len(m.Walls)+1)
	count := 0
	for i := range m.Walls {
		if wanted[g.owner[i]] {
			count += len(on[i]) + 1
		}
	}
	g.segments = make([]segment, 0, count)
	for i := range m.Walls {
		first[i] = len(g.segments)
		if !wanted[g.owner[i]] {
			continue
		}
		a, b := g.corner[i], end(i)
		ends := []cells.Corner{a, b}
		for c := range on[i] {
			ends = append(ends, places[c])
		}
		// how far along the wall at a moment, measured on its longer axis
		far := func(c cells.Corner, k int) int64 {
			dx, dy := b[k].X-a[k].X, b[k].Y-a[k].Y
			if max(dx, -dx) >= max(dy, -dy) {
				return (c[k].X - a[k].X) * int64(cmp.Compare(dx, 0))
			}
			return (c[k].Y - a[k].Y) * int64(cmp.Compare(dy, 0))
		}
		// Corners that start at the same place are in the order in which they lie later.
		slices.SortFunc(ends[1:], func(p, q cells.Corner) int {
			for k := range p {
				if d := cmp.Compare(far(p, k), far(q, k)); d != 0 {
					return d
				}
			}
			return 0
		})
		all := max(far(b, 0), 1)
		for k := range len(ends) - 1 {
			n := len(g.segments)
			g.segments = append(g.segments, segment{room: g.owner[i], wall: i, edge: cells.Edge{From: ends[k], To: ends[k+1], Wall: n},
				begin: share{far(ends[k], 0), all}, end: share{far(ends[k+1], 0), all}, other: none, piece: none})
		}
	}
	first[len(m.Walls)] = len(g.segments)
	for i := range m.Walls {
		if o := g.other[i]; o != none && wanted[g.owner[o]] {
			for n := first[i]; n < first[i+1]; n++ {
				g.segments[n].other = first[o+1] - 1 - (n - first[i])
			}
		}
		// a wall without length is nothing
		if g.corner[i] == end(i) {
			for n := first[i]; n < first[i+1]; n++ {
				g.segments[n].gone = true
			}
		}
	}
	for r, s := range m.Sectors {
		if !g.counts(r) {
			continue
		}
		from, to := first[s.FirstWall], first[int(s.FirstWall)+int(s.Walls)]
		edges := make([]cells.Edge, 0, to-from)
		for n := from; n < to; n++ {
			if !g.segments[n].gone {
				edges = append(edges, g.segments[n].edge)
			}
		}
		stay, gone := edges, [][2]int(nil)
		if !tangled(r) {
			stay, gone = cells.Unfold(edges)
		}
		for _, e := range stay {
			g.of[r] = append(g.of[r], e.Wall)
		}
		for _, pair := range gone {
			g.drop(pair[0], pair[1])
		}
	}
}

// drop takes away two segments that lie on each other. What was behind each of them now meets.
func (g *geometry) drop(a, b int) {
	A, B := &g.segments[a], &g.segments[b]
	A.gone, B.gone = true, true
	p, q := A.other, B.other
	if p == b { // a wall within one room, seen from its two sides
		g.folded = append(g.folded, [2]int{A.wall, B.wall})
		return
	}
	if p != none {
		g.segments[p].other, g.segments[p].solid = q, q == none
	}
	if q != none {
		g.segments[q].other, g.segments[q].solid = p, p == none
	}
}

// outline returns the walls of a room.
func (g *geometry) outline(room int) (out []cells.Edge) {
	for _, n := range g.of[room] {
		if !g.segments[n].gone {
			out = append(out, g.segments[n].edge)
		}
	}
	return out
}
