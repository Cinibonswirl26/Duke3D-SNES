// SPDX-License-Identifier: GPL-2.0-or-later

package spec

import (
	"slipway/internal/cells"
	"slipway/internal/level"
)

// Limits of a view.
const (
	MaxEntered = 256 // pieces
	fillBytes  = 10  // what it takes to fill all that is open with one colour
)

// Walker.Reached names the limits by these. For a thing that is left out it names all that stand in its way,
// and for a view that ends early the one that has ended it.
const (
	PieceLimit  = iota // MaxEntered
	ListLimit          // ListBytes
	ThingLimit         // MaxLater
	ColumnLimit        // LaterWidth
	Limits
)

// Camera is where the viewer is: position in 1/2,048 unit, angle in 1/65,536 of a turn, the row of
// the horizon counted from 1.
type Camera struct {
	X, Y, Z int64
	Angle   uint16
	Horizon int
	Piece   int
}

// Image is the picture of an object that faces the viewer, as in the table of pictures.
type Image struct {
	Bank, Slot, Column, Row, Columns, Rows int
}

// Walker finds out what is in view and writes the draw list.
type Walker struct {
	View   *View
	Level  *level.Level
	Images []Image
	Phase  int      // of the water
	Now    []uint16 // current words of the changing textures; if nil, the first ones

	Picture  *Picture
	List     []Command
	Size     int          // bytes of the list, with its end
	Entered  int          // pieces
	Work     Work         // what M4's code has to do for this view
	Most     int          // openings that waited at the same time
	Full     bool         // a limit has ended the view early: the rest is filled with one colour
	Reached  [Limits]bool // which limits have ended it or left something out
	Gaps     int          // openings in which rounding left no side
	LeftOut  int          // things that a limit has left out
	Compared int          // pairs of objects whose order was looked at
	Later    int          // things that are drawn after the walls
	Columns  int          // their columns
	// LabelFor names what is drawn, for Picture.Labels.
	LabelFor func(piece, side int, part Op) int32

	cam      Camera
	sin, cos int64
	waiting  []opening
	drawn    map[int]*[128]bool // columns in which an object is in the list already
}

// Work counts what the 3D part of a view is made of.
type Work struct {
	Pieces, Sides int // entered, and all of their sides
	Seen          int // sides in view
	Openings      int // rooms on the other side that were looked at
	Walls, Plains int // commands with a texture, and without
	Lines         int // commands with sloping edges
	Slopes        int // sloping planes of the rooms that were entered or looked at
	Fills         int // commands for sloping floors and ceilings
	Objects       int // looked at
	Things        int // drawn later: objects and see-through walls
}

type opening struct {
	piece, x0, x1 int
	near          int64 // its largest scale
}

// Walk draws a view.
func (w *Walker) Walk(p *Picture, cam Camera) {
	w.Picture, w.cam = p, cam
	w.List, w.Size, w.Entered, w.Work, w.Most = nil, 2, 0, Work{}, 0
	w.Full, w.Reached, w.Gaps, w.LeftOut, w.Later, w.Columns, w.Compared = false, [Limits]bool{}, 0, 0, 0, 0, 0
	w.drawn = map[int]*[128]bool{}
	w.sin, w.cos = Sine(cam.Angle), Cosine(cam.Angle)
	p.Clear(cam.Horizon - 1)
	w.waiting = []opening{{cam.Piece, 0, w.View.W, 0}}
	for len(w.waiting) > 0 && !w.Full {
		w.Most = max(w.Most, len(w.waiting))
		best := 0
		for i, o := range w.waiting {
			if o.near > w.waiting[best].near {
				best = i
			}
		}
		o := w.waiting[best]
		w.waiting = append(w.waiting[:best], w.waiting[best+1:]...)
		if !p.Open(o.x0, o.x1) {
			continue
		}
		if w.Entered == MaxEntered {
			w.end(o.piece, PieceLimit)
			break
		}
		w.Entered++
		w.enter(o)
	}
	p.DrawLater()
}

// fits tells whether that many bytes can be added. There is always room left for end.
func (w *Walker) fits(bytes int) bool { return w.Size+bytes+fillBytes <= ListBytes }

func command(op Op, words ...int64) Command {
	c := Command{Op: op}
	for i, v := range words {
		c.W[i] = uint16(v)
	}
	return c
}

func (w *Walker) add(list ...Command) {
	w.Size += Bytes(list) - 2
	w.List = append(w.List, list...)
	for i := range list {
		w.Picture.Run(&list[i])
	}
}

