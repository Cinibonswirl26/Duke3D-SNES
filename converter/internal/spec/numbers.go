// SPDX-License-Identifier: GPL-2.0-or-later

package spec

// The numbers of the walk. The GSU multiplies 16 by 16 bits and has no division, so whatever has
// a wide range is kept as a factor of 15 bits and a sign, and a power of two.
type float struct {
	m int64 // 16,384 to 32,767 or the same below 0; 0 is 0
	e int   // the value is m x 2^e
}

// norm shifts a number until 15 bits are left.
func norm(v int64) float {
	if v == 0 {
		return float{}
	}
	e := 0
	for v > 32767 || v < -32767 {
		v, e = v>>1, e+1
	}
	for v < 16384 && v > -16384 {
		v, e = v<<1, e-1
	}
	return float{v, e}
}

func (a float) times(b float) float {
	p := a.m * b.m
	if p == 0 {
		return float{}
	}
	v, e := p>>15, a.e+b.e+15
	if v < 16384 && v > -16384 {
		v, e = p>>14, e-1
	}
	return float{v, e}
}

// at returns the number times 2^bits, rounded down, as far as 40 bits hold it.
func (a float) at(bits int) int64 {
	switch e := a.e + bits; {
	case a.m == 0 || e < -40:
		return 0
	case e < 0:
		return a.m >> -e
	case e > 24:
		if a.m < 0 {
			return -1 << 40
		}
		return 1 << 40
	default:
		return a.m << e
	}
}

// inverse is 1/a, from the table of reciprocals and one step to make it exact. a is above 0.
func (v *View) inverse(a float) float {
	r := min(int64(v.reciprocal(int(a.m>>3)))<<4, 32767) // 2^29 / m
	miss := (1<<29 - a.m*r) >> 5
	r = min(max(r+(r*miss)>>24, 16384), 32767)
	return float{r, -29 - a.e}
}

// Sine returns the sine of an angle in 1/65,536 of a turn, times 32,768 and at most 32,767. The
// table has 1,024 steps for a quarter of a turn.
func Sine(angle uint16) int64 {
	n := int(angle>>4) & 4095
	switch {
	case n >= 2048:
		return -sines[quarter(n-2048)]
	default:
		return sines[quarter(n)]
	}
}

func Cosine(angle uint16) int64 { return Sine(angle + 16384) }

func quarter(n int) int { return min(n, 2048-n) }

var sines = makeSines()

// makeSines computes the table with whole numbers, so that it is the same everywhere.
func makeSines() (out [1025]int64) {
	const one = 1 << 30
	const pi = 3373259426
	for n := range out {
		near := min(n, 1024-n) // up to 45 degrees
		x := int64(near) * pi / 2048
		xx := x * x >> 30
		term, k := int64(one), int64(1) // cosine
		if near == n {
			term, k = x, 2 // sine
		}
		sum := int64(0)
		for ; term != 0; k += 2 {
			sum += term
			term = -(term * xx >> 30) / (k * (k + 1))
		}
		out[n] = min((sum+1<<14)>>15, 32767)
	}
	return out
}
