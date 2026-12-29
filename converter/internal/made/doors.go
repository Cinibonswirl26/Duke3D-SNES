// SPDX-License-Identifier: GPL-2.0-or-later

package made

import "slipway/internal/mapv7"

// Tags and angles as in converter/internal/build/movers.go and docs/input-formats.md.
const (
	east, south, west, north = 0, 512, 1024, 1536 // angles; y grows downwards
	speedObject              = 10
	locator                  = 6
)

// DoorMoves is how many things of each kind move walls in Doors, and DoorsStuck how many of each cannot,
// because nothing could keep the pieces of their rooms convex. DoorsEndless turn for ever.
var (
	DoorMoves = map[string]int{"sliding door": 5, "parting door": 4, "swinging door": 3, "stretching room": 2,
		"turning platform": 2, "train": 1}
	DoorsStuck   = map[string]int{"sliding door": 1, "swinging door": 1, "turning platform": 1, "train": 1}
	DoorsEndless = 2
)

// Doors has a hall for each way in which walls move, along a corridor.
func Doors() *mapv7.Map {
	m := &Maker{}
	m.halls(sliding, folded, twoHalves, parting, partingToo, swinging, swingingFolded, swingingThrough,
		swingingStuck, stretching, turning, turningStuck, endless, train, trainStuck, crossing, rising)
	return m.Map()
}

// halls puts halls along a corridor in which the level starts. Each one is 4,096 wide and leads to the
// corridor between 1,024 and 3,072 of its near wall. Its own 0, 0 is its far left corner on the map.
func (m *Maker) halls(list ...func(*Maker)) {
	const step = 4608
	far := int32(len(list)) * step
	corridor := []Point{{0, -1024}, {far, -1024}, {far, 0}}
	for i := far - step; i >= 0; i -= step {
		corridor = append(corridor, Point{i + 3072, 0}, Point{i + 1024, 0})
	}
	m.Begin(m.Room(-16384, 0, append(corridor, Point{0, 0})...), 512, -512, east)
	for i, hall := range list {
		m.Origin = Point{int32(i) * step, 0}
		hall(m)
	}
	m.Origin = Point{}
}

// front is a hall that ends at y. more are corners in its far wall, from the right to the left.
func (m *Maker) front(y int32, more ...int32) *Room {
	outline := []Point{{0, 0}, {1024, 0}, {3072, 0}, {4096, 0}, {4096, y}}
	for _, x := range more {
		outline = append(outline, Point{x, y})
	}
	return m.Room(-16384, 0, append(outline, Point{0, y})...)
}

// back is a room behind a hall. more are corners in its near wall, from the left to the right.
func (m *Maker) back(y int32, more ...int32) *Room {
	outline := []Point{{0, y}}
	for _, x := range more {
		outline = append(outline, Point{x, y})
	}
	return m.Room(-14336, 0, append(outline, Point{4096, y}, Point{4096, 4096}, Point{0, 4096})...)
}

// slab is a door: a room without height inside another one, which gets a hole for it.
func (m *Maker) slab(in *Room, tag int16, outline ...Point) *Room {
	in.Hole(Reversed(outline)...)
	r := m.Room(in.FloorZ, in.FloorZ, outline...)
	r.LoTag = tag
	r.Each(func(w *mapv7.Wall) { w.Pic, w.OverPic = Plaster, Plaster })
	return r
}

// slide makes a door move by far against an angle.
func (m *Maker) slide(door *Room, x, y int32, angle, group int16, far int16) {
	m.Effect(door, x, y, 0, 15, group).Angle = angle
	m.Object(door, x, y, 0, speedObject).LoTag = far / 2
}

// sliding is a door that stands open in a niche and closes to the left.
func sliding(m *Maker) {
	m.front(1920, 2048, 1024)
	frame := m.Room(-12288, 0, Point{1024, 1920}, Point{2048, 1920}, Point{3200, 1920}, Point{3200, 2176}, Point{2048, 2176}, Point{1024, 2176})
	door := m.slab(frame, 25, Rectangle(2112, 1984, 3136, 2112)...)
	door.FloorSlope, door.FloorStat = 512, mapv7.Sloped // what moves is made level
	m.slide(door, 2624, 2048, east, 0, 1024)
	m.back(2176, 1024, 2048)
}

