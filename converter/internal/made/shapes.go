// SPDX-License-Identifier: GPL-2.0-or-later

package made

import (
	"math"

	"slipway/internal/mapv7"
)

// Shapes has rooms that are hard to cut into pieces, slopes, and skies.
func Shapes() *mapv7.Map {
	m := &Maker{}
	m.halls(manyWalls, pool, rings, touching, fins, noArea, staircase, terrain, steep, wedges, skies, skyFloors, sameRoom)
	return m.Map()
}

// WallsOfOneRoom is how many walls the largest room of Shapes has.
const WallsOfOneRoom = 81

// manyWalls is a hall with a jagged far wall and a star in the middle.
func manyWalls(m *Maker) {
	const points = 20 // of the star
	var jagged []Point
	for i := range int32(WallsOfOneRoom - 6 - 2*points) {
		jagged = append(jagged, Point{3968 - 112*i, 4096 - 384*(1-i%2)})
	}
	outline := append([]Point{{0, 0}, {1024, 0}, {3072, 0}, {4096, 0}, {4096, 4096}}, jagged...)
	hall := m.Room(-16384, 0, append(outline, Point{0, 4096})...)
	near, away := Regular(2048, 2048, 512, points, 0), Regular(2048, 2048, 1024, points, .5/points)
	var star []Point
	for i := range points {
		star = append(star, near[i], away[i])
	}
	hall.Hole(Reversed(star)...)
}

// pool is round, with more sides than a piece may have, and full of water. In it is a round pillar.
func pool(m *Maker) {
	hall := m.front(4096)
	water := m.within(hall, -16384, 1024, Regular(2048, 2048, 1600, 40, 0)...)
	water.LoTag, water.FloorShade = 1, 8
	water.Hole(Reversed(Regular(2048, 2048, 300, 12, 0))...)
}

// within is a room inside another one, which gets a hole for it.
func (m *Maker) within(in *Room, ceiling, floor int32, outline ...Point) *Room {
	in.Hole(Reversed(outline)...)
	return m.Room(ceiling, floor, outline...)
}

// rings has a room in a room in a room, around a pillar with three corners.
func rings(m *Maker) {
	in := m.front(4096)
	for i := range int32(4) {
		in = m.within(in, -16384+1024*i, -1024*(i+1), Rectangle(384+384*i, 640+320*i, 3712-384*i, 3712-320*i)...)
	}
	in.Hole(Reversed(Regular(2048, 2176, 160, 3, 0))...)
}

// touching has outlines that touch themselves: at a corner, where a hole meets a wall, where two
// holes meet each other, and where a hole meets a corner.
func touching(m *Maker) {
	hall := m.Room(-16384, 0, Point{0, 0}, Point{1024, 0}, Point{3072, 0}, Point{4096, 0}, Point{4096, 2048},
		Point{2560, 2048}, Point{4096, 3584}, Point{4096, 4096}, Point{0, 4096}, Point{0, 3584}, Point{1536, 2048}, Point{0, 2048})
	hall.Hole(Reversed([]Point{{2048, 1024}, {2560, 2048}, {1536, 2048}})...) // its corners meet two of the outline
	hall.Hole(Reversed(Rectangle(1536, 3072, 2048, 3584))...)
	hall.Hole(Reversed(Rectangle(2048, 3584, 2560, 3840))...)          // meets the one before
	hall.Hole(Point{3072, 4096}, Point{3328, 3712}, Point{2816, 3712}) // meets the middle of a wall
	hall.Hole(Point{0, 0}, Point{256, 768}, Point{768, 256})           // meets a corner
}

// fins has walls that run out and straight back, with nothing between them.
func fins(m *Maker) {
	m.Room(-16384, 0, Point{0, 0}, Point{1024, 0}, Point{3072, 0}, Point{4096, 0},
		Point{4096, 2048}, Point{3072, 2048}, Point{4096, 2048},
		Point{4096, 4096}, Point{2048, 4096}, Point{2048, 2560}, Point{1536, 2560}, Point{2048, 2560}, Point{2048, 3328}, Point{2048, 4096},
		Point{0, 4096})
}

