// SPDX-License-Identifier: GPL-2.0-or-later

package build

import (
	"bytes"
	"fmt"
	"math"
	"slices"
	"testing"

	"slipway/internal/cells"
	"slipway/internal/made"
	"slipway/internal/mapv7"
	"slipway/internal/pictures"
)

// middle is where the middle of the only object is, in 1/8 unit.
func (c *converted) middle(t *testing.T) cells.Point {
	t.Helper()
	if len(c.Objects) != 1 {
		t.Fatalf("%d objects, %d outside", len(c.Objects), c.Outside)
	}
	o := &c.Objects[0]
	if o.Flat == nil {
		return cells.Point{X: int64(o.X), Y: int64(o.Y)}
	}
	return cells.Point{X: int64(o.X + o.DX/2), Y: int64(o.Y + o.DY/2)}
}

// An object whose middle lies up to 3 units outside of its room is moved to the nearest place in it, whichever
// way it looks.
func TestObjectBesideItsRoom(t *testing.T) {
	const size = 4096
	for _, stat := range []uint16{0, mapv7.SpriteOnWall, mapv7.SpriteOnWall | mapv7.SpriteOneSided} {
		for _, angle := range []int16{0, 100, 512, 1000, 1024, 1536, 1800} {
			for _, x := range []struct {
				x, y int32 // where it is
				a, b int32 // where it should be
				gone bool
			}{
				{2048, -2, 2048, 0, false}, {2048, -48, 2048, 0, false}, {-48, 2048, 0, 2048, false},
				{size + 48, 1000, size, 1000, false}, {1000, size + 48, 1000, size, false},
				{-32, -32, 0, 0, false}, {size + 28, size + 38, size, size, false},
				{2048, -50, 0, 0, true}, {-36, -36, 0, 0, true},
			} {
				name := fmt.Sprintf("bits %d, angle %d, at %d, %d", stat, angle, x.x, x.y)
				c := convertHall(t, func(m *made.Maker) {
					r := m.Room(-16384, 0, made.Rectangle(0, 0, size, size)...)
					m.Begin(r, 1024, 1024, 0)
					p := m.Object(r, x.x, x.y, 0, made.Poster)
					p.Stat, p.Angle = stat, angle
				})
				if x.gone {
					if c.Outside != 1 || len(c.Objects) != 0 {
						t.Errorf("%s: it is still there", name)
					}
					continue
				}
				got, want := c.middle(t), c.shape.frame.point(int64(x.a), int64(x.b))
				// straight ahead is as good if it is as near, which can lead 5 aside
				if max(got.X-want.X, want.X-got.X, got.Y-want.Y, want.Y-got.Y) > 5 {
					t.Errorf("%s: it is at %v, not %v", name, got, want)
				}
			}
		}
	}
}

// A picture on a slanted wall stays on it.
func TestPictureStaysOnItsWall(t *testing.T) {
	outline := []made.Point{{X: 0, Y: 0}, {X: 4000, Y: 1500}, {X: 5000, Y: 6000}, {X: -1000, Y: 5000}}
	for i, a := range outline {
		b := outline[(i+1)%len(outline)]
		dx, dy := float64(b.X-a.X), float64(b.Y-a.Y)
		long := math.Hypot(dx, dy)
		inward := math.Atan2(dx, -dy)
		for behind := -2.; behind <= 44; behind += 4 {
			for _, along := range []float64{.2, .5, .73} {
				c := convertHall(t, func(m *made.Maker) {
					r := m.Room(-16384, 0, outline...)
					m.Begin(r, 2000, 3000, 0)
					p := m.Object(r, a.X+int32(math.Round(along*dx+behind*dy/long)), a.Y+int32(math.Round(along*dy-behind*dx/long)), 0, made.Poster)
					p.Stat, p.Angle = mapv7.SpriteOnWall, int16(math.Round(inward/(2*math.Pi)*turn))&(turn-1)
				})
				at := c.middle(t)
				from, to := c.shape.corner[i][0], c.shape.corner[(i+1)%len(outline)][0]
				size := math.Hypot(float64(to.X-from.X), float64(to.Y-from.Y))
				off := float64(cells.Turn(from, to, at)) / size
				if off < -1.5 || off > 2.5 { // 1/8 units; it was up to 1 in front of the wall
					t.Errorf("wall %d, %g steps behind it: it is %.1f in front of it", i, behind, off)
				}
				if d := (float64(at.X-from.X)*float64(to.X-from.X) + float64(at.Y-from.Y)*float64(to.Y-from.Y)) / size / size; math.Abs(d-along)*size > 2 {
					t.Errorf("wall %d, %g steps behind it: it went %.1f aside", i, behind, (d-along)*size)
				}
			}
		}
	}
}

