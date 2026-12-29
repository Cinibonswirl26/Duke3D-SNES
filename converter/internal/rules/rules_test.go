// SPDX-License-Identifier: GPL-2.0-or-later

// Package rules holds the experiments behind docs/input-formats.md. Public documents leave open
// what many numbers in a level mean. Each experiment tries several meanings on the levels of a GRP
// and counts how often the data makes sense with each one. It prints counts only.
//
//	SLIPWAY_GRP=/path/to/DUKE3D.GRP go test -v ./internal/rules
package rules

import (
	"bytes"
	"fmt"
	"math"
	"os"
	"sort"
	"strings"
	"testing"

	"slipway/internal/art"
	"slipway/internal/grp"
	"slipway/internal/mapv7"
	"slipway/internal/palette"
)

var (
	archive *grp.Archive
	tiles   map[int]*art.Tile
	levels  []*mapv7.Map
)

func TestMain(m *testing.M) {
	path := os.Getenv("SLIPWAY_GRP")
	if path == "" {
		fmt.Println("SLIPWAY_GRP is not set, so there are no levels to measure")
		return
	}
	data, err := os.ReadFile(path)
	must(err)
	archive, err = grp.Read(data)
	must(err)
	tiles, err = art.ReadAll(archive)
	must(err)
	for i := 1; i <= 6; i++ {
		l, err := mapv7.Read(archive.Get(fmt.Sprintf("E1L%d.MAP", i)))
		must(err)
		levels = append(levels, l)
	}
	os.Exit(m.Run())
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}

// votes counts how often each meaning fits.
type votes struct {
	n   int
	hit map[string]int
}

func (v *votes) count(meaning string, fits bool) {
	if v.hit == nil {
		v.hit = map[string]int{}
	}
	if fits {
		v.hit[meaning]++
	} else {
		v.hit[meaning] += 0
	}
}

func (v *votes) print(t *testing.T, what string) {
	var names []string
	for k := range v.hit {
		names = append(names, k)
	}
	sort.Slice(names, func(i, j int) bool { return v.hit[names[i]] > v.hit[names[j]] })
	var out strings.Builder
	for _, k := range names {
		fmt.Fprintf(&out, "\n    %5.1f%%  %s", 100*float64(v.hit[k])/float64(max(1, v.n)), k)
	}
	t.Logf("%s, %d cases:%s", what, v.n, out.String())
}

type wall struct {
	*mapv7.Wall
	m      *mapv7.Map
	i      int
	x1, y1 float64
	room   *mapv7.Sector
	other  *mapv7.Sector
}

func each(f func(wall)) {
	for _, m := range levels {
		for s := range m.Sectors {
			S := &m.Sectors[s]
			for i := int(S.FirstWall); i < int(S.FirstWall+S.Walls); i++ {
				f(get(m, S, i))
			}
		}
	}
}

func get(m *mapv7.Map, s *mapv7.Sector, i int) wall {
	w := &m.Walls[i]
	e := &m.Walls[w.Next]
	out := wall{Wall: w, m: m, i: i, x1: float64(e.X), y1: float64(e.Y), room: s}
	if w.OtherSector >= 0 {
		out.other = &m.Sectors[w.OtherSector]
	}
	return out
}

func (w wall) length() float64 { return math.Hypot(w.x1-float64(w.X), w.y1-float64(w.Y)) }

// near0 tells whether v is a whole multiple of n, give or take e.
func near0(v, n, e float64) bool {
	v = math.Mod(math.Abs(v), n)
	return min(v, n-v) <= e
}

