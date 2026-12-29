// SPDX-License-Identifier: GPL-2.0-or-later

package build

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"testing"

	"slipway/internal/cells"
	"slipway/internal/made"
)

// swing makes a door that turns by a quarter around a place, clockwise as seen on the map.
func swing(m *made.Maker, in *made.Room, x, y int32, outline []made.Point) *made.Room {
	r := slab(m, in, swingingDoor, outline)
	m.Effect(r, x, y, 0, effectHinge, 0).Angle = turn / 4
	return r
}

// platform makes a square that turns by a quarter around its middle. Its first corner lies at an angle
// of from, in turns.
func platform(m *made.Maker, in *made.Room, x, y int32, r, from float64) *made.Room {
	p := slab(m, in, turningPlatform, made.Regular(x, y, r, 4, from))
	m.Effect(p, x, y, 0, effectPivot, 7)
	m.Effect(p, x, y, 0, effectTurn, 7).Pal = 1
	return p
}

// slide makes a door that goes by far against an angle.
func slide(m *made.Maker, in *made.Room, angle, far int16, outline []made.Point) *made.Room {
	r := slab(m, in, slidingDoor, outline)
	m.Effect(r, outline[0].X, outline[0].Y, 0, effectSlide, 0).Angle = angle
	m.Object(r, outline[0].X, outline[0].Y, 0, speedObject).LoTag = far / 2
	return r
}

// distance is how far the first corner of the only mover goes, in steps of the level file.
func distance(t *testing.T, c *converted) float64 {
	t.Helper()
	if len(c.shape.moves) != 1 {
		t.Fatalf("%d movers, stuck %v", len(c.shape.moves), c.Stuck)
	}
	v := &c.shape.moves[0]
	w := &c.Walls[v.walls[0]]
	x, y := v.at(share{1, 1}, int64(w.X), int64(w.Y))
	return math.Hypot(float64(x-int64(w.X)), float64(y-int64(w.Y)))
}

// A door without a speed object moves as if it had one with 256: by 512.
func TestUsualSpeed(t *testing.T) {
	for _, speed := range []int16{0, 256, 700} {
		c := convertHall(t, func(m *made.Maker) {
			d := slab(m, hall(m), slidingDoor, made.Rectangle(2048, 2048, 3072, 2176))
			m.Effect(d, 2560, 2100, 0, effectSlide, 0).Angle = 0
			if speed > 0 {
				m.Object(d, 2560, 2100, 0, speedObject).LoTag = speed
			}
		})
		want := 512.
		if speed > 0 {
			want = 2 * float64(speed)
		}
		if got := distance(t, c); got != want {
			t.Errorf("speed %d: it moves by %f, not %f", speed, got, want)
		}
		if v := &c.shape.moves[0]; v.begin != 0 || v.end != 0 { // nothing is in its way
			t.Errorf("it starts %d/256 late and stops %d/256 early", v.begin, v.end)
		}
	}
}

// The ends of a train's way may have number 0.
func TestTrainEndWithoutNumber(t *testing.T) {
	c := convertHall(t, func(m *made.Maker) {
		d := slab(m, hall(m), straightTrain, made.Rectangle(1024, 2048, 2048, 2560))
		m.Effect(d, 1536, 2304, 0, effectStraight, 9)
		m.Object(d, 1536, 2304, 0, locator).HiTag = 9
		m.Object(d, 5120, 2304, 0, locator).HiTag = 0
	})
	if got := distance(t, c); got != 5120-1536 {
		t.Errorf("it moves by %f", got)
	}
}

// A train goes to the farther one of two places, whichever side that is on.
func TestTrainGoesToFartherEnd(t *testing.T) {
	for _, from := range []made.Point{{X: 1536, Y: 1536}, {X: 6400, Y: 6400}} {
		for _, to := range []made.Point{{X: 7936 - from.X, Y: from.Y}, {X: from.X, Y: 7936 - from.Y}} {
			c := convertHall(t, func(m *made.Maker) {
				d := slab(m, hall(m), straightTrain, made.Rectangle(from.X-512, from.Y-512, from.X+512, from.Y+512))
				m.Effect(d, from.X, from.Y, 0, effectStraight, 9)
				m.Object(d, from.X+64, from.Y+64, 0, locator).HiTag = 9
				m.Object(d, to.X, to.Y, 0, locator).HiTag = 9
			})
			if got := distance(t, c); got != 6400-1536 {
				t.Errorf("from %v to %v, it moves by %f", from, to, got)
			}
		}
	}
}

