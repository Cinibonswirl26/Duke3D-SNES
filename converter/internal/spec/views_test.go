// SPDX-License-Identifier: GPL-2.0-or-later

package spec

import (
	"fmt"
	"math/rand"
	"os"
	"slices"
	"strconv"
	"testing"

	"slipway/internal/level"
)

// measure is something that views compares in many pixels.
type measure int

const (
	labels measure = iota
	labelsCrossed
	things
	planePaint
	planeRow
	planeClass
	steepShades
	middleShades
	nearAcross
	nearDown
	besideFlats
	walls
)

// Of walls, see-through walls, flat objects and sprites:
const (
	texelsAcross = iota
	texelsDown
	shades
	names
	perKind
	grates   = walls + perKind
	flats    = grates + perKind
	sprites  = flats + perKind
	measures = sprites + perKind
)

// bound says how far off something may be: at most one pixel in so many by more than 1, none if that is 0,
// and no pixel by more than most, if that is not 0. One odd view can have more of them than all others together.
// So with another seed than the usual one a few more may be off. All of 77 seeds that were tried pass.
type bound struct {
	name string
	one  int
	most float64
	few  int
}

type bounds [measures]bound

// usual holds for every level.
var usual = func() (out bounds) {
	out = bounds{
		labels:        {"pixels to the next one with the right wall or plane", 20_000, 0, 0},
		labelsCrossed: {"the same in rooms whose floor and ceiling meet", 20, 0, 5_000}, // see docs/formats.md
		things:        {"pixels to the next one with the right thing", 2_000, 0, 0},
		planePaint:    {"ramp and light of floors and ceilings", 0, 0, 0},
		planeRow:      {"rows in their gradient", 0, 0, 0},
		planeClass:    {"which gradient they have", 0, 0, 0},
		steepShades:   {"steps of shade on steep slopes", 8, 0, 15_000},
		// Where floor and ceiling meet, the middle of a plane can be behind the other one.
		middleShades: {"steps of shade in the middle of steep slopes", 30, 0, 50},
		nearAcross:   {"times 6 texels across on what is too near", 20, 3.5, 10_000}, // most on textures that cannot be enlarged
		nearDown:     {"texels down on what is too near", 40, 4.5, 10_000},
		// Where a pixel is at the edge of a picture, rounding can show what is beside it, as far as a pixel
		// is wide. That counts as 2, and anything worse as more. A picture seen from its narrow side can have
		// a whole column of them.
		besideFlats: {"half texels beside a flat picture", 4_000, 2, 100},
	}
	for m, kind := range map[measure]struct {
		name         string
		across, down float64 // beyond what rounding explains; see surface and sprite
	}{
		walls:   {"walls", .1, .6},
		grates:  {"see-through walls", .1, .5},
		flats:   {"flat objects", .1, .5},
		sprites: {"sprites", .6, .1},
	} {
		out[m+texelsAcross] = bound{"texels across on " + kind.name, 0, kind.across, 0}
		out[m+texelsDown] = bound{"texels down on " + kind.name, 0, kind.down, 0}
		out[m+shades] = bound{"steps of shade on " + kind.name, 0, .1, 0}
		out[m+names] = bound{"textures of " + kind.name, 0, 0, 0}
	}
	return out
}()

// with returns the bounds with another one for a measure.
func (b bounds) with(m measure, one int, most float64, few int) bounds {
	b[m] = bound{b[m].name, one, most, few}
	return b
}

// tally counts what is off in the views of a level.
type tally [measures]struct {
	all, over int // pixels, and those that are off by more than 1
	most      float64
	where     string // the worst one
	cam       Camera
}

func (t *tally) add(m measure, off float64, s *shot, i int) {
	c := &t[m]
	c.all++
	if off > 1 {
		c.over++
	}
	if off > c.most {
		c.most, c.cam, c.where = off, s.cam, fmt.Sprintf("column %d, row %d", i%s.w.View.W, i/s.w.View.W+1)
	}
}

func (t *tally) exact(m measure, right bool, s *shot, i int) {
	off := 2.
	if right {
		off = 0
	}
	t.add(m, off, s, i)
}

// relit returns a level in which a third of the rooms and of the walls are lit in another way.
func relit(l *level.Level, rnd *rand.Rand) *level.Level {
	out := *l
	out.Rooms, out.Pieces = slices.Clone(l.Rooms), slices.Clone(l.Pieces)
	for i := range out.Rooms {
		if rnd.Intn(3) == 0 {
			out.Rooms[i].Light = rnd.Intn(15) - 7
		}
	}
	for i := range out.Pieces {
		p := &out.Pieces[i]
		p.Sides = slices.Clone(p.Sides)
		for k := range p.Sides {
			if rnd.Intn(3) == 0 {
				p.Sides[k].SameLight = !p.Sides[k].SameLight
			}
		}
	}
	return &out
}

