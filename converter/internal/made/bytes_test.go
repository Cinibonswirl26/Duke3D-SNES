// SPDX-License-Identifier: GPL-2.0-or-later

package made_test

import (
	"bytes"
	"crypto/sha256"
	"flag"
	"fmt"
	"os"
	"strings"
	"testing"

	"slipway/internal/build"
	"slipway/internal/made"
	"slipway/internal/rom"
)

var update = flag.Bool("update", false, "store the hashes of this run")

const (
	hashes = "testdata/hashes.txt"
	renew  = "go test ./internal/made -run SameBytes -update"
	banks  = 24 // more than any level needs
)

// what converts the made levels and returns a line for each part of the result, with its hash.
func what(t *testing.T) []string {
	var out []string
	add := func(name string, size int, data []byte) {
		out = append(out, fmt.Sprintf("%-15s %9d %x", name, size, sha256.Sum256(data)))
	}
	levels := made.Levels()
	file := made.GRP(levels...)
	add("game file", len(file), file)
	var names []string
	for i := range levels {
		names = append(names, fmt.Sprintf("E1L%d.MAP", i+1))
	}
	e, err := build.Convert(file, names)
	if err != nil {
		t.Fatal(err)
	}
	for i, l := range e.Levels {
		image := rom.New(build.FirstTexture, banks)
		header, size, err := l.Write(image)
		if err != nil {
			t.Fatal(err)
		}
		if image.Used() == 0 {
			t.Fatalf("level %d is empty", i+1)
		}
		all := append(image.Data, header.Bank, byte(header.Address), byte(header.Address>>8))
		add(fmt.Sprintf("level %d", i+1), size.Total(), all)
	}
	pictures, table := e.Store.Data(), e.Store.Table(build.FirstTexture)
	add("picture banks", len(pictures), pictures)
	add("picture table", len(table), table)
	ramps := fmt.Append(nil, *e.Store.Ramps)
	add("colours", len(ramps), ramps)
	return out
}

// TestSameBytes compares what the converter makes with what it made before, perhaps on another kind
// of computer. If a change is meant to change it, store the new hashes with the command in renew.
func TestSameBytes(t *testing.T) {
	got := what(t)
	// Go visits maps in another order each time
	for i, line := range what(t) {
		if line != got[i] {
			t.Errorf("two runs differ:\n%s\n%s", got[i], line)
		}
	}
	text := "# Made by: " + renew + "\n# part, bytes, SHA-256\n" + strings.Join(got, "\n") + "\n"
	if *update {
		if t.Failed() {
			t.Fatal("not stored")
		}
		if err := os.WriteFile(hashes, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	data, err := os.ReadFile(hashes)
	if err != nil {
		t.Fatal(err)
	}
	// Git can store the file with other line ends on Windows.
	want := strings.Split(string(bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))), "\n")
	for i, line := range strings.Split(text, "\n") {
		if i >= len(want) || line != want[i] {
			t.Errorf("not as stored: %s", line)
		}
	}
	if n := strings.Count(text, "\n") + 1; len(want) != n {
		t.Errorf("%d lines are stored, not %d", len(want), n)
	}
	if t.Failed() {
		t.Log("if the data was meant to change, run in converter/: " + renew)
	}
}
