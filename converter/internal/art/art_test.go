// SPDX-License-Identifier: GPL-2.0-or-later
package art

import (
	"reflect"
	"testing"

	"slipway/internal/damage"
	"slipway/internal/grp"
)

func sample() ([]*Tile, []byte) {
	tiles := []*Tile{
		{W: 2, H: 3, Pixels: []byte{1, 2, 3, 4, 5, 6}, Frames: 4, Kind: Backward, Speed: 3, X: -5, Y: 7},
		{},
		{W: 8, H: 8, Pixels: make([]byte, 64)},
	}
	return tiles, Write(10, tiles)
}

func TestRead(t *testing.T) {
	want, data := sample()
	got := map[int]*Tile{}
	if err := Read(data, got); err != nil {
		t.Fatal(err)
	}
	for i, tile := range want {
		if !reflect.DeepEqual(got[10+i], tile) {
			t.Errorf("picture %d is %+v, not %+v", 10+i, got[10+i], tile)
		}
	}
	if got[10].At(1, 0) != 4 {
		t.Error("the columns are mixed up")
	}
}

func TestReadAll(t *testing.T) {
	one := []*Tile{{W: 1, H: 1, Pixels: []byte{9}}}
	a, _ := grp.Read(grp.Write([]grp.File{{Name: "TILES001.ART", Data: Write(256, one)}, {Name: "TILES000.ART", Data: Write(0, one)},
		{Name: "TILES003.ART", Data: Write(768, one)}}))
	tiles, err := ReadAll(a)
	if err != nil || len(tiles) != 2 || tiles[256] == nil {
		t.Errorf("read %d pictures, %v", len(tiles), err)
	}
	if _, err := ReadAll(&grp.Archive{}); err == nil {
		t.Error("no error without pictures")
	}
}

func TestDamaged(t *testing.T) {
	_, data := sample()
	damage.Run(t, data, func(b []byte) { Read(b, map[int]*Tile{}) })
}

func FuzzRead(f *testing.F) {
	_, data := sample()
	f.Add(data)
	f.Fuzz(func(t *testing.T, b []byte) { Read(b, map[int]*Tile{}) })
}
