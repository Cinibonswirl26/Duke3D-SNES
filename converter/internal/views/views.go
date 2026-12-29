// SPDX-License-Identifier: GPL-2.0-or-later

// Package views looks into a level from many places, and tells what that costs and whether the
// limits of a view are enough.
package views

import (
	"math/rand"
	"slices"
	"sort"

	"slipway/internal/cells"
	"slipway/internal/level"
	"slipway/internal/spec"
)

// Eye is how high the eye is above the floor, in 1/8 unit, and Head how much is above it at least.
const (
	Eye  = 38 * 8
	Head = 4 * 8
	low  = 16 * 8 // nobody gets into a room that is lower
)

// Opened returns a level in which every room that is shut has opened: its ceiling is as high as the
// lowest one next to it. So more is in view than the player ever sees at once.
func Opened(l *level.Level) *level.Level {
	out := *l
	out.Rooms = slices.Clone(l.Rooms)
	next := make([]int, len(l.Rooms))
	for _, p := range l.Pieces {
		for _, s := range p.Sides {
			if s.Next == level.None || l.Pieces[s.Next].Room == p.Room {
				continue
			}
			o := &l.Rooms[l.Pieces[s.Next].Room]
			if h := o.Ceiling; o.Ceiling > o.Floor && (next[p.Room] == 0 || h < next[p.Room]) {
				next[p.Room] = h
			}
		}
	}
	for i := range out.Rooms {
		r := &out.Rooms[i]
		if r.Ceiling <= r.Floor && next[i] > r.Floor {
			r.Ceiling = next[i]
		}
	}
	return &out
}

// Places picks places in a level where someone can stand, each as likely as any other of the same size.
type Places struct {
	l    *level.Level
	sums []float64 // areas up to each piece
	rnd  *rand.Rand
}

func NewPlaces(l *level.Level, seed int64) *Places {
	p := &Places{l: l, rnd: rand.New(rand.NewSource(seed))}
	sum := 0.0
	for i := range l.Pieces {
		r := &l.Rooms[l.Pieces[i].Room]
		if r.Ceiling-r.Floor >= low {
			sum += area(&l.Pieces[i])
		}
		p.sums = append(p.sums, sum)
	}
	return p
}

func area(p *level.Piece) float64 {
	twice := int64(0)
	for i, s := range p.Sides {
		n := p.Sides[(i+1)%len(p.Sides)].At
		twice += s.At.Y*n.X - s.At.X*n.Y
	}
	return float64(twice)
}

// Next is a camera at such a place, looking level into any direction.
func (p *Places) Next(v *spec.View) spec.Camera {
	for {
		i := sort.SearchFloat64s(p.sums, p.rnd.Float64()*p.sums[len(p.sums)-1])
		i = min(i, len(p.sums)-1)
		piece := &p.l.Pieces[i]
		// a point in one of the triangles between the first corner and each side
		first, n := piece.Sides[0].At, len(piece.Sides)
		pick := p.rnd.Float64() * area(piece)
		for k := 1; k+1 < n; k++ {
			a, b := piece.Sides[k].At, piece.Sides[k+1].At
			size := float64(cells.Turn(first, a, b))
			if pick -= size; pick > 0 && k+2 < n {
				continue
			}
			s, t := p.rnd.Float64(), p.rnd.Float64()
			if s+t > 1 {
				s, t = 1-s, 1-t
			}
			at := func(f, a, b int64) int64 { return f<<8 + int64((float64(a-f)*s+float64(b-f)*t)*256) }
			cam := spec.Camera{X: at(first.X, a.X, b.X), Y: at(first.Y, a.Y, b.Y), Piece: i,
				Angle: uint16(p.rnd.Intn(65536)), Horizon: v.H/2 + 1}
			r := &p.l.Rooms[piece.Room]
			x, y := int(cam.X>>8), int(cam.Y>>8)
			floor, ceiling := r.FloorAt(x, y), r.CeilingAt(x, y)
			if ceiling-floor < low || !inside(piece, cam.X, cam.Y) {
				break // the ceiling slopes down here, or rounding led out of the piece
			}
			cam.Z = int64(min(floor+Eye, ceiling-Head)) << 8
			return cam
		}
	}
}

func inside(p *level.Piece, x, y int64) bool {
	for i, s := range p.Sides {
		n := p.Sides[(i+1)%len(p.Sides)].At
		a, b := cells.Point{X: s.At.X << 8, Y: s.At.Y << 8}, cells.Point{X: n.X << 8, Y: n.Y << 8}
		if cells.Turn(a, b, cells.Point{X: x, Y: y}) <= 0 {
			return false
		}
	}
	return true
}
