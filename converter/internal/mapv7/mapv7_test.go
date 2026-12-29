// SPDX-License-Identifier: GPL-2.0-or-later
package mapv7

import (
	"reflect"
	"testing"
	"unsafe"

	"slipway/internal/damage"
)

// Two square rooms side by side.
func sample() *Map {
	m := &Map{Header: Header{Version: 7, X: 512, Y: 512, Z: -8192, Angle: 512}}
	for r := range int32(2) {
		m.Sectors = append(m.Sectors, Sector{FirstWall: int16(4 * r), Walls: 4, CeilingZ: -32768, CeilingStat: Parallax, FloorShade: -3})
		for i, c := range [][2]int32{{0, 0}, {1024, 0}, {1024, 1024}, {0, 1024}} {
			m.Walls = append(m.Walls, Wall{X: c[0] + 1024*r, Y: c[1], Next: int16(4*r + int32(i+1)%4), OtherWall: -1, OtherSector: -1, Pic: 5, RepeatX: 8, RepeatY: 8})
		}
	}
	m.Walls[1].OtherWall, m.Walls[1].OtherSector = 7, 1
	m.Walls[7].OtherWall, m.Walls[7].OtherSector = 1, 0
	m.Sprites = []Sprite{{X: 100, Y: 200, Z: -300, Stat: SpriteBlocks, Pic: 9, Clip: 32, RepeatX: 64, RepeatY: 32, OffsetX: -1, Sector: 1, Angle: 1024, HiTag: 4}}
	return m
}

func TestRead(t *testing.T) {
	m, err := Read(sample().Write())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(m, sample()) {
		t.Error("written and read again, the level differs")
	}
	if n := len(sample().Write()); n != 20+2+2*40+2+8*32+2+44 {
		t.Errorf("the level has %d bytes", n)
	}
	// where the fields lie, by hand from docs/input-formats.md
	b := sample().Write()
	if b[22+28] != 0xFD || b[22+80+2+32+10] != 7 || b[22+80+2+256+2+20] != 64 || b[22+80+2+256+2+28+1] != 4 {
		t.Error("a field lies in the wrong place")
	}
	if unsafe.Sizeof(Sector{}) != 40 || unsafe.Sizeof(Wall{}) != 32 || unsafe.Sizeof(Sprite{}) != 44 {
		t.Error("a record has the wrong size")
	}
}

func TestBad(t *testing.T) {
	for name, spoil := range map[string]func(*Map){
		"version":                func(m *Map) { m.Version = 8 },
		"start in no room":       func(m *Map) { m.Sector = 2 },
		"room without walls":     func(m *Map) { m.Sectors[1].Walls = 0 },
		"wall in two rooms":      func(m *Map) { m.Sectors[1].FirstWall = 3 },
		"wall in no room":        func(m *Map) { m.Sectors[1].Walls = 3 },
		"wall goes elsewhere":    func(m *Map) { m.Walls[2].Next = 5 },
		"wall to nowhere":        func(m *Map) { m.Walls[2].Next = -1 },
		"other wall alone":       func(m *Map) { m.Walls[1].OtherSector = -1 },
		"other wall out of room": func(m *Map) { m.Walls[1].OtherWall = 2 },
		"object in no room":      func(m *Map) { m.Sprites[0].Sector = -1 },
	} {
		m := sample()
		spoil(m)
		if _, err := Read(m.Write()); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	good := sample().Write()
	for n := range good {
		if _, err := Read(good[:n]); err == nil {
			t.Fatalf("no error after %d of %d bytes", n, len(good))
		}
	}
}

func TestDamaged(t *testing.T) { damage.Run(t, sample().Write(), func(b []byte) { Read(b) }) }

func FuzzRead(f *testing.F) {
	f.Add(sample().Write())
	f.Fuzz(func(t *testing.T, b []byte) { Read(b) })
}
