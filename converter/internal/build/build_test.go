// SPDX-License-Identifier: GPL-2.0-or-later

package build

import (
	"strings"
	"testing"

	"slipway/internal/cells"
	"slipway/internal/made"
	"slipway/internal/mapv7"
)

// A slope counts only with its bit.
func TestSlopeWithoutBit(t *testing.T) {
	c := convertHall(t, func(m *made.Maker) { r := hall(m); r.FloorSlope, r.CeilingSlope = 500, 500 })
	if r := &c.Rooms[0]; r.FloorSlope != nil || r.CeilingSlope != nil {
		t.Error("a level room slopes")
	}
}

// A slope is told from a place on the line of the first wall. In a room that is longer than the format
// allows from one end to the other, that place lies near the middle.
func TestSlopeOfWideRoom(t *testing.T) {
	parallel := func(dx, dy, wide int32) []made.Point { // its first wall goes along dx, dy
		return []made.Point{{X: -dx / 2, Y: -dy / 2}, {X: dx / 2, Y: dy / 2}, {X: dx/2 - wide, Y: dy/2 + wide}, {X: -dx/2 - wide, Y: -dy/2 + wide}}
	}
	for _, x := range []struct {
		name    string
		outline []made.Point
		corner  bool // the slope is told from the first corner, as in any smaller room
		refused bool
	}{
		{"as long as it may be from one end", made.Rectangle(-32760, -1024, 32760, 1024), true, false},
		{"a step longer", made.Rectangle(-32762, -1024, 32760, 1024), false, false},
		{"as large as a level", made.Rectangle(-65520, -1024, 65520, 1024), false, false},
		{"with its first wall along y", []made.Point{{X: 1024, Y: -65520}, {X: 1024, Y: 65520}, {X: -1024, Y: 65520}, {X: -1024, Y: -65520}}, false, false},
		{"slanted", parallel(100000, 30000, 3000), false, false},
		{"slanted, steeper", parallel(30001, 100000, 3000), false, false},
		{"slanted the other way", parallel(-29998, 99990, 5000), false, false},
		{"as wide as it may be", made.Rectangle(-65520, -32760, 65520, 32760), false, false},
		{"wider than the format allows", made.Rectangle(-65520, -32780, 65520, 32780), false, true},
	} {
		m := &made.Maker{}
		r := m.Room(-16384, 0, x.outline...)
		// it falls or rises by up to 64 units over 1,024
		r.FloorStat, r.FloorSlope, r.CeilingStat, r.CeilingSlope = mapv7.Sloped, 256, mapv7.Sloped, -200
		a, b := x.outline[0], x.outline[2]
		m.Begin(r, (a.X+b.X)/2, (a.Y+b.Y)/2, 0)
		out := convertLevels(m.Map())
		if x.refused {
			if out.err == nil || !strings.Contains(out.err.Error(), "the point of a slope") {
				t.Errorf("%s: %v", x.name, out.err)
			}
			continue
		}
		if out.err != nil {
			t.Errorf("%s: %v", x.name, out.err)
			continue
		}
		c := &out.levels[0]
		// a slope is rounded to 1/4,096, half of which along x and y makes 8 steps over the length of a level
		if n := c.slopes(t, 0, 8); n != 8 {
			t.Errorf("%s: %d heights come from a slope", x.name, n)
		}
		s, first := c.Rooms[0].FloorSlope, c.shape.corner[0][0]
		if x.corner != (int64(s.X) == first.X && int64(s.Y) == first.Y) {
			t.Errorf("%s: the slope is told from %d, %d, the first corner is %v", x.name, s.X, s.Y, first)
		}
	}
}

// The place that a slope is told from is a position, too. Here the middle of what all corners reach is none.
func TestSlopeNearEdgeOfRange(t *testing.T) {
	c := convertHall(t, func(m *made.Maker) {
		r := m.Room(-16384, 0, []made.Point{{X: 4000, Y: 40000}, {X: 2000, Y: 42000}, {X: 2000, Y: 64000}, {X: -64000, Y: 64000}, {X: -64000, Y: 40000}}...)
		r.FloorStat, r.FloorSlope = mapv7.Sloped, 256
		m.Begin(r, -30000, 50000, 0)
		m.Room(-16384, 0, made.Rectangle(60000, -64000, 64000, -60000)...) // so that the middle of the level is 0, 0
	})
	if n := c.slopes(t, 0, 8); n != 5 {
		t.Errorf("%d heights come from a slope", n)
	}
	if s := c.Rooms[0].FloorSlope; c.shape.corner[0][0] == (cells.Point{X: int64(s.X), Y: int64(s.Y)}) {
		t.Error("the first corner would do")
	}
}

