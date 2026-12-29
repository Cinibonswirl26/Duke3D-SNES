// SPDX-License-Identifier: GPL-2.0-or-later

// Package mapv7 reads and writes level files, version 7. Layout and meaning: docs/input-formats.md.
package mapv7

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

// Limits of the format.
const (
	MaxSectors = 1024
	MaxWalls   = 8192
	MaxSprites = 4096
)

// Bits of Ceiling.Stat and Floor.Stat.
const (
	Parallax = 1 << 0
	Sloped   = 1 << 1
)

// Bits of Wall.Stat.
const (
	WallBlocks      = 1 << 0
	WallSwapBottom  = 1 << 1 // the wall below the opening looks like the one of the other side
	WallAlignBottom = 1 << 2
	WallMirrored    = 1 << 3
	WallSeeThrough  = 1 << 4
	WallOneWay      = 1 << 5
	WallBlocksShots = 1 << 6
	WallTranslucent = 1 << 7
	WallFlipped     = 1 << 8
)

// Bits of Sprite.Stat.
const (
	SpriteBlocks      = 1 << 0
	SpriteTranslucent = 1 << 1
	SpriteMirrored    = 1 << 2
	SpriteFlipped     = 1 << 3
	SpriteOnWall      = 1 << 4
	SpriteOnFloor     = 1 << 5
	SpriteOneSided    = 1 << 6
	SpriteCentred     = 1 << 7
	SpriteBlocksShots = 1 << 8
	SpriteInvisible   = 1 << 15
)

// The records are written exactly as they lie in the file.

type Header struct {
	Version       int32
	X, Y, Z       int32
	Angle, Sector int16
}

type Sector struct {
	FirstWall, Walls         int16
	CeilingZ, FloorZ         int32
	CeilingStat, FloorStat   uint16
	CeilingPic, CeilingSlope int16
	CeilingShade             int8
	CeilingPal               uint8
	CeilingPanX, CeilingPanY uint8
	FloorPic, FloorSlope     int16
	FloorShade               int8
	FloorPal                 uint8
	FloorPanX, FloorPanY     uint8
	Visibility, _            uint8
	LoTag, HiTag, Extra      int16
}

type Wall struct {
	X, Y                int32
	Next                int16 // the wall that begins where this one ends
	OtherWall           int16 // the same wall seen from the other sector, or -1
	OtherSector         int16
	Stat                uint16
	Pic, OverPic        int16
	Shade               int8
	Pal                 uint8
	RepeatX, RepeatY    uint8
	PanX, PanY          uint8
	LoTag, HiTag, Extra int16
}

type Sprite struct {
	X, Y, Z             int32
	Stat                uint16
	Pic                 int16
	Shade               int8
	Pal, Clip, _        uint8
	RepeatX, RepeatY    uint8
	OffsetX, OffsetY    int8
	Sector, Status      int16
	Angle, Owner        int16
	VX, VY, VZ          int16
	LoTag, HiTag, Extra int16
}

type Map struct {
	Header
	Sectors []Sector
	Walls   []Wall
	Sprites []Sprite
}

// Read reads a level. Afterwards every index in it is known to be in range.
func Read(data []byte) (*Map, error) {
	m, r := &Map{}, bytes.NewReader(data)
	if err := binary.Read(r, binary.LittleEndian, &m.Header); err != nil {
		return nil, fmt.Errorf("the level is cut off")
	}
	if m.Version != 7 {
		return nil, fmt.Errorf("the level has version %d, but only version 7 is known", m.Version)
	}
	var err error
	if m.Sectors, err = table[Sector](r, "rooms", MaxSectors); err != nil {
		return nil, err
	}
	if m.Walls, err = table[Wall](r, "walls", MaxWalls); err != nil {
		return nil, err
	}
	if m.Sprites, err = table[Sprite](r, "objects", MaxSprites); err != nil {
		return nil, err
	}
	return m, m.check()
}

func table[T any](r *bytes.Reader, what string, most int) ([]T, error) {
	var n uint16
	if binary.Read(r, binary.LittleEndian, &n) != nil {
		return nil, fmt.Errorf("the level is cut off before its %s", what)
	}
	if int(n) > most {
		return nil, fmt.Errorf("the level is damaged: it claims to hold %d %s, but %d are possible", n, what, most)
	}
	t := make([]T, n)
	if binary.Read(r, binary.LittleEndian, t) != nil {
		return nil, fmt.Errorf("the level is cut off in its %s", what)
	}
	return t, nil
}

// check makes sure that sectors own their walls, and that every index points at something.
func (m *Map) check() error {
	in := func(i int16, n int) bool { return int(i) >= 0 && int(i) < n }
	bad := func(what string, i int, why string) error {
		return fmt.Errorf("the level is damaged: %s %d %s", what, i, why)
	}
	if !in(m.Sector, len(m.Sectors)) {
		return fmt.Errorf("the level is damaged: the start is in no room")
	}
	owner := make([]int, len(m.Walls))
	for i := range owner {
		owner[i] = -1
	}
	for i, s := range m.Sectors {
		if s.FirstWall < 0 || s.Walls < 3 || int(s.FirstWall)+int(s.Walls) > len(m.Walls) {
			return bad("room", i, "has walls that do not exist")
		}
		for w := s.FirstWall; w < s.FirstWall+s.Walls; w++ {
			if owner[w] >= 0 {
				return bad("wall", int(w), "belongs to two rooms")
			}
			owner[w] = i
		}
	}
	for i, w := range m.Walls {
		switch {
		case owner[i] < 0:
			return bad("wall", i, "belongs to no room")
		case !in(w.Next, len(m.Walls)) || owner[w.Next] != owner[i]:
			return bad("wall", i, "goes on in another room")
		case (w.OtherWall >= 0) != (w.OtherSector >= 0):
			return bad("wall", i, "leads to half a room")
		case w.OtherWall >= 0 && (!in(w.OtherWall, len(m.Walls)) || owner[w.OtherWall] != int(w.OtherSector)):
			return bad("wall", i, "leads to a wall that is not in the room it names")
		}
	}
	for i, s := range m.Sprites {
		if !in(s.Sector, len(m.Sectors)) {
			return bad("object", i, "is in no room")
		}
	}
	return nil
}

// Write is the reverse of Read, for tests.
func (m *Map) Write() []byte {
	var out bytes.Buffer
	for _, v := range []any{m.Header, uint16(len(m.Sectors)), m.Sectors, uint16(len(m.Walls)), m.Walls,
		uint16(len(m.Sprites)), m.Sprites} {
		binary.Write(&out, binary.LittleEndian, v)
	}
	return out.Bytes()
}
