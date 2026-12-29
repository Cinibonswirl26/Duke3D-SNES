// SPDX-License-Identifier: GPL-2.0-or-later

package pictures

import (
	"cmp"
	"encoding/binary"
	"fmt"
	"math/bits"
	"slices"

	"slipway/internal/art"
	"slipway/internal/palette"
	"slipway/internal/rom"
)

// Size of a texture, and the largest side of an object's picture.
const (
	Side       = 64
	bytesEach  = Side * Side
	ObjectSide = 32
	perBank    = rom.BankSize / bytesEach
	clear      = 255 // the transparent colour of the player's pictures
)

// Key names a texture: a picture with a colour swap, resized, and repeated until it fills 64x64.
type Key struct {
	Picture, Swap int
	W, H          int // powers of two up to 64
	SeeThrough    bool
}

// Place is where a texture lies: a number that counts slots of 4 KB.
type Place int

// Region is the picture of an object, on a texture that it shares with others.
type Region struct {
	Place                     Place
	Column, Row, Across, Down int
}

type regionKey struct{ Picture, Swap, W, H int }

// Store collects the textures that levels need, places them, and converts them. The levels are
// built twice: at first the store only takes note, then Arrange places everything.
type Store struct {
	Tiles   map[int]*art.Tile
	Palette *palette.Palette
	Swaps   map[int]*[256]uint8
	Ramps   *Ramps

	arranged bool
	walls    []run
	wallAt   map[Key]int
	objects  []regionKey
	objectAt map[regionKey]int
	regions  []Region
	pictures map[regionKey]int // number in the table of pictures
	table    []regionKey
	floors   map[[2]int]*[2]int // nil as long as they are only asked for
	sheets   int
}

// run is a texture, or the pictures of an animation one after the other.
type run struct {
	key    Key
	frames []int
	first  Place
	area   int64 // of the walls that show it, in square units
	as     int   // the run that is shown instead, or its own number
}

func NewStore(tiles map[int]*art.Tile, p *palette.Palette, swaps map[int]*[256]uint8) *Store {
	return &Store{Tiles: tiles, Palette: p, Swaps: swaps, wallAt: map[Key]int{}, objectAt: map[regionKey]int{},
		pictures: map[regionKey]int{}, floors: map[[2]int]*[2]int{}}
}

// Tile returns a picture, or nil if there is nothing in it.
func (s *Store) Tile(picture int) *art.Tile {
	t := s.Tiles[picture]
	if t == nil || t.Pixels == nil {
		return nil
	}
	return t
}

// Reduce is the power of two up to 64 that a side of n texels becomes.
func Reduce(n int) int {
	if n >= Side {
		return Side
	}
	p := 1 << (bits.Len(uint(n)) - 1)
	if n*n >= 2*p*p {
		p *= 2
	}
	return p
}

// Frames returns the pictures of an animation in the order in which they are shown, and for how
// long each of them, in 1/30 s. One that runs back and forth only runs forth.
func (s *Store) Frames(picture int) (frames []int, ticks int) {
	t := s.Tile(picture)
	frames = []int{picture}
	if t == nil || t.Kind == 0 || t.Frames == 0 {
		return frames, 0
	}
	for i := 1; i <= t.Frames; i++ {
		n := picture + i
		if t.Kind == 3 {
			n = picture - i
		}
		if s.Tile(n) == nil {
			break
		}
		frames = append(frames, n)
	}
	return frames, min(255, max(1, 1<<t.Speed>>2))
}

// Wall returns the place of a texture, or of the first one of its animation, and how many
// pictures that has. area is how much wall shows it.
func (s *Store) Wall(k Key, area int64) (Place, int) {
	n, ok := s.wallAt[k]
	if !ok {
		if s.arranged {
			panic("a texture was not announced")
		}
		n = len(s.walls)
		s.wallAt[k] = n
		frames, _ := s.Frames(k.Picture)
		s.walls = append(s.walls, run{key: k, frames: frames, as: n})
	}
	if !s.arranged {
		s.walls[n].area += area
		return 0, len(s.walls[n].frames)
	}
	as := &s.walls[s.walls[n].as]
	return as.first, len(as.frames)
}

// Object returns where the picture of an object lies. It is w by h texels large.
func (s *Store) Object(picture, swap, w, h int) Region {
	k := regionKey{picture, swap, w, h}
	n, ok := s.objectAt[k]
	if !ok {
		if s.arranged {
			panic("a picture was not announced")
		}
		n = len(s.objects)
		s.objectAt[k] = n
		s.objects = append(s.objects, k)
	}
	if !s.arranged {
		return Region{Across: w, Down: h}
	}
	return s.regions[n]
}

// Number returns the number of an object's picture in the table of pictures.
func (s *Store) Number(picture, swap, w, h int) int {
	k := regionKey{picture, swap, w, h}
	n, ok := s.pictures[k]
	if !ok {
		n = len(s.table)
		s.pictures[k] = n
		s.table = append(s.table, k)
	}
	s.Object(picture, swap, w, h)
	return n
}

