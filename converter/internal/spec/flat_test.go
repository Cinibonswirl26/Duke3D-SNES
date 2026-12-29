// SPDX-License-Identifier: GPL-2.0-or-later

package spec

import (
	"bytes"
	"math"
	"testing"

	"slipway/internal/build"
	"slipway/internal/made"
	"slipway/internal/mapv7"
)

// slopingRoom is a room whose floor rises and whose ceiling falls from the wall at y 0 on, by so many steps
// of a height for each step of y. 16 make a slope of 1.
type slopingRoom struct {
	rise, fall, high int32
	*made.Maker
	room *made.Room
}

func (r *slopingRoom) floor(y int32) int32   { return -r.rise * y }
func (r *slopingRoom) ceiling(y int32) int32 { return r.fall*y - r.high }

func (r *slopingRoom) put(x, y, z int32, angle, picture int16, stat uint16) {
	p := r.Object(r.room, x, y, z, picture)
	p.Angle, p.Stat = angle, mapv7.SpriteOnWall|stat
}

// TestFlatObjects looks at posters: some are cut by the floor or the ceiling along a part of their edge,
// some hang in front of each other or stand in the middle, some are a little behind their wall, and all
// have neighbours in their texture.
func TestFlatObjects(t *testing.T) {
	const (
		long, wide, corner = 6144, 3072, 1933
		east, north, west  = 0, 1536, 1024
		poster             = 24 * 256 // its height
	)
	many := &slopingRoom{rise: 4, fall: 2, high: 96 * 256}
	corners := &slopingRoom{rise: 12, fall: 12, high: 320 * 256}
	for _, r := range []*slopingRoom{many, corners} {
		r.Maker = &made.Maker{}
		r.room = r.Room(r.ceiling(0), r.floor(0), made.Point{X: 0, Y: 0}, made.Point{X: long, Y: 0}, made.Point{X: long, Y: wide},
			made.Point{X: 1531, Y: wide}, made.Point{X: 0, Y: corner})
		r.room.FloorStat, r.room.FloorSlope = mapv7.Sloped, int16(-256*r.rise)
		r.room.CeilingStat, r.room.CeilingSlope = mapv7.Sloped, int16(256*r.fall)
		r.Maker.Start = mapv7.Header{X: 512, Y: 512, Z: -38 * 256}
	}

	pictures := []int16{made.Poster, made.Tall, made.Odd, made.Crate, made.Swinging}
	for n := range int32(3) { // 1/16 unit behind the slanted wall
		at := 160 + n*600
		many.put(at, corner+1+at*(wide-corner)/1531, n%3*-24*256-20*256, 1744, pictures[n], 0)
	}
	many.put(long-16, 500, many.floor(500), west, made.Poster, mapv7.SpriteOneSided)
	many.put(long-16, 1900, many.ceiling(1900)+poster, west, made.Poster, mapv7.SpriteOneSided)
	for n := range int32(10) {
		at, picture := n*wide/12, func(k int32) int16 { return pictures[(n+k)%5] }
		off := 16 * (1 + n%4)                                                    // no two that overlap are equally far from their wall
		many.put(off, at+300, n%4*-22*256+256, east, picture(0), uint16(n%4)<<2) // plain, mirrored, flipped, both
		many.put(1700+n*400, wide-off, n%3*-30*256, north, picture(2), 0)
		many.put(700+n*450, 900+n*130, -16*256, int16(n)*205, picture(0), 0) // in the middle of the room
	}
	// Only a corner of these is above the floor, or below the ceiling.
	corners.put(long-16, 600, corners.floor(600)+poster, west, made.Poster, 0)
	corners.put(long-16, 1500, corners.ceiling(1500), west, made.Poster, 0)
	corners.put(16, 600, corners.floor(600), east, made.Poster, 0)
	corners.put(16, 1500, corners.ceiling(1500)+poster, east, made.Poster, 0)

	for name, r := range map[string]*slopingRoom{"many": many, "corners": corners} {
		e, err := build.Convert(made.GRP(r.Map()), build.FirstEpisode[:1])
		if err != nil {
			t.Fatal(err)
		}
		black := make([]byte, 0x8000)
		for _, shape := range []string{"tall", "wide"} {
			views(t, name+" "+shape, e.Levels[0], shape, 400, func(int) []byte { return black })
		}
	}
}

// TestPosterOnWall hangs a poster on walls at many angles, one step of 1/16 unit behind them, where
// rounding puts some. It must show as if it were in front.
func TestPosterOnWall(t *testing.T) {
	v := testView("tall")
	solid := bytes.Repeat([]byte{255}, 0x8000) // 0 can be seen through
	for n := range 40 {
		angle := int16(51*n + 7)
		sin, cos := math.Sincos(float64(angle) * math.Pi / 1024)
		pixels := func(ahead float64) (count int) {
			m := &made.Maker{}
			place := func(ahead, right float64) made.Point { // from the middle of the room
				return made.Point{X: int32(math.Round(ahead*cos - right*sin)), Y: int32(math.Round(ahead*sin + right*cos))}
			}
			room := m.Room(-128*256, 0, place(1600, -1500), place(1600, 1500), place(-1600, 1500), place(-1600, -1500))
			m.Start = mapv7.Header{Z: -38 * 256, Angle: angle}
			at := place(1600+ahead, 0)
			p := m.Object(room, at.X, at.Y, -40*256, made.Poster)
			p.Angle, p.Stat = (angle+1024)&2047, mapv7.SpriteOnWall|mapv7.SpriteOneSided
			e, err := build.Convert(made.GRP(m.Map()), build.FirstEpisode[:1])
			if err != nil {
				t.Fatal(err)
			}
			l := e.Levels[0]
			w := &Walker{View: v, Level: l, Images: make([]Image, 16), LabelFor: label}
			picture := NewPicture(v, func(int) []byte { return solid })
			picture.Things = make([]int32, v.W*v.H)
			w.Walk(picture, Camera{X: int64(l.Start.X) << 8, Y: int64(l.Start.Y) << 8, Z: int64(l.Start.Z) << 8,
				Angle: uint16(l.Start.Angle), Horizon: v.H/2 + 1, Piece: l.Start.Piece})
			for _, o := range picture.Things {
				if o == 1 {
					count++
				}
			}
			return count
		}
		want := pixels(-16)
		if got := pixels(1); want < 200 || got < want*85/100 {
			t.Errorf("at %d of 2,048: %d pixels of the poster show, %d if it hangs a unit in front", angle, got, want)
		}
	}
}
