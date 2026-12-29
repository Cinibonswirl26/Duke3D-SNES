// SPDX-License-Identifier: GPL-2.0-or-later

// Package pictures turns the pictures of the player's game into the textures of docs/formats.md.
package pictures

import (
	"slipway/internal/palette"
)

// Ramps are the colours of the window: 16 ramps of 8 brightnesses. Brightness 7 is the full colour,
// each step below it is an eighth darker.
type Ramps [16][3]int // red, green, blue of the full colour, 0 to 63

const steps = 8

// Colour is the colour of a texel, 0 to 63 each. brightness is 0 to 7.
func (r *Ramps) Colour(ramp, brightness int) [3]int {
	c := r[ramp]
	for i := range c {
		c[i] = (c[i]*(brightness+1) + steps/2) / steps
	}
	return c
}

// distance weighs green most and blue least, as the eye does.
func distance(a, b [3]int) int {
	r, g, u := a[0]-b[0], a[1]-b[1], a[2]-b[2]
	return 3*r*r + 6*g*g + u*u
}

// Nearest finds the texel for a colour. Of a see-through picture, whose texels are stored plus 1,
// the brightest texel of all does not exist.
func (r *Ramps) Nearest(c [3]int, seeThrough bool) (ramp, brightness int) {
	best := 1 << 30
	for i := range r {
		for b := range steps {
			if seeThrough && i == 15 && b == steps-1 {
				continue
			}
			if d := distance(c, r.Colour(i, b)); d < best {
				best, ramp, brightness = d, i, b
			}
		}
	}
	return ramp, brightness
}

// NewRamps picks ramps for a palette. use says how often each of its colours is needed.
func NewRamps(p *palette.Palette, use *[256]int) *Ramps {
	var colours [256][3]int
	for i, c := range p.Colours {
		colours[i] = [3]int{int(c[0]), int(c[1]), int(c[2])}
	}
	var out Ramps
	// Start with colours that are far from what the ramps so far can show, and often needed.
	for n := range out {
		most, pick := -1, 0
		for i, c := range colours {
			if use[i] == 0 {
				continue
			}
			d := 1 << 20
			for k := range n {
				for b := range steps {
					d = min(d, distance(c, out.Colour(k, b)))
				}
			}
			if v := d * (root(use[i]) + 1); v > most {
				most, pick = v, i
			}
		}
		out[n] = full(colours[pick])
	}
	// Then move each ramp to where the colours that it shows want it.
	for range 24 {
		var sum [16][3]int
		var weight [16]int
		for i, c := range colours {
			if use[i] == 0 {
				continue
			}
			ramp, b := out.Nearest(c, false)
			w := use[i] * (b + 1)
			for k := range c {
				sum[ramp][k] += c[k] * w
			}
			weight[ramp] += w * (b + 1)
		}
		for n := range out {
			if weight[n] == 0 {
				continue
			}
			for k := range out[n] {
				out[n][k] = min(63, (sum[n][k]*steps+weight[n]/2)/weight[n])
			}
		}
	}
	return &out
}

// full is a colour as bright as it can be.
func full(c [3]int) [3]int {
	most := max(c[0], c[1], c[2], 1)
	for i := range c {
		c[i] = c[i] * 63 / most
	}
	return c
}

func root(n int) (r int) {
	for r*r < n {
		r++
	}
	return r
}