// end fills all that is still open with a dark colour, because a limit is reached. Openings are looked into
// from the nearest to the farthest, so what is missing is mostly far away. But a floor or a ceiling that goes
// on from room to room is drawn only where it ends, so even the part right in front can be missing.
func (w *Walker) end(piece, limit int) {
	w.Full, w.Reached[limit] = true, true
	w.label(piece, level.None, Close)
	w.dark(piece, 0, w.View.W)
}

// dark fills what is open in some columns with the darkest floor of a piece.
func (w *Walker) dark(piece, x0, x1 int) {
	paint := level.Paint{Ramp: w.Level.Rooms[w.Level.Pieces[piece].Room].FloorPaint.Ramp, Light: 7}
	w.add(command(Bare, columns(x0, x1)), command(Close), command(Floor, colour(paint, 0)|page(len(classEnds), x0)<<8))
}

// columns is how a list says which columns something covers.
func columns(x0, x1 int) int64 { return int64(x0 | (x1-x0)<<8) }

func (w *Walker) label(piece, side int, part Op) {
	if w.LabelFor != nil {
		w.Picture.Label = w.LabelFor(piece, side, part)
	}
}

// colour is what is taken off a texel or a gradient.
func colour(p level.Paint, change int) int64 {
	return int64(min(max(p.Light+change, 0), 7)-16*p.Ramp) & 255
}

func page(class, x0 int) int64 { return int64(pageBase + 2*class + x0&1) }

// turned returns a vector as the camera sees it: to the right, and ahead. The vector has 26 bits
// and a sign, the result is 64 times finer.
func (w *Walker) turned(dx, dy int64) (x, z int64) {
	return (dx*w.sin - dy*w.cos) >> 9, (dx*w.cos + dy*w.sin) >> 9
}

// column returns the first column whose middle is not to the left of a corner. A corner outside of
// the view counts as its edge.
func (w *Walker) column(x, z int64) int {
	switch {
	case x <= -z:
		return 0
	case x >= z:
		return w.View.W
	}
	f := norm(z)
	half := (x + z) >> 1
	if f.e >= 0 {
		half >>= f.e
	} else {
		half <<= -f.e
	}
	part := half * w.View.inverse(f).m >> 14 // 0 to 1 across the picture, 15 bits
	return int((part*int64(w.View.W) + 1<<14 - 1) >> 15)
}

// a line on the map as it is seen: a side, or a flat object
type line struct {
	x0, x1 int   // columns
	behind bool  // its left end is behind the viewer
	k      float // the scale is k x n
	n, dn  int64 // at column 0, and its step
	m, dm  int64 // m / n is the share of the line that lies to the left of a column
}

func (l *line) scale(c int) float { return l.k.times(norm(l.n + int64(c)*l.dn)) }

// project looks at a line from a to b. ok is false if it is seen from behind. on makes a line that
// goes through the viewer count as one just in front.
func (w *Walker) project(a, b cells.Point, on bool) (l line, ok bool) {
	ex, ey := b.X-a.X, b.Y-a.Y
	ax, ay := a.X<<8-w.cam.X, a.Y<<8-w.cam.Y
	d := ay*ex - ax*ey
	if d == 0 && on {
		d = 1
	}
	if d <= 0 {
		return l, false
	}
	xa, za := w.turned(ax, ay)
	xb, zb := w.turned(b.X<<8-w.cam.X, b.Y<<8-w.cam.Y)
	if za <= 0 && zb <= 0 {
		return l, false
	}
	l.x1, l.behind = w.View.W, za <= 0
	if za > 0 {
		l.x0 = w.column(xa, za)
	}
	if zb > 0 {
		l.x1 = w.column(xb, zb)
	}
	wide := int64(w.View.W)
	// The direction of a side of less than 16 units needs 8 more bits, or its scale is wrong when it is seen
	// end on.
	bits := 0
	if max(ex, -ex, ey, -ey) < 128 {
		bits = 8
	}
	right, ahead := (ex*w.sin-ey*w.cos)>>(8-bits), (ex*w.cos+ey*w.sin)>>(8-bits)
	l.dn = -2 * ahead
	l.n = wide*right - (1-wide)*ahead
	xa, za = xa<<bits>>7, za<<bits>>7
	l.dm = 2 * za
	l.m = (1-wide)*za - wide*xa
	l.k = norm(w.View.FocalY / wide).times(w.View.inverse(norm(d)))
	l.k.e -= bits
	return l, true
}

