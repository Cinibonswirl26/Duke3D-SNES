// SPDX-License-Identifier: GPL-2.0-or-later

package build

import (
	"math"
	"math/big"
	"math/rand/v2"
	"testing"
	"time"

	"slipway/internal/cells"
	"slipway/internal/mapv7"
)

// Whole numbers of up to so many bits, the large ones as often as the small ones.
func random(r *rand.Rand, bits int) int64 {
	v := int64(r.Uint64() >> (64 - uint(1+r.IntN(bits))))
	switch r.IntN(8) {
	case 0:
		v = int64(1) << r.IntN(bits)
	case 1:
		v = int64(1)<<r.IntN(bits) - 1
	}
	if r.IntN(2) == 0 {
		return -v
	}
	return v
}

func integer(v int64) *big.Int { return big.NewInt(v) }

// rounded is a/b to the nearest whole number, halves up. b is above 0.
func rounded(a, b *big.Int) *big.Int {
	twice := new(big.Int).Add(new(big.Int).Lsh(a, 1), b)
	return twice.Div(twice, new(big.Int).Lsh(b, 1)) // Div rounds down if the divisor is above 0
}

// The angle and each term of the series are rounded down, so a few of the last units can be wrong.
func TestSine(t *testing.T) {
	const most = 2.4 // in 1/2^30; measured: 2.32
	for a := range turn {
		s, c := sine(a), cosine(a)
		at := float64(a) * 2 * math.Pi / turn
		if e := math.Abs(float64(s) - math.Sin(at)*one); e > most {
			t.Errorf("the sine of %d is wrong by %.2f", a, e)
		}
		if e := math.Abs(float64(c) - math.Cos(at)*one); e > most {
			t.Errorf("the cosine of %d is wrong by %.2f", a, e)
		}
		if sine(a-turn) != s || sine(a+5*turn) != s || cosine(a-3*turn) != c {
			t.Errorf("%d and whole turns more differ", a)
		}
		if sine(-a) != -s || sine(turn/2-a) != s || cosine(-a) != c {
			t.Errorf("the sine of %d is not symmetric", a)
		}
	}
	for quarter, want := range []int64{0, one, 0, -one} { // walls along the axes must stay there
		if got := sine(quarter * turn / 4); got != want {
			t.Errorf("the sine of %d quarter turns is %d", quarter, got)
		}
	}
}

func TestDivide(t *testing.T) {
	for _, c := range [][3]int64{{5, 2, 3}, {-5, 2, -2}, {3, 2, 2}, {-3, 2, -1}, {1, 3, 0}, {2, 3, 1}, {-1, 3, 0}, {-2, 3, -1}, {5, -2, -2}, {-5, -2, 3}, {0, 7, 0}} {
		if got := divide(c[0], c[1]); got != c[2] {
			t.Errorf("%d / %d is %d, not %d", c[0], c[1], got, c[2])
		}
	}
	r := rand.New(rand.NewPCG(1, 1))
	for range 200_000 {
		a, b := random(r, 62), random(r, 62)
		if b == 0 {
			continue
		}
		p, q := integer(a), integer(b)
		if b < 0 {
			p.Neg(p)
			q.Neg(q)
		}
		if got := divide(a, b); rounded(p, q).Cmp(integer(got)) != 0 {
			t.Fatalf("%d / %d is %d, not %v", a, b, got, rounded(p, q))
		}
	}
}

func TestRoot(t *testing.T) {
	check := func(n int64) {
		if got, want := root(n), new(big.Int).Sqrt(integer(n)); want.Cmp(integer(got)) != 0 {
			t.Fatalf("the root of %d is %d, not %v", n, got, want)
		}
	}
	r := rand.New(rand.NewPCG(1, 2))
	for range 100_000 {
		check(max(random(r, 63), 0))
		s := int64(r.Uint64N(3037000500)) // its square is the largest one that fits
		check(s * s)
		if s > 0 {
			check(s*s - 1)
			check(s*s + 2*s)
		}
	}
	for n := range int64(10_000) {
		check(n)
	}
	check(math.MaxInt64)
	if root(-1) != 0 || root(math.MinInt64) != 0 {
		t.Error("there is a root below 0")
	}
}

