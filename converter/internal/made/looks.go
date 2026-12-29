// SPDX-License-Identifier: GPL-2.0-or-later

package made

import (
	"math/rand/v2"

	"slipway/internal/mapv7"
)

const (
	skirt = 1024 // depth of the halls whose far wall has niches
	down  = south
)

// Looks has walls with every way of being painted, everything that can go, and objects of every kind.
func Looks() *mapv7.Map {
	m := &Maker{}
	rnd := rand.New(rand.NewPCG(4, 1))
	m.halls(gallery(0, rnd), gallery(1, rnd), gallery(2, rnd), gallery(3, rnd), grates, oneWay, glass, fields, fieldAcross,
		blown, chain, facing, flat, large, leftOut)
	return m.Map()
}

// pictured are the pictures that the niches show in turn.
var pictured = []int16{Bricks, Tall, Odd, Animated, Swinging, Backwards, Tiles, Tiny, Shifted}

// dress paints a wall. The lowest bits of n say how it is turned, the rest is left to chance.
func dress(w *mapv7.Wall, n int, rnd *rand.Rand) {
	for i, bit := range []uint16{mapv7.WallMirrored, mapv7.WallFlipped, mapv7.WallAlignBottom, mapv7.WallSwapBottom} {
		if n>>i&1 != 0 {
			w.Stat |= bit
		}
	}
	w.Pic = pictured[n%len(pictured)]
	w.Pal = []uint8{0, 0, 1, 2, 7}[n%5] // there is no swap 7
	w.Shade = int8(rnd.IntN(40) - 8)
	w.PanX, w.PanY = uint8(rnd.IntN(256)), uint8(rnd.IntN(256))
	w.RepeatX = []uint8{0, 1, 4, 40, 255}[rnd.IntN(5)] // 0: as large as down
	w.RepeatY = []uint8{8, 8, 3, 16, 1, 60}[rnd.IntN(6)]
}

// gallery returns a hall with niches whose floors and ceilings are higher and lower than its own.
func gallery(k int, rnd *rand.Rand) func(*Maker) {
	return func(m *Maker) {
		const niches = 8
		var corners []int32
		for i := int32(niches) - 1; i >= 0; i-- {
			corners = append(corners, 512*i+448, 512*i+64)
		}
		hall := m.front(skirt, corners...)
		n := 2 * niches * k
		for i := range hall.Outlines[0][5:] {
			dress(&hall.Outlines[0][5+i], n+i, rnd)
		}
		for i := range int32(niches) {
			heights := [4][2]int32{{-12288, -2048}, {-20480, 2048}, {-14336, 1024}, {-18432, -1024}}[i%4]
			niche := m.Room(heights[0], heights[1], Rectangle(512*i+64, skirt, 512*i+448, skirt+512)...)
			side := 0
			niche.Each(func(w *mapv7.Wall) { dress(w, n+int(i)+5*side, rnd); side++ })
		}
	}
}

// windows makes a hall with n openings of 384 steps to a room behind it, and calls f with both sides
// of each.
func (m *Maker) windows(n int32, f func(i int, front, back *mapv7.Wall)) (hall, room *Room) {
	var near, away []int32
	for i := range n {
		x := 4096*i/n&^63 + 64
		near = append(near, x, x+384)
		away = append([]int32{x + 384, x}, away...)
	}
	hall, room = m.front(skirt, away...), m.back(skirt, near...)
	for i := range int(n) {
		f(i, &hall.Outlines[0][5+2*(int(n)-1-i)], &room.Outlines[0][1+2*i])
	}
	return hall, room
}

// grates has see-through walls: seen from both sides or from one, turned in every way, two in a row.
func grates(m *Maker) {
	_, room := m.windows(8, func(i int, front, back *mapv7.Wall) {
		for side, w := range []*mapv7.Wall{front, back} {
			if side == 1 && i%4 == 3 {
				continue // it is there only for who looks from the hall
			}
			w.Stat, w.OverPic = mapv7.WallSeeThrough, Grating
			for k, bit := range []uint16{mapv7.WallBlocks, mapv7.WallBlocksShots, mapv7.WallAlignBottom} {
				if (i+side)>>k&1 != 0 {
					w.Stat |= bit
				}
			}
			switch i {
			case 4:
				w.Stat |= mapv7.WallMirrored
			case 5:
				w.Stat |= mapv7.WallFlipped
			case 6:
				w.OverPic, w.Pal = OtherGlass, 2
			case 7:
				w.OverPic, w.Shade = Lamp, 12
			}
		}
	})
	room.CeilingZ, room.FloorZ = -12288, -1024
	room.slope(-3072, 3072)
	// a cage in the room behind
	cage := m.within(room, -10240, -2048, Rectangle(1024, 1536, 3072, 3072)...)
	for _, o := range [][]mapv7.Wall{cage.Outlines[0], room.Outlines[1]} {
		for i := range o {
			o[i].Stat, o[i].OverPic = mapv7.WallSeeThrough|mapv7.WallBlocks, Grating
		}
	}
}

