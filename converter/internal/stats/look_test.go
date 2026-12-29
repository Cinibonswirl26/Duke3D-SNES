// SPDX-License-Identifier: GPL-2.0-or-later

package stats

import (
	"bufio"
	"fmt"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"

	"slipway/internal/build"
	"slipway/internal/cells"
	"slipway/internal/level"
	"slipway/internal/made"
	"slipway/internal/mapv7"
	"slipway/internal/spec"
	"slipway/internal/views"
)

func convert(t *testing.T, levels ...*mapv7.Map) *build.Episode {
	t.Helper()
	names := []string{"E1L1.MAP", "E1L2.MAP", "E1L3.MAP", "E1L4.MAP"}[:len(levels)]
	e, err := build.Convert(made.GRP(levels...), names)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

// hall is a level that is one hall, 1,024 units long and 1,536 wide, seen from its west end. The
// strips across it, if there are any, begin 64 units from there.
func hall(strips int, wide int32, each func(n int, r *made.Room), objects func(m *made.Maker, r *made.Room)) *mapv7.Map {
	m := &made.Maker{}
	const north, south = -12288, 12288
	x := int32(16384)
	if strips > 0 {
		x = 1024
	}
	first := m.Room(-32768, 0, made.Rectangle(0, north, x, south)...)
	for n := range strips {
		r := m.Room(-32768, 0, made.Rectangle(x, north, x+wide, south)...)
		each(n, r)
		x += wide
	}
	if objects != nil {
		objects(m, first)
	}
	m.Start = mapv7.Header{X: 256, Z: -38 * 256}
	return m.Map()
}

func plain(int, *made.Room) {}

// crates puts some of them in line across a hall.
func crates(count int, size uint8, x, apart int32) func(*made.Maker, *made.Room) {
	return func(m *made.Maker, r *made.Room) {
		for i := range count {
			c := m.Object(r, x, int32(i-count/2)*apart, 0, made.Crate)
			c.RepeatX, c.RepeatY = size, size
		}
	}
}

// TestLimits looks at levels that go over one limit of a view each.
func TestLimits(t *testing.T) {
	steps := func(n int, r *made.Room) {
		r.FloorZ += int32(n%2) * 512
		r.CeilingZ += int32(n%2) * 512
	}
	for _, c := range []struct {
		name string
		m    *mapv7.Map
		over [limits]bool
	}{
		{"nothing", hall(0, 0, nil, crates(48, 32, 12000, 256)), [limits]bool{}},
		{"pieces", hall(300, 16, plain, nil), [limits]bool{Pieces: true}},
		{"list", hall(240, 32, steps, nil), [limits]bool{List: true}},
		{"things", hall(0, 0, nil, crates(60, 32, 12000, 256)), [limits]bool{Things: true}},
		{"columns", hall(0, 0, nil, crates(12, 255, 1024, 16)), [limits]bool{Columns: true}},
		{"things and pieces", hall(300, 16, plain, crates(60, 8, 900, 16)), [limits]bool{Pieces: true, Things: true}},
	} {
		e := convert(t, c.m)
		for _, shape := range Shapes {
			view, err := spec.WalkView(shape)
			if err != nil {
				t.Fatal(err)
			}
			l := e.Levels[0]
			w, picture := newWalker(view, l, views.Images(e))
			w.Walk(picture, spec.Camera{X: int64(l.Start.X) << 8, Y: int64(l.Start.Y) << 8, Z: int64(l.Start.Z) << 8,
				Horizon: view.H/2 + 1, Piece: l.Start.Piece})
			got := cost(w)
			if got.Over != c.over {
				t.Errorf("%s, %s: %+v", c.name, shape, got)
			}
			for k, over := range got.Over {
				// The last thing or command that does not fit leaves less than this unused.
				if near := got.Used[k] > Limits[k]-[limits]int{1, 128, 1, view.W}[k]; over && !near || got.Used[k] > Limits[k] {
					t.Errorf("%s, %s: %s over is %v with %d of %d", c.name, shape, limitNames[k], over, got.Used[k], Limits[k])
				}
			}
			if left := got.Over[Things] || got.Over[Columns]; left != (got.LeftOut > 0) {
				t.Errorf("%s, %s: %d things are left out", c.name, shape, got.LeftOut)
			}
		}
	}
}

// TestLook compares with a count that is made one view after the other.
func TestLook(t *testing.T) {
	const count = 150
	pillar := func(_ *made.Maker, r *made.Room) { // so that rooms and pieces have different numbers
		r.Hole(made.Reversed(made.Rectangle(256, 8000, 512, 8256))...)
	}
	e := convert(t, made.Small(), hall(300, 16, plain, pillar), hall(0, 0, nil, crates(60, 32, 12000, 256)),
		hall(2, 256, func(n int, r *made.Room) { // the first strip is a shut door
			if n == 0 {
				r.CeilingZ, r.FloorShade = 0, 16 // where the same floor goes on, the walk does, too
			}
		}, nil))
	images := views.Images(e)
	var groups []*Group
	Look(e, count, func(g *Group) { groups = append(groups, g) })
	if len(groups) != 16 {
		t.Fatalf("%d groups", len(groups))
	}
	for i, g := range groups {
		want := Group{Level: i / 4, Shape: Shapes[i/2%2], Open: i%2 == 1}
		if g.Level != want.Level || g.Shape != want.Shape || g.Open != want.Open || g.Count != count {
			t.Errorf("group %d is %d %s %v with %d views", i, g.Level, g.Shape, g.Open, g.Count)
		}
		l := e.Levels[g.Level]
		if g.Open {
			l = views.Opened(l)
		}
		view, err := spec.WalkView(g.Shape)
		if err != nil {
			t.Fatal(err)
		}
		places := views.NewPlaces(l, seed)
		var pieces, list, things, columns []int
		var full []spec.Camera
		for range count {
			cam := places.Next(view)
			w := &spec.Walker{View: view, Level: l, Images: images}
			w.Walk(spec.NewPicture(view, func(int) []byte { return make([]byte, 0x8000) }), cam)
			pieces, list = append(pieces, w.Entered), append(list, w.Size)
			things, columns = append(things, w.Later), append(columns, w.Columns)
			if w.Full || w.LeftOut > 0 {
				full = append(full, cam)
			}
		}
		for k, all := range [][]int{pieces, list, things, columns} {
			slices.Sort(all)
			if g.Most[k] != all[count-1] || g.Usual[k] != all[142] { // 95% of 150 are 142.5
				t.Errorf("group %d, %s: %d and %d, not %d and %d", i, limitNames[k], g.Usual[k], g.Most[k], all[142], all[count-1])
			}
		}
		var at []spec.Camera
		for _, p := range g.Places {
			at = append(at, p.Camera)
			if p.Room != l.Pieces[p.Piece].Room {
				t.Errorf("group %d: piece %d is not in room %d", i, p.Piece, p.Room)
			}
		}
		if !reflect.DeepEqual(at, full) || g.Any != len(full) {
			t.Errorf("group %d: %d views are over a limit, not %d", i, g.Any, len(full))
		}
		var over [limits]int
		switch g.Level {
		case 1:
			over[Pieces] = len(full)
		case 2:
			over[Things] = len(full)
		}
		if g.Level == 3 && g.Most[Pieces] != []int{1, 3}[i%2] {
			t.Errorf("group %d: %d pieces are entered", i, g.Most[Pieces])
		}
		if g.Over != over || (g.Level == 1 || g.Level == 2) && len(full) < 2 {
			t.Errorf("group %d: %d views over the limits, not %d", i, g.Over, over)
		}
	}
}

// TestCores: the text must not depend on how many processors there are.
func TestCores(t *testing.T) {
	e := convert(t, made.Small(), hall(300, 16, plain, nil))
	text := func(cores int) string {
		defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(cores))
		var out strings.Builder
		buffer := bufio.NewWriter(&out)
		PrintViews(buffer, e, 100)
		buffer.Flush()
		return out.String()
	}
	one := text(1)
	for range 3 {
		if text(8) != one {
			t.Fatal("with 8 processors, the numbers are others than with one")
		}
	}
	if !strings.Contains(one, "  pieces\n") {
		t.Error("no place is named")
	}
}

