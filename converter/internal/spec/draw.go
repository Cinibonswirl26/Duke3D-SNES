// SPDX-License-Identifier: GPL-2.0-or-later

// Package spec is the reference for what the GSU does. This file draws a list of commands with
// the same 16-bit arithmetic as engine/gsu/draw.gsu and sprites.gsu, so the pictures are the same byte
// for byte. The commands are described in engine/include/draw.inc.
package spec

import "fmt"

// View is one of the two window shapes.
type View struct {
	Name       string
	W, H       int
	LightShift int
	// FocalX and FocalY are the focal lengths in columns and rows, times 65,536.
	FocalX, FocalY int64
	Tables         []byte // the first 24 KB or so of the table bank: reciprocals, then gradients
}

const (
	gradientAt  = 0x2000 // in the table bank
	skyClass    = 16
	waterClass  = 17
	pageBase    = 0xA0
	MinScale    = 129
	MaxScale    = 32700
	ListBytes   = 8192
	MaxLater    = 48
	LaterWidth  = 640
	stretchFrom = 15 // high byte of the scale from which a wall counts as near
)

// NewView returns a window shape, "tall" or "wide". tables is what tools/tables.py writes for it.
func NewView(name string, tables []byte) (*View, error) {
	v := &View{Name: name, W: 112, H: 128, LightShift: 11, FocalX: 56 << 16, FocalY: 128 << 16, Tables: tables}
	switch name {
	case "tall":
	case "wide":
		v.W, v.H, v.LightShift, v.FocalX, v.FocalY = 128, 88, 12, 64<<16, 4793490 // 512/7
	default:
		return nil, fmt.Errorf("there is no window shape %q", name)
	}
	if len(tables) != gradientAt+21*512 {
		return nil, fmt.Errorf("the tables for the window have %d bytes", len(tables))
	}
	return v, nil
}

// WalkView returns a window shape that is good for finding out what is in view, but not for its colours.
func WalkView(name string) (*View, error) {
	tables := make([]byte, gradientAt+21*512)
	for m := range 4096 {
		r := min(32767, (1<<22+max(m, 1)-1)/max(m, 1))
		tables[2*m], tables[2*m+1] = byte(r), byte(r>>8)
	}
	return NewView(name, tables)
}

func (v *View) reciprocal(m int) int { return int(v.Tables[2*m]) | int(v.Tables[2*m+1])<<8 }

// Op is a command of a draw list.
type Op uint8

const (
	Next Op = iota
	Wall
	Plain
	Bare
	Solid
	Top
	Bottom
	TopLines
	BottomLines
	Close
	Ceiling
	Floor
	CeilingSlope
	FloorSlope
	Upper
	Lower
	Flipped
	Masked
	MaskedFlipped
	Later
	Window
	Sprite
	opCount
)

// Words is how many words follow each command.
var Words = [opCount]int{0, 9, 5, 1, 2, 2, 2, 8, 8, 0, 1, 1, 3, 3, 5, 5, 6, 6, 6, 2, 0, 8}

// Which rows a texture fills: words of Flipped, Masked and MaskedFlipped.
const (
	RowsUpper = 6
	RowsOpen  = 8
	RowsLower = 10
)

// Command is one command with its words. Sub holds what Later puts off, without its last Next; the
// second word of a Later, the length, is left out.
type Command struct {
	Op  Op
	W   [9]uint16
	Sub []Command
}

// Bytes is the length of a list in Game Pak RAM, with the Next that ends it.
func Bytes(list []Command) int {
	n := 2
	for _, c := range list {
		n += 2 + 2*Words[c.Op]
		if c.Op == Later {
			n += Bytes(c.Sub)
		}
	}
	return n
}

// Pack is the reverse of Parse.
func Pack(list []Command) []uint16 {
	var out []uint16
	for _, c := range list {
		out = append(append(out, uint16(c.Op)), c.W[:Words[c.Op]]...)
		if c.Op == Later {
			sub := Pack(c.Sub)
			out[len(out)-1] = uint16(2 * len(sub))
			out = append(out, sub...)
		}
	}
	return append(out, uint16(Next))
}

// Parse reads the words of a list in which commands are numbered as above.
func Parse(words []uint16) ([]Command, error) {
	list, rest, err := parse(words, 0)
	if err == nil && len(rest) > 0 {
		err = fmt.Errorf("%d words follow the end of the list", len(rest))
	}
	return list, err
}

