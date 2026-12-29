// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"slipway/internal/build"
	"slipway/internal/grp"
	"slipway/internal/made"
	"slipway/internal/mapv7"
)

// row makes a level of rooms in a row, 128 units long and wide, with a crate in each. with adds to it.
func row(rooms int, with func(m *made.Maker, r []*made.Room)) *mapv7.Map {
	m := &made.Maker{}
	for n := range int32(rooms) {
		m.Room(-16384, 0, made.Rectangle(2048*n, 0, 2048*n+2048, 2048)...)
	}
	for n, r := range m.Rooms {
		m.Object(r, int32(2048*n+1500), 1500, 0, made.Crate)
	}
	if with != nil {
		with(m, m.Rooms)
	}
	m.Start = mapv7.Header{X: 512, Y: 512, Z: -38 * 256}
	return m.Map()
}

// The numbers on rooms and effects are in docs/input-formats.md and the guides that it names.
func levels() []*mapv7.Map {
	const across, east, west = 1024, 1, 3 // a place in the middle of a room, and its sides
	return []*mapv7.Map{
		row(2, nil),
		row(3, func(m *made.Maker, r []*made.Room) { // a pane of glass, a field that is not drawn
			for _, w := range []*mapv7.Wall{&r[0].Outlines[0][east], &r[1].Outlines[0][west]} {
				w.Stat, w.OverPic = mapv7.WallSeeThrough, made.Glass
			}
			w := &r[1].Outlines[0][east]
			w.OverPic, w.LoTag = made.UnseenField, 7
		}),
		row(4, func(m *made.Maker, r []*made.Room) { // a sliding door
			r[1].LoTag = 25
			m.Effect(r[1], 2048+across, across, 0, 15, 1)
		}),
		row(5, func(m *made.Maker, r []*made.Room) { // one that would go farther than there is room
			r[1].LoTag = 25
			m.Effect(r[1], 2048+across, across, 0, 15, 1)
			m.Object(r[1], 2048+across, across, 0, 10).LoTag = 4096
		}),
		row(6, func(m *made.Maker, r []*made.Room) { // a room that turns, one with a sky that is blown open
			m.Effect(r[2], 2*2048+across, across, 0, 0, 5)
			m.Effect(r[3], 3*2048+across, across, 0, 1, 5)
			m.Effect(r[4], 4*2048+across, across, 0, 13, 0)
			r[4].CeilingStat = mapv7.Parallax
		}),
		row(7, func(m *made.Maker, r []*made.Room) { // objects that are left out
			m.Object(r[2], 2*2048+across, across, 0, made.Crate).Stat = mapv7.SpriteOnFloor
			m.Object(r[3], 5*2048+across, across, 0, made.Crate)
			m.Object(r[4], 4*2048+across, across, 0, made.Crate).Stat = mapv7.SpriteInvisible
		}),
	}
}

