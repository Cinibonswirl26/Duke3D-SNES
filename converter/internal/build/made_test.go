// SPDX-License-Identifier: GPL-2.0-or-later

package build

import (
	"bytes"
	"maps"
	"math"
	"slices"
	"sync"
	"testing"

	"slipway/internal/cells"
	"slipway/internal/level"
	"slipway/internal/made"
	"slipway/internal/mapv7"
	"slipway/internal/rom"
	"slipway/internal/spec"
)

// Numbers of the made levels, from 0; see package made.
const (
	doorsLevel  = 1
	shapesLevel = 2
	looksLevel  = 3
	hallStep    = 4608 // from hall to hall
)

// converted is a made level before and after the converter.
type converted struct {
	number int // from 1
	*mapv7.Map
	*level.Level
	*Notes
	shape *shape
}

type everything struct {
	*Episode
	levels []converted
	err    error
}

func convertLevels(levels ...*mapv7.Map) (out everything) {
	if out.Episode, out.err = Convert(made.GRP(levels...), FirstEpisode[:len(levels)]); out.err != nil {
		return out
	}
	for i, m := range out.Maps {
		out.levels = append(out.levels, converted{i + 1, m, out.Levels[i], out.Notes[i], split(m)})
	}
	return out
}

var once = sync.OnceValue(func() everything { return convertLevels(made.Levels()...) })

// convertMade returns the made levels. All tests share them, so they must not change them.
func convertMade(t *testing.T) (*Episode, []converted) {
	all := once()
	if all.err != nil {
		t.Fatal(all.err)
	}
	return all.Episode, all.levels
}

// side is a side of a piece with the wall that it is a part of.
type sideOf struct {
	*level.Side
	piece, wall int
}

// sides returns all sides but cuts.
func (c *converted) sides() (out []sideOf) {
	n := 0
	for _, rings := range c.shape.rings {
		for _, ring := range rings {
			for k, e := range ring {
				if e.Wall != cells.Cut {
					out = append(out, sideOf{&c.Pieces[n].Sides[k], n, c.shape.segments[e.Wall].wall})
				}
			}
			n++
		}
	}
	return out
}

// moment returns the level as it is at a moment of all movements.
func (c *converted) moment(k int) *level.Level {
	out := *c.Level
	out.Corners, out.Pieces = slices.Clone(c.Corners), nil
	n := 0
	for _, rings := range c.shape.rings {
		for _, ring := range rings {
			p := c.Pieces[n]
			p.Sides = slices.Clone(p.Sides)
			for i, e := range ring {
				s := &p.Sides[i]
				if s.At = e.From[k]; s.Corner != level.None {
					out.Corners[s.Corner] = s.At
				}
			}
			out.Pieces = append(out.Pieces, p)
			n++
		}
	}
	return &out
}

// TestMadePieces compares the area of each room, taken from its walls in the level file, with that of its
// pieces, at every moment of the movers. Check then finds partners that do not fit and pieces that overlap.
func TestMadePieces(t *testing.T) {
	_, all := convertMade(t)
	for _, c := range all {
		g, n, moving, empty := c.shape.geometry, 0, 0, 0
		for r, s := range c.Sectors {
			var want, got [cells.Poses]int64 // twice the area
			moves := false
			for i := int(s.FirstWall); i < int(s.FirstWall)+int(s.Walls); i++ {
				a, b := g.corner[i], g.corner[c.Walls[i].Next]
				for k := range want {
					want[k] += a[k].Y*b[k].X - a[k].X*b[k].Y
				}
				moves = moves || a != cells.At(a[0].X, a[0].Y)
				// all corners are where the file has them, unless they move
				if dx, dy := 2*a[0].X+g.frame.x-int64(c.Walls[i].X), g.frame.y-2*a[0].Y-int64(c.Walls[i].Y); !moves && max(dx, -dx, dy, -dy) > 1 {
					t.Fatalf("level %d: corner %d is at %v", c.number, i, a[0])
				}
			}
			for range c.shape.rings[r] {
				p := &c.Pieces[n]
				if p.Room != r {
					t.Fatalf("level %d: piece %d is in room %d, not %d", c.number, n, p.Room, r)
				}
				if len(p.Sides) > cells.MaxSides {
					t.Errorf("level %d: piece %d has %d sides", c.number, n, len(p.Sides))
				}
				n++
			}
			for _, ring := range c.shape.rings[r] {
				for k, a := range cells.Area(ring) {
					got[k] += a
				}
			}
			if got != want {
				t.Errorf("level %d: room %d has the areas %v, not %v", c.number, r, got, want)
			}
			if moves {
				moving++
			}
			if want[0] == 0 {
				empty++
			}
		}
		if n != len(c.Pieces) || empty != c.Empty || c.Lost != 0 {
			t.Errorf("level %d: %d pieces, %d rooms without area, %d lost, not %d, %d, 0", c.number, len(c.Pieces), c.Empty, c.Lost, n, empty)
		}
		for k := range cells.Poses {
			if err := c.moment(k).Check(); err != nil {
				t.Errorf("level %d, moment %d: %v", c.number, k, err)
			}
		}
		t.Logf("level %d: %d pieces, %d rooms without area, %d with walls that move", c.number, n, empty, moving)
	}
}