// Between the two arms of a room, which are pieces of their own, an object goes to the nearer one.
func TestObjectGoesToNearestPiece(t *testing.T) {
	for _, x := range []struct {
		dx, dy int32
		goes   cells.Point
	}{{10, 30, cells.Point{X: -5}}, {30, 10, cells.Point{Y: 5}}} {
		c := convertHall(t, func(m *made.Maker) {
			r := m.Room(-16384, 0, []made.Point{{X: 0, Y: 0}, {X: 8000, Y: 0}, {X: 8000, Y: 4000}, {X: 4000, Y: 4000}, {X: 4000, Y: 8000}, {X: 0, Y: 8000}}...)
			m.Begin(r, 2000, 2000, 0)
			m.Object(r, 4000+x.dx, 4000+x.dy, 0, made.Poster).Angle = 256 // it looks away from both
		})
		from, at := c.shape.frame.point(int64(4000+x.dx), int64(4000+x.dy)), c.middle(t)
		if d := (cells.Point{X: at.X - from.X, Y: at.Y - from.Y}); d != x.goes {
			t.Errorf("%d, %d beside the corner: it goes by %v, not %v", x.dx, x.dy, d, x.goes)
		}
	}
}

// Behind a slanted wall, another place can be nearer than straight ahead by less than a step. A picture does not
// go aside for that.
func TestPictureGoesStraightAhead(t *testing.T) {
	c := convertHall(t, func(m *made.Maker) {
		r := m.Room(-16384, 0, []made.Point{{X: 0, Y: 0}, {X: 4000, Y: 1500}, {X: 4000, Y: 9000}, {X: 0, Y: 9000}}...)
		m.Begin(r, 2000, 8000, 0)
		p := m.Object(r, 960, 324, 0, made.Poster) // 34 steps behind the first wall
		p.Stat, p.Angle = mapv7.SpriteOnWall, 629
	})
	from, at := c.shape.frame.point(960, 324), c.middle(t)
	if d := (cells.Point{X: at.X - from.X, Y: at.Y - from.Y}); d != (cells.Point{X: -6, Y: -16}) {
		t.Errorf("it goes by %v", d) // -8, -15 is nearer: 289 instead of 292, squared
	}
}

// An object belongs to the room that the file names, also if it lies a bit beyond an opening of it.
func TestObjectBehindOpening(t *testing.T) {
	for _, angle := range []int16{0, 512, 1024, 1536} {
		for _, stat := range []uint16{0, mapv7.SpriteOnWall} {
			c := convertHall(t, func(m *made.Maker) {
				r := m.Room(-16384, 0, made.Rectangle(0, 0, 4096, 4096)...)
				m.Room(-16384, 6400*4, made.Rectangle(4096, 0, 8192, 4096)...)
				m.Begin(r, 1024, 1024, 0)
				p := m.Object(r, 4098, 2048, 0, made.Crate)
				p.Stat, p.Angle = stat, angle
			})
			if at := c.middle(t); at.X > c.shape.corner[1][0].X {
				t.Errorf("angle %d: it is at %v", angle, at)
			}
			for _, p := range c.Pieces {
				if p.Room == 0 && !slices.Contains(p.Objects, 0) {
					t.Errorf("angle %d: it is not in its room", angle)
				}
			}
		}
	}
}

