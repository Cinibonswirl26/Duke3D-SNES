// SPDX-License-Identifier: GPL-2.0-or-later

package spec

import (
	"slices"

	"slipway/internal/cells"
	"slipway/internal/level"
)

// Two planes that differ by at most this much at both ends of a side are drawn as one: 1/4 unit.
const nearly = 512 // 1/2,048 unit

// The smallest scale that a texture can have, in 1/16,384.
const minTexels = 2048

// enter draws what is seen of a piece through an opening.
func (w *Walker) enter(o opening) {
	p := &w.Level.Pieces[o.piece]
	room := &w.Level.Rooms[p.Room]
	planes := [2]plane{w.plane(room, true), w.plane(room, false)}
	// The sides that are seen from inside follow each other, from left to right in the picture. So
	// each begins where the one before it ends, whatever rounding does.
	lines := make([]line, len(p.Sides))
	front := make([]bool, len(p.Sides))
	for i := range p.Sides {
		lines[i], front[i] = w.project(p.Sides[i].At, p.Sides[(i+1)%len(p.Sides)].At, w.Entered == 1)
	}
	n := len(p.Sides)
	left := 0
	for left < n-1 && !(front[left] && (lines[left].behind || !front[(left+n-1)%n])) {
		left++
	}
	var sides []int
	at := o.x0
	for k := range n {
		i := (left + k) % n
		if x1 := min(lines[i].x1, o.x1); front[i] && x1 > at {
			lines[i].x0, lines[i].x1 = at, x1
			at = x1
			sides = append(sides, i)
		}
	}
	if len(sides) == 0 {
		w.Gaps++
		if !w.fits(fillBytes) {
			w.end(o.piece, ListLimit)
			return
		}
		w.label(o.piece, level.None, Floor)
		w.dark(o.piece, o.x0, o.x1)
		return
	}
	lines[sides[len(sides)-1]].x1 = o.x1
	w.Work.Pieces++
	w.Work.Sides += n
	w.Work.Seen += len(sides)
	w.Work.Slopes += sloping(room)
	w.objects(p, room, &planes, o, sides, lines)
	for _, i := range sides {
		if w.Full {
			return
		}
		w.side(o.piece, i, &lines[i], room, &planes)
	}
}

// sloping is how many of the planes of a room slope.
func sloping(r *level.Room) (n int) {
	if r.FloorSlope != nil {
		n++
	}
	if r.CeilingSlope != nil {
		n++
	}
	return n
}

// part is a range of columns of a side.
type part struct {
	*line
	x0, x1 int
	legal  bool  // the scale is in range in all columns
	near   int   // it is drawn 2^near times as far away, and as much larger
	s0, s1 int64 // the scale in the first and the last column as it is drawn, 16.16
	step   int64
}

// span describes some columns of a line. near is how much larger it may be drawn; see closest.
func (w *Walker) span(l *line, x0, x1, near int) part {
	t := part{line: l, x0: x0, x1: x1, legal: true, s0: l.scale(x0).at(16), s1: l.scale(x1 - 1).at(16)}
	if t.s0 <= 0 || t.s1 <= 0 { // rounding gave the line a column in which it is behind the viewer
		t.legal, t.s0, t.s1 = false, MaxScale<<16, MaxScale<<16
		return t
	}
	for t.near < near && max(t.s0, t.s1)>>t.near > MaxScale<<16 {
		t.near++
	}
	within := func(s int64) int64 { return min(max(s, MinScale<<16), MaxScale<<16) }
	t.s0, t.s1 = t.s0>>t.near, t.s1>>t.near
	if t.s0 != within(t.s0) || t.s1 != within(t.s1) {
		t.legal, t.near, t.s0 = false, 0, within(t.s0)
		t.s1 = t.s0
		return t
	}
	t.step = l.k.times(norm(l.dn)).at(16 - t.near)
	// The last column must not leave the range by rounding, so the step is rounded towards 0.
	if end := t.s0 + t.step*int64(x1-1-x0); end != within(end) {
		if way := within(end) - t.s0; way < 0 {
			t.step = -w.steps(-way, x1-x0)
		} else {
			t.step = w.steps(way, x1-x0)
		}
	}
	return t
}