// save writes a file that is gone after the test.
func save(t *testing.T, data []byte) string {
	t.Helper()
	name := filepath.Join(t.TempDir(), "made.grp")
	if err := os.WriteFile(name, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return name
}

func call(args ...string) (code int, out, errs string) {
	var a, b strings.Builder
	code = run(args, &a, &b)
	return code, a.String(), b.String()
}

// table returns the cells of the lines between a heading and the next empty line, by their labels.
func table(t *testing.T, out, heading string) map[string][]string {
	t.Helper()
	cells, inside := map[string][]string{}, false
	for _, line := range strings.Split(out, "\n") {
		if line == "" {
			inside = false
		}
		if inside && len(line) > 31 {
			cells[strings.TrimSpace(line[:31])] = strings.Fields(line[31:])
		}
		inside = inside || strings.HasPrefix(line, heading)
	}
	if len(cells) == 0 {
		t.Fatalf("there is no table %q", heading)
	}
	return cells
}

func TestNumbers(t *testing.T) {
	data := made.GRP(levels()...)
	code, out, errs := call("stats", "-views", "20", save(t, data))
	if code != 0 || errs != "" {
		t.Fatalf("exit code %d, %s", code, errs)
	}
	for heading, lines := range map[string]map[string]string{
		"In your file": {
			"Rooms (up to 640)":  "2 3 4 5 6 7 27",
			"without area":       "0 0 0 0 0 0 0",
			"that cannot be cut": "0 0 0 0 0 0 0",
			"Walls":              "8 12 16 20 24 28 108",
			"Objects":            "2 3 5 7 9 10 36",
		},
		"In the engine": {
			"Convex pieces (up to 2047)":    "2 3 4 5 6 7 27",
			"Sides of pieces":               "8 12 16 20 24 28 108",
			"Objects (up to 2047)":          "2 3 4 5 6 7 27",
			"Moving corners (up to 256)":    "0 0 4 0 0 0 4",
			"Changing textures (up to 256)": "0 1 0 0 0 0 1",
		},
		"Level data, KB": { // 8, 8, 48 and 16 bytes a room, rounded up to 0.1 KB
			"Rooms":   "0.1 0.1 0.1 0.1 0.1 0.1 0.3",
			"Pieces":  "0.1 0.1 0.1 0.1 0.1 0.1 0.3",
			"Sides":   "0.1 0.2 0.2 0.3 0.3 0.4 1.3",
			"Objects": "0.1 0.1 0.1 0.1 0.1 0.2 0.5",
		},
		"Moving walls": {
			"Sliding door": "0,0 0,0 1,0 0,1 0,0 0,0 1,1",
			"All":          "0,0 0,0 1,0 0,1 0,0 0,0 1,1",
		},
		"Changed": {
			"Turning for ever: stand still": "0 0 0 0 1 0 1",
			"Blown open: start shut":        "0 0 0 0 1 0 1",
			"with a ceiling for their sky":  "0 0 0 0 1 0 1",
			"Sides with glass or a field":   "0 2 0 0 0 0 2",
			"Sides with an unseen field":    "0 1 0 0 0 0 1",
			"that a switch should remove":   "0 1 0 0 0 0 1",
			"Wall parts without a picture":  "0 0 0 0 0 0 0",
		},
		"Objects left out": {
			"Only the game sees them": "0 0 1 2 3 1 7",
			"Flat on the floor":       "0 0 0 0 0 1 1",
			"Outside of all rooms":    "0 0 0 0 0 1 1",
		},
		"ROM, shared part, KB": { // bricks and glass; crates
			"Textures of walls":          "8.0 896 888.0",
			"Textures of placed objects": "4.0 176 172.0",
			"Enemies and boss":           "? 320 ? not converted yet",
			"Free":                       "48",
		},
		"ROM, extra part, KB": {"Weapons": "? 144 ? not converted yet", "Free": "576"},
	} {
		got := table(t, out, heading)
		for label, want := range lines {
			if text := strings.Join(got[label], " "); text != want {
				t.Errorf("%s, %s: %s, not %s", heading, label, text, want)
			}
		}
	}
	// All parts of a level, and all levels, add up to what the ROM table says.
	size, rom := table(t, out, "Level data, KB")["All, with 64 bytes of header"], table(t, out, "ROM, shared part, KB")["Level geometry"]
	if len(size) != 7 || len(rom) != 3 || size[6] != rom[0] || rom[1] != "384" {
		t.Errorf("the levels take %v, and in the ROM %v", size, rom)
	}
	if n := len(regexp.MustCompile(`(?m)^E1L[1-6] (tall|wide) (start|open) `).FindAllString(out, -1)); n != 24 {
		t.Errorf("%d lines about views, not 24", n)
	}
	for _, text := range []string{
		"It has " + strconv.Itoa(len(data)) + " bytes and holds 14 files.",
		"Textures of walls: 2 kept",
		"Textures of objects: 1, with 1 pictures.",
	} {
		if !strings.Contains(out, text) {
			t.Errorf("%q is missing", text)
		}
	}
	for i, line := range strings.Split(usage+out, "\n") {
		if len(line) > 80 {
			t.Errorf("line %d is %d wide", i+1, len(line))
		}
	}
}

// TestSame: two runs print the same, whatever the number of processors and the order of the arguments.
func TestSame(t *testing.T) {
	file := save(t, made.GRP(levels()...))
	_, one, _ := call("stats", "-views", "30", file)
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(1))
	if _, two, _ := call("stats", file, "-views=30"); one == "" || one != two {
		t.Error("two runs differ")
	}
}