// Arrange picks the ramps and gives everything that was asked for a place. At most limit
// textures of walls are stored; 0 stands for any number.
func (s *Store) Arrange(limit int) {
	s.Ramps = NewRamps(s.Palette, s.use())
	s.replace(limit)
	next := Place(0)
	for i := range s.walls {
		if s.walls[i].as == i {
			s.walls[i].first = next
			next += Place(len(s.walls[i].frames))
		}
	}
	// objects: rows of pictures, the tallest first, each picture in the first row that has space
	order := make([]int, len(s.objects))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(s.objects[b].H, s.objects[a].H) })
	s.regions = make([]Region, len(s.objects))
	type row struct{ sheet, x, y int }
	var rows []row
	var used []int // height of all rows of each sheet
	for _, i := range order {
		k := s.objects[i]
		at := slices.IndexFunc(rows, func(r row) bool { return r.x+k.W <= Side })
		if at < 0 {
			sheet := slices.IndexFunc(used, func(h int) bool { return h+k.H <= Side })
			if sheet < 0 {
				sheet, used = len(used), append(used, 0)
			}
			at, rows = len(rows), append(rows, row{sheet, 0, used[sheet]})
			used[sheet] += k.H
		}
		r := &rows[at]
		s.regions[i] = Region{next + Place(r.sheet), r.x, r.y, k.W, k.H}
		r.x += k.W
	}
	s.sheets = len(used)
	s.arranged = true
}

// replace finds textures that can be shown by others, until at most limit are left. Next is always
// the one where it is seen least: few walls show it, and another one looks much like it.
func (s *Store) replace(limit int) {
	stored, _ := s.Textures()
	if limit == 0 || stored <= limit {
		return
	}
	small := make([][]([3]int), len(s.walls))
	for i, w := range s.walls {
		small[i] = s.thumbnail(w.key)
	}
	differ := make([][]int64, len(s.walls))
	for i := range differ {
		differ[i] = make([]int64, len(s.walls))
		for j := range i {
			sum := int64(0)
			for k, c := range small[i] {
				sum += int64(distance(c, small[j][k]))
			}
			differ[i][j] = sum/int64(len(small[i])) + 1
			differ[j][i] = differ[i][j]
		}
	}
	// What it costs to do without a texture, and which one then shows in its place. This changes only
	// if that one goes, or if a texture gets more to show.
	cost, stead := make([]int64, len(s.walls)), make([]int, len(s.walls))
	area := make([]int64, len(s.walls)) // with that of the textures that it stands for
	for i, w := range s.walls {
		area[i] = w.area
	}
	look := func(i int) {
		w := &s.walls[i]
		cost[i] = -1
		for j, v := range s.walls {
			if j == i || v.as != j || v.key.SeeThrough != w.key.SeeThrough {
				continue
			}
			if c := area[i] * differ[i][j] / int64(len(w.frames)); cost[i] < 0 || c < cost[i] {
				cost[i], stead[i] = c, j
			}
		}
	}
	for i, w := range s.walls {
		if w.as == i {
			look(i)
		}
	}
	for stored > limit {
		from := -1
		for i, w := range s.walls {
			if w.as == i && cost[i] >= 0 && (from < 0 || cost[i] < cost[from]) {
				from = i
			}
		}
		if from < 0 {
			return
		}
		to := stead[from]
		stored -= len(s.walls[from].frames)
		for i := range s.walls { // also what it stood for
			if s.walls[i].as == from {
				s.walls[i].as = to
			}
		}
		area[to] += area[from]
		for i, w := range s.walls {
			if w.as == i && (i == to || stead[i] == from) {
				look(i)
			}
		}
	}
}

// Replaced tells how many textures are shown by others, and how many thousandths of all wall that is.
func (s *Store) Replaced() (n int, thousandths int64) {
	var shown, all int64
	for i, w := range s.walls {
		if w.as != i {
			n++
			shown += w.area
		}
		all += w.area
	}
	return n, shown * 1000 / max(all, 1)
}

// thumbnail is a texture made four times as small on each side.
func (s *Store) thumbnail(k Key) (out [][3]int) {
	const n = 16
	t := s.Tile(k.Picture)
	for x := range n {
		for y := range n {
			// a texel of the thumbnail covers 4 x 4 texels, or the whole picture if that is smaller
			w, h := max(1, k.W*n/Side), max(1, k.H*n/Side)
			c, covered, all := s.average(t, k.Swap, x%w, x%w+1, w, y%h, y%h+1, h)
			if 2*covered < all {
				c = [3]int{-20, -20, -20} // a hole
			}
			out = append(out, c)
		}
	}
	return out
}

// Textures is how many textures walls and objects take, 4 KB each.
func (s *Store) Textures() (walls, objects int) {
	for i, w := range s.walls {
		if w.as == i {
			walls += len(w.frames)
		}
	}
	return walls, s.sheets
}

// Pictures is how many different pictures objects have.
func (s *Store) Pictures() int { return len(s.objects) }

// Banks is how many banks all textures fill.
func (s *Store) Banks() int {
	w, o := s.Textures()
	return (w + o + perBank - 1) / perBank
}