// TestMadeOpenings follows each wall of the level files: parts of a side lead to the room that the file
// names, along the whole wall, and nothing else does.
func TestMadeOpenings(t *testing.T) {
	_, all := convertMade(t)
	for _, c := range all {
		// how much of a wall leads where, measured along its longer axis
		leads := map[[2]int]int64{}
		long := func(a, b cells.Point) int64 { return max(a.X-b.X, b.X-a.X, a.Y-b.Y, b.Y-a.Y) }
		for _, s := range c.sides() {
			p, to := &c.Pieces[s.piece], level.None
			if s.Next != level.None {
				to = c.Pieces[s.Next].Room
			}
			leads[[2]int{s.wall, to}] += long(s.At, p.Sides[(slices.IndexFunc(p.Sides, func(o level.Side) bool { return o.At == s.At })+1)%len(p.Sides)].At)
		}
		openings, blind, folded := 0, 0, 0
		for i, w := range c.Walls {
			g := c.shape.geometry
			room, to := g.owner[i], level.None
			a, b := g.corner[i][0], g.corner[w.Next][0]
			if w.OtherWall >= 0 && w.Stat&mapv7.WallOneWay == 0 {
				to = int(w.OtherSector)
			} else if w.OtherWall >= 0 {
				blind++
			}
			if to == room { // runs back, or parts a room from itself
				continue
			}
			if to != level.None && len(c.shape.rings[to]) == 0 { // the room without area: on to the one behind it
				for n := range c.shape.segments {
					if s := &c.shape.segments[n]; s.wall == i && s.other != none {
						to = c.shape.segments[s.other].room
					}
				}
				if to == int(w.OtherSector) {
					t.Errorf("level %d: wall %d leads into a room without area", c.number, i)
				}
			}
			if len(c.shape.rings[room]) == 0 {
				continue
			}
			// solid walls that run out and straight back are taken away
			if to == level.None && !slices.ContainsFunc(c.shape.segments, func(s segment) bool { return s.wall == i && !s.gone }) {
				folded++
				continue
			}
			if got, want := leads[[2]int{i, to}], long(a, b); got != want {
				t.Errorf("level %d: %d of %d of wall %d lead from room %d to %d", c.number, got, want, i, room, to)
			}
			if to != level.None {
				openings++
			}
			delete(leads, [2]int{i, to})
		}
		for k, n := range leads {
			if c.shape.geometry.owner[k[0]] != int(c.Walls[k[0]].OtherSector) {
				t.Errorf("level %d: %d of wall %d lead to room %d", c.number, n, k[0], k[1])
			}
		}
		if want := map[int]int{shapesLevel + 1: 3}[c.number]; folded != want {
			t.Errorf("level %d: %d solid walls are taken away, not %d", c.number, folded, want)
		}
		t.Logf("level %d: %d openings, %d walls that are solid from their side only", c.number, openings, blind)
	}
}

// ways says for each hall of made.Doors where a corner of what moves begins and ends, in steps.
var ways = []struct {
	hall     int32
	tag      string
	from, to made.Point
}{
	{0, "sliding door", made.Point{X: 2112, Y: 1984}, made.Point{X: 1088, Y: 1984}},
	{1, "sliding door", made.Point{X: 2048, Y: 1984}, made.Point{X: 1024, Y: 1984}},
	{2, "sliding door", made.Point{X: 1024, Y: 1984}, made.Point{X: 0, Y: 1984}},
	{2, "sliding door", made.Point{X: 2048, Y: 1984}, made.Point{X: 3072, Y: 1984}},
	{3, "parting door", made.Point{X: 2048, Y: 2048}, made.Point{X: 2816, Y: 2048}},
	{3, "parting door", made.Point{X: 2048, Y: 2048}, made.Point{X: 1280, Y: 2048}},
	{4, "parting door", made.Point{X: 2048, Y: 2048}, made.Point{X: 2944, Y: 2048}},
	{4, "parting door", made.Point{X: 2048, Y: 2048}, made.Point{X: 1152, Y: 2048}},
	{5, "swinging door", made.Point{X: 1792, Y: 1024}, made.Point{X: 512, Y: 2304}},
	{6, "swinging door", made.Point{X: 2560, Y: 4096}, made.Point{X: 1024, Y: 2560}},
	{7, "swinging door", made.Point{X: 2560, Y: 1920}, made.Point{X: 1024, Y: 3456}},
	{9, "stretching room", made.Point{X: 512, Y: 1984}, made.Point{X: 512, Y: 1216}},
	{9, "stretching room", made.Point{X: 3584, Y: 2304}, made.Point{X: 3584, Y: 3328}},
	{10, "turning platform", made.Point{X: 1386, Y: 2410}, made.Point{X: 662, Y: 2410}},
	{10, "turning platform", made.Point{X: 3434, Y: 2410}, made.Point{X: 3434, Y: 1686}},
	{13, "train", made.Point{X: 256, Y: 2048}, made.Point{X: 2816, Y: 2048}},
	{15, "sliding door", made.Point{X: 512, Y: 1984}, made.Point{X: 2560, Y: 1984}},
}

