// SPDX-License-Identifier: GPL-2.0-or-later

package views

import (
	"fmt"
	"math"
	"math/rand/v2"
	"reflect"
	"slices"
	"testing"

	"slipway/internal/art"
	"slipway/internal/build"
	"slipway/internal/cells"
	"slipway/internal/level"
	"slipway/internal/made"
	"slipway/internal/pictures"
	"slipway/internal/spec"
)

// piece makes a piece from its corners. next says where its sides lead to.
func piece(room int, corners [][2]int64, next ...int) level.Piece {
	p := level.Piece{Room: room}
	for i, c := range corners {
		s := level.Side{At: cells.Point{X: c[0], Y: c[1]}, Corner: level.None, Next: level.None}
		if i < len(next) {
			s.Next = next[i]
		}
		p.Sides = append(p.Sides, s)
	}
	return p
}

func square(room int, x, y, size int64, next ...int) level.Piece {
	return piece(room, [][2]int64{{x, y}, {x, y + size}, {x + size, y + size}, {x + size, y}}, next...)
}

func copyOf(l *level.Level) *level.Level {
	out := *l
	out.Rooms = append([]level.Room(nil), l.Rooms...)
	return &out
}

// A row of rooms, each next to the one before and the one after it.
func row(rooms ...level.Room) *level.Level {
	l := &level.Level{Rooms: rooms}
	for i := range rooms {
		before, after := i-1, i+1 // -1 is none
		if after == len(rooms) {
			after = level.None
		}
		l.Pieces = append(l.Pieces, square(i, int64(100*i), 0, 100, before, level.None, after))
	}
	return l
}

func TestOpened(t *testing.T) {
	slope := &level.Slope{East: 5}
	open := func(floor, ceiling int) level.Room {
		return level.Room{Floor: floor, Ceiling: ceiling, FloorSlope: slope, Light: 3}
	}
	for name, c := range map[string]struct {
		rooms []level.Room
		want  []int // the ceilings
	}{
		"nothing is shut":                       {[]level.Room{open(0, 100), open(50, 200)}, []int{100, 200}},
		"a door between two rooms":              {[]level.Room{open(0, 300), open(0, 0), open(0, 200)}, []int{300, 200, 200}},
		"the lower one comes first":             {[]level.Room{open(0, 200), open(0, 0), open(0, 300)}, []int{200, 200, 300}},
		"a ceiling below the floor":             {[]level.Room{open(0, 300), open(10, -20)}, []int{300, 300}},
		"the other room is lower":               {[]level.Room{open(-500, -100), open(10, 10)}, []int{-100, 10}},
		"the other one is as high as the floor": {[]level.Room{open(-500, 10), open(10, -20)}, []int{10, -20}},
		"below 0":                               {[]level.Room{open(-900, -300), open(-900, -900), open(-900, -400)}, []int{-300, -400, -400}},
		"a ceiling at 0":                        {[]level.Room{open(-900, 0), open(-900, -900), open(-900, 700)}, []int{0, 0, 700}},
		"the only other one is shut, too":       {[]level.Room{open(-900, -900), open(-800, -800)}, []int{-900, -800}},
		"two doors in a row":                    {[]level.Room{open(0, 300), open(0, 0), open(0, 0), open(0, 200)}, []int{300, 300, 200, 200}},
		"a door behind which nothing opens":     {[]level.Room{open(-900, 300), open(-900, -900), open(-900, -900)}, []int{300, 300, -900}},
	} {
		l := row(c.rooms...)
		before := copyOf(l)
		got := Opened(l)
		if !reflect.DeepEqual(l, before) {
			t.Errorf("%s: the level itself has changed", name)
		}
		want := copyOf(l)
		for i, h := range c.want {
			want.Rooms[i].Ceiling = h
		}
		for i := range want.Rooms {
			if got.Rooms[i] != want.Rooms[i] {
				t.Errorf("%s: room %d is %+v, not %+v", name, i, got.Rooms[i], want.Rooms[i])
			}
		}
		if got.Rooms = want.Rooms; !reflect.DeepEqual(got, want) {
			t.Errorf("%s: something else has changed", name)
		}
	}
	// pieces of the same room are no way out
	l := row(open(0, 300), open(0, 0))
	l.Pieces = append(l.Pieces, square(1, 100, 100, 100, 1))
	l.Pieces[1].Sides[1].Next = 2
	if got := Opened(l); got.Rooms[1].Ceiling != 300 {
		t.Errorf("a door of two pieces opens to %d", got.Rooms[1].Ceiling)
	}
}