// folded is the same door as wide as its niche: its end lies on the end of the niche, and then on the
// other side of the doorway. Its tag has the highest bit, which says something about the door only.
func folded(m *Maker) {
	m.front(1920, 2048, 1024)
	frame := m.Room(-12288, 0, Point{1024, 1920}, Point{2048, 1920}, Point{3072, 1920}, Point{3072, 1984}, Point{3072, 2112},
		Point{3072, 2176}, Point{2048, 2176}, Point{1024, 2176}, Point{1024, 2112}, Point{1024, 1984})
	door := m.slab(frame, 25-32768, Rectangle(2048, 1984, 3072, 2112)...)
	m.slide(door, 2560, 2048, east, 0, 1024)
	m.back(2176, 1024, 2048)
}

// twoHalves close a doorway together and share the line where they meet.
func twoHalves(m *Maker) {
	m.front(1920, 3072, 1024)
	frame := m.Room(-12288, 0, Point{0, 1920}, Point{1024, 1920}, Point{3072, 1920}, Point{4096, 1920}, Point{4096, 2176},
		Point{3072, 2176}, Point{1024, 2176}, Point{0, 2176})
	// one hole for both
	frame.Hole(Reversed([]Point{{1024, 1984}, {2048, 1984}, {3072, 1984}, {3072, 2112}, {2048, 2112}, {1024, 2112}})...)
	for i, angle := range []int16{east, west} {
		door := m.Room(0, 0, Rectangle(1024+1024*int32(i), 1984, 2048+1024*int32(i), 2112)...)
		door.LoTag = 25
		m.slide(door, 1536+1024*int32(i), 2048, angle, 40, 1024)
	}
	m.back(2176, 1024, 3072)
}

// parting is a door with two points that meet in the middle of its room.
func parting(m *Maker) {
	m.front(1024, 3072, 1024)
	m.points(9, 1024, 1024)
	m.back(3072, 1024, 3072)
}

func partingToo(m *Maker) {
	m.front(1024, 3072, 1024)
	m.points(26, 512, 512)
	m.back(3072, 1024, 3072)
}

// points makes the room of a parting door between a front and a back. Its halves come from the sides.
func (m *Maker) points(tag int16, thick, flat int32) {
	const x0, x1, y0, y1 = 1024, 3072, 1024, 3072
	const x, y = (x0 + x1) / 2, (y0 + y1) / 2
	in := int32(x1-x0)/2 - flat/4 // how far the shoulders of a half stand out of the frame
	r := m.Room(-12288, 0, Point{x0, y0}, Point{x1, y0},
		Point{x1, y - thick/2}, Point{x1 - in, y - thick/2}, Point{x, y}, Point{x1 - in, y + thick/2}, Point{x1, y + thick/2},
		Point{x1, y1}, Point{x0, y1},
		Point{x0, y + thick/2}, Point{x0 + in, y + thick/2}, Point{x, y}, Point{x0 + in, y - thick/2}, Point{x0, y - thick/2})
	r.LoTag = tag
}

// hinge makes a door swing around a place by a quarter turn, clockwise as seen on the map or not.
func (m *Maker) hinge(door *Room, x, y int32, clockwise bool) {
	p := m.Effect(door, x, y, 0, 11, 0)
	if p.Angle = south; !clockwise {
		p.Angle = north
	}
}

func swinging(m *Maker) {
	m.hinge(m.slab(m.front(4096), 23, Rectangle(512, 1024, 1792, 1152)...), 512, 1024, true)
}

// swingingFolded is a door that stands open against a wall, so that two walls of the hall lie on each other.
func swingingFolded(m *Maker) {
	hall := m.front(4096, 2560, 1024)
	m.hinge(m.slab(hall, 23, Rectangle(1024, 3968, 2560, 4096)...), 1024, 4096, false)
}

// swingingThrough is a door that fills its doorway, so the rooms on both sides change with it.
func swingingThrough(m *Maker) {
	m.front(1920, 2560, 1024)
	door := m.Room(0, 0, Rectangle(1024, 1920, 2560, 2048)...)
	door.LoTag = 23
	m.hinge(door, 1024, 1920, true)
	m.back(2048, 1024, 2560)
}

// swingingStuck is a door with a pillar on its way.
func swingingStuck(m *Maker) {
	hall := m.front(4096)
	hall.Hole(Reversed(Rectangle(1024, 1536, 1280, 1792))...)
	m.hinge(m.slab(hall, 23, Rectangle(512, 1024, 1792, 1152)...), 512, 1024, true)
}

// stretch moves the two corners of a room that are nearest to a place.
func (m *Maker) stretch(r *Room, x, y int32, angle, far int16) {
	r.LoTag = 27
	m.Effect(r, x, y, 0, 20, 0).Angle = angle
	m.Object(r, x, y, 0, speedObject).LoTag = far
}

