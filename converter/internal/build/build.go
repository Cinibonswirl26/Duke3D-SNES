// SPDX-License-Identifier: GPL-2.0-or-later

package build

import (
	"fmt"
	"slices"

	"slipway/internal/cells"
	"slipway/internal/level"
	"slipway/internal/mapv7"
	"slipway/internal/pictures"
)

// Notes counts what the converter had to change or leave out.
type Notes struct {
	Moves, Stuck map[string]int // things that move walls, by kind; the stuck ones do not move them
	StuckRooms   []int          // the rooms of the stuck ones, in order
	Empty, Lost  int            // rooms without area, and rooms that could not be cut
	Outside      int            // objects that are in no room
	OnFloor      int            // objects that lie flat on the floor
	Hidden       int            // objects that only the game sees
	Endless      int            // rooms that turn for ever; they stand still
	Fences       int            // walls within one room that can be seen or block; they are gone
	Panes        int            // sides with glass or a force field, which can go
	Unseen       int            // sides with a force field that nobody sees
	Unswitched   int            // those of them that a switch should turn off
	Blown        int            // rooms that are blown open; they start shut
	Roofed       int            // those of them whose sky looks like a ceiling until then
	cropped      int
	noPicture    int
}

// Cropped is how many sides show a part of their picture only, NoPicture how many show none.
func (n *Notes) Cropped() int   { return n.cropped }
func (n *Notes) NoPicture() int { return n.noPicture }

type builder struct {
	*shape
	store   *pictures.Store
	first   int // bank of the first texture
	out     *level.Level
	note    Notes
	changes map[change]int
	rises   []bool // rooms whose floor or ceiling can move
	pieces  [][]int
	numbers map[cells.Corner]int // of moving corners
}

// Build converts a level. The textures begin at the bank first.
func Build(m *mapv7.Map, store *pictures.Store, first int) (*level.Level, *Notes, error) {
	return build(m, split(m), store, first)
}

func build(m *mapv7.Map, s *shape, store *pictures.Store, first int) (*level.Level, *Notes, error) {
	b := &builder{shape: s, store: store, first: first, out: &level.Level{}, changes: map[change]int{},
		rises: rising(m), pieces: make([][]int, len(m.Sectors)), numbers: map[cells.Corner]int{}}
	b.note.Moves, b.note.Stuck = count(b.moves), count(b.stuck)
	for _, v := range b.stuck {
		b.note.StuckRooms = append(b.note.StuckRooms, v.room)
	}
	slices.Sort(b.note.StuckRooms)
	b.note.StuckRooms = slices.Compact(b.note.StuckRooms) // both halves of a door are in one
	b.note.Endless = b.endless
	b.note.Fences = b.fences()
	b.note.Empty, b.note.Lost = len(b.empty), len(b.lost)
	b.rooms()
	b.cells()
	b.objects()
	if err := b.start(); err != nil {
		return nil, nil, err
	}
	if err := b.out.Check(); err != nil {
		return nil, nil, fmt.Errorf("the level does not fit the format: %w", err)
	}
	return b.out, &b.note, nil
}

func count(list []mover) map[string]int {
	out := map[string]int{}
	for _, v := range list {
		out[v.tag]++
	}
	return out
}

// fences counts the walls within one room that would do something, if only from one side.
func (b *builder) fences() int {
	const does = mapv7.WallSeeThrough | mapv7.WallOneWay | mapv7.WallBlocks | mapv7.WallBlocksShots
	found := map[int]bool{}
	for _, sides := range b.folded { // a wall that is cut is there more than once
		for _, i := range sides {
			if w := &b.m.Walls[i]; w.Stat&does != 0 || panes[w.OverPic] >= field {
				found[min(sides[0], sides[1])] = true
			}
		}
	}
	return len(found)
}

// rising finds rooms whose floor or ceiling may move while the game runs: all with a tag or an
// effect that is not known to leave them alone.
func rising(m *mapv7.Map) []bool {
	out := make([]bool, len(m.Sectors))
	for i, s := range m.Sectors {
		switch tag := int(s.LoTag) & 0x7FFF; {
		case tag == 0, tag == aboveWater, tag == aboveWater+1, tag == 3, tag >= firstSpecialSound:
		default:
			out[i] = true
		}
	}
	for _, p := range m.Sprites {
		if p.Pic != effectObject || p.Sector < 0 {
			continue
		}
		switch p.LoTag {
		// lights, teleporters, conveyors, sounds, shots and lightning change no height
		case 1, 3, 4, 5, 7, 8, 9, 10, 12, 23, 24, 27, 28, 33, 34, 36:
		default:
			out[p.Sector] = true
		}
	}
	return out
}