// TestNoLeak: nothing of the file is printed but the names of the levels, which the program knows itself.
func TestNoLeak(t *testing.T) {
	const sentence = "Quartz jackdaws vex sphinxes"
	a, err := grp.Read(made.GRP(levels()...))
	if err != nil {
		t.Fatal(err)
	}
	files := append(a.Files, grp.File{Name: "SECRET.TXT", Data: []byte(sentence)})
	good := grp.Write(files)
	bad := slices.Clone(files)
	for i := range bad {
		if bad[i].Name == "E1L6.MAP" {
			bad[i].Data = append(slices.Clone(bad[i].Data[:200]), sentence...)
		}
	}
	const long = 6
	letters := regexp.MustCompile(`[a-zA-Z]`)
	for name, data := range map[string][]byte{"good": good, "bad": grp.Write(bad)} {
		_, out, errs := call("stats", "-views", "20", save(t, data))
		printed := map[string]bool{}
		for i := range len(out+errs) - long + 1 {
			if s := (out + errs)[i:][:long]; letters.MatchString(s) {
				printed[s] = true
			}
		}
		if len(printed) < 40 {
			t.Fatalf("%s: hardly anything is printed", name)
		}
		if name == "bad" {
			delete(printed, "E1L6.M")
			delete(printed, "1L6.MA")
			delete(printed, "L6.MAP")
		}
		for i := range len(data) - long + 1 {
			if printed[string(data[i:i+long])] {
				t.Errorf("%s: %q is in the file, and it is printed", name, data[i:i+long])
			}
		}
	}
}

func TestErrors(t *testing.T) {
	good := made.GRP(levels()...)
	// changed returns the game file with another content for one file, or without it if that is nil
	changed := func(name string, change func([]byte) []byte) []byte {
		a, err := grp.Read(good)
		if err != nil {
			t.Fatal(err)
		}
		var files []grp.File
		for _, f := range a.Files {
			if f.Name == name {
				f.Data = change(slices.Clone(f.Data))
			}
			if f.Data != nil {
				files = append(files, f)
			}
		}
		return grp.Write(files)
	}
	gone := func([]byte) []byte { return nil }
	half := func(b []byte) []byte { return b[:len(b)/2] }
	with := func(m *mapv7.Map) []byte {
		return changed("E1L6.MAP", func([]byte) []byte { return m.Write() })
	}
	pictures := row(1, func(m *made.Maker, r []*made.Room) {
		for i := range 180 { // with the crate, 181: at 4 on a texture, 46 are needed
			m.Object(r[0], 1024, 1024, 0, made.Patterns+int16(i))
		}
	})
	for _, c := range []struct {
		name, want string
		data       []byte
	}{
		{"empty", "this is not a GRP file", []byte{}},
		{"another kind of file", "this is not a GRP file", bytes.Repeat([]byte("no game "), 100)},
		{"cut off", "the GRP file is damaged: file ", half(good)},
		{"no levels", "the GRP file has no E1L1.MAP", made.GRP()},
		{"a level is missing", "the GRP file has no E1L4.MAP", changed("E1L4.MAP", gone)},
		{"no colours", "the GRP file has no PALETTE.DAT", changed("PALETTE.DAT", gone)},
		{"no pictures", "the GRP file holds no TILES000.ART", changed("TILES000.ART", gone)},
		{"a damaged level", "E1L2.MAP: the level is cut off in its walls", changed("E1L2.MAP", half)},
		{"another version", "E1L2.MAP: the level has version 8, but only version 7 is known",
			changed("E1L2.MAP", func(b []byte) []byte { b[0] = 8; return b })},
		{"damaged pictures", "TILES000.ART: an ART file is", changed("TILES000.ART", half)},
		{"too many rooms", "E1L6.MAP: the level does not fit the format: the number of rooms is 641, not 1 to 640", with(row(641, nil))},
		{"too many pictures", "textures of objects: 46, but there is room for 44. That is 8 KB too much", with(pictures)},
	} {
		code, out, errs := call("stats", "-views", "1", save(t, c.data))
		check(t, c.name, code, errs, c.want, "DUKE3D.GRP")
		if (out != "") != (c.name == "too many pictures") { // then the numbers tell what is so large
			t.Errorf("%s: %d bytes are printed", c.name, len(out))
		}
	}
	file := save(t, good)
	large := save(t, good)
	if err := os.Truncate(large, largest+1); err != nil { // it takes no room on the disk
		t.Fatal(err)
	}
	for _, c := range []struct {
		want string
		args []string
	}{
		{"there is no file nowhere.grp", []string{"stats", "nowhere.grp"}},
		{"is not a file", []string{"stats", t.TempDir()}},
		{"is too large to be a GRP file", []string{"stats", large}},
		{"stats needs one file", []string{"stats"}},
		{"stats needs one file", []string{"stats", file, file}},
		{"-views must not be below 0", []string{"stats", "-views", "-1", file}},
		{"-views must not be above 1000000", []string{"stats", "-views", "1000001", file}},
		{"-views must not be above 1000000", []string{"stats", "-views", "9223372036854775807", file}},
		{"for flag -views", []string{"stats", "-views", "many", file}},
		{"not defined: -fast", []string{"stats", "-fast", file}},
		{`there is no command "build"`, []string{"build", file}},
	} {
		code, out, errs := call(c.args...)
		check(t, strings.Join(c.args, " "), code, errs, c.want)
		if out != "" {
			t.Errorf("%v: something is printed", c.args)
		}
	}
}