// share returns which part of the line lies to the left of a column, 0 to 1.
func (w *Walker) share(l *line, c int) float {
	n := l.n + int64(c)*l.dn
	if n <= 0 {
		return float{}
	}
	return norm(l.m + int64(c)*l.dm).times(w.View.inverse(norm(n)))
}

// a plane is a floor or a ceiling as it is seen
type plane struct {
	height int64 // above the eye at the place of the viewer, 1/2,048 unit
	level  bool
	row, d int64 // how many rows higher it is than a level one at column 0, and the step; 16.16
	paint  level.Paint
	class  int // sky or water; -1 for all others
}

func (w *Walker) plane(r *level.Room, ceiling bool) plane {
	z, s, p := r.Floor, r.FloorSlope, plane{level: true, paint: r.FloorPaint, class: -1}
	if ceiling {
		z, s, p.paint = r.Ceiling, r.CeilingSlope, r.CeilingPaint
	}
	p.height = int64(z)<<8 - w.cam.Z
	switch {
	case ceiling && r.Flags&level.SkyCeiling != 0, !ceiling && r.Flags&level.SkyFloor != 0:
		p.class, p.paint.Light = skyClass, -99
	case !ceiling && r.Flags&level.Water != 0:
		p.class = waterClass + w.Phase&3
	}
	if s == nil {
		return p
	}
	p.level = false
	east, north := int64(s.East), int64(s.North)
	p.height += ((w.cam.X-int64(s.X)<<8)*east + (w.cam.Y-int64(s.Y)<<8)*north) >> 12
	ahead, aside := east*w.cos+north*w.sin, east*w.sin-north*w.cos // 27 bits behind the point
	fy, wide := norm(w.View.FocalY), int64(w.View.W)
	scale := func(v int64) int64 { return fy.times(norm(v)).at(-27) }
	p.d = norm(scale(2 * aside)).times(w.View.inverse(norm(wide))).at(0)
	p.row = scale(ahead) - scale(aside) + p.d/2
	return p
}

// row returns how far above the horizon a plane meets a line at a column, 16.16.
func (p *plane) rowAt(l *line, c int) int64 {
	v := norm(p.height).times(l.scale(c)).at(16 - 23)
	if !p.level {
		v += p.row + int64(c)*p.d
	}
	return v
}

// classEnds are the heights at which the next class begins, in 1/16 unit
var classEnds = [15]int64{148, 195, 256, 338, 446, 589, 777, 1024, 1352, 1783, 2353, 3105, 4096, 5405, 7132}

func class(height int64) int { // 1/2,048 unit
	height = max(height, -height) >> 7
	c := 0
	for c < len(classEnds) && height >= classEnds[c] {
		c++
	}
	return c
}

// words returns what fills a plane from column x0 on.
func (w *Walker) words(p *plane, ceiling bool, light, x0 int) []int64 {
	c := p.class
	height := p.height
	var slope []int64
	if !p.level && c != skyClass {
		height, slope = w.tilt(p, ceiling, x0)
	}
	if c < 0 {
		c = class(height)
	}
	return append([]int64{colour(p.paint, light) | page(c, x0)<<8}, slope...)
}

// tilt returns where the gradient of a sloping plane begins at a column, 8.8, and its step. The line
// on which the plane is infinitely far away rises by the same amount in every column, and the gradient
// moves with it. If that line is too far off, the gradient stands at the end of its page, and the
// plane counts as higher or lower instead, so that its middle has the right depth.
func (w *Walker) tilt(p *plane, ceiling bool, x0 int) (height int64, slope []int64) {
	v := w.View
	most := int64(255-v.H)<<16 - 6554
	base := int64(128-w.cam.Horizon) << 16
	last := int64(v.W - 1)
	first := base + p.row
	ends := [2]int64{min(max(first, 0), most), min(max(first+last*p.d, 0), most)}
	half := int64(v.H) << 14
	if ceiling {
		half = -half
	}
	truth, drawn := half+p.row+last*p.d/2, half+(ends[0]+ends[1])/2-base
	height = p.height
	if (truth > 0) == (half > 0) && (drawn > 0) == (half > 0) && truth != 0 && drawn != 0 && truth != drawn {
		if truth < 0 {
			truth, drawn = -truth, -drawn
		}
		height = norm(height).times(norm(drawn)).times(v.inverse(norm(truth))).at(0)
	}
	step := norm(ends[1] - ends[0]).times(v.inverse(norm(last)))
	return height, []int64{(ends[0]+step.times(norm(int64(x0))).at(0))>>8 + 128, step.at(-8)}
}
