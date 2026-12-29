// SPDX-License-Identifier: GPL-2.0-or-later

// Package pictures turns the pictures of the player's game into the textures of docs/formats.md.
package pictures

import (
	"slipway/internal/palette"
)

// Ramps are the colours of the window: 16 ramps of 16 steps. Step 15 is the full colour. Texels have
// steps 8 to 15, called brightness 0 to 7, and light and distance take up to 8 off.
type Ramps [16][3]int // red, green, blue of the full colour, 0 to 63

// Usable are the ramps for textures, floors and ceilings. The status bar has the colours of ramp 7,
// the hardware sprites have those of ramps 12 to 15.
var Usable = []int{0, 1, 2, 3, 4, 5, 6, 8, 9, 10, 11}

const steps = 8

// strength is how much of the full colour a step shows, of 4096. A third power comes close to the way
// the shades of the original darken, although here light can only be taken off as whole steps.
func strength(step int) int { return (step + 1) * (step + 1) * (step + 1) }

// Shown is what the console shows for a step of a ramp: 5 bits each for red, green and blue.
func (r *Ramps) Shown(ramp, step int) [3]int {
	c := r[ramp]
	for i := range c {
		c[i] = (2*c[i]*strength(step)*31 + 63*4096) / (2 * 63 * 4096)
	}
	return c
}

// Colour is the colour of a texel as it is shown, 0 to 63 each. brightness is 0 to 7.
func (r *Ramps) Colour(ramp, brightness int) [3]int {
	c := r.Shown(ramp, steps+brightness)
	for i := range c {
		c[i] = (2*c[i]*63 + 31) / (2 * 31)
	}
	return c
}

// distance weighs green most and blue least, as the eye does.
func distance(a, b [3]int) int {
	r, g, u := a[0]-b[0], a[1]-b[1], a[2]-b[2]
	return 3*r*r + 6*g*g + u*u
}

// Nearest finds the texel for a colour.
func (r *Ramps) Nearest(c [3]int) (ramp, brightness int) {
	best := 1 << 30
	for _, i := range Usable {
		for b := range steps {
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
	for n, ramp := range Usable {
		most, pick := -1, 0
		for i, c := range colours {
			if use[i] == 0 {
				continue
			}
			d := 1 << 20
			for _, k := range Usable[:n] {
				for b := range steps {
					d = min(d, distance(c, out.Colour(k, b)))
				}
			}
			if v := d * (root(use[i]) + 1); v > most {
				most, pick = v, i
			}
		}
		out[ramp] = full(colours[pick])
	}
	// Then move each ramp to where the colours that it shows want it.
	for range 24 {
		var sum [16][3]int64
		var weight [16]int64
		for i, c := range colours {
			if use[i] == 0 {
				continue
			}
			ramp, b := out.Nearest(c)
			s := int64(strength(steps + b))
			w := int64(use[i]) * s
			for k := range c {
				sum[ramp][k] += int64(c[k]) * w
			}
			weight[ramp] += w * s >> 12
		}
		for n := range out {
			if weight[n] == 0 {
				continue
			}
			for k := range out[n] {
				out[n][k] = int(min(63, (sum[n][k]+weight[n]/2)/weight[n]))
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
