// SPDX-License-Identifier: GPL-2.0-or-later

package build

import (
	"fmt"
	"math"
	"slices"
	"testing"

	"slipway/internal/cells"
	"slipway/internal/level"
	"slipway/internal/made"
	"slipway/internal/mapv7"
	"slipway/internal/pictures"
)

// What can be seen above and below an opening has a texture, and nothing else has.
func TestPartsOfOpenings(t *testing.T) {
	e, all := convertMade(t)
	counts := map[string]int{}
	moves := []int16{18, 20, 21} // lifts and doors that go up or down
	for _, c := range all {
		special := func(room int) bool {
			return c.Sectors[room].LoTag > 3 || slices.ContainsFunc(c.Sprites, func(p mapv7.Sprite) bool {
				return p.Pic == effectObject && int(p.Sector) == room
			})
		}
		for _, s := range c.sides() {
			w := &c.Walls[s.wall]
			if s.Next == level.None {
				continue
			}
			from, to := c.Pieces[s.piece].Room, c.Pieces[s.Next].Room
			r, o := &c.Rooms[from], &c.Rooms[to]
			rises := slices.Contains(moves, c.Sectors[from].LoTag) || slices.Contains(moves, c.Sectors[to].LoTag)
			p := &c.Pieces[s.piece]
			next := p.Sides[(slices.IndexFunc(p.Sides, func(q level.Side) bool { return q.At == s.At })+1)%len(p.Sides)].At
			for i, sky := range []uint8{level.SkyCeiling, level.SkyFloor} {
				want := rises
				if r.Flags&o.Flags&sky == 0 {
					for _, at := range []cells.Point{s.At, next} {
						d := r.CeilingAt(int(at.X), int(at.Y)) - o.CeilingAt(int(at.X), int(at.Y))
						if i == 1 {
							d = o.FloorAt(int(at.X), int(at.Y)) - r.FloorAt(int(at.X), int(at.Y))
						}
						want = want || d > 1
					}
				}
				painted := w
				if i == 1 && w.Stat&mapv7.WallSwapBottom != 0 {
					painted = &c.Walls[w.OtherWall]
				}
				name := []string{"above", "below"}[i]
				if has := s.Look[i].Scale != 0; want && !has && e.Store.Tile(int(painted.Pic)) != nil {
					t.Errorf("level %d: wall %d from room %d to %d has nothing %s", c.number, s.wall, from, to, name)
				} else if has && !want && !special(from) && !special(to) {
					t.Errorf("level %d: wall %d from room %d to %d has something %s that is never seen", c.number, s.wall, from, to, name)
				}
				if want {
					counts[name]++
					if rises {
						counts[name+", moving"]++
					}
				}
			}
			if s.SameLight != (w.HiTag == 1) {
				t.Errorf("level %d: wall %d keeps its light: %v", c.number, s.wall, s.SameLight)
			}
		}
	}
	t.Log(counts)
	for _, name := range []string{"above", "below", "above, moving", "below, moving"} {
		if counts[name] < 10 {
			t.Errorf("%d openings with something %s", counts[name], name)
		}
	}
}

// Two equal rooms side by side show nothing above and below their opening, unless a tag or an effect
// moves one of them up or down.
func TestPartsOfRisingRooms(t *testing.T) {
	type try struct {
		tag, effect int16
		sky         bool
		want        bool
	}
	var tries []try
	for _, sky := range []bool{false, true} {
		for _, tag := range []int16{15, 16, 17, 18, 19, 20, 21, 22} {
			tries = append(tries, try{tag, 0, sky, true}, try{tag | -32768, 0, sky, true})
		}
		for _, effect := range []int16{effectBlast, 17, 18, 19, 21, 22, 25, 29, 31, 32} {
			tries = append(tries, try{0, effect, sky, true})
		}
		for _, tag := range []int16{1, 2, 3, 10000, 32767} {
			tries = append(tries, try{tag, 0, sky, false})
		}
		for _, effect := range []int16{3, 4, 7, 8, 9, 10, 12} {
			tries = append(tries, try{0, effect, sky, false})
		}
	}
	for _, x := range tries {
		name := fmt.Sprintf("tag %d, effect %d, sky %v", x.tag, x.effect, x.sky)
		c := convertHall(t, func(m *made.Maker) {
			a := m.Room(-14336, 0, made.Rectangle(0, 0, 2048, 2048)...)
			b := m.Room(-14336, 0, made.Rectangle(2048, 0, 4096, 2048)...)
			b.LoTag = x.tag
			if x.sky {
				a.CeilingStat, b.CeilingStat = mapv7.Parallax, mapv7.Parallax
			}
			if x.effect != 0 {
				z := int32(0)
				if x.effect == effectBlast {
					z = -14336
				}
				m.Effect(b, 3072, 1024, z, x.effect, 0)
			}
			m.Begin(a, 1024, 1024, 0)
		})
		n := 0
		for _, s := range c.sides() {
			if s.Next == level.None {
				continue
			}
			n++
			for i := range 2 {
				if (s.Look[i].Scale != 0) != x.want {
					t.Errorf("%s: part %d is there: %v", name, i, !x.want)
				}
			}
		}
		if n != 2 {
			t.Errorf("%s: %d openings", name, n)
		}
	}
}

