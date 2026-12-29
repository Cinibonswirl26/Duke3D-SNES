// SPDX-License-Identifier: GPL-2.0-or-later

// Lists looks into the levels of a game file from random places and writes what the walk makes of it,
// for tests/emu/test_walk.py and tools/forecast.py.
//
//	lists FILE.GRP tall|wide TABLES COUNT SEED [LEVEL...]
//
// TABLES is build/SHAPE/tables.bin. Without a LEVEL it takes all levels of the first episode that the
// file has. In every other view all doors are open. Animated textures show any of their pictures, and
// some panes of glass are gone.
//
// First come the number of the first bank of textures and how many there are, 32 bits each, and these
// banks. Then for each view, 32 bits each: number of the level, 1 if its doors are open, the row of the
// horizon counted from 1, the number of words of its list, 11 numbers for the work that the walk took
// (spec.Work) and 15 for that of the picture (spec.Counts). Then the list, 16 bits each, and the picture,
// a byte for each pixel.
package main

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"math/rand"
	"os"
	"strconv"

	"slipway/internal/build"
	"slipway/internal/grp"
	"slipway/internal/level"
	"slipway/internal/rom"
	"slipway/internal/spec"
	"slipway/internal/views"
)

func run() error {
	if len(os.Args) < 6 {
		return fmt.Errorf("usage: lists FILE.GRP tall|wide TABLES COUNT SEED [LEVEL...]")
	}
	data, err := os.ReadFile(os.Args[1])
	if err != nil {
		return err
	}
	tables, err := os.ReadFile(os.Args[3])
	if err != nil {
		return err
	}
	view, err := spec.NewView(os.Args[2], tables)
	if err != nil {
		return err
	}
	count, err := strconv.Atoi(os.Args[4])
	if err != nil {
		return err
	}
	seed, err := strconv.ParseInt(os.Args[5], 10, 64)
	if err != nil {
		return err
	}
	names := os.Args[6:]
	if len(names) == 0 {
		if names, err = known(data); err != nil {
			return err
		}
	}
	episode, err := build.Convert(data, names)
	if err != nil {
		return err
	}
	images := views.Images(episode)
	textures := episode.Store.Data()
	bank := func(n int) []byte {
		at := (n - build.FirstTexture) * rom.BankSize
		return textures[at : at+rom.BankSize]
	}
	out := bufio.NewWriter(os.Stdout)
	write := func(parts ...any) error {
		for _, part := range parts {
			if err := binary.Write(out, binary.LittleEndian, part); err != nil {
				return err
			}
		}
		return nil
	}
	if err := write([]uint32{build.FirstTexture, uint32(len(textures) / rom.BankSize)}, textures); err != nil {
		return err
	}
	picture := spec.NewPicture(view, bank)
	for i, l := range episode.Levels {
		for open, l := range []*level.Level{l, views.Opened(l)} {
			walker := &spec.Walker{View: view, Level: l, Images: images}
			places := views.NewPlaces(l, seed)
			rnd := rand.New(rand.NewSource(seed))
			gone := onlySeeThrough(l)
			for k := range (count + 1 - open) / 2 {
				walker.Phase, walker.Now = k, current(l, gone, rnd)
				cam := places.Next(view)
				walker.Walk(picture, cam)
				words := spec.Pack(walker.List)
				head := []uint32{uint32(i), uint32(open), uint32(cam.Horizon), uint32(len(words))}
				if err := write(head, small(walker.Work), small(picture.Counts), words, picture.Pixels); err != nil {
					return err
				}
			}
		}
	}
	return out.Flush()
}

// known returns those levels of the first episode that a game file has.
func known(data []byte) (names []string, err error) {
	archive, err := grp.Read(data)
	if err != nil {
		return nil, err
	}
	for _, name := range build.FirstEpisode {
		if archive.Get(name) != nil {
			names = append(names, name)
		}
	}
	return names, nil
}

// onlySeeThrough tells which changing textures are nowhere but in openings: only those can be gone.
func onlySeeThrough(l *level.Level) []bool {
	gone := make([]bool, len(l.Changing))
	for i := range gone {
		gone[i] = true
	}
	for _, p := range l.Pieces {
		for _, s := range p.Sides {
			for k, part := range s.Look {
				if part.Changing != level.None && k < 2 {
					gone[part.Changing] = false
				}
			}
		}
	}
	for _, o := range l.Objects {
		if o.Flat != nil && o.Flat.Changing != level.None {
			gone[o.Flat.Changing] = false
		}
	}
	return gone
}

// current picks what each changing texture shows now: one of its pictures, or nothing.
func current(l *level.Level, gone []bool, rnd *rand.Rand) []uint16 {
	now := make([]uint16, len(l.Changing))
	for i, c := range l.Changing {
		if gone[i] && rnd.Intn(4) == 0 {
			continue
		}
		slot := c.First.Bank*8 + c.First.Slot - 8 + rnd.Intn(c.Pictures)
		now[i] = uint16((8|slot&7)<<12 | slot>>3)
	}
	return now
}

// small turns a record of numbers into 32-bit ones.
func small(record any) (out []uint32) {
	for _, n := range views.Numbers(record) {
		out = append(out, uint32(n))
	}
	return out
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
