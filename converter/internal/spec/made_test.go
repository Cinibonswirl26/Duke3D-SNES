// SPDX-License-Identifier: GPL-2.0-or-later

package spec

import (
	"bytes"
	"fmt"
	"math"
	"slices"
	"testing"

	"slipway/internal/build"
	"slipway/internal/cells"
	"slipway/internal/level"
	"slipway/internal/made"
	"slipway/internal/mapv7"
)

// madeLevels converts the levels that are made by rules. The other results are the level files.
func madeLevels(t *testing.T) ([]*level.Level, []*mapv7.Map) {
	levels := made.Levels()
	e, err := build.Convert(made.GRP(levels...), build.FirstEpisode[:len(levels)])
	if err != nil {
		t.Fatal(err)
	}
	return e.Levels, levels
}

// TestMadeViews compares views of the levels that are made by rules.
func TestMadeViews(t *testing.T) {
	levels, maps := madeLevels(t)
	for n, l := range levels {
		limits := usual.with(labels, 100_000, 0, 100)
		if n == crowds(t, maps) {
			// A whole row can lie at the height of the eye there, and a pillar that no ray meets can fill a column.
			limits = limits.with(labels, 10_000, 0, 100).with(walls+texelsDown, 10_000, 3, 0)
		}
		for _, shape := range []string{"tall", "wide"} {
			views(t, fmt.Sprintf("made level %d %s", n+1, shape), l, shape, 200, limits)
		}
	}
}

// crowds returns which of the levels has too much of everything.
func crowds(t *testing.T, maps []*mapv7.Map) int {
	n := slices.IndexFunc(maps, func(m *mapv7.Map) bool { return bytes.Equal(m.Write(), made.Crowds().Write()) })
	if n < 0 {
		t.Fatal("made.Crowds is not among the levels")
	}
	return n
}

// seen returns the camera of a sight. Places are taken from the start of the level, which both files hold.
func seen(t *testing.T, l *level.Level, m *mapv7.Map, s made.Sight, v *View) Camera {
	x := int64(l.Start.X) + int64(s.X-m.X)/2
	y := int64(l.Start.Y) - int64(s.Y-m.Y)/2
	z := int64(l.Start.Z) - int64(s.Z-m.Z)/32
	for i := range l.Pieces {
		if p := &l.Pieces[i]; p.Room == s.Room && p.Contains(cells.Point{X: x, Y: y}) {
			return Camera{X: x << 8, Y: y << 8, Z: z << 8, Angle: uint16(-int(s.Angle) * 32), Horizon: v.H/2 + 1, Piece: i}
		}
	}
	t.Fatalf("nobody can stand where %s are too many", s.Over)
	return Camera{}
}