func parse(words []uint16, depth int) (list []Command, rest []uint16, err error) {
	for {
		if len(words) == 0 {
			return nil, nil, fmt.Errorf("the list has no end")
		}
		op := words[0]
		words = words[1:]
		if op >= uint16(opCount) || Words[op] > len(words) || Op(op) == Later && depth > 0 {
			return nil, nil, fmt.Errorf("a command is wrong or cut off")
		}
		if Op(op) == Next {
			return list, words, nil
		}
		c := Command{Op: Op(op)}
		copy(c.W[:], words[:Words[op]])
		words = words[Words[op]:]
		if c.Op == Later {
			c.W[1] = 0
			if c.Sub, words, err = parse(words, depth+1); err != nil {
				return nil, nil, err
			}
		}
		list = append(list, c)
	}
}

// Counts is the work that a list makes, in the units that docs/results.md gives costs for.
type Counts struct {
	Pieces, FlatColumns, LineColumns, Fills, FillColumns, FillPixels int
	WallColumns, WallPixels, WallRepeats, LargeColumns, LargePixels  int
	Later, LaterColumns, SpriteColumns, SpritePixels                 int
}

type span struct{ from, to int }

type saved struct {
	x0          int
	top, bottom []int
	list        []Command
	label       int32
}

// Picture is a picture that is being drawn. Rows are counted from 1.
type Picture struct {
	*View
	Pixels  []byte // row 1 first, W bytes each
	Painted []byte // how often walls, floors and ceilings drew each pixel
	Counts  Counts
	Horizon int     // row, counted from 1
	Label   int32   // if Labels is not nil, every pixel of a wall, floor or ceiling gets the
	Labels  []int32 // label that was set when it was drawn
	Things  []int32 // the same for things that are drawn later

	bank        func(int) []byte // the 32 KB of a ROM bank
	top, bottom []int            // the window that is still open in each column
	x0, n       int              // the piece
	s, u        []int
	rows        map[Op][]span // by the command that fills them
	later       []saved
	window      *saved
}

// NewPicture returns a picture that reads textures from the banks of a ROM.
func NewPicture(v *View, bank func(int) []byte) *Picture {
	return &Picture{View: v, bank: bank}
}

// Clear starts a new picture. The horizon counts from 0.
func (p *Picture) Clear(horizon int) {
	p.Horizon = horizon + 1
	p.Pixels, p.Painted = make([]byte, p.W*p.H), make([]byte, p.W*p.H)
	p.Counts = Counts{}
	p.top, p.bottom = make([]int, p.W), make([]int, p.W)
	for x := range p.W {
		p.top[x], p.bottom[x] = 1, p.H+1
	}
	p.later, p.rows, p.window = nil, nil, nil
}

// Open tells whether any of the columns from x0 to x1 - 1 still has rows without a wall.
func (p *Picture) Open(x0, x1 int) bool {
	for x := x0; x < x1; x++ {
		if p.top[x] < p.bottom[x] {
			return true
		}
	}
	return false
}

// Draw draws a whole list.
func (p *Picture) Draw(horizon int, list []Command) {
	p.Clear(horizon)
	for i := range list {
		p.Run(&list[i])
	}
	p.DrawLater()
}

// DrawLater draws what was put off, the last thing first.
func (p *Picture) DrawLater() {
	for i := len(p.later) - 1; i >= 0; i-- {
		p.window = &p.later[i]
		p.Label = p.window.label
		for k := range p.window.list {
			p.Run(&p.window.list[k])
		}
	}
	p.window = nil
}

// high is the FMULT of the GSU: the top 16 bits of a signed product.
func high(a, b int) int { return int(int16(a)) * int(int16(b)) >> 16 }

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// steps returns the top words of a 16.16 number that is stepped from column to column.
func steps(w []uint16, n int) []int {
	at, step := uint32(w[1])<<16|uint32(w[0]), uint32(w[3])<<16|uint32(w[2])
	out := make([]int, n)
	for i := range out {
		out[i] = int(at >> 16)
		at += step
	}
	return out
}

