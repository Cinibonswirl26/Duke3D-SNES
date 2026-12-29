// SPDX-License-Identifier: GPL-2.0-or-later

package made

import "slipway/internal/mapv7"

// Levels makes the six test levels.
func Levels() []*mapv7.Map {
	return []*mapv7.Map{
		Small(),  // a first look when something is broken
		Doors(),  // walls that move
		Shapes(), // outlines, slopes, skies
		Looks(),  // pictures, panes, rooms that are blown open, objects
		Crowds(), // too much for one view, see Sights
		Town(),   // as large as the largest real levels, see Largest
	}
}

// Small is a level with a bit of everything that is simple: two rooms with a pillar, a grating
// between them, a crate, a poster.
func Small() *mapv7.Map {
	m := &Maker{}
	hall := m.Room(-16384, 0, Point{0, 0}, Point{4096, 0}, Point{4096, 1024}, Point{4096, 2048}, Point{4096, 4096}, Point{0, 4096})
	hall.Hole(Reversed(Rectangle(1024, 1024, 1536, 1536))...)
	side := m.Room(-12288, -2048, Rectangle(4096, 1024, 6144, 2048)...)
	side.Outlines[0][3].Stat, side.Outlines[0][3].OverPic = mapv7.WallSeeThrough|mapv7.WallBlocks, Grating
	m.Object(hall, 3000, 3000, 0, Crate).Stat = mapv7.SpriteBlocks
	p := m.Object(hall, 16, 2048, -6000, Poster)
	p.Stat = mapv7.SpriteOnWall | mapv7.SpriteOneSided | mapv7.SpriteCentred
	m.Start = mapv7.Header{X: 512, Y: 3072, Z: -9728, Sector: int16(hall.Number())}
	return m.Map()
}