// shut returns a room as it is when the level starts. Rooms that are blown open are stored open.
// The guides (https://infosuite.duke4.net/index.php?page=references_tags and
// https://wiki.eduke32.com/wiki/Category:Editing_C-9_Effects) say: if the effect points down, the
// nearer one of floor and ceiling starts at its height, otherwise both do. A sky looks like the
// ordinary ceiling next to it until then.
func (b *builder) shut(room int) *mapv7.Sector {
	s := &b.m.Sectors[room]
	at := slices.IndexFunc(b.m.Sprites, func(p mapv7.Sprite) bool {
		return p.Pic == effectObject && p.LoTag == effectBlast && int(p.Sector) == room
	})
	if at < 0 {
		return s
	}
	b.note.Blown++
	p, out := &b.m.Sprites[at], *s
	down := int(p.Angle)&(turn-1) == turn/4 // y grows downwards
	up, below := int64(s.CeilingZ)-int64(p.Z), int64(s.FloorZ)-int64(p.Z)
	ceiling := max(up, -up) < max(below, -below)
	if ceiling || !down {
		out.CeilingZ = p.Z
	}
	if !ceiling || !down {
		out.FloorZ = p.Z
	}
	if s.CeilingStat&mapv7.Parallax != 0 {
		if o := b.ordinary(room); o != nil {
			out.CeilingStat &^= mapv7.Parallax
			out.CeilingPic, out.CeilingShade, out.CeilingPal = o.CeilingPic, o.CeilingShade, o.CeilingPal
			b.note.Roofed++
		}
	}
	return &out
}

// ordinary returns the room without a sky that is the fewest rooms away, or nil.
func (b *builder) ordinary(room int) *mapv7.Sector {
	seen := make([]bool, len(b.m.Sectors))
	seen[room] = true
	for next := []int{room}; len(next) > 0; next = next[1:] {
		s := &b.m.Sectors[next[0]]
		if s.CeilingStat&mapv7.Parallax == 0 {
			return s
		}
		for _, w := range b.m.Walls[s.FirstWall:][:s.Walls] {
			if o := int(w.OtherSector); o >= 0 && !seen[o] {
				seen[o], next = true, append(next, o)
			}
		}
	}
	return nil
}

func (b *builder) rooms() {
	moving := map[int]bool{}
	for _, v := range b.moves {
		moving[v.room] = true
	}
	for i := range b.m.Sectors {
		s := b.shut(i)
		r := level.Room{Floor: b.frame.height(int64(s.FloorZ)), Ceiling: b.frame.height(int64(s.CeilingZ))}
		paint := func(picture int16, swap uint8, shade int8, sky bool) level.Paint {
			ramp, dark := b.store.Floor(int(picture), b.colour(swap))
			if sky {
				return level.Paint{Ramp: ramp}
			}
			return level.Paint{Ramp: ramp, Light: clamp(dark+light(shade), 0, 7)}
		}
		if s.CeilingStat&mapv7.Parallax != 0 {
			r.Flags |= level.SkyCeiling
		}
		if s.FloorStat&mapv7.Parallax != 0 {
			r.Flags |= level.SkyFloor
		} else if s.LoTag == aboveWater {
			r.Flags |= level.Water
		}
		r.CeilingPaint = paint(s.CeilingPic, s.CeilingPal, s.CeilingShade, r.Flags&level.SkyCeiling != 0)
		r.FloorPaint = paint(s.FloorPic, s.FloorPal, s.FloorShade, r.Flags&level.SkyFloor != 0)
		if !moving[i] { // a slope would have to move with its room
			r.CeilingSlope = b.slope(s, s.CeilingStat, s.CeilingSlope)
			r.FloorSlope = b.slope(s, s.FloorStat, s.FloorSlope)
		}
		b.out.Rooms = append(b.out.Rooms, r)
	}
}

