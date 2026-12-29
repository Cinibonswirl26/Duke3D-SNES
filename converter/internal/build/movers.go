// SPDX-License-Identifier: GPL-2.0-or-later

package build

import (
	"slices"

	"slipway/internal/mapv7"
)

// What the numbers on rooms and effect objects do is described at
// https://wiki.eduke32.com/wiki/Sector_Tag_Reference_Guide,
// https://wiki.eduke32.com/wiki/Sector_Effector_Reference_Guide and
// https://infosuite.duke4.net/index.php?page=references_tags.

// Pictures of objects that only the game sees.
const (
	effectObject = 1
	locator      = 6
	speedObject  = 10 // the last one of them
)

// Low tags of rooms whose walls move.
const (
	slidingHalves     = 9
	swingingDoor      = 23
	slidingDoor       = 25
	slidingHalvesToo  = 26
	stretchingRoom    = 27
	turningPlatform   = 30
	straightTrain     = 31
	aboveWater        = 1
	firstSpecialSound = 10000
)

// The guide says that an effect without a speed object works as if it had one with this number.
const usualSpeed = 256

// Low tags of effect objects.
const (
	effectTurn     = 0
	effectPivot    = 1
	effectHinge    = 11
	effectBlast    = 13
	effectSlide    = 15
	effectStretch  = 20
	effectStraight = 30
)

// A mover is something that moves walls sideways.
type mover struct {
	room  int
	with  int // the first room that moves together with this one, usually itself
	tag   string
	walls []int // whose first corner moves
	at    path
	turns bool  // it goes round a pivot, not straight ahead
	begin int64 // the way starts and ends a little late and early, in 1/fine of its length, where walls
	end   int64 // would lie on each other otherwise
}

const fine = 256

// moment returns where a corner that starts at x, y is after k of n steps of the way.
func (v *mover) moment(k, n int, x, y int64) (int64, int64) {
	return v.at(share{v.begin*int64(n) + (fine-v.begin-v.end)*int64(k), fine * int64(n)}, x, y)
}

// path says where a corner that starts at x, y is after a part of the way.
type path func(part share, x, y int64) (int64, int64)

func shift(dx, dy int64) path {
	return func(p share, x, y int64) (int64, int64) {
		return x + divide(dx*p.part, p.all), y + divide(dy*p.part, p.all)
	}
}

func rotation(px, py int64, by int) path {
	return func(p share, x, y int64) (int64, int64) {
		a := int(divide(int64(by)*p.part, p.all))
		c, s := cosine(a), sine(a)
		x, y = x-px, y-py
		return px + divide(x*c-y*s, one), py + divide(x*s+y*c, one)
	}
}

