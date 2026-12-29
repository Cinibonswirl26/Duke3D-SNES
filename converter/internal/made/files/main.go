// SPDX-License-Identifier: GPL-2.0-or-later

// Files makes a game file by rules, converts its levels, and writes both for tests/unit/test_levels.py.
//
//	files FOLDER [FILE.GRP]
//
// The folder gets
//
//	made.grp    the game file; left out if another one is given to convert
//	rom.bin     the 2 MB that the GSU can read, with nothing but textures, pictures and levels
//	index.json  where they lie in it, the colours, and what the converter had to change
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"slipway/internal/build"
	"slipway/internal/made"
	"slipway/internal/pictures"
	"slipway/internal/rom"
)

const banks = 64 // that the GSU can read

type place struct{ Bank, Address int }

type level struct {
	Name string
	place
	Notes              *build.Notes
	Cropped, NoPicture int // textures cut to fit a short wall, and walls whose picture is missing
}

type index struct {
	Levels    []level
	Pictures  place // the table of pictures
	Count     int   // of pictures in it
	Textures  int   // number of the first bank of textures
	Kept      int   // textures of walls
	Replaced  int   // textures of walls that are shown by others
	Ramps     *pictures.Ramps
	WallLimit int
}

func at(p rom.Pointer) place { return place{int(p.Bank), int(p.Address)} }

func run() error {
	if len(os.Args) != 2 && len(os.Args) != 3 {
		return fmt.Errorf("usage: files FOLDER [FILE.GRP]")
	}
	folder, names := os.Args[1], build.FirstEpisode
	write := func(name string, data []byte) error { return os.WriteFile(filepath.Join(folder, name), data, 0o644) }
	var data []byte
	var err error
	if len(os.Args) == 3 {
		data, err = os.ReadFile(os.Args[2])
	} else {
		levels := made.Levels()
		data, names = made.GRP(levels...), names[:len(levels)]
		err = write("made.grp", data)
	}
	if err != nil {
		return err
	}
	e, err := build.Convert(data, names)
	if err != nil {
		return err
	}

	image := make([]byte, build.FirstTexture*rom.BankSize)
	image = append(image, e.Store.Data()...)
	first := len(image) / rom.BankSize
	rest := rom.New(first, banks-first)
	table := e.Store.Table(build.FirstTexture)
	out := index{Count: len(table) / 8, Textures: build.FirstTexture, Ramps: e.Store.Ramps, WallLimit: build.WallTextures}
	out.Kept, _ = e.Store.Textures()
	out.Replaced, _ = e.Store.Replaced()
	if len(table) > 0 {
		p, err := rest.Reserve(len(table))
		if err != nil {
			return err
		}
		rest.Put(p, table)
		out.Pictures = at(p)
	}
	for i, l := range e.Levels {
		p, _, err := l.Write(rest)
		if err != nil {
			return err
		}
		out.Levels = append(out.Levels, level{e.Names[i], at(p), e.Notes[i], e.Notes[i].Cropped(), e.Notes[i].NoPicture()})
	}
	text, err := json.MarshalIndent(out, "", " ")
	if err != nil {
		return err
	}
	if err := write("rom.bin", append(image, rest.Data...)); err != nil {
		return err
	}
	return write("index.json", append(text, '\n'))
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
