// SPDX-License-Identifier: GPL-2.0-or-later

// Package stats counts what the levels of a player's game file become, and what the views into them
// cost. It gives out numbers only, never anything that the file holds.
package stats

import (
	"fmt"
	"strings"

	"slipway/internal/build"
	"slipway/internal/level"
	"slipway/internal/pictures"
	"slipway/internal/rom"
)

const (
	textureKB  = pictures.Side * pictures.Side >> 10
	levelBanks = build.LevelBytes / rom.BankSize
)

// Level is what became of one level.
type Level struct {
	Name         string // E1L1
	Walls, Found int    // walls and objects of the player's level
	Rooms        int    // of both
	Pieces       int    // these and the following of ours
	Sides        int
	Objects      int
	Corners      int
	Changing     int
	Size         level.Size
	Notes        *build.Notes
}

// Report is what became of all levels.
type Report struct {
	Levels         []Level
	Walls, Objects int   // textures that are stored
	Pictures       int   // of objects, on their textures
	Table          int   // bytes of the table of the pictures that face the viewer
	Replaced       int   // textures of walls that are shown by a similar one
	ReplacedPart   int64 // on how much of all wall, in thousandths
	Geometry       int   // bytes of all levels
	Scattered      bool  // the levels are small enough, but do not fit into the banks set aside
}

// Count counts everything but the views.
func Count(e *build.Episode) (*Report, error) {
	r := &Report{}
	r.Walls, r.Objects = e.Store.Textures()
	r.Pictures = e.Store.Pictures()
	r.Table = len(e.Store.Table(build.FirstTexture))
	r.Replaced, r.ReplacedPart = e.Store.Replaced()
	together := rom.New(0, levelBanks)
	for i, l := range e.Levels {
		m := e.Maps[i]
		_, size, err := l.Write(rom.New(0, 64)) // more than any level can need
		if err != nil {
			return nil, fmt.Errorf("%s: one of its tables is larger than a ROM bank of 32 KB: %w", e.Names[i], err)
		}
		if _, _, err := l.Write(together); err != nil {
			r.Scattered = true
		}
		n := Level{Name: levelName(e, i), Walls: len(m.Walls), Found: len(m.Sprites), Rooms: len(l.Rooms), Pieces: len(l.Pieces),
			Objects: len(l.Objects), Corners: len(l.Corners), Changing: len(l.Changing), Size: size, Notes: e.Notes[i]}
		for _, p := range l.Pieces {
			n.Sides += len(p.Sides)
		}
		r.Levels = append(r.Levels, n)
		r.Geometry += size.Total()
	}
	return r, nil
}

func levelName(e *build.Episode, i int) string { return strings.TrimSuffix(e.Names[i], ".MAP") }

// Over names everything that is larger than what is set aside for it, and by how much.
func (r *Report) Over() (out []string) {
	textures := func(what string, n, most int) {
		if n > most {
			out = append(out, fmt.Sprintf("%s: %d, but there is room for %d. That is %d KB too much", what, n, most, (n-most)*textureKB))
		}
	}
	textures("textures of walls", r.Walls, build.WallTextures)
	textures("textures of objects", r.Objects, build.ObjectTextures)
	if n := r.Geometry - build.LevelBytes; n > 0 {
		out = append(out, fmt.Sprintf("level geometry: %s KB, but there is room for %d KB. That is %s KB too much",
			kb(r.Geometry), build.LevelBytes>>10, kb(n)))
	} else if r.Scattered {
		out = append(out, fmt.Sprintf("level geometry: %s KB of %d KB, but its tables do not fit into %d banks of 32 KB",
			kb(r.Geometry), build.LevelBytes>>10, levelBanks))
	}
	return out
}

// kb writes a number of bytes in KB, rounded up, so that nothing looks smaller than it is.
func kb(bytes int) string {
	tenths := (bytes*10 + 1023) >> 10
	return fmt.Sprintf("%d.%d", tenths/10, tenths%10)
}