// movers finds everything that moves walls, and counts the rooms that turn for ever: no fixed set of
// convex pieces survives a whole turn.
func movers(m *mapv7.Map) (out []mover, endless int) {
	effects := map[int][]*mapv7.Sprite{}
	pivots := map[int16]*mapv7.Sprite{}
	speeds := map[int]int64{}
	for i := range m.Sprites {
		p := &m.Sprites[i]
		switch {
		case p.Pic == effectObject:
			effects[int(p.Sector)] = append(effects[int(p.Sector)], p)
			if p.LoTag == effectPivot {
				pivots[p.HiTag] = p
			}
		case p.Pic == speedObject:
			speeds[int(p.Sector)] = int64(p.LoTag)
		}
	}
	speed := func(room int) int64 {
		if v, ok := speeds[room]; ok {
			return v
		}
		return usualSpeed
	}
	effect := func(room int, tag int16) *mapv7.Sprite {
		for _, p := range effects[room] {
			if p.LoTag == tag {
				return p
			}
		}
		return nil
	}
	doors := map[int16]int{}
	for i := range m.Sectors {
		s := &m.Sectors[i]
		all := make([]int, s.Walls)
		for k := range all {
			all[k] = int(s.FirstWall) + k
		}
		add := func(tag string, turns bool, walls []int, at path) bool {
			moves := slices.ContainsFunc(walls, func(n int) bool {
				w := &m.Walls[n]
				x, y := at(share{1, 1}, int64(w.X), int64(w.Y))
				return x != int64(w.X) || y != int64(w.Y)
			})
			if moves {
				out = append(out, mover{room: i, with: i, tag: tag, walls: walls, at: at, turns: turns})
			}
			return moves
		}
		quarter := func(clockwise bool) int { // on a map with y downwards, angles grow clockwise
			if clockwise {
				return turn / 4
			}
			return -turn / 4
		}
		switch tag := s.LoTag & 0x7FFF; tag {
		case slidingHalves, slidingHalvesToo:
			out = append(out, halves(m, i)...)
		case swingingDoor:
			if p := effect(i, effectHinge); p != nil {
				add("swinging door", true, all, rotation(int64(p.X), int64(p.Y), quarter(p.Angle&(turn-1) < turn/2)))
			}
		case slidingDoor:
			if p := effect(i, effectSlide); p != nil {
				// 512 is one of the largest squares of the grid, which are 1,024 wide
				far := 2 * speed(i)
				a := int(p.Angle)
				if !add("sliding door", false, all, shift(-divide(far*cosine(a), one), -divide(far*sine(a), one))) {
					break
				}
				// doors with the same number open together. Two halves share the line where they meet;
				// as in the game, it goes with the one that moves last.
				if first, ok := doors[p.HiTag]; ok && p.HiTag != 0 {
					out[len(out)-1].with = first
				} else {
					doors[p.HiTag] = i
				}
			}
		case stretchingRoom:
			if p := effect(i, effectStretch); p != nil {
				a := int(p.Angle)
				add("stretching room", false, nearest(m, all, p), shift(divide(speed(i)*cosine(a), one), divide(speed(i)*sine(a), one)))
			}
		case straightTrain:
			if p := effect(i, effectStraight); p != nil {
				if to := farthest(m, p); to != nil {
					add("train", false, all, shift(int64(to.X-p.X), int64(to.Y-p.Y)))
				}
			}
		default:
			p := effect(i, effectTurn)
			if p == nil || pivots[p.HiTag] == nil {
				break
			}
			if tag != turningPlatform {
				endless++
				break
			}
			at := pivots[p.HiTag]
			add("turning platform", true, all, rotation(int64(at.X), int64(at.Y), quarter(p.Pal != 0)))
		}
	}
	return out, endless
}

// nearest returns the two walls that begin closest to an object.
func nearest(m *mapv7.Map, walls []int, p *mapv7.Sprite) []int {
	var out []int
	for range 2 {
		best, size := -1, int64(0)
		for _, i := range walls {
			dx, dy := int64(m.Walls[i].X-p.X), int64(m.Walls[i].Y-p.Y)
			if d := dx*dx + dy*dy; (best < 0 || d < size) && (len(out) == 0 || out[0] != i) {
				best, size = i, d
			}
		}
		if best >= 0 {
			out = append(out, best)
		}
	}
	return out
}

// farthest returns the end of a train's way that it does not stand at.
func farthest(m *mapv7.Map, p *mapv7.Sprite) (out *mapv7.Sprite) {
	size := int64(-1)
	for i := range m.Sprites {
		q := &m.Sprites[i]
		if q.Pic != locator || q.HiTag != p.HiTag && q.HiTag != 0 {
			continue
		}
		dx, dy := int64(q.X-p.X), int64(q.Y-p.Y)
		if d := dx*dx + dy*dy; d > size {
			out, size = q, d
		}
	}
	return out
}

// halves finds the two halves of a door that part in the middle. Each half ends in a point that
// stands in the middle of the room; it and its two neighbours move back to the frame.
func halves(m *mapv7.Map, room int) (out []mover) {
	s := &m.Sectors[room]
	first, n := int(s.FirstWall), int(s.Walls)
	var x, y int64
	for _, w := range m.Walls[first : first+n] {
		x, y = x+int64(w.X), y+int64(w.Y)
	}
	x, y = x/int64(n), y/int64(n)
	before := func(i int) int {
		for k := range n {
			if int(m.Walls[first+k].Next) == i {
				return first + k
			}
		}
		return i
	}
	for i := first; i < first+n; i++ {
		w := &m.Walls[i]
		if int64(w.X) != x && int64(w.Y) != y {
			continue
		}
		last, next := before(i), int(w.Next)
		beyond := &m.Walls[m.Walls[next].Next]
		dx, dy := int64(beyond.X-m.Walls[next].X), int64(beyond.Y-m.Walls[next].Y)
		// it moves along one axis only: the one on which the three corners are not in line
		if (int64(m.Walls[last].X)+int64(m.Walls[next].X))/2 == int64(w.X) {
			dx = 0
		} else {
			dy = 0
		}
		if dx != 0 || dy != 0 {
			out = append(out, mover{room: room, with: room, tag: "parting door", walls: []int{last, i, next}, at: shift(dx, dy)})
		}
	}
	return out
}