// oneWay has walls that are seen through from one side only, and one that is solid from both.
func oneWay(m *Maker) {
	_, room := m.windows(4, func(i int, front, back *mapv7.Wall) {
		if i != 1 {
			front.Stat, front.OverPic = mapv7.WallOneWay, Plaster
		}
		if i == 1 || i == 2 {
			back.Stat, back.OverPic = mapv7.WallOneWay|mapv7.WallAlignBottom, Odd
		}
		if i == 3 { // through a grating from the other side
			back.Stat, back.OverPic = mapv7.WallSeeThrough, Grating
		}
	})
	room.FloorZ = 1024
}

// glass has panes, one of which looks different from each side.
func glass(m *Maker) {
	m.windows(5, func(i int, front, back *mapv7.Wall) {
		for _, w := range []*mapv7.Wall{front, back} {
			w.Stat, w.OverPic = mapv7.WallSeeThrough|mapv7.WallBlocks|mapv7.WallBlocksShots, Glass
			if i > 2 {
				w.OverPic = OtherGlass
			}
		}
		if i == 1 {
			back.Pal = 2
		}
	})
}

// fields has force fields: one without any bits, one that a switch turns off, and two that nobody sees.
func fields(m *Maker) {
	m.windows(4, func(i int, front, back *mapv7.Wall) {
		for _, w := range []*mapv7.Wall{front, back} {
			w.OverPic = Field
			if i > 1 {
				w.OverPic, w.Stat = UnseenField, mapv7.WallSeeThrough
			}
		}
		switch i {
		case 1:
			front.LoTag, back.LoTag = 80, 80
			front.Stat, back.Stat = mapv7.WallSeeThrough|mapv7.WallBlocks, mapv7.WallSeeThrough
		case 3:
			front.LoTag = 81
		}
	})
}

// fieldAcross is a field across a whole room, under a ceiling that slopes.
func fieldAcross(m *Maker) {
	m.front(skirt, 3072, 1024)
	room := m.Room(-14336, 0, Point{0, skirt}, Point{1024, skirt}, Point{3072, skirt}, Point{4096, skirt}, Point{0, 4096})
	room.slopeCeiling(2048, 3072)
	beyond := m.Room(-14336, 0, Point{0, 4096}, Point{4096, skirt}, Point{4096, 4096})
	room.Outlines[0][3].OverPic, beyond.Outlines[0][0].OverPic = Field, Field
	room.Outlines[0][3].LoTag = 80
}

// blast makes a room one that an explosion opens. z is the height at which it starts shut.
func (m *Maker) blast(r *Room, x, y, z int32, angle int16) {
	m.Effect(r, x, y, z, 13, 90).Angle = angle
}

// blown has holes in a wall: one whose floor and ceiling both start at its effect, one whose ceiling is
// low at first, one whose floor is high, and one that has a sky above it.
func blown(m *Maker) {
	var near, away []int32
	for i := range int32(4) {
		near, away = append(near, 1024*i+256, 1024*i+768), append([]int32{1024*i + 768, 1024*i + 256}, away...)
	}
	m.front(skirt, away...)
	for i := range int32(4) {
		r := m.Room(-12288, 1024, Rectangle(1024*i+256, skirt, 1024*i+768, 1536)...)
		z, angle := []int32{0, -9216, -2048, -1024}[i], []int16{east, down, down, north}[i]
		if i == 3 {
			r.CeilingZ, r.CeilingStat, r.CeilingPic = -32768, mapv7.Parallax, Cloud
		}
		m.blast(r, 1024*i+512, 1280, z, angle)
	}
	yard := m.back(1536, near...)
	yard.CeilingZ, yard.CeilingStat, yard.CeilingPic = -40960, mapv7.Parallax, Cloud
}

// chain is a row of such rooms under a sky, and one that leads nowhere.
func chain(m *Maker) {
	m.front(skirt, 3072, 1024)
	for i := range int32(4) {
		r := m.Room(-16384-2048*i, 1024*i, Rectangle(1024, skirt+512*i, 3072, skirt+512*i+512)...)
		r.CeilingStat, r.CeilingPic = mapv7.Parallax, Cloud
		if i < 3 {
			m.blast(r, 2048, skirt+512*i+256, -512*i, east)
		}
	}
	alone := m.Room(-16384, 0, Rectangle(1536, 3584, 2560, 4096)...)
	alone.CeilingStat, alone.CeilingPic = mapv7.Parallax, Cloud
	m.blast(alone, 2048, 3840, 0, east)
}