// A flat object that reaches out of the range of positions with either end is left out. The level is fine.
func TestFlatObjectAtEdgeOfRange(t *testing.T) {
	const edge = 65520
	for angle := int16(0); angle < turn; angle += turn / 8 {
		for _, x := range []int32{16 - edge, 0, edge - 16} {
			for _, y := range []int32{16 - edge, 0, edge - 16} {
				c := convertHall(t, func(m *made.Maker) {
					r := m.Room(-16384, 0, made.Rectangle(-edge, -edge, edge, edge)...)
					m.Begin(r, 1024, 1024, 0)
					p := m.Object(r, x, y, 0, made.Poster)
					p.Stat, p.Angle = mapv7.SpriteOnWall, angle
				})
				// 128 steps to each side of its middle, along the angle and a quarter turn
				a := 2 * math.Pi * float64(angle) / turn
				reach := func(v int32, share float64) bool { return math.Abs(float64(v))+128*math.Abs(share) > 2*32767.5 }
				if out := reach(x, math.Sin(a)) || reach(y, math.Cos(a)); (c.Outside == 1) != out || len(c.Objects)+c.Outside != 1 {
					t.Errorf("at %d, %d with angle %d: %d objects, %d outside", x, y, angle, len(c.Objects), c.Outside)
				}
			}
		}
	}
}

// Halves are rounded up.
func TestShrink(t *testing.T) {
	for _, n := range [][3]int{{5, 4, 3}, {5, 2, 2}, {48, 32, 24}, {33, 32, 17}, {32, 32, 32}, {1, 1, 1}} {
		if got := shrink(n[0], n[1]); got != n[2] {
			t.Errorf("%d becomes %d, not %d", n[0], got, n[2])
		}
	}
}

// A flat object shows the colours of its swap, and a tall one has up to 64 rows.
func TestFlatPicture(t *testing.T) {
	texture := func(picture int16, pal uint8, repeat uint8) (texels []byte, rows float64) {
		m := &made.Maker{}
		r := m.Room(-65536, 0, made.Rectangle(0, 0, 8192, 8192)...)
		m.Begin(r, 7000, 7000, 0)
		p := m.Object(r, 4096, 8192, 0, picture)
		p.Angle, p.Stat, p.Pal, p.RepeatY = 3*turn/4, mapv7.SpriteOnWall, pal, repeat
		out := convertLevels(m.Map())
		if out.err != nil {
			t.Fatal(out.err)
		}
		o := out.levels[0].Objects[0]
		at := ((o.Flat.Texture.Bank-FirstTexture)*8 + o.Flat.Texture.Slot - 8) * pictures.Side * pictures.Side
		return out.Store.Data()[at:][:pictures.Side*pictures.Side], float64(o.Flat.Scale) / 16384 * float64(o.High-o.Low) / 8
	}
	plain, _ := texture(made.Poster, 0, 64)
	same, _ := texture(made.Poster, 1, 64) // this one changes nothing
	other, _ := texture(made.Poster, 2, 64)
	if !bytes.Equal(plain, same) || bytes.Equal(plain, other) {
		t.Errorf("swap 1 changes something: %v, swap 2: %v", !bytes.Equal(plain, same), !bytes.Equal(plain, other))
	}
	for _, x := range []struct {
		repeat uint8
		rows   float64
	}{{128, 63.5}, {120, 31.5}} { // 256 and 240 units high
		if _, rows := texture(made.Tall, 0, x.repeat); math.Abs(rows-x.rows) > .1 {
			t.Errorf("repeat %d: %.1f rows, not %.1f", x.repeat, rows, x.rows)
		}
	}
}