// Heights in 1/8 unit: of the eyes, of the head above them, and of the lowest room that one gets into.
const eye, head, least = 304, 32, 128

// halls is a level with pieces of many shapes. The last two rooms are too low to stand in, though the
// ceiling of the first of them rises. The one before them has a ceiling that slopes down to its floor.
func halls() *level.Level {
	l := &level.Level{
		Rooms: []level.Room{{Floor: 0, Ceiling: 1000}, {Floor: -300, Ceiling: -300 + least, FloorSlope: &level.Slope{}},
			{Floor: 100, Ceiling: 500, FloorSlope: &level.Slope{East: 1024, X: 4000}, CeilingSlope: &level.Slope{North: -512, X: 4000}},
			{Floor: 0, Ceiling: 800, CeilingSlope: &level.Slope{East: -4096, X: -3000}}, {Floor: 0, Ceiling: least - 1, CeilingSlope: &level.Slope{East: 4096, X: -900}}, {Floor: 50, Ceiling: 50}},
		Pieces: []level.Piece{
			square(4, -900, 5000, 900),
			square(0, 0, 0, 800),
			piece(0, [][2]int64{{800, 0}, {800, 400}, {1600, 0}}), // half of 800 x 400
			piece(1, [][2]int64{{0, 2000}, {0, 2400}, {400, 2800}, {800, 2800}, {1200, 2400}, {1200, 2000}, {600, 2000}}), // corners on a line, too
			square(2, 4000, 0, 640),
			square(3, -3000, 0, 1000),
			square(5, 9000, 0, 1000),
			square(0, 7, -5000, 1), // hardly any space
			square(0, 0, -8000, 400),
		},
	}
	return l
}

func view() *spec.View { return &spec.View{W: 128, H: 112} }

func TestPlacesAreInside(t *testing.T) {
	l := halls()
	p := NewPlaces(l, 1)
	seen := make([]int, len(l.Pieces))
	angles := [8]int{}
	deep := 0 // where the ceiling leaves no space for a whole body
	for range 60_000 {
		c := p.Next(view())
		seen[c.Piece]++
		angles[c.Angle>>13]++
		piece := &l.Pieces[c.Piece]
		for i, s := range piece.Sides {
			n := piece.Sides[(i+1)%len(piece.Sides)].At
			a, b := cells.Point{X: s.At.X * 256, Y: s.At.Y * 256}, cells.Point{X: n.X * 256, Y: n.Y * 256}
			if cells.Turn(a, b, cells.Point{X: c.X, Y: c.Y}) <= 0 {
				t.Fatalf("%+v is not inside of its piece", c)
			}
		}
		// the exact planes, in 1/256 of 1/8 unit; the eye is at least that much away from them
		r := &l.Rooms[piece.Room]
		plane := func(stored int, s *level.Slope) float64 {
			if s == nil {
				s = &level.Slope{}
			}
			return 256*float64(stored) + (float64(c.X-int64(s.X)*256)*float64(s.East)+float64(c.Y-int64(s.Y)*256)*float64(s.North))/4096
		}
		floor, ceiling := plane(r.Floor, r.FloorSlope), plane(r.Ceiling, r.CeilingSlope)
		const step = 3 * 256 // the place is rounded to 1/8 unit first
		under, above := float64(c.Z)-floor, ceiling-float64(c.Z)
		if under < (least-head)*256-step || under > eye*256+step || above < head*256-step {
			t.Fatalf("%+v: the eye is %f above the floor and %f below the ceiling", c, under/256, above/256)
		}
		if under < eye*256-step { // only because the ceiling is there
			deep++
			if above > head*256+step {
				t.Fatalf("%+v: the eye is only %f above the floor, though the ceiling is %f above it", c, under/256, above/256)
			}
		}
		if c.Horizon != 112/2+1 {
			t.Fatalf("the horizon is in row %d", c.Horizon)
		}
	}
	if deep == 0 || seen[3] == 0 {
		t.Error("no place has a low ceiling")
	}
	if seen[0] != 0 || seen[6] != 0 {
		t.Error("someone stands in a room that is too low")
	}
	for i, n := range angles {
		if math.Abs(float64(n)-7500) > 5*math.Sqrt(7500) {
			t.Errorf("%d of 60,000 look into eighth %d", n, i)
		}
	}
}