// slope turns a slope, which is measured from the first wall of its room, into one along x and y.
func (b *builder) slope(s *mapv7.Sector, stat uint16, slope int16) *level.Slope {
	if stat&mapv7.Sloped == 0 || slope == 0 {
		return nil
	}
	w := &b.m.Walls[s.FirstWall]
	e := &b.m.Walls[w.Next]
	dx, dy := int64(e.X)-int64(w.X), int64(e.Y)-int64(w.Y)
	for max(dx, -dx, dy, -dy) >= 1<<30 { // longer than any level, but only the direction counts
		dx, dy = dx/2, dy/2
	}
	size := dx*dx + dy*dy
	if size == 0 {
		return nil
	}
	// slope x d / length, to the nearest: the length times 2^k, where that still fits
	k := 0
	for size < 1<<60 {
		size, k = size<<2, k+1
	}
	along := func(d int64) int {
		// The slope is below 2^15 and d at most the length, so there is room for 2^k if d is small.
		length := root(size)
		return clamp(int(mulDiv(int64(slope)*d, 1<<k, length)), -32767, 32767)
	}
	at := b.hinge(s, dx, dy)
	// It falls to the right of the first wall, seen with y downwards; see docs/input-formats.md.
	out := &level.Slope{East: along(dy), North: along(dx), X: int(at.X), Y: int(at.Y)}
	if out.East == 0 && out.North == 0 {
		return nil
	}
	return out
}

// hinge returns a place on the line of the first wall of a room, which goes along dx, dy. It is where that wall
// begins, unless a corner of the room is out of its reach and another place is better.
func (b *builder) hinge(s *mapv7.Sector, dx, dy int64) cells.Point {
	w, f := &b.m.Walls[s.FirstWall], &b.frame
	first := f.point(int64(w.X), int64(w.Y))
	const far = 1 << 32 // more than any place
	low, high := cells.Point{X: -far, Y: -far}, cells.Point{X: far, Y: far}
	narrow := func(x0, y0, x1, y1 int64) {
		low, high = cells.Point{X: max(low.X, x0), Y: max(low.Y, y0)}, cells.Point{X: min(high.X, x1), Y: min(high.Y, y1)}
	}
	reaches := func(p cells.Point) bool { return low.X <= p.X && p.X <= high.X && low.Y <= p.Y && p.Y <= high.Y }
	for _, c := range b.corner[s.FirstWall:][:s.Walls] {
		for _, p := range c {
			narrow(p.X-level.SlopeReach, p.Y-level.SlopeReach, p.X+level.SlopeReach, p.Y+level.SlopeReach)
		}
	}
	if reaches(first) {
		return first
	}
	narrow(-32768, -32768, 32767, 32767) // it is a position, too
	// It is a place on 2 dy x + 2 dx y = c. Take the middle of the part of that line that every corner reaches.
	c := (f.y-int64(w.Y))*dx - (f.x-int64(w.X))*dy
	middle := func(low, high, across0, across1, p, q int64) (int64, int64) { // for 2 p u + 2 q v = c, q being the larger one
		if p != 0 {
			a, b := divide(c-2*q*across0, 2*p), divide(c-2*q*across1, 2*p)
			low, high = max(low, min(a, b)), min(high, max(a, b))
		}
		u := (low + high) / 2
		return u, divide(c-2*p*u, 2*q)
	}
	var at cells.Point
	if max(dx, -dx) >= max(dy, -dy) {
		at.X, at.Y = middle(low.X, high.X, low.Y, high.Y, dy, dx)
	} else {
		at.Y, at.X = middle(low.Y, high.Y, low.X, high.X, dx, dy)
	}
	if !reaches(at) { // no place does
		return first
	}
	return at
}

