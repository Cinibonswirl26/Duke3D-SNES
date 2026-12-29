// SPDX-License-Identifier: GPL-2.0-or-later

package stats

import (
	"runtime"
	"slices"
	"sync"
	"sync/atomic"

	"slipway/internal/build"
	"slipway/internal/level"
	"slipway/internal/spec"
	"slipway/internal/views"
)

// The limits of a view, in the order in which they are printed.
const (
	Pieces  = spec.PieceLimit
	List    = spec.ListLimit
	Things  = spec.ThingLimit
	Columns = spec.ColumnLimit
	limits  = spec.Limits
)

// Limits are the largest values that a view can have.
var Limits = [limits]int{spec.MaxEntered, spec.ListBytes, spec.MaxLater, spec.LaterWidth}

var limitNames = [limits]string{"pieces", "list", "things", "columns"}

// Shapes are the two shapes of the window.
var Shapes = []string{"tall", "wide"}

const seed = 1 // the places are the same in every run

// Cost is what one view takes.
type Cost struct {
	Used    [limits]int
	Over    [limits]bool // limits that made the engine leave something out
	LeftOut int          // things that were left out
}

func (c *Cost) over() bool { return c.Over != [limits]bool{} }

// Place is a view that goes over a limit, with all that is needed to see it again.
type Place struct {
	spec.Camera
	Cost
	Room int
}

// Group is what the views into one level through one shape of the window cost.
type Group struct {
	Level       int
	Shape       string
	Open        bool // all doors are open
	Count       int
	Most, Usual [limits]int // the largest value, and the smallest that 95% of the views do not exceed
	Over        [limits]int // views over each limit
	Any         int         // views over at least one
	Places      []Place     // those views
}

// Look looks into every level from count places where someone can stand, for each shape of the window,
// first with the doors as they are at the start and then with all doors open. It calls done with
// each group. A level in which nobody can stand has groups without views.
func Look(e *build.Episode, count int, done func(*Group)) {
	images := views.Images(e)
	for i, start := range e.Levels {
		for _, shape := range Shapes {
			for _, open := range []bool{false, true} {
				l := start
				if open {
					l = views.Opened(start)
				}
				g := &Group{Level: i, Shape: shape, Open: open}
				if views.Standing(l) {
					g.look(l, images, count)
				}
				done(g)
			}
		}
	}
}

func (g *Group) look(l *level.Level, images []spec.Image, count int) {
	view, err := spec.WalkView(g.Shape)
	if err != nil {
		panic(err)
	}
	places := views.NewPlaces(l, seed)
	cams := make([]spec.Camera, count)
	for i := range cams {
		cams[i] = places.Next(view)
	}
	// All processors take views from the same row. Each result has its place, so the order in which
	// they are ready does not matter.
	costs := make([]Cost, count)
	var next atomic.Int64
	var wait sync.WaitGroup
	bugs := make(chan Bug, runtime.GOMAXPROCS(0))
	for range cap(bugs) {
		wait.Add(1)
		go func() {
			defer wait.Done()
			defer func() {
				if v := recover(); v != nil {
					bugs <- Caught(v)
				}
			}()
			w, picture := newWalker(view, l, images)
			for i := int(next.Add(1)) - 1; i < count; i = int(next.Add(1)) - 1 {
				w.Walk(picture, cams[i])
				costs[i] = cost(w)
			}
		}()
	}
	wait.Wait()
	select {
	case b := <-bugs:
		panic(b)
	default:
	}
	g.add(l, cams, costs)
}

// add sums up what the views cost.
func (g *Group) add(l *level.Level, cams []spec.Camera, costs []Cost) {
	g.Count = len(costs)
	for i := range costs {
		c := &costs[i]
		for k, over := range c.Over {
			if over {
				g.Over[k]++
			}
		}
		if c.over() {
			g.Any++
			g.Places = append(g.Places, Place{cams[i], *c, l.Pieces[cams[i].Piece].Room})
		}
	}
	for k := range limits {
		all := make([]int, len(costs))
		for i := range costs {
			all[i] = costs[i].Used[k]
		}
		slices.Sort(all)
		if n := len(all); n > 0 {
			g.Most[k], g.Usual[k] = all[n-1], all[(95*n+99)/100-1]
		}
	}
}

func newWalker(view *spec.View, l *level.Level, images []spec.Image) (*spec.Walker, *spec.Picture) {
	black := make([]byte, 0x8000) // colours do not matter here
	return &spec.Walker{View: view, Level: l, Images: images}, spec.NewPicture(view, func(int) []byte { return black })
}

// cost is what the view took that was walked last.
func cost(w *spec.Walker) Cost {
	return Cost{
		Used:    [limits]int{Pieces: w.Entered, List: w.Size, Things: w.Later, Columns: w.Columns},
		Over:    w.Reached,
		LeftOut: w.LeftOut,
	}
}