// What turns around the place 0, 0 of the map turns like anywhere else.
func TestTurnAroundOrigin(t *testing.T) {
	for _, by := range []int32{0, 64} {
		c := convertHall(t, func(m *made.Maker) {
			m.Origin = made.Point{X: by - 2048, Y: by - 2048}
			swing(m, hall(m), 2048, 2048, made.Rectangle(2048, 2048, 3328, 2176))
		})
		if distance(t, c); c.Moves["swinging door"] != 1 {
			t.Errorf("hinge at %d: works %v, stuck %v", by, c.Moves, c.Stuck)
		}
		c = convertHall(t, func(m *made.Maker) {
			m.Origin = made.Point{X: by - 2048, Y: by - 2048}
			platform(m, hall(m), 2048, 2048, 512, 1./8)
		})
		if distance(t, c); c.Moves["turning platform"] != 1 {
			t.Errorf("pivot at %d: works %v, stuck %v", by, c.Moves, c.Stuck)
		}
	}
}

// Doors with the same number go together. One that has no way to go takes no part in that, and leaves
// other doors alone.
func TestDoorWithoutWay(t *testing.T) {
	m := &made.Maker{}
	h := hall(m)
	var rooms []int
	for i, door := range []struct{ far, group int16 }{{0, 7}, {512, 0}, {0, 7}, {512, 7}, {512, 0}, {512, 7}} {
		y := 512 + 1024*int32(i)
		r := slide(m, h, 0, door.far, made.Rectangle(2048, y, 3072, y+128))
		m.Objects[len(m.Objects)-2].HiTag = door.group
		rooms = append(rooms, r.Number())
	}
	with := map[int]int{}
	all, _ := movers(m.Map())
	for _, v := range all {
		with[v.room] = v.with
	}
	if want := map[int]int{rooms[1]: rooms[1], rooms[3]: rooms[3], rooms[4]: rooms[4], rooms[5]: rooms[3]}; !maps.Equal(with, want) {
		t.Errorf("rooms move together with %v, not %v", with, want)
	}
}

// If one of two doors with the same number is stuck, the other one stays shut, too. A door between them in the
// file does not matter.
func TestDoorsWithOneNumberStopTogether(t *testing.T) {
	c := convertHall(t, func(m *made.Maker) {
		h := hall(m)
		for i := range int32(3) {
			y := 512 + 1024*i
			slide(m, h, 0, 512, made.Rectangle(2048, y, 3072, y+128))
			m.Objects[len(m.Objects)-2].HiTag = []int16{7, 0, 7}[i]
		}
		h.Hole(made.Reversed(made.Rectangle(1792, 2560, 1920, 2688))...) // a pillar on the way of the last one
	})
	if len(c.shape.moves) != 1 || c.shape.moves[0].room != 2 || len(c.shape.stuck) != 2 {
		t.Errorf("works %v, stuck %v", c.Moves, c.Stuck)
	}
}

// A door that cannot work does not stop another one in the same hall.
func TestStuckDoorStopsNoOther(t *testing.T) {
	c := convertHall(t, func(m *made.Maker) {
		h := hall(m)
		h.Hole(made.Reversed(made.Rectangle(1024, 1536, 1280, 1792))...) // a pillar on the way of the first one
		swing(m, h, 512, 1024, made.Rectangle(512, 1024, 1792, 1152))
		slide(m, h, 0, 512, made.Rectangle(4096, 4096, 5120, 4224))
	})
	if c.Moves["sliding door"] != 1 || c.Stuck["swinging door"] != 1 {
		t.Errorf("works %v, stuck %v", c.Moves, c.Stuck)
	}
}

