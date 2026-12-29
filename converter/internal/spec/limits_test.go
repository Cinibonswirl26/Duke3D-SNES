// SPDX-License-Identifier: GPL-2.0-or-later

package spec

import (
	"fmt"
	"math"
	"math/rand"
	"os"
	"slices"
	"strings"
	"testing"

	"slipway/internal/build"
	"slipway/internal/level"
	"slipway/internal/made"
)

// TestLimitsAsWritten looks for the limits of a view in docs/formats.md, as the numbers of this package.
func TestLimitsAsWritten(t *testing.T) {
	file, err := os.ReadFile("../../../docs/formats.md")
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Join(strings.Fields(string(file)), " ")

	number := func(n int) string { // with a comma for the thousands
		if n < 1000 {
			return fmt.Sprint(n)
		}
		return fmt.Sprintf("%d,%03d", n/1000, n%1000)
	}
	directions := map[[2]int64]bool{}
	for a := range 1 << 16 {
		directions[[2]int64{Sine(uint16(a)), Cosine(uint16(a))}] = true
	}
	tall, wide := testView("tall"), testView("wide")
	depth := func(v *View, scale int) float64 { return 4096 * float64(v.FocalY) / 65536 / float64(scale) }
	up := func(f float64) string { return fmt.Sprintf("%.1f", math.Ceil(10*f)/10) }
	// a wall with 1 texel per unit can be drawn this much larger
	larger := 1 << closest(level.Part{Scale: 16384})

	for _, want := range []string{
		fmt.Sprintf("A draw list has %d KB;", ListBytes/1024),
		fmt.Sprintf("at most %d things that are drawn later (objects and see-through walls) with %d columns together,", MaxLater, LaterWidth),
		fmt.Sprintf("enters at most %d pieces.", MaxEntered),
		fmt.Sprintf("| Scale s = 4,096 x focal rows / depth | 16.16 | %s to %s |", number(MinScale), number(MaxScale)),
		fmt.Sprintf("Focal rows are %.0f (tall) and %.2f (wide).", float64(tall.FocalY)/65536, float64(wide.FocalY)/65536),
		fmt.Sprintf("Walls are drawn at depths from %s units (tall) or %s (wide) to %s or %s.", up(depth(tall, MaxScale)), up(depth(wide, MaxScale)),
			number(int(depth(tall, MinScale))), number(int(depth(wide, MinScale)))),
		fmt.Sprintf("as long as that leaves its texture scale at %s or more.", number(minTexels)),
		fmt.Sprintf("So at 1 texel per unit it is exact down to %.1f (tall) or %.2f (wide) units.", depth(tall, MaxScale*larger), depth(wide, MaxScale*larger)),
		fmt.Sprintf("Objects that face the viewer are not drawn if their middle is nearer than %d units.", nearest>>17),
		fmt.Sprintf("Directions are rounded to 1/%s of a turn.", number(len(directions))),
		fmt.Sprintf("they differ by at most 1/%d unit at both ends of the side, the engine treats them as equal there,", 2048/nearly),
	} {
		if !strings.Contains(text, want) {
			t.Errorf("docs/formats.md does not say %q", want)
		}
	}
}

// TestClasses: the heights of the classes are 8 units times 2^0.4 to the power of their number. Each class ends
// halfway to the next one on that scale: at 128 x 2^(0.4 i + 0.2) sixteenths of a unit, rounded up.
func TestClasses(t *testing.T) {
	for i, end := range classEnds {
		fifth := func(n int64) float64 { f := float64(n) / 128; return f * f * f * f * f }
		if last := float64(int(2) << (2 * i)); fifth(end) < last || fifth(end-1) >= last {
			t.Errorf("class %d ends at %d", i, end)
		}
		for _, sign := range []int64{1, -1} {
			if below, above := class(sign*(end<<7-1)), class(sign*end<<7); below != i || above != i+1 {
				t.Errorf("at the end of class %d are %d and %d", i, below, above)
			}
		}
	}
}

// TestNearestFirst looks along a hall that is open on both sides, from near one side and then the other. The
// opening that is nearer comes first.
func TestNearestFirst(t *testing.T) {
	v := testView("tall")
	for near, x := range []int32{512, 1536} {
		m := &made.Maker{}
		r := m.Room(-64*unit, 0, made.Rectangle(0, 0, 2048, 8192)...)
		m.Begin(r, x, 512, 512)
		m.Room(-64*unit, 0, made.Rectangle(-2048, 0, 0, 8192)...)
		m.Room(-64*unit, 0, made.Rectangle(2048, 0, 4096, 8192)...)
		e, err := build.Convert(made.GRP(m.Map()), build.FirstEpisode[:1])
		if err != nil {
			t.Fatal(err)
		}
		l := e.Levels[0]
		var rooms []int
		w := &Walker{View: v, Level: l, Images: randomImages(64, rand.New(rand.NewSource(1)))}
		w.LabelFor = func(piece, _ int, part Op) int32 {
			if room := l.Pieces[piece].Room; part != Sprite && !slices.Contains(rooms, room) {
				rooms = append(rooms, room)
			}
			return 0
		}
		w.Walk(NewPicture(v, opaque), Camera{X: int64(l.Start.X) << 8, Y: int64(l.Start.Y) << 8, Z: int64(l.Start.Z) << 8,
			Angle: l.Start.Angle, Horizon: v.H/2 + 1, Piece: l.Start.Piece})
		if want := []int{0, 1 + near, 2 - near}; !slices.Equal(rooms, want) {
			t.Errorf("from x = %d: the rooms %v are drawn, not %v", x, rooms, want)
		}
	}
}

// TestReached puts things off until one limit after the other is in the way. All of them must be named.
func TestReached(t *testing.T) {
	v := testView("tall")
	w := &Walker{View: v, Picture: NewPicture(v, opaque), Size: 2}
	w.Picture.Clear(v.H / 2)
	want := [Limits]bool{}
	for i, step := range []struct {
		change func()
		limits []int
	}{
		{func() {}, nil},
		{func() { w.Columns = LaterWidth - 9 }, []int{ColumnLimit}},
		{func() { w.Columns, w.Later = 0, MaxLater }, []int{ThingLimit}},
		{func() { w.Later, w.Size = 0, ListBytes-fillBytes }, []int{ListLimit}},
		{func() { w.Size = 2 }, nil},
	} {
		step.change()
		left := w.LeftOut + min(len(step.limits), 1)
		w.later(0, 10, command(Window))
		for _, k := range step.limits {
			want[k] = true
		}
		if w.Reached != want || w.LeftOut != left {
			t.Errorf("step %d: %v are reached, not %v, and %d things are left out", i, w.Reached, want, w.LeftOut)
		}
	}
}
