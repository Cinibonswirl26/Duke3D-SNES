// SPDX-License-Identifier: GPL-2.0-or-later

package spec

import "fmt"

// valid checks what engine/include/draw.inc asks of whoever writes a list.
func valid(v *View, horizon int, images []Image, list []Command) error {
	if n := Bytes(list); n > ListBytes {
		return fmt.Errorf("the list has %d bytes", n)
	}
	later, width := 0, 0
	var x0, n int
	var s, u []int
	var check func(c *Command, inside bool, from, to int) error
	check = func(c *Command, inside bool, from, to int) error {
		signed := func(k int) int { return int(int16(c.W[k])) }
		switch c.Op {
		case Wall, Plain, Bare:
			x0, n = int(c.W[0]&255), int(c.W[0]>>8)
			if n < 1 || x0 < from || x0+n > to {
				return fmt.Errorf("columns %d to %d of %d to %d", x0, x0+n-1, from, to-1)
			}
			s, u = nil, nil
			if c.Op != Bare {
				s = steps(c.W[1:], n)
				for _, k := range s {
					if k < MinScale || k > MaxScale {
						return fmt.Errorf("the scale is %d", k)
					}
				}
			}
			if c.Op == Wall {
				last := int64(int32(uint32(c.W[6])<<16|uint32(c.W[5]))) + int64(n-1)*int64(int32(uint32(c.W[8])<<16|uint32(c.W[7])))
				if last > 32767<<16 || last < -32768<<16 {
					return fmt.Errorf("u x s / 64 is %d", last>>16)
				}
				u = steps(c.W[5:], n)
			}
		case Solid, Top, Bottom:
			if s == nil {
				return fmt.Errorf("a flat edge has no scale")
			}
			if signed(0) < signed(1) {
				return fmt.Errorf("the edges of command %d are the wrong way round", c.Op)
			}
		case TopLines, BottomLines:
			for k := 0; k < 8; k += 4 {
				at, step := int64(int32(uint32(c.W[k+1])<<16|uint32(c.W[k]))), int64(int32(uint32(c.W[k+3])<<16|uint32(c.W[k+2])))
				if end := at + step*int64(n-1); end > 32767<<16 || end < -32768<<16 {
					return fmt.Errorf("an edge ends at row %d", end>>16)
				}
			}
		case Ceiling, Floor, CeilingSlope, FloorSlope:
			if p := int(c.W[0] >> 8); p < pageBase || p >= pageBase+42 || (p^x0)&1 != 0 {
				return fmt.Errorf("gradient page %#x at column %d", p, x0)
			}
			if c.Op >= CeilingSlope {
				for _, k := range []int{0, n - 1} {
					if at := (int(c.W[1]) + k*signed(2)) >> 8; at < 0 || at > 255-v.H {
						return fmt.Errorf("a gradient begins at row %d", at)
					}
				}
			}
		case Upper, Lower, Flipped, Masked, MaskedFlipped:
			w := c.W[:]
			if c.Op >= Flipped {
				w = w[1:]
			}
			if u == nil {
				return fmt.Errorf("a texture has no columns")
			}
			if int(w[1]&255) != horizon || w[2] < 2048 || w[2] > 32767 || int(w[3]) != min(32767, 1<<26/int(w[2])) || w[4]&0xFC0 != 0 || w[4] < 0x8000 {
				return fmt.Errorf("a texture has the words %v", w[:5])
			}
			if light := int(w[0]) >> v.LightShift; light > 7 || int(w[0])&(1<<v.LightShift-1) > 63 {
				return fmt.Errorf("a texture has light %d", light)
			}
		case Later:
			from, n := int(c.W[0]&255), int(c.W[0]>>8)
			later, width = later+1, width+n
			if inside || n < 1 || from+n > v.W {
				return fmt.Errorf("something is put off wrongly")
			}
			for i := range c.Sub {
				if err := check(&c.Sub[i], true, from, from+n); err != nil {
					return err
				}
			}
			width := n
			if len(c.Sub) == 1 && c.Sub[0].Op == Sprite {
				w := c.Sub[0].W
				top, bottom := high(int(w[0]), int(w[2])), high(int(w[1]), int(w[2]))
				found := false
				for _, img := range images {
					first, last := int(w[4]), int(w[4])+(width-1)*int(int16(w[5]))
					row := int(w[6]&63) + (top-bottom-1)*int(w[3])>>8
					found = found || int(w[7]>>8) == img.Bank && int(w[6]>>12) == img.Slot && int(w[6]&63) == img.Row && top > bottom &&
						min(first, last)>>8 >= img.Column && max(first, last)>>8 < img.Column+img.Columns && row < img.Row+img.Rows
				}
				if !found {
					return fmt.Errorf("a picture is read outside of its place: %v in %d columns", w, width)
				}
			}
		case Window, Sprite:
			if !inside {
				return fmt.Errorf("command %d stands alone", c.Op)
			}
		}
		return nil
	}
	for i := range list {
		if err := check(&list[i], false, 0, v.W); err != nil {
			return fmt.Errorf("command %d: %w", i, err)
		}
	}
	if later > MaxLater || width > LaterWidth {
		return fmt.Errorf("%d things with %d columns are put off", later, width)
	}
	return nil
}