// use counts how often each colour is needed.
func (s *Store) use() *[256]int {
	var out [256]int
	count := func(picture, swap int) {
		t := s.Tile(picture)
		if t == nil {
			return
		}
		for _, c := range t.Pixels {
			if c != clear {
				out[s.swapped(c, swap)] += 1 + 4096/len(t.Pixels)
			}
		}
	}
	for _, w := range s.walls {
		for _, f := range w.frames {
			count(f, w.key.Swap)
		}
	}
	for _, k := range s.objects {
		count(k.Picture, k.Swap)
	}
	for k := range s.floors {
		count(k[0], k[1])
	}
	return &out
}

func (s *Store) swapped(c uint8, swap int) uint8 {
	if t := s.Swaps[swap]; t != nil {
		return t[c]
	}
	return c
}

// average returns the mean colour of a part of a picture, and how much of it is not transparent.
// The part goes from x0/xs to x1/xs of its width, and from y0/ys to y1/ys of its height.
func (s *Store) average(t *art.Tile, swap, x0, x1, xs, y0, y1, ys int) (c [3]int, covered, all int) {
	var sum [3]int
	for x := x0 * t.W / xs; x < t.W && x*xs < x1*t.W; x++ {
		wide := min((x+1)*xs, x1*t.W) - max(x*xs, x0*t.W)
		for y := y0 * t.H / ys; y < t.H && y*ys < y1*t.H; y++ {
			area := wide * (min((y+1)*ys, y1*t.H) - max(y*ys, y0*t.H))
			all += area
			p := t.At(x, y)
			if p == clear {
				continue
			}
			covered += area
			for i, v := range s.Palette.Colours[s.swapped(p, swap)] {
				sum[i] += int(v) * area
			}
		}
	}
	if covered > 0 {
		for i := range sum {
			c[i] = (sum[i] + covered/2) / covered
		}
	}
	return c, covered, all
}

// Floor returns the ramp of a picture's mean colour, and how many steps it is below the full one.
func (s *Store) Floor(picture, swap int) (ramp, dark int) {
	k := [2]int{picture, swap}
	if !s.arranged {
		s.floors[k] = nil
		return 0, 0
	}
	v := s.floors[k]
	if v == nil {
		v = &[2]int{}
		if t := s.Tile(picture); t != nil {
			c, _, _ := s.average(t, swap, 0, 1, 1, 0, 1, 1)
			r, b := s.Ramps.Nearest(c, false)
			v = &[2]int{r, steps - 1 - b}
		}
		s.floors[k] = v
	}
	return v[0], v[1]
}

// draw puts a picture of w by h texels on a texture.
func (s *Store) draw(texture []byte, picture, swap, x, y, w, h int, seeThrough bool) {
	t := s.Tile(picture)
	if t == nil {
		return
	}
	for i := range w {
		for j := range h {
			c, covered, all := s.average(t, swap, i, i+1, w, j, j+1, h)
			var texel int
			if !seeThrough || 2*covered >= all {
				ramp, bright := s.Ramps.Nearest(c, seeThrough)
				texel = ramp<<4 | 8 + bright
				if seeThrough {
					texel++
				}
			}
			texture[(x+i)*Side+y+j] = byte(texel)
		}
	}
}

// Data converts everything and returns it as whole banks.
func (s *Store) Data() []byte {
	out := make([]byte, s.Banks()*rom.BankSize)
	for n, w := range s.walls {
		if w.as != n {
			continue
		}
		for i, f := range w.frames {
			one := out[(int(w.first)+i)*bytesEach:][:bytesEach]
			s.draw(one, f, w.key.Swap, 0, 0, w.key.W, w.key.H, w.key.SeeThrough)
			for x := range Side {
				for y := range Side {
					one[x*Side+y] = one[x%w.key.W*Side+y%w.key.H]
				}
			}
		}
	}
	for i, k := range s.objects {
		r := s.regions[i]
		s.draw(out[int(r.Place)*bytesEach:][:bytesEach], k.Picture, k.Swap, r.Column, r.Row, k.W, k.H, true)
	}
	return out
}

// Table is the table of pictures. first is the bank where the textures begin.
func (s *Store) Table(first int) (out []byte) {
	for _, k := range s.table {
		r := s.regions[s.objectAt[k]]
		bank, slot := At(r.Place, first)
		out = binary.LittleEndian.AppendUint16(out, uint16(slot<<12|r.Row))
		out = append(out, byte(bank), byte(r.Column), byte(r.Across), byte(r.Down), 0, 0)
	}
	return out
}

// At returns the bank and the slot, 8 to 15, of a texture.
func At(p Place, first int) (bank, slot int) {
	return first + int(p)/perBank, 8 + int(p)%perBank
}

// Check tells whether the textures fit into banks first to last.
func (s *Store) Check(first, last int) error {
	if n := first + s.Banks() - 1; n > last {
		return fmt.Errorf("the textures need %d KB, but only %d KB are free", 32*s.Banks(), 32*(last-first+1))
	}
	return nil
}
