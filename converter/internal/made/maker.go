// SPDX-License-Identifier: GPL-2.0-or-later

// Package made makes game files by rules, so that everything can be tested without the player's own
// files. Its levels, pictures and colours are original. The numbers of a few pictures and tags are
// those that the player's levels use, because the converter goes by them.
package made

import (
	"math"
	"slices"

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
	origin   Point
}

// Maker makes a level.
type Maker struct {
	Start   mapv7.Header
	Rooms   []*Room
	Objects []mapv7.Sprite
	Origin  Point // added to every place that is given
}

// wallAt is a wall with a picture that shows its texels as large as those of an object of repeat 64.
func wallAt(p Point) mapv7.Wall {
	return mapv7.Wall{X: p.X, Y: p.Y, OtherWall: -1, OtherSector: -1, Pic: Bricks, RepeatY: 8, Extra: -1}
}

// Room adds a room. Heights grow downwards, 256 are as long as 16 along x or y.
func (m *Maker) Room(ceiling, floor int32, outline ...Point) *Room {
	r := &Room{number: len(m.Rooms), origin: m.Origin}
	r.CeilingZ, r.FloorZ, r.CeilingPic, r.FloorPic, r.Extra = ceiling, floor, Plaster, Tiles, -1
	r.Hole(outline...)
	m.Rooms = append(m.Rooms, r)
	return r
}

// Hole adds another outline.
func (r *Room) Hole(outline ...Point) {
	var walls []mapv7.Wall
	for _, p := range outline {
		walls = append(walls, wallAt(Point{p.X + r.origin.X, p.Y + r.origin.Y}))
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
	m.Objects = append(m.Objects, mapv7.Sprite{X: x + m.Origin.X, Y: y + m.Origin.Y, Z: z, Pic: picture, RepeatX: 64, RepeatY: 64,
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

// Regular is a polygon of n equal sides around a place. Its first corner lies at an angle of from,
// in turns, and r away from the middle.
func Regular(x, y int32, r float64, n int, from float64) (out []Point) {
	// The last bits of a sine depend on the processor: some round once where others round twice. Without
	// them, a half is a half everywhere.
	const most = 1 << 32
	exact := func(v float64) float64 { return math.Round(v*most) / most }
	for i := range n {
		sin, cos := math.Sincos(2 * math.Pi * (from + float64(i)/float64(n)))
		out = append(out, Point{x + int32(math.Round(r*exact(cos))), y + int32(math.Round(r*exact(sin)))})
	}
	return out
}

// repeat is how often a picture is repeated along a wall if one of 64 texels is 512 steps wide: once for each
// 128 steps, to the nearest, but at least 1 and at most 255.
func repeat(dx, dy int64) uint8 {
	n := int64(1)
	for next := int64(128 + 64); n < 255 && next*next <= dx*dx+dy*dy; next += 128 {
		n++
	}
	return uint8(n)
}

// Begin says where the level starts: at a place in a room, 38 units above its floor.
func (m *Maker) Begin(r *Room, x, y int32, angle int16) {
	m.Start = mapv7.Header{X: x + m.Origin.X, Y: y + m.Origin.Y, Z: r.FloorZ - 38*256, Angle: angle, Sector: int16(r.number)}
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
					w.RepeatX = repeat(int64(n.X-w.X), int64(n.Y-w.Y))
				}
				out.Walls = append(out.Walls, w)
				owner = append(owner, i)
			}
		}
		s.Walls = int16(len(out.Walls)) - s.FirstWall
		out.Sectors = append(out.Sectors, s)
	}
	// Three walls lie on each other where a door is stored folded, so other rooms come first.
	for _, same := range []bool{false, true} {
		clear(open)
		for i := range out.Walls {
			w := &out.Walls[i]
			if w.OtherWall >= 0 {
				continue
			}
			n := &out.Walls[w.Next]
			a, b := Point{w.X, w.Y}, Point{n.X, n.Y}
			others := open[line{b, a}]
			if at := slices.IndexFunc(others, func(k int) bool { return (owner[k] == owner[i]) == same }); at >= 0 {
				k := others[at]
				open[line{b, a}] = slices.Delete(others, at, at+1)
				w.OtherWall, w.OtherSector = int16(k), int16(owner[k])
				out.Walls[k].OtherWall, out.Walls[k].OtherSector = int16(i), int16(owner[i])
				continue
			}
			open[line{a, b}] = append(open[line{a, b}], i)
		}
	}
	return out
}
