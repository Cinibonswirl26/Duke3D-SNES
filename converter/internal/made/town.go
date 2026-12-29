// SPDX-License-Identifier: GPL-2.0-or-later

package made

import (
	"math/rand/v2"
	"slices"

	"slipway/internal/mapv7"
)

// Measured says how large one level can get: at least the largest of the values that were measured in
// real levels; see docs/m3-plan.md. No real level has all of them at once.
type Measured struct{ Rooms, Walls, Pieces, WallsOfOneRoom, Extent, SlopedPercent, SeeThrough int }

// Largest is what the made levels have to reach.
var Largest = Measured{Rooms: 557, Walls: 3437, Pieces: 999, WallsOfOneRoom: 81, Extent: 128512, SlopedPercent: 45, SeeThrough: 46}

// Town is a level as large as they get: rows of rooms with short passages between them, pillars, slopes,
// skies, water, gratings, doors, objects, and more different pictures than there is space for.
func Town() *mapv7.Map {
	const cells = 15
	m, rnd := &Maker{}, rand.New(rand.NewPCG(6, 1))
	// where the rows and columns of rooms begin and end; between two of them is a passage
	lines := func(extent int32) (low, high []int32) {
		weights, sum := make([]int32, cells), int32(0)
		for i := range weights { // each fifth one is large
			if weights[i] = 8 + rnd.Int32N(5); i%5 == 2 {
				weights[i] *= 5
			}
			sum += weights[i]
		}
		at := int32(0)
		for i, w := range weights {
			end := at + extent/sum*w&^63
			if i == cells-1 {
				end = extent
			}
			low = append(low, at)
			at = end
			if i < cells-1 {
				end -= 256 + 64*rnd.Int32N(6)
			}
			high = append(high, end)
		}
		return low, high
	}
	x0, x1 := lines(int32(Largest.Extent) + 256)
	y0, y1 := lines(96 * 1024)

	type passage struct {
		from, side int
		at, broad  int32 // where it begins, and its width
	}
	var passages []passage
	doors := make([][4][]int32, cells*cells) // where passages begin and end, on the four sides of each room
	for i := range cells * cells {
		for side, there := range []bool{i%cells < cells-1, i/cells < cells-1} {
			if !there || rnd.IntN(9) == 0 {
				continue
			}
			low, high, next := y0[i/cells], y1[i/cells], i+1
			if side == 1 {
				low, high, next = x0[i%cells], x1[i%cells], i+cells
			}
			broad := min(512<<rnd.IntN(4), (high-low-128)&^63)
			at := low + 64 + rnd.Int32N((high-low-128-broad)/64+1)*64
			doors[i][side], doors[next][side+2] = []int32{at, at + broad}, []int32{at, at + broad}
			passages = append(passages, passage{i, side, at, broad})
		}
	}
	paint := func(r *Room) {
		r.CeilingPic, r.FloorPic = Patterns+int16(rnd.IntN(PatternCount)), Patterns+int16(rnd.IntN(PatternCount))
		r.CeilingShade, r.FloorShade = int8(rnd.IntN(28)-4), int8(rnd.IntN(28)-4)
		if n := r.number; n%8 == 1 {
			r.CeilingPic, r.FloorPic = pictured[n/8%len(pictured)], pictured[n/16%len(pictured)]
			r.CeilingPal, r.FloorPal = 2, 1
		}
		picture := Patterns + int16(rnd.IntN(PatternCount))
		r.Each(func(w *mapv7.Wall) {
			if w.Pic = picture; rnd.IntN(16) == 0 {
				dress(w, rnd.IntN(16*len(pictured)), rnd)
			}
			w.Shade = int8(rnd.IntN(28) - 4)
		})
	}
	// tilt slopes the floor or the ceiling of a room, so that they do not meet
	tilt := func(r *Room, long int32) {
		if rnd.IntN(100) >= 55 {
			return
		}
		drop := (r.FloorZ - r.CeilingZ) / 8 * (rnd.Int32N(9) - 4) / 5
		if rnd.IntN(2) == 0 {
			r.slope(min(drop, 2048), long)
		}
		if r.FloorSlope == 0 {
			r.slopeCeiling(drop|1024, long)
		}
	}
	floors := make([]int32, cells*cells)
	for i := range floors {
		c, r := i%cells, i/cells
		near := int32(0) // a room is about as high as the ones next to it
		if c > 0 {
			near = floors[i-1]
		}
		if r > 0 {
			near = (near + floors[i-cells]) / 2
		}
		floors[i] = near&^1023 + 1024*(rnd.Int32N(7)-3)
		at := doors[i]
		slices.Reverse(at[1]) // around the room, these two sides run backwards
		slices.Reverse(at[2])
		var outline []Point
		var middle int // of the outline: where its second side begins
		for side, from := range []Point{{x0[c], y0[r]}, {x1[c], y0[r]}, {x1[c], y1[r]}, {x0[c], y1[r]}} {
			if outline = append(outline, from); side == 1 {
				middle = len(outline) - 1
			}
			for _, v := range at[(side+3)%4] {
				if side%2 == 0 {
					outline = append(outline, Point{v, from.Y})
				} else {
					outline = append(outline, Point{from.X, v})
				}
			}
		}
		if i%2 == 1 { // its first wall runs along y, so it slopes along x
			outline = append(outline[middle:], outline[:middle]...)
		}
		m.Room(floors[i]-16384-2048*rnd.Int32N(12), floors[i], outline...)
	}
	for i, room := range m.Rooms { // all rooms so far; the pillars add some
		c, r := i%cells, i/cells
		wide, long := x1[c]-x0[c], y1[r]-y0[r]
		if i%cells%2 == 1 && i%7 < 4 {
			room.CeilingStat, room.CeilingPic, room.CeilingZ = mapv7.Parallax, Cloud, room.CeilingZ-16384
		}
		x, y := x0[c]+wide/2&^63, y0[r]+long/2&^63
		half := min(wide, long) / 8 &^ 63
		pillar := Regular(x, y, float64(half), 3+rnd.IntN(4), rnd.Float64())
		if i%12 != 0 {
			room.Hole(Reversed(pillar)...)
		} else {
			paint(m.within(room, room.CeilingZ, room.FloorZ-2048, pillar...)) // a step
		}
		paint(room)
		if i%2 == 1 {
			tilt(room, wide)
		} else {
			tilt(room, long)
		}
		if i%10 == 9 && room.FloorSlope == 0 {
			room.LoTag = 1 // water
		}
		for range 2 {
			n, x, y := rnd.IntN(5), x0[c]+64+rnd.Int32N(wide/4), y0[r]+64+rnd.Int32N(long-128)
			p := m.Object(room, x, y, room.floorAt(x, y), []int16{Crate, Lamp, Shifted, Odd, Tiny}[n])
			// at most 48 units high, so that it does not stick out through a ceiling
			p.RepeatX, p.RepeatY = uint8(32+rnd.IntN(64)), uint8([]int{32, 32, 32, 16, 128}[n]+rnd.IntN(16))
			p.Shade = int8(rnd.IntN(20))
		}
		p := m.Object(room, x0[c]+16, y0[r]+128, room.FloorZ-8192, Poster)
		p.Stat = mapv7.SpriteOnWall | mapv7.SpriteOneSided
	}
	m.Begin(m.Rooms[0], 256, 256, (east+south)/2)
	for i, p := range passages {
		c, r := p.from%cells, p.from/cells
		outline := Rectangle(x1[c], p.at, x0[min(c+1, cells-1)], p.at+p.broad)
		far, there := x0[min(c+1, cells-1)]-x1[c], floors[p.from+1]
		if p.side == 1 {
			outline = Rectangle(p.at, y1[r], p.at+p.broad, y0[r+1])
			far, there = y0[r+1]-y1[r], floors[p.from+cells]
		} else { // the first wall is the one to the room before it
			outline = append(outline[3:], outline[:3]...)
		}
		here := floors[p.from]
		room := m.Room(min(here, there)-12288, (here+there)/2, outline...)
		paint(room)
		switch {
		case i%2 == 0 && here != there: // a ramp from floor to floor
			room.FloorZ = here
			room.slope(there-here, far)
		case i%2 == 0:
			tilt(room, far)
		case i%16 == 1: // a door that rises
			room.LoTag, room.CeilingZ = 20, room.FloorZ
		}
		if i%6 == 0 { // a grating at its near end
			near := &room.Outlines[0][0]
			near.Stat, near.OverPic = near.Stat|mapv7.WallSeeThrough|mapv7.WallBlocks, Grating
			// the other side is found by its place
			b := room.Outlines[0][1]
			m.Rooms[p.from].Each(func(w *mapv7.Wall) {
				if w.X == b.X && w.Y == b.Y {
					w.Stat, w.OverPic = w.Stat|mapv7.WallSeeThrough|mapv7.WallBlocks, Grating
				}
			})
		}
	}
	return m.Map()
}