// noArea is a hall with a room behind it, and one without any area between them.
func noArea(m *Maker) {
	m.front(2048, 3072, 1024)
	m.Room(-12288, 0, Point{3072, 2048}, Point{2048, 2048}, Point{1024, 2048})
	m.back(2048, 1024, 2048, 3072)
}

// staircase winds around a pillar and passes over its own beginning.
func staircase(m *Maker) {
	const steps, turn = 20, 16
	m.front(256, 2560, 1536)
	near, away := Regular(2048, 2176, 512, turn, -.25), Regular(2048, 2176, 1536, turn, -.25)
	m.Room(-16384, 0, Point{1536, 256}, Point{2560, 256}, away[1], away[0])
	for i := range int32(steps) {
		k, n := i%turn, (i+1)%turn
		s := m.Room(-16384-1024*i, -1024*i, away[k], away[n], near[n], near[k])
		s.Outlines[0][0].Pic = Patterns + int16(i)
	}
	k := steps % turn
	beyond := Regular(2048, 2176, 1792, turn, -.25)
	m.Room(-16384-1024*steps, -1024*steps, away[k], beyond[k], beyond[k+1], away[k+1], near[k+1], near[k])
}

// slope makes the floor of a room fall to the right of its first wall, by drop over a length.
func (r *Room) slope(drop, length int32) {
	r.FloorStat, r.FloorSlope = r.FloorStat|mapv7.Sloped, int16(math.Round(float64(drop)*256/float64(length)))
}

// floorAt is the height of the floor of a room at a place.
func (r *Room) floorAt(x, y int32) int32 {
	a, b := r.Outlines[0][0], r.Outlines[0][1]
	dx, dy := int64(b.X-a.X), int64(b.Y-a.Y)
	// whole numbers up to here, so that every computer rounds alike
	away := float64(dx*int64(y+r.origin.Y-a.Y)-dy*int64(x+r.origin.X-a.X)) / math.Sqrt(float64(dx*dx+dy*dy))
	return r.FloorZ + int32(float64(r.FloorSlope)*away/256)
}

// slopeCeiling makes the ceiling of a room go down in the same way.
func (r *Room) slopeCeiling(drop, length int32) {
	r.CeilingStat, r.CeilingSlope = r.CeilingStat|mapv7.Sloped, int16(math.Round(float64(drop)*256/float64(length)))
}

// terrain is made of triangles without a step between them, under a sky. A slope is measured from the
// first wall, so that wall is level: it runs along a diagonal, and all places on a diagonal are as high.
func terrain(m *Maker) {
	m.front(512, 3072, 1024)
	const cells, size = 7, 512
	heights := [2*cells + 1]int32{0, 0, -1024, -1536, -1536, -3072, -2048, 0, 1024, 1024, 0, -4096, -2048, -1024, 0}
	at := func(i, j int32) Point { return Point{256 + i*size, 512 + j*size} }
	for j := range int32(cells) {
		for i := range int32(cells) {
			a, b := at(i+1, j), at(i, j+1) // the diagonal
			h := heights[i+j+1]
			for k, r := range []*Room{m.Room(-32768, h, b, a, at(i+1, j+1)), m.Room(-32768, h, a, b, at(i, j))} {
				r.slope(heights[i+j+2-2*int32(k)]-h, 362) // 512 / root of 2
				r.CeilingStat, r.CeilingPic = mapv7.Parallax, Cloud
				r.FloorPic = Patterns + int16(i+j)%5
			}
		}
	}
}