const low = 16 * 8 // views.Places leaves out rooms that are lower

// TestNoPlace: in a level that is too low to stand in, there is nothing to look at.
func TestNoPlace(t *testing.T) {
	m := made.Small()
	for i := range m.Sectors {
		m.Sectors[i].CeilingZ = m.Sectors[i].FloorZ - 10*256
	}
	m.Z = m.Sectors[m.Sector].FloorZ - 5*256
	Look(convert(t, m), 10, func(g *Group) {
		if g.Count != 0 || g.Any != 0 {
			t.Errorf("%+v", g)
		}
	})
}

func TestStanding(t *testing.T) {
	view, err := spec.WalkView("tall")
	if err != nil {
		t.Fatal(err)
	}
	up := func(x int) *level.Slope { return &level.Slope{East: 4096, X: x} } // 45 degrees, as high as the room at x
	for _, c := range []struct {
		name    string
		ceiling int
		slope   *level.Slope
		want    bool
	}{
		{"just high enough", low, nil, true},
		{"too low", low - 1, nil, false},
		{"high enough in one half", low, up(400), true},
		{"high enough nowhere", low, up(850), false},
		{"high enough, but not counted", low - 1, up(400), false},
	} {
		square := []cells.Point{{X: 0, Y: 800}, {X: 800, Y: 800}, {X: 800, Y: 0}, {X: 0, Y: 0}}
		p := level.Piece{}
		for _, at := range square {
			p.Sides = append(p.Sides, level.Side{At: at, Corner: level.None, Next: level.None})
		}
		l := &level.Level{Rooms: []level.Room{{Ceiling: c.ceiling, CeilingSlope: c.slope}}, Pieces: []level.Piece{p}}
		if got := views.Standing(l); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		} else if got {
			views.NewPlaces(l, seed).Next(view) // must come back
		}
	}
}

