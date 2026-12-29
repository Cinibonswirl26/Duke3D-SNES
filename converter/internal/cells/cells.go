// SPDX-License-Identifier: GPL-2.0-or-later

// Package cells cuts rooms into convex pieces, with whole numbers only.
package cells

import (
	"cmp"
	"fmt"
	"slices"
)

type Point struct{ X, Y int64 }

// Edge goes from one corner to another. The room lies on its right, if y grows upwards.
type Edge struct {
	From, To Point
	Wall     int // number of the wall that it is a part of, or Cut
}

// Cut marks an edge between two pieces of one room.
const Cut = -1

// MaxSides is how many sides a piece can have, MaxEdges how many edges a room.
const (
	MaxSides = 32
	MaxEdges = 1024
)

// Turn is above 0 if the way from a over b to c turns to the right, and 0 if it is straight.
func Turn(a, b, c Point) int64 { return (b.Y-a.Y)*(c.X-a.X) - (b.X-a.X)*(c.Y-a.Y) }

// Area is twice the area inside of edges, below 0 if they run the wrong way round.
func Area(edges []Edge) (sum int64) {
	for _, e := range edges {
		sum += e.From.Y*e.To.X - e.From.X*e.To.Y
	}
	return sum
}

// Between tells whether p lies on the line from a to b, but at neither end.
func Between(a, b, p Point) bool {
	return p != a && p != b && Turn(a, b, p) == 0 &&
		min(a.X, b.X) <= p.X && p.X <= max(a.X, b.X) && min(a.Y, b.Y) <= p.Y && p.Y <= max(a.Y, b.Y)
}

// meet tells whether two lines share a point that is not an end of both.
func meet(a, b, c, d Point) bool {
	if max(a.X, b.X) < min(c.X, d.X) || max(c.X, d.X) < min(a.X, b.X) ||
		max(a.Y, b.Y) < min(c.Y, d.Y) || max(c.Y, d.Y) < min(a.Y, b.Y) {
		return false
	}
	if a == c && b == d || a == d && b == c ||
		Between(a, b, c) || Between(a, b, d) || Between(c, d, a) || Between(c, d, b) {
		return true
	}
	return cmp.Compare(Turn(a, b, c), 0)*cmp.Compare(Turn(a, b, d), 0) < 0 &&
		cmp.Compare(Turn(c, d, a), 0)*cmp.Compare(Turn(c, d, b), 0) < 0
}

// Unfold drops edges that run out and straight back. It returns the ones that stay and the
// pairs that went. The edges must already be cut wherever a corner lies on them.
func Unfold(edges []Edge) (stay []Edge, gone [][2]Edge) {
	waiting := map[[2]Point][]int{} // edges that have no opposite yet
	dead := make([]bool, len(edges))
	for i, e := range edges {
		back := waiting[[2]Point{e.To, e.From}]
		if n := len(back); n > 0 {
			j := back[n-1]
			waiting[[2]Point{e.To, e.From}] = back[:n-1]
			dead[i], dead[j] = true, true
			gone = append(gone, [2]Edge{edges[j], e})
			continue
		}
		key := [2]Point{e.From, e.To}
		waiting[key] = append(waiting[key], i)
	}
	for i, e := range edges {
		if !dead[i] {
			stay = append(stay, e)
		}
	}
	return stay, gone
}

