// SPDX-License-Identifier: GPL-2.0-or-later

package build

import (
	"os"
	"testing"

	"slipway/internal/grp"
	"slipway/internal/mapv7"
	"slipway/internal/rom"
)

// realGRP returns the GRP that SLIPWAY_GRP names. Tests with it print counts only.
func realGRP(t *testing.T) []byte {
	path := os.Getenv("SLIPWAY_GRP")
	if path == "" {
		t.Skip("SLIPWAY_GRP is not set")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestRealShapes(t *testing.T) {
	a, err := grp.Read(realGRP(t))
	if err != nil {
		t.Fatal(err)
	}
	for i, name := range FirstEpisode {
		m, err := mapv7.Read(a.Get(name))
		if err != nil {
			t.Fatal(err)
		}
		s := split(m)
		pieces, sides, most := 0, 0, 0
		for _, r := range s.rings {
			pieces += len(r)
			for _, p := range r {
				sides, most = sides+len(p), max(most, len(p))
			}
		}
		t.Logf("level %d: %d rooms, %d pieces, %.1f sides, most %d; empty rooms %d, lost %d; movers that work %v, stuck %v",
			i+1, len(m.Sectors), pieces, float64(sides)/float64(pieces), most, len(s.empty), len(s.lost), count(s.moves), count(s.stuck))
		for _, e := range s.lost {
			t.Error(e)
		}
	}
}

func TestRealLevels(t *testing.T) {
	e, err := Convert(realGRP(t), FirstEpisode)
	if err != nil {
		t.Fatal(err)
	}
	walls, objects := e.Store.Textures()
	n, part := e.Store.Replaced()
	t.Logf("%d textures of walls, %d of objects with %d pictures; %d are not shown, on %.1f%% of all wall",
		walls, objects, e.Store.Pictures(), n, float64(part)/10)
	if walls > WallTextures || objects > ObjectTextures {
		t.Error("too many textures")
	}
	image, sum := rom.New(40, 24), 0
	for i, l := range e.Levels {
		_, size, err := l.Write(image)
		if err != nil {
			t.Error(err)
		}
		sum += size.Total()
		t.Logf("level %d: %.1f KB, %+v, %+v", i+1, float64(size.Total())/1024, size, *e.Notes[i])
	}
	t.Logf("all: %.1f KB", float64(sum)/1024)
	if sum > LevelBytes {
		t.Error("the levels are too large")
	}
}