// Of doors that work alone, but not together, only as many are stuck as have to. It is always the same ones,
// and others in the same hall are not among them.
func TestDoorsInEachOthersWay(t *testing.T) {
	crossing := func(m *made.Maker, h *made.Room, x, y int32) (rooms [2]int) {
		// one goes to the east, the other one to the south, through the same place
		rooms[0] = slide(m, h, turn/2, 2048, made.Rectangle(x, y+1472, x+1024, y+1600)).Number()
		rooms[1] = slide(m, h, 3*turn/4, 2048, made.Rectangle(x+1472, y, x+1600, y+1024)).Number()
		return rooms
	}
	m := &made.Maker{}
	h := hall(m)
	first := slide(m, h, 0, 512, made.Rectangle(5120, 512, 6144, 640)).Number()
	a := crossing(m, h, 256, 256)
	middle := slide(m, h, 0, 512, made.Rectangle(5120, 1024, 6144, 1152)).Number()
	last := slide(m, h, 0, 512, made.Rectangle(5120, 1536, 6144, 1664)).Number()
	b := crossing(m, m.Room(-16384, 0, made.Rectangle(10000, 0, 14096, 4096)...), 10256, 256)
	level := m.Map()
	for _, alone := range [][]int{{a[0]}, {a[1]}, {b[0]}, {b[1]}} { // each works without the others
		one := *level
		one.Sprites = nil
		for _, p := range level.Sprites {
			if int(p.Sector) == alone[0] {
				one.Sprites = append(one.Sprites, p)
			}
		}
		if s := split(&one); len(s.moves) != 1 || len(s.stuck) != 0 {
			t.Fatalf("room %d alone: %d movers, %d stuck", alone[0], len(s.moves), len(s.stuck))
		}
	}
	want := []int{first, a[0], middle, last, b[0]}
	for range 5 {
		s := split(level)
		var got []int
		for _, v := range s.moves {
			got = append(got, v.room)
		}
		if fmt.Sprint(got) != fmt.Sprint(want) || len(s.stuck) != 2 || len(s.lost) != 0 {
			t.Errorf("rooms %v move, not %v; %d are stuck, %d lost", got, want, len(s.stuck), len(s.lost))
		}
	}
}

// A door that would run into a wall at the very end of its way stops earlier, and works.
func TestDoorStopsBeforeWall(t *testing.T) {
	c := convertHall(t, func(m *made.Maker) {
		slide(m, hall(m), 0, 1024, made.Rectangle(1004, 2048, 2028, 2176)) // 20 too near for its way
	})
	if c.Moves["sliding door"] != 1 || len(c.Stuck) > 0 {
		t.Fatalf("works %v, stuck %v", c.Moves, c.Stuck)
	}
	if v := &c.shape.moves[0]; v.end != fine/16 {
		t.Errorf("it stops %d/256 early", v.end)
	}
}

// ringAt returns a piece as it is at step k of n on the way of the only mover.
func (c *converted) ringAt(ring []cells.Edge, k, n int64) []cells.Edge {
	g, v := c.shape.geometry, &c.shape.moves[0]
	place := map[cells.Corner]cells.Corner{}
	for _, i := range g.joined(v.walls) {
		w := &c.Walls[i]
		p := g.frame.point(v.at(share{v.begin*n + (fine-v.begin-v.end)*k, fine * n}, int64(w.X), int64(w.Y)))
		place[g.corner[i]] = cells.At(p.X, p.Y)
	}
	out := make([]cells.Edge, len(ring))
	for i, e := range ring {
		out[i] = e
		if p, ok := place[e.From]; ok {
			out[i].From = p
		}
		if p, ok := place[e.To]; ok {
			out[i].To = p
		}
	}
	return out
}

// What turns can be out of a wall at the five moments that pieces are cut for, and reach into it between
// two of them. Then it is stuck.
func TestTurnBetweenMoments(t *testing.T) {
	for _, x := range []struct {
		wall  int32 // how far away from the hinge
		after int   // the moment after which it is nearest to the wall
		works bool
	}{{1030, 1, true}, {1015, 0, false}, {1015, 1, false}, {1015, 2, false}, {1015, 3, false}} {
		c := convertHall(t, func(m *made.Maker) {
			// Its tip, 1,024 away from the hinge, gets as near as 1,004 to the wall at two moments, when it is
			// 11 degrees before and behind the nearest place.
			at := func(far, angle float64) made.Point { return made.Regular(4096, x.wall, far, 1, angle)[0] }
			from := 3./4 - float64(2*x.after+1)/32
			swing(m, hall(m), 4096, x.wall, []made.Point{at(0, 0), at(1024, from), at(128, from+1./4)})
		})
		if got := len(c.shape.moves) == 1; got != x.works {
			t.Errorf("a wall %d away from the hinge, nearest after moment %d: works %v, stuck %v", x.wall, x.after, c.Moves, c.Stuck)
		}
		if len(c.shape.moves) == 0 {
			continue
		}
		for _, ring := range c.shape.rings[0] {
			for k := range int64(17) {
				if !cells.Convex(c.ringAt(ring, k, 16)) {
					t.Errorf("a wall %d away from the hinge: a piece is not convex at step %d of 16", x.wall, k)
				}
			}
		}
	}
}