func (b *builder) cells() {
	// first the numbers of all pieces and whose side every segment is
	type side struct{ piece, side int }
	cuts := make([]map[[2]cells.Corner]int, len(b.rings))
	n := 0
	for r, rings := range b.rings {
		cuts[r] = map[[2]cells.Corner]int{}
		for _, ring := range rings {
			for _, e := range ring {
				if e.Wall == cells.Cut {
					cuts[r][[2]cells.Corner{e.From, e.To}] = n
				} else {
					b.segments[e.Wall].piece = n
				}
			}
			b.pieces[r] = append(b.pieces[r], n)
			n++
		}
	}
	for r, rings := range b.rings {
		for _, ring := range rings {
			p := level.Piece{Room: r}
			for _, e := range ring {
				s := level.Side{At: e.From[0], Corner: b.number(e.From)}
				switch {
				case e.Wall == cells.Cut:
					s.Kind, s.Next = level.Cut, cuts[r][[2]cells.Corner{e.To, e.From}]
				case b.leadsOn(&b.segments[e.Wall]):
					b.open(&s, &b.segments[e.Wall])
				default:
					b.solid(&s, &b.segments[e.Wall])
				}
				p.Sides = append(p.Sides, s)
			}
			b.out.Pieces = append(b.out.Pieces, p)
		}
	}
}

func (b *builder) leadsOn(s *segment) bool {
	return s.other != none && !b.segments[s.other].gone && b.m.Walls[s.wall].Stat&mapv7.WallOneWay == 0
}

// number returns the number of a moving corner.
func (b *builder) number(c cells.Corner) int {
	if c == cells.At(c[0].X, c[0].Y) {
		return level.None
	}
	n, ok := b.numbers[c]
	if !ok {
		n = len(b.out.Corners)
		b.numbers[c] = n
		b.out.Corners = append(b.out.Corners, c[0])
	}
	return n
}

// find returns the piece of a room that holds a point.
func (b *builder) find(room int, p cells.Point) int {
	for _, n := range b.pieces[room] {
		if b.out.Pieces[n].Contains(p) {
			return n
		}
	}
	return none
}

// holds tells whether a point lies between the walls of a room when the level starts.
func (b *builder) holds(room int, p cells.Point) bool {
	s := &b.m.Sectors[room]
	var walls []cells.Edge
	for i := int(s.FirstWall); i < int(s.FirstWall)+int(s.Walls); i++ {
		walls = append(walls, cells.Edge{From: b.corner[i], To: b.corner[b.m.Walls[i].Next]})
	}
	return cells.Inside(walls, 0, cells.Point{X: 2 * p.X, Y: 2 * p.Y})
}

func (b *builder) start() error {
	h := &b.m.Header
	p := b.frame.point(int64(h.X), int64(h.Y))
	room := int(h.Sector)
	piece := none
	if room >= 0 && room < len(b.pieces) {
		piece = b.find(room, p)
	}
	for r := 0; piece == none && r < len(b.pieces); r++ {
		piece = b.find(r, p)
	}
	if piece == none {
		for r := range b.pieces {
			if err := b.lost[r]; err != nil && b.holds(r, p) {
				return fmt.Errorf("the level starts in room %d, which cannot be cut into convex pieces: %w", r, err)
			}
		}
		return fmt.Errorf("the level starts outside of all rooms")
	}
	// not on a side: a step towards the middle of the piece, if need be
	var x, y int64
	sides := b.out.Pieces[piece].Sides
	for _, s := range sides {
		x, y = x+s.At.X, y+s.At.Y
	}
	middle := cells.Point{X: x / int64(len(sides)), Y: y / int64(len(sides))}
	inside := func(p cells.Point) bool {
		for _, e := range b.out.Pieces[piece].Edges() {
			if cells.Turn(e.From[0], e.To[0], p) <= 0 {
				return false
			}
		}
		return true
	}
	from := p
	for k := int64(1); k <= 16 && !inside(p); k *= 2 {
		p = cells.Point{X: from.X + (middle.X-from.X)*k/16, Y: from.Y + (middle.Y-from.Y)*k/16}
	}
	if !b.out.Pieces[piece].Contains(p) {
		p = from // the piece is so thin that rounding led out of it
	}
	r := &b.out.Rooms[b.out.Pieces[piece].Room]
	low, high := r.FloorAt(int(p.X), int(p.Y))+1, r.CeilingAt(int(p.X), int(p.Y))-1
	b.out.Start = level.Start{X: int(p.X), Y: int(p.Y), Z: clamp(b.frame.height(int64(h.Z)), low, max(low, high)),
		Angle: uint16(-int(h.Angle) * (65536 / turn)), Piece: piece}
	return nil
}
