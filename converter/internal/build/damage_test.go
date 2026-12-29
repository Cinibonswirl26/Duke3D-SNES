// SPDX-License-Identifier: GPL-2.0-or-later

package build

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"maps"
	"math"
	"math/rand/v2"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"slipway/internal/damage"
	"slipway/internal/grp"
	"slipway/internal/made"
	"slipway/internal/mapv7"
	"slipway/internal/rom"
)

// Whatever is in the files, Convert returns levels that keep to the format, or an error, soon and
// without using all memory.

const (
	patience = 20 * time.Second // far more than any input needs, also on a busy computer
	memory   = 512 << 20
	each     = 50 // of so many inputs for a reader, the converter gets one, because it takes much longer
)

// an input is a game with one level, and what was done to it.
type input struct {
	*rand.Rand
	m     *mapv7.Map
	files []grp.File
	level []byte // the level file, if it was damaged itself
	stay  bool   // where the level starts is a part of the damage
	done  []string
}

func (in *input) say(format string, values ...any) {
	in.done = append(in.done, fmt.Sprintf(format, values...))
}

func (in *input) levelBytes() []byte {
	if in.level != nil {
		return in.level
	}
	return in.m.Write()
}

func (in *input) bytes() []byte {
	return grp.Write(append(slices.Clone(in.files), grp.File{Name: "E1L1.MAP", Data: in.levelBytes()}))
}

// part takes some rooms out of a level, from one room on through the walls between them.
func part(m *mapv7.Map, from, most int) *mapv7.Map {
	number := map[int]int{from: 0}
	rooms := []int{from}
	wall := map[int]int{} // new numbers
	for i := 0; i < len(rooms); i++ {
		s := m.Sectors[rooms[i]]
		for w := int(s.FirstWall); w < int(s.FirstWall+s.Walls); w++ {
			wall[w] = len(wall)
			o := int(m.Walls[w].OtherSector)
			if _, known := number[o]; o >= 0 && !known && len(rooms) < most {
				number[o] = len(rooms)
				rooms = append(rooms, o)
			}
		}
	}
	out := &mapv7.Map{Header: m.Header}
	for _, r := range rooms {
		s := m.Sectors[r]
		walls := m.Walls[s.FirstWall:][:s.Walls]
		s.FirstWall = int16(len(out.Walls))
		out.Sectors = append(out.Sectors, s)
		for _, w := range walls {
			w.Next = int16(wall[int(w.Next)])
			if o, ok := number[int(w.OtherSector)]; ok {
				w.OtherWall, w.OtherSector = int16(wall[int(w.OtherWall)]), int16(o)
			} else {
				w.OtherWall, w.OtherSector = -1, -1
			}
			out.Walls = append(out.Walls, w)
		}
	}
	for _, p := range m.Sprites {
		if r, ok := number[int(p.Sector)]; ok {
			p.Sector = int16(r)
			out.Sprites = append(out.Sprites, p)
		}
	}
	out.Sector = 0
	return out
}

var hugeOnes = []int32{0, 1, -1, 1024, 32767, -32768, 65535, 131071, -131072, 1 << 24, 1 << 30, -1 << 30, math.MaxInt32, math.MinInt32}

// huge returns a number that is hard to deal with.
func (in *input) huge() int32 { return hugeOnes[in.IntN(len(hugeOnes))] }

func (in *input) word() int16 {
	if in.IntN(2) == 0 {
		return int16(in.huge())
	}
	return int16(in.Uint32())
}

func (in *input) byte() uint8 {
	if in.IntN(2) == 0 {
		return []uint8{0, 1, 127, 128, 255}[in.IntN(5)]
	}
	return uint8(in.Uint32())
}

func (in *input) picture() int16 {
	if in.IntN(8) == 0 {
		return in.word()
	}
	all := []int16{0, 1, 6, 10, made.Bricks, made.Grating, made.Tall, made.Odd, made.Animated, made.Swinging, made.Crate, made.Poster,
		made.Tiny, made.Glass, made.Field, made.UnseenField, 510, 31, 35, made.Patterns + int16(in.IntN(made.PatternCount))}
	return all[in.IntN(len(all))]
}

func (in *input) room() (int, *mapv7.Sector) {
	i := in.IntN(len(in.m.Sectors))
	return i, &in.m.Sectors[i]
}

