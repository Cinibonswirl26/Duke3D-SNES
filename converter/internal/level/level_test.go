// SPDX-License-Identifier: GPL-2.0-or-later

package level

import (
	"encoding/binary"
	"fmt"
	"strings"
	"testing"

	"slipway/internal/cells"
	"slipway/internal/rom"
)

// see is a part that can be seen, hide one that never is.
func see(hangs int) Part {
	return Part{Texture: Texture{Bank: 32, Slot: 9}, Scale: 16384, Hangs: hangs, Changing: None}
}

func hide() Part { return Part{Changing: None} }

func side(x, y int64, kind Kind, next int, look ...Part) Side {
	return Side{At: cells.Point{X: x, Y: y}, Corner: None, Kind: kind, Next: next, Look: look}
}

func square(room int, x, y, size int64) Piece {
	return Piece{Room: room, Sides: []Side{side(x, y, Wall, None, see(OwnCeiling)), side(x, y+size, Wall, None, see(OwnCeiling)),
		side(x+size, y+size, Wall, None, see(OwnCeiling)), side(x+size, y, Wall, None, see(OwnCeiling))}}
}

// small is a correct level that uses every kind of record:
//
//	y  800  +---------+---------+
//	        | piece 0 : piece 2 |     ":" is a see-through wall. Pieces 0 and 1 are room 0, with a cut
//	        | room 0  : room 1  |     between them. Room 1 slopes. "*" is moving corner 0; corner 1
//	y    0  +---cut---+---------+     and changing texture 1 are not used. Piece 3 in room 2
//	        | piece 1 |               touches nothing.
//	        | room 0  |
//	y -800  *---------+               +---------+ 3
//	        0        800      1600   2000     2800
func small() *Level {
	l := &Level{
		Rooms: []Room{{Ceiling: 1280}, {Floor: 64, Ceiling: 960, FloorSlope: &Slope{East: 512, X: 800}, CeilingSlope: &Slope{North: -512, X: 800}}, {Ceiling: 640}},
		Pieces: []Piece{
			{Room: 0, Objects: []int{0}, Sides: []Side{side(0, 0, Wall, None, see(OwnCeiling)), side(0, 800, Wall, None, see(OwnFloor)),
				side(800, 800, Grate, 2, see(OtherCeiling), see(OtherFloor), see(HigherFloor)), side(800, 0, Cut, 1)}},
			{Room: 0, Objects: []int{0, 1}, Sides: []Side{side(0, -800, Wall, None, see(OwnCeiling)), side(0, 0, Cut, 0),
				side(800, 0, Wall, None, see(OwnCeiling)), side(800, -800, Wall, None, see(OwnCeiling))}},
			{Room: 1, Sides: []Side{side(800, 0, Opening, 0, hide(), see(LowerCeiling)), side(800, 800, Wall, None, see(OwnCeiling)),
				side(1600, 800, Wall, None, see(OwnCeiling)), side(1600, 0, Wall, None, see(OwnCeiling))}},
			square(2, 2000, -800, 800),
		},
		Objects: []Object{
			{X: 400, Y: 0, Low: 0, High: 80, DX: 64, Picture: 7},
			{X: 8, Y: -400, Low: 240, High: 400, DY: 160, Flat: &Flat{Part: see(UpperEdge), Along: 512}},
		},
		Corners:  []cells.Point{{X: 0, Y: -800}, {X: 5, Y: 6}},
		Changing: []Changing{{First: Texture{Bank: 33, Slot: 8}, Pictures: 3, Ticks: 6}, {First: Texture{Bank: 34, Slot: 15}, Pictures: 2}},
		Start:    Start{X: 400, Y: 400, Z: 300, Piece: 0},
	}
	l.Pieces[1].Sides[0].Corner = 0
	l.Pieces[1].Sides[2].Look[0] = Part{Changing: 0, Scale: 16384}
	return l
}

// reader reads bytes of the ROM, given a bank and an address.
type reader func(bank, address, n int) []byte

func of(image *rom.Image) reader {
	return func(bank, address, n int) []byte {
		at := (bank-image.First)<<15 + address - 0x8000
		if address < 0x8000 || address+n > 0x10000 || at < 0 || at+n > len(image.Data) {
			panic(fmt.Sprintf("%d bytes at $%02X:%04X are not in the ROM, or cross the end of a bank", n, bank, address))
		}
		return image.Data[at : at+n]
	}
}

