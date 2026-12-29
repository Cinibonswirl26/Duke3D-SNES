// SPDX-License-Identifier: GPL-2.0-or-later

package build

import (
	"slipway/internal/level"
	"slipway/internal/mapv7"
	"slipway/internal/pictures"
)

// A texture shows at most this many texels per unit.
const densest = 2

// paint is a picture that a part of a wall shows, with the numbers of the wall that it comes from.
type paint struct {
	picture, swap int
	from          *mapv7.Wall
	hangs         int
	seeThrough    bool
	pane          int   // the first wall of the pane of glass or force field that it is, or none
	tall          int64 // how high the part is, in 1/8 unit
}

// change is a texture that can change. Each pane has its own, because it can be gone.
type change struct {
	pictures.Key
	pane int
}

// Pictures of see-through walls that can go while the game runs; see
// http://infosuite.duke4.net/index.php?page=references_special_textures.
const (
	glass       = 1 + iota // breaks
	field                  // stops everything until it is switched off
	unseenField            // the same, but it is never drawn
)

var panes = map[int16]int{503: glass, 510: glass, 230: unseenField, 663: field}

// colour returns the number of a colour swap, or 0 if it changes nothing.
func (b *builder) colour(swap uint8) int {
	t := b.store.Swaps[int(swap)]
	if t == nil {
		return 0
	}
	for i, c := range t {
		if int(c) != i {
			return int(swap)
		}
	}
	return 0
}

// light turns a shade into one of 8 steps. A step is as large as four shades.
func light(shade int8) int { return clamp(int(divide(int64(shade), 4)), 0, 7) }

// look fills in how a side shows its parts. wall is its wall; a nil paint is never seen.
func (b *builder) look(side *level.Side, seg *segment, paints []*paint) {
	w := &b.m.Walls[seg.wall]
	// The picture of a wall is 8 x repeat texels long. All parts share the texels across, so they
	// must be made smaller by the same factor: the one of the part that shrinks most.
	texels := 8 * int64(w.RepeatX)
	num, den := int64(0), int64(1) // that factor; it is above 1 if all of them grow
	for _, p := range paints {
		if p == nil {
			continue
		}
		t := b.store.Tile(p.picture)
		if n, d := int64(pictures.Reduce(t.W)), int64(t.W); num == 0 || n*den < num*d {
			num, den = n, d
		}
	}
	if num == 0 { // nothing of this side is seen
		num = 1
	}
	// 1/8 units; for a side that moves, at its shortest
	length := int64(1 << 40)
	for k := range seg.edge.From {
		p, q := seg.edge.From[k], seg.edge.To[k]
		length = min(length, root((p.X-q.X)*(p.X-q.X)+(p.Y-q.Y)*(p.Y-q.Y)))
	}
	// the texels along this segment, in 1/16
	at := func(s share) int64 { return divide(texels*16*num*s.part, den*s.all) }
	along := at(seg.end) - at(seg.begin)
	most := min(length*densest*16/8, 32767) // no more fit in the format
	for along > most {
		if length <= 8*8 || 4*along <= 5*most {
			// too short, or too little, to be worth a texture of its own: it shows a part of the picture
			b.note.cropped++
			along = most
			break
		}
		along = (along + 1) / 2
		den *= 2
	}
	side.Along = int(along)
	pan := int64(w.PanX)
	begin := at(seg.begin)
	if w.Stat&mapv7.WallMirrored != 0 {
		side.Along, begin = -side.Along, at(share{1, 1})-begin
	}
	first := begin + divide(pan*16*num, den) // position across, 1/16 texel
	side.Across = int(divide(first, 4) & 255)

	side.Light = light(w.Shade)
	if len(paints) > 1 {
		side.LightBelow = side.Light
	}
	side.SameLight = w.HiTag == 1
	for i, p := range paints {
		if p == nil {
			side.Look = append(side.Look, level.Part{Changing: level.None})
			continue
		}
		t := b.store.Tile(p.picture)
		k := pictures.Key{Picture: p.picture, Swap: p.swap, SeeThrough: p.seeThrough}
		k.W = nearestPower(int64(t.W)*num, den)
		k.H = pictures.Reduce(t.H)
		scale := func() int64 { return divide(2048*int64(w.RepeatY)*int64(k.H), int64(t.H)) }
		for k.H > 1 && scale() > 5*densest*1<<14/4 {
			k.H /= 2
		}
		part := level.Part{Scale: clamp(int(scale()), 2048, 32767), Hangs: p.hangs, Changing: level.None,
			Flipped: p.from.Stat&mapv7.WallFlipped != 0, Down: int(divide(int64(p.from.PanY)*int64(k.H), 64) & 255)}
		// whole texels that this part is shifted by against the others
		part.Texture.Shift = int(divide((int64(p.from.PanX)-pan)*num, den) & 63)
		place, frames := b.store.Wall(k, min(length, 1024)*min(p.tall, 512)>>6)
		if frames > 1 || p.pane != none {
			_, ticks := b.store.Frames(p.picture)
			part.Changing = b.changing(change{k, p.pane}, place, frames, t.Kind == 1, ticks)
		} else {
			part.Texture.Bank, part.Texture.Slot = pictures.At(place, b.first)
		}
		if i == 1 {
			side.LightBelow = light(p.from.Shade)
		}
		side.Look = append(side.Look, part)
	}
}