// TestMadeDoors looks at everything that moves walls: what works, how far it goes, and what is stuck.
func TestMadeDoors(t *testing.T) {
	_, all := convertMade(t)
	for i, c := range all {
		if i != doorsLevel && (len(c.Corners) > 0 || len(c.Moves)+len(c.Stuck)+c.Endless > 0) {
			t.Errorf("level %d: something moves", c.number)
		}
	}
	c := all[doorsLevel]
	if !maps.Equal(c.Moves, made.DoorMoves) || !maps.Equal(c.Stuck, made.DoorsStuck) || c.Endless != made.DoorsEndless {
		t.Errorf("%v move, %v are stuck, %d turn for ever, not %v, %v, %d", c.Moves, c.Stuck, c.Endless, made.DoorMoves, made.DoorsStuck, made.DoorsEndless)
	}
	var tags []int16
	for _, room := range c.StuckRooms {
		tags = append(tags, c.Sectors[room].LoTag&0x7FFF)
	}
	slices.Sort(tags)
	if want := []int16{swingingDoor, slidingDoor, turningPlatform, straightTrain}; !slices.Equal(tags, want) {
		t.Errorf("the rooms of what is stuck have the tags %v, not %v", tags, want)
	}
	g := c.shape.geometry
	place := func(p cells.Point) made.Point {
		return made.Point{X: int32(2*p.X + g.frame.x), Y: int32(g.frame.y - 2*p.Y)}
	}
	moves := slices.Clone(c.shape.moves)
	for _, w := range ways {
		found := false
		for i, v := range moves {
			if v.tag != w.tag {
				continue
			}
			k := slices.IndexFunc(v.walls, func(n int) bool {
				return c.Walls[n].X == w.from.X+w.hall*hallStep && c.Walls[n].Y == w.from.Y
			})
			if k < 0 {
				continue
			}
			// it may begin a little late and stop a little early
			all := g.corner[v.walls[k]]
			first, last := place(all[0]), place(all[cells.Poses-1])
			first.X, last.X = first.X-w.hall*hallStep, last.X-w.hall*hallStep
			far := max(w.from.X-w.to.X, w.to.X-w.from.X, w.from.Y-w.to.Y, w.to.Y-w.from.Y)
			near := func(a, b made.Point) bool { return max(a.X-b.X, b.X-a.X, a.Y-b.Y, b.Y-a.Y) <= far/32+2 }
			if near(first, w.from) && near(last, w.to) {
				found, moves = true, slices.Delete(moves, i, i+1)
				break
			}
		}
		if !found {
			t.Errorf("hall %d: no %s goes from %v to %v", w.hall, w.tag, w.from, w.to)
		}
	}
	for _, v := range moves {
		t.Errorf("another %s moves, in room %d", v.tag, v.room)
	}
	// how many corners of its room each one takes along; all others of the room stay
	for _, v := range c.shape.moves {
		s, want := c.Sectors[v.room], map[string]int{"parting door": 3, "stretching room": 2}[v.tag]
		if want == 0 {
			want = int(s.Walls)
		}
		if len(v.walls) != want {
			t.Errorf("a %s moves %d corners, not %d", v.tag, len(v.walls), want)
		}
	}
	if len(c.shape.moves) < 4 {
		t.Fatal("too little moves")
	}
	// two halves share the line where they meet at every moment
	halves := c.shape.moves[2:4]
	if a, b := g.corner[halves[0].walls[1]], g.corner[halves[1].walls[0]]; halves[0].with != halves[1].with || a != b || a[0] == a[4] {
		t.Errorf("the halves of a door do not move together: %v, %v", a, b)
	}
	moving, endless := map[int]bool{}, map[int]bool{}
	for _, v := range c.shape.moves {
		moving[v.room] = true
	}
	for _, p := range c.Sprites {
		if tag := c.Sectors[p.Sector].LoTag; p.Pic == effectObject && p.LoTag == effectTurn && tag != turningPlatform {
			endless[int(p.Sector)] = true
		}
	}
	if len(endless) != made.DoorsEndless {
		t.Errorf("%d rooms turn for ever", len(endless))
	}
	for _, s := range c.sides() {
		room := c.Pieces[s.piece].Room
		stuck := slices.ContainsFunc(c.shape.stuck, func(v mover) bool { return v.room == room })
		if (stuck || endless[room]) && s.Corner != level.None {
			t.Errorf("room %d stands still, but its corner %d moves", room, s.Corner)
		}
		// it rises instead, so there can be a wall above and below
		if stuck && s.Next != level.None && (s.Look[0].Scale == 0 || s.Look[1].Scale == 0) {
			t.Errorf("room %d is stuck, but nothing is there when it rises", room)
		}
	}
	level := 0
	for i, r := range c.Rooms {
		if s := c.Sectors[i]; moving[i] && (s.FloorStat|s.CeilingStat)&mapv7.Sloped != 0 {
			if level++; r.FloorSlope != nil || r.CeilingSlope != nil {
				t.Errorf("room %d moves and slopes", i)
			}
		}
	}
	if level == 0 {
		t.Error("no room that slopes moves")
	}
}