// closest tells how much larger a part with these textures may be drawn, as a power of two.
func closest(look ...level.Part) int {
	n := 3
	for _, p := range look {
		for p.Scale != 0 && p.Scale>>n < minTexels {
			n--
		}
	}
	return n
}

// steps divides a way by the columns on which it is gone.
func (w *Walker) steps(way int64, n int) int64 {
	if n < 2 {
		return 0
	}
	return norm(way).times(w.View.inverse(norm(int64(n - 1)))).at(0)
}

// cuts returns the columns at which a line leaves the range of scales.
func (w *Walker) cuts(l *line, near int) []int {
	out := []int{l.x0, l.x1}
	for _, limit := range []int64{MinScale, MaxScale, MaxScale << near} {
		// where k x (n + c x dn) = limit
		s0, s1 := l.scale(l.x0).at(16)>>16, l.scale(l.x1-1).at(16)>>16
		if (s0 < limit) != (s1 < limit) {
			out = append(out, w.where(l, func(c int) bool { return (l.scale(c).at(16)>>16 < limit) == (s0 < limit) }))
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// where returns the first column in which something that holds at the first one no longer does.
func (w *Walker) where(l *line, holds func(int) bool) int {
	low, high := l.x0, l.x1-1
	for high-low > 1 {
		if c := (low + high) / 2; holds(c) {
			low = c
		} else {
			high = c
		}
	}
	return high
}

func (w *Walker) side(piece, side int, l *line, room *level.Room, planes *[2]plane) {
	s := &w.Level.Pieces[piece].Sides[side]
	var next *neighbour
	near := closest(s.Look...)
	cuts := w.cuts(l, near)
	if s.Next != level.None {
		next = w.look(piece, side, room, planes)
		beyond := &next.edges
		// The floor or the ceiling beyond can be higher than this floor at one end and lower at the other.
		for k := range beyond {
			higher := func(c int) bool { return beyond[k].rowAt(l, c) > planes[1].rowAt(l, c) }
			if first := higher(l.x0); first != higher(l.x1-1) {
				cuts = append(cuts, w.where(l, func(c int) bool { return higher(c) == first }))
			}
		}
		slices.Sort(cuts)
		cuts = slices.Compact(cuts)
	}
	for i := range len(cuts) - 1 {
		if w.Full {
			return
		}
		if !w.Picture.Open(cuts[i], cuts[i+1]) {
			continue
		}
		t := w.span(l, cuts[i], cuts[i+1], near)
		w.emit(piece, side, &t, room, planes, next)
	}
	// Each opening that waits has columns of its own, so there are never more than columns.
	if next != nil && !w.Full && w.Picture.Open(l.x0, l.x1) {
		w.waiting = append(w.waiting, opening{s.Next, l.x0, l.x1, max(l.scale(l.x0).at(16), l.scale(l.x1-1).at(16))})
	}
}

// neighbour is the room on the other side of an opening.
type neighbour struct {
	*level.Room
	planes [2]plane
	edges  [2]plane // the planes that say where the opening ends
	goesOn [2]bool  // it is the same plane on both sides
}

// look describes what is on the other side. Planes that nearly meet are made to meet there. Between two
// skies the opening has no end: what is behind can rise above the ceiling of this room.
func (w *Walker) look(piece, side int, room *level.Room, planes *[2]plane) *neighbour {
	sides := w.Level.Pieces[piece].Sides
	a, b := sides[side].At, sides[(side+1)%len(sides)].At
	other := &w.Level.Rooms[w.Level.Pieces[sides[side].Next].Room]
	w.Work.Openings++
	w.Work.Slopes += sloping(other)
	n := &neighbour{Room: other, planes: [2]plane{w.plane(other, true), w.plane(other, false)}}
	n.edges = n.planes
	for k, sky := range []uint8{level.SkyCeiling, level.SkyFloor} {
		if room.Flags&other.Flags&sky != 0 {
			n.edges[k], n.goesOn[k] = planes[k], true
			continue
		}
		p, q := &planes[k], &n.planes[k]
		n.goesOn[k] = p.height == q.height && p.level == q.level && p.row == q.row && p.d == q.d
		z, u, s, t := room.Ceiling, other.Ceiling, room.CeilingSlope, other.CeilingSlope
		if k == 1 {
			z, u, s, t = room.Floor, other.Floor, room.FloorSlope, other.FloorSlope
		}
		if s == nil && t == nil {
			continue
		}
		meet := true
		for _, at := range []cells.Point{a, b} {
			d := fineHeight(z, s, at) - fineHeight(u, t, at)
			meet = meet && -nearly <= d && d <= nearly
		}
		if meet {
			n.edges[k] = planes[k]
		}
	}
	return n
}

// fineHeight is the height of a plane at a corner, in 1/2,048 unit.
func fineHeight(stored int, s *level.Slope, p cells.Point) int64 {
	if s == nil {
		return int64(stored) << 8
	}
	return int64(stored)<<8 + ((p.X-int64(s.X))*int64(s.East)+(p.Y-int64(s.Y))*int64(s.North))>>4
}

func (w *Walker) emit(piece, side int, t *part, room *level.Room, planes *[2]plane, next *neighbour) {
	s := &w.Level.Pieces[piece].Sides[side]
	ceiling, floor := &planes[0], &planes[1]
	var other *level.Room
	var top, bottom *plane
	ceilingWords, floorWords := w.words(ceiling, true, room.Light, t.x0), w.words(floor, false, room.Light, t.x0)
	above, below := next == nil, false
	if next != nil {
		other, top, bottom = next.Room, &next.edges[0], &next.edges[1]
		openAbove, openBelow := room.Flags&other.Flags&level.SkyCeiling != 0, room.Flags&other.Flags&level.SkyFloor != 0
		above = top.rowAt(t.line, t.x0) < ceiling.rowAt(t.line, t.x0) || top.rowAt(t.line, t.x1-1) < ceiling.rowAt(t.line, t.x1-1)
		middle := (t.x0 + t.x1 - 1) / 2
		if !openBelow && top.rowAt(t.line, middle) < floor.rowAt(t.line, middle) {
			top = floor // the room beyond lies below this one
		}
		if below = bottom.rowAt(t.line, middle) > floor.rowAt(t.line, middle); !below {
			bottom = floor
		}
		// Where the same plane goes on, the next piece fills it. Between two skies it always does.
		grate := s.Kind == level.Grate
		if openAbove || !grate && next.goesOn[0] && slices.Equal(ceilingWords, w.words(&next.planes[0], true, other.Light, t.x0)) {
			ceilingWords = nil
		}
		if openBelow || !grate && next.goesOn[1] && slices.Equal(floorWords, w.words(&next.planes[1], false, other.Light, t.x0)) {
			floorWords = nil
		}
	}

	var out []Command
	var labels []Op
	add := func(label Op, c Command) { out, labels = append(out, c), append(labels, label) }

	// A part without a texture is covered by the plane next to it.
	upper, lower := ceiling, floor
	if above && s.Look[0].Scale == 0 {
		above = false
		if other != nil {
			upper = top
			ceilingWords = w.words(ceiling, true, room.Light, t.x0)
		} else {
			lower = ceiling
		}
	}
	if below && s.Look[1].Scale == 0 {
		below, lower = false, bottom
		floorWords = w.words(floor, false, room.Light, t.x0)
	}
	flat := false
	edges := func(op Op, first, second *plane) {
		for _, c := range w.edges(t, op, first, second) {
			flat = flat || c.Op == op
			add(0, c)
		}
	}
	if other == nil {
		edges(Solid, upper, lower)
	} else {
		if ceilingWords != nil || above {
			edges(Top, upper, top)
		}
		if floorWords != nil || below {
			edges(Bottom, bottom, lower)
		}
	}
	fill := func(op, slope Op, words []int64) {
		if len(words) > 1 {
			add(op, command(slope, words...))
		} else if words != nil {
			add(op, command(op, words...))
		}
	}
	fill(Ceiling, CeilingSlope, ceilingWords)
	fill(Floor, FloorSlope, floorWords)
	var m *mapping
	paper := func(rows Op, look *level.Part, light int, code int64) {
		if m == nil {
			m = w.mapping(t, 4*int64(s.Across), int64(s.Along))
		}
		if !s.SameLight {
			light = min(max(light+room.Light, 0), 7)
		}
		words := w.texture(t, m, look, w.hang(look.Hangs, room, other), light)
		if look.Flipped {
			add(rows, command(Flipped, append([]int64{code}, words...)...))
		} else {
			add(rows, command(rows, words...))
		}
	}
	if above {
		paper(Upper, &s.Look[0], s.Light, RowsUpper)
	}
	if below {
		paper(Lower, &s.Look[1], s.LightBelow, RowsLower)
	}

	if len(out) > 0 {
		head := w.head(t, m, flat)
		if !w.fits(Bytes(out) - 2 + Bytes([]Command{head}) - 2) {
			w.end(piece, ListLimit)
			return
		}
		w.add(head)
		if m != nil {
			w.Work.Walls++
		} else {
			w.Work.Plains++
		}
		for i := range out {
			switch out[i].Op {
			case TopLines, BottomLines:
				w.Work.Lines++
			case CeilingSlope, FloorSlope:
				w.Work.Fills++
			}
			w.label(piece, side, labels[i])
			w.add(out[i])
		}
	}
	if s.Kind == level.Grate && w.Picture.Open(t.x0, t.x1) {
		w.grate(t, piece, side, room, other, planes)
	}
}

// edges returns the command that cuts the open window at two planes.
func (w *Walker) edges(t *part, op Op, first, second *plane) []Command {
	if words := w.flat(t, first, second, op); words != nil {
		return []Command{command(op, words...)}
	}
	words := append(w.edge(t, first), w.edge(t, second)...)
	switch op {
	case Bottom:
		return []Command{command(BottomLines, words...)}
	case Top:
		return []Command{command(TopLines, words...)}
	}
	return []Command{command(TopLines, words...), command(Close)}
}

// flat returns the words of two level edges, or nil if they need lines.
func (w *Walker) flat(t *part, upper, lower *plane, op Op) []int64 {
	if !t.legal || !upper.level || !lower.level {
		return nil
	}
	a, b := (upper.height<<t.near+64)>>7, (lower.height<<t.near+64)>>7
	if a > 32767 || a < -32767 || b > 32767 || b < -32767 {
		return nil
	}
	if op == Bottom {
		return []int64{max(a, b), b}
	}
	return []int64{a, min(a, b)}
}

// edge returns a line for do_top_lines and do_bottom_lines: a row, and its step.
func (w *Walker) edge(t *part, p *plane) []int64 {
	base := int64(w.cam.Horizon)<<16 + 65535
	a, b := base-p.rowAt(t.line, t.x0), base-p.rowAt(t.line, t.x1-1)
	const most = 32000 << 16
	c, d := min(max(a, -most), most), min(max(b, -most), most)
	step := w.steps(d-c, t.x1-t.x0)
	return []int64{c & 65535, c >> 16, step & 65535, step >> 16}
}

// mapping says how a texture lies on a part of a side.
type mapping struct {
	origin   int64 // whole texels, taken off so that the rest is small
	at, step int64 // u x s / 64 in the first column, 16.16
	larger   float // how much closer the part is than the scale can say
}

// mapping computes the texels across. at is the texel at the start of the line, along how many follow, 1/16.
func (w *Walker) mapping(t *part, at, along int64) *mapping {
	near := t.x0
	if t.dn > 0 {
		near = t.x1 - 1
	}
	u := at + norm(along).times(w.share(t.line, near)).at(0)
	m := &mapping{origin: u >> 4}
	rest := at - m.origin<<4
	// u x n in each column
	z := func(c int) int64 { return rest*(t.n+int64(c)*t.dn) + along*(t.m+int64(c)*t.dm) }
	if t.legal {
		m.at = norm(z(t.x0)).times(t.k).at(16 - 10 - t.near)
		m.step = norm(rest*t.dn + along*t.dm).times(t.k).at(16 - 10 - t.near)
		return m
	}
	// at the scale that is drawn, instead of the true one
	value := func(c int) int64 {
		n := t.n + int64(c)*t.dn
		if n <= 0 {
			return 0
		}
		v := norm(z(c)).times(w.View.inverse(norm(n))).times(norm(t.s0)).at(-10)
		return min(max(v, -32000<<16), 32000<<16)
	}
	m.at = value(t.x0)
	m.step = w.steps(value(t.x1-1)-m.at, t.x1-t.x0)
	m.larger = float{32767, 0} // as close as can be
	if s := t.scale((t.x0 + t.x1 - 1) / 2); s.m > 0 {
		m.larger = s.times(w.View.inverse(norm(t.s0 >> 16)))
	}
	return m
}

// head is the first command of a part. m is nil if nothing in it is textured.
func (w *Walker) head(t *part, m *mapping, flat bool) Command {
	words := []int64{columns(t.x0, t.x1), t.s0 & 65535, t.s0 >> 16, t.step & 65535, t.step >> 16}
	switch {
	case m != nil:
		return command(Wall, append(words, m.at&65535, m.at>>16, m.step&65535, m.step>>16)...)
	case flat:
		return command(Plain, words...)
	}
	return command(Bare, words[0])
}

// hang returns the height that a texture hangs from, 1/8 unit.
func (w *Walker) hang(from int, room, other *level.Room) int64 {
	switch from {
	case level.OwnCeiling:
		return int64(room.Ceiling)
	case level.OwnFloor:
		return int64(room.Floor)
	case level.OtherCeiling:
		return int64(other.Ceiling)
	case level.OtherFloor:
		return int64(other.Floor)
	case level.LowerCeiling:
		return int64(min(room.Ceiling, other.Ceiling))
	default:
		return int64(max(room.Floor, other.Floor))
	}
}

// texture returns the words that say how a part is textured.
func (w *Walker) texture(t *part, m *mapping, look *level.Part, peg int64, light int) []int64 {
	k := int64(look.Scale)
	// texel at the height of the eye, in 1/4, less what the horizon adds in the bits below
	v := ((peg<<8-w.cam.Z)*k+1<<22-int64(w.cam.Horizon)<<15)>>23 + int64(look.Down)
	if t.legal {
		k >>= t.near
	} else {
		k = min(max(norm(k).times(w.View.inverse(m.larger)).at(0), minTexels), 32767)
	}
	return []int64{int64(light)<<w.View.LightShift | (m.origin+int64(look.Texture.Shift))&63,
		v&255<<8 | int64(w.cam.Horizon), k, min(32767, 1<<26/k), w.word(look)}
}

// word returns the current texture of a part without its shift, 0 if it is gone.
func (w *Walker) word(look *level.Part) int64 {
	tex := look.Texture
	if n := look.Changing; n != level.None {
		if w.Now != nil {
			return int64(w.Now[n])
		}
		tex = w.Level.Changing[n].First
	}
	return int64(tex.Slot<<12 | tex.Bank)
}
