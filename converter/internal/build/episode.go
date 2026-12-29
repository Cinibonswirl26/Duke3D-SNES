// SPDX-License-Identifier: GPL-2.0-or-later

package build

import (
	"fmt"
	"sync"

	"slipway/internal/art"
	"slipway/internal/grp"
	"slipway/internal/level"
	"slipway/internal/mapv7"
	"slipway/internal/palette"
	"slipway/internal/pictures"
)

// Budgets of the ROM; see the table in docs/m3-plan.md.
const (
	WallTextures   = 224 // 4 KB each; 16 more are kept for walls that change
	ObjectTextures = 44
	LevelBytes     = 384 << 10
	FirstTexture   = 4 // bank; the final one comes with the linker
)

// Episode is what some levels of a GRP become.
type Episode struct {
	Names  []string
	Maps   []*mapv7.Map
	Levels []*level.Level
	Notes  []*Notes
	Store  *pictures.Store
}

// FirstEpisode names the levels that are converted.
var FirstEpisode = []string{"E1L1.MAP", "E1L2.MAP", "E1L3.MAP", "E1L4.MAP", "E1L5.MAP", "E1L6.MAP"}

// Convert builds levels from the bytes of a GRP.
func Convert(data []byte, names []string) (*Episode, error) {
	archive, err := grp.Read(data)
	if err != nil {
		return nil, err
	}
	file := func(name string) ([]byte, error) {
		if b := archive.Get(name); b != nil {
			return b, nil
		}
		return nil, fmt.Errorf("the GRP file has no %s", name)
	}
	tiles, err := art.ReadAll(archive)
	if err != nil {
		return nil, err
	}
	colours, err := file("PALETTE.DAT")
	if err != nil {
		return nil, err
	}
	p, err := palette.Read(colours)
	if err != nil {
		return nil, err
	}
	lookup, err := file("LOOKUP.DAT")
	if err != nil {
		return nil, err
	}
	swaps, err := palette.ReadSwaps(lookup)
	if err != nil {
		return nil, err
	}
	e := &Episode{Names: names, Store: pictures.NewStore(tiles, p, swaps)}
	for _, name := range names {
		b, err := file(name)
		if err != nil {
			return nil, err
		}
		m, err := mapv7.Read(b)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		e.Maps = append(e.Maps, m)
	}
	shapes := make([]*shape, len(e.Maps))
	var wait sync.WaitGroup
	bugs := make([]any, len(e.Maps)) // a panic must reach the caller, who may turn it into a message
	for i, m := range e.Maps {
		wait.Add(1)
		go func() {
			defer wait.Done()
			defer func() { bugs[i] = recover() }()
			shapes[i] = split(m)
		}()
	}
	wait.Wait()
	for _, bug := range bugs {
		if bug != nil {
			panic(bug)
		}
	}
	// Twice: at first the store takes note of what is needed, then everything has its place.
	for range 2 {
		e.Levels, e.Notes = nil, nil
		for i, m := range e.Maps {
			l, note, err := build(m, shapes[i], e.Store, FirstTexture)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", names[i], err)
			}
			e.Levels, e.Notes = append(e.Levels, l), append(e.Notes, note)
		}
		e.Store.Arrange(WallTextures)
	}
	return e, nil
}