// Along a side there are never more than 2 texels per unit, wherever its corners move to.
func TestDensityAlongSides(t *testing.T) {
	_, all := convertMade(t)
	for _, c := range all {
		n, k := 0, 0
		for _, rings := range c.shape.rings {
			for _, ring := range rings {
				for i, e := range ring {
					s := &c.Pieces[k].Sides[i]
					if s.Along == 0 || e.Wall == cells.Cut {
						continue
					}
					n++
					for at := range e.From {
						units := math.Hypot(float64(e.From[at].X-e.To[at].X), float64(e.From[at].Y-e.To[at].Y)) / 8
						if texels := math.Abs(float64(s.Along)) / 16; texels > 2*units+.5 {
							t.Errorf("level %d, wall %d: %.1f texels on %.1f units", c.number, c.shape.segments[e.Wall].wall, texels, units)
						}
					}
				}
				k++
			}
		}
		if n < 10 {
			t.Errorf("level %d: %d sides", c.number, n)
		}
	}
}

// The picture of a wall is 8 x repeat texels long. A texture holds it as wide as a power of two, so there
// can be more or fewer of its texels.
func TestTexelsAlongWall(t *testing.T) {
	const long = 4096 // 256 units, so that none of these is too dense
	for _, x := range []struct {
		picture     int16
		wide, power float64
	}{{made.Bricks, 64, 64}, {made.Tall, 32, 32}, {made.Odd, 48, 64}, {made.Shifted, 20, 16}, {made.Large, 100, 64}, {made.Poster, 40, 32}} {
		for _, repeat := range []uint8{9, 24} {
			for _, pan := range []uint8{0, 20} {
				c := convertHall(t, func(m *made.Maker) {
					r := m.Room(-16384, 0, made.Rectangle(0, 0, long, long)...)
					m.Begin(r, 1024, 1024, 0)
					w := &r.Outlines[0][1]
					w.Pic, w.RepeatX, w.PanX = x.picture, repeat, pan
				})
				for _, s := range c.sides() {
					if s.wall != 1 {
						continue
					}
					if got, want := float64(s.Along)/16, 8*float64(repeat)*x.power/x.wide; math.Abs(got-want) > 1./16 {
						t.Errorf("picture %d, repeat %d: %.2f texels, not %.2f", x.picture, repeat, got, want)
					}
					if got, want := float64(s.Across)/4, math.Mod(float64(pan)*x.power/x.wide, 64); math.Abs(got-want) > 1./4 {
						t.Errorf("picture %d, shifted by %d: it begins at texel %.2f, not %.2f", x.picture, pan, got, want)
					}
				}
			}
		}
	}
}

// A picture that is made wider has more texels along the longest walls than the format can tell. Then a side
// shows a part of it, or gets a texture that is half as wide.
func TestLongWallOfWidePicture(t *testing.T) {
	for _, x := range []struct {
		repeat uint8 // a picture has 8 texels for each; this one gets 4/3 as many
		along  int   // 1/16 texel
	}{{191, 191 * 8 * 16 * 4 / 3}, {192, 32767}, {239, 32767}, {240, 240 * 8 * 16 * 2 / 3}, {255, 255 * 8 * 16 * 2 / 3}} {
		c := convertHall(t, func(m *made.Maker) {
			r := m.Room(-16384, 0, made.Rectangle(0, 0, 40000, 4096)...)
			m.Begin(r, 1024, 1024, 0)
			r.Outlines[0][0].Pic, r.Outlines[0][0].RepeatX = made.Odd, x.repeat
		})
		for _, s := range c.sides() {
			if s.wall == 0 && s.Along != x.along {
				t.Errorf("repeat %d: %d/16 texels, not %d", x.repeat, s.Along, x.along)
			}
		}
	}
}