func TestDirection(t *testing.T) {
	var out votes
	for _, m := range levels {
		for s := range m.Sectors {
			S, area := &m.Sectors[s], 0.0
			for i := S.FirstWall; ; {
				w := get(m, S, int(i))
				area += float64(w.X)*w.y1 - w.x1*float64(w.Y)
				if i = w.Next; i == S.FirstWall {
					break
				}
			}
			out.n++
			out.count("first outline clockwise on a map with y downwards", area > 0)
			out.count("anticlockwise", area < 0)
		}
	}
	out.print(t, "outline of a room")

	var ang votes
	for _, m := range levels {
		for _, p := range m.Sprites {
			if p.Stat&(mapv7.SpriteOnWall|mapv7.SpriteOnFloor) != mapv7.SpriteOnWall || p.Stat&mapv7.SpriteInvisible != 0 {
				continue
			}
			S, best, nx, ny := &m.Sectors[p.Sector], 32.0, 0.0, 0.0
			for i := S.FirstWall; i < S.FirstWall+S.Walls; i++ {
				w := get(m, S, int(i))
				l := w.length()
				if l == 0 {
					continue
				}
				dx, dy := (w.x1-float64(w.X))/l, (w.y1-float64(w.Y))/l
				px, py := float64(p.X-w.X), float64(p.Y-w.Y)
				if along := px*dx + py*dy; along < 0 || along > l {
					continue
				}
				if d := math.Abs(px*dy - py*dx); d < best {
					best, nx, ny = d, -dy, dx
				}
			}
			if best == 32 {
				continue
			}
			a := float64(p.Angle) * math.Pi / 1024
			ang.n++
			ang.count("0 is +x, turns towards +y", math.Cos(a)*nx+math.Sin(a)*ny > 0.995)
			ang.count("0 is +x, turns towards -y", math.Cos(a)*nx-math.Sin(a)*ny > 0.995)
			ang.count("0 is -y, turns towards +x", math.Sin(a)*nx-math.Cos(a)*ny > 0.995)
			ang.count("0 is +y, turns towards +x", math.Sin(a)*nx+math.Cos(a)*ny > 0.995)
		}
	}
	ang.print(t, "flat picture faces away from the wall behind it, if angle")
}

// height of a plane under one meaning of the slope field
func height(m *mapv7.Map, s *mapv7.Sector, ceiling bool, x, y, sign, per float64) float64 {
	z, stat, slope := float64(s.FloorZ), s.FloorStat, float64(s.FloorSlope)
	if ceiling {
		z, stat, slope = float64(s.CeilingZ), s.CeilingStat, float64(s.CeilingSlope)
	}
	if stat&mapv7.Sloped == 0 {
		return z
	}
	w := get(m, s, int(s.FirstWall))
	l := w.length()
	aside := ((w.x1-float64(w.X))*(y-float64(w.Y)) - (w.y1-float64(w.Y))*(x-float64(w.X))) / l
	return z + sign*slope*aside/per
}

func TestSlope(t *testing.T) {
	var out votes
	zero := 0
	each(func(w wall) {
		if w.other == nil || w.i > int(w.OtherWall) {
			return
		}
		for _, ceiling := range []bool{false, true} {
			a, b := w.room.FloorStat, w.other.FloorStat
			if ceiling {
				a, b = w.room.CeilingStat, w.other.CeilingStat
			}
			if (a|b)&mapv7.Sloped == 0 {
				continue
			}
			gap := func(sign, per float64) float64 {
				d := 0.0
				for _, p := range [][2]float64{{float64(w.X), float64(w.Y)}, {w.x1, w.y1}} {
					d = max(d, math.Abs(height(w.m, w.room, ceiling, p[0], p[1], sign, per)-height(w.m, w.other, ceiling, p[0], p[1], sign, per)))
				}
				return d / 256
			}
			if gap(1, 1e12) < 1 {
				zero++ // the wall is level in both rooms: says nothing
				continue
			}
			out.n++
			out.count("4096 is 45 degrees, positive goes down to the right of the first wall", gap(1, 256) < 1)
			out.count("the same, positive goes up", gap(-1, 256) < 1)
			out.count("4096 is a rise of 2", gap(1, 128) < 1)
			out.count("4096 is a rise of 1/2", gap(1, 512) < 1)
		}
	})
	out.print(t, "sloping planes that meet within 1 unit where two rooms meet, if")
}