// TestMadeMoments looks around from every piece that touches something that moves, at every moment.
func TestMadeMoments(t *testing.T) {
	_, all := convertMade(t)
	c := all[doorsLevel]
	black := make([]byte, 0x8000)
	views := 0
	for k := range cells.Poses {
		l := c.moment(k)
		for _, shape := range []string{"tall", "wide"} {
			v, err := spec.WalkView(shape)
			if err != nil {
				t.Fatal(err)
			}
			w := &spec.Walker{View: v, Level: l}
			for i, p := range l.Pieces {
				r := &l.Rooms[p.Room]
				if r.Ceiling <= r.Floor || !slices.ContainsFunc(p.Sides, func(s level.Side) bool { return s.Corner != level.None }) {
					continue
				}
				var x, y int64
				for _, s := range p.Sides {
					x, y = x+s.At.X, y+s.At.Y
				}
				n := int64(len(p.Sides))
				for turn := range 5 {
					picture := spec.NewPicture(v, func(int) []byte { return black })
					w.Walk(picture, spec.Camera{X: x << 8 / n, Y: y << 8 / n, Z: int64(r.Floor+r.Ceiling) << 7,
						Angle: uint16(turn * 13107), Horizon: v.H/2 + 1, Piece: i})
					bad := 0
					for _, painted := range picture.Painted {
						if painted != 1 {
							bad++
						}
					}
					if views++; bad > 0 || w.Gaps > 0 || w.Full {
						t.Errorf("moment %d, piece %d, direction %d, %s: %d pixels are not drawn once, %d gaps", k, i, turn, shape, bad, w.Gaps)
					}
				}
			}
		}
	}
	t.Logf("%d views", views)
	if views < 1000 {
		t.Error("too few views")
	}
}