// In pieces of a few units, rounding often leads to a side or out of the piece.
func TestPlacesInTinyPieces(t *testing.T) {
	l := &level.Level{Rooms: []level.Room{{Ceiling: 1000}}, Pieces: []level.Piece{square(0, 0, 0, 1), square(0, 5, 5, 2),
		piece(0, [][2]int64{{-9, 0}, {-8, 1}, {-7, 0}}), piece(0, [][2]int64{{9, 9}, {10, 12}, {11, 13}})}}
	p := NewPlaces(l, 1)
	seen := make([]int, len(l.Pieces))
	for range 100_000 {
		c := p.Next(view())
		seen[c.Piece]++
		sides := l.Pieces[c.Piece].Sides
		for i, s := range sides {
			n := sides[(i+1)%len(sides)].At
			if (n.X-s.At.X)*(c.Y-s.At.Y*256)-(n.Y-s.At.Y)*(c.X-s.At.X*256) >= 0 {
				t.Fatalf("%+v is not inside of its piece", c)
			}
		}
	}
	if slices.Contains(seen, 0) {
		t.Errorf("the pieces are seen %d times", seen)
	}
}

// Each place is as likely as any other one: the pieces in proportion to their areas, and within a
// piece all of its quarters, thirds and so on.
func TestPlacesAreEven(t *testing.T) {
	l := halls()
	p := NewPlaces(l, 7)
	const n = 200_000
	// In piece 5 the ceiling is 800 high in the west and sinks by 1 for each step to the east, so one
	// can stand up to 800 - 128 = 672. That share of its 1,000 x 1,000 counts.
	areas := map[int]float64{1: 640_000, 2: 160_000, 3: 1200*400 + 800*400, 4: 640 * 640, 5: 673 * 1000, 7: 1, 8: 160_000}
	all := 0.0
	for _, a := range areas {
		all += a
	}
	expect := func(what string, got int, share float64) {
		if want, sigma := n*share, math.Sqrt(n*share*(1-share)); math.Abs(float64(got)-want) > 5*sigma+1 {
			t.Errorf("%s: %d places, not %.0f +- %.0f", what, got, want, sigma)
		}
	}
	seen := map[int]int{}
	grid := [4][4]int{} // of piece 1
	seven := map[[2]int]int{}
	middle := 0
	for range n {
		c := p.Next(view())
		seen[c.Piece]++
		x, y := int(c.X>>8), int(c.Y>>8)
		switch c.Piece {
		case 1:
			grid[x/200][y/200]++
		case 2: // the half next to its first side has 3/4 of its area
			if x < 1200 {
				middle++
			}
		case 3:
			seven[[2]int{x / 200, y/200 - 10}]++
		}
	}
	for i := range l.Pieces {
		expect([]string{"too low", "square", "triangle", "seven corners", "slopes", "ceiling comes down", "shut", "tiny", "last"}[i], seen[i], areas[i]/all)
	}
	for i := range grid {
		for _, got := range grid[i] {
			expect("a part of the square", got, 40_000/all)
		}
	}
	expect("the wide half of the triangle", middle, 120_000/all)
	for y, inside := range [][2]int{{0, 6}, {0, 6}, {1, 5}, {2, 4}} { // the squares that no side cuts
		for x := inside[0]; x < inside[1]; x++ {
			expect(fmt.Sprintf("square %d, %d of the piece with seven corners", x, y), seven[[2]int{x, y}], 40_000/all)
		}
	}
}

