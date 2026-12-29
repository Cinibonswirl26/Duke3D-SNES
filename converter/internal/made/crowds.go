// SPDX-License-Identifier: GPL-2.0-or-later

package made

import (
	"math/rand/v2"

	"slipway/internal/mapv7"
)

// Sight is a view of Crowds that asks for more than one of the limits of a view allows, and keeps to
// all others.
type Sight struct {
	Over    Limit
	X, Y, Z int32 // of the eye, as in the level file
	Angle   int16
	Room    int
}

// Limit is one of the limits of a view in docs/formats.md.
type Limit string

const (
	ListLength   Limit = "bytes in the draw list"
	ThingCount   Limit = "things that are drawn later"
	ThingColumns Limit = "columns of things that are drawn later"
	PieceCount   Limit = "pieces entered"
)

// Crowds has a hall for each limit of a view.
func Crowds() *mapv7.Map {
	m, _ := crowds()
	return m.Map()
}

// Sights returns a view over each limit.
func Sights() []Sight {
	_, sights := crowds()
	return sights
}

func crowds() (*Maker, []Sight) {
	m := &Maker{}
	var sights []Sight
	from := func(over Limit, r *Room, x, y int32, angle int16) {
		sights = append(sights, Sight{over, x + m.Origin.X, y + m.Origin.Y, r.FloorZ - 38*256, angle, r.number})
	}
	m.halls(func(m *Maker) {
		from(ListLength, steps(m), 2048, 128, south)
	}, func(m *Maker) {
		from(ThingCount, lamps(m), 2048, 128, south)
	}, func(m *Maker) {
		from(ThingColumns, bars(m), 2048, 128, south)
	}, func(m *Maker) {
		from(PieceCount, squares(m), 288, 288, south)
	})
	return m, sights
}

// steps has three passages that lead away from the place of the viewer. Every step in them has an edge
// below and above, and each edge is at least a row of the picture high from there.
func steps(m *Maker) *Room {
	const count, long, begin = 50, 24, 128
	across := []int32{-90, -32, -28, 28, 32, 90} // edges of the passages, in 1/100 of the way
	at := func(k int, far int32) Point { return Point{2048 + across[k]*far/100, 128 + far} }
	var corners []int32
	for k := len(across) - 1; k >= 0; k-- {
		corners = append(corners, at(k, begin).X)
	}
	hall := m.front(128+begin, corners...)
	hall.CeilingZ = -76 * 256
	for k := 0; k < len(across); k += 2 {
		up := int32(0)
		for i := range int32(count) {
			far := begin + long*i
			up += far * 256 / 16 / 73 // in the wide shape, a row is 1/73 of the way
			r := m.Room(-76*256+up, -up, at(k, far), at(k+1, far), at(k+1, far+long), at(k, far+long))
			r.FloorShade, r.CeilingShade = int8(4*(i%3)), int8(4*(i%2))
		}
	}
	return hall
}

// lamps is a hall with many small objects.
func lamps(m *Maker) *Room {
	hall := m.front(4096)
	rnd := rand.New(rand.NewPCG(5, 1))
	for i := range int32(90) {
		p := m.Object(hall, 512+3072*(i%10)/9, 2048+224*(i/10), -256*rnd.Int32N(40), Lamp)
		p.RepeatX, p.RepeatY = 12, 12
	}
	return hall
}

// bars is a passage with one grating behind the other.
func bars(m *Maker) *Room {
	const count, long = 9, 96
	hall := m.front(256)
	last := &hall.Outlines[0][4]
	for i := range int32(count) {
		r := m.Room(-16384, 0, Rectangle(0, 256+long*i, 4096, 256+long*i+long)...)
		for _, w := range []*mapv7.Wall{last, &r.Outlines[0][0]} {
			w.Stat, w.OverPic = mapv7.WallSeeThrough, Grating
		}
		last = &r.Outlines[0][2]
	}
	return hall
}

// squares is a floor of equal rooms, all open to each other: nothing has to be drawn between them. From
// the first one, half of the picture shows the wall next to it.
func squares(m *Maker) *Room {
	const count, size = 20, 192
	var corners []int32
	for i := range int32(count + 1) {
		corners = append(corners, 256+size*(count-i))
	}
	m.front(256, corners[1:count]...)
	first := len(m.Rooms)
	for i := range int32(count * count) {
		x, y := corners[count-i%count], corners[count-i/count]
		m.Room(-16384, 0, Rectangle(x, y, x+size, y+size)...)
	}
	return m.Rooms[first]
}