// TestMadePanes checks what can go: glass and force fields.
func TestMadePanes(t *testing.T) {
	_, all := convertMade(t)
	for _, c := range all {
		pane := map[int]int{} // of each changing texture
		of := map[int][]int{} // and the other way round, for each side
		seen, unseen, tagged, others := 0, 0, 0, map[int]bool{}
		for _, s := range c.sides() {
			w := &c.Walls[s.wall]
			for i, part := range s.Look {
				if part.Changing != level.None && (i != 2 || panes[w.OverPic] == 0) {
					others[part.Changing] = true
				}
			}
			if w.OtherWall < 0 || w.OverPic != made.Glass && w.OverPic != made.OtherGlass && w.OverPic != made.Field && w.OverPic != made.UnseenField {
				continue
			}
			o := &c.Walls[w.OtherWall]
			field := w.OverPic == made.Field || w.OverPic == made.UnseenField
			if s.Blocks != (field || w.Stat&mapv7.WallBlocks != 0) || s.BlocksShots != (field || w.Stat&mapv7.WallBlocksShots != 0) {
				t.Errorf("level %d: wall %d blocks %v, shots %v", c.number, s.wall, s.Blocks, s.BlocksShots)
			}
			if w.OverPic == made.UnseenField {
				if unseen++; w.LoTag != 0 || o.LoTag != 0 {
					tagged++
				}
				if s.Kind != level.Opening {
					t.Errorf("level %d: wall %d shows a field that nobody sees", c.number, s.wall)
				}
				continue
			}
			if seen++; s.Kind != level.Grate || s.Look[2].Changing == level.None {
				t.Errorf("level %d: wall %d is a pane that cannot go", c.number, s.wall)
				continue
			}
			n, id := s.Look[2].Changing, min(s.wall, int(w.OtherWall))
			if last, ok := pane[n]; ok && last != id {
				t.Errorf("level %d: the panes of walls %d and %d share a texture", c.number, last, id)
			}
			pane[n] = id
			of[id] = append(of[id], n)
			if same := w.OverPic == o.OverPic && w.Pal == o.Pal; len(of[id]) == 2 && same != (of[id][0] == of[id][1]) {
				t.Errorf("level %d: the two sides of wall %d have the textures %v, and look the same: %v", c.number, id, of[id], same)
			}
			want := level.Changing{Pictures: 1}
			if w.OverPic == made.Field {
				want = level.Changing{Pictures: 3, Ticks: 2}
			}
			if got := c.Changing[n]; got.Pictures != want.Pictures || got.Ticks != want.Ticks || got.Back {
				t.Errorf("level %d: wall %d changes like %+v", c.number, s.wall, got)
			}
		}
		for id, n := range of {
			if len(n) != 2 {
				t.Errorf("level %d: pane %d is drawn on %d sides", c.number, id, len(n))
			}
		}
		for n := range others {
			if _, ok := pane[n]; ok {
				t.Errorf("level %d: something else goes with a pane", c.number)
			}
		}
		if c.Panes != seen || c.Unseen != unseen || c.Unswitched != tagged {
			t.Errorf("level %d: %d panes, %d unseen, %d of them with a tag, not %d, %d, %d", c.number, c.Panes, c.Unseen, c.Unswitched, seen, unseen, tagged)
		}
		if c.number == looksLevel+1 && (seen < 10 || unseen < 4 || tagged < 2 || len(pane) == len(of)) {
			t.Errorf("only %d panes with %d looks, %d unseen, %d of them with a tag", len(of), len(pane), unseen, tagged)
		}
	}
}

// TestMadeBlasts checks how rooms start that are blown open later: shut, and without their sky.
func TestMadeBlasts(t *testing.T) {
	_, all := convertMade(t)
	for i, c := range all {
		// floor and ceiling of the rooms with such an effect, in the order of the effects, as in the file
		var want [][2]int32
		if i == looksLevel {
			want = [][2]int32{{0, 0}, {1024, -9216}, {-2048, -12288}, {-1024, -1024}, {0, 0}, {-512, -512}, {-1024, -1024}, {0, 0}}
		}
		const alone = 7 // nothing leads to it, so it keeps its sky
		blown, roofed := map[int]bool{}, 0
		f := c.shape.frame
		for _, p := range c.Sprites {
			if p.Pic != effectObject || p.LoTag != effectBlast {
				continue
			}
			n, r, s := len(blown), &c.Rooms[p.Sector], &c.Sectors[p.Sector]
			blown[int(p.Sector)] = true
			if n >= len(want) {
				t.Fatalf("level %d has more than %d blown rooms", c.number, len(want))
			}
			if floor, ceiling := f.height(int64(want[n][0])), f.height(int64(want[n][1])); r.Floor != floor || r.Ceiling != ceiling {
				t.Errorf("blown room %d is from %d to %d high, not %d to %d", n, r.Floor, r.Ceiling, floor, ceiling)
			}
			sky := s.CeilingStat&mapv7.Parallax != 0
			if sky && n != alone {
				roofed++
				if r.CeilingPaint != c.Rooms[0].CeilingPaint {
					t.Errorf("blown room %d has the ceiling %v, not %v", n, r.CeilingPaint, c.Rooms[0].CeilingPaint)
				}
			}
			if (r.Flags&level.SkyCeiling != 0) != (n == alone) {
				t.Errorf("blown room %d has the flags %#x", n, r.Flags)
			}
		}
		if c.Blown != len(want) || len(blown) != len(want) || c.Roofed != roofed {
			t.Errorf("level %d: %d rooms are blown, %d of them have a roof, not %d, %d", c.number, c.Blown, c.Roofed, len(want), roofed)
		}
		for n, s := range c.Sectors {
			r := &c.Rooms[n]
			if blown[n] {
				continue
			}
			if r.Floor != f.height(int64(s.FloorZ)) || r.Ceiling != f.height(int64(s.CeilingZ)) {
				t.Errorf("level %d: room %d is from %d to %d high", c.number, n, r.Floor, r.Ceiling)
			}
			water := s.LoTag == 1 && s.FloorStat&mapv7.Parallax == 0
			if (r.Flags&level.SkyCeiling != 0) != (s.CeilingStat&mapv7.Parallax != 0) || (r.Flags&level.SkyFloor != 0) != (s.FloorStat&mapv7.Parallax != 0) ||
				(r.Flags&level.Water != 0) != water {
				t.Errorf("level %d: room %d has the flags %#x", c.number, n, r.Flags)
			}
		}
	}
}

