// SPDX-License-Identifier: GPL-2.0-or-later

package spec

import (
	"fmt"
	"math"
	"math/rand"
	"slices"

	"slipway/internal/cells"
	"slipway/internal/level"
)

// This is the walk once more in the plainest way there is: a ray for every pixel, with floating
// point numbers. It shares no code with the walk that it checks.

type exact struct {
	v        *View
	l        *level.Level
	horizon  int
	piece    int
	x, y, z  float64 // the eye, units
	sin, cos float64
	fx, fy   float64 // focal lengths, columns and rows
}

// what a ray meets. part is Upper or Lower for the parts of a side, Ceiling or Floor.
type hit struct {
	piece, side int
	part        Op
	x, y, z     float64 // depth
	along       float64 // 0 to 1 along the side
	step        int     // on the way of the ray
}

// step is a piece that a ray crosses.
type step struct {
	piece, side int     // the side by which it leaves
	x, y        float64 // where it leaves
	from, to    float64 // depth
	on          [2]int  // steps with the same number have one ceiling, or one floor, that goes on between them
}

func newExact(v *View, l *level.Level, cam Camera) *exact {
	e := &exact{v: v, l: l, horizon: cam.Horizon, piece: cam.Piece, fx: float64(v.FocalX) / 65536, fy: float64(v.FocalY) / 65536}
	e.x, e.y, e.z = float64(cam.X)/2048, float64(cam.Y)/2048, float64(cam.Z)/2048
	e.sin, e.cos = math.Sincos(float64(cam.Angle&^15) * 2 * math.Pi / 65536) // the engine has 4,096 directions
	return e
}

func testView(name string) *View {
	v, err := WalkView(name)
	if err != nil {
		panic(err)
	}
	for i := range v.Tables[gradientAt:] {
		v.Tables[gradientAt+i] = 255 // so that it shows if something reads past the reciprocals
	}
	return v
}

func height(stored int, s *level.Slope, x, y float64) float64 {
	h := float64(stored) / 8
	if s != nil {
		h += ((x-float64(s.X)/8)*float64(s.East) + (y-float64(s.Y)/8)*float64(s.North)) / 4096
	}
	return h
}

func planeHeight(r *level.Room, ceiling bool, x, y float64) float64 {
	if ceiling {
		return height(r.Ceiling, r.CeilingSlope, x, y)
	}
	return height(r.Floor, r.FloorSlope, x, y)
}

// ahead is the way of the rays of a column for each unit of depth.
func (e *exact) ahead(c float64) (dx, dy float64) {
	t := (2*c + 1 - float64(e.v.W)) / float64(e.v.W)
	return e.cos + t*e.sin, e.sin - t*e.cos
}

// rise is how much the ray of a pixel's middle rises for each unit of depth.
func (e *exact) rise(y int) float64 { return (float64(e.horizon-(y+1)) - .5) / e.fy }

// column follows the rays of a column. rows is what each row shows, from the top, and way is where they all
// pass. It goes on to the end of the room in which the last ray ends.
func (e *exact) column(c float64) (rows []hit, way []step) {
	dx, dy := e.ahead(c)
	rows = make([]hit, e.v.H)
	left := len(rows)
	piece, from, on := e.piece, 0.0, [2]int{}
	for {
		if len(way) > 5000 {
			panic("a ray does not end")
		}
		p := &e.l.Pieces[piece]
		r := &e.l.Rooms[p.Room]
		// the side through which it leaves: its start is on the left of the ray, its end on the right
		best, depth, share := -1, math.Inf(1), 0.0
		for i, s := range p.Sides {
			b := p.Sides[(i+1)%len(p.Sides)].At
			ax, ay := float64(s.At.X)/8-e.x, float64(s.At.Y)/8-e.y
			bx, by := float64(b.X)/8-e.x, float64(b.Y)/8-e.y
			if !(dx*ay-dy*ax >= 0 && dx*by-dy*bx < 0) {
				continue
			}
			ex, ey := bx-ax, by-ay
			best, depth = i, (ax*ey-ay*ex)/(dx*ey-dy*ex)
			if math.Abs(ex) > math.Abs(ey) {
				share = (dx*depth - ax) / ex
			} else {
				share = (dy*depth - ay) / ey
			}
		}
		if best < 0 {
			panic(fmt.Sprintf("no side is behind piece %d", piece))
		}
		depth = math.Max(depth, from)
		x, y := e.x+dx*depth, e.y+dy*depth
		s := &p.Sides[best]
		if left > 0 {
			end := e.ends(r, s, x, y, e.x+dx*from, e.y+dy*from)
			for i := range rows {
				if rows[i].part != Next {
					continue
				}
				rise := float64(e.horizon-(i+1)) / e.fy
				if part := end.part(e.z+rise*from, e.z+rise*depth); part != Next {
					rows[i] = hit{piece, best, part, x, y, depth, share, len(way)}
					left--
				}
			}
		}
		way = append(way, step{piece, best, x, y, from, depth, on})
		if s.Next == level.None || left == 0 && s.Kind != level.Cut {
			return rows, way
		}
		for k := range on {
			if !goesOn(r, &e.l.Rooms[e.l.Pieces[s.Next].Room], s, k == 0) {
				on[k]++
			}
		}
		piece, from = s.Next, depth
	}
}

