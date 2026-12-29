// SPDX-License-Identifier: GPL-2.0-or-later

package level

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"strconv"
	"strings"
	"testing"

	"slipway/internal/cells"
)

// resize makes a list as long as n, with copies of its last entry.
func resize[T any](list []T, n int) []T {
	for len(list) < n {
		list = append(list, list[len(list)-1])
	}
	return list[:n]
}

// tiny has as little as possible: one room with one piece.
func tiny() *Level {
	return &Level{Rooms: []Room{{Ceiling: 640}}, Pieces: []Piece{square(0, 0, 0, 800)}, Start: Start{X: 400, Y: 400, Z: 300}}
}

// ranges are the numbers of a level that have a range. set puts one of them into a level.
var ranges = []struct {
	what      string // as the error names it
	low, high int
	set       func(l *Level, v int)
}{
	{"the number of rooms", 1, MaxRooms, func(l *Level, v int) {
		if v < 2 {
			*l = *tiny()
		}
		l.Rooms = resize(l.Rooms, v)
	}},
	{"the number of pieces", 1, MaxPieces, func(l *Level, v int) {
		if v < 2 {
			*l = *tiny()
			l.Pieces = l.Pieces[:v]
		}
		for len(l.Pieces) < v {
			l.Pieces = append(l.Pieces, square(2, int64(len(l.Pieces)), 1000, 1))
		}
	}},
	{"the number of objects", 0, MaxObjects, func(l *Level, v int) {
		if v < 1 {
			*l = *tiny()
			return
		}
		l.Objects = resize(l.Objects, v)
	}},
	{"the number of moving corners", 0, MaxCorners, func(l *Level, v int) {
		if v < 1 {
			*l = *tiny()
			return
		}
		l.Corners = resize(l.Corners, v)
	}},
	{"the number of changing textures", 0, MaxChanging, func(l *Level, v int) {
		if v < 1 {
			*l = *tiny()
			return
		}
		l.Changing = resize(l.Changing, v)
	}},
	{"a position", -32768, 32767, func(l *Level, v int) { l.Corners[1].X = int64(v) }},
	{"a position", -32768, 32767, func(l *Level, v int) { l.Corners[1].Y = int64(v) }},
	{"the bank of a texture", 0, 63, func(l *Level, v int) { l.Changing[1].First.Bank = v }},
	{"the slot of a texture", 8, 15, func(l *Level, v int) { l.Changing[1].First.Slot = v }},
	{"the shift of a texture", 0, 63, func(l *Level, v int) { l.Pieces[1].Sides[0].Look[0].Texture.Shift = v }},
	{"the number of its pictures", 1, 64, func(l *Level, v int) { l.Changing[1].Pictures = v }},
	{"how long they are shown", 0, 255, func(l *Level, v int) { l.Changing[1].Ticks = v }},

	{"room 2: a height", -32768, 32767, func(l *Level, v int) { l.Rooms[2].Floor = v }},
	{"room 2: a height", -32768, 32767, func(l *Level, v int) { l.Rooms[2].Ceiling = v }},
	{"room 2: a ramp", 0, 15, func(l *Level, v int) { l.Rooms[2].FloorPaint.Ramp = v }},
	{"room 2: a ramp", 0, 15, func(l *Level, v int) { l.Rooms[2].CeilingPaint.Ramp = v }},
	{"room 2: a light", 0, 7, func(l *Level, v int) { l.Rooms[2].FloorPaint.Light = v }},
	{"room 2: a light", 0, 7, func(l *Level, v int) { l.Rooms[2].CeilingPaint.Light = v }},
	{"room 2: the change of light", -7, 7, func(l *Level, v int) { l.Rooms[2].Light = v }},
	{"room 1: a slope", -32767, 32767, func(l *Level, v int) { *l.Rooms[1].FloorSlope = Slope{East: v, X: 800} }},
	{"room 1: a slope", -32767, 32767, func(l *Level, v int) { *l.Rooms[1].CeilingSlope = Slope{North: v, X: 800} }},
	// the point of a slope can only be that far away from a room that is on the same side of the middle
	{"room 2: a position", -32768, 32767, func(l *Level, v int) { near(l, v, 0); l.Rooms[2].FloorSlope = &Slope{X: v} }},
	{"room 2: a position", -32768, 32767, func(l *Level, v int) { near(l, 0, v); l.Rooms[2].CeilingSlope = &Slope{Y: v} }},

	{"piece 3: its room", 0, 2, func(l *Level, v int) { l.Pieces[3].Room = v }},
	{"piece 3: a position", -32768, 32767, func(l *Level, v int) { l.Pieces[3].Sides[outer(v)].At.X = int64(v) }},
	{"piece 3: a position", -32768, 32767, func(l *Level, v int) { l.Pieces[3].Sides[outer(v)].At.Y = int64(v) }},
	{"piece 3: the texels along a side", -32767, 32767, func(l *Level, v int) { l.Pieces[3].Sides[0].Along = v }},
	{"piece 3: the texel across", 0, 255, func(l *Level, v int) { l.Pieces[3].Sides[0].Across = v }},
	{"piece 3: a light", 0, 7, func(l *Level, v int) { l.Pieces[3].Sides[0].Light = v }},
	{"piece 0: a light", 0, 7, func(l *Level, v int) { l.Pieces[0].Sides[2].LightBelow = v }},
	{"piece 3: what a texture hangs from", OwnCeiling, OwnFloor, func(l *Level, v int) { l.Pieces[3].Sides[0].Look[0].Hangs = v }},
	{"piece 0: what a texture hangs from", OwnCeiling, HigherFloor, func(l *Level, v int) { l.Pieces[0].Sides[2].Look[2].Hangs = v }},
	{"piece 3: an object", 0, 1, func(l *Level, v int) { l.Pieces[3].Objects = []int{v} }},
	{"piece 2: the way from the point of a slope to a corner", -32760, 32760, func(l *Level, v int) { across(l, v, 0); l.Rooms[1].CeilingSlope = nil }},
	{"piece 2: the way from the point of a slope to a corner", -32760, 32760, func(l *Level, v int) { across(l, 0, v); l.Rooms[1].FloorSlope = nil }},
	{"piece 2: the height of a sloping plane", -32768, 32767, func(l *Level, v int) { l.Rooms[1] = sloping(v); l.Rooms[1].CeilingSlope = nil }},
	{"piece 2: the height of a sloping plane", -32768, 32767, func(l *Level, v int) { l.Rooms[1] = sloping(v); l.Rooms[1].FloorSlope = nil }},
	{"piece 3: the scale of a texture", 2048, 32767, func(l *Level, v int) { l.Pieces[3].Sides[0].Look[0].Scale = v }},
	{"piece 3: the texel down", 0, 255, func(l *Level, v int) { l.Pieces[3].Sides[0].Look[0].Down = v }},
	{"piece 1: a changing texture", None, 1, func(l *Level, v int) { l.Pieces[1].Sides[2].Look[0] = Part{Texture{Slot: 8}, 2048, 0, 0, false, v} }},
	{"piece 1: the shift of a texture", 0, 63, func(l *Level, v int) { l.Pieces[1].Sides[2].Look[0].Texture.Shift = v }},

	{"object 0: a position", -32768, 32767, func(l *Level, v int) { l.Objects[0].X = v }},
	{"object 0: a position", -32768, 32767, func(l *Level, v int) { l.Objects[0].Y = v }},
	{"object 0: its light", 0, 7, func(l *Level, v int) { l.Objects[0].Light = v }},
	{"object 0: half its width", 1, 32767, func(l *Level, v int) { l.Objects[0].DX = v }},
	{"object 0: its picture", 0, 65535, func(l *Level, v int) { l.Objects[0].Picture = v }},
	{"object 1: its width", -32767, 32767, func(l *Level, v int) { l.Objects[1].X, l.Objects[1].DX = 0, v }},
	{"object 1: its width", -32767, 32767, func(l *Level, v int) { l.Objects[1].Y, l.Objects[1].DY = 0, v }},
	{"object 1: the position of its right end", -32768, 32767, func(l *Level, v int) { l.Objects[1].X, l.Objects[1].DX = v/2, v-v/2 }},
	{"object 1: the position of its right end", -32768, 32767, func(l *Level, v int) { l.Objects[1].Y, l.Objects[1].DY = v/2, v-v/2 }},
	{"object 1: the texels along it", -32767, 32767, func(l *Level, v int) { l.Objects[1].Flat.Along = v }},
	{"object 1: the texel across", 0, 255, func(l *Level, v int) { l.Objects[1].Flat.Across = v }},

	{"the piece at the start", 0, 3, func(l *Level, v int) {
		l.Start = Start{X: 800, Y: 400, Z: 500, Piece: v}
		if v == 3 {
			l.Start = Start{X: 2000, Y: 0, Z: 500, Piece: v}
		}
	}},
	{"the start", -32768, 32767, func(l *Level, v int) { begin(l); l.Start.X = v }},
	{"the start", -32768, 32767, func(l *Level, v int) { begin(l); l.Start.Y = v }},
	{"the start", -32768, 32767, func(l *Level, v int) { begin(l); l.Start.Z = v }},
}