func TestMulDiv(t *testing.T) {
	for _, c := range [][4]int64{{5, 1, 2, 3}, {-5, 1, 2, -3}, {5, -1, 2, -3}, {-5, -1, 2, 3}, {0, -9, 4, 0}, {7, 3, 10, 2},
		{math.MaxInt64, math.MaxInt64, math.MaxInt64, math.MaxInt64}, {math.MinInt64 + 1, 1 << 62, 1 << 62, math.MinInt64 + 1}} {
		if got := mulDiv(c[0], c[1], c[2]); got != c[3] {
			t.Errorf("%d x %d / %d is %d, not %d", c[0], c[1], c[2], got, c[3])
		}
	}
	r := rand.New(rand.NewPCG(1, 3))
	for range 200_000 {
		a, b, c := random(r, 63), random(r, 63), random(r, 62)
		c = max(c, -c, 1)
		product := new(big.Int).Mul(integer(a), integer(b))
		want := rounded(new(big.Int).Abs(product), integer(c)) // halves away from 0
		if product.Sign() < 0 {
			want.Neg(want)
		}
		if !want.IsInt64() {
			continue // the caller has to make sure that it fits
		}
		if got := mulDiv(a, b, c); want.Cmp(integer(got)) != 0 {
			t.Fatalf("%d x %d / %d is %d, not %v", a, b, c, got, want)
		}
	}
}

func TestClamp(t *testing.T) {
	for v, want := range map[int]int{-9: -2, -2: -2, 0: 0, 3: 3, 4: 3} {
		if got := clamp(v, -2, 3); got != want {
			t.Errorf("%d becomes %d", v, got)
		}
	}
}

func TestLight(t *testing.T) {
	for shade := -128; shade < 128; shade++ {
		want := min(max(int(math.Floor(float64(shade)/4+0.5)), 0), 7)
		if got := light(int8(shade)); got != want {
			t.Errorf("shade %d becomes %d, not %d", shade, got, want)
		}
	}
}

// The nearest power of two is the one with the smallest ratio.
func TestNearestPower(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 4))
	for range 100_000 {
		a, b := 1+r.Int64N(1<<21), 1+r.Int64N(1<<22)
		at := math.Log2(float64(a) / float64(b))
		if frac := at - math.Floor(at); math.Abs(frac-0.5) < 1e-9 {
			continue
		}
		want := 1 << int(min(max(math.Round(at), 0), 6))
		if got := nearestPower(a, b); got != want {
			t.Fatalf("%d / %d becomes %d, not %d", a, b, got, want)
		}
	}
	for v, want := range map[int64]int{1: 1, 2: 2, 3: 4, 5: 4, 6: 8, 45: 32, 46: 64, 64: 64, 1000: 64} {
		if got := nearestPower(v, 1); got != want {
			t.Errorf("%d becomes %d, not %d", v, got, want)
		}
	}
}

// extent makes a level with walls and heights between two numbers.
func extent(r *rand.Rand, low, high [3]int64) *mapv7.Map {
	at := func(k int) int32 { return int32(low[k] + r.Int64N(high[k]-low[k]+1)) }
	m := &mapv7.Map{}
	for range 20 {
		m.Walls = append(m.Walls, mapv7.Wall{X: at(0), Y: at(1)})
		m.Sectors = append(m.Sectors, mapv7.Sector{CeilingZ: at(2), FloorZ: at(2)})
	}
	m.Walls = append(m.Walls, mapv7.Wall{X: int32(low[0]), Y: int32(high[1])}, mapv7.Wall{X: int32(high[0]), Y: int32(low[1])})
	m.Sectors = append(m.Sectors, mapv7.Sector{CeilingZ: int32(low[2]), FloorZ: int32(high[2])})
	return m
}

