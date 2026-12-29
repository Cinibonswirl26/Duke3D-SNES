// SPDX-License-Identifier: GPL-2.0-or-later

// Package level builds levels for the engine from the levels of the player's game.
// The format is described in docs/formats.md. This file holds its records and writes them.
package level

import (
	"encoding/binary"
	"fmt"

	"slipway/internal/cells"
	"slipway/internal/rom"
)

// Limits of the format.
const (
	Version     = 1
	MaxRooms    = 640
	MaxPieces   = 2047
	MaxObjects  = 2047
	MaxCorners  = 256      // that move
	MaxChanging = 256      // textures
	SlopeReach  = 4095 * 8 // from the point of a slope to the corners of its rooms, along x and y
	None        = -1
)

type Level struct {
	Rooms    []Room
	Pieces   []Piece
	Objects  []Object
	Corners  []cells.Point // the ones that move, where they start
	Changing []Changing
	Start    Start
}

type Start struct {
	X, Y, Z int
	Angle   uint16
	Piece   int
}

// Flags of a room.
const (
	SkyCeiling = 1 << 2
	Water      = 1 << 3
	SkyFloor   = 1 << 4
)

type Room struct {
	Floor, Ceiling           int // heights in 1/8 unit, like all positions
	FloorPaint, CeilingPaint Paint
	Light                    int // change, -7 to 7
	Flags                    uint8
	FloorSlope, CeilingSlope *Slope // nil if level
}

type Paint struct{ Ramp, Light int }

// Slope is how much a plane rises to the east and to the north, in 1/4,096. At X, Y it has the
// height of the room.
type Slope struct{ East, North, X, Y int }

type Piece struct {
	Room    int
	Sides   []Side
	Objects []int
}

// Kind of a side.
type Kind int

const (
	Wall Kind = iota
	Cut
	Opening
	Grate // an opening with a see-through wall in it
)

type Side struct {
	At          cells.Point
	Corner      int // number of the moving corner, or None
	Next        int // piece on the other side, or None
	Kind        Kind
	Blocks      bool // whoever walks
	BlocksShots bool
	Look        []Part
	Along       int // 1/16 texel
	Across      int // 1/4 texel
	Light       int
	LightBelow  int  // of the part below an opening
	SameLight   bool // the room's light change does not count
}

// What a part of a wall hangs from.
const (
	OwnCeiling = iota
	OwnFloor
	OtherCeiling
	OtherFloor
	LowerCeiling
	HigherFloor
	UpperEdge // of a flat object
)

type Part struct {
	Texture  Texture
	Scale    int // texels per unit of height, 1/16,384
	Down     int // 1/4 texel
	Hangs    int
	Flipped  bool
	Changing int // number of the changing texture, or None
}

// Texture is where a texture lies. Shift is added to the column.
type Texture struct{ Bank, Slot, Shift int }

func (t Texture) word() int { return t.Slot<<12 | t.Shift<<6 | t.Bank }

// Changing is a texture that is animated, or that the game swaps.
type Changing struct {
	First    Texture
	Pictures int
	Back     bool // they run back and forth
	Ticks    int  // 0 if only the game changes it
}

type Object struct {
	X, Y, Low, High     int
	DX, DY              int // facing the viewer: half the width, 0. Flat: to the right end
	Picture             int // facing the viewer
	Flat                *Flat
	Light               int
	Mirrored, OneSided  bool
	Blocks, BlocksShots bool
}

// Flat is the picture of a flat object.
type Flat struct {
	Part
	Along, Across int
}

func words(values ...int) (out []byte) {
	for _, v := range values {
		out = binary.LittleEndian.AppendUint16(out, uint16(v))
	}
	return out
}

func bit(on bool, n int) int {
	if on {
		return 1 << n
	}
	return 0
}

func (p Part) bytes() []byte {
	word, flags := p.Texture.word(), p.Hangs|bit(p.Flipped, 3)
	if p.Changing != None {
		word, flags = p.Changing&63|p.Texture.Shift<<6, flags|1<<4|p.Changing>>6<<5
	}
	return append(words(word, p.Scale), byte(p.Down), byte(flags))
}

func (s Side) size() int {
	if s.Kind == Cut {
		return 6
	}
	return 12
}

// pool writes equal records only once.
type pool struct {
	data []byte
	at   map[string]int
}

func (p *pool) add(record []byte) int {
	if p.at == nil {
		p.at = map[string]int{}
	}
	at, ok := p.at[string(record)]
	if !ok {
		at = len(p.data)
		p.at[string(record)] = at
		p.data = append(p.data, record...)
	}
	return at
}

// Size is how many bytes each table of a level takes.
type Size struct {
	Rooms, Planes, Pieces, Slopes, Sides, Looks, Objects, Lists, Corners, Changing int
}

func (s Size) Total() int {
	return 64 + s.Rooms + s.Planes + s.Pieces + s.Slopes + s.Sides + s.Looks + s.Objects + s.Lists + s.Corners + s.Changing
}

