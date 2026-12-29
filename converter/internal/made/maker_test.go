// SPDX-License-Identifier: GPL-2.0-or-later

package made_test

import (
	"testing"

	"slipway/internal/made"
)

// A wall that is not given a repeat gets one for each 128 steps, to the nearest, halves up. Its length is the
// root of a whole number, so this can be told without rounding.
func TestRepeatOfWall(t *testing.T) {
	halves := 0
	for x := int32(0); x <= 36000; x += 320 {
		for y := int32(64); y <= 12000; y += 64 {
			m := &made.Maker{}
			m.Room(-16384, 0, made.Point{}, made.Point{X: x, Y: y}, made.Point{X: -5000, Y: 20000})
			n, d := int64(m.Map().Walls[0].RepeatX), int64(x)*int64(x)+int64(y)*int64(y)
			if n < 1 || n > 1 && (128*n-64)*(128*n-64) > d || n < 255 && (128*n+64)*(128*n+64) <= d {
				t.Errorf("%d, %d: repeat %d", x, y, n)
			}
			if (128*n-64)*(128*n-64) == d {
				halves++
			}
		}
	}
	if halves < 100 {
		t.Errorf("only %d walls lie between two repeats", halves)
	}
}

// The corners of a polygon that lie opposite each other are as far from its middle, also where a half is rounded.
func TestRegularIsEven(t *testing.T) {
	for _, n := range []int{4, 6, 8, 12} {
		for r := 1.; r < 400; r++ {
			at := made.Regular(0, 0, r, n, 0)
			for i := range n / 2 {
				if a, b := at[i], at[i+n/2]; a.X != -b.X || a.Y != -b.Y {
					t.Errorf("%d corners, %g wide: %v and %v", n, r, a, b)
				}
			}
			for i := 1; i < n; i++ {
				if a, b := at[i], at[n-i]; a.X != b.X || a.Y != -b.Y {
					t.Errorf("%d corners, %g wide: %v and %v", n, r, a, b)
				}
			}
		}
	}
}