// Split cuts a room into convex pieces. Each piece is a ring of edges that follow each other. The
// outline must be cut wherever a corner lies on it, and must not cross itself. Holes are allowed,
// and so are corners that touch.
func Split(outline []Edge) ([][]Edge, error) {
	if len(outline) > MaxEdges {
		return nil, fmt.Errorf("it has %d walls, more than %d", len(outline), MaxEdges)
	}
	if err := sound(outline); err != nil {
		return nil, err
	}
	cuts := triangulate(outline)
	rings, err := trace(outline, cuts)
	if err != nil {
		return nil, err
	}
	best := join(rings, cuts)
	// How many pieces remain depends on the order in which cuts are taken away. Try some.
	order := slices.Clone(cuts)
	random := uint32(2463534242)
	for range 60 {
		if len(cuts) < 2 {
			break
		}
		for i := len(order) - 1; i > 0; i-- {
			random ^= random << 13
			random ^= random >> 17
			random ^= random << 5
			j := int(random % uint32(i+1))
			order[i], order[j] = order[j], order[i]
		}
		if p := join(rings, order); len(p) < len(best) {
			best = p
		}
	}
	var sum int64
	for _, p := range best {
		if !Convex(p) {
			return nil, fmt.Errorf("one of its pieces is not convex")
		}
		sum += Area(p)
	}
	if sum != Area(outline) {
		return nil, fmt.Errorf("its pieces do not fill it")
	}
	return best, nil
}

// Convex tells whether a ring of edges is closed, convex, clockwise and not empty.
func Convex(ring []Edge) bool {
	if len(ring) < 3 || len(ring) > MaxSides || Area(ring) <= 0 {
		return false
	}
	turns := 0 // a ring that runs round twice has every corner right, too
	for i, e := range ring {
		n := ring[(i+1)%len(ring)]
		if n.From != e.To || e.From == e.To || Turn(e.From, e.To, n.To) < 0 {
			return false
		}
		if (e.To.X > e.From.X || e.To.X == e.From.X && e.To.Y > e.From.Y) !=
			(n.To.X > n.From.X || n.To.X == n.From.X && n.To.Y > n.From.Y) {
			turns++
		}
	}
	return turns == 2
}

func sound(edges []Edge) error {
	begins, ends := map[Point]int{}, map[Point]int{}
	for i, e := range edges {
		if e.From == e.To {
			return fmt.Errorf("it has a wall without length")
		}
		begins[e.From]++
		ends[e.To]++
		for _, f := range edges[:i] {
			if meet(e.From, e.To, f.From, f.To) {
				return fmt.Errorf("its walls cross or lie on each other")
			}
		}
	}
	for p, n := range begins {
		if ends[p] != n {
			return fmt.Errorf("its outline is not closed")
		}
	}
	if len(begins) != len(ends) {
		return fmt.Errorf("its outline is not closed")
	}
	if a := Area(edges); a == 0 {
		return fmt.Errorf("it has no area")
	} else if a < 0 {
		return fmt.Errorf("its walls run the wrong way round")
	}
	return nil
}

func corners(edges []Edge) []Point {
	var out []Point
	seen := map[Point]bool{}
	for _, e := range edges {
		for _, p := range []Point{e.From, e.To} {
			if !seen[p] {
				seen[p] = true
				out = append(out, p)
			}
		}
	}
	return out
}

// inside tells whether half of p lies inside of the edges.
func inside(edges []Edge, p Point) bool {
	in := false
	for _, e := range edges {
		a, b := Point{2 * e.From.X, 2 * e.From.Y}, Point{2 * e.To.X, 2 * e.To.Y}
		if (a.Y > p.Y) != (b.Y > p.Y) && (Turn(a, b, p) > 0) == (b.Y < a.Y) {
			in = !in
		}
	}
	return in
}