// nearestPower returns the power of two, 1 to 64, closest to a/b.
func nearestPower(a, b int64) int {
	p := int64(1)
	for p < pictures.Side && a*a >= 2*p*p*b*b {
		p *= 2
	}
	return int(p)
}

// changing returns the number of a texture that changes in this level.
func (b *builder) changing(k change, place pictures.Place, n int, back bool, ticks int) int {
	if i, ok := b.changes[k]; ok {
		return i
	}
	i := len(b.out.Changing)
	b.changes[k] = i
	bank, slot := pictures.At(place, b.first)
	b.out.Changing = append(b.out.Changing, level.Changing{First: level.Texture{Bank: bank, Slot: slot}, Pictures: n, Back: back, Ticks: ticks})
	return i
}

func (b *builder) paint(picture int16, from *mapv7.Wall, hangs int, seeThrough bool, tall int) *paint {
	if b.store.Tile(int(picture)) == nil {
		b.note.noPicture++
		return nil
	}
	return &paint{int(picture), b.colour(from.Pal), from, hangs, seeThrough, none, int64(max(tall, 8))}
}

// hang picks what a part hangs from: the second choice if the wall says so.
func hang(w *mapv7.Wall, first, second int) int {
	if w.Stat&mapv7.WallAlignBottom != 0 {
		return second
	}
	return first
}

// solid makes a side that is a wall.
func (b *builder) solid(side *level.Side, seg *segment) {
	w := &b.m.Walls[seg.wall]
	r := &b.out.Rooms[seg.room]
	picture := w.Pic
	if w.Stat&mapv7.WallOneWay != 0 && b.other[seg.wall] != none {
		picture = w.OverPic
	}
	side.Kind, side.Next, side.Blocks, side.BlocksShots = level.Wall, level.None, true, true
	b.look(side, seg, []*paint{b.paint(picture, w, hang(w, level.OwnCeiling, level.OwnFloor), false, r.Ceiling-r.Floor)})
}

// open makes a side that leads to another piece.
func (b *builder) open(side *level.Side, seg *segment) {
	other := &b.segments[seg.other]
	w, o := &b.m.Walls[seg.wall], &b.m.Walls[other.wall]
	side.Kind, side.Next = level.Opening, other.piece
	side.Blocks, side.BlocksShots = w.Stat&mapv7.WallBlocks != 0, w.Stat&mapv7.WallBlocksShots != 0
	r, q := &b.out.Rooms[seg.room], &b.out.Rooms[other.room]
	above, below := b.seen(seg, other)
	paints := make([]*paint, 2)
	if above {
		paints[0] = b.paint(w.Pic, w, hang(w, level.OtherCeiling, level.OwnCeiling), false, r.Ceiling-q.Ceiling)
	}
	if below {
		from := w
		if w.Stat&mapv7.WallSwapBottom != 0 {
			from = o
		}
		paints[1] = b.paint(from.Pic, from, hang(from, level.OtherFloor, level.OwnCeiling), false, q.Floor-r.Floor)
	}
	kind := panes[w.OverPic]
	if kind == field || kind == unseenField { // they stop everything, whatever their bits say
		side.Blocks, side.BlocksShots = true, true
	}
	switch {
	case kind == unseenField:
		b.note.Unseen++
		if w.LoTag != 0 || o.LoTag != 0 {
			b.note.Unswitched++
		}
	case kind == field, w.Stat&mapv7.WallSeeThrough != 0:
		if p := b.paint(w.OverPic, w, hang(w, level.LowerCeiling, level.HigherFloor), true,
			min(r.Ceiling, q.Ceiling)-max(r.Floor, q.Floor)); p != nil {
			if kind != 0 {
				b.note.Panes++
				p.pane = min(seg.wall, other.wall)
			}
			side.Kind, paints = level.Grate, append(paints, p)
		}
	}
	b.look(side, seg, paints)
}

// seen tells whether there can ever be a wall above and below an opening.
func (b *builder) seen(seg, other *segment) (above, below bool) {
	r, o := &b.out.Rooms[seg.room], &b.out.Rooms[other.room]
	above = r.Flags&o.Flags&level.SkyCeiling == 0
	below = r.Flags&o.Flags&level.SkyFloor == 0
	if b.rises[seg.room] || b.rises[other.room] {
		return true, true // also between two skies: a sky can become a ceiling
	}
	up, down := false, false
	for k := range seg.edge.From {
		for _, p := range []struct{ x, y int64 }{{seg.edge.From[k].X, seg.edge.From[k].Y}, {seg.edge.To[k].X, seg.edge.To[k].Y}} {
			x, y := int(p.x), int(p.y)
			up = up || r.CeilingAt(x, y)-o.CeilingAt(x, y) > 1
			down = down || o.FloorAt(x, y)-r.FloorAt(x, y) > 1
		}
	}
	return above && up, below && down
}