// 16 steps along x or y are a unit, 256 along z; a unit has 8 parts, y and z are turned round.
func TestFrame(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 5))
	step := [3]int64{16, 16, 256} // of a unit
	for range 3000 {
		var low, high [3]int64
		for k := range low {
			// as large as the format allows, less a bit more than a unit, because the middle lies on a whole one
			size := step[k] * (65535 - 9) / 8
			if r.IntN(2) == 0 {
				size = r.Int64N(size)
			}
			low[k] = math.MinInt32 + r.Int64N(1<<32-size)
			high[k] = low[k] + size
		}
		m := extent(r, low, high)
		f := newFrame(m)
		for k, v := range []int64{f.x, f.y, f.z} {
			if v%step[k] != 0 || 2*v-low[k]-high[k] > step[k] || low[k]+high[k]-2*v > step[k] {
				t.Fatalf("the middle of %d to %d is %d", low[k], high[k], v)
			}
		}
		if p := f.point(f.x+16, f.y+32); p != (cells.Point{X: 8, Y: -16}) || f.height(f.z+256) != -8 || f.height(f.z-512) != 16 {
			t.Fatalf("a unit is %v and %d", p, f.height(f.z+256))
		}
		check := func(what string, got, from, to, all int64) {
			if want := rounded(integer(to-from), integer(all)); want.Cmp(integer(got)) != 0 {
				t.Fatalf("%s %d seen from %d is %d, not %v", what, to, from, got, want)
			}
			if got < -32768 || got > 32767 {
				t.Fatalf("%s %d is out of range, though the level is %d to %d", what, got, low, high)
			}
		}
		for _, w := range m.Walls {
			p := f.point(int64(w.X), int64(w.Y))
			check("x", p.X, f.x, int64(w.X), 2)
			check("y", p.Y, int64(w.Y), f.y, 2)
		}
		for _, s := range m.Sectors {
			check("height", int64(f.height(int64(s.FloorZ))), int64(s.FloorZ), f.z, 32)
			check("height", int64(f.height(int64(s.CeilingZ))), int64(s.CeilingZ), f.z, 32)
		}
	}
}

// within fails if something takes too long, which a loop without an end does.
func within(t *testing.T, limit time.Duration, what string, do func()) {
	t.Helper()
	done := make(chan any, 1)
	go func() {
		defer func() { done <- recover() }()
		do()
	}()
	select {
	case e := <-done:
		if e != nil {
			t.Fatalf("%s: %v", what, e)
		}
	case <-time.After(limit):
		t.Fatalf("%s takes longer than %v", what, limit)
	}
}

func TestFits(t *testing.T) {
	for _, v := range []int64{-32768, 0, 32767} {
		if !fits(cells.Point{X: v}) || !fits(cells.Point{Y: v}) {
			t.Errorf("%d is a position", v)
		}
	}
	for _, v := range []int64{-32769, 32768} {
		if fits(cells.Point{X: v}) || fits(cells.Point{Y: v}) {
			t.Errorf("%d is no position", v)
		}
	}
}

// A slope is as steep as the player's file says, and falls to the right of the first wall, seen on a
// map whose y grows downwards. Here y grows upwards, so to the right of a wall to the east is south.
func TestSlope(t *testing.T) {
	for _, c := range []struct {
		dx, dy      int64
		slope       int16
		east, north int
	}{
		{1024, 0, 4096, 0, 4096}, {-7, 0, 4096, 0, -4096}, {0, 512, 4096, 4096, 0}, {0, -1, 4096, -4096, 0},
		{300, 400, 5000, 4000, 3000}, {-300, 400, -5000, -4000, 3000}, {1024, 0, -32768, 0, -32767}, {0, 0, 4096, 0, 0}, {1024, 0, 0, 0, 0},
		{1 << 20, 1, 100, 0, 100},
	} {
		if e, n := slopeAlong(t, c.dx, c.dy, c.slope); e != c.east || n != c.north {
			t.Errorf("%+v becomes %d, %d", c, e, n)
		}
	}
	r := rand.New(rand.NewPCG(1, 6))
	f := func(v int64) *big.Float { return new(big.Float).SetPrec(300).SetInt64(v) }
	for range 60_000 {
		dx, dy, s := random(r, 20), random(r, 20), int16(r.Uint32()) // 8 times as far as a level can reach
		if dx == 0 && dy == 0 {
			continue
		}
		length := f(0).Sqrt(f(0).Add(f(0).Mul(f(dx), f(dx)), f(0).Mul(f(dy), f(dy))))
		east, north := slopeAlong(t, dx, dy, s)
		for _, v := range []struct {
			got int
			d   int64
		}{{east, dy}, {north, dx}} {
			want, _ := f(0).Quo(f(0).Mul(f(int64(s)), f(v.d)), length).Float64()
			want = min(max(want, -32767), 32767)
			if math.Abs(want-float64(v.got)) > 0.5001 {
				t.Fatalf("slope %d along %d, %d: %d instead of %f", s, dx, dy, v.got, want)
			}
		}
	}
}