func check(t *testing.T, name string, code int, errs string, want ...string) {
	t.Helper()
	if code != 1 {
		t.Errorf("%s: the exit code is %d", name, code)
	}
	for _, w := range want {
		if !strings.Contains(errs, w) {
			t.Errorf("%s: %q does not tell %q", name, errs, w)
		}
	}
	if !strings.HasPrefix(errs, "slipway: ") || strings.Count(errs, "\n") > 4 || strings.Contains(errs, "goroutine") {
		t.Errorf("%s: %q", name, errs)
	}
}

// TestPanic: a mistake in the program ends it with a short text.
func TestPanic(t *testing.T) {
	commands["fail"] = func(_ []string, out *bufio.Writer) error {
		fmt.Fprint(out, "what is known")
		panic("a mistake")
	}
	defer delete(commands, "fail")
	code, out, errs := call("fail")
	check(t, "a mistake", code, errs, "Please report", "a mistake, slipway/main_test.go:")
	if out != "what is known" {
		t.Errorf("%q is printed", out)
	}
}

// small takes so many bytes and no more.
type small int

func (s *small) Write(b []byte) (int, error) {
	n := min(len(b), int(*s))
	*s -= small(n)
	if n < len(b) {
		return n, errors.New("it is full")
	}
	return n, nil
}

// TestFull: if the numbers cannot be written, the program must say so.
func TestFull(t *testing.T) {
	file := save(t, made.GRP(levels()...))
	args := []string{"stats", "-views", "5", file}
	_, all, _ := call(args...)
	for _, room := range []int{0, 100, len(all) / 2, len(all) - 1, len(all)} {
		var errs strings.Builder
		left := small(room)
		code := run(args, &left, &errs)
		if room == len(all) {
			if code != 0 || errs.String() != "" {
				t.Errorf("exit code %d, %s", code, errs.String())
			}
			continue
		}
		check(t, fmt.Sprintf("room for %d of %d bytes", room, len(all)), code, errs.String(), "the text cannot be written: it is full")
	}
	var errs strings.Builder
	none := small(0)
	code := run([]string{"help"}, &none, &errs)
	check(t, "help", code, errs.String(), "the text cannot be written")
}

// TestFullDevice does the same with a file that is always full, where there is one.
func TestFullDevice(t *testing.T) {
	full, err := os.OpenFile("/dev/full", os.O_WRONLY, 0)
	if err != nil {
		t.Skip("there is no /dev/full")
	}
	defer full.Close()
	var errs strings.Builder
	code := run([]string{"stats", "-views", "0", save(t, made.GRP(levels()...))}, full, &errs)
	check(t, "/dev/full", code, errs.String(), "the text cannot be written")
}

func TestUsage(t *testing.T) {
	code, first, errs := call()
	if code != 0 || errs != "" {
		t.Errorf("exit code %d, %s", code, errs)
	}
	lines := strings.Split(first, "\n")
	if !strings.Contains(lines[0], "your own copy") || !strings.Contains(lines[1], "do not share") {
		t.Errorf("the usage begins with %q", lines[:2])
	}
	for _, args := range [][]string{{"help"}, {"-h"}, {"--help"}, {"stats", "-h"}} {
		if code, out, errs := call(args...); code != 0 || out != first || errs != "" {
			t.Errorf("%v: exit code %d, %q, %q", args, code, out, errs)
		}
	}
}

// TestRealFile runs on the player's own file, if there is one. An exit code of 0 means that everything
// is inside its budget.
func TestRealFile(t *testing.T) {
	name := os.Getenv("SLIPWAY_GRP")
	if name == "" {
		t.Skip("SLIPWAY_GRP is not set")
	}
	code, out, errs := call("stats", "-views", "100", name)
	if code != 0 || errs != "" {
		t.Fatalf("exit code %d, %s", code, errs)
	}
	if got := table(t, out, "In your file")["Rooms (up to 640)"]; len(got) != len(build.FirstEpisode)+1 || slices.Contains(got, "0") {
		t.Errorf("rooms: %v", got)
	}
}
