// SPDX-License-Identifier: GPL-2.0-or-later

package made_test

import (
	"slices"
	"testing"

	"slipway/internal/build"
	"slipway/internal/made"
	"slipway/internal/mapv7"
)

func convert(t *testing.T) (*build.Episode, []*mapv7.Map) {
	levels := made.Levels()
	if len(levels) != 6 {
		t.Fatalf("%d levels", len(levels))
	}
	e, err := build.Convert(made.GRP(levels...), build.FirstEpisode)
	if err != nil {
		t.Fatal(err)
	}
	return e, levels
}

// measure takes the numbers of a level that made.Largest speaks about, but not its pieces.
func measure(m *mapv7.Map) (v made.Measured) {
	v.Rooms, v.Walls = len(m.Sectors), len(m.Walls)
	sloped := 0
	for _, s := range m.Sectors {
		v.WallsOfOneRoom = max(v.WallsOfOneRoom, int(s.Walls))
		if s.CeilingStat&mapv7.Sloped != 0 && s.CeilingSlope != 0 || s.FloorStat&mapv7.Sloped != 0 && s.FloorSlope != 0 {
			sloped++
		}
	}
	v.SlopedPercent = 100 * sloped / len(m.Sectors)
	low, high := m.Walls[0], m.Walls[0]
	for _, w := range m.Walls {
		low.X, low.Y, high.X, high.Y = min(low.X, w.X), min(low.Y, w.Y), max(high.X, w.X), max(high.Y, w.Y)
		if w.Stat&mapv7.WallSeeThrough != 0 && w.OtherWall >= 0 {
			v.SeeThrough++
		}
	}
	v.Extent = int(max(high.X-low.X, high.Y-low.Y))
	return v
}

// TestValues looks whether the levels are as large as the largest real ones.
func TestValues(t *testing.T) {
	e, levels := convert(t)
	var most made.Measured
	for i, m := range levels {
		v, l, n := measure(m), e.Levels[i], e.Notes[i]
		v.Pieces = len(l.Pieces)
		t.Logf("level %d: %+v; %d objects, %d moving corners, %d changing textures; %d sides show a part of their picture",
			i+1, v, len(l.Objects), len(l.Corners), len(l.Changing), n.Cropped())
		most = made.Measured{Rooms: max(most.Rooms, v.Rooms), Walls: max(most.Walls, v.Walls), Pieces: max(most.Pieces, v.Pieces),
			WallsOfOneRoom: max(most.WallsOfOneRoom, v.WallsOfOneRoom), Extent: max(most.Extent, v.Extent),
			SlopedPercent: max(most.SlopedPercent, v.SlopedPercent), SeeThrough: max(most.SeeThrough, v.SeeThrough)}
		if n.Lost > 0 || n.NoPicture() > 0 {
			t.Errorf("level %d: %d rooms are lost, %d sides have no picture", i+1, n.Lost, n.NoPicture())
		}
	}
	w := made.Largest
	if most.Rooms < w.Rooms || most.Walls < w.Walls || most.Pieces < w.Pieces || most.WallsOfOneRoom < w.WallsOfOneRoom ||
		most.Extent < w.Extent || most.SlopedPercent < w.SlopedPercent || most.SeeThrough < w.SeeThrough {
		t.Errorf("the largest values are %+v, not %+v", most, w)
	}
}