// randomImages returns pictures of all sizes in all places.
func randomImages(count int, rnd *rand.Rand) []Image {
	out := make([]Image, count)
	for i := range out {
		img := Image{Bank: rnd.Intn(64), Slot: 8 + rnd.Intn(8), Columns: 1 + rnd.Intn(64), Rows: 1 + rnd.Intn(64)}
		img.Column, img.Row = rnd.Intn(65-img.Columns), rnd.Intn(65-img.Rows)
		out[i] = img
	}
	return out
}

// canGo tells which changing textures are only in openings. Those may be 0: then nothing is there.
func canGo(l *level.Level) []bool {
	out := slices.Repeat([]bool{true}, len(l.Changing))
	stays := func(p level.Part) {
		if p.Changing != level.None {
			out[p.Changing] = false
		}
	}
	for _, p := range l.Pieces {
		for _, s := range p.Sides {
			for _, look := range s.Look[:min(len(s.Look), 2)] {
				stays(look)
			}
		}
	}
	for _, o := range l.Objects {
		if o.Flat != nil {
			stays(o.Flat.Part)
		}
	}
	return out
}

const usualSeed = 1

// seed picks the random places: the usual ones, or what SLIPWAY_SEED says.
func seed(t *testing.T) int64 {
	text := os.Getenv("SLIPWAY_SEED")
	if text == "" {
		return usualSeed
	}
	n, err := strconv.ParseInt(text, 10, 32)
	if err != nil {
		t.Fatalf("SLIPWAY_SEED: %v", err)
	}
	return n
}

// views draws a level from random places and compares every pixel with its ray: what it shows, which texel,
// and how bright. Lights, pictures and what the changing textures show are random, too.
func views(t *testing.T, name string, l *level.Level, shape string, count int, limits bounds) {
	places, paint := rand.New(rand.NewSource(seed(t))), rand.New(rand.NewSource(seed(t)+1))
	v := testView(shape)
	l = relit(l, paint)
	w := &Walker{View: v, Level: l, Images: randomImages(1024, paint), Now: make([]uint16, len(l.Changing))}
	crossed, gone, known, probes := crossing(l), canGo(l), newSurfaces(w), probeViews(v)
	var off tally
	full, again, gaps, twice, never, size, openings, later, compared, most := 0, 0, 0, 0, 0, 0, 0, 0, 0, 0
	for seen := 0; seen < count; {
		cam, ok := camera(l, v, places)
		if !ok {
			continue
		}
		seen++
		w.Phase = paint.Intn(64)
		for i := range w.Now {
			w.Now[i] = uint16((8+paint.Intn(8))<<12 | paint.Intn(64))
			if gone[i] && paint.Intn(4) == 0 {
				w.Now[i] = 0
			}
		}
		s := shoot(w, cam)
		if err := valid(v, cam.Horizon, w.Images, w.List); err != nil {
			t.Fatalf("%s: %+v: %v", name, cam, err)
		}
		for _, n := range s.painted {
			if n > 1 {
				twice++
			} else if n == 0 {
				never++
			}
		}
		gaps, again = gaps+w.Gaps, again+s.again
		size, openings, later = max(size, w.Size), max(openings, w.Most), max(later, w.Later)
		compared, most = compared+w.Compared, max(most, w.Compared)
		if w.Full {
			full++
		}
		for i, n := range s.away() {
			_, _, part := unlabel(s.labels[i])
			ray := &s.rays[i]
			switch {
			case part == Close:
			case crossed[l.Pieces[ray.piece].Room] && (n < 2 || part == Ceiling && ray.part == Floor):
				// In such a room the ceiling may hide a part of the floor, but nothing else may be wrong.
				off.add(labelsCrossed, float64(n), s, i)
			default:
				off.add(labels, float64(n), s, i)
			}
		}
		if !w.Full && w.LeftOut == 0 {
			for i, n := range s.things() {
				if n >= 0 {
					off.add(things, float64(n), s, i)
				}
			}
		}
		p := s.probe(&probes)
		s.planes(p, &off)
		s.textures(p, known, &off)
	}
	text := fmt.Sprintf("%s: %d views, %d full; the longest list has %d bytes, %d openings wait, %d things are drawn later; %d objects compared, at most %d in a view",
		name, count, full, size, openings, later, compared, most)
	for m, b := range limits {
		if c := &off[m]; c.all > 0 {
			text += fmt.Sprintf("\n  %s: %d of %d over 1, most %.2f", b.name, c.over, c.all, c.most)
		}
	}
	t.Log(text)
	if gaps > 0 || twice > 0 || never > 0 {
		t.Errorf("%s: %d gaps, %d pixels painted twice and %d never", name, gaps, twice, never)
	}
	if again > 0 {
		t.Errorf("%s: %d columns of objects are drawn once more", name, again)
	}
	for m, b := range limits {
		if seed(t) == usualSeed {
			b.few = 0
		}
		if c := &off[m]; (c.over-b.few)*max(b.one, 1) > c.all*min(b.one, 1) || b.most > 0 && c.most > b.most {
			t.Errorf("%s: %s: %d of %d are off by more than 1, the worst by %.2f in %+v, %s", name, b.name, c.over, c.all, c.most, c.cam, c.where)
		}
	}
}