// Write puts a level into the ROM and returns where its header is. The level must have passed Check.
func (l *Level) Write(image *rom.Image) (rom.Pointer, Size, error) {
	var slopes, looks, lists pool
	var size Size
	fail := func(err error) (rom.Pointer, Size, error) { return rom.Pointer{}, size, err }

	// Tables that others point into come first. Each lies in one bank.
	lookOf := map[[2]int]int{}
	for i, p := range l.Pieces {
		for k, s := range p.Sides {
			var record []byte
			for _, part := range s.Look {
				record = append(record, part.bytes()...)
			}
			if s.Kind != Cut {
				lookOf[[2]int{i, k}] = looks.add(record)
			}
		}
	}
	flats := make([]int, len(l.Objects))
	for i, o := range l.Objects {
		if o.Flat != nil {
			flats[i] = looks.add(append(o.Flat.bytes(), append(words(o.Flat.Along), byte(o.Flat.Across), 0)...))
		}
	}
	slopeOf := func(s *Slope) int { return slopes.add(words(s.East, s.North, s.X, s.Y)) }
	for _, r := range l.Rooms {
		for _, s := range []*Slope{r.FloorSlope, r.CeilingSlope} {
			if s != nil {
				slopeOf(s)
			}
		}
	}
	listOf := make([]int, len(l.Pieces))
	for i, p := range l.Pieces {
		if len(p.Objects) > 0 {
			listOf[i] = lists.add(words(append(append([]int(nil), p.Objects...), 0xFFFF)...))
		}
	}
	place := func(data []byte) (rom.Pointer, error) {
		if len(data) == 0 {
			return rom.Pointer{}, nil
		}
		at, err := image.Reserve(len(data))
		if err == nil {
			image.Put(at, data)
		}
		return at, err
	}
	var err error
	at := func(data []byte) (p rom.Pointer) {
		if err == nil {
			p, err = place(data)
		}
		return p
	}
	slopeAt, lookAt, listAt := at(slopes.data), at(looks.data), at(lists.data)

	var rooms, planes, pieces, objects, corners, changing []byte
	for _, r := range l.Rooms {
		paint := func(p Paint) byte { return byte(p.Ramp<<4 | p.Light) }
		flags := int(r.Flags) | bit(r.FloorSlope != nil, 0) | bit(r.CeilingSlope != nil, 1)
		rooms = append(append(rooms, words(r.Floor, r.Ceiling)...), paint(r.FloorPaint), paint(r.CeilingPaint), byte(r.Light), byte(flags))
		for _, s := range []*Slope{r.FloorSlope, r.CeilingSlope} {
			address := 0
			if s != nil {
				address = int(slopeAt.Address) + slopeOf(s)
			}
			planes = append(planes, words(address)...)
		}
	}
	for i, p := range l.Pieces {
		var sides []byte
		for k, s := range p.Sides {
			next, x, y := s.Next, int(s.At.X), int(s.At.Y)
			if next == None {
				next = 2047
			}
			if s.Corner != None {
				x, y = s.Corner, 0
			}
			sides = append(sides, words(x, y, next|int(s.Kind)<<11|bit(s.Blocks, 13)|bit(s.BlocksShots, 14)|bit(s.Corner != None, 15))...)
			if s.Kind != Cut {
				sides = append(append(sides, words(int(lookAt.Address)+lookOf[[2]int{i, k}], s.Along)...), byte(s.Across), byte(s.Light|s.LightBelow<<3|bit(s.SameLight, 6)))
			}
		}
		where, list := at(sides), 0
		if len(p.Objects) > 0 {
			list = int(listAt.Address) + listOf[i]
		}
		pieces = append(append(append(pieces, words(int(where.Address))...), where.Bank, byte(len(p.Sides))), words(p.Room, list)...)
		size.Sides += len(sides)
	}
	for i, o := range l.Objects {
		picture := o.Picture
		if o.Flat != nil {
			picture = int(lookAt.Address) + flats[i]
		}
		flags := bit(o.Flat != nil, 0) | bit(o.Mirrored, 1) | bit(o.OneSided, 2) | bit(o.Blocks, 3) | bit(o.BlocksShots, 4)
		objects = append(append(objects, words(o.X, o.Y, o.Low, o.High, o.DX, o.DY, picture)...), byte(o.Light), byte(flags))
	}
	for _, c := range l.Corners {
		corners = append(corners, words(int(c.X), int(c.Y))...)
	}
	for _, c := range l.Changing {
		changing = append(append(changing, words(c.First.word())...), byte(c.Pictures|bit(c.Back, 7)), byte(c.Ticks))
	}
	header := words(Version, len(l.Rooms), len(l.Pieces), len(l.Objects))
	for _, p := range []rom.Pointer{at(rooms), at(planes), at(pieces), slopeAt, lookAt, at(objects), listAt, at(corners), at(changing)} {
		header = append(append(header, words(int(p.Address))...), p.Bank, 0)
	}
	header = append(header, words(len(l.Corners), len(l.Changing), l.Start.X, l.Start.Y, l.Start.Z, int(l.Start.Angle), l.Start.Piece, 0, 0, 0)...)
	if len(header) != 64 {
		return fail(fmt.Errorf("the header has %d bytes", len(header)))
	}
	where := at(header)
	if err != nil {
		return fail(fmt.Errorf("the level does not fit into the ROM: %w", err))
	}
	size.Rooms, size.Planes, size.Pieces, size.Slopes = len(rooms), len(planes), len(pieces), len(slopes.data)
	size.Looks, size.Objects, size.Lists, size.Corners, size.Changing = len(looks.data), len(objects), len(lists.data), len(corners), len(changing)
	return where, size, nil
}