// slopeAlong is the slope of a room whose first wall goes that far.
func slopeAlong(t *testing.T, dx, dy int64, slope int16) (east, north int) {
	b := &builder{shape: &shape{geometry: &geometry{m: &mapv7.Map{Walls: []mapv7.Wall{
		{X: int32(-dx / 2), Y: int32(-dy / 2), Next: 1}, {X: int32(dx - dx/2), Y: int32(dy - dy/2)}}}}}}
	s := b.slope(&mapv7.Sector{}, mapv7.Sloped, slope)
	if s == nil {
		return 0, 0
	}
	if at := (cells.Point{X: int64(s.X), Y: int64(s.Y)}); at != b.frame.point(-dx/2, -dy/2) {
		t.Fatalf("the slope starts at %v", at)
	}
	return s.East, s.North
}

// A damaged file can hold walls that are longer than any level. They are refused later, but until
// then nothing may break.
func TestSlopeOfHugeWall(t *testing.T) {
	const most = 1<<32 - 1
	for _, d := range [][2]int64{{most, 0}, {0, -most}, {most, most}, {1 << 31, 1 << 31}, {1 << 31, 0}, {-3037000500, 1}, {most, 65536}, {1 << 30, 1 << 30}} {
		within(t, 5*time.Second, "the slope along a huge wall", func() { slopeAlong(t, d[0], d[1], 32767) })
	}
}

// Where a corner is on its way.
func TestPaths(t *testing.T) {
	quarter := rotation(100, -200, turn/4) // from +x towards +y
	if x, y := quarter(share{1, 1}, 1100, -190); x != 90 || y != 800 {
		t.Errorf("after a quarter turn, the corner is at %d, %d", x, y)
	}
	if x, y := quarter(share{0, 1}, 1100, -190); x != 1100 || y != -190 {
		t.Errorf("before it starts to turn, the corner is at %d, %d", x, y)
	}
	if x, y := shift(-300, 10)(share{1, 4}, 5, 6); x != -70 || y != 9 { // -75; 2.5, halves up
		t.Errorf("after a quarter of its way, the corner is at %d, %d", x, y)
	}
	r := rand.New(rand.NewPCG(1, 7))
	for range 50_000 {
		by, part := r.IntN(2*turn)-turn, r.Int64N(1025)
		px, py, x, y := random(r, 20), random(r, 20), random(r, 20), random(r, 20)
		gx, gy := rotation(px, py, by)(share{part, 1024}, x, y)
		a := math.Floor(float64(by)*float64(part)/1024+0.5) * 2 * math.Pi / turn
		dx, dy := float64(x-px), float64(y-py)
		wx, wy := float64(px)+dx*math.Cos(a)-dy*math.Sin(a), float64(py)+dx*math.Sin(a)+dy*math.Cos(a)
		if math.Abs(wx-float64(gx)) > 0.52 || math.Abs(wy-float64(gy)) > 0.52 {
			t.Fatalf("%d, %d turned by %d x %d/1024 around %d, %d is %d, %d, not %f, %f", x, y, by, part, px, py, gx, gy, wx, wy)
		}
	}
	// the moments that are looked at, with a late start and an early end
	v := mover{at: shift(1024, 0), begin: 64, end: 32}
	for k, want := range [cells.Poses]int64{256, 416, 576, 736, 896} { // 1,024 x (64 + 160 k / 4) / 256
		if x, y := v.moment(k, cells.Poses-1, 0, 5); x != want || y != 5 {
			t.Errorf("at moment %d, the corner is at %d, %d, not %d", k, x, y, want)
		}
	}
}