// slopes compares the heights at the corners of a room with those that its first wall and its slopes say.
// They may be off by slack more than usual. It returns how many of them slopes had a say in.
func (c *converted) slopes(t *testing.T, room int, slack float64) (sloped int) {
	t.Helper()
	s, r := &c.Sectors[room], &c.Rooms[room]
	first := &c.Walls[s.FirstWall]
	next := &c.Walls[first.Next]
	dx, dy := float64(next.X-first.X), float64(next.Y-first.Y)
	for _, w := range c.Walls[s.FirstWall:][:s.Walls] {
		away := (dx*float64(w.Y-first.Y) - dy*float64(w.X-first.X)) / math.Hypot(dx, dy)
		at := c.shape.frame.point(int64(w.X), int64(w.Y))
		for _, p := range []struct {
			stat      uint16
			slope     int16
			room, got int
		}{
			{s.FloorStat, s.FloorSlope, r.Floor, r.FloorAt(int(at.X), int(at.Y))},
			{s.CeilingStat, s.CeilingSlope, r.Ceiling, r.CeilingAt(int(at.X), int(at.Y))},
		} {
			want := float64(p.room)
			if p.stat&mapv7.Sloped != 0 && p.slope != 0 {
				want -= float64(p.slope) * away / 256 / 32 // 32 heights are 1/8 unit
				sloped++
			}
			// half a step of the slope along x and y, for each 1/8 unit, and rounding
			if off := math.Abs(float64(p.got) - want); off > 1.5+math.Abs(away)/2/4096+slack {
				t.Fatalf("level %d: room %d is %d high at %d, %d, not %.1f", c.number, room, p.got, w.X, w.Y, want)
			}
		}
	}
	return sloped
}

// TestMadeSlopes compares the heights at all corners with the rule of the level file: a plane falls to the
// right of the first wall of its room, by its slope / 256 heights for each step.
func TestMadeSlopes(t *testing.T) {
	_, all := convertMade(t)
	sloped := 0
	for _, c := range all {
		moving := map[int]bool{}
		for _, v := range c.shape.moves {
			moving[v.room] = true
		}
		for i := range c.Rooms {
			if moving[i] {
				continue
			}
			sloped += c.slopes(t, i, 0)
		}
	}
	if sloped < 1000 {
		t.Errorf("%d corners of slopes", sloped)
	}
}

// TestMadeSides compares how each side is painted with the bits of its wall.
func TestMadeSides(t *testing.T) {
	_, all := convertMade(t)
	counts := map[string]int{}
	for _, c := range all {
		for _, s := range c.sides() {
			w := &c.Walls[s.wall]
			mirrored := w.Stat&mapv7.WallMirrored != 0
			if s.Along != 0 && s.Along < 0 != mirrored {
				t.Errorf("level %d: wall %d has %d texels, mirrored: %v", c.number, s.wall, s.Along, mirrored)
			}
			oneWay := w.OtherWall >= 0 && w.Stat&mapv7.WallOneWay != 0
			if want := w.OtherWall < 0 || oneWay; (s.Kind == level.Wall) != want {
				t.Errorf("level %d: wall %d has kind %d", c.number, s.wall, s.Kind)
				continue
			}
			if s.Kind == level.Wall && (!s.Blocks || !s.BlocksShots) {
				t.Errorf("level %d: wall %d lets through", c.number, s.wall)
			}
			// what a part hangs from: usually, and with the bit
			hangs := [][2]int{{level.OtherCeiling, level.OwnCeiling}, {level.OtherFloor, level.OwnCeiling}, {level.LowerCeiling, level.HigherFloor}}
			if s.Kind == level.Wall {
				hangs = [][2]int{{level.OwnCeiling, level.OwnFloor}}
			}
			for i, part := range s.Look {
				if part.Scale == 0 {
					continue
				}
				from := w
				if i == 1 && w.Stat&mapv7.WallSwapBottom != 0 {
					from = &c.Walls[w.OtherWall]
					counts["swapped below"]++
				}
				other := 0
				if from.Stat&mapv7.WallAlignBottom != 0 {
					other = 1
					counts["hangs differently"]++
				}
				if part.Hangs != hangs[i][other] || part.Flipped != (from.Stat&mapv7.WallFlipped != 0) {
					t.Errorf("level %d: part %d of wall %d hangs from %d, upside down: %v", c.number, i, s.wall, part.Hangs, part.Flipped)
				}
				light := s.Light
				if i == 1 {
					light = s.LightBelow
				}
				if want := min(max((int(from.Shade)+32+2)/4-8, 0), 7); light != want {
					t.Errorf("level %d: part %d of wall %d has light %d, not %d", c.number, i, s.wall, light, want)
				}
				if part.Flipped {
					counts["upside down"]++
				}
			}
			if mirrored {
				counts["mirrored"]++
			}
			if oneWay {
				counts["one-way"]++
			}
		}
	}
	t.Log(counts)
	for _, what := range []string{"swapped below", "hangs differently", "upside down", "mirrored", "one-way"} {
		if counts[what] < 5 {
			t.Errorf("only %d sides are %s", counts[what], what)
		}
	}
}