func word(b []byte, at int) int { return int(binary.LittleEndian.Uint16(b[at:])) }

// lines turns a level into text, one record per line, by docs/formats.md. Where a record holds an
// address, there is ".. .." instead, and what lies there follows after "|". So two levels give the
// same text if they differ only in where their records lie.
func lines(read reader, bank, address int) string {
	var out strings.Builder
	line := func(what string, record []byte, addresses []int, behind ...[]byte) {
		hex := strings.Fields(fmt.Sprintf("% X", record))
		for _, at := range addresses {
			hex[at], hex[at+1] = "..", ".."
		}
		fmt.Fprintf(&out, "%s: %s", what, strings.Join(hex, " "))
		for _, b := range behind {
			fmt.Fprintf(&out, " | % X", b)
		}
		out.WriteString("\n")
	}
	h := read(bank, address, 64)
	lowest := map[int]int{} // address of the records that have no count, by the place of their pointer
	follow := func(at, address, n int) []byte {
		if first, ok := lowest[at]; !ok || address < first {
			lowest[at] = address
		}
		return read(int(h[at+2]), address, n)
	}
	fmt.Fprintf(&out, "header: % X | % X\n", h[:8], h[44:])
	table := func(at, count, size int) (records [][]byte) { // the pointer lies at that place of the header
		if h[at+3] != 0 || count == 0 && word(h, at)+int(h[at+2]) != 0 {
			fmt.Fprintf(&out, "the pointer at $%02X is % X\n", at, h[at:at+4])
		}
		for i := range count {
			records = append(records, read(int(h[at+2]), word(h, at)+size*i, size))
		}
		return records
	}
	rooms, pieces, objects := word(h, 2), word(h, 4), word(h, 6)
	planes := table(12, rooms, 4)
	for i, r := range table(8, rooms, 8) {
		var slopes [][]byte
		for _, at := range []int{0, 2} {
			if a := word(planes[i], at); a != 0 {
				slopes = append(slopes, follow(0x14, a, 8))
			}
		}
		line("room", r, nil, slopes...)
	}
	for _, p := range table(16, pieces, 8) {
		var list []byte
		if at := word(p, 6); at != 0 {
			for ; word(follow(0x20, at, 2), 0) != 0xFFFF; at += 2 {
				list = append(list, follow(0x20, at, 2)...)
			}
		}
		fmt.Fprintf(&out, "piece: .. .. .. % X .. .. | % X\n", p[3:6], list)
		at := word(p, 0)
		for range p[3] {
			s := read(int(p[2]), at, 6)
			kind := word(s, 4) >> 11 & 3
			if kind == 1 {
				line(" cut", s, nil)
				at += 6
				continue
			}
			s = read(int(p[2]), at, 12)
			parts := [][]byte{}
			for k := range [4]int{1, 0, 2, 3}[kind] {
				parts = append(parts, follow(0x18, word(s, 6)+6*k, 6))
			}
			line(" side", s, []int{6}, parts...)
			at += 12
		}
	}
	for _, o := range table(28, objects, 16) {
		if o[15]&1 != 0 {
			line("flat", o, []int{12}, follow(0x18, word(o, 12), 10))
		} else {
			line("object", o, nil)
		}
	}
	for _, c := range table(36, word(h, 0x2C), 4) {
		line("corner", c, nil)
	}
	for _, c := range table(40, word(h, 0x2E), 4) {
		line("changing", c, nil)
	}
	for _, at := range []int{0x14, 0x18, 0x20} {
		if word(h, at) != lowest[at] || h[at+3] != 0 || lowest[at] == 0 && h[at+2] != 0 {
			fmt.Fprintf(&out, "the pointer at $%02X is % X, but the first record is at $%04X\n", at, h[at:at+4], lowest[at])
		}
	}
	return out.String()
}

func written(t *testing.T, l *Level) string {
	t.Helper()
	if err := l.Check(); err != nil {
		t.Fatal(err)
	}
	image := rom.New(16, 8)
	at, size, err := l.Write(image)
	if err != nil {
		t.Fatal(err)
	}
	if size.Total() != image.Used() { // every record has an even size
		t.Errorf("the level says that it takes %d bytes, but it takes %d", size.Total(), image.Used())
	}
	return lines(of(image), int(at.Bank), int(at.Address))
}