// neighbours: walls that follow each other with one texture
func neighbours(f func(a, b wall, tile *art.Tile)) {
	each(func(a wall) {
		b := get(a.m, a.room, int(a.Next))
		if a.Pic != b.Pic || (a.Stat^b.Stat)&(mapv7.WallMirrored|mapv7.WallFlipped) != 0 {
			return
		}
		if tile := tiles[int(a.Pic)]; tile != nil && tile.W > 0 && a.RepeatX > 0 && a.RepeatY > 0 {
			f(a, b, tile)
		}
	})
}

func TestAcross(t *testing.T) {
	var plain, mirrored votes
	neighbours(func(a, b wall, tile *art.Tile) {
		w := float64(tile.W)
		if a.PanX == 0 && b.PanX == 0 {
			return // never aligned by hand
		}
		pa, pb := float64(a.PanX), float64(b.PanX)
		if a.Stat&mapv7.WallMirrored == 0 {
			if near0(float64(a.RepeatX)*8, w, 0) {
				return // any factor fits
			}
			plain.n++
			for _, texels := range []float64{4, 8, 16} {
				plain.count(fmt.Sprintf("a wall is repeat x %.0f texels long, shift in texels", texels),
					near0(pa+float64(a.RepeatX)*texels-pb, w, 1))
			}
			plain.count("a wall is repeat x 8 texels long, shift in 1/256 of the width",
				near0(pa*w/256+float64(a.RepeatX)*8-pb*w/256, w, 1))
		} else {
			mirrored.n++
			mirrored.count("runs from its end to its beginning, shift added", near0(pb+float64(b.RepeatX)*8-pa, w, 1))
			mirrored.count("runs from its beginning, shift taken off", near0(-pa+float64(a.RepeatX)*8+pb, w, 1))
			mirrored.count("runs like any other wall", near0(pa+float64(a.RepeatX)*8-pb, w, 1))
		}
	})
	plain.print(t, "texture goes on without a break at the next wall, if")
	mirrored.print(t, "the same for mirrored walls")
}

// what a part of a wall hangs from
var hangs = map[string]func(w wall) float64{
	"own ceiling":           func(w wall) float64 { return float64(w.room.CeilingZ) },
	"own floor":             func(w wall) float64 { return float64(w.room.FloorZ) },
	"other ceiling":         func(w wall) float64 { return float64(w.other.CeilingZ) },
	"other floor":           func(w wall) float64 { return float64(w.other.FloorZ) },
	"lower of the ceilings": func(w wall) float64 { return max(float64(w.room.CeilingZ), float64(w.other.CeilingZ)) },
	"higher of the floors":  func(w wall) float64 { return min(float64(w.room.FloorZ), float64(w.other.FloorZ)) },
}

