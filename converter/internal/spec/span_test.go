// SPDX-License-Identifier: GPL-2.0-or-later

package spec

import (
	"math"
	"math/rand"
	"testing"

	"slipway/internal/cells"
)

// TestScaleStaysInRange projects walls that leave the range of scales, on their left or their right side. In no
// column may rounding take the scale out of it, or far from the true one.
func TestScaleStaysInRange(t *testing.T) {
	rnd := rand.New(rand.NewSource(1))
	for _, shape := range []string{"tall", "wide"} {
		v := testView(shape)
		w := &Walker{View: v}
		small, large := [2]int{}, [2]int{} // walls that end at a limit: those that get smaller to the right, and larger
		for range 200_000 {
			angle := uint16(rnd.Intn(65536))
			w.sin, w.cos = Sine(angle), Cosine(angle)
			// one end is near, or both are so far away that the smallest scale counts
			reach := []int{100, 5000, 32000}[rnd.Intn(3)]
			corner := func(reach int) cells.Point {
				return cells.Point{X: int64(rnd.Intn(2*reach) - reach), Y: int64(rnd.Intn(2*reach) - reach)}
			}
			l, ok := w.project(corner(reach), corner(32000), false)
			if !ok || l.x0 >= l.x1 {
				continue
			}
			near := rnd.Intn(4)
			cuts := w.cuts(&l, near)
			for i := range len(cuts) - 1 {
				p := w.span(&l, cuts[i], cuts[i+1], near)
				last := p.s0 + p.step*int64(p.x1-1-p.x0)
				for _, s := range []int64{p.s0, last} {
					if s < MinScale<<16 || s > MaxScale<<16 {
						t.Fatalf("%s: %+v at %d: columns %d to %d have the scales %.3f to %.3f", shape, l, angle, p.x0, p.x1-1, float64(p.s0)/65536, float64(last)/65536)
					}
				}
				if !p.legal || p.x1-p.x0 < 2 {
					continue
				}
				if want := l.scale(p.x1-1).at(16) >> p.near; math.Abs(float64(last-want)) > 8<<16 {
					t.Fatalf("%s: %+v at %d: the scale of column %d is %.2f, not %.2f", shape, l, angle, p.x1-1, float64(last)/65536, float64(want)/65536)
				}
				grows := b2i(p.step > 0)
				small[grows] += b2i(min(p.s0, last) < (MinScale+2)<<16)
				large[grows] += b2i(max(p.s0, last) > (MaxScale-200)<<16)
			}
		}
		t.Logf("%s: %d walls end at the smallest scale, %d at the largest", shape, small, large)
		for k := range 2 {
			if small[k] < 100 || large[k] < 100 {
				t.Errorf("%s: too few walls reach the limits: %d and %d", shape, small, large)
			}
		}
	}
}
