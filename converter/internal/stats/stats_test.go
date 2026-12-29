// SPDX-License-Identifier: GPL-2.0-or-later

package stats

import (
	"slices"
	"strings"
	"testing"

	"slipway/internal/build"
	"slipway/internal/level"
	"slipway/internal/made"
)

// TestCount counts a level by hand: two rooms, 14 walls, a crate and a poster.
func TestCount(t *testing.T) {
	e := convert(t, made.Small(), made.Small())
	r, err := Count(e)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Levels) != 2 || r.Over() != nil {
		t.Fatalf("%d levels, over: %v", len(r.Levels), r.Over())
	}
	for i, l := range r.Levels {
		if l.Name != []string{"E1L1", "E1L2"}[i] || l.Rooms != 2 || l.Walls != 14 || l.Found != 2 || l.Objects != 2 {
			t.Errorf("%+v", l)
		}
		cuts, sides := 0, 0
		for _, p := range e.Levels[i].Pieces {
			for _, s := range p.Sides {
				sides++
				if s.Kind == level.Cut {
					cuts++
				}
			}
		}
		if l.Pieces != len(e.Levels[i].Pieces) || l.Sides != sides || cuts == 0 {
			t.Errorf("%d pieces with %d sides, %d of them cuts", l.Pieces, l.Sides, cuts)
		}
		// docs/formats.md tells how long each record is
		if s := l.Size; s.Rooms != 8*2 || s.Planes != 4*2 || s.Pieces != 8*l.Pieces || s.Sides != 12*sides-6*cuts || s.Objects != 16*2 {
			t.Errorf("%+v", s)
		}
	}
	if want := r.Levels[0].Size.Total() + r.Levels[1].Size.Total(); r.Geometry != want {
		t.Errorf("all levels take %d bytes, not %d", r.Geometry, want)
	}
	if r.Pictures != 2 || r.Table != 8 { // only the crate faces the viewer
		t.Errorf("%d pictures of objects, a table of %d bytes", r.Pictures, r.Table)
	}
}

func TestOver(t *testing.T) {
	const walls, objects, most = build.WallTextures, build.ObjectTextures, build.LevelBytes
	for _, c := range []struct {
		r    Report
		want []string
	}{
		{Report{}, nil},
		{Report{Walls: walls, Objects: objects, Geometry: most}, nil},
		{Report{Walls: walls + 1}, []string{"textures of walls: 225, but there is room for 224. That is 4 KB too much"}},
		{Report{Objects: objects + 3}, []string{"textures of objects: 47, but there is room for 44. That is 12 KB too much"}},
		{Report{Geometry: most + 1}, []string{"level geometry: 384.1 KB, but there is room for 384 KB. That is 0.1 KB too much"}},
		{Report{Geometry: most + 10<<10, Scattered: true}, []string{"level geometry: 394.0 KB, but there is room for 384 KB. That is 10.0 KB too much"}},
		{Report{Geometry: most - 1024, Scattered: true}, []string{"level geometry: 383.0 KB of 384 KB, but its tables do not fit into 12 banks of 32 KB"}},
		{Report{Walls: walls + 2, Geometry: 2 * most}, []string{"textures of walls: 226, but there is room for 224. That is 8 KB too much",
			"level geometry: 768.0 KB, but there is room for 384 KB. That is 384.0 KB too much"}},
	} {
		if got := c.r.Over(); !slices.Equal(got, c.want) {
			t.Errorf("%q\nnot %q", got, c.want)
		}
	}
}

// TestScattered: tables that cannot be cut waste the end of their banks.
func TestScattered(t *testing.T) {
	e := convert(t, made.Small())
	big := *e.Levels[0]
	big.Objects = make([]level.Object, 1100) // 17,600 bytes, so that a bank holds one such table
	names, maps, notes := e.Names, e.Maps, e.Notes
	e.Names, e.Maps, e.Notes, e.Levels = nil, nil, nil, nil
	for range 13 {
		e.Names, e.Maps, e.Notes = append(e.Names, names[0]), append(e.Maps, maps[0]), append(e.Notes, notes[0])
		e.Levels = append(e.Levels, &big)
	}
	r, err := Count(e)
	if err != nil {
		t.Fatal(err)
	}
	if r.Geometry > build.LevelBytes || !r.Scattered {
		t.Errorf("%d bytes, scattered: %v", r.Geometry, r.Scattered)
	}
	e.Levels, e.Names = e.Levels[:12], e.Names[:12]
	if r, err := Count(e); err != nil || r.Scattered {
		t.Errorf("12 levels do not fit: %v", err)
	}
	big.Objects = make([]level.Object, 2048) // a whole bank fits, one more does not
	if _, err := Count(e); err != nil {
		t.Error(err)
	}
	big.Objects = make([]level.Object, 2049)
	if _, err := Count(e); err == nil || !strings.HasPrefix(err.Error(), "E1L1.MAP: one of its tables is larger than a ROM bank of 32 KB") {
		t.Errorf("a table that is too large: %v", err)
	}
}