// A side shows only a part of its picture if there are a few texels too many on it, or if it is short.
// Otherwise it gets a texture that is half as wide. The notes count the former.
func TestCroppedSides(t *testing.T) {
	for _, x := range []struct {
		long   int32
		repeat uint8 // a picture has 8 texels for each
		texels int
		notes  int
	}{
		{4096, 64, 512, 0}, {4096, 65, 512, 1}, {4096, 80, 512, 1}, {4096, 81, 324, 0}, {4096, 255, 510, 0},
		{128, 2, 16, 0}, {128, 3, 16, 1}, {128, 40, 16, 1}, {144, 3, 12, 0},
	} {
		for walls := 1; walls <= 3; walls += 2 {
			c := convertHall(t, func(m *made.Maker) {
				r := m.Room(-16384, 0, made.Rectangle(0, 0, x.long, x.long)...)
				m.Begin(r, x.long/2, x.long/2, 0)
				for i := range r.Outlines[0] {
					if r.Outlines[0][i].RepeatX = 1; i < walls {
						r.Outlines[0][i].RepeatX = x.repeat
					}
				}
			})
			if got := c.sides()[0].Along; got != 16*x.texels || c.Cropped() != walls*x.notes {
				t.Errorf("repeat %d on %d steps: %d/16 texels, and %d of %d sides are cropped", x.repeat, x.long, got, c.Cropped(), walls)
			}
		}
	}
}

// The notes count the parts of walls whose picture is missing. What nobody sees does not count.
func TestPartsWithoutPicture(t *testing.T) {
	const missing = 299
	for _, x := range []struct {
		name   string
		change func(solid, front, back *mapv7.Wall)
		want   int
	}{
		{"none", func(solid, front, back *mapv7.Wall) {}, 0},
		{"a solid wall", func(solid, front, back *mapv7.Wall) { solid.Pic = missing }, 1},
		{"above and below", func(solid, front, back *mapv7.Wall) { front.Pic = missing }, 2},
		{"above; below, the other side's is seen", func(solid, front, back *mapv7.Wall) { front.Pic, front.Stat = missing, mapv7.WallSwapBottom }, 1},
		{"the side from which nothing is seen", func(solid, front, back *mapv7.Wall) { back.Pic = missing }, 0},
		{"a grating", func(solid, front, back *mapv7.Wall) { back.OverPic, back.Stat = missing, mapv7.WallSeeThrough }, 1},
	} {
		c := convertHall(t, func(m *made.Maker) {
			a := m.Room(-16384, 0, made.Rectangle(0, 0, 1024, 1024)...)
			b := m.Room(-8192, -2048, made.Rectangle(1024, 0, 2048, 1024)...)
			m.Begin(a, 512, 512, 0)
			x.change(&a.Outlines[0][0], &a.Outlines[0][1], &b.Outlines[0][3])
		})
		if c.NoPicture() != x.want {
			t.Errorf("%s: %d parts without a picture, not %d", x.name, c.NoPicture(), x.want)
		}
	}
}

// A wall with high tag 1 keeps its light when that of its room changes.
func TestWallKeepsItsLight(t *testing.T) {
	c := convertHall(t, func(m *made.Maker) { hall(m).Outlines[0][2].HiTag = 1 })
	for _, s := range c.sides() {
		if s.SameLight != (s.wall == 2) {
			t.Errorf("wall %d keeps its light: %v", s.wall, s.SameLight)
		}
	}
}

