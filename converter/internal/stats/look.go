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
	Pieces = iota
	List
	Things
	Columns
	limits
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
			w := newWatcher(view, l, images)
			for i := int(next.Add(1)) - 1; i < count; i = int(next.Add(1)) - 1 {
				costs[i] = w.cost(cams[i])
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

// watcher walks views and finds out which limits they reach.
type watcher struct {
	*spec.Walker
	picture *spec.Picture
	now     Cost
	left    int // things left out that are accounted for
}

func newWatcher(view *spec.View, l *level.Level, images []spec.Image) *watcher {
	black := make([]byte, 0x8000) // colours do not matter here
	w := &watcher{Walker: &spec.Walker{View: view, Level: l, Images: images},
		picture: spec.NewPicture(view, func(int) []byte { return black })}
	w.LabelFor = w.event
	return w
}

func (w *watcher) cost(cam spec.Camera) Cost {
	w.now, w.left = Cost{}, 0
	w.Walk(w.picture, cam)
	w.things()
	w.now.Used = [limits]int{Pieces: w.Entered, List: w.Size, Things: w.Later, Columns: w.Columns}
	w.now.LeftOut = w.LeftOut
	return w.now
}

// What a part of a wall and a thing need at most, with what is kept free for the end of the list.
var (
	partBytes  = most(spec.Wall, spec.TopLines, spec.BottomLines, spec.CeilingSlope, spec.FloorSlope, spec.Flipped, spec.Flipped)
	thingBytes = most(spec.Later, spec.Window, spec.Wall, spec.TopLines, spec.MaskedFlipped, spec.Next)
	endBytes   = most(spec.Bare, spec.Close, spec.Floor)
)

func most(ops ...spec.Op) (n int) {
	for _, op := range ops {
		n += 2 + 2*spec.Words[op]
	}
	return n
}

// event is called just before the walk adds something to the list. The walk does not say which limit it
// has met, but how much is used at these moments tells it. Where two limits are used up at once, both
// count: a larger one alone would not help.
func (w *watcher) event(_, _ int, part spec.Op) int32 {
	w.things()
	if part == spec.Close { // only a view that ends early has this
		entered := w.Entered == spec.MaxEntered
		w.now.Over[Pieces] = entered
		w.now.Over[List] = !entered || !w.fits(partBytes)
	}
	return 0
}

// things looks at what was left out since the last event, in the order in which the walk asks: how many
// there are, then their columns and the length of the list.
func (w *watcher) things() {
	if w.LeftOut == w.left {
		return
	}
	w.left = w.LeftOut
	if w.Later == spec.MaxLater {
		w.now.Over[Things] = true
		return
	}
	columns := w.Columns+w.View.W > spec.LaterWidth
	w.now.Over[Columns] = w.now.Over[Columns] || columns
	w.now.Over[List] = w.now.Over[List] || !columns || !w.fits(thingBytes)
}

func (w *watcher) fits(bytes int) bool { return w.Size+bytes+endBytes <= spec.ListBytes }