// wall returns a wall and those of its room.
func (in *input) wall() (int, *mapv7.Wall, []mapv7.Wall) {
	_, s := in.room()
	k := in.IntN(int(s.Walls))
	walls := in.m.Walls[s.FirstWall:][:s.Walls]
	return int(s.FirstWall) + k, &walls[k], walls
}

// object returns one of the objects, or a new one.
func (in *input) object() *mapv7.Sprite {
	if len(in.m.Sprites) == 0 || in.IntN(3) == 0 {
		r, _ := in.room()
		_, w, _ := in.wall()
		in.m.Sprites = append(in.m.Sprites, mapv7.Sprite{X: w.X, Y: w.Y, Pic: made.Crate, RepeatX: 64, RepeatY: 64, Sector: int16(r)})
	}
	return &in.m.Sprites[in.IntN(len(in.m.Sprites))]
}

// spoils change a level to one that a file can hold, but that nobody would make.
var spoils = []func(in *input){
	func(in *input) {
		i, s := in.room()
		s.CeilingZ, s.FloorZ = s.FloorZ, s.CeilingZ
		in.say("room %d upside down", i)
	},
	func(in *input) {
		i, s := in.room()
		if in.IntN(2) == 0 {
			s.CeilingZ = in.huge()
		} else {
			s.FloorZ = in.huge()
		}
		in.say("room %d: heights %d, %d", i, s.CeilingZ, s.FloorZ)
	},
	func(in *input) {
		i, s := in.room()
		s.CeilingStat, s.FloorStat = s.CeilingStat|mapv7.Sloped, s.FloorStat|mapv7.Sloped
		s.CeilingSlope, s.FloorSlope = in.word(), in.word()
		in.say("room %d: slopes %d, %d", i, s.CeilingSlope, s.FloorSlope)
	},
	func(in *input) {
		i, s := in.room()
		tags := []int16{0, 1, 2, 3, 9, 15, 16, 17, 18, 19, 20, 21, 22, 23, 25, 26, 27, 28, 29, 30, 31, -1, -32768, 32767, 10001}
		s.LoTag, s.HiTag = tags[in.IntN(len(tags))], int16(in.IntN(4))
		in.say("room %d: tags %d, %d", i, s.LoTag, s.HiTag)
	},
	func(in *input) {
		i, s := in.room()
		s.CeilingStat, s.FloorStat = uint16(in.Uint32()), uint16(in.Uint32())
		s.CeilingPic, s.FloorPic, s.CeilingPal, s.FloorPal = in.picture(), in.picture(), in.byte(), in.byte()
		s.CeilingShade, s.FloorShade = int8(in.byte()), int8(in.byte())
		in.say("room %d looks like %+v", i, *s)
	},
	func(in *input) {
		i, w, _ := in.wall()
		w.RepeatX, w.RepeatY, w.PanX, w.PanY = in.byte(), in.byte(), in.byte(), in.byte()
		in.say("wall %d: repeats %d, %d, shifts %d, %d", i, w.RepeatX, w.RepeatY, w.PanX, w.PanY)
	},
	func(in *input) {
		i, w, _ := in.wall()
		w.Stat, w.Pic, w.OverPic, w.Shade, w.Pal = uint16(in.Uint32()), in.picture(), in.picture(), int8(in.byte()), in.byte()
		in.say("wall %d: bits %X, pictures %d, %d, swap %d", i, w.Stat, w.Pic, w.OverPic, w.Pal)
	},
	func(in *input) {
		i, w, walls := in.wall()
		k := in.IntN(len(walls))
		w.X, w.Y, walls[k].X, walls[k].Y = walls[k].X, walls[k].Y, w.X, w.Y
		in.say("wall %d begins where its room's wall %d did, and the other way round", i, k)
	},
	func(in *input) {
		i, w, walls := in.wall()
		k := in.IntN(len(walls))
		w.X, w.Y = walls[k].X, walls[k].Y
		in.say("wall %d begins where its room's wall %d does", i, k)
	},
	func(in *input) {
		i, w, _ := in.wall()
		d := []int32{1, -1, 2, 16, -64, 512, -1024, in.huge()}[in.IntN(8)]
		if in.IntN(2) == 0 {
			w.X += d
		} else {
			w.Y += d
		}
		in.say("wall %d begins at %d, %d", i, w.X, w.Y)
	},
	func(in *input) {
		i, w, walls := in.wall()
		for k := range walls {
			walls[k].Y = w.Y
		}
		in.say("the room of wall %d is a line", i)
	},
	func(in *input) {
		i, w, _ := in.wall()
		k, o, _ := in.wall()
		owner := func(n int) int16 {
			return int16(slices.IndexFunc(in.m.Sectors, func(s mapv7.Sector) bool { return n >= int(s.FirstWall) && n < int(s.FirstWall+s.Walls) }))
		}
		w.OtherWall, w.OtherSector = int16(k), owner(k)
		if in.IntN(2) == 0 {
			o.OtherWall, o.OtherSector = int16(i), owner(i)
		}
		in.say("wall %d leads to wall %d", i, k)
	},
	func(in *input) {
		i, w, _ := in.wall()
		w.OtherWall, w.OtherSector = -1, -1
		in.say("wall %d leads nowhere", i)
	},
	func(in *input) {
		i, w, walls := in.wall()
		first := i - slices.IndexFunc(walls, func(v mapv7.Wall) bool { return v == *w })
		w.Next = int16(first + in.IntN(len(walls)))
		if int(w.Next) >= len(in.m.Walls) {
			w.Next = int16(i)
		}
		in.say("wall %d goes on at %d", i, w.Next)
	},
	func(in *input) {
		p := in.object()
		p.Pic, p.LoTag, p.HiTag, p.Angle, p.Pal = effectObject, int16(in.IntN(40)), int16(in.IntN(4)), in.word(), in.byte()
		if in.IntN(2) == 0 { // those that matter most here
			p.LoTag = []int16{effectTurn, effectPivot, effectHinge, effectBlast, effectSlide, effectStretch, effectStraight}[in.IntN(7)]
		}
		in.say("an effect %+v", *p)
	},
	func(in *input) {
		p := in.object()
		p.Pic, p.LoTag, p.HiTag = []int16{speedObject, locator}[in.IntN(2)], in.word(), int16(in.IntN(4))
		in.say("a number %+v", *p)
	},
	func(in *input) {
		p := in.object()
		p.Pic, p.Stat, p.Pal, p.Shade, p.Angle = in.picture(), uint16(in.Uint32()), in.byte(), int8(in.byte()), in.word()
		p.RepeatX, p.RepeatY, p.OffsetX, p.OffsetY = in.byte(), in.byte(), int8(in.byte()), int8(in.byte())
		in.say("an object %+v", *p)
	},
	func(in *input) {
		p := in.object()
		*[]*int32{&p.X, &p.Y, &p.Z}[in.IntN(3)] = in.huge()
		r, _ := in.room()
		p.Sector = int16(r)
		in.say("an object at %d, %d, %d in room %d", p.X, p.Y, p.Z, r)
	},
	func(in *input) { // from one place, each a bit larger than the one before
		p := *in.object()
		n := 1 + in.IntN(300)
		if in.IntN(20) == 0 {
			n = 1900 + in.IntN(400)
		}
		for i := range n {
			p.RepeatX, p.RepeatY = uint8(255-i%64), uint8(255-i%7)
			in.m.Sprites = append(in.m.Sprites, p)
		}
		in.say("%d objects like %+v", n, p)
	},
	func(in *input) {
		in.m.X, in.m.Y, in.m.Z, in.m.Angle, in.stay = in.huge(), in.huge(), in.huge(), in.word(), true
		in.say("the start is at %+v", in.m.Header)
	},
	func(in *input) {
		in.m.Z, in.m.Angle = in.huge(), in.word()
		in.say("the start is at height %d", in.m.Z)
	},
	func(in *input) {
		f := []float64{1. / 512, 1. / 16, 0.5, 3, 16, 4096}[in.IntN(6)]
		for i := range in.m.Walls {
			w := &in.m.Walls[i]
			w.X, w.Y = int32(max(min(float64(w.X)*f, math.MaxInt32), math.MinInt32)), int32(max(min(float64(w.Y)*f, math.MaxInt32), math.MinInt32))
		}
		in.m.X, in.m.Y = int32(float64(in.m.X)*f), int32(float64(in.m.Y)*f)
		in.say("the level is %f times as large", f)
	},
}