// Next looks for a place until it finds one, so Standing must not promise one that is not there.
// Heights are those at whole units, so in a piece of a few units one can try them all.
func TestStanding(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 1))
	slope := func() *level.Slope {
		most := []int{0, 100, 4096, 32767}[r.IntN(4)]
		if most == 0 {
			return nil
		}
		return &level.Slope{East: r.IntN(2*most+1) - most, North: r.IntN(2*most+1) - most, X: r.IntN(9) - 4, Y: r.IntN(9) - 4}
	}
	var count [2]int
	for i := range 20000 {
		w, h := 1+r.Int64N(6), 1+r.Int64N(6)
		p := piece(0, [][2]int64{{0, 0}, {0, h}, {w, h}, {w, 0}})
		if r.IntN(2) == 0 {
			p = piece(0, [][2]int64{{0, 0}, {r.Int64N(w), h}, {w, 0}})
		}
		floor := r.IntN(1000) - 500
		room := level.Room{Floor: floor, Ceiling: floor + least + r.IntN(12) - 6, CeilingSlope: slope(), FloorSlope: slope()}
		high := room.Ceiling - room.Floor
		most := 0 // the most space above a place
		for x := range w {
			for y := range h {
				for k := range 256 * 256 / 16 / 16 { // places 1/16 unit apart
					if inside(&p, x<<8+int64(k%16*16+8), y<<8+int64(k/16*16+8)) {
						most = max(most, room.CeilingAt(int(x), int(y))-room.FloorAt(int(x), int(y)))
						break
					}
				}
			}
		}
		got := Standing(&level.Level{Rooms: []level.Room{room}, Pieces: []level.Piece{p}})
		if room.CeilingSlope == nil && room.FloorSlope == nil && got != (high >= least) {
			t.Fatalf("in a room %d units high, there is a place: %v", high, got)
		}
		if got && (most < least || high < least) { // Places leaves out rooms that are too low where they are measured
			t.Fatalf("level %d: there is said to be a place, but Next would look for ever: the room is %d units high, its ceiling has the slope %+v and its floor %+v, and with %d corners up to %d, %d there are at most %d units",
				i, high, room.CeilingSlope, room.FloorSlope, len(p.Sides), w, h, most)
		}
		// one unit further, two slopes of 8 units per unit each way differ by 32
		if !got && most >= least+40 && high >= least {
			t.Fatalf("level %d: there is a place with %d units: the room is %d units high, its ceiling has the slope %+v and its floor %+v, and there are %d corners up to %d, %d",
				i, most, high, room.CeilingSlope, room.FloorSlope, len(p.Sides), w, h)
		}
		if got {
			count[1]++
		} else {
			count[0]++
		}
	}
	if min(count[0], count[1]) < 1000 {
		t.Errorf("%d levels without a place and %d with one test nothing", count[0], count[1])
	}
}

func TestSameSeed(t *testing.T) {
	l := halls()
	a, b, c := NewPlaces(l, 3), NewPlaces(l, 3), NewPlaces(l, 4)
	differ := 0
	for range 100 {
		x, y, z := a.Next(view()), b.Next(view()), c.Next(view())
		if x != y {
			t.Fatal("the same seed gives another place")
		}
		if x != z {
			differ++
		}
	}
	if differ < 90 {
		t.Error("another seed gives the same places")
	}
}

// The table of pictures is read as the engine will read it.
func TestImages(t *testing.T) {
	tiles := map[int]*art.Tile{}
	for i := range 3 {
		tiles[i] = &art.Tile{W: 1, H: 1, Pixels: []byte{1}}
	}
	s := pictures.NewStore(tiles, made.Colours(), nil)
	s.Wall(pictures.Key{Picture: 0, W: 1, H: 1}, 1)
	for i, size := range [][2]int{{32, 20}, {32, 32}, {30, 10}} {
		s.Number(i, 0, size[0], size[1])
	}
	s.Arrange(0)
	want := []spec.Image{
		{Bank: build.FirstTexture, Slot: 9, Column: 32, Row: 0, Columns: 32, Rows: 20},
		{Bank: build.FirstTexture, Slot: 9, Column: 0, Row: 0, Columns: 32, Rows: 32},
		{Bank: build.FirstTexture, Slot: 9, Column: 0, Row: 32, Columns: 30, Rows: 10},
	}
	if got := Images(&build.Episode{Store: s}); !reflect.DeepEqual(got, want) {
		t.Errorf("the pictures are %+v\nnot %+v", got, want)
	}
	if got := Numbers(spec.Image{Bank: 1, Slot: 2, Column: 3, Row: 4, Columns: 5, Rows: 6}); !reflect.DeepEqual(got, []int{1, 2, 3, 4, 5, 6}) {
		t.Errorf("the fields are %v", got)
	}
}