func compare(t *testing.T, got, want string) {
	t.Helper()
	g, w := strings.Split(strings.TrimSpace(got), "\n"), strings.Split(strings.TrimSpace(want), "\n")
	for i := range max(len(g), len(w)) {
		a, b := "nothing", "nothing"
		if i < len(g) {
			a = strings.TrimSpace(g[i])
		}
		if i < len(w) {
			b = strings.Join(strings.Fields(strings.Split(w[i], ";")[0]), " ")
		}
		if a != b {
			t.Errorf("record %d is\n%s\nbut must be\n%s", i, a, b)
		}
	}
}

// The bytes were worked out by hand from docs/formats.md.
func TestWriteSmall(t *testing.T) {
	compare(t, written(t, small()), `
		header: 01 00 03 00 04 00 02 00 | 02 00 02 00 90 01 90 01 2C 01 00 00 00 00 00 00 00 00 00 00
		room: 00 00 00 05 00 00 00 00
		room: 40 00 C0 03 00 00 00 03 | 00 02 00 00 20 03 00 00 | 00 00 00 FE 20 03 00 00 ; both slope
		room: 00 00 80 02 00 00 00 00
		piece: .. .. .. 04 00 00 .. .. | 00 00
		side: 00 00 00 00 FF 07 .. .. 00 00 00 00 | 20 90 00 40 00 00
		side: 00 00 20 03 FF 07 .. .. 00 00 00 00 | 20 90 00 40 00 01
		side: 20 03 20 03 02 18 .. .. 00 00 00 00 | 20 90 00 40 00 02 | 20 90 00 40 00 03 | 20 90 00 40 00 05
		cut: 20 03 00 00 01 08
		piece: .. .. .. 04 00 00 .. .. | 00 00 01 00
		side: 00 00 00 00 FF 87 .. .. 00 00 00 00 | 20 90 00 40 00 00 ; moving corner 0
		cut: 00 00 00 00 00 08
		side: 20 03 00 00 FF 07 .. .. 00 00 00 00 | 00 00 00 40 00 10 ; changing texture 0
		side: 20 03 E0 FC FF 07 .. .. 00 00 00 00 | 20 90 00 40 00 00
		piece: .. .. .. 04 01 00 .. .. |
		side: 20 03 00 00 00 10 .. .. 00 00 00 00 | 00 00 00 00 00 00 | 20 90 00 40 00 04
		side: 20 03 20 03 FF 07 .. .. 00 00 00 00 | 20 90 00 40 00 00
		side: 40 06 20 03 FF 07 .. .. 00 00 00 00 | 20 90 00 40 00 00
		side: 40 06 00 00 FF 07 .. .. 00 00 00 00 | 20 90 00 40 00 00
		piece: .. .. .. 04 02 00 .. .. |
		side: D0 07 E0 FC FF 07 .. .. 00 00 00 00 | 20 90 00 40 00 00
		side: D0 07 00 00 FF 07 .. .. 00 00 00 00 | 20 90 00 40 00 00
		side: F0 0A 00 00 FF 07 .. .. 00 00 00 00 | 20 90 00 40 00 00
		side: F0 0A E0 FC FF 07 .. .. 00 00 00 00 | 20 90 00 40 00 00
		object: 90 01 00 00 00 00 50 00 40 00 00 00 07 00 00 00
		flat: 08 00 70 FE F0 00 90 01 00 00 A0 00 .. .. 00 01 | 20 90 00 40 00 06 00 02 00 00
		corner: 00 00 E0 FC
		corner: 05 00 06 00
		changing: 21 80 03 06
		changing: 22 F0 02 00`)
}