// stretching has a drawer that opens into the hall, and a room that grows into the rock.
func stretching(m *Maker) {
	m.Room(-16384, 0, Point{0, 0}, Point{1024, 0}, Point{3072, 0}, Point{4096, 0}, Point{4096, 2048}, Point{3584, 2048}, Point{2560, 2048},
		Point{1536, 2048}, Point{1536, 1984}, Point{512, 1984}, Point{512, 2048}, Point{0, 2048})
	drawer := m.Room(-8192, -2048, Point{512, 1984}, Point{1536, 1984}, Point{1536, 2048}, Point{1536, 3072}, Point{512, 3072}, Point{512, 2048})
	m.stretch(drawer, 1024, 1984, north, 768)
	m.stretch(m.Room(-8192, 0, Rectangle(2560, 2048, 3584, 2304)...), 3072, 2304, south, 1024)
}

// spin makes a room turn around a pivot, by a quarter if its tag is 30.
func (m *Maker) spin(r *Room, tag int16, x, y int32, group int16, clockwise bool) {
	r.LoTag = tag
	m.Effect(r, x, y, 0, 1, group)
	if p := m.Effect(r, x, y, 0, 0, group); clockwise {
		p.Pal = 1
	}
}

// turning has a square platform that turns by a quarter each way, and one with eight corners.
func turning(m *Maker) {
	hall := m.front(4096)
	m.spin(m.slab(hall, 0, Regular(1024, 2048, 512, 4, 1./8)...), 30, 1024, 2048, 50, true)
	m.spin(m.slab(hall, 0, Regular(3072, 2048, 512, 4, 1./8)...), 30, 3072, 2048, 51, false)
}

// turningStuck is a platform that fills its pit. Its corners cannot get past the walls.
func turningStuck(m *Maker) {
	hall := m.front(4096)
	pit := m.slab(hall, 0, Rectangle(1024, 1024, 3072, 3072)...)
	pit.CeilingZ, pit.FloorZ = -12288, 1024
	m.spin(m.slab(pit, 0, Rectangle(1088, 1088, 3008, 3008)...), 30, 2048, 2048, 52, true)
}

// endless has two rooms that turn as long as the level runs.
func endless(m *Maker) {
	hall := m.front(4096)
	m.spin(m.slab(hall, 0, Regular(1024, 2048, 640, 3, 0)...), 0, 1024, 2048, 53, true)
	m.spin(m.slab(hall, 0, Regular(3072, 2048, 640, 5, 0)...), 5, 3072, 2048, 54, false)
}

// ride makes a train go from a place to the farther one of two others.
func (m *Maker) ride(r *Room, x, y, x1, y1 int32, group int16) {
	r.LoTag = 31
	m.Effect(r, x, y, 0, 30, group)
	m.Object(r, x+128, y, 0, locator).HiTag = group
	m.Object(r, x1, y1, 0, locator).HiTag = group
}

func train(m *Maker) {
	hall := m.front(4096)
	m.ride(m.slab(hall, 0, Rectangle(256, 2048, 1280, 2560)...), 768, 2304, 3328, 2304, 60)
}

// trainStuck is a train with a pillar on its way.
func trainStuck(m *Maker) {
	hall := m.front(4096)
	hall.Hole(Reversed(Rectangle(2048, 1920, 2304, 2176))...)
	m.ride(m.slab(hall, 0, Rectangle(256, 2048, 1280, 2560)...), 768, 2304, 3328, 2304, 61)
}

// crossing has two doors that work one at a time, but not together: their ways cross. So only the first moves.
func crossing(m *Maker) {
	hall := m.front(4096)
	m.slide(m.slab(hall, 25, Rectangle(512, 1984, 1536, 2112)...), 1024, 2048, west, 0, 2048)
	m.slide(m.slab(hall, 25, Rectangle(1984, 512, 2112, 1536)...), 2048, 1024, north, 0, 2048)
}

// rising has things that move no wall: a door that is shut, one that comes out of the floor, a lift.
func rising(m *Maker) {
	m.front(1920, 3584, 2560, 1536, 512)
	for i, tag := range []int16{20, 21} {
		x := 512 + 2048*int32(i)
		door := m.Room(0, 0, Rectangle(x, 1920, x+1024, 2048)...)
		if door.LoTag = tag; tag == 21 {
			door.CeilingZ, door.FloorZ = -12288, -12288
		}
	}
	behind := m.back(2048, 512, 1536, 2560, 3584)
	m.slab(behind, 18, Rectangle(1536, 2560, 2560, 3584)...).CeilingZ = -14336
}