// outer is the corner of a square that can move that far without breaking it.
func outer(v int) int {
	if v < 0 {
		return 0
	}
	return 2
}

// near puts piece 3 where a sloping plane reaches it from a point at x, y.
func near(l *Level, x, y int) {
	l.Pieces[3] = square(2, int64(x/2), int64(y/2), 1)
}

// across lets the slopes of room 1 begin that far from one corner of piece 2, which gets small.
func across(l *Level, x, y int) {
	size := int64(1)
	l.Pieces[2] = square(1, 0, 0, size)
	l.Pieces[0].Sides[2] = side(800, 800, Wall, None, see(OwnCeiling))
	at := Slope{X: -x, Y: -y}
	if x > 0 {
		at.X++
	}
	if y > 0 {
		at.Y++
	}
	l.Rooms[1].FloorSlope, l.Rooms[1].CeilingSlope = &at, &at
}

// sloping is a room whose planes have a height v at one corner of piece 2, and less extreme ones elsewhere.
func sloping(v int) Room {
	rise := 4096 // 800 more in the east than in the west
	if v < 0 {
		rise = -4096
	}
	return Room{Floor: v - rise/4096*800, Ceiling: v - rise/4096*800, FloorSlope: &Slope{East: rise, X: 800}, CeilingSlope: &Slope{East: rise, X: 800}}
}

