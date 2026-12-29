// SPDX-License-Identifier: GPL-2.0-or-later
package cells

import (
	"math/rand/v2"
	"testing"
)

// ring makes the edges between corners given as x, y, x, y ...
func ring(first int, c ...int64) (out []Edge) {
	n := len(c) / 2
	for i := range n {
		j := (i + 1) % n
		out = append(out, Edge{At(c[2*i], c[2*i+1]), At(c[2*j], c[2*j+1]), first + i})
	}
	return out
}

func TestSplit(t *testing.T) {
	square := ring(0, 0, 0, 0, 40, 40, 40, 40, 0)
	pillar := ring(10, 10, 10, 20, 10, 20, 20, 10, 20)
	for _, c := range []struct {
		name    string
		outline []Edge
		pieces  int // at most
	}{
		{"square", square, 1},
		{"corner on a wall", ring(0, 0, 0, 0, 20, 0, 40, 40, 40, 40, 0), 1},
		{"L", ring(0, 0, 0, 0, 40, 20, 40, 20, 20, 40, 20, 40, 0), 2},
		{"plus", ring(0, 10, 0, 10, 10, 0, 10, 0, 20, 10, 20, 10, 30, 20, 30, 20, 20, 30, 20, 30, 10, 20, 10, 20, 0), 3},
		{"room with a pillar", append(ring(0, 0, 0, 0, 40, 40, 40, 40, 0), pillar...), 4},
		{"two rooms that touch in a corner", append(ring(0, 0, 0, 0, 10, 10, 10, 10, 0), ring(4, 10, 10, 10, 20, 20, 20, 20, 10)...), 2},
		{"hole that touches the outline", append(ring(0, 0, 0, 0, 40, 40, 40, 40, 0), ring(4, 0, 0, 20, 10, 10, 20)...), 4},
	} {
		pieces, err := Split(c.outline)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if len(pieces) > c.pieces {
			t.Errorf("%s: %d pieces, not %d", c.name, len(pieces), c.pieces)
		}
		check(t, c.name, c.outline, pieces)
	}
	for name, outline := range map[string][]Edge{
		"wrong way round": ring(0, 0, 0, 40, 0, 40, 40, 0, 40),
		"bow tie":         ring(0, 0, 0, 0, 40, 40, 0, 40, 50),
		"no area":         ring(0, 0, 0, 0, 40, 0, 80),
		"open":            ring(0, 0, 0, 0, 40, 40, 40, 40, 0)[:3],
		"empty":           nil,
	} {
		if p, err := Split(outline); err == nil {
			t.Errorf("%s: split into %d pieces", name, len(p))
		}
	}
}

// check: every wall is there once, and every cut has its opposite.
func check(t *testing.T, name string, outline []Edge, pieces [][]Edge) {
	t.Helper()
	walls, cuts := map[Edge]int{}, map[Edge]int{}
	for _, p := range pieces {
		if !Convex(p) {
			t.Errorf("%s: a piece is not convex", name)
		}
		for _, e := range p {
			if e.Wall == Cut {
				cuts[e]++
			} else {
				walls[e]++
			}
		}
	}
	for _, e := range outline {
		if walls[e] != 1 {
			t.Errorf("%s: wall %d is there %d times", name, e.Wall, walls[e])
		}
	}
	if len(walls) != len(outline) {
		t.Errorf("%s: %d walls, not %d", name, len(walls), len(outline))
	}
	for e, n := range cuts {
		if n != 1 || cuts[turned(e)] != 1 {
			t.Errorf("%s: a cut has no opposite", name)
		}
	}
}

func TestUnfold(t *testing.T) {
	// a door leaf that is stored folded onto itself: out from the corner at 40, 40 and back
	folded := ring(0, 0, 0, 0, 40, 40, 40, 70, 40, 40, 40, 40, 0)
	stay, gone := Unfold(folded)
	if len(stay) != 4 || len(gone) != 1 || gone[0][0].Wall != 2 || gone[0][1].Wall != 3 {
		t.Fatalf("%d edges stay, %v went", len(stay), gone)
	}
	pieces, err := Split(stay)
	if err != nil || len(pieces) != 1 {
		t.Errorf("%d pieces, %v", len(pieces), err)
	}
}

// Random rooms made of squares on a grid: every kind of outline, hole and touching corner.
func TestRandomRooms(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	const n = 6
	failed := 0
	for k := range 1500 {
		var full [n + 2][n + 2]bool
		share := 0.3 + 0.6*r.Float64()
		for y := 1; y <= n; y++ {
			for x := 1; x <= n; x++ {
				full[y][x] = r.Float64() < share
			}
		}
		// corners are moved a little, so that not everything is square
		at := func(x, y int) Corner {
			h := uint32(x*73+y*179+k*1009) * 2654435761
			c := At(int64(x*20)+int64(h>>28)%7, int64(y*20)+int64(h>>24&15)%7)
			if k%3 == 0 && h>>20&15 < 4 { // it moves
				for i := range c {
					c[i].X += int64(i) * (int64(h>>16&3) - 1)
					c[i].Y += int64(i) * (int64(h>>12&3) - 1)
				}
			}
			return c
		}
		var outline []Edge
		add := func(a, b Corner) { outline = append(outline, Edge{a, b, len(outline)}) }
		for y := 1; y <= n; y++ {
			for x := 1; x <= n; x++ {
				if !full[y][x] {
					continue
				}
				a, b, c, d := at(x, y), at(x, y+1), at(x+1, y+1), at(x+1, y) // clockwise
				if !full[y][x-1] {
					add(a, b)
				}
				if !full[y+1][x] {
					add(b, c)
				}
				if !full[y][x+1] {
					add(c, d)
				}
				if !full[y-1][x] {
					add(d, a)
				}
			}
		}
		if outline == nil {
			continue
		}
		pieces, err := Split(outline)
		if err != nil && moments(outline) > 1 {
			failed++ // not every movement leaves pieces convex
			continue
		}
		if err != nil {
			t.Fatalf("room %d with %d walls: %v", k, len(outline), err)
		}
		check(t, "random room", outline, pieces)
	}
	if failed > 150 {
		t.Errorf("%d of 500 rooms with moving corners could not be split", failed)
	}
}

// A door leaf that slides away: the doorway grows, and the wall that it slides along shrinks.
func TestMovement(t *testing.T) {
	leaf := func(from, to int64) (c Corner) {
		for i := range c {
			c[i] = Point{from + (to-from)*int64(i)/(Poses-1), 20}
		}
		return c
	}
	a, b := leaf(4, 40), leaf(12, 60)
	corners := []Corner{At(0, 0), At(0, 20), a, b, At(80, 20), At(80, 0)}
	var outline []Edge
	for i, c := range corners {
		outline = append(outline, Edge{c, corners[(i+1)%len(corners)], i})
	}
	pieces, err := Split(outline)
	if err != nil || len(pieces) != 1 {
		t.Fatalf("%d pieces, %v", len(pieces), err)
	}
	check(t, "sliding door", outline, pieces)

	// one that swings through the wall opposite cannot work
	outline[1].To, outline[2].From = At(4, 20), At(4, 20)
	for i := range outline[2].To {
		outline[2].To[i].Y -= int64(i) * 10
	}
	outline[3].From = outline[2].To
	if p, err := Split(outline); err == nil {
		t.Errorf("a door that leaves the room was split into %d pieces", len(p))
	}
}