// file returns one of the files, to be changed.
func (in *input) file(name string) *grp.File {
	in.files = slices.Clone(in.files)
	i := slices.IndexFunc(in.files, func(f grp.File) bool { return f.Name == name })
	in.files[i].Data = bytes.Clone(in.files[i].Data)
	return &in.files[i]
}

// spoilBytes changes some bytes of a file, most of them near its beginning.
func (in *input) spoilBytes(what string, b []byte, beginning int) []byte {
	for range 1 + in.IntN(3) {
		at := in.IntN(len(b))
		if in.IntN(3) > 0 {
			at = in.IntN(min(len(b), beginning))
		}
		switch in.IntN(8) {
		case 0:
			b = b[:max(at, 1)]
			in.say("%s ends after %d bytes", what, at)
		case 1, 2, 3:
			b[at] = in.byte()
			in.say("byte %d of %s is %d", at, what, b[at])
		default:
			b[at] ^= 1 << in.IntN(8)
			in.say("byte %d of %s is %d", at, what, b[at])
		}
	}
	return b
}

// spoilPictures changes files that all levels use. What comes out can still be read, mostly.
func (in *input) spoilPictures() {
	le := binary.LittleEndian
	switch in.IntN(6) {
	case 0:
		f := in.file("PALETTE.DAT")
		f.Data = in.spoilBytes(f.Name, f.Data, 770)
	case 1:
		f := in.file("LOOKUP.DAT")
		f.Data = in.spoilBytes(f.Name, f.Data, len(f.Data))
	case 2:
		f := in.file("PALETTE.DAT")
		c := in.byte() & 63
		for i := range 768 {
			f.Data[i] = c
		}
		in.say("all colours are grey %d", c)
	case 3:
		f := in.file("TILES000.ART")
		f.Data = in.spoilBytes(f.Name, f.Data, 16+8*256)
	default: // other shapes and animations; the texels stay where they are
		f := in.file("TILES000.ART")
		for i := range 256 {
			w, h := le.Uint16(f.Data[16+2*i:]), le.Uint16(f.Data[16+512+2*i:])
			switch in.IntN(4) {
			case 0:
				w, h = 1, w*h
			case 1:
				w, h = w*h, 1
			case 2:
				w, h = h, w
			}
			le.PutUint16(f.Data[16+2*i:], w)
			le.PutUint16(f.Data[16+512+2*i:], h)
			if in.IntN(2) == 0 {
				le.PutUint32(f.Data[16+1024+4*i:], in.Uint32())
			}
		}
		in.say("pictures of other shapes")
	}
}

