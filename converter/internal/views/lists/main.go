// SPDX-License-Identifier: GPL-2.0-or-later

// Lists writes draw lists of random views of the levels in a GRP file, for tests/emu/test_walk.py.
//
//	lists FILE.GRP tall|wide COUNT SEED LEVEL...
//
// For each view: the row of the horizon counted from 1, the number of words of its list, the work that
// it took and that its picture takes (11 and 15 numbers of 32 bits), then the list, 16 bits each. Every
// other view has all doors open.
package main

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"os"
	"strconv"

	"slipway/internal/build"
	"slipway/internal/spec"
	"slipway/internal/views"
)

func run() error {
	if len(os.Args) < 6 {
		return fmt.Errorf("usage: lists FILE.GRP tall|wide COUNT SEED LEVEL...")
	}
	data, err := os.ReadFile(os.Args[1])
	if err != nil {
		return err
	}
	view, err := spec.WalkView(os.Args[2])
	if err != nil {
		return err
	}
	count, err := strconv.Atoi(os.Args[3])
	if err != nil {
		return err
	}
	seed, err := strconv.ParseInt(os.Args[4], 10, 64)
	if err != nil {
		return err
	}
	episode, err := build.Convert(data, os.Args[5:])
	if err != nil {
		return err
	}
	images := views.Images(episode)
	out := bufio.NewWriter(os.Stdout)
	black := make([]byte, 0x8000)
	for _, l := range episode.Levels {
		for k, v := range []*spec.Walker{{View: view, Level: l, Images: images}, {View: view, Level: views.Opened(l), Images: images}} {
			places := views.NewPlaces(v.Level, seed)
			for range (count + 1 - k) / 2 {
				cam := places.Next(view)
				picture := spec.NewPicture(view, func(int) []byte { return black })
				v.Walk(picture, cam)
				words := spec.Pack(v.List)
				for _, part := range []any{uint16(cam.Horizon), uint16(len(words)), small(v.Work), small(picture.Counts), words} {
					if err := binary.Write(out, binary.LittleEndian, part); err != nil {
						return err
					}
				}
			}
		}
	}
	return out.Flush()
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