// A door can push a wall of a sloped room so far that the slope could not be told from anywhere. When the level
// starts, the first corner does, so the level is fine.
func TestSlopeOfRoomThatGrows(t *testing.T) {
	c := convertHall(t, func(m *made.Maker) {
		r := m.Room(-16384, 0, []made.Point{{X: 8000, Y: 60000}, {X: 0, Y: 60080}, {X: 0, Y: -5400}, {X: 8000, Y: -5400}}...)
		r.FloorStat, r.FloorSlope = mapv7.Sloped, 256
		m.Begin(r, 4000, 30000, 0)
		d := m.Room(-16384, 0, made.Rectangle(0, -7400, 8000, -5400)...)
		d.LoTag = slidingDoor
		m.Effect(d, 4000, -6000, 0, effectSlide, 0).Angle = turn / 4
		m.Object(d, 4000, -6000, 0, speedObject).LoTag = 500
		m.Room(-16384, 0, made.Rectangle(0, -60080, 4000, -56000)...) // so that the middle of the level is 0 along y
	})
	if c.Moves["sliding door"] != 1 {
		t.Errorf("works %v, stuck %v", c.Moves, c.Stuck)
	}
	s, first := c.Rooms[0].FloorSlope, c.shape.corner[0][0]
	if int64(s.X) != first.X || int64(s.Y) != first.Y {
		t.Errorf("the slope is told from %d, %d, the first corner is %v", s.X, s.Y, first)
	}
}

// Who starts below a floor is lifted onto it, also where it slopes.
func TestStartBelowFloor(t *testing.T) {
	for _, sloped := range []bool{false, true} {
		c := convertHall(t, func(m *made.Maker) {
			r := hall(m)
			if sloped { // it rises by 1 in 11 away from the first wall
				r.FloorStat, r.FloorSlope = mapv7.Sloped, -384
			}
			m.Start.Z = 2048
		})
		r := &c.Rooms[c.Pieces[c.Start.Piece].Room]
		low, high := r.FloorAt(c.Start.X, c.Start.Y), r.CeilingAt(c.Start.X, c.Start.Y)
		if d := c.Start.Z - low; d < 1 || d > 8 || c.Start.Z >= high {
			t.Errorf("sloped %v: the start is %d above the floor", sloped, d)
		}
	}
}

// Two corners a step apart can change places when they are rounded. Then the walls of their room cross, and it
// is left out. If the level starts there, the message says so.
func TestStartInLostRoom(t *testing.T) {
	const lost, outside = "the level starts in room 1, which cannot be cut into convex pieces: its walls cross", "the level starts outside of all rooms"
	for _, x := range []struct {
		name   string
		x, y   int32
		sector int16
		want   string // how the message begins after the name of the file, or nothing if the level is fine
	}{
		{"in another room", 22000, 22000, 0, ""},
		{"in the room", -2700, 4100, 1, lost},
		{"in the room, but the file names another one", -2700, 4100, 0, lost},
		{"nowhere, and the file names the room", 15000, 1000, 1, outside},
	} {
		m := &made.Maker{}
		m.Room(-16384, 0, made.Rectangle(20000, 20000, 24000, 24000)...)
		m.Room(-16384, 0, []made.Point{{X: -2240, Y: 3177}, {X: 6697, Y: 6978}, {X: 6699, Y: 6979}, {X: -7473, Y: 3572}}...)
		level := m.Map()
		level.X, level.Y, level.Sector = x.x, x.y, x.sector
		out := convertLevels(level)
		if x.want == "" {
			if out.err != nil || out.levels[0].Lost != 1 {
				t.Errorf("%s: %v", x.name, out.err)
			}
		} else if out.err == nil || !strings.HasPrefix(out.err.Error(), "E1L1.MAP: "+x.want) {
			t.Errorf("%s: %v", x.name, out.err)
		}
	}
}