// Every field of every record at an end of its range, or with all of its bits set.
func TestWriteEdges(t *testing.T) {
	const low, high = -32768, 32767
	full := Part{Texture: Texture{Bank: 63, Slot: 15, Shift: 63}, Scale: 32767, Down: 255, Hangs: HigherFloor, Flipped: true, Changing: None}
	inside, upper := full, full
	inside.Changing, upper.Hangs = 255, UpperEdge
	least := Part{Texture: Texture{Slot: 8}, Scale: 2048, Changing: 255}
	at := func(x, y int64) cells.Point { return cells.Point{X: x, Y: y} }
	l := &Level{
		Rooms: []Room{
			{Floor: low, Ceiling: high, FloorPaint: Paint{15, 7}, CeilingPaint: Paint{15, 0}, Light: -7, Flags: SkyCeiling | Water},
			{Floor: high, Ceiling: low, FloorPaint: Paint{0, 7}, CeilingPaint: Paint{8, 1}, Light: 7, Flags: SkyCeiling | SkyFloor},
			{Floor: -1, Ceiling: 1, FloorSlope: &Slope{-32767, 32767, low, high}, CeilingSlope: &Slope{32767, -32767, low, high}},
		},
		Pieces: []Piece{
			{Room: 0, Objects: []int{0}, Sides: []Side{
				{At: at(low, low), Corner: None, Next: None, Look: []Part{least}, Along: -32767, Blocks: true, BlocksShots: true},
				{At: at(low, high), Corner: 255, Next: None, Look: []Part{hide()}, Along: 32767, Across: 255, Light: 7, SameLight: true},
				{At: at(0, high), Corner: None, Next: 1, Kind: Grate, Look: []Part{full, hide(), inside}, Blocks: true, Light: 7, LightBelow: 7, SameLight: true},
				{At: at(0, low), Corner: None, Next: None, Look: []Part{least}, BlocksShots: true, Light: 1},
			}},
			{Room: 1, Sides: []Side{
				{At: at(0, low), Corner: None, Next: 0, Kind: Opening, Look: []Part{full, full}, BlocksShots: true, LightBelow: 7},
				side(0, high, Wall, None, least), side(high, high, Wall, None, least), side(high, low, Wall, None, least),
			}},
			square(2, low, high-1, 1),
		},
		Objects: []Object{
			{X: high, Y: low, Low: low, High: high, DX: high, Picture: 65535, Light: 7, Mirrored: true, Blocks: true, BlocksShots: true},
			{X: high, Y: low, Low: high - 1, High: high, DX: -32767, DY: 32767, Light: 1, OneSided: true, Flat: &Flat{upper, -32767, 255}},
		},
		Start: Start{X: low, Y: high, Z: high - 1, Angle: 65535},
	}
	for range MaxCorners {
		l.Corners = append(l.Corners, at(low, high))
	}
	for range MaxChanging {
		l.Changing = append(l.Changing, Changing{First: Texture{Bank: 63, Slot: 15}, Pictures: 64, Back: true, Ticks: 255})
	}
	compare(t, written(t, l), `
		header: 01 00 03 00 03 00 02 00 | 00 01 00 01 00 80 FF 7F FE 7F FF FF 00 00 00 00 00 00 00 00
		room: 00 80 FF 7F F7 F0 F9 0C
		room: FF 7F 00 80 07 81 07 14
		room: FF FF 01 00 00 00 00 03 | 01 80 FF 7F 00 80 FF 7F | FF 7F 01 80 00 80 FF 7F
		piece: .. .. .. 04 00 00 .. .. | 00 00
		side: 00 80 00 80 FF 67 .. .. 01 80 00 00 | 3F 00 00 08 00 70
		side: FF 00 00 00 FF 87 .. .. FF 7F FF 47 | 00 00 00 00 00 00
		side: 00 00 FF 7F 01 38 .. .. 00 00 00 7F | FF FF FF 7F FF 0D | 00 00 00 00 00 00 | FF 0F FF 7F FF 7D
		side: 00 00 00 80 FF 47 .. .. 00 00 00 01 | 3F 00 00 08 00 70
		piece: .. .. .. 04 01 00 .. .. |
		side: 00 00 00 80 00 50 .. .. 00 00 00 38 | FF FF FF 7F FF 0D | FF FF FF 7F FF 0D
		side: 00 00 FF 7F FF 07 .. .. 00 00 00 00 | 3F 00 00 08 00 70
		side: FF 7F FF 7F FF 07 .. .. 00 00 00 00 | 3F 00 00 08 00 70
		side: FF 7F 00 80 FF 07 .. .. 00 00 00 00 | 3F 00 00 08 00 70
		piece: .. .. .. 04 02 00 .. .. |
		side: 00 80 FE 7F FF 07 .. .. 00 00 00 00 | 20 90 00 40 00 00
		side: 00 80 FF 7F FF 07 .. .. 00 00 00 00 | 20 90 00 40 00 00
		side: 01 80 FF 7F FF 07 .. .. 00 00 00 00 | 20 90 00 40 00 00
		side: 01 80 FE 7F FF 07 .. .. 00 00 00 00 | 20 90 00 40 00 00
		object: FF 7F 00 80 00 80 FF 7F FF 7F 00 00 FF FF 07 1A
		flat: FF 7F 00 80 FE 7F FF 7F 01 80 FF 7F .. .. 01 05 | FF FF FF 7F FF 0E 01 80 FF 00`+
		strings.Repeat("\ncorner: 00 80 FF 7F", 256)+strings.Repeat("\nchanging: 3F F0 C0 FF", 256))
}