// steep has a ramp, and a shaft whose floor and ceiling are as steep as in any real level.
func steep(m *Maker) {
	m.front(1024, 3072, 1024)
	ramp := m.Room(-20480, 0, Rectangle(1024, 1024, 3072, 2048)...)
	ramp.slope(-4096, 1024)
	ramp.slopeCeiling(-2048, 1024)
	shaft := m.Room(-20480, -4096, Rectangle(1024, 2048, 3072, 2560)...)
	shaft.slope(-6*512*16, 512)
	shaft.slopeCeiling(-6*512*16, 512)
	m.Room(-20480-6*512*16, -4096-6*512*16, Rectangle(1024, 2560, 3072, 4096)...)
	// a floor that rises across the way to the ramp
	m.Rooms[ramp.number].Each(func(w *mapv7.Wall) { w.Stat |= mapv7.WallAlignBottom })
}

// wedges has rooms whose floor and ceiling meet: behind that line they are shut.
func wedges(m *Maker) {
	m.front(1024, 3584, 2560, 1536, 512)
	for i := range int32(2) {
		x := 512 + 2048*i
		r := m.Room(-8192, 0, Rectangle(x, 1024, x+1024, 2560)...)
		if i == 0 {
			r.slope(-12288, 1536)
		} else {
			r.slope(-6144, 1536)
			r.slopeCeiling(6144, 1536)
		}
	}
	m.back(2560, 512, 1536, 2560, 3584)
}

// fence puts a grating between two rooms, one of which lies behind the other.
func fence(near, far *Room) {
	for _, w := range []*mapv7.Wall{&near.Outlines[0][2], &far.Outlines[0][0]} {
		w.Stat, w.OverPic = mapv7.WallSeeThrough, Grating
	}
}

// skies has rooms with a sky at all heights next to each other, also sloping ones, and one under a roof.
// Two of them are behind fences.
func skies(m *Maker) {
	m.front(256)
	var rooms []*Room
	ceilings := []int32{-8192, -32768, -12288, -4096, -24576, -16384}
	for i, ceiling := range ceilings {
		x := int32(i%3)*1365 + int32(i%3)/2
		y := 256 + int32(i/3)*1920
		r := m.Room(ceiling, 1024*int32(i%4), Rectangle(x, y, int32(i%3+1)*1365+int32(i%3+1)/2, y+1920)...)
		if i != 4 {
			r.CeilingStat, r.CeilingPic = mapv7.Parallax, Cloud
		}
		if i%2 == 1 {
			r.slopeCeiling(4096, 1920)
		}
		rooms = append(rooms, r)
	}
	fence(rooms[0], rooms[3])
	fence(rooms[2], rooms[5])
}

// skyFloors has pits without a bottom next to each other, one of them behind a fence, and water that slopes.
func skyFloors(m *Maker) {
	m.front(512, 3072, 2048, 1024)
	var rooms []*Room
	for i, floor := range []int32{4096, 16384, 1024, 8192} {
		x, y := 1024+1024*int32(i%2), 512+1536*int32(i/2)
		r := m.Room(-16384-2048*int32(i), floor, Rectangle(x, y, x+1024, y+1536)...)
		r.FloorStat, r.FloorPic = mapv7.Parallax, Cloud
		switch i {
		case 1: // open above and below
			r.CeilingStat, r.CeilingPic = mapv7.Parallax, Cloud
		case 2: // water instead
			r.FloorStat, r.FloorPic, r.LoTag = 0, Plaster, 1
			r.slope(-512, 1536)
		}
		rooms = append(rooms, r)
	}
	fence(rooms[1], rooms[3])
}

// sameRoom has a moat that parts a room into two: the bank and the island are one room. On the island is
// a pit, and in it a pillar.
func sameRoom(m *Maker) {
	hall := m.front(4096)
	moat := m.within(hall, -16384, 2048, Regular(2048, 2176, 1792, 8, 1./16)...)
	island := Regular(2048, 2176, 1280, 8, 1./16)
	moat.Hole(Reversed(island)...)
	hall.Hole(island...)
	pit := m.within(hall, -14336, 1024, Rectangle(1536, 1664, 2560, 2688)...)
	pit.Hole(Reversed(Rectangle(1920, 2048, 2176, 2304))...)
}
