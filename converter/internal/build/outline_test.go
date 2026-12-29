// SPDX-License-Identifier: GPL-2.0-or-later

package build

import (
	"testing"

	"slipway/internal/made"
	"slipway/internal/mapv7"
)

// Two corners can lie at the same place of a wall when the level starts, and part later. They are always
// put on the wall in the same order: the one in which they lie then.
func TestCornersThatPartLater(t *testing.T) {
	m := &made.Maker{}
	r := hall(m)
	r.LoTag = stretchingRoom
	// a pillar touches the wall with its tip, which has three corners at one place in the frame. Two of them
	// move, so that the tip becomes an edge
	tip := made.Point{X: 2048, Y: 0}
	r.Hole(tip, tip, made.Point{X: tip.X - 1, Y: 0}, made.Point{X: 1792, Y: 1024}, made.Point{X: 2304, Y: 1024})
	m.Effect(r, tip.X, tip.Y, 0, effectStretch, 0).Angle = 0
	m.Object(r, 100, 100, 0, speedObject).LoTag = 512
	level := m.Map()
	for range 30 {
		s := split(level)
		if len(s.moves) != 1 || s.moves[0].begin != 0 || s.moves[0].end != 0 {
			t.Fatalf("it works %v; it starts later than it should", count(s.moves))
		}
	}
}

// A wall within one room has no side in the level. If it should do something, the notes say that it is gone.
func TestWallWithinRoom(t *testing.T) {
	for _, x := range []struct {
		name   string
		change func(w *mapv7.Wall)
		want   int
	}{
		{"a line", func(w *mapv7.Wall) {}, 0},
		{"glass that is not there", func(w *mapv7.Wall) { w.OverPic = made.Glass }, 0},
		{"a grating", func(w *mapv7.Wall) { w.Stat = mapv7.WallSeeThrough }, 1},
		{"it blocks", func(w *mapv7.Wall) { w.Stat = mapv7.WallBlocks }, 1},
		{"it blocks shots", func(w *mapv7.Wall) { w.Stat = mapv7.WallBlocksShots }, 1},
		{"a one-way wall", func(w *mapv7.Wall) { w.Stat = mapv7.WallOneWay }, 1},
		{"a field that nobody sees", func(w *mapv7.Wall) { w.OverPic = made.UnseenField }, 1},
	} {
		for side := range 2 {
			c := convertHall(t, func(m *made.Maker) {
				r := m.Room(-16384, 0, []made.Point{{X: 0, Y: 0}, {X: 2048, Y: 0}, {X: 2048, Y: 1024}, {X: 2048, Y: 0},
					{X: 4096, Y: 0}, {X: 4096, Y: 4096}, {X: 0, Y: 4096}}...)
				m.Begin(r, 1000, 1000, 0)
				x.change(&r.Outlines[0][1+side])
				// the tip of a pillar cuts the wall in two
				r.Hole(made.Point{X: 2048, Y: 512}, made.Point{X: 2304, Y: 768}, made.Point{X: 2304, Y: 256})
			})
			if c.Walls[1].OtherWall != 2 || c.Lost > 0 {
				t.Fatal("this is no wall within a room")
			}
			if c.Fences != x.want {
				t.Errorf("%s, side %d: %d walls are gone, not %d", x.name, side, c.Fences, x.want)
			}
		}
	}
	_, all := convertMade(t)
	for _, c := range all {
		if c.Fences != 0 {
			t.Errorf("level %d: %d walls within a room", c.number, c.Fences)
		}
	}
}
