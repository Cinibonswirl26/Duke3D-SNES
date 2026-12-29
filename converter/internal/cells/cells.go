// SPDX-License-Identifier: GPL-2.0-or-later

// Package cells cuts rooms into convex pieces, with whole numbers only. Corners may move. Then the
// same pieces must stay convex at every moment that is looked at.
package cells

import (
	"cmp"
	"fmt"
	"slices"
)

type Point struct{ X, Y int64 }

// Poses is how many moments of a movement are looked at: its start, its end, and three between them.
const Poses = 5

// Corner is where a corner is at each of these moments. If it never moves, all of them are equal.
type Corner [Poses]Point

// At is a corner that never moves.
func At(x, y int64) (c Corner) {
	for i := range c {
		c[i] = Point{x, y}
	}
	return c
}

// Edge goes from one corner to another. The room lies on its right, if y grows upwards.
type Edge struct {
	From, To Corner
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

// Area is twice the area inside of edges at each moment, below 0 if they run the wrong way round.
func Area(edges []Edge) (sum [Poses]int64) {
	for _, e := range edges {
		for i := range sum {
			sum[i] += e.From[i].Y*e.To[i].X - e.From[i].X*e.To[i].Y
		}
	}
	return sum
}

// moments is how many moments differ: 1 if nothing moves.
func moments(edges []Edge) int {
	for _, e := range edges {
		if e.From != At(e.From[0].X, e.From[0].Y) {
			return Poses
		}
	}
	return 1
}

// Between tells whether p lies on the line from a to b, but at neither end.
func Between(a, b, p Point) bool {
	return p != a && p != b && Turn(a, b, p) == 0 &&
		min(a.X, b.X) <= p.X && p.X <= max(a.X, b.X) && min(a.Y, b.Y) <= p.Y && p.Y <= max(a.Y, b.Y)
}

// meet tells whether two lines share a point, at any moment, that is not an end of both.
func meet(e, f Edge, moments int) bool {
	for i := range moments {
		if touch(e.From[i], e.To[i], f.From[i], f.To[i]) {
			return true
		}
	}
	return false
}

func touch(a, b, c, d Point) bool {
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
// walls of the pairs that went. The edges must already be cut wherever a corner lies on them.
func Unfold(edges []Edge) (stay []Edge, gone [][2]int) {
	numbers := map[Corner]int{}
	number := func(c Corner) int {
		n, ok := numbers[c]
		if !ok {
			n = len(numbers)
			numbers[c] = n
		}
		return n
	}
	waiting := map[[2]int]int{} // the last edge that has no opposite yet, plus 1
	before := make([]int, len(edges))
	dead := make([]bool, len(edges))
	left := len(edges)
	for i, e := range edges {
		from, to := number(e.From), number(e.To)
		if j := waiting[[2]int{to, from}] - 1; j >= 0 {
			waiting[[2]int{to, from}] = before[j]
			dead[i], dead[j] = true, true
			gone = append(gone, [2]int{edges[j].Wall, e.Wall})
			left -= 2
			continue
		}
		before[i] = waiting[[2]int{from, to}]
		waiting[[2]int{from, to}] = i + 1
	}
	stay = make([]Edge, 0, left)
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
	var sum [Poses]int64
	for _, p := range best {
		if !Convex(p) {
			return nil, fmt.Errorf("one of its pieces is not convex")
		}
		for i, a := range Area(p) {
			sum[i] += a
		}
	}
	if sum != Area(outline) {
		return nil, fmt.Errorf("its pieces do not fill it")
	}
	return best, nil
}

// Convex tells whether a ring of edges is closed, convex, clockwise and not empty at every moment.
func Convex(ring []Edge) bool {
	if len(ring) < 3 || len(ring) > MaxSides {
		return false
	}
	area := Area(ring)
	for k := range moments(ring) {
		turns := 0 // a ring that runs round twice has every corner right, too
		for i, e := range ring {
			n := ring[(i+1)%len(ring)]
			a, b, c, d := e.From[k], e.To[k], n.From[k], n.To[k]
			if n.From != e.To || a == b || Turn(a, b, d) < 0 {
				return false
			}
			if (b.X > a.X || b.X == a.X && b.Y > a.Y) != (d.X > c.X || d.X == c.X && d.Y > c.Y) {
				turns++
			}
		}
		if turns != 2 || area[k] <= 0 {
			return false
		}
	}
	return true
}

func sound(edges []Edge) error {
	begins, ends := map[Corner]int{}, map[Corner]int{}
	n := moments(edges)
	for i, e := range edges {
		for k := range n {
			if e.From[k] == e.To[k] {
				return fmt.Errorf("it has a wall without length")
			}
		}
		begins[e.From]++
		ends[e.To]++
		for _, f := range edges[:i] {
			if meet(e, f, n) {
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
	for _, a := range Area(edges) {
		if a == 0 {
			return fmt.Errorf("it has no area")
		} else if a < 0 {
			return fmt.Errorf("its walls run the wrong way round")
		}
	}
	return nil
}

func corners(edges []Edge) []Corner {
	var out []Corner
	seen := map[Corner]bool{}
	for _, e := range edges {
		for _, p := range []Corner{e.From, e.To} {
			if !seen[p] {
				seen[p] = true
				out = append(out, p)
			}
		}
	}
	return out
}

// Inside tells whether half of p lies inside of the edges at one moment.
func Inside(edges []Edge, moment int, p Point) bool {
	in := false
	for _, e := range edges {
		a, b := e.From[moment], e.To[moment]
		a, b = Point{2 * a.X, 2 * a.Y}, Point{2 * b.X, 2 * b.Y}
		if (a.Y > p.Y) != (b.Y > p.Y) && (Turn(a, b, p) > 0) == (b.Y < a.Y) {
			in = !in
		}
	}
	return in
}

// triangulate returns lines between corners that cut a room into triangles, the shortest ones first.
func triangulate(outline []Edge) []Edge {
	points, n := corners(outline), moments(outline)
	lines := slices.Clone(outline)
	taken := map[[2]Corner]bool{}
	for _, e := range outline {
		taken[[2]Corner{e.From, e.To}] = true
	}
	type candidate struct {
		a, b Corner
		size int64
	}
	var all []candidate
	for i, a := range points {
		for _, b := range points[:i] {
			if !taken[[2]Corner{a, b}] && !taken[[2]Corner{b, a}] {
				x, y := a[Poses/2].X-b[Poses/2].X, a[Poses/2].Y-b[Poses/2].Y
				all = append(all, candidate{a, b, x*x + y*y})
			}
		}
	}
	slices.SortStableFunc(all, func(p, q candidate) int { return cmp.Compare(p.size, q.size) })
	var cuts []Edge
	possible := func(c Edge) bool {
		if i := slices.IndexFunc(lines, func(e Edge) bool { return meet(c, e, n) }); i >= 0 {
			// It is probably in the way of the next one, too. The outline of a large room hardly ever is.
			lines[0], lines[i] = lines[i], lines[0]
			return false
		}
		for k := range n {
			a, b := c.From[k], c.To[k]
			if a == b || slices.ContainsFunc(points, func(p Corner) bool { return Between(a, b, p[k]) }) ||
				!Inside(outline, k, Point{a.X + b.X, a.Y + b.Y}) {
				return false
			}
		}
		return true
	}
	for _, c := range all {
		if e := (Edge{c.a, c.b, Cut}); possible(e) {
			lines, cuts = append(lines, e), append(cuts, e)
		}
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
	from := map[Corner][]int{}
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
		if ring == nil {
			continue
		}
		if len(ring) < 3 || ring[len(ring)-1].To != ring[0].From {
			return nil, fmt.Errorf("its walls and cuts do not close")
		}
		rings = append(rings, ring)
	}
	return rings, nil
}

// sharper tells whether, after e, one turns more to the right into a than into b.
func sharper(e, a, b Edge) bool {
	const k = Poses / 2
	from, at := e.From[k], e.To[k]
	// 0: right, 1: straight on, 2: left, 3: straight back
	side := func(to Point) int {
		t := Turn(from, at, to)
		if t != 0 {
			return 1 - cmp.Compare(t, 0)
		}
		if (to.X-at.X)*(at.X-from.X)+(to.Y-at.Y)*(at.Y-from.Y) > 0 {
			return 1
		}
		return 3
	}
	if sa, sb := side(a.To[k]), side(b.To[k]); sa != sb {
		return sa < sb
	}
	return Turn(at, b.To[k], a.To[k]) > 0
}

// bent tells whether the way from e to the next edge turns to the left at any moment.
func bent(e, next Edge) bool {
	for k := range Poses {
		if Turn(e.From[k], e.To[k], next.To[k]) < 0 {
			return true
		}
	}
	return false
}

// join takes away one cut after the other wherever the piece that results is convex.
func join(rings [][]Edge, cuts []Edge) [][]Edge {
	rings = slices.Clone(rings)
	owner := map[[2]Corner]int{}
	for i, r := range rings {
		for _, e := range r {
			owner[[2]Corner{e.From, e.To}] = i
		}
	}
	for i := len(cuts) - 1; i >= 0; i-- {
		c := cuts[i]
		f, g := owner[[2]Corner{c.From, c.To}], owner[[2]Corner{c.To, c.From}]
		if f == g || len(rings[f])+len(rings[g])-2 > MaxSides {
			continue
		}
		// both rings from the cut on, without it
		open := func(ring []Edge, from, to Corner) []Edge {
			at := slices.IndexFunc(ring, func(e Edge) bool { return e.From == from && e.To == to })
			return append(slices.Clone(ring[at+1:]), ring[:at]...)
		}
		F, G := open(rings[f], c.From, c.To), open(rings[g], c.To, c.From)
		if bent(F[len(F)-1], G[0]) || bent(G[len(G)-1], F[0]) {
			continue
		}
		rings[f], rings[g] = append(F, G...), nil
		for _, e := range G {
			owner[[2]Corner{e.From, e.To}] = f
		}
	}
	return slices.DeleteFunc(rings, func(r []Edge) bool { return r == nil })
}