// TestKinds looks whether everything is there that a level can hold and the converter knows.
func TestKinds(t *testing.T) {
	found := map[string]int{}
	add := func(what string, is bool) {
		if found[what] += 0; is {
			found[what]++
		}
	}
	art := map[int16]string{made.Animated: "forwards", made.Backwards: "backwards", made.Swinging: "back and forth",
		made.Odd: "no power of two", made.Tall: "taller than 64", made.Tiny: "one texel"}
	for _, m := range made.Levels() {
		tag := func(room int16) int16 { return m.Sectors[room].LoTag & 0x7FFF }
		pivots := map[int16]bool{}
		for _, p := range m.Sprites {
			if p.Pic == 1 && p.LoTag == 1 {
				pivots[p.HiTag] = true
			}
		}
		inner := make([]int, len(m.Sectors)) // outlines that are holes
		for i, s := range m.Sectors {
			sum := int64(0)
			for k := int(s.FirstWall); k < int(s.FirstWall)+int(s.Walls); k++ {
				w := &m.Walls[k]
				n := &m.Walls[w.Next]
				if sum += int64(w.X)*int64(n.Y) - int64(w.Y)*int64(n.X); int(w.Next) <= k { // it ends
					if sum < 0 {
						inner[i]++
					}
					sum = 0
				}
			}
		}
		walls := map[made.Point]int{}
		for i, s := range m.Sectors {
			ceiling, floor := s.CeilingStat&mapv7.Parallax != 0, s.FloorStat&mapv7.Parallax != 0
			add("room with a sky above", ceiling)
			add("room with a sky below", floor)
			add("room with a sky above and below", ceiling && floor)
			add("room with water", s.LoTag == 1)
			add("room with sloping water", s.LoTag == 1 && s.FloorStat&mapv7.Sloped != 0)
			add("room with a sloping sky", ceiling && s.CeilingStat&mapv7.Sloped != 0)
			add("room that is shut", s.CeilingZ == s.FloorZ)
			add("room with a parting door", s.LoTag == 9 || s.LoTag == 26)
			add("room whose tag has its highest bit", s.LoTag < 0)
			add("door that rises", s.LoTag == 20)
			// outlines
			clear(walls)
			outlines, back := 0, 0
			var beyond []int16
			for k := int(s.FirstWall); k < int(s.FirstWall)+int(s.Walls); k++ {
				w := &m.Walls[k]
				n := &m.Walls[w.Next]
				walls[made.Point{X: w.X, Y: w.Y}]++
				if int(w.Next) <= k {
					outlines++
				}
				if m.Walls[n.Next].X == w.X && m.Walls[n.Next].Y == w.Y {
					back++
				}
				if w.OtherSector >= 0 {
					o := &m.Sectors[w.OtherSector]
					if !slices.Contains(beyond, w.OtherSector) {
						beyond = append(beyond, w.OtherSector)
					}
					add("sky next to a sky", ceiling && o.CeilingStat&mapv7.Parallax != 0 && s.CeilingZ != o.CeilingZ)
					add("sky floor next to a sky floor", floor && o.FloorStat&mapv7.Parallax != 0 && s.FloorZ != o.FloorZ)
				}
			}
			touches := false
			for _, n := range walls {
				touches = touches || n > 1
			}
			add("room with a hole", inner[i] == 1)
			add("room with many holes", inner[i] > 2)
			add("room in two parts", outlines-inner[i] > 1)
			around := len(beyond) == 1 && outlines == inner[i]+1 && inner[beyond[0]] > 0
			add("room inside another one", around && inner[i] == 0)
			// a room that has a hole, and is in the hole of a room that is in a hole too
			add("room with a hole in a hole", inner[i] > 0 && len(beyond) == 2 && inner[beyond[0]] > 0 && inner[beyond[1]] > 0)
			add("room with an animated floor", art[s.FloorPic] == "forwards")
			add("room with a colour swap above", s.CeilingPal == 2 && !ceiling)
			add("outline that touches itself", touches && back == 0)
			add("wall that runs back", back > 0)
			add("room with more than 32 walls", s.Walls > 32)
		}
		for _, w := range m.Walls {
			add("solid wall", w.OtherWall < 0)
			add("mirrored wall", w.Stat&mapv7.WallMirrored != 0)
			add("wall upside down", w.Stat&mapv7.WallFlipped != 0)
			add("wall both ways round", w.Stat&mapv7.WallFlipped != 0 && w.Stat&mapv7.WallMirrored != 0)
			add("solid wall that hangs differently", w.OtherWall < 0 && w.Stat&mapv7.WallAlignBottom != 0)
			add("opening that hangs differently", w.OtherWall >= 0 && w.Stat&mapv7.WallAlignBottom != 0)
			add("opening with the lower part of the other side", w.OtherWall >= 0 && w.Stat&mapv7.WallSwapBottom != 0)
			add("wall with a colour swap", w.Pal == 2)
			add("wall with a swap that changes nothing", w.Pal == 1)
			add("wall with a swap that does not exist", w.Pal == 7)
			add("wall with short texels", w.RepeatX == 255)
			for picture, name := range art {
				add("wall with a picture: "+name, w.Pic == picture)
			}
			if w.OtherWall < 0 {
				continue
			}
			o := &m.Walls[w.OtherWall]
			see := w.Stat&mapv7.WallSeeThrough != 0
			add("see-through wall", see)
			add("see-through wall for one side", see && o.Stat&(mapv7.WallSeeThrough|mapv7.WallOneWay) == 0)
			add("one-way wall", w.Stat&mapv7.WallOneWay != 0 && o.Stat&mapv7.WallOneWay == 0)
			add("one-way wall for both sides", w.Stat&mapv7.WallOneWay != 0 && o.Stat&mapv7.WallOneWay != 0)
			add("glass 503", see && w.OverPic == made.Glass)
			add("glass 510", see && w.OverPic == made.OtherGlass)
			add("glass with two looks", see && w.OverPic == made.Glass && w.Pal != o.Pal)
			add("field 663 without bits", w.OverPic == made.Field && w.Stat == 0)
			add("field 663 with a tag", w.OverPic == made.Field && w.LoTag != 0)
			add("field 230", w.OverPic == made.UnseenField && w.LoTag == 0)
			add("field 230 with a tag", w.OverPic == made.UnseenField && w.LoTag != 0)
			a, b := &m.Sectors[w.OtherSector], &m.Sectors[o.OtherSector]
			add("opening within a room", w.OtherSector == o.OtherSector)
			add("opening between slopes", (a.FloorStat|a.CeilingStat)&(b.FloorStat|b.CeilingStat)&mapv7.Sloped != 0)
		}
		blown := map[int16]bool{}
		for _, p := range m.Sprites {
			s := &m.Sectors[p.Sector]
			if p.Pic == 1 {
				add("sliding door", p.LoTag == 15 && tag(p.Sector) == 25)
				add("pair of sliding doors", p.LoTag == 15 && p.HiTag != 0)
				add("swinging door", p.LoTag == 11 && tag(p.Sector) == 23)
				add("swinging door, the other way", p.LoTag == 11 && p.Angle >= 1024)
				add("stretching room", p.LoTag == 20 && tag(p.Sector) == 27)
				add("turning platform", p.LoTag == 0 && tag(p.Sector) == 30 && pivots[p.HiTag])
				add("room that turns for ever", p.LoTag == 0 && tag(p.Sector) != 30 && pivots[p.HiTag])
				add("train", p.LoTag == 30 && tag(p.Sector) == 31)
				if p.LoTag == 13 {
					blown[p.Sector] = true
					add("blown room", s.CeilingStat&mapv7.Parallax == 0 && p.Angle != 512)
					add("blown room, only one plane", p.Angle == 512)
					add("blown room under a sky", s.CeilingStat&mapv7.Parallax != 0)
				}
				continue
			}
			if p.Pic <= 10 {
				continue
			}
			flat := p.Stat&mapv7.SpriteOnWall != 0
			add("object that faces the viewer", p.Stat&(mapv7.SpriteOnWall|mapv7.SpriteOnFloor) == 0)
			add("flat object seen from one side", flat && p.Stat&mapv7.SpriteOneSided != 0)
			add("flat object seen from both sides", flat && p.Stat&mapv7.SpriteOneSided == 0)
			add("object on the floor", p.Stat&mapv7.SpriteOnFloor != 0)
			add("object that nobody sees", p.Stat&mapv7.SpriteInvisible != 0)
			add("object without a size", p.RepeatX == 0)
			for name, bit := range map[string]uint16{"mirrored": mapv7.SpriteMirrored, "upside down": mapv7.SpriteFlipped,
				"centred": mapv7.SpriteCentred, "that blocks": mapv7.SpriteBlocks, "that blocks shots": mapv7.SpriteBlocksShots} {
				add("object "+name, !flat && p.Stat&bit != 0)
				if name != "that blocks shots" {
					add("flat object "+name, flat && p.Stat&bit != 0)
				}
			}
			add("huge object", p.RepeatX == 255 && p.RepeatY == 255)
			add("tiny object", p.RepeatX == 1 && p.RepeatY == 1)
			add("object of one texel", p.Pic == made.Tiny)
			add("object whose picture is moved", p.Pic == made.Shifted)
			add("object with a colour swap", p.Pal == 2)
			add("object that is moved up or down", p.OffsetY != 0)
		}
		for _, w := range m.Walls {
			if w.OtherSector >= 0 {
				add("blown room next to a blown room", blown[w.OtherSector] && blown[m.Walls[w.OtherWall].OtherSector])
			}
		}
	}
	for what, n := range found {
		if n == 0 {
			t.Errorf("no level has a %s", what)
		}
	}
	t.Logf("%d kinds: %v", len(found), found)
}