// TestPrint shows numbers that do not come up in the levels made by rules.
func TestPrint(t *testing.T) {
	r := Report{Walls: 230, Objects: 1, Pictures: 3, Replaced: 101, ReplacedPart: 9, Geometry: 385 << 10, Table: 1025,
		Levels: []Level{
			{Name: "E1L1", Notes: &build.Notes{Moves: map[string]int{"train": 2}, Stuck: map[string]int{"train": 11, "parting door": 1},
				StuckRooms: []int{0, 7, 101, 102, 103, 104, 105, 106, 107, 108, 109, 110}},
				Size: level.Size{Rooms: 1, Planes: 1024, Slopes: 1024, Pieces: 3 << 10, Sides: 4 << 10, Looks: 5 << 10,
					Objects: 6 << 10, Lists: 7 << 10, Corners: 8 << 10, Changing: 9 << 10}},
			{Name: "E1L2", Notes: &build.Notes{Moves: map[string]int{"swinging door": 4}}},
		}}
	var out strings.Builder
	r.Print(&out)
	for _, line := range []string{
		"Level data, KB                   E1L1  E1L2   all",
		"Rooms                             0.1   0.0   0.1",
		"Planes and slopes                 2.0   0.0   2.0",
		"Pieces                            3.0   0.0   3.0",
		"Sides                             4.0   0.0   4.0",
		"Looks of walls                    5.0   0.0   5.0",
		"Objects                           6.0   0.0   6.0",
		"Lists of objects                  7.0   0.0   7.0",
		"Moving corners                    8.0   0.0   8.0",
		"Changing textures                 9.0   0.0   9.0",
		"All, with 64 bytes of header     44.1   0.1  44.2",
		"Moving walls: work, stuck        E1L1  E1L2   all",
		"Parting door                      0,1   0,0   0,1",
		"Swinging door                     0,0   4,0   4,0",
		"Train                            2,11   0,0  2,11",
		"All                              2,12   4,0  6,12",
		"Where one is stuck, the ceiling or floor moves instead. Halves of a door count.",
		"E1L1, stuck in the rooms 0, 7, 101, 102, 103, 104, 105, 106, 107, 108, 109,",
		"      110",
		"Textures of walls: 230 kept, with all pictures of animations. 101 more are shown",
		"by a similar one, on 0.9% of all wall.",
		"Textures of objects: 1, with 3 pictures.",
		"Textures of walls                 920.0     896   -24.0",
		"Textures of placed objects          4.0     176   172.0",
		"Level geometry                    385.0     384    -1.0",
		"The engine's tables will hold 1.1 KB for the pictures of objects.",
	} {
		if !strings.Contains(out.String(), "\n"+line+"\n") {
			t.Errorf("%q is missing in\n%s", line, out.String())
		}
	}
}

// TestKinds: the kinds of movers stand in the order of the alphabet, not in that of a Go map.
func TestKinds(t *testing.T) {
	r := Report{Levels: []Level{{Name: "E1L1", Notes: &build.Notes{Moves: map[string]int{"e": 1, "b": 1, "d": 1}, Stuck: map[string]int{"a": 1, "c": 1}}}}}
	var out strings.Builder
	r.printMovers(&out)
	var got []byte
	for _, line := range strings.Split(out.String(), "\n")[2:7] {
		got = append(got, line[0])
	}
	if string(got) != "ABCDE" {
		t.Errorf("%s", got)
	}
}

// TestNotes: every number of the converter's notes has a line of its own.
func TestNotes(t *testing.T) {
	n := &build.Notes{Empty: 101, Lost: 102, Outside: 103, OnFloor: 104, Hidden: 105, Endless: 106, Panes: 107,
		Unseen: 108, Unswitched: 109, Blown: 110, Roofed: 111, Fences: 120}
	r := Report{Levels: []Level{{Name: "E1L1", Notes: n, Rooms: 112, Walls: 113, Found: 114, Pieces: 115, Sides: 116,
		Objects: 117, Corners: 118, Changing: 119}}}
	var out strings.Builder
	r.Print(&out)
	for _, line := range []string{
		"  without area                    101   101",
		"  that cannot be cut              102   102",
		"Outside of all rooms              103   103",
		"Flat on the floor                 104   104",
		"Only the game sees them           105   105",
		"Turning for ever: stand still     106   106",
		"Sides with glass or a field       107   107",
		"Sides with an unseen field        108   108",
		"  that a switch should remove     109   109",
		"Blown open: start shut            110   110",
		"  with a ceiling for their sky    111   111",
		"Walls within a room: left out     120   120",
		"Rooms (up to 640)                 112   112",
		"Walls                             113   113",
		"Objects                           114   114",
		"Convex pieces (up to 2047)        115   115",
		"Sides of pieces                   116   116",
		"Objects (up to 2047)              117   117",
		"Moving corners (up to 256)        118   118",
		"Changing textures (up to 256)     119   119",
	} {
		if !strings.Contains(out.String(), "\n"+line+"\n") {
			t.Errorf("%q is missing in\n%s", line, out.String())
		}
	}
}

func TestShare(t *testing.T) {
	for _, c := range []struct {
		n, of int
		want  string
	}{{0, 0, "-"}, {0, 7, "0.00"}, {1, 1000, "0.10"}, {1, 3, "33.3"}, {9994, 100000, "9.99"}, {9995, 100000, "10.0"},
		{99999, 100000, "99.9"}, {5, 5, "100"}} {
		if got := share(c.n, c.of); got != c.want {
			t.Errorf("%d of %d: %s, not %s", c.n, c.of, got, c.want)
		}
	}
}
