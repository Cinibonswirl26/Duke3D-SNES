// SPDX-License-Identifier: GPL-2.0-or-later

package build

import (
	"testing"

	"slipway/internal/art"
	"slipway/internal/grp"
	"slipway/internal/made"
	"slipway/internal/mapv7"
	"slipway/internal/palette"
	"slipway/internal/pictures"
)

// TestFlatRegion checks that a flat picture shows its own part of the texture up to 1/4 texel from
// each edge, whichever way round it hangs.
func TestFlatRegion(t *testing.T) {
	archive, err := grp.Read(made.GRP())
	if err != nil {
		t.Fatal(err)
	}
	tiles, err := art.ReadAll(archive)
	if err != nil {
		t.Fatal(err)
	}
	p, err := palette.Read(archive.Get("PALETTE.DAT"))
	if err != nil {
		t.Fatal(err)
	}
	store := pictures.NewStore(tiles, p, nil)
	b := &builder{store: store}
	for round := range 2 {
		seen := map[[3]int]bool{}
		for _, picture := range []int16{made.Poster, made.Tall, made.Odd, made.Tiny, made.Crate, made.Swinging, made.Lamp} {
			tile := store.Tile(int(picture))
			w, h := min(tile.W, pictures.ObjectSide), min(tile.H, pictures.ObjectSide)
			for _, stat := range []uint16{0, mapv7.SpriteMirrored, mapv7.SpriteFlipped, mapv7.SpriteMirrored | mapv7.SpriteFlipped} {
				tall := 8 * max(h, 2*h-1) // 1/8 unit: between 1/2 and 1 texel per unit
				f := b.flat(&mapv7.Sprite{Pic: picture, Stat: stat}, w, h, 0, 4*w, tall)
				r := store.Object(int(picture), 0, w, h)
				if round == 0 {
					continue
				}
				bank, slot := pictures.At(r.Place, 0)
				seen[[3]int{int(r.Place), r.Column, r.Row}] = true
				// in 1/4 texel
				from, to := f.Across, f.Across+f.Along/4
				if f.Along%4 != 0 || (from > to) != (stat&mapv7.SpriteMirrored != 0) {
					t.Errorf("picture %d, %d: along is %d", picture, stat, f.Along)
				}
				top, bottom := f.Down, f.Down+(tall*f.Scale+1<<14)>>15
				if f.Flipped != (stat&mapv7.SpriteFlipped != 0) {
					t.Errorf("picture %d, %d: flipped is %v", picture, stat, f.Flipped)
				} else if f.Flipped {
					top, bottom = 4*pictures.Side-bottom, 4*pictures.Side-top
				}
				got := [6]int{f.Texture.Bank, f.Texture.Slot, min(from, to), max(from, to), top, bottom}
				if want := [6]int{bank, slot, 4*r.Column + 1, 4*(r.Column+w) - 1, 4*r.Row + 1, 4*(r.Row+h) - 1}; got != want {
					t.Errorf("picture %d, %d: bank, slot, columns and rows are %d, want %d", picture, stat, got, want)
				}
			}
		}
		if round == 0 {
			store.Arrange(0)
		} else if len(seen) < 5 {
			t.Errorf("only %d places", len(seen))
		}
	}
}
