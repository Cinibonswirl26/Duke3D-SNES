// SPDX-License-Identifier: GPL-2.0-or-later

package build

import (
	"cmp"
	"math/bits"
	"slices"

	"slipway/internal/cells"
	"slipway/internal/level"
	"slipway/internal/mapv7"
	"slipway/internal/pictures"
)

// shrink halves a number of texels until it fits.
func shrink(n, most int) int {
	for n > most {
		n = (n + 1) / 2
	}
	return n
}

func (b *builder) objects() {
	for i := range b.m.Sprites {
		p := &b.m.Sprites[i]
		tile := b.store.Tile(int(p.Pic))
		if p.Pic <= speedObject || p.Stat&mapv7.SpriteInvisible != 0 || tile == nil || p.RepeatX == 0 || p.RepeatY == 0 {
			b.note.Hidden++
			continue
		}
		if p.Stat&mapv7.SpriteOnFloor != 0 {
			b.note.OnFloor++
			continue
		}
		at, ok := b.place(p)
		if !ok {
			b.note.Outside++
			continue
		}
		// at repeat 64, a texel is a unit large
		tall := max(1, tile.H*int(p.RepeatY)/8)
		low := b.frame.height(int64(p.Z)) + (int(p.OffsetY)+tile.Y)*int(p.RepeatY)/8
		if p.Stat&mapv7.SpriteCentred != 0 {
			low -= tall / 2
		}
		o := level.Object{X: int(at.X), Y: int(at.Y), Low: low, High: low + tall, Light: light(p.Shade),
			Blocks: p.Stat&mapv7.SpriteBlocks != 0, BlocksShots: p.Stat&mapv7.SpriteBlocksShots != 0}
		if o.Low < -32768 || o.High > 32767 {
			b.note.Outside++
			continue
		}
		swap := b.colour(p.Pal)
		half := max(1, tile.W*int(p.RepeatX)/16)
		var touches func(side *cells.Edge) bool
		if p.Stat&mapv7.SpriteOnWall == 0 {
			o.DX, o.Mirrored = half, p.Stat&mapv7.SpriteMirrored != 0
			o.Picture = b.store.Number(int(p.Pic), swap, shrink(tile.W, pictures.ObjectSide), shrink(tile.H, pictures.ObjectSide))
			touches = func(side *cells.Edge) bool { return near(at, side.From[0], side.To[0], int64(half)) }
		} else {
			sin, cos := sine(int(p.Angle)), cosine(int(p.Angle))
			o.X -= int(divide(int64(half)*sin, one))
			o.Y -= int(divide(int64(half)*cos, one))
			o.DX, o.DY = int(divide(2*int64(half)*sin, one)), int(divide(2*int64(half)*cos, one))
			left := cells.Point{X: int64(o.X), Y: int64(o.Y)}
			right := cells.Point{X: int64(o.X + o.DX), Y: int64(o.Y + o.DY)}
			if !fits(left) || !fits(right) {
				b.note.Outside++
				continue
			}
			o.OneSided = p.Stat&mapv7.SpriteOneSided != 0
			o.Flat = b.flat(p, tile.W, tile.H, swap, half, tall)
			touches = func(side *cells.Edge) bool { return cross(left, right, side.From[0], side.To[0]) }
		}
		// from its own piece on through every side that it touches
		in := []int{b.find(int(p.Sector), at)}
		for i := 0; i < len(in); i++ {
			piece := &b.out.Pieces[in[i]]
			for k, e := range piece.Edges() {
				if next := piece.Sides[k].Next; next != level.None && !slices.Contains(in, next) && touches(&e) {
					in = append(in, next)
				}
			}
		}
		for _, piece := range in {
			list := &b.out.Pieces[piece].Objects
			*list = append(*list, len(b.out.Objects))
		}
		b.out.Objects = append(b.out.Objects, o)
	}
}

// aside is how far the middle of an object may lie outside of its room, in 1/8 unit. docs/formats.md says so.
const aside = 24

// steps are the ways to all places that are at most that far away, the shortest ones first.
var steps = func() (out []cells.Point) {
	for x := int64(-aside); x <= aside; x++ {
		for y := int64(-aside); y <= aside; y++ {
			if x*x+y*y <= aside*aside {
				out = append(out, cells.Point{X: x, Y: y})
			}
		}
	}
	slices.SortStableFunc(out, func(p, q cells.Point) int { return cmp.Compare(p.X*p.X+p.Y*p.Y, q.X*q.X+q.Y*q.Y) })
	return out
}()

