// SPDX-License-Identifier: GPL-2.0-or-later

// Package build makes a level for the engine out of a level of the player's game. What the
// numbers on both sides mean is in docs/input-formats.md and docs/formats.md. Everything is
// computed with whole numbers, so the result is the same on every computer.
package build

import (
	"math/bits"

	"slipway/internal/cells"
	"slipway/internal/mapv7"
)

// turn is a whole turn in the angles of the player's levels.
const turn = 2048

const one = 1 << 30 // 1 in the results of sine

// sine returns the sine of an angle.
func sine(angle int) int64 {
	angle &= turn - 1
	switch {
	case angle >= turn/2:
		return -sine(angle - turn/2)
	case angle > turn/4:
		return sine(turn/2 - angle)
	}
	// the series, for x up to 45 degrees
	const pi = 3373259426 // in 1/one
	near := min(angle, turn/4-angle)
	x := int64(near) * pi / (turn / 2)
	xx := x * x >> 30
	term, sum := int64(one), int64(0)
	first := 1 // cosine: 1 - x^2/2 + ...
	if near == angle {
		term, first = x, 2 // sine: x - x^3/6 + ...
	}
	for n := first; term != 0; n += 2 {
		sum += term
		term = -(term * xx >> 30) / int64(n*(n+1))
	}
	return sum
}

func cosine(angle int) int64 { return sine(angle + turn/4) }

// divide divides and rounds to the nearest whole number, halves up.
func divide(a, b int64) int64 {
	if b < 0 {
		a, b = -a, -b
	}
	a += b / 2
	q := a / b
	if a%b < 0 {
		q--
	}
	return q
}

// root is the square root, rounded down.
func root(n int64) int64 {
	if n < 2 {
		return max(n, 0)
	}
	x := int64(1) << ((bits.Len64(uint64(n)) + 1) / 2)
	for {
		y := (x + n/x) / 2
		if y >= x {
			return x
		}
		x = y
	}
}

func clamp(v, low, high int) int { return min(max(v, low), high) }

// frame says where the middle of a level is. There, the engine's coordinates are 0.
type frame struct{ x, y, z int64 }

func newFrame(m *mapv7.Map) frame {
	middle := func(low, high, step int64) int64 { return divide(low+high, 2*step) * step }
	x0, x1, y0, y1 := int64(1<<40), int64(-1<<40), int64(1<<40), int64(-1<<40)
	for _, w := range m.Walls {
		x0, x1 = min(x0, int64(w.X)), max(x1, int64(w.X))
		y0, y1 = min(y0, int64(w.Y)), max(y1, int64(w.Y))
	}
	z0, z1 := int64(1<<40), int64(-1<<40)
	for _, s := range m.Sectors {
		z0, z1 = min(z0, int64(s.CeilingZ), int64(s.FloorZ)), max(z1, int64(s.CeilingZ), int64(s.FloorZ))
	}
	return frame{middle(x0, x1, 16), middle(y0, y1, 16), middle(z0, z1, 256)}
}

// point turns a place in the player's level into one of ours: 1/8 unit is 2 of its steps, and y
// grows upwards.
func (f frame) point(x, y int64) cells.Point {
	return cells.Point{X: divide(x-f.x, 2), Y: divide(f.y-y, 2)}
}

// fits tells whether a place is within the range of positions.
func fits(p cells.Point) bool { return min(p.X, p.Y) >= -32768 && max(p.X, p.Y) <= 32767 }

// height turns a height into one of ours: 1/8 unit is 32 of its steps, and z grows upwards.
func (f frame) height(z int64) int { return int(divide(f.z-z, 32)) }

// mulDiv is a x b / c, to the nearest whole number, without overflow. c is above 0.
func mulDiv(a, b, c int64) int64 {
	negative := (a < 0) != (b < 0)
	hi, lo := bits.Mul64(uint64(max(a, -a)), uint64(max(b, -b)))
	lo, carry := bits.Add64(lo, uint64(c/2), 0)
	q, _ := bits.Div64(hi+carry, lo, uint64(c))
	if negative {
		return -int64(q)
	}
	return int64(q)
}
