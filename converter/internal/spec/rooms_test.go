// SPDX-License-Identifier: GPL-2.0-or-later

package spec

import (
	"testing"

	"slipway/internal/build"
	"slipway/internal/made"
	"slipway/internal/mapv7"
)

const unit = 256 // of a height in a level file, which grows downwards

// smallMap makes the rooms of a map and returns the one in which it starts.
type smallMap func(m *made.Maker) *made.Room

// TestRooms compares views of small maps that hold what the levels made by rules do not have.
func TestRooms(t *testing.T) {
	const near, far = -64 * unit, -200 * unit // skies
	for _, c := range []struct {
		name  string
		rooms smallMap
	}{
		{"higher than a level edge can say", highRooms},
		{"a floor that crosses this one along the opening", crossingFloors},
		{"one ceiling stored at three heights", oneCeiling},
		{"a step half as high as it is stored", halfStep},
		{"a floor that rises to the middle of a wall", upTheWall},
		{"floor and ceiling that meet", wedge},
		{"pictures that stick in walls", stuckPictures},
		{"a wall that rises above the near sky", yards(false, false, yard{near, 0, made.Cloud}, yard{far, 0, made.Cloud})},
		{"the same behind a fence", yards(false, true, yard{near, 0, made.Cloud}, yard{far, 0, made.Cloud})},
		{"the same under another sky", yards(false, false, yard{near, 0, made.Cloud}, yard{far, 0, made.Plaster})},
		{"the same under another sky behind a fence", yards(false, true, yard{near, 0, made.Cloud}, yard{far, 0, made.Plaster})},
		{"under one sky, all of the far room higher up", yards(false, false, yard{near, 0, made.Cloud}, yard{far, -90 * unit, made.Cloud})},
		{"over one abyss, all of the far room lower down", yards(true, false, yard{near, 0, made.Cloud}, yard{16 * unit, 64 * unit, made.Cloud})},
		{"the same behind the fence", yards(true, true, yard{near, 0, made.Cloud}, yard{16 * unit, 64 * unit, made.Cloud})},
		{"a floor that ends at an abyss", brink},
		{"over two abysses, the far one deeper", yards(true, false, yard{near, 0, made.Cloud}, yard{near, 64 * unit, made.Plaster})},
		{"the same over a fence", yards(true, true, yard{near, 0, made.Cloud}, yard{near, 64 * unit, made.Plaster})},
	} {
		// Where floor and ceiling meet, the middle of a plane can be behind the other one.
		limits := usual.with(labels, 1_000_000).with(middleShades, 40)
		m := &made.Maker{}
		m.Begin(c.rooms(m), 1024, 512, 512)
		e, err := build.Convert(made.GRP(m.Map()), build.FirstEpisode[:1])
		if err != nil {
			t.Fatal(err)
		}
		for _, shape := range []string{"tall", "wide"} {
			views(t, c.name+", "+shape, e.Levels[0], shape, 100, limits)
		}
	}
}

func highRooms(m *made.Maker) *made.Room {
	r := m.Room(-2600*unit, 0, made.Rectangle(0, 0, 4096, 4096)...)
	m.Room(-2200*unit, -16*unit, made.Rectangle(4096, 1024, 8192, 3072)...)
	m.Room(-3000*unit, 16*unit, made.Rectangle(1024, 4096, 3072, 8192)...)
	return r
}

// tilted makes a plane of a room rise from its first wall on, by 1/4,096 for each step of the slope.
func tilted(stat *uint16, slope *int16, rise int16) { *stat, *slope = mapv7.Sloped, rise }

// crossingFloors has rooms on both sides whose floors are 32 units lower at one end of the opening, and 32
// higher at the other.
func crossingFloors(m *made.Maker) *made.Room {
	first := m.Room(-160*unit, 0, made.Rectangle(0, 0, 4096, 4096)...)
	for i := range int32(2) {
		r := m.Room(-160*unit, 32*unit, made.Rectangle(4096*(1-2*i), 0, 4096*(2-2*i), 4096)...)
		tilted(&r.FloorStat, &r.FloorSlope, -1024)
	}
	return first
}