// begin puts the start into a piece that is as large as possible.
func begin(l *Level) {
	l.Pieces[3] = square(2, -32768, -32768, 65535)
	l.Rooms[2].Floor, l.Rooms[2].Ceiling = -32768, 32767
	l.Start = Start{Piece: 3}
}

func TestRanges(t *testing.T) {
	for i, r := range ranges {
		for _, v := range []int{r.low - 1, r.low, r.high, r.high + 1} {
			if v < 0 && strings.HasPrefix(r.what, "the number of ") {
				continue // a list cannot be shorter than empty
			}
			l := small()
			r.set(l, v)
			err, want := l.Check(), "<nil>"
			if v < r.low || v > r.high {
				want = fmt.Sprintf("%s is %d, not %d to %d", r.what, v, r.low, r.high)
			} else if r.what == "the start" && l.Start.Z != 0 {
				want = "the start is not between floor and ceiling" // the last heights that are left
			}
			if got := fmt.Sprint(err); got != want {
				t.Errorf("range %d with %d: %s\ninstead of: %s", i, v, got, want)
			}
		}
	}
}

// rules are changes that break one rule each that is not a range.
var rules = []struct {
	want   string
	change func(l *Level)
}{
	{"a changing texture is shifted", func(l *Level) { l.Changing[1].First.Shift = 1 }},
	{"room 2: unknown flags", func(l *Level) { l.Rooms[2].Flags = 1 }},
	{"room 2: unknown flags", func(l *Level) { l.Rooms[2].Flags = 1 << 1 }},
	{"room 2: unknown flags", func(l *Level) { l.Rooms[2].Flags = 1 << 5 }},
	{"room 2: its floor is both sky and water", func(l *Level) { l.Rooms[2].Flags = Water | SkyFloor }},
	{"piece 3: it is not convex", func(l *Level) { l.Pieces[3].Sides[2].At = cells.Point{X: 2100, Y: -700} }},
	{"piece 3: it is not convex", func(l *Level) { slices.Reverse(l.Pieces[3].Sides) }},
	{"piece 3: it is not convex", func(l *Level) { l.Pieces[3].Sides[1].At = l.Pieces[3].Sides[0].At }},
	{"piece 3: it is not convex", func(l *Level) { l.Pieces[3].Sides = l.Pieces[3].Sides[:2] }},
	{"piece 1: a moving corner is -2, not 0 to 1", func(l *Level) { l.Pieces[1].Sides[0].Corner = -2 }},
	{"piece 1: a moving corner is 2, not 0 to 1", func(l *Level) { l.Pieces[1].Sides[0].Corner = 2 }},
	{"piece 1: a moving corner is elsewhere", func(l *Level) { l.Corners[0].Y++ }},
	{"piece 0: 4 is no kind of side", func(l *Level) { l.Pieces[0].Sides[3].Kind = 4 }},
	{"piece 0: -1 is no kind of side", func(l *Level) { l.Pieces[0].Sides[3].Kind = -1 }},
	{"piece 3: a side of kind 0 has 0 parts", func(l *Level) { l.Pieces[3].Sides[0].Look = nil }},
	{"piece 3: a side of kind 0 has 2 parts", func(l *Level) { l.Pieces[3].Sides[0].Look = []Part{see(0), see(0)} }},
	{"piece 0: a side of kind 1 has 1 parts", func(l *Level) { l.Pieces[0].Sides[3].Look = []Part{see(0)} }},
	{"piece 2: a side of kind 2 has 1 parts", func(l *Level) { l.Pieces[2].Sides[0].Look = []Part{see(0)} }},
	{"piece 2: a side of kind 2 has 3 parts", func(l *Level) { l.Pieces[2].Sides[0].Look = []Part{see(0), see(0), see(0)} }},
	{"piece 0: a side of kind 3 has 2 parts", func(l *Level) { l.Pieces[0].Sides[2].Look = []Part{see(0), see(0)} }},
	{"piece 3: a side of kind 0 leads to 2", func(l *Level) { l.Pieces[3].Sides[0].Next = 2 }},
	{"piece 0: a side of kind 1 leads to -1", func(l *Level) { l.Pieces[0].Sides[3].Next = None }},
	{"piece 2: a side of kind 2 leads to -1", func(l *Level) { l.Pieces[2].Sides[0].Next = None }},
	{"piece 0: a side of kind 3 leads to -1", func(l *Level) { l.Pieces[0].Sides[2].Next = None }},
	{"piece 0: a cut blocks", func(l *Level) { l.Pieces[0].Sides[3].Blocks = true }},
	{"piece 0: a cut blocks", func(l *Level) { l.Pieces[0].Sides[3].BlocksShots = true }},
	{"piece 0: the piece on the other side is 4, not -1 to 3", func(l *Level) { l.Pieces[0].Sides[3].Next = 4 }},
	{"piece 0: the piece on the other side is -2, not -1 to 3", func(l *Level) { l.Pieces[0].Sides[3].Next = -2 }},
	{"piece 3: there is nothing below its side", func(l *Level) { l.Pieces[3].Sides[0].LightBelow = 1 }},
	{"piece 0: there is nothing below its side", func(l *Level) { l.Pieces[0].Sides[3].LightBelow = 1 }},
	{"piece 0: its side 3 has 0 partners in piece 2", func(l *Level) { l.Pieces[0].Sides[3].Next = 2 }},
	{"piece 0: its side 2 has 0 partners in piece 2", func(l *Level) { l.Pieces[2].Sides[0].At.Y = -8 }},
	{"piece 0: its side 3 has 0 partners in piece 1", func(l *Level) { // the corners agree, but only one of them moves
		l.Pieces[1].Sides[1].Corner, l.Corners[1] = 1, l.Pieces[1].Sides[1].At
	}},
	{"piece 0: the other side of its side 3 does not fit", func(l *Level) { // it leads elsewhere
		s := &l.Pieces[1].Sides[1]
		s.Next = 2
	}},
	{"piece 0: the other side of its side 3 does not fit", func(l *Level) { // a cut and an opening
		l.Pieces[1].Sides[1] = side(0, 0, Opening, 0, hide(), hide())
	}},
	{"piece 0: the other side of its side 3 does not fit", func(l *Level) { // only openings may have a wall behind them
		l.Pieces[1].Sides[1] = side(0, 0, Wall, None, see(0))
	}},
	{"piece 0: a cut leads to another room", func(l *Level) { l.Pieces[1].Room = 2 }},
	{"two pieces of room 2 overlap", func(l *Level) { l.Pieces = append(l.Pieces, square(2, 2799, -1, 800)) }},
	{"two pieces of room 2 overlap", func(l *Level) { l.Pieces = append(l.Pieces, square(2, 2100, -700, 10)) }},
	{"object 0: a position is -32769, not -32768 to 32767", func(l *Level) { l.Objects[0].Low = -32769 }},
	{"object 0: a position is 32768, not -32768 to 32767", func(l *Level) { l.Objects[0].Low = 32768 }},
	{"object 0: a position is -32769, not -32768 to 32767", func(l *Level) { l.Objects[0].High = -32769 }},
	{"object 0: a position is 32768, not -32768 to 32767", func(l *Level) { l.Objects[0].High = 32768 }},
	{"object 0: it has no height", func(l *Level) { l.Objects[0].High = l.Objects[0].Low }},
	{"object 1: a piece names it twice", func(l *Level) { l.Pieces[1].Objects = []int{1, 0, 1} }},
	{"object 0: it is not flat", func(l *Level) { l.Objects[0].DY = 1 }},
	{"object 0: it is not flat", func(l *Level) { l.Objects[0].OneSided = true }},
	{"object 1: it has no width", func(l *Level) { l.Objects[1].DX, l.Objects[1].DY = 0, 0 }},
	{"object 1: it is flat and mirrored", func(l *Level) { l.Objects[1].Mirrored = true }},
	{"object 1: its picture hangs from something else", func(l *Level) { l.Objects[1].Flat.Hangs = OwnCeiling }},
	{"object 1: its picture hangs from something else", func(l *Level) { l.Objects[1].Flat.Part = hide() }}, // it is always seen
	{"object 1: the scale of a texture is 2047, not 2048 to 32767", func(l *Level) { l.Objects[1].Flat.Scale = 2047 }},
	{"the start is not in its piece", func(l *Level) { l.Start.X = 801 }},
	{"the start is not between floor and ceiling", func(l *Level) { l.Start.Z = 0 }},
	{"the start is not between floor and ceiling", func(l *Level) { l.Start.Z = 1280 }},
}