// facing has rows of objects that turn towards the viewer, each a little different.
func facing(m *Maker) {
	hall := m.front(4096)
	pictures := []int16{Crate, Lamp, Odd, Tall, Tiny, Shifted, Swinging, Poster}
	stats := []uint16{0, mapv7.SpriteMirrored, mapv7.SpriteFlipped, mapv7.SpriteCentred, mapv7.SpriteBlocks,
		mapv7.SpriteBlocksShots, mapv7.SpriteTranslucent, mapv7.SpriteMirrored | mapv7.SpriteFlipped | mapv7.SpriteCentred}
	for row := range int32(4) {
		for i, stat := range stats {
			p := m.Object(hall, 256+512*int32(i), 1024+768*row, 0, pictures[(i+3*int(row))%len(pictures)])
			p.Stat, p.Shade, p.Pal = stat, int8(4*i), uint8(i%3)
			p.RepeatX, p.RepeatY = []uint8{64, 32, 8, 100}[row], []uint8{64, 40, 8, 20}[row]
			p.OffsetX, p.OffsetY = int8(row), int8(-5*row)
		}
	}
	// one that is off by a bit, into a wall; one in a corner; one on the line between two rooms
	m.Object(hall, 4100, 2000, 0, Crate).Angle = west
	m.Object(hall, 0, 4096, 0, Lamp)
	m.Object(hall, 2048, 0, 0, Lamp)
}

// flat has pictures on all four walls, and some that stand free or cross a doorway.
func flat(m *Maker) {
	hall := m.front(4096)
	n := int32(0)
	put := func(x, y int32, angle int16, picture int16) *mapv7.Sprite {
		p := m.Object(hall, x, y, -4096-512*n, picture)
		p.Angle, p.Stat = angle, mapv7.SpriteOnWall|mapv7.SpriteOneSided
		n++
		return p
	}
	for i, stat := range []uint16{0, mapv7.SpriteMirrored, mapv7.SpriteFlipped, mapv7.SpriteCentred, mapv7.SpriteBlocks} {
		at := 1024 + 640*int32(i)
		put(16, at, east, Poster).Stat |= stat
		put(4080, at, west, Shifted).Stat |= stat
		put(at-256, 4080, north, Odd).Stat |= stat
	}
	put(512, 0, south, Tall).RepeatX = 40
	put(3584, 0, south, Tiny).RepeatY = 200
	put(-20, 3900, east, Crate) // behind the wall
	put(4096, 700, west, Poster)
	for i := range int32(5) { // in the room, seen from both sides
		p := put(1024+512*i, 2048+300*(i%2), int16(200*i+77), Grating)
		p.Z, p.Stat = 0, mapv7.SpriteOnWall|mapv7.SpriteBlocks
		p.RepeatX, p.RepeatY, p.Shade = uint8(16+20*i), uint8(16+12*i), int8(6*i)
	}
	p := put(1024, 0, east, Grating) // half in the hall, half in the corridor
	p.Z, p.Stat = 0, mapv7.SpriteOnWall
}

// large has objects that are wider than their pieces. None of them reaches into another one or
// through the ceiling: such things cannot be drawn one after the other.
func large(m *Maker) {
	hall := m.front(4096)
	hall.CeilingZ = -36864
	for i := range int32(4) {
		hall.Hole(Reversed(Rectangle(704+768*i, 1536, 896+768*i, 1728))...)
	}
	put := func(x, y int32, picture int16, wide, tall uint8, stat uint16) {
		p := m.Object(hall, x, y, 0, picture)
		p.RepeatX, p.RepeatY, p.Stat, p.Angle = wide, tall, stat, north
	}
	put(2048, 3000, Crate, 255, 255, 0)
	put(1100, 1632, Lamp, 200, 100, 0)
	put(2048, 4080, Large, 120, 60, mapv7.SpriteOnWall)
	put(3100, 1900, Large, 60, 40, mapv7.SpriteOnWall)
	put(3800, 3800, Lamp, 1, 1, 0)
}

// LooksOutside is how many objects of Looks are in no room, or too high.
const LooksOutside = 3

// leftOut has objects that the engine does not get.
func leftOut(m *Maker) {
	hall := m.front(4096)
	for i := range int32(3) {
		m.Object(hall, 1024+768*i, 2048, 0, Crate).Stat = mapv7.SpriteOnFloor | mapv7.SpriteBlocks
	}
	m.Object(hall, 2048, 3072, 0, Crate).Stat = mapv7.SpriteInvisible
	m.Object(hall, 2048, 3072, 0, Crate).RepeatX = 0
	m.Object(hall, 2048, 3072, 0, 5)
	m.Object(hall, 2048, 3072, 0, 299) // an empty picture
	m.Object(hall, -200, 2048, 0, Crate)
	m.Object(hall, 9000, 6000, 0, Crate)
	m.Object(hall, 2048, 3072, -1<<21, Crate)
	m.Object(hall, 2048, 3072, 0, Crate) // the only one that stays
}