// Where a wall is split, its texture goes on, also a mirrored one.
func TestTextureGoesOnAcrossSplit(t *testing.T) {
	for _, stat := range []uint16{0, mapv7.WallMirrored} {
		c := convertHall(t, func(m *made.Maker) {
			r := hall(m)
			r.Hole(made.Reversed([]made.Point{{X: 2200, Y: 0}, {X: 2600, Y: 600}, {X: 1800, Y: 500}})...) // it touches the first wall
			w := &r.Outlines[0][0]
			w.Stat, w.PanX = stat, 5
		})
		ends := map[cells.Point]int{} // texels where a side ends, in 1/16
		n, joined := 0, 0
		all := c.sides()
		for _, s := range all {
			if s.wall == 0 {
				p := &c.Pieces[s.piece]
				for i := range p.Sides {
					if &p.Sides[i] == s.Side {
						ends[p.Sides[(i+1)%len(p.Sides)].At] = 4*s.Across + s.Along
					}
				}
				n++
			}
		}
		for _, s := range all {
			if end, ok := ends[s.At]; s.wall == 0 && ok {
				joined++
				if d := (end - 4*s.Across) & 1023; d > 6 && d < 1018 {
					t.Errorf("bits %d: %d/16 texels off", stat, d)
				}
			}
		}
		if n < 2 || joined != n-1 {
			t.Errorf("%d sides, %d joined", n, joined)
		}
	}
}

// The store learns how much wall shows each texture, because it gives up the ones that are seen least.
// Here it has to give up one of two, and tells how large the share of that one is.
func TestAreaOfTextures(t *testing.T) {
	const wide = 512 // steps, both rooms
	shows := func(w *mapv7.Wall) { w.Pic = made.Plaster }
	for _, x := range []struct {
		name           string
		long           int                 // the opening, in steps
		height         int                 // of the room in front, in units
		ceiling, floor int                 // of the one behind, in units above the floor of the one in front
		front, back    func(w *mapv7.Wall) // what makes the two sides of the opening special
		units          int                 // height of what is seen of the texture
	}{
		{"above", 1024, 64, 32, 0, shows, nil, 32},
		{"below", 1024, 64, 64, 24, shows, nil, 24},
		{"below, from the other side", 1024, 64, 64, 24, func(w *mapv7.Wall) { w.Stat = mapv7.WallSwapBottom }, shows, 24},
		{"above and below", 1024, 64, 32, 24, shows, nil, 32 + 24},
		{"above, higher than what counts", 1024, 128, 32, 0, shows, nil, 64},
		{"in between", 1024, 64, 48, 24, func(w *mapv7.Wall) { w.Stat, w.OverPic = mapv7.WallSeeThrough, made.Grating },
			func(w *mapv7.Wall) { w.Stat, w.OverPic = mapv7.WallSeeThrough, made.Lamp }, 24},
		{"longer than what counts", 3072, 64, 32, 0, shows, nil, 32},
	} {
		m := &made.Maker{}
		a := m.Room(-256*int32(x.height), 0, made.Rectangle(0, 0, wide, int32(x.long))...)
		b := m.Room(-256*int32(x.ceiling), -256*int32(x.floor), made.Rectangle(wide, 0, 2*wide, int32(x.long))...)
		m.Begin(a, 256, 512, 0)
		x.front(&a.Outlines[0][1])
		if x.back != nil {
			x.back(&b.Outlines[0][3])
		}
		in := convertLevels(m.Map())
		if in.err != nil {
			t.Fatal(in.err)
		}
		store := pictures.NewStore(in.Store.Tiles, in.Store.Palette, in.Store.Swaps)
		if _, _, err := Build(in.Maps[0], store, FirstTexture); err != nil {
			t.Fatal(err)
		}
		// in square units; a wall counts for up to 128 x 64
		area := func(steps, units int) int { return min(steps/16, 128) * min(units, 64) }
		one, behind := area(x.long, x.units), x.ceiling-x.floor
		all := one + area(wide, x.height)*2 + area(x.long, x.height) + area(wide, behind)*2 + area(x.long, behind)
		limit := 1
		if x.name == "in between" { // the texture on its other side is as large, and there are parts above and below
			all, limit = all+one+area(x.long, x.height-x.ceiling)+area(x.long, x.floor), 2
		}
		store.Arrange(limit)
		n, share := store.Replaced()
		if want := int64(one * 1000 / all); n != 1 || max(share-want, want-share) > 1 {
			t.Errorf("%s: %d textures with %d thousandths of all wall are gone, not one with %d", x.name, n, share, want)
		}
	}
}