// goesOn tells whether the ceilings or the floors on both sides of a side are one plane that looks the same.
// Then it is painted where it ends, so it hides no object that faces the viewer; see docs/formats.md.
func goesOn(a, b *level.Room, s *level.Side, ceiling bool) bool {
	if a == b {
		return true
	}
	pa, fa := painted(a, ceiling)
	pb, fb := painted(b, ceiling)
	if fa == fb && fa&(level.SkyCeiling|level.SkyFloor) != 0 {
		return true
	}
	if s.Kind == level.Grate || pa != pb || fa != fb {
		return false
	}
	for _, at := range [3][2]float64{{}, {4096, 0}, {0, 4096}} {
		if planeHeight(a, ceiling, at[0], at[1]) != planeHeight(b, ceiling, at[0], at[1]) {
			return false
		}
	}
	return true
}

// ends is where the rays of a column can end in a piece.
type ends struct {
	ceiling, floor   float64 // heights where they leave it
	ceiling0, floor0 float64 // and where they enter it
	sky, void        bool    // between two skies nothing ends
	wall             bool    // the side leads nowhere
	top, bottom      float64 // of the opening
}

func (e *exact) ends(r *level.Room, s *level.Side, x, y, x0, y0 float64) *ends {
	out := &ends{ceiling: planeHeight(r, true, x, y), floor: planeHeight(r, false, x, y),
		ceiling0: planeHeight(r, true, x0, y0), floor0: planeHeight(r, false, x0, y0), wall: s.Next == level.None}
	if !out.wall {
		other := &e.l.Rooms[e.l.Pieces[s.Next].Room]
		both := r.Flags & other.Flags
		out.sky, out.void = both&level.SkyCeiling != 0, both&level.SkyFloor != 0
		out.top, out.bottom = planeHeight(other, true, x, y), planeHeight(other, false, x, y)
	}
	return out
}

// part tells what a ray meets that enters at one height and would leave at another one: Next if nothing.
func (e *ends) part(from, to float64) Op {
	over, under := to > e.ceiling && !e.sky, to <= e.floor && !e.void
	if over && under { // floor and ceiling meet in this piece: the ray ends at the one that comes first
		over = share(e.ceiling0-from, e.ceiling-to) <= share(from-e.floor0, to-e.floor)
	}
	switch {
	case over:
		return Ceiling
	case under:
		return Floor
	case e.wall, to > e.top && !e.sky:
		return Upper
	case to <= e.bottom && !e.void:
		return Lower
	}
	return Next
}

// share tells on which part of a way a value reaches 0 that is from at its start and to, below 0, at its end.
func share(from, to float64) float64 {
	if from <= 0 {
		return 0
	}
	return from / (from - to)
}

// crossing tells which rooms have a floor and a ceiling that meet inside of them.
func crossing(l *level.Level) []bool {
	open, shut := make([]bool, len(l.Rooms)), make([]bool, len(l.Rooms))
	for _, p := range l.Pieces {
		r := &l.Rooms[p.Room]
		for _, s := range p.Sides {
			x, y := float64(s.At.X)/8, float64(s.At.Y)/8
			high := planeHeight(r, true, x, y) - planeHeight(r, false, x, y)
			open[p.Room] = open[p.Room] || high > 0
			shut[p.Room] = shut[p.Room] || high < 0
		}
	}
	for i := range open {
		open[i] = open[i] && shut[i]
	}
	return open
}