// What would leave the range of positions is stuck, also if it would be back at the next moment.
func TestMoverStaysInRange(t *testing.T) {
	const edge = 65520 // of the largest level, in steps
	for _, x := range []struct {
		name  string
		add   func(m *made.Maker)
		works bool
	}{
		{"a train on its way out", func(m *made.Maker) { lonelyTrain(m, edge, 2048) }, false},
		{"a train on its way in", func(m *made.Maker) { lonelyTrain(m, edge, -2048) }, true},
		{"a platform with a corner outside between two moments", func(m *made.Maker) { lonelyPlatform(m, 63200) }, false},
		{"a platform a little farther inside", func(m *made.Maker) { lonelyPlatform(m, 63100) }, true},
	} {
		c := convertHall(t, func(m *made.Maker) {
			m.Begin(m.Room(-16384, 0, made.Rectangle(-edge, -edge, -edge+4096, -edge+4096)...), -edge+2048, -edge+2048, 0)
			x.add(m)
		})
		if got := len(c.shape.moves) == 1; got != x.works || len(c.shape.moves)+len(c.shape.stuck) != 1 {
			t.Errorf("%s: works %v, stuck %v", x.name, c.Moves, c.Stuck)
		}
		for k := range cells.Poses {
			if err := c.moment(k).Check(); err != nil {
				t.Errorf("%s, moment %d: %v", x.name, k, err)
			}
		}
	}
}

// lonelyTrain is a room of its own that ends at x and goes by far along x.
func lonelyTrain(m *made.Maker, x, far int32) {
	r := m.Room(-16384, 0, made.Rectangle(x-4096, 0, x, 4096)...)
	r.LoTag = straightTrain
	m.Effect(r, x-2048, 2048, 0, effectStraight, 9)
	m.Object(r, x-2048, 2048, 0, locator).HiTag = 9
	m.Object(r, x-2048+far, 2048, 0, locator).HiTag = 9
}

// lonelyPlatform is a room of its own that turns around x, 0. At two moments, a corner of it is 11 degrees
// before and behind the place that is farthest to the east.
func lonelyPlatform(m *made.Maker, x int32) {
	r := m.Room(-16384, 0, made.Regular(x, 0, 2048, 4, 1./8+1./32)...)
	r.LoTag = turningPlatform
	m.Effect(r, x, 0, 0, effectPivot, 7)
	m.Effect(r, x, 0, 0, effectTurn, 7).Pal = 1
}

// What slides along a slanted wall is off its line by the rounding of places between two moments. That
// stops nothing, not even with a room behind that wall that has no area.
func TestTrainsAlongSlantedWall(t *testing.T) {
	for _, side := range []int32{1, -1} {
		c := convertHall(t, func(m *made.Maker) {
			at := func(points ...made.Point) []made.Point {
				if side < 0 { // the same upside down
					for i := range points {
						points[i].Y *= -1
					}
					slices.Reverse(points)
				}
				return points
			}
			a, middle, b := made.Point{}, made.Point{X: 4096, Y: 1024}, made.Point{X: 8192, Y: 2048}
			r := m.Room(-16384, 0, at(a, b, made.Point{X: 8192, Y: 8192}, made.Point{X: 0, Y: 8192})...)
			m.Begin(r, 7000, side*7000, 0)
			m.Room(-16384, 0, at(b, a, middle)...)
			m.Room(-16384, 0, at(b, middle, a, made.Point{X: 0, Y: -4096}, made.Point{X: 8192, Y: -4096})...)
			for _, train := range []struct {
				x, y, far int32
				number    int16
			}{{5120, 1280, 1024, 8}, {1024, 256, 1088, 9}} {
				d := slab(m, r, straightTrain, at(made.Point{X: train.x, Y: train.y}, made.Point{X: train.x + 256, Y: train.y + 768}, made.Point{X: train.x, Y: train.y + 768}))
				m.Effect(d, train.x+76, side*(train.y+544), 0, effectStraight, train.number)
				m.Object(d, train.x+76, side*(train.y+544), 0, locator).HiTag = train.number
				m.Object(d, train.x+76+train.far, side*(train.y+544+train.far/4), 0, locator).HiTag = train.number
			}
		})
		if c.Moves["train"] != 2 || len(c.Stuck) > 0 || len(c.shape.lost) > 0 || c.Empty != 1 {
			t.Errorf("side %d: works %v, stuck %v, lost %v, %d rooms without area", side, c.Moves, c.Stuck, c.shape.lost, c.Empty)
		}
	}
}