// source holds what the inputs are made from.
type source struct {
	files  []grp.File
	levels []*mapv7.Map
}

func sources(t *testing.T) *source {
	archive, err := grp.Read(made.GRP())
	if err != nil {
		t.Fatal(err)
	}
	return &source{files: archive.Files, levels: []*mapv7.Map{made.Small(), made.Doors(), made.Doors(), made.Looks(), made.Shapes()}}
}

// input makes a damaged input. The same number gives the same one.
func (s *source) input(number int) *input {
	in := &input{Rand: rand.New(rand.NewPCG(3, uint64(number))), files: s.files}
	m := s.levels[in.IntN(len(s.levels))]
	from := in.IntN(len(m.Sectors))
	in.m = part(m, from, 1+in.IntN(10))
	in.say("rooms from %d on", from)
	for range in.IntN(6) {
		spoils[in.IntN(len(spoils))](in)
	}
	switch in.IntN(8) {
	case 0:
		in.level = in.m.Write()
		in.level = in.spoilBytes("the level", in.level, len(in.level))
	case 1:
		in.spoilPictures()
	}
	return in
}

// try converts an input and checks what comes out: levels, or why they were refused. err tells
// what is wrong with the converter. again also converts all pictures, and everything a second time.
func (in *input) try(again bool) (e *Episode, refused, err error) {
	defer func() {
		if v := recover(); v != nil {
			stack := make([]byte, 4096)
			err = fmt.Errorf("it crashed: %v\n%s", v, stack[:runtime.Stack(stack, false)])
		}
	}()
	// Convert cuts rooms in goroutines of its own, and a crash there has lost its place when it gets
	// here. So do that first; it also tells where the level can start.
	if m, err := mapv7.Read(in.levelBytes()); err == nil {
		if s := split(m); in.level == nil && !in.stay {
			in.begin(s)
		}
	}
	data, names := in.bytes(), FirstEpisode[:1]
	if e, refused = Convert(data, names); refused != nil {
		if e != nil {
			return nil, nil, fmt.Errorf("there are levels and an error")
		}
		return nil, refused, nil
	}
	return e, nil, in.check(e, data, names, again)
}