func TestRules(t *testing.T) {
	for i, r := range rules {
		l := small()
		r.change(l)
		if got := fmt.Sprint(l.Check()); got != r.want {
			t.Errorf("rule %d: %s\ninstead of: %s", i, got, r.want)
		}
	}
}

// What looks odd but is allowed.
func TestAllowed(t *testing.T) {
	for name, change := range map[string]func(l *Level){
		"nothing changed": func(l *Level) {},
		"a wall that is seen through from one side":    func(l *Level) { l.Pieces[2].Sides[0] = side(800, 0, Wall, None, see(0)) },
		"walls whose bits say that they block nothing": func(l *Level) { l.Pieces[3].Sides[0].Blocks = false },
		"corners on one line": func(l *Level) {
			p := &l.Pieces[3]
			p.Sides = slices.Insert(p.Sides, 1, side(2000, -400, Wall, None, see(0)), side(2000, -399, Wall, None, see(0)))
		},
		"a piece with 32 sides": func(l *Level) {
			p := &l.Pieces[3]
			for y := range int64(28) {
				p.Sides = slices.Insert(p.Sides, 1, side(2000, -10-y, Wall, None, see(0)))
			}
		},
		"pieces of one room side by side":  func(l *Level) { l.Pieces = append(l.Pieces, square(2, 2800, -800, 800)) },
		"pieces of two rooms at one place": func(l *Level) { l.Pieces = append(l.Pieces, square(1, 2000, -800, 800)) },
		"an opening in a room":             func(l *Level) { l.Pieces[2].Room = 0; l.Rooms[1] = l.Rooms[0] },
		"a room that is shut":              func(l *Level) { l.Rooms[2].Floor, l.Rooms[2].Ceiling = 100, -100 },
		"a start on the edge":              func(l *Level) { l.Start.X, l.Start.Y = 0, 800 },
		"an object in no list":             func(l *Level) { l.Pieces[0].Objects, l.Pieces[1].Objects = nil, nil },
	} {
		l := small()
		change(l)
		if err := l.Check(); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	l := small()
	l.Pieces[3].Sides = slices.Insert(l.Pieces[3].Sides, 1, resize([]Side{side(2000, -10, Wall, None, see(0))}, 29)...)
	for i := range 29 {
		l.Pieces[3].Sides[1+i].At.Y = int64(-38 + i)
	}
	if err := l.Check(); err == nil {
		t.Error("a piece with 33 sides passes")
	}
}

// TestNoRuleWithoutCase counts the rules in check.go. Whoever adds one must add cases for it above.
func TestNoRuleWithoutCase(t *testing.T) {
	file, err := parser.ParseFile(token.NewFileSet(), "check.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	// the last text in an expression such as what+"a height"
	text := func(e ast.Expr) string {
		out := ""
		ast.Inspect(e, func(n ast.Node) bool {
			if s, ok := n.(*ast.BasicLit); ok && s.Kind == token.STRING {
				out, _ = strconv.Unquote(s.Value)
			}
			return true
		})
		return out
	}
	numbers, others := map[string]int{}, map[string]int{} // how many cases each text needs
	ast.Inspect(file, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		f, ok := call.Fun.(*ast.SelectorExpr)
		switch {
		case !ok:
		case f.Sel.Name == "in":
			numbers[text(call.Args[2])] += len(call.Args) - 3
		case f.Sel.Name == "need" && text(call.Args[1]) != "": // not the call inside of in
			others[text(call.Args[1])]++
		}
		return true
	})
	if len(numbers) < 30 || len(others) < 15 {
		t.Fatalf("only %d ranges and %d other rules were found", len(numbers), len(others))
	}
	for what, need := range numbers {
		n := 0 // each needs one case that is too low and one that is too high
		for _, r := range ranges {
			if r.what == what || strings.HasSuffix(r.what, ": "+what) {
				n += 2
			}
		}
		for _, r := range rules {
			if strings.Contains(r.want, ": "+what+" is ") {
				n++
			}
		}
		if n < 2*need {
			t.Errorf("%q is checked %d times, but there are %d cases", what, need, n)
		}
	}
	for format, need := range others {
		n := 0
		for _, r := range rules {
			if matches(r.want, format) {
				n++
			}
		}
		if n < need {
			t.Errorf("%q is checked %d times, but there are %d cases", format, need, n)
		}
	}
}

// matches tells whether a text can come from a format with %s and %d.
func matches(text, format string) bool {
	parts := strings.FieldsFunc(strings.NewReplacer("%s", "\x00", "%d", "\x00").Replace(format), func(r rune) bool { return r == 0 })
	for _, p := range parts {
		_, rest, ok := strings.Cut(text, p)
		if !ok {
			return false
		}
		text = rest
	}
	return true
}