// oneCeiling has a ceiling that goes on through three rooms, and a step in the floor at each opening.
func oneCeiling(m *made.Maker) (first *made.Room) {
	for i := range int32(3) {
		r := m.Room(-160*unit+i*8192, i*(8192-16*unit), made.Rectangle(0, 4096*i, 4096, 4096*(i+1))...)
		tilted(&r.CeilingStat, &r.CeilingSlope, 512)
		tilted(&r.FloorStat, &r.FloorSlope, 512)
		if i == 0 {
			first = r
		}
	}
	return first
}

// halfStep has a floor that is stored 32 units lower than the first one, and is 16 lower where they meet.
func halfStep(m *made.Maker) *made.Room {
	turned := func(y int32) []made.Point {
		return []made.Point{{X: 4096, Y: y + 4096}, {X: 0, Y: y + 4096}, {X: 0, Y: y}, {X: 4096, Y: y}}
	}
	a, b := m.Room(-160*unit, 0, turned(0)...), m.Room(-160*unit, 32*unit, turned(4096)...)
	tilted(&a.FloorStat, &a.FloorSlope, 256)
	tilted(&b.FloorStat, &b.FloorSlope, -256)
	return a
}

// upTheWall has a floor that begins 16 units below the one before it, and meets the last wall halfway up.
func upTheWall(m *made.Maker) *made.Room {
	first := m.Room(-160*unit, 16*unit, made.Rectangle(0, 0, 4096, 4096)...)
	r := m.Room(-160*unit, 0, made.Rectangle(0, 4096, 4096, 8192)...)
	tilted(&r.FloorStat, &r.FloorSlope, 256)
	m.Room(-160*unit, 160*unit, made.Rectangle(0, 8192, 4096, 12288)...)
	return first
}

// wedge is a room that is shut from its middle on: there its ceiling comes down to the floor.
func wedge(m *made.Maker) *made.Room {
	r := m.Room(-64*unit, 0, made.Rectangle(0, 0, 2048, 4096)...)
	tilted(&r.CeilingStat, &r.CeilingSlope, 2048)
	for y := range int32(4) {
		m.Object(r, 400+400*y, 600+800*y, 0, made.Lamp)
	}
	return r
}

// stuckPictures has posters that stand askew in its walls, and in the middle one with an object on its line.
func stuckPictures(m *made.Maker) *made.Room {
	r := m.Room(-64*unit, 0, made.Rectangle(0, 0, 4096, 4096)...)
	for n := range int32(8) {
		at := []made.Point{{X: 900 + 260*n, Y: 40}, {X: 4056, Y: 900 + 260*n}, {X: 900 + 260*n, Y: 4056}, {X: 40, Y: 900 + 260*n}}[n%4]
		p := m.Object(r, at.X, at.Y, -int32(n%3)*8*unit, made.Poster)
		p.Angle, p.Stat = int16(256*(n%4)*2+128+37*n), mapv7.SpriteOnWall
	}
	p := m.Object(r, 2048, 2048, 0, made.Poster)
	p.Angle, p.Stat = 0, mapv7.SpriteOnWall // it runs along y
	m.Object(r, 2048, 2048+128, 0, made.Lamp)
	return r
}

// brink is a yard with a floor, and an abyss behind it.
func brink(m *made.Maker) *made.Room {
	first := yards(false, false, yard{-64 * unit, 0, made.Cloud}, yard{-64 * unit, 16 * unit, made.Cloud})(m)
	far := m.Rooms[1]
	far.FloorStat, far.FloorPic = mapv7.Parallax, made.Cloud
	return first
}

type yard struct {
	ceiling, floor int32
	sky            int16
}

// yards are two rooms, one behind the other. Their ceilings, or their floors, are sky.
func yards(abyss, fence bool, near, far yard) smallMap {
	return func(m *made.Maker) *made.Room {
		for i, y := range []yard{near, far} {
			at := 2048 * int32(i)
			r := m.Room(y.ceiling, y.floor, made.Rectangle(0, at, 2048, at+2048)...)
			if abyss {
				r.FloorStat, r.FloorPic = mapv7.Parallax, y.sky
			} else {
				r.CeilingStat, r.CeilingPic = mapv7.Parallax, y.sky
			}
			if between := &r.Outlines[0][2-2*i]; fence {
				between.Stat, between.OverPic = mapv7.WallSeeThrough, made.Grating
			}
		}
		return m.Rooms[0]
	}
}
