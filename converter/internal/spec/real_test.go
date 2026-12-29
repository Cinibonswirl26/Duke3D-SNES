// SPDX-License-Identifier: GPL-2.0-or-later

package spec

import (
	"fmt"
	"math/rand"
	"os"
	"testing"

	"slipway/internal/build"
	"slipway/internal/level"
)

// TestRealViews compares views of the player's own levels, if there are any. It prints numbers only.
func TestRealViews(t *testing.T) {
	path := os.Getenv("SLIPWAY_GRP")
	if path == "" {
		t.Skip("SLIPWAY_GRP does not name a file")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	e, err := build.Convert(data, build.FirstEpisode)
	if err != nil {
		t.Fatal(err)
	}
	black := make([]byte, 0x8000)
	for n, l := range e.Levels {
		for _, shape := range []string{"tall", "wide"} {
			views(t, fmt.Sprintf("level %d %s", n+1, shape), l, shape, 300, func(int) []byte { return black })
		}
	}
}

func views(t *testing.T, name string, l *level.Level, shape string, count int, bank func(int) []byte) {
	rnd := rand.New(rand.NewSource(1))
	v := testView(shape)
	w := &Walker{View: v, Level: l, Images: make([]Image, 1024)}
	for i := range w.Images {
		w.Images[i] = Image{Slot: 8, Columns: 32, Rows: 32}
	}
	off := make([]int, 6)
	same, close, wrong := 0, 0, 0
	var across, down, shades [4]int
	flats, strange, compared, all := 0, 0, 0, 0
	full, gaps, seen, twice, never, size, most, later, near := 0, 0, 0, 0, 0, 0, 0, 0, 0
	for seen < count {
		cam, ok := camera(l, v, rnd)
		if !ok {
			continue
		}
		seen++
		var o [6]int
		p, rays, _ := compare(w, bank, cam, o[:])
		if err := valid(v, cam.Horizon, w.Images, w.List); err != nil {
			t.Fatalf("%s: %#v: %v", name, cam, err)
		}
		tooNear, err := textures(w, cam, rays, p.Labels, across[:], down[:], shades[:])
		near += tooNear
		if err != nil {
			t.Fatalf("%s: %#v: %v", name, cam, err)
		}
		if w.Full {
			full++
			continue
		}
		gaps += w.Gaps
		if w.LeftOut == 0 {
			a, b, c := things(w, cam, rays)
			same, close, wrong = same+a, close+b, wrong+c
			a, b = beside(w, cam)
			flats, strange = flats+a, strange+b
		}
		size, most, later = max(size, w.Size), max(most, w.Most), max(later, w.Later)
		compared, all = max(compared, w.Compared), all+w.Compared
		for i, n := range o {
			off[i] += n
		}
		for _, n := range p.Painted {
			if n > 1 {
				twice++
			} else if n == 0 {
				never++
			}
		}
	}
	t.Logf("%s: %d views, full %d, gaps %d, painted twice %d, never %d; list %d, openings %d, later %d; off by 0, 1, ...: labels %v, texels across %v, down %v, shades %v; too near %d; things %d, beside %d, wrong %d; flat pictures %d, beside them %d; objects compared %d, at most %d a view",
		name, seen, full, gaps, twice, never, size, most, later, off, across, down, shades, near, same, close, wrong, flats, strange, all, compared)
	if gaps > 0 || twice > 0 || never > 0 {
		t.Errorf("%s: %d gaps, %d pixels painted twice and %d never", name, gaps, twice, never)
	}
	sum := func(counts []int) (n int) {
		for _, c := range counts {
			n += c
		}
		return n
	}
	for what, c := range map[string]struct{ over, of, limit int }{ // at most one pixel in limit
		"labels more than a pixel off":  {sum(off[2:]), sum(off), 10_000},
		"texels across more than 1 off": {sum(across[2:]), sum(across[:]), 5_000},
		"texels down more than 1 off":   {sum(down[2:]), sum(down[:]), 1_000_000},
		"shades more than a step off":   {sum(shades[2:]), sum(shades[:]), 1_000_000},
		"objects more than a pixel off": {wrong, same + close + wrong, 2_000},
		"texels beside a flat picture":  {strange, flats, 500_000},
	} {
		if c.over*c.limit > c.of {
			t.Errorf("%s: %s: %d of %d pixels", name, what, c.over, c.of)
		}
	}
}