// TestMadeAnimations converts one level alone, because then every texture has its own place. It looks at
// the walls that show an animation, and at those that show something else.
func TestMadeAnimations(t *testing.T) {
	all := convertLevels(made.Looks())
	if all.err != nil {
		t.Fatal(all.err)
	}
	if n, _ := all.Store.Replaced(); n > 0 {
		t.Fatalf("%d textures are replaced", n)
	}
	frames := map[int16]level.Changing{made.Animated: {Pictures: 4, Ticks: 4}, made.Swinging: {Pictures: 3, Ticks: 8, Back: true},
		made.Backwards: {Pictures: 3, Ticks: 16}, made.Field: {Pictures: 3, Ticks: 2}}
	counts := map[int16]int{}
	c := all.levels[0]
	for _, s := range c.sides() {
		w := &c.Walls[s.wall]
		for i, part := range s.Look {
			picture := w.Pic
			switch {
			case part.Scale == 0:
				continue
			case i == 1 && w.Stat&mapv7.WallSwapBottom != 0:
				picture = c.Walls[w.OtherWall].Pic
			case i == 2, w.OtherWall >= 0 && w.Stat&mapv7.WallOneWay != 0:
				picture = w.OverPic
			}
			want, moves := frames[picture]
			if part.Changing == level.None {
				if moves {
					t.Errorf("wall %d shows the animated picture %d, and stands still", s.wall, picture)
				}
				continue
			}
			got := c.Changing[part.Changing]
			got.First = level.Texture{}
			if moves && got != want || !moves && (got.Pictures != 1 || got.Ticks != 0 || got.Back) {
				t.Errorf("wall %d with picture %d changes like %+v, not %+v", s.wall, picture, got, want)
			}
			counts[picture]++
		}
	}
	for picture := range frames {
		if counts[picture] < 5 {
			t.Errorf("the animated picture %d is on %d walls", picture, counts[picture])
		}
	}
}