// If rooms still break with all movers that are left, attempt takes out one for each such room, and with it
// what opens together with it. It leaves a room alone from which one goes already.
func TestAttempt(t *testing.T) {
	m := &made.Maker{}
	m.Begin(hall(m), 7000, 7000, 0)
	number := int16(0)
	door := func(r *made.Room, x, y int32, angle int16) {
		d := slab(m, r, slidingDoor, made.Rectangle(x, y, x+256, y+256))
		m.Effect(d, x+128, y+128, 0, effectSlide, number).Angle = angle
	}
	// Two doors have one number. In each hall one of them meets another door half way: for each of the two
	// alone there is room.
	halls := []*made.Room{m.Room(-14336, 0, made.Rectangle(10240, 0, 18432, 8192)...), m.Room(-14336, 0, made.Rectangle(20480, 0, 28672, 8192)...)}
	number = 1
	door(halls[0], 12288, 4096, 1024)
	number = 2
	door(halls[0], 13312, 4096, 0)
	door(halls[1], 22528, 4096, 1024)
	number = 3
	door(halls[1], 23552, 4096, 0)
	all, _ := movers(m.Map())
	if len(all) != 4 || all[1].with != all[2].with {
		t.Fatalf("%d movers", len(all))
	}
	s, still := &shape{moves: slices.Clone(all)}, lay(m.Map())
	for tries := 0; !s.attempt(still.with(s.moves)); tries++ {
		if tries == 3 {
			t.Fatal("it does not end")
		}
	}
	if len(s.moves) != 2 || s.moves[0].room != all[0].room || s.moves[1].room != all[3].room || len(s.stuck) != 2 || len(s.lost) > 0 {
		t.Errorf("%d work, %d are stuck, lost %v", len(s.moves), len(s.stuck), s.lost)
	}
}

// A room that cannot be cut anyway stops no door that slides along its wall.
func TestDoorBesideLostRoom(t *testing.T) {
	for _, thin := range []bool{false, true} { // a room without area can lie in between
		m := &made.Maker{}
		r := m.Room(-16384, 0, made.Rectangle(0, 0, 8192, 8192)...)
		m.Begin(r, 7000, 7000, 0)
		a, middle, b := made.Point{X: 0, Y: 0}, made.Point{X: 4096, Y: 0}, made.Point{X: 8192, Y: 0}
		wall := []made.Point{b, a}
		if thin {
			m.Room(-16384, 0, b, a, middle)
			wall = []made.Point{b, middle, a}
		}
		// two of its walls cross
		m.Room(-16384, 0, append(wall, made.Point{X: 0, Y: -1000}, made.Point{X: 2000, Y: -3000}, made.Point{X: 2000, Y: -1000},
			made.Point{X: 0, Y: -3000}, made.Point{X: 0, Y: -5000}, made.Point{X: 8192, Y: -5000})...)
		slide(m, r, turn/2, 512, made.Rectangle(2048, 0, 3072, 128))
		c := convertMap(t, m.Map())
		if c.Moves["sliding door"] != 1 || c.Lost != 1 || c.Empty != len(wall)-2 {
			t.Errorf("a thin room in between %v: works %v, stuck %v, %d lost, %d without area", thin, c.Moves, c.Stuck, c.Lost, c.Empty)
		}
	}
	// a door in such a room has nowhere to go
	c := convertHall(t, func(m *made.Maker) {
		hall(m)
		r := m.Room(-16384, 0, []made.Point{{X: 0, Y: -1000}, {X: 0, Y: -5000}, {X: 8000, Y: -1000}, {X: 8000, Y: -5000}}...)
		slide(m, r, 0, 512, made.Rectangle(6000, -3000, 7000, -2900))
	})
	if c.Stuck["sliding door"] != 1 || c.Lost != 1 {
		t.Errorf("in a lost room: works %v, stuck %v, %d lost", c.Moves, c.Stuck, c.Lost)
	}
}