// TestLimits looks from places in which one limit of a view is not enough, and all others are. The
// picture must have no gap, the walk must say what it left out, and what it drew must be right.
func TestLimits(t *testing.T) {
	levels, maps := madeLevels(t)
	n := crowds(t, maps)
	l := levels[n]
	limits := map[made.Limit]int{made.PieceCount: PieceLimit, made.ListLength: ListLimit, made.ThingCount: ThingLimit, made.ThingColumns: ColumnLimit}
	over := map[made.Limit]int{}
	for _, shape := range []string{"tall", "wide"} {
		v := testView(shape)
		probes := probeViews(v)
		for _, s := range made.Sights() {
			w := &Walker{View: v, Level: l, Images: make([]Image, 1024)}
			for i := range w.Images {
				w.Images[i] = Image{Slot: 8, Columns: 32, Rows: 32}
			}
			cam := seen(t, l, maps[n], s, v)
			p := shoot(w, cam)
			away := p.away()
			dark, wrong, unpainted := 0, 0, 0
			closest, far := math.Inf(1), 0. // the nearest place that is filled, and the farthest that is drawn
			paint := p.probe(&probes).walls[columnProbe]
			for i, n := range p.painted {
				piece, _, part := unlabel(p.labels[i])
				if part == Close {
					closest = min(closest, p.rays[i].z)
					dark++
					if floor := l.Rooms[l.Pieces[piece].Room].FloorPaint; int(paint[i]) != floor.Ramp<<4|15-7 {
						t.Fatalf("what is left out has the ramp and the light %#x, not the darkest of ramp %d", paint[i], floor.Ramp)
					}
				} else if far = max(far, p.rays[i].z); away[i] > 1 {
					wrong++
				}
				if n != 1 {
					unpainted++
				}
			}
			t.Logf("%s: too many %s: list %d, later %d with %d columns, entered %d, left out %d; %d of %d pixels are filled",
				shape, s.Over, w.Size, w.Later, w.Columns, w.Entered, w.LeftOut, dark, len(p.painted))
			if err := valid(v, cam.Horizon, w.Images, w.List); err != nil {
				t.Error(err)
			}
			if unpainted > 0 || w.Gaps > 0 || wrong > 0 {
				t.Errorf("%d pixels are not painted once, %d gaps, %d pixels are wrong", unpainted, w.Gaps, wrong)
			}
			// what the walk says must be what its list holds
			later, columns := 0, 0
			for _, c := range w.List {
				if c.Op == Later {
					later, columns = later+1, columns+int(c.W[0]>>8)
				}
			}
			if Bytes(w.List) != w.Size || later != w.Later || columns != w.Columns || w.Size > ListBytes || w.Later > MaxLater ||
				w.Columns > LaterWidth || w.Entered > MaxEntered {
				t.Errorf("the list has %d bytes and %d things with %d columns", Bytes(w.List), later, columns)
			}
			want := [Limits]bool{}
			want[limits[s.Over]] = true
			// one thing or part of a wall more would take at most this much
			near := [Limits]bool{w.Entered == MaxEntered, w.Size > ListBytes-200, w.Later == MaxLater, w.Columns > LaterWidth-v.W}
			if w.Reached != want || !near[limits[s.Over]] {
				t.Errorf("too many %s: %v are reached, and used up %v", s.Over, w.Reached, near)
			}
			if full := s.Over == made.ListLength || s.Over == made.PieceCount; w.Full != full || (w.LeftOut > 0) == full || (dark > 0) != full || dark > len(p.painted)*2/3 {
				t.Errorf("full: %v, left out: %d, filled: %d", w.Full, w.LeftOut, dark)
			}
			// The steps of these passages are 1.5 units deep, and the nearest ones come first. Among equal rooms
			// that is different: there also the floor right in front stays dark, since no edge of it is seen.
			if s.Over == made.ListLength && closest < far-2 {
				t.Errorf("it is dark from %.1f units on, but something is drawn at %.1f", closest, far)
			}
			over[s.Over]++
			if s.Over == made.ThingCount {
				nearestShown(t, w, cam)
			}
		}
	}
	if len(over) != 4 {
		t.Errorf("views over %d limits", len(over))
	}
}

// nearestShown checks that the things that a limit leaves out are the farthest ones.
func nearestShown(t *testing.T, w *Walker, cam Camera) {
	solid := bytes.Repeat([]byte{255}, 0x8000)
	p := NewPicture(w.View, func(int) []byte { return solid })
	p.Things = make([]int32, w.View.W*w.View.H)
	w.Walk(p, cam)
	depth := func(o *level.Object) int64 { // the view goes south
		return cam.Y>>8 - int64(o.Y)
	}
	shown, far := map[int32]bool{}, int64(0)
	for _, n := range p.Things {
		if n > 0 && !shown[n] {
			shown[n] = true
			far = max(far, depth(&w.Level.Objects[n-1]))
		}
	}
	hidden := 0
	for i := range w.Level.Objects {
		if o := &w.Level.Objects[i]; !shown[int32(i+1)] && depth(o) < far {
			hidden++
		}
	}
	if len(shown) < MaxLater*3/4 || hidden > MaxLater-len(shown) {
		t.Errorf("%d things are seen, but %d nearer ones are not", len(shown), hidden)
	}
}