// Run draws one command.
func (p *Picture) Run(c *Command) {
	w := c.W[:]
	switch c.Op {
	case Wall, Plain, Bare:
		p.x0, p.n = int(w[0]&255), int(w[0]>>8)
		p.rows = map[Op][]span{}
		p.Counts.Pieces++
		if c.Op != Bare {
			p.s = steps(w[1:], p.n)
		}
		if c.Op == Wall {
			p.u = steps(w[5:], p.n)
		}
	case Solid:
		p.flat(w, Ceiling, Upper, Floor)
	case Top:
		p.flat(w, Ceiling, Upper, Window)
	case Bottom:
		p.flat(w, Window, Lower, Floor)
	case TopLines:
		p.lines(w, Ceiling, Upper, Window)
	case BottomLines:
		p.lines(w, Window, Lower, Floor)
	case Close:
		rows := make([]span, p.n)
		for i := range rows {
			x := p.x0 + i
			rows[i] = span{p.top[x], p.bottom[x]}
			p.top[x], p.bottom[x] = 0, 0
		}
		p.rows[Floor] = rows
	case Ceiling, Floor:
		p.fill(c.Op, w[0], (128-p.Horizon)<<8, 0)
	case CeilingSlope:
		p.fill(Ceiling, w[0], int(w[1]), int(w[2]))
	case FloorSlope:
		p.fill(Floor, w[0], int(w[1]), int(w[2]))
	case Upper, Lower:
		p.texture(p.rows[c.Op], w, false, false)
	case Flipped, Masked, MaskedFlipped:
		rows := p.rows[Upper]
		if w[0] == RowsLower {
			rows = p.rows[Lower]
		} else if w[0] == RowsOpen {
			rows = make([]span, p.n)
			for i := range rows {
				rows[i] = span{p.top[p.x0+i], p.bottom[p.x0+i]}
			}
		}
		p.texture(rows, w[1:], c.Op != Flipped, c.Op != Masked)
	case Later:
		x0, n := int(w[0]&255), int(w[0]>>8)
		p.later = append(p.later, saved{x0, append([]int(nil), p.top[x0:x0+n]...), append([]int(nil), p.bottom[x0:x0+n]...), c.Sub, p.Label})
		p.Counts.Later++
		p.Counts.LaterColumns += n
	case Window:
		copy(p.top[p.window.x0:], p.window.top)
		copy(p.bottom[p.window.x0:], p.window.bottom)
	case Sprite:
		p.sprite(w)
	}
}

// cut cuts the open window of every column at two rows. The parts are named after the command that
// fills them; Window is the one that stays open.
func (p *Picture) cut(first, second []int, parts [3]Op) {
	out := [3][]span{make([]span, p.n), make([]span, p.n), make([]span, p.n)}
	for i := range p.n {
		x := p.x0 + i
		low, high := p.top[x], p.bottom[x]
		a := min(max(int(int16(first[i])), low), high)
		b := min(max(int(int16(second[i])), a), high)
		out[0][i], out[1][i], out[2][i] = span{low, a}, span{a, b}, span{b, high}
		p.top[x], p.bottom[x] = 0, 0
		for k, part := range parts {
			if part == Window {
				p.top[x], p.bottom[x] = out[k][i].from, out[k][i].to
			}
		}
	}
	for k, part := range parts {
		if part != Window {
			p.rows[part] = out[k]
		}
	}
}

func (p *Picture) flat(w []uint16, parts ...Op) {
	first, second := make([]int, p.n), make([]int, p.n)
	for i := range p.n {
		first[i] = p.Horizon - high(int(w[0]), p.s[i])
		second[i] = p.Horizon - high(int(w[1]), p.s[i])
	}
	p.Counts.FlatColumns += p.n
	p.cut(first, second, [3]Op(parts))
}

func (p *Picture) lines(w []uint16, parts ...Op) {
	p.Counts.LineColumns += p.n
	p.cut(steps(w, p.n), steps(w[4:], p.n), [3]Op(parts))
}

// fill fills a floor or a ceiling with a gradient.
func (p *Picture) fill(part Op, word uint16, start, step int) {
	p.Counts.Fills++
	page := int(word>>8) - pageBase
	for i, r := range p.rows[part] {
		at := gradientAt + (page^i&1)*256 + ((start+i*step)&0xFFFF)>>8
		p.Counts.FillColumns++
		p.Counts.FillPixels += r.to - r.from
		for y := r.from; y < r.to; y++ {
			k := (y-1)*p.W + p.x0 + i
			p.Pixels[k] = p.Tables[at+y] - byte(word)
			p.mark(k)
		}
	}
}