// begin puts the start into a room where that is possible, best of all a level one. Otherwise most
// levels would be refused because of it. The converter itself finds a height for the eye.
func (in *input) begin(s *shape) {
	for _, slopes := range []bool{false, true} {
		for r, rings := range s.rings {
			room := &in.m.Sectors[r]
			if len(rings) == 0 || room.FloorZ/256-room.CeilingZ/256 < 2 || !slopes && (room.CeilingStat|room.FloorStat)&mapv7.Sloped != 0 {
				continue
			}
			var x, y int64
			for _, e := range rings[0] {
				x, y = x+e.From[0].X, y+e.From[0].Y
			}
			n := int64(len(rings[0]))
			in.m.X, in.m.Y, in.m.Header.Sector = int32(s.frame.x+2*x/n), int32(s.frame.y-2*y/n), int16(r)
			return
		}
	}
}

func (in *input) check(e *Episode, data []byte, names []string, again bool) error {
	image := rom.New(0, 64)
	for _, l := range e.Levels {
		if err := l.Check(); err != nil {
			return err
		}
		l.Write(image) // it need not fit, but must not crash
	}
	if walls, _ := e.Store.Textures(); walls > WallTextures {
		return fmt.Errorf("%d textures of walls are stored", walls)
	}
	if !again {
		return nil
	}
	textures, table := e.Store.Data(), e.Store.Table(FirstTexture)
	second, err := Convert(data, names)
	if err != nil {
		return fmt.Errorf("the second time, it is refused: %w", err)
	}
	other := rom.New(0, 64)
	for _, l := range second.Levels {
		l.Write(other)
	}
	if !bytes.Equal(image.Data, other.Data) || !bytes.Equal(textures, second.Store.Data()) || !bytes.Equal(table, second.Store.Table(FirstTexture)) {
		return fmt.Errorf("the second time, other bytes come out")
	}
	return nil
}

// watch looks every 10 ms how much memory is in use. What it returns ends that and tells how much
// more than now it was at most.
func watch() (peak func() uint64) {
	used := func() uint64 {
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		return m.HeapInuse
	}
	runtime.GC()
	before, most := used(), uint64(0)
	stop, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		for {
			most = max(most, used())
			select {
			case <-stop:
				return
			case <-time.After(10 * time.Millisecond):
			}
		}
	}()
	return func() uint64 {
		close(stop)
		<-stopped
		return max(most, before) - before
	}
}

func TestDamaged(t *testing.T) {
	peak := watch()
	s, n := sources(t), max(1, damage.Count()/each)
	var next, good, refused, slowest atomic.Int64
	var wait sync.WaitGroup
	var lock sync.Mutex
	reasons, digits := map[string]int{}, regexp.MustCompile(`-?\d+`)
	for range max(1, runtime.GOMAXPROCS(0)-1) {
		wait.Add(1)
		go func() {
			defer wait.Done()
			for i := next.Add(1) - 1; i < int64(n) && !t.Failed(); i = next.Add(1) - 1 {
				in := s.input(int(i))
				done := make(chan error, 1)
				begin := time.Now()
				go func() {
					_, why, err := in.try(i%16 == 0)
					if why != nil {
						refused.Add(1)
						text := digits.ReplaceAllString(why.Error(), "N")
						lock.Lock()
						reasons[text]++
						lock.Unlock()
					} else if err == nil {
						good.Add(1)
					}
					done <- err
				}()
				select {
				case err := <-done:
					if err != nil {
						t.Errorf("input %d: %v\n%s", i, err, strings.Join(in.done, "\n"))
					}
				case <-time.After(patience):
					t.Errorf("input %d takes longer than %v\n%s", i, patience, strings.Join(in.done, "\n"))
				}
				for d := int64(time.Since(begin)); ; {
					if old := slowest.Load(); d <= old || slowest.CompareAndSwap(old, d) {
						break
					}
				}
			}
		}()
	}
	wait.Wait()
	used := peak()
	t.Logf("%d inputs became levels, %d were refused; the slowest one took %v; %d MB of memory", good.Load(), refused.Load(), time.Duration(slowest.Load()), used>>20)
	for _, why := range slices.Sorted(maps.Keys(reasons)) {
		t.Logf("%6d x %s", reasons[why], why)
	}
	if used > memory {
		t.Errorf("%d MB of memory were needed", used>>20)
	}
	if n >= 100 && (good.Load() < int64(n/4) || refused.Load() < int64(n/20)) {
		t.Error("too few of the inputs reach the later steps, or too few are bad")
	}
}