// The largest number of a piece that a link can hold is 2,046, because 2,047 stands for none.
func TestWriteLastPiece(t *testing.T) {
	l := small()
	for len(l.Pieces) < MaxPieces-1 {
		l.Pieces = append(l.Pieces, square(2, int64(len(l.Pieces)), 1000, 1))
	}
	p := square(2, 0, -2000, 8)
	p.Sides[2] = side(8, -1992, Opening, MaxPieces-1, hide(), hide())
	q := square(2, 8, -2000, 8)
	q.Sides[0] = side(8, -2000, Opening, MaxPieces-2, hide(), hide())
	l.Pieces[MaxPieces-2] = p
	l.Pieces = append(l.Pieces, q)
	got := strings.Split(written(t, l), "\n")
	for _, want := range []string{"side: 08 00 38 F8 FE 17", "side: 08 00 30 F8 FD 17"} {
		n := 0
		for _, line := range got {
			if strings.HasPrefix(strings.TrimSpace(line), want) {
				n++
			}
		}
		if n != 1 {
			t.Errorf("%d sides begin with %s", n, want)
		}
	}
}

func TestWriteWithoutSpace(t *testing.T) {
	for _, banks := range []int{0, 1} {
		l := small()
		if banks == 1 { // the sides of the pieces fill it
			for range 700 {
				l.Pieces = append(l.Pieces, square(2, 0, 0, 1))
			}
		}
		if _, _, err := l.Write(rom.New(16, banks)); err == nil {
			t.Errorf("no error with %d banks", banks)
		}
	}
}

func TestHeight(t *testing.T) {
	for _, c := range []struct{ stored, east, north, dx, dy, want int }{
		{100, 4096, 0, 7, 99, 107}, {100, 0, -4096, 99, 7, 93}, // 45 degrees
		{0, 1, 0, 4095, 0, 0}, {0, 1, 0, 4096, 0, 1}, {0, -1, 0, 1, 0, -1}, {0, 1, 0, -4096, 0, -1}, {0, 1, 0, -4097, 0, -2}, // rounded down
		{0, 1, 1, 2048, 2048, 1}, {0, 3, 1, 2047, -2045, 1}, {0, 3, -1, 2045, 2040, 0}, // both products in one sum: 4,096; 4,096; 4,095
		{-5, 32767, 32767, 32760, 32760, -5 + (2*32767*32760)/4096},
	} {
		if got := Height(c.stored, &Slope{c.east, c.north, 50, -60}, 50+c.dx, -60+c.dy); got != c.want {
			t.Errorf("%+v: the height is %d", c, got)
		}
	}
	if Height(17, nil, 1000, 1000) != 17 {
		t.Error("a level plane is not level")
	}
	r := &small().Rooms[1] // up by 1/8 to the east; down by 1/8 to the north
	if f, c := r.FloorAt(1600, 800), r.CeilingAt(1600, 800); f != 64+100 || c != 960-100 {
		t.Errorf("in the corner, the floor is at %d and the ceiling at %d", f, c)
	}
}

func TestContains(t *testing.T) {
	p := &small().Pieces[1] // 0 to 800, -800 to 0
	for _, c := range []struct {
		x, y int64
		in   bool
	}{{400, -400, true}, {0, -400, true}, {800, 0, true}, {0, -800, true}, {-1, -400, false}, {801, -400, false}, {400, 1, false}, {400, -801, false}} {
		if p.Contains(cells.Point{X: c.x, Y: c.y}) != c.in {
			t.Errorf("%d, %d: in the piece is %v", c.x, c.y, !c.in)
		}
	}
}