// TestPrintViews compares the text with the numbers.
func TestPrintViews(t *testing.T) {
	const count = 60
	pillar := func(_ *made.Maker, r *made.Room) {
		r.Hole(made.Reversed(made.Rectangle(256, 8000, 512, 8256))...)
	}
	// The second level goes over the limit of pieces, the third over that of things, or both.
	e := convert(t, made.Small(), hall(300, 16, plain, pillar), hall(300, 16, plain, crates(60, 32, 900, 256)))
	var out strings.Builder
	buffer := bufio.NewWriter(&out)
	PrintViews(buffer, e, count)
	buffer.Flush()
	for _, line := range []string{
		"                 pieces      list  things columns   % of views over a limit",
		"                95% max  95%  max 95% max 95% max pieces list things col.  any",
		fmt.Sprintf("limit%18d%10d%8d%8d", spec.MaxEntered, spec.ListBytes, spec.MaxLater, spec.LaterWidth),
	} {
		if !strings.Contains(out.String(), "\n"+line+"\n") {
			t.Errorf("%q is missing in\n%s", line, out.String())
		}
	}
	var lines, places []string
	for _, line := range strings.Split(out.String(), "\n") {
		if strings.HasPrefix(line, "E1L") {
			lines = append(lines, strings.Join(strings.Fields(line), " "))
		}
	}
	var want []string
	mixed := 0 // groups in which the last column is none of the others
	Look(e, count, func(g *Group) {
		if g.Over[Pieces] > 0 && g.Over[Things] > 0 && g.Any > g.Over[Pieces] && g.Any > g.Over[Things] {
			mixed++
		}
		name := fmt.Sprintf("E1L%d %s %s", g.Level+1, g.Shape, map[bool]string{false: "start", true: "open"}[g.Open])
		line := []any{name}
		for k := range limits {
			line = append(line, g.Usual[k], g.Most[k])
		}
		for _, n := range append(g.Over[:], g.Any) {
			line = append(line, share(n, count))
		}
		want = append(want, strings.TrimSuffix(fmt.Sprintln(line...), "\n"))
		for _, p := range g.Places {
			places = append(places, fmt.Sprintf("%s %d %d %d %d %d %d %d %s", name, p.Room, p.Piece, p.X, p.Y, p.Z, p.Angle, p.LeftOut, p.reached()))
		}
	})
	if mixed == 0 {
		t.Error("no level goes over two limits")
	}
	if want = append(want, places...); len(places) == 0 || !slices.Equal(lines, want) {
		t.Errorf("the lines\n%s\nare not\n%s", strings.Join(lines, "\n"), strings.Join(want, "\n"))
	}
}

// TestBug: a mistake on another goroutine reaches the caller, with the line where it happened.
func TestBug(t *testing.T) {
	e := convert(t, made.Small())
	e.Levels[0].Pieces[0].Sides[0].Next = 1000 // no such piece
	defer func() {
		b := Caught(recover())
		if !strings.HasPrefix(string(b), "runtime error: index out of range [1000]") || !strings.Contains(string(b), ", spec/") || strings.Count(string(b), ".go:") != 1 {
			t.Errorf("%q", b)
		}
	}()
	g := &Group{Shape: "tall"}
	g.look(e.Levels[0], views.Images(e), 100)
	t.Error("nothing went wrong")
}