func TestDown(t *testing.T) {
	// The wall before or after a part is solid and shows the same texture at the same scale: does
	// the texture go on over the corner? First the units, on pairs of solid walls in two rooms.
	type part struct {
		w      wall
		bottom bool // the part below the opening
	}
	at := map[[3]int][]part{}
	for k, m := range levels {
		for s := range m.Sectors {
			S := &m.Sectors[s]
			for i := int(S.FirstWall); i < int(S.FirstWall+S.Walls); i++ {
				w := get(m, S, i)
				ps := []part{{w, false}}
				if w.other != nil {
					ps = nil
					if w.other.CeilingZ > S.CeilingZ {
						ps = append(ps, part{w, false})
					}
					if w.other.FloorZ < S.FloorZ && w.Stat&mapv7.WallSwapBottom == 0 {
						ps = append(ps, part{w, true})
					}
				}
				for _, p := range ps {
					for _, c := range [][3]int{{k, int(w.X), int(w.Y)}, {k, int(w.x1), int(w.y1)}} {
						at[c] = append(at[c], p)
					}
				}
			}
		}
	}
	texels := func(p part, from string, per float64) float64 { // texture row at height 0
		w := p.w
		h := float64(tiles[int(w.Pic)].H)
		return float64(w.PanY)*h/256 - hangs[from](w)*float64(w.RepeatY)/per
	}
	fits := func(a, b float64, h float64) bool { return near0(a-b, h, h/100+0.1) }
	unit := votes{}
	parts := map[string]*votes{}
	for _, list := range at {
		for i, a := range list {
			for j, b := range list {
				if i == j || a.w.Pic != b.w.Pic || a.w.RepeatY != b.w.RepeatY || tiles[int(a.w.Pic)] == nil ||
					a.w.other != nil || a.w.Stat&(mapv7.WallAlignBottom|mapv7.WallFlipped) != 0 || b.w.Stat&mapv7.WallFlipped != 0 {
					continue
				}
				h := float64(tiles[int(a.w.Pic)].H)
				if h == 0 {
					continue
				}
				low := b.w.Stat&mapv7.WallAlignBottom != 0
				if b.w.other == nil && !low {
					if a.w.room == b.w.room || near0(float64(a.w.room.CeilingZ-b.w.room.CeilingZ)*float64(a.w.RepeatY)/2048, h, 1) {
						continue
					}
					unit.n++
					for _, per := range []float64{1024, 2048, 4096} {
						unit.count(fmt.Sprintf("a texel at repeat 8 is %.0f high, shift in 1/256 of the texture", per/8),
							fits(texels(a, "own ceiling", per), texels(b, "own ceiling", per), h))
					}
					unit.count("a texel at repeat 8 is 256 high, shift in texels",
						fits(texels(a, "own ceiling", 2048)+float64(a.w.PanY)*(1-h/256), texels(b, "own ceiling", 2048)+float64(b.w.PanY)*(1-h/256), h))
					continue
				}
				name := "solid wall"
				if b.w.other != nil {
					name = map[bool]string{false: "part above an opening", true: "part below an opening"}[b.bottom]
				}
				name += map[bool]string{false: "", true: ", bit 2 set"}[low]
				v := parts[name]
				if v == nil {
					v = &votes{}
					parts[name] = v
				}
				var got []bool
				all, none := true, true
				var from []string
				for f := range hangs {
					if b.w.other == nil && !strings.HasPrefix(f, "own") {
						continue
					}
					ok := fits(texels(a, "own ceiling", 2048), texels(b, f, 2048), h)
					from, got = append(from, f), append(got, ok)
					all, none = all && ok, none && !ok
				}
				if all || none || a.w.PanY == b.w.PanY {
					continue // says nothing, or was never aligned
				}
				v.n++
				for k, f := range from {
					v.count(f, got[k])
				}
			}
		}
	}
	unit.print(t, "texture goes on at a solid wall of the next room with another ceiling, if")
	var names []string
	for k := range parts {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, k := range names {
		parts[k].print(t, k+" goes on from the solid wall beside it, if it hangs from the")
	}
}

func TestObjects(t *testing.T) {
	var foot, side, sign votes
	for _, m := range levels {
		type key struct {
			pic, ang int16
			z        int32
			rx       uint8
		}
		same := map[key][]mapv7.Sprite{}
		for _, p := range m.Sprites {
			tile := tiles[int(p.Pic)]
			if tile == nil || tile.H == 0 || p.Stat&mapv7.SpriteInvisible != 0 || p.Pic <= 10 {
				continue
			}
			S := &m.Sectors[p.Sector]
			floor := height(m, S, false, float64(p.X), float64(p.Y), 1, 256)
			ceiling := height(m, S, true, float64(p.X), float64(p.Y), 1, 256)
			tall := float64(tile.H) * float64(p.RepeatY) * 4
			if p.Stat&(mapv7.SpriteOnWall|mapv7.SpriteOnFloor) == 0 && math.Abs(float64(p.Z)-floor) < 256 {
				foot.n++
				foot.count("bit 7 clear", p.Stat&mapv7.SpriteCentred == 0)
			}
			if tile.Y != 0 && p.Stat&(mapv7.SpriteOnFloor|mapv7.SpriteCentred|mapv7.SpriteFlipped) == 0 && tall < floor-ceiling {
				off := float64(tile.Y) * float64(p.RepeatY) * 4
				in := func(z float64) bool { return z <= floor+512 && z-tall >= ceiling-512 }
				up, down, not := in(float64(p.Z)-off), in(float64(p.Z)+off), in(float64(p.Z))
				if up != down {
					sign.n++
					sign.count("positive y shift moves it up", up)
					sign.count("positive y shift moves it down", down)
					sign.count("the shift is ignored", not)
				}
			}
			if p.Stat&(mapv7.SpriteOnWall|mapv7.SpriteOnFloor) == mapv7.SpriteOnWall {
				k := key{p.Pic, p.Angle, p.Z, p.RepeatX}
				same[k] = append(same[k], p)
			}
		}
		for k, list := range same {
			w := float64(tiles[int(k.pic)].W) * float64(k.rx)
			for i, a := range list {
				best := math.Inf(1)
				for j, b := range list {
					if d := math.Hypot(float64(a.X-b.X), float64(a.Y-b.Y)); i != j && d > 0 {
						best = min(best, d)
					}
				}
				if best > w {
					continue
				}
				side.n++
				for _, per := range []float64{2, 4, 8} {
					side.count(fmt.Sprintf("a texel at repeat 64 is %.0f wide", 64/per), math.Abs(best-w/per) <= w/per/20+1)
				}
			}
		}
	}
	foot.print(t, "facing objects whose z is the height of the floor")
	side.print(t, "equal flat pictures touch each other, if")
	sign.print(t, "objects with a y shift in their picture fit between floor and ceiling, if")
}

func TestPictures(t *testing.T) {
	used := func(f func(mark func(int16))) map[int16]bool {
		out := map[int16]bool{}
		f(func(i int16) { out[i] = true })
		return out
	}
	solid := used(func(mark func(int16)) {
		each(func(w wall) {
			if w.other == nil {
				mark(w.Pic)
			}
		})
	})
	through := used(func(mark func(int16)) {
		each(func(w wall) {
			if w.other != nil && w.Stat&mapv7.WallSeeThrough != 0 {
				mark(w.OverPic)
			}
		})
		for _, m := range levels {
			for _, p := range m.Sprites {
				if p.Pic > 10 && p.Stat&mapv7.SpriteInvisible == 0 {
					mark(p.Pic)
				}
			}
		}
	})
	for _, set := range []struct {
		name string
		pics map[int16]bool
	}{{"solid walls", solid}, {"objects and see-through walls", through}} {
		n, with := 0, 0
		for i := range set.pics {
			if tile := tiles[int(i)]; tile != nil && tile.Pixels != nil {
				n++
				if bytes.IndexByte(tile.Pixels, art.Transparent) >= 0 {
					with++
				}
			}
		}
		t.Logf("%s: %d of %d pictures hold colour %d", set.name, with, n, art.Transparent)
	}
	p, err := palette.Read(archive.Get("PALETTE.DAT"))
	must(err)
	sum := func(shade [256]uint8) (v int) {
		for _, c := range shade {
			for _, x := range p.Colours[c] {
				v += int(x)
			}
		}
		return v
	}
	darker := 0
	for i := 1; i < len(p.Shades); i++ {
		if sum(p.Shades[i]) < sum(p.Shades[i-1]) {
			darker++
		}
	}
	t.Logf("%d shades, %d of them darker than the one before", len(p.Shades), darker)
}