func (p *Picture) texture(rows []span, w []uint16, masked, flipped bool) {
	light, vh, scale, perTexel, tex := int(w[0]), int(w[1]), int(w[2]), int(w[3]), int(w[4])
	bank := p.bank(tex & 0x7F)
	for i, r := range rows {
		if r.from == r.to {
			continue
		}
		p.Counts.WallColumns++
		p.Counts.WallPixels += r.to - r.from
		s, u := p.s[i], p.u[i]
		near := s>>8 >= stretchFrom
		if near && s >= scale && !masked && !flipped {
			p.large(i, r, s, u, light, vh, scale, perTexel, tex, bank)
			continue
		}
		var d int // depth, for the shade
		if near {
			d = p.reciprocal(s >> 3)
			u, d = high(d, u)&0xFFFF>>3, d>>3
		} else {
			d = p.reciprocal(s)
			u = high(d, u)
		}
		col := ((u + light) & 63) << 6
		page := (col | tex) & 0x7F00
		step := (int(int16(d))*int(int16(scale)) + 0x8000) >> 16
		v := ((r.from-vh&0xFF)*step + vh>>2) & 0x3FFF
		shade := min(8, ((d+light)&0xFFFF)>>p.LightShift) + b2i(masked)
		repeat := high(s, perTexel)
		until := high(0x3FFF-v, repeat) + 1
		at, back := v+(col&0xFF)<<8, 0x4000
		if flipped {
			at, back, step = 0x3FFF-v+(col&0xFF)<<8, -0x4000, -step
		}
		for y := r.from; y < r.to; {
			m := min(until, r.to-y)
			for j := range m {
				texel := int(bank[page|((at+step*j)&0xFFFF)>>8])
				if !masked || texel >= shade {
					p.Pixels[(y-1+j)*p.W+p.x0+i] = byte(texel - shade)
					if masked && p.Things != nil {
						p.Things[(y-1+j)*p.W+p.x0+i] = p.Label
					}
				}
			}
			y, at = y+m, at+step*m-back
			// texels left before the texture repeats again: 64, less what the last run went too far
			left := 4 * at
			if !flipped {
				left = 4 * ^at
			}
			until = high(int(int16(left))>>2+0x4000, repeat) + 1
			if y < r.to {
				p.Counts.WallRepeats++
			}
		}
		if !masked {
			for y := r.from; y < r.to; y++ {
				p.mark((y-1)*p.W + p.x0 + i)
			}
		}
	}
}

// large draws a column whose texels are at least 4 rows high.
func (p *Picture) large(i int, r span, s, u, light, vh, scale, perTexel, tex int, bank []byte) {
	d, tall := p.reciprocal(s>>3), high(s, perTexel) // tall: rows per texel, 8.8
	col := ((high(d, u)&0xFFFF>>3 + light) & 63) << 6
	at := tex&0xFF00 | col
	below, eye := r.from-vh&0xFF, vh>>8
	texel := int(int16(below*(high(d, scale)>>3)+vh>>2-176)) >> 8
	end := (4*(texel+1)-eye)*tall>>2 + 255 // row of its lower edge, 8.8
	shade := (d>>3 + light) >> p.LightShift
	for y := r.from; y < r.to; {
		rows := (end>>8 - below - (y - r.from) + 128) & 255 // -128 to 127, plus 128
		for m := min(rows-128, r.to-y); m > 0; m-- {
			k := (y-1)*p.W + p.x0 + i
			p.Pixels[k] = bank[(at|texel&63)&0x7FFF] - byte(shade)
			p.mark(k)
			y++
		}
		texel, end = texel+1, end+tall
	}
	p.Counts.LargeColumns++
	p.Counts.LargePixels += r.to - r.from
}

func (p *Picture) mark(k int) {
	p.Painted[k]++
	if p.Labels != nil {
		p.Labels[k] = p.Label
	}
}

func (p *Picture) sprite(w []uint16) {
	s, step, u, du := int(w[2]), int(w[3]), int(w[4]), int(w[5])
	top := int(int16(p.Horizon - high(int(w[0]), s)))
	bottom := int(int16(p.Horizon - high(int(w[1]), s)))
	page, row, shade, bank := int(w[6]&0x7000), int(w[6]&0x3F), int(w[7]&0xFF), p.bank(int(w[7]>>8))
	for i := range p.window.top {
		a, b := max(p.window.top[i], top), min(p.window.bottom[i], bottom)
		col := u >> 8 << 6
		u = (u + du) & 0xFFFF
		p.Counts.SpriteColumns++
		if a >= b {
			continue
		}
		p.Counts.SpritePixels += b - a
		at := (a-top)*step&0xFFFF + (col&0xFF|row)<<8
		for y := a; y < b; y++ {
			texel := int(bank[(col|page)&0x7F00|at&0xFFFF>>8])
			if texel >= shade {
				p.Pixels[(y-1)*p.W+p.window.x0+i] = byte(texel - shade)
				if p.Things != nil {
					p.Things[(y-1)*p.W+p.window.x0+i] = p.Label
				}
			}
			at += step
		}
	}
}
