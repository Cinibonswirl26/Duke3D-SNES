// SPDX-License-Identifier: GPL-2.0-or-later

// Command drawlists draws lists for tests/emu/test_go.py, which compares the pictures with those of
// the Python model.
//
//	drawlists SHAPE TABLES ROM < lists > pictures
//
// A list is the row of the horizon, the number of words, and the words (u16 each). For each list
// it writes the pixels, and then how often walls and floors drew each of them.
package main

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"io"
	"os"

	"slipway/internal/spec"
)

func run() error {
	tables, err := os.ReadFile(os.Args[2])
	if err != nil {
		return err
	}
	rom, err := os.ReadFile(os.Args[3])
	if err != nil {
		return err
	}
	view, err := spec.NewView(os.Args[1], tables)
	if err != nil {
		return err
	}
	picture := spec.NewPicture(view, func(n int) []byte { return rom[n<<15 : (n+1)<<15] })
	in, out := bufio.NewReader(os.Stdin), bufio.NewWriter(os.Stdout)
	for {
		var head [2]uint16
		if err := binary.Read(in, binary.LittleEndian, &head); err == io.EOF {
			return out.Flush()
		} else if err != nil {
			return err
		}
		words := make([]uint16, head[1])
		if err := binary.Read(in, binary.LittleEndian, words); err != nil {
			return err
		}
		list, err := spec.Parse(words)
		if err != nil {
			return err
		}
		if head[0] > 127 {
			return fmt.Errorf("the horizon cannot be at row %d", head[0]+1)
		}
		picture.Draw(int(head[0]), list)
		out.Write(picture.Pixels)
		out.Write(picture.Painted)
	}
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