// place returns the place in its room that is nearest to the middle of an object, if there is one that is near
// enough. Pictures on a wall are often a little behind it.
func (b *builder) place(p *mapv7.Sprite) (at cells.Point, ok bool) {
	at = b.frame.point(int64(p.X), int64(p.Y))
	if p.Sector < 0 || b.find(int(p.Sector), at) != none {
		return at, p.Sector >= 0
	}
	best := len(steps)
	for _, n := range b.pieces[p.Sector] {
		piece := &b.out.Pieces[n]
		if slices.ContainsFunc(piece.Edges(), func(e cells.Edge) bool { return near(at, e.From[0], e.To[0], aside) }) {
			if k := slices.IndexFunc(steps[:best], func(s cells.Point) bool {
				return piece.Contains(cells.Point{X: at.X + s.X, Y: at.Y + s.Y})
			}); k >= 0 {
				best = k
			}
		}
	}
	if best == len(steps) {
		return at, false
	}
	s := steps[best]
	// straight ahead if that is no farther, so that a picture does not go aside on its wall
	sin, cos := sine(int(p.Angle)), cosine(int(p.Angle))
	for k := int64(1); k*k <= s.X*s.X+s.Y*s.Y; k++ {
		if ahead := (cells.Point{X: at.X + divide(k*cos, one), Y: at.Y - divide(k*sin, one)}); b.find(int(p.Sector), ahead) != none {
			return ahead, true
		}
	}
	return cells.Point{X: at.X + s.X, Y: at.Y + s.Y}, true
}

// flat makes the picture of an object that is flat on a wall. It leaves out 1/4 texel at each edge:
// pictures share a texture, and rounding would sometimes show the one beside it.
func (b *builder) flat(p *mapv7.Sprite, w, h, swap, half, tall int) *level.Flat {
	// at most two texels per unit; tall ones may have 64 rows
	most := pictures.ObjectSide
	if tall/8 > 250 {
		most = pictures.Side
	}
	w = max(1, shrink(w, clamp(densest*half/4, 1, pictures.ObjectSide)))
	h = max(1, shrink(h, clamp(densest*tall/8, 1, most)))
	r := b.store.Object(int(p.Pic), swap, w, h)
	bank, slot := pictures.At(r.Place, b.first)
	f := &level.Flat{Along: 16*w - 8, Across: 4*r.Column + 1}
	f.Part = level.Part{Texture: level.Texture{Bank: bank, Slot: slot}, Hangs: level.UpperEdge, Changing: level.None,
		Scale: clamp(int(divide(int64(4*h-2)*2<<14, int64(tall))), 2048, 32767), Down: 4*r.Row + 1}
	if p.Stat&mapv7.SpriteMirrored != 0 {
		f.Along, f.Across = -f.Along, 4*(r.Column+w)-1
	}
	if p.Stat&mapv7.SpriteFlipped != 0 {
		f.Flipped, f.Down = true, 4*(pictures.Side-r.Row-h)+1
	}
	return f
}

// near tells whether a point is at most r away from a line.
func near(p, a, b cells.Point, r int64) bool {
	dx, dy := b.X-a.X, b.Y-a.Y
	x, y := p.X-a.X, p.Y-a.Y
	size := dx*dx + dy*dy
	switch t := x*dx + y*dy; {
	case t <= 0:
	case t >= size:
		x, y = p.X-b.X, p.Y-b.Y
	default:
		// the distance is d / root of size; the squares need more than 64 bits
		d := cells.Turn(a, b, p)
		d = max(d, -d)
		dh, dl := bits.Mul64(uint64(d), uint64(d))
		rh, rl := bits.Mul64(uint64(r*r), uint64(size))
		return dh < rh || dh == rh && dl <= rl
	}
	return x*x+y*y <= r*r
}

// cross tells whether two lines share a point.
func cross(a, b, c, d cells.Point) bool {
	on := func(a, b, p cells.Point) bool { return p == a || p == b || cells.Between(a, b, p) }
	if on(a, b, c) || on(a, b, d) || on(c, d, a) || on(c, d, b) {
		return true
	}
	return (cells.Turn(a, b, c) > 0) != (cells.Turn(a, b, d) > 0) && (cells.Turn(c, d, a) > 0) != (cells.Turn(c, d, b) > 0) &&
		cells.Turn(a, b, c) != 0 && cells.Turn(a, b, d) != 0 && cells.Turn(c, d, a) != 0 && cells.Turn(c, d, b) != 0
}
