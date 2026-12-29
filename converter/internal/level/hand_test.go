// SPDX-License-Identifier: GPL-2.0-or-later

package level

import (
	"encoding/json"
	"os"
	"strconv"
	"strings"
	"testing"

	"slipway/internal/cells"
	"slipway/internal/rom"
)

// tests/formats holds a level that two people wrote from docs/formats.md: hand.json says what is in
// it, hand.txt has its bytes.
const handLevel = "../../../tests/formats/hand"

type handPart struct {
	Bank     string  `json:"bank"`
	Slot     int     `json:"slot"`
	Changing *int    `json:"changing"`
	Columns  int     `json:"columns_to_add"`
	Scale    float64 `json:"scale"`
	Down     float64 `json:"position_down"`
	Hangs    string  `json:"hangs_from"`
	Flipped  bool    `json:"upside_down"`
	Along    float64 `json:"texels_along"`      // of a flat picture
	Across   float64 `json:"texel_at_left_end"` // the same
	At       string  `json:"at"`
}

type handSlope struct{ East, North, X, Y float64 }

type hand struct {
	Rooms []struct {
		Floor, Ceiling float64
		FloorLight     int        `json:"floor_light"`
		FloorRamp      int        `json:"floor_ramp"`
		CeilingLight   int        `json:"ceiling_light"`
		CeilingRamp    int        `json:"ceiling_ramp"`
		Light          int        `json:"light_change"`
		FloorSlope     *handSlope `json:"floor_slope"`
		CeilingSlope   *handSlope `json:"ceiling_slope"`
		Flags          struct {
			SkyCeiling bool `json:"ceiling_sky"`
			Water      bool `json:"floor_water"`
			SkyFloor   bool `json:"floor_sky"`
		}
	}
	Pieces []struct {
		Room    int
		Objects []int
		Corners [][2]float64
		Sides   []struct {
			Kind        string
			Next        *int    `json:"neighbour"`
			Blocks      bool    `json:"blocks_walkers"`
			BlocksShots bool    `json:"blocks_shots"`
			Corner      *int    `json:"moving_corner"`
			Look        string  `json:"look"`
			Along       float64 `json:"texels_along"`
			Across      float64 `json:"texel_at_start"`
			Light       int     `json:"light"`
			LightBelow  int     `json:"light_below"`
			SameLight   bool    `json:"keeps_light"`
		}
	}
	Looks    map[string]struct{ Parts []*handPart }
	Changing []struct {
		Pictures []handPart
		Back     bool `json:"back_and_forth"`
		Ticks    int
	} `json:"changing_textures"`
	Corners []struct{ X, Y float64 } `json:"moving_corners"`
	Objects []struct {
		Kind        string
		Left        [2]float64 `json:"left_end"`
		Middle      [2]float64
		DX, DY      float64
		HalfWidth   float64 `json:"half_width"`
		Low         float64 `json:"z_low"`
		High        float64 `json:"z_high"`
		Flat        string  `json:"flat_picture"`
		Picture     int
		Light       int
		Mirrored    bool
		OneSided    bool `json:"front_only"`
		Blocks      bool `json:"blocks_walkers"`
		BlocksShots bool `json:"blocks_shots"`
	}
	FlatPictures []handPart `json:"flat_pictures"`
	Start        struct {
		X, Y, Z float64
		Angle   uint16
		Piece   int
	}
}

func number(n *int) int {
	if n == nil {
		return None
	}
	return *n
}

func (p *handPart) texture() Texture {
	bank, _ := strconv.ParseInt(p.Bank, 16, 0)
	return Texture{int(bank), p.Slot, p.Columns}
}

func (p *handPart) part(t *testing.T) Part {
	if p == nil {
		return hide()
	}
	hangs, ok := map[string]int{"own ceiling": OwnCeiling, "own floor": OwnFloor, "other ceiling": OtherCeiling, "other floor": OtherFloor,
		"lower ceiling": LowerCeiling, "higher floor": HigherFloor, "object top": UpperEdge}[p.Hangs]
	if !ok {
		t.Fatalf("a part hangs from %q", p.Hangs)
	}
	return Part{p.texture(), int(p.Scale * 16384), int(p.Down * 4), hangs, p.Flipped, number(p.Changing)}
}

func (s *handSlope) slope() *Slope {
	if s == nil {
		return nil
	}
	return &Slope{int(s.East * 4096), int(s.North * 4096), int(s.X * 8), int(s.Y * 8)}
}