// Labels: piece, side and part. The planes have side 31 and more than sides can have.
func label(piece, side int, part Op) int32 {
	if part == Sprite {
		return int32(piece + 1) // an object; no other label is this small
	}
	if side == level.None {
		side = 32
	}
	return int32((piece+1)<<11 | side<<5 | int(part))
}

func unlabel(l int32) (piece, side int, part Op) { return int(l>>11) - 1, int(l >> 5 & 63), Op(l & 31) }

// alike tells whether a drawn label shows the same as a ray. Planes that go on across a side may bear
// the name of either piece.
func (e *exact) alike(drawn int32, h *hit) bool {
	piece, side, part := unlabel(drawn)
	if part != h.part {
		return false
	}
	if part != Ceiling && part != Floor {
		return piece == h.piece && side == h.side
	}
	a, b := &e.l.Rooms[e.l.Pieces[piece].Room], &e.l.Rooms[e.l.Pieces[h.piece].Room]
	if a == b {
		return true
	}
	up := part == Ceiling
	pa, fa := painted(a, up)
	pb, fb := painted(b, up)
	if pa != pb || fa != fb {
		return false
	}
	if fa&(level.SkyCeiling|level.SkyFloor) != 0 {
		return true
	}
	return math.Abs(planeHeight(a, up, h.x, h.y)-planeHeight(b, up, h.x, h.y)) < 1
}

// painted returns the ramp and the light in which a ceiling or a floor is seen, and the flag that says
// whether it is sky or water.
func painted(r *level.Room, ceiling bool) (level.Paint, uint8) {
	paint, sky, flag := r.FloorPaint, uint8(level.SkyFloor), r.Flags&level.Water
	if ceiling {
		paint, sky, flag = r.CeilingPaint, level.SkyCeiling, 0
	}
	if r.Flags&sky != 0 {
		return level.Paint{Ramp: paint.Ramp}, sky
	}
	paint.Light = min(max(paint.Light+r.Light, 0), 7)
	return paint, flag
}

// camera picks a place in a piece and a direction to look in.
func camera(l *level.Level, v *View, rnd *rand.Rand) (Camera, bool) {
	piece := rnd.Intn(len(l.Pieces))
	p := &l.Pieces[piece]
	weight, sum, x, y := make([]float64, len(p.Sides)), 0.0, 0.0, 0.0
	for i := range weight {
		weight[i] = rnd.ExpFloat64()
		sum += weight[i]
	}
	for i, s := range p.Sides {
		x += float64(s.At.X) * weight[i] / sum
		y += float64(s.At.Y) * weight[i] / sum
	}
	cam := Camera{X: int64(x * 256), Y: int64(y * 256), Angle: uint16(rnd.Intn(65536)), Piece: piece}
	for i, s := range p.Sides {
		n := p.Sides[(i+1)%len(p.Sides)].At
		a, b := cells.Point{X: s.At.X << 8, Y: s.At.Y << 8}, cells.Point{X: n.X << 8, Y: n.Y << 8}
		if cells.Turn(a, b, cells.Point{X: cam.X, Y: cam.Y}) <= 0 {
			return cam, false
		}
	}
	r := &l.Rooms[p.Room]
	low, high := planeHeight(r, false, x/8, y/8), planeHeight(r, true, x/8, y/8)
	if high-low < 4 {
		return cam, false
	}
	eye := low + 1 + (high-low-2)*rnd.Float64()
	if rnd.Intn(4) > 0 {
		eye = math.Min(low+40, (low+high)/2)
	}
	cam.Z = int64(eye * 2048)
	cam.Horizon = v.H/2 + 1
	if rnd.Intn(3) == 0 {
		cam.Horizon = 1 + rnd.Intn(v.H)
	}
	return cam, true
}

// shot is a view that the walk has drawn, and what the rays of its pixels meet.
type shot struct {
	w       *Walker
	e       *exact
	cam     Camera
	labels  []int32 // of walls, floors and ceilings
	over    []int32 // of the things that are drawn later, 0 where there is none
	painted []byte
	rays    []hit
	ways    [][]step // for each column
	again   int      // columns of objects that the list draws once more
}