// Doors work, too, if one of their corners lies one step beside that of the wall next to it. In the
// frame, both are often the same place.
func TestOneStepBeside(t *testing.T) {
	s := sources(t)
	for r, room := range made.Doors().Sectors {
		if room.LoTag == 0 {
			continue
		}
		for i := range room.Walls {
			m := made.Doors()
			m.Walls[room.FirstWall+i].X--
			in := &input{m: part(m, r, 3), files: s.files}
			if _, refused, err := in.try(false); refused != nil || err != nil {
				t.Errorf("room %d, wall %d: %v, %v", r, i, refused, err)
			}
		}
	}
}

// A level can start anywhere in a room, also where that is hardly wider than a unit.
func TestStartInThinRoom(t *testing.T) {
	s, r := sources(t), rand.New(rand.NewPCG(1, 1))
	for n := 0; n < 150; {
		var c [3]made.Point
		for i := range c {
			c[i] = made.Point{X: r.Int32N(40), Y: r.Int32N(40)}
		}
		if (c[1].X-c[0].X)*(c[2].Y-c[0].Y)-(c[1].Y-c[0].Y)*(c[2].X-c[0].X) < 8 { // too small, or the wrong way round
			continue
		}
		n++
		m := &made.Maker{}
		m.Room(-16384, 0, c[:]...)
		m.Start = mapv7.Header{X: c[0].X, Y: c[0].Y, Z: -4096}
		in := &input{m: m.Map(), files: s.files, stay: true}
		if _, refused, err := in.try(false); err != nil || refused != nil && strings.Contains(refused.Error(), "the start is not in its piece") {
			t.Errorf("%v: %v, %v", c, refused, err)
		} else if refused != nil {
			t.Logf("%v: %v", c, refused)
		}
	}
}

// round is an outline with n corners. Every other one can be nearer to the middle.
func round(x, y, r int32, n int, inner float64) (out []made.Point) {
	for i := range n {
		a, far := float64(i)*2*math.Pi/float64(n), float64(r)
		if i%2 == 1 {
			far *= inner
		}
		out = append(out, made.Point{X: x + int32(far*math.Cos(a)), Y: y + int32(far*math.Sin(a))})
	}
	return out
}

// textures makes rooms with 16 walls, each of which shows another texture.
func textures(m *made.Maker, n int) {
	k := 0
	for i := int32(0); k < n; i++ {
		m.Room(-16384, 0, round(i%16*4096, i/16*4096, 2000, 16, 1)...).Each(func(w *mapv7.Wall) {
			w.Pic, w.Pal, w.RepeatY = made.Patterns+int16(k%300), uint8(k/300%2*2), []uint8{8, 24, 48, 96, 192, 255, 7}[k/600]
			k++
		})
	}
}