// TestMadeObjects goes through the objects of each level file: which ones are left out, and why, and how
// the others are seen.
func TestMadeObjects(t *testing.T) {
	e, all := convertMade(t)
	for i, c := range all {
		hidden, onFloor, outside, n := 0, 0, 0, 0
		f := c.shape.frame
		for k, p := range c.Sprites {
			tile := e.Store.Tile(int(p.Pic))
			if p.Pic <= 10 || p.Stat&mapv7.SpriteInvisible != 0 || tile == nil || p.RepeatX == 0 || p.RepeatY == 0 {
				hidden++
				continue
			}
			if p.Stat&mapv7.SpriteOnFloor != 0 {
				onFloor++
				continue
			}
			// what is far from its room, or too high
			x, y := (int64(p.X)-f.x)/2, (f.y-int64(p.Y))/2
			tall := max(1, tile.H*int(p.RepeatY)/8)
			inside := slices.ContainsFunc(c.Pieces, func(q level.Piece) bool {
				return q.Room == int(p.Sector) && slices.ContainsFunc(q.Edges(), func(e cells.Edge) bool {
					return near(cells.Point{X: x, Y: y}, e.From[0], e.To[0], 24) // 3 units
				}) || q.Room == int(p.Sector) && q.Contains(cells.Point{X: x, Y: y})
			})
			low := f.height(int64(p.Z)) + (int(p.OffsetY)+tile.Y)*int(p.RepeatY)/8
			if p.Stat&mapv7.SpriteCentred != 0 {
				low -= tall / 2
			}
			if !inside || low+tall > 32767 {
				outside++
				continue
			}
			if n >= len(c.Objects) {
				t.Fatalf("level %d: object %d and all after it are missing", c.number, k)
			}
			o := &c.Objects[n]
			flat, mirrored, half := p.Stat&mapv7.SpriteOnWall != 0, p.Stat&mapv7.SpriteMirrored != 0, max(1, tile.W*int(p.RepeatX)/16)
			if (o.Flat != nil) != flat { // one is missing, so all numbers after it are wrong
				t.Fatalf("level %d: object %d is flat on a wall: %v", c.number, k, !flat)
			}
			if o.Low != low || o.High != low+tall || o.Blocks != (p.Stat&mapv7.SpriteBlocks != 0) || o.BlocksShots != (p.Stat&mapv7.SpriteBlocksShots != 0) ||
				o.OneSided != (flat && p.Stat&mapv7.SpriteOneSided != 0) {
				t.Errorf("level %d: object %d is %+v", c.number, k, *o)
			}
			// its middle, and its width
			dx, dy, wide := int64(0), int64(0), 2*o.DX
			if flat {
				dx, dy = int64(o.DX/2), int64(o.DY/2)
				wide = int(root(int64(o.DX)*int64(o.DX) + int64(o.DY)*int64(o.DY)))
				if (o.Flat.Along < 0) != mirrored || o.Flat.Flipped != (p.Stat&mapv7.SpriteFlipped != 0) {
					t.Errorf("level %d: the flat object %d has the wrong way round", c.number, k)
				}
			} else if o.Mirrored != mirrored {
				t.Errorf("level %d: object %d is mirrored: %v", c.number, k, o.Mirrored)
			}
			if off := max(int64(o.X)+dx-x, x-int64(o.X)-dx, int64(o.Y)+dy-y, y-int64(o.Y)-dy); off > 25 || wide > 2*half+2 || wide < 2*half-3 {
				t.Errorf("level %d: object %d is %d off, and %d wide, not %d", c.number, k, off, wide, 2*half)
			}
			n++
		}
		if hidden != c.Hidden || onFloor != c.OnFloor || outside != c.Outside || n != len(c.Objects) {
			t.Errorf("level %d: %d objects, %d hidden, %d on the floor, %d outside, not %d, %d, %d, %d", c.number,
				len(c.Objects), c.Hidden, c.OnFloor, c.Outside, n, hidden, onFloor, outside)
		}
		if i == looksLevel && (outside != made.LooksOutside || onFloor < 3 || hidden < 4) {
			t.Errorf("%d objects outside, %d on the floor, %d hidden", outside, onFloor, hidden)
		}
		// everyone is in the piece in which its middle lies, and in others if it is wide
		pieces := make([]int, len(c.Objects))
		for _, p := range c.Pieces {
			for _, o := range p.Objects {
				pieces[o]++
			}
		}
		if slices.Contains(pieces, 0) {
			t.Errorf("level %d: an object is in no piece", c.number)
		}
		if i == looksLevel && slices.Max(pieces) < 5 {
			t.Error("no object reaches far")
		}
	}
}

// TestMadeBytes converts everything once more. The bytes must be the same, and fit into the ROM.
func TestMadeBytes(t *testing.T) {
	var first []byte
	for round := range 2 {
		e, all := convertMade(t)
		if round == 1 {
			again := convertLevels(made.Levels()...)
			if again.err != nil {
				t.Fatal(again.err)
			}
			e, all = again.Episode, again.levels
		}
		image, sum := rom.New(FirstTexture+e.Store.Banks(), LevelBytes/rom.BankSize), 0
		out := append(e.Store.Data(), e.Store.Table(FirstTexture)...)
		for _, c := range all {
			at, size, err := c.Level.Write(image)
			if err != nil {
				t.Fatal(err)
			}
			out = append(out, byte(at.Address), byte(at.Address>>8), at.Bank)
			sum += size.Total()
		}
		if out = append(out, image.Data...); round == 1 {
			if !bytes.Equal(first, out) {
				t.Error("two conversions differ")
			}
			continue
		}
		first = out
		walls, objects := e.Store.Textures()
		replaced, share := e.Store.Replaced()
		t.Logf("%d textures of walls, %d of objects; %d are not shown, on %.1f%% of all wall; the levels take %.1f KB",
			walls, objects, replaced, float64(share)/10, float64(sum)/1024)
		if walls > WallTextures || objects > ObjectTextures || sum > LevelBytes {
			t.Error("too much for the ROM")
		}
		if replaced == 0 || share > 50 { // it was 42 when this was written
			t.Errorf("%d textures of walls are not shown, on %d thousandths of all wall", replaced, share)
		}
	}
}
