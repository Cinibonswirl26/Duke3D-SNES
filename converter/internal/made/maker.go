// SPDX-License-Identifier: GPL-2.0-or-later

// Package made makes game files by rules, so that everything can be tested without the player's own
// files. Its levels, pictures and colours are original. The numbers of a few pictures and tags are
// those that the player's levels use, because the converter goes by them.
package made

import (
	"math"

	"slipway/internal/mapv7"
)

// Point is a place in the steps of a level file: y grows downwards, 1,024 is a large grid square.
type Point struct{ X, Y int32 }

// Room is a room of a level that is being made. Its outlines run clockwise as seen on a map whose
// y grows downwards, those of holes the other way round.
type Room struct {
	mapv7.Sector
	Outlines [][]mapv7.Wall
	number   int
}

// Maker makes a level.
type Maker struct {
	Start   mapv7.Header
	Rooms   []*Room
	Objects []mapv7.Sprite
}

// wallAt is a wall with a picture that shows its texels as large as those of an object of repeat 64.
func wallAt(p Point) mapv7.Wall {
	return mapv7.Wall{X: p.X, Y: p.Y, OtherWall: -1, OtherSector: -1, Pic: Bricks, RepeatY: 8, Extra: -1}
}

// Room adds a room. Heights grow downwards, 256 are as long as 16 along x or y.
func (m *Maker) Room(ceiling, floor int32, outline ...Point) *Room {
	r := &Room{number: len(m.Rooms)}
	r.CeilingZ, r.FloorZ, r.CeilingPic, r.FloorPic, r.Extra = ceiling, floor, Plaster, Tiles, -1
	r.Hole(outline...)
	m.Rooms = append(m.Rooms, r)
	return r
}

// Hole adds another outline.
func (r *Room) Hole(outline ...Point) {
	var walls []mapv7.Wall
	for _, p := range outline {
		walls = append(walls, wallAt(p))
	}
	r.Outlines = append(r.Outlines, walls)
}

// Each calls f for every wall.
func (r *Room) Each(f func(w *mapv7.Wall)) {
	for _, o := range r.Outlines {
		for i := range o {
			f(&o[i])
		}
	}
}

// Number is the number that the room gets in the level.
func (r *Room) Number() int { return r.number }

// Object adds an object. Use the pointer before the next call.
func (m *Maker) Object(r *Room, x, y, z int32, picture int16) *mapv7.Sprite {
	m.Objects = append(m.Objects, mapv7.Sprite{X: x, Y: y, Z: z, Pic: picture, RepeatX: 64, RepeatY: 64,
		Sector: int16(r.number), Owner: -1, Extra: -1})
	return &m.Objects[len(m.Objects)-1]
}

// Effect adds an object that only the game sees and that makes a room do something.
func (m *Maker) Effect(r *Room, x, y, z int32, effect, group int16) *mapv7.Sprite {
	p := m.Object(r, x, y, z, 1)
	p.LoTag, p.HiTag = effect, group
	return p
}

// Rectangle is the outline of a rectangle.
func Rectangle(x0, y0, x1, y1 int32) []Point { return []Point{{x0, y0}, {x1, y0}, {x1, y1}, {x0, y1}} }

// Reversed is an outline the other way round, for a hole.
func Reversed(outline []Point) []Point {
	out := make([]Point, len(outline))
	for i, p := range outline {
		out[len(out)-1-i] = p
	}
	return out
}

// Map numbers everything and joins walls of two rooms, or of one, that lie on each other.
func (m *Maker) Map() *mapv7.Map {
	out := &mapv7.Map{Header: m.Start, Sprites: m.Objects}
	out.Version = 7
	type line struct{ a, b Point }
	open := map[line][]int{} // walls without another side
	owner := []int{}
	for i, r := range m.Rooms {
		s := r.Sector
		s.FirstWall = int16(len(out.Walls))
		for _, o := range r.Outlines {
			first := len(out.Walls)
			for k, w := range o {
				w.Next = int16(first + (k+1)%len(o))
				if n := o[(k+1)%len(o)]; w.RepeatX == 0 {
					w.RepeatX = uint8(min(max(math.Round(math.Hypot(float64(n.X-w.X), float64(n.Y-w.Y))/128), 1), 255))
				}
				out.Walls = append(out.Walls, w)
				owner = append(owner, i)
			}
		}
		s.Walls = int16(len(out.Walls)) - s.FirstWall
		out.Sectors = append(out.Sectors, s)
	}
	for i := range out.Walls {
		w := &out.Walls[i]
		n := &out.Walls[w.Next]
		a, b := Point{w.X, w.Y}, Point{n.X, n.Y}
		if others := open[line{b, a}]; len(others) > 0 {
			k := others[0]
			open[line{b, a}] = others[1:]
			w.OtherWall, w.OtherSector = int16(k), int16(owner[k])
			out.Walls[k].OtherWall, out.Walls[k].OtherSector = int16(i), int16(owner[i])
			continue
		}
		open[line{a, b}] = append(open[line{a, b}], i)
	}
	return out
}