func shoot(w *Walker, cam Camera) *shot {
	v := w.View
	p := NewPicture(v, opaque)
	p.Labels, p.Things = make([]int32, v.W*v.H), make([]int32, v.W*v.H)
	type name struct{ from, object int } // of what the list holds from there on
	var names []name
	w.LabelFor = func(piece, side int, part Op) int32 {
		n := name{len(w.List), level.None}
		if part == Sprite {
			n.object = piece
		}
		names = append(names, n)
		return label(piece, side, part)
	}
	w.Walk(p, cam)
	s := &shot{w: w, e: newExact(v, w.Level, cam), cam: cam, labels: p.Labels, over: p.Things, painted: p.Painted,
		rays: make([]hit, v.W*v.H), ways: make([][]step, v.W)}
	for x := range v.W {
		rows, way := s.e.column(float64(x))
		s.ways[x] = way
		for y := range rows {
			s.rays[y*v.W+x] = rows[y]
		}
	}
	drawn := map[[2]int]bool{} // object and column
	for i, c := range w.List {
		for len(names) > 1 && names[1].from <= i {
			names = names[1:]
		}
		if c.Op != Later || names[0].object == level.None {
			continue
		}
		for x := range int(c.W[0] >> 8) {
			at := [2]int{names[0].object, int(c.W[0]&255) + x}
			s.again += b2i(drawn[at])
			drawn[at] = true
		}
	}
	return s
}

// opaque is a bank whose texels can be seen in any light, also in textures with holes.
func opaque(int) []byte { return opaqueBank }

var opaqueBank = func() []byte {
	b := make([]byte, 0x8000)
	for i := range b {
		b[i] = 255
	}
	return b
}()

// jitters is how far rounding may move a corner, in columns, and an edge, in units. A sliver that lies
// between the middles of two columns can show then, or a floor at the height of the eye.
var jitters = [4]struct{ columns, height float64 }{{-0.03, 0}, {0.03, 0}, {0, -1. / 28}, {0, 1. / 28}}

const farthest = 5 // pixels, and more than that

// beyond is a pixel just outside of the picture, and what its ray meets.
type beyond struct {
	hit
	way          []step
	column, rise float64
}

// outside returns the pixels beside one that lie outside of the picture. What is one pixel off at the edge of
// the picture can only be found there.
func (s *shot) outside(x, y int) (out []beyond) {
	v := s.w.View
	if x > 0 && x < v.W-1 && y > 0 && y < v.H-1 {
		return nil
	}
	for yy := y - 1; yy <= y+1; yy++ {
		for xx := x - 1; xx <= x+1; xx++ {
			if xx >= 0 && xx < v.W && yy >= 0 && yy < v.H {
				continue
			}
			moved, row := *s.e, min(max(yy, 0), v.H-1)
			moved.horizon += row - yy
			rows, way := moved.column(float64(xx))
			out = append(out, beyond{rows[row], way, float64(xx), moved.rise(row)})
		}
	}
	return out
}

// away tells how far each pixel is from one whose ray meets what the walk has drawn there.
func (s *shot) away() []int {
	v := s.w.View
	out := make([]int, len(s.rays))
	for x := range v.W {
		var beside [len(jitters)][]hit
		for y := range v.H {
			drawn := s.labels[y*v.W+x]
			away := farthest
			for d := 0; d < away; d++ {
				for yy := max(0, y-d); yy <= min(v.H-1, y+d) && d < away; yy++ {
					for xx := max(0, x-d); xx <= min(v.W-1, x+d); xx++ {
						if max(xx-x, x-xx, yy-y, y-yy) == d && s.e.alike(drawn, &s.rays[yy*v.W+xx]) {
							away = d
							break
						}
					}
				}
			}
			for k := 0; k < len(jitters) && away > 1; k++ {
				if beside[k] == nil {
					moved := *s.e
					moved.z += jitters[k].height
					beside[k], _ = moved.column(float64(x) + jitters[k].columns)
				}
				for yy := max(0, y-1); yy <= min(v.H-1, y+1); yy++ {
					if s.e.alike(drawn, &beside[k][yy]) {
						away = 1
					}
				}
			}
			if away > 1 && slices.ContainsFunc(s.outside(x, y), func(n beyond) bool { return s.e.alike(drawn, &n.hit) }) {
				away = 1
			}
			out[y*v.W+x] = away
		}
	}
	return out
}