func readHand(t *testing.T) *Level {
	data, err := os.ReadFile(handLevel + ".json")
	if err != nil {
		t.Fatal(err)
	}
	var h hand
	if err := json.Unmarshal(data, &h); err != nil {
		t.Fatal(err)
	}
	at := func(p [2]float64) cells.Point { return cells.Point{X: int64(p[0] * 8), Y: int64(p[1] * 8)} }
	l := &Level{Start: Start{int(h.Start.X * 8), int(h.Start.Y * 8), int(h.Start.Z * 8), h.Start.Angle, h.Start.Piece}}
	for _, r := range h.Rooms {
		flags := bit(r.Flags.SkyCeiling, 2) | bit(r.Flags.Water, 3) | bit(r.Flags.SkyFloor, 4)
		l.Rooms = append(l.Rooms, Room{int(r.Floor * 8), int(r.Ceiling * 8), Paint{r.FloorRamp, r.FloorLight}, Paint{r.CeilingRamp, r.CeilingLight},
			r.Light, uint8(flags), r.FloorSlope.slope(), r.CeilingSlope.slope()})
	}
	for _, p := range h.Pieces {
		out := Piece{Room: p.Room, Objects: p.Objects}
		for i, s := range p.Sides {
			kind := map[string]Kind{"wall": Wall, "cut": Cut, "opening": Opening, "see-through": Grate}[s.Kind]
			o := Side{At: at(p.Corners[i]), Corner: number(s.Corner), Next: number(s.Next), Kind: kind, Blocks: s.Blocks, BlocksShots: s.BlocksShots,
				Along: int(s.Along * 16), Across: int(s.Across * 4), Light: s.Light, LightBelow: s.LightBelow, SameLight: s.SameLight}
			if kind != Cut {
				for _, part := range h.Looks[s.Look].Parts[:map[Kind]int{Wall: 1, Opening: 2, Grate: 3}[kind]] {
					o.Look = append(o.Look, part.part(t))
				}
			}
			out.Sides = append(out.Sides, o)
		}
		l.Pieces = append(l.Pieces, out)
	}
	for _, c := range h.Corners {
		l.Corners = append(l.Corners, at([2]float64{c.X, c.Y}))
	}
	for _, c := range h.Changing {
		l.Changing = append(l.Changing, Changing{c.Pictures[0].texture(), len(c.Pictures), c.Back, c.Ticks})
	}
	for _, o := range h.Objects {
		out := Object{Low: int(o.Low * 8), High: int(o.High * 8), Light: o.Light, Mirrored: o.Mirrored, OneSided: o.OneSided, Blocks: o.Blocks, BlocksShots: o.BlocksShots}
		place := at(o.Middle)
		if o.Kind == "flat" {
			place, out.DX, out.DY = at(o.Left), int(o.DX*8), int(o.DY*8)
			for _, f := range h.FlatPictures {
				if f.At == o.Flat {
					out.Flat = &Flat{f.part(t), int(f.Along * 16), int(f.Across * 4)}
				}
			}
		} else {
			out.DX, out.Picture = int(o.HalfWidth*8), o.Picture
		}
		out.X, out.Y = int(place.X), int(place.Y)
		l.Objects = append(l.Objects, out)
	}
	return l
}

// handBytes reads a level that is typed as text; see the end of docs/formats.md. It returns the ROM
// and where the header is.
func handBytes(t *testing.T) (read reader, bank, address int) {
	data, err := os.ReadFile(handLevel + ".txt")
	if err != nil {
		t.Fatal(err)
	}
	image := rom.New(0, 64)
	at, first := 0, -1
	for _, line := range strings.Split(string(data), "\n") {
		line, _, _ = strings.Cut(line, ";")
		for _, f := range strings.Fields(line) {
			if place, ok := strings.CutPrefix(f, "@"); ok {
				b, a, _ := strings.Cut(place, ":")
				bank, err1 := strconv.ParseUint(b, 16, 6)
				address, err2 := strconv.ParseUint(a, 16, 16)
				if err1 != nil || err2 != nil {
					t.Fatalf("%s is no place", f)
				}
				if at = int(bank)<<15 | int(address)&0x7FFF; first < 0 {
					first = at
				}
				continue
			}
			v, err := strconv.ParseUint(f, 16, 8)
			if err != nil {
				t.Fatal(err)
			}
			image.Data[at] = byte(v)
			at++
		}
	}
	return of(image), first >> 15, 0x8000 | first&0x7FFF
}

func TestWriteHand(t *testing.T) {
	l := readHand(t)
	if len(l.Rooms) != 6 || len(l.Pieces) != 7 || len(l.Objects) != 3 || len(l.Corners) != 2 || len(l.Changing) != 2 {
		t.Fatalf("hand.json was not understood: %d rooms, %d pieces", len(l.Rooms), len(l.Pieces))
	}
	compare(t, written(t, l), lines(handBytes(t)))
}