// Levels that a file can hold, each with as much as possible of one thing.
var crowded = []struct {
	name string
	make func(m *made.Maker)
}{
	{"a round room with 800 walls", func(m *made.Maker) {
		m.Room(-16384, 0, round(0, 0, 60000, 800, 1)...)
	}},
	{"a room like a star with 500 walls", func(m *made.Maker) {
		m.Room(-16384, 0, round(0, 0, 60000, 500, 0.9)...)
	}},
	{"a door in a round room with 300 walls", func(m *made.Maker) {
		r := m.Room(-16384, 0, round(0, 0, 60000, 300, 1)...)
		r.Hole(made.Reversed(made.Rectangle(4096, 4096, 8192, 4352))...)
		door := m.Room(0, 0, made.Rectangle(4096, 4096, 8192, 4352)...)
		door.LoTag = swingingDoor
		m.Effect(door, 4096, 4096, 0, effectHinge, 0)
	}},
	{"1,800 walls on one line", func(m *made.Maker) {
		m.Room(-16384, 0, made.Rectangle(-1000, 0, 1000, 1000)...)
		rnd := rand.New(rand.NewPCG(1, 1))
		line := []made.Point{{X: 0, Y: -1000}, {X: 60000, Y: -1000}}
		for range 1800 {
			line = append(line, made.Point{X: rnd.Int32N(60000), Y: -5000})
		}
		m.Room(-16384, 0, line...)
	}},
	{"150 doors that cannot move", func(m *made.Maker) {
		for i := range int32(150) {
			x, y := i%16*4096-32768, i/16*4096-32768
			hall := m.Room(-16384, 0, made.Rectangle(x, y, x+4000, y+4000)...)
			hall.Hole(made.Reversed(made.Rectangle(x+500, y+500, x+2500, y+600))...)
			hall.Hole(made.Reversed(made.Rectangle(x+700, y+700, x+800, y+800))...) // in the way
			door := m.Room(0, 0, made.Rectangle(x+500, y+500, x+2500, y+600)...)
			door.LoTag = swingingDoor
			m.Effect(door, x+500, y+500, 0, effectHinge, 0)
		}
	}},
	{"15 doors that cross the ways of 15 others", func(m *made.Maker) {
		hall := m.Room(-16384, 0, made.Rectangle(0, 0, 15000, 4096)...)
		for i := range int32(15) {
			x := 1000 * i
			slide(m, hall, turn/2, 512, made.Rectangle(x+100, 1000, x+400, 1100))
			slide(m, hall, 3*turn/4, 512, made.Rectangle(x+500, 600, x+600, 900))
		}
	}},
	{"300 textures", func(m *made.Maker) { textures(m, 300) }},
	{"2,000 textures", func(m *made.Maker) { textures(m, 2000) }},
	{"2,000 large objects over 400 rooms", func(m *made.Maker) {
		var r *made.Room
		for i := range int32(400) {
			x, y := i%20*200, i/20*200
			r = m.Room(-16384, 0, made.Rectangle(x, y, x+200, y+200)...)
		}
		for i := range int32(2000) {
			p := m.Object(r, 3900, 3900, i, made.Crate)
			p.RepeatX, p.RepeatY = 255, 255
		}
	}},
	{"2,000 objects a bit outside of a room with 300 corners at one place", func(m *made.Maker) {
		outline := []made.Point{{X: 0, Y: 0}}
		for i := range int32(300) { // teeth, so that no two pieces between them and the tip can be joined
			outline = append(outline, made.Point{X: 60000 - i%2*300, Y: 200*i - 30000})
		}
		r := m.Room(-16384, 0, outline...)
		for range 2000 {
			m.Object(r, -46, 0, 0, made.Crate).Angle = turn / 2
		}
	}},
	{"a slope along a wall that is too long for any level", func(m *made.Maker) {
		const far = 1 << 30
		r := m.Room(-16384, 0, made.Point{X: -far, Y: -far}, made.Point{X: far, Y: far}, made.Point{X: -far, Y: far})
		r.FloorStat, r.FloorSlope = mapv7.Sloped, 1000
	}},
}

func TestCrowded(t *testing.T) {
	peak := watch()
	t.Cleanup(func() { // after all of them
		if used := peak(); used > memory {
			t.Errorf("together, they needed %d MB of memory", used>>20)
		}
	})
	for _, c := range crowded {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			m := &made.Maker{}
			c.make(m)
			in := &input{m: m.Map(), files: sources(t).files}
			within(t, patience, "it", func() {
				e, refused, err := in.try(false)
				if err != nil {
					t.Error(err)
				} else if refused != nil {
					t.Log(refused)
				} else {
					n, _ := e.Store.Replaced()
					t.Logf("%d pieces, %d textures are not shown", len(e.Levels[0].Pieces), n)
				}
			})
		})
	}
}