// triangulate returns lines between corners that cut a room into triangles, the shortest ones first.
func triangulate(outline []Edge) []Edge {
	points := corners(outline)
	lines := slices.Clone(outline)
	taken := map[[2]Point]bool{}
	for _, e := range outline {
		taken[[2]Point{e.From, e.To}] = true
	}
	type candidate struct {
		a, b Point
		size int64
	}
	var all []candidate
	for i, a := range points {
		for _, b := range points[:i] {
			if !taken[[2]Point{a, b}] && !taken[[2]Point{b, a}] {
				all = append(all, candidate{a, b, (a.X-b.X)*(a.X-b.X) + (a.Y-b.Y)*(a.Y-b.Y)})
			}
		}
	}
	slices.SortStableFunc(all, func(p, q candidate) int { return cmp.Compare(p.size, q.size) })
	var cuts []Edge
	for _, c := range all {
		if slices.ContainsFunc(lines, func(e Edge) bool { return meet(c.a, c.b, e.From, e.To) }) ||
			slices.ContainsFunc(points, func(p Point) bool { return Between(c.a, c.b, p) }) ||
			!inside(outline, Point{c.a.X + c.b.X, c.a.Y + c.b.Y}) {
			continue
		}
		e := Edge{c.a, c.b, Cut}
		lines, cuts = append(lines, e), append(cuts, e)
	}
	return cuts
}

func turned(e Edge) Edge { return Edge{e.To, e.From, e.Wall} }

// trace finds the rings that walls and cuts form: at each corner it takes the sharpest turn to the right.
func trace(outline, cuts []Edge) ([][]Edge, error) {
	half := slices.Clone(outline)
	for _, e := range cuts {
		half = append(half, e, turned(e))
	}
	from := map[Point][]int{}
	for i, e := range half {
		from[e.From] = append(from[e.From], i)
	}
	used := make([]bool, len(half))
	var rings [][]Edge
	for i := range half {
		var ring []Edge
		for j := i; !used[j]; {
			used[j] = true
			e := half[j]
			ring = append(ring, e)
			next := -1
			for _, k := range from[e.To] {
				if next < 0 || sharper(e, half[k], half[next]) {
					next = k
				}
			}
			if next < 0 {
				return nil, fmt.Errorf("its outline is not closed")
			}
			j = next
		}
		if ring != nil {
			rings = append(rings, ring)
		}
	}
	return rings, nil
}

// sharper tells whether, after e, one turns more to the right into a than into b.
func sharper(e, a, b Edge) bool {
	// 0: right, 1: straight on, 2: left, 3: straight back
	side := func(n Edge) int {
		t := Turn(e.From, e.To, n.To)
		if t != 0 {
			return 1 - cmp.Compare(t, 0)
		}
		if (n.To.X-n.From.X)*(e.To.X-e.From.X)+(n.To.Y-n.From.Y)*(e.To.Y-e.From.Y) > 0 {
			return 1
		}
		return 3
	}
	if sa, sb := side(a), side(b); sa != sb {
		return sa < sb
	}
	return Turn(e.To, b.To, a.To) > 0
}

// join takes away one cut after the other wherever the piece that results is convex.
func join(rings [][]Edge, cuts []Edge) [][]Edge {
	rings = slices.Clone(rings)
	owner := map[[2]Point]int{}
	for i, r := range rings {
		for _, e := range r {
			owner[[2]Point{e.From, e.To}] = i
		}
	}
	for i := len(cuts) - 1; i >= 0; i-- {
		c := cuts[i]
		f, g := owner[[2]Point{c.From, c.To}], owner[[2]Point{c.To, c.From}]
		if f == g || len(rings[f])+len(rings[g])-2 > MaxSides {
			continue
		}
		// both rings from the cut on, without it
		open := func(ring []Edge, from Point, to Point) []Edge {
			at := slices.IndexFunc(ring, func(e Edge) bool { return e.From == from && e.To == to })
			return append(slices.Clone(ring[at+1:]), ring[:at]...)
		}
		F, G := open(rings[f], c.From, c.To), open(rings[g], c.To, c.From)
		if Turn(F[len(F)-1].From, G[0].From, G[0].To) < 0 || Turn(G[len(G)-1].From, F[0].From, F[0].To) < 0 {
			continue
		}
		rings[f], rings[g] = append(F, G...), nil
		for _, e := range G {
			owner[[2]Point{e.From, e.To}] = f
		}
	}
	return slices.DeleteFunc(rings, func(r []Edge) bool { return r == nil })
}
