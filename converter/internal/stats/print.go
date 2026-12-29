// SPDX-License-Identifier: GPL-2.0-or-later

package stats

import (
	"bufio"
	"fmt"
	"io"
	"slices"
	"strings"

	"slipway/internal/build"
	"slipway/internal/level"
)

const (
	first = 31 // width of the first column
	wide  = 6  // of the others
)

// line writes a line of a table: a number for each level, and all of them together.
func (r *Report) line(out io.Writer, what string, text func(int) string, value func(*Level) int) {
	fmt.Fprintf(out, "%-*s", first, what)
	sum := 0
	for i := range r.Levels {
		n := value(&r.Levels[i])
		sum += n
		fmt.Fprintf(out, "%*s", wide, text(n))
	}
	fmt.Fprintf(out, "%*s\n", wide, text(sum))
}

func (r *Report) head(out io.Writer, what string) {
	fmt.Fprintf(out, "\n%-*s", first, what)
	for i := range r.Levels {
		fmt.Fprintf(out, "%*s", wide, r.Levels[i].Name)
	}
	fmt.Fprintf(out, "%*s\n", wide, "all")
}

// Print writes everything but the views.
func (r *Report) Print(out io.Writer) {
	row := func(what string, value func(*Level) int) { r.line(out, what, whole, value) }
	limited := func(what string, most int, value func(*Level) int) {
		row(fmt.Sprintf("%s (up to %d)", what, most), value)
	}

	r.head(out, "In your file")
	limited("Rooms", level.MaxRooms, func(l *Level) int { return l.Rooms })
	row("  without area", func(l *Level) int { return l.Notes.Empty })
	row("  that cannot be cut", func(l *Level) int { return l.Notes.Lost })
	row("Walls", func(l *Level) int { return l.Walls })
	row("Objects", func(l *Level) int { return l.Found })

	r.head(out, "In the engine")
	limited("Convex pieces", level.MaxPieces, func(l *Level) int { return l.Pieces })
	row("Sides of pieces", func(l *Level) int { return l.Sides })
	limited("Objects", level.MaxObjects, func(l *Level) int { return l.Objects })
	limited("Moving corners", level.MaxCorners, func(l *Level) int { return l.Corners })
	limited("Changing textures", level.MaxChanging, func(l *Level) int { return l.Changing })

	r.head(out, "Level data, KB")
	size := func(what string, value func(*level.Size) int) {
		r.line(out, what, kb, func(l *Level) int { return value(&l.Size) })
	}
	size("Rooms", func(s *level.Size) int { return s.Rooms })
	size("Planes and slopes", func(s *level.Size) int { return s.Planes + s.Slopes })
	size("Pieces", func(s *level.Size) int { return s.Pieces })
	size("Sides", func(s *level.Size) int { return s.Sides })
	size("Looks of walls", func(s *level.Size) int { return s.Looks })
	size("Objects", func(s *level.Size) int { return s.Objects })
	size("Lists of objects", func(s *level.Size) int { return s.Lists })
	size("Moving corners", func(s *level.Size) int { return s.Corners })
	size("Changing textures", func(s *level.Size) int { return s.Changing })
	size("All, with 64 bytes of header", func(s *level.Size) int { return s.Total() })

	r.printMovers(out)

	r.head(out, "Changed")
	row("Turning for ever: stand still", func(l *Level) int { return l.Notes.Endless })
	row("Blown open: start shut", func(l *Level) int { return l.Notes.Blown })
	row("  with a ceiling for their sky", func(l *Level) int { return l.Notes.Roofed })
	row("Sides with glass or a field", func(l *Level) int { return l.Notes.Panes })
	row("Sides with an unseen field", func(l *Level) int { return l.Notes.Unseen })
	row("  that a switch should remove", func(l *Level) int { return l.Notes.Unswitched })
	row("Sides with part of a picture", func(l *Level) int { return l.Notes.Cropped() })
	row("Wall parts without a picture", func(l *Level) int { return l.Notes.NoPicture() })
	row("Walls within a room: left out", func(l *Level) int { return l.Notes.Fences })

	r.head(out, "Objects left out")
	row("Only the game sees them", func(l *Level) int { return l.Notes.Hidden })
	row("Flat on the floor", func(l *Level) int { return l.Notes.OnFloor })
	row("Outside of all rooms", func(l *Level) int { return l.Notes.Outside })

	fmt.Fprintf(out, "\nTextures of walls: %d kept, with all pictures of animations. %d more are shown\n"+
		"by a similar one, on %d.%d%% of all wall.\n", r.Walls, r.Replaced, r.ReplacedPart/10, r.ReplacedPart%10)
	fmt.Fprintf(out, "Textures of objects: %d, with %d pictures.\n", r.Objects, r.Pictures)
	r.printROM(out)
}

func whole(n int) string { return fmt.Sprint(n) }

// printMovers tells how many things move their walls, and how many are stuck.
func (r *Report) printMovers(out io.Writer) {
	kinds := map[string]bool{}
	for _, l := range r.Levels {
		for _, list := range []map[string]int{l.Notes.Moves, l.Notes.Stuck} {
			for kind := range list {
				kinds[kind] = true
			}
		}
	}
	names := make([]string, 0, len(kinds))
	for kind := range kinds {
		names = append(names, kind)
	}
	slices.Sort(names)
	r.head(out, "Moving walls: work, stuck")
	line := func(what string, value func(map[string]int) int) {
		row := func(l *Level) int { return value(l.Notes.Moves)<<16 | value(l.Notes.Stuck) }
		r.line(out, what, func(n int) string { return fmt.Sprintf("%d,%d", n>>16, n&0xFFFF) }, row)
	}
	for _, kind := range names {
		line(strings.ToUpper(kind[:1])+kind[1:], func(list map[string]int) int { return list[kind] })
	}
	line("All", func(list map[string]int) (n int) {
		for _, v := range list {
			n += v
		}
		return n
	})
	fmt.Fprintln(out, "Where one is stuck, the ceiling or floor moves instead. Halves of a door count.")
	for _, l := range r.Levels {
		if len(l.Notes.StuckRooms) == 0 {
			continue
		}
		line := l.Name + ", stuck in the rooms"
		for i, room := range l.Notes.StuckRooms {
			if i > 0 {
				line += ","
			}
			next := fmt.Sprintf(" %d", room)
			if len(line)+len(next) >= 79 {
				fmt.Fprintln(out, line)
				line = "     "
			}
			line += next
		}
		fmt.Fprintln(out, line)
	}
}

// Sizes in the ROM table of docs/m3-plan.md that the converter does not know yet, in KB.
const (
	half   = 2048 // each part
	engine = 160
)

type later struct {
	what string
	size int
}

var (
	sharedLater = []later{{"Broken and switched looks", 64}, {"Enemies and boss", 320}}
	extraLater  = []later{{"Effects and speech", 1024}, {"Weapons", 144}, {"Music", 80},
		{"Scripts, object lists, text", 160}, {"Screens and menus", 64}}
)

// printROM compares sizes with what is set aside for them.
func (r *Report) printROM(out io.Writer) {
	left := 0
	begin := func(what string) {
		left = half
		fmt.Fprintf(out, "\n%-*s%8s%8s%8s\n", first, what, "used", "of", "left")
	}
	known := func(what string, bytes, most int) {
		rest := kb(max(0, most-bytes))
		if bytes > most {
			rest = "-" + kb(bytes-most)
		}
		fmt.Fprintf(out, "%-*s%8s%8d%8s\n", first, what, kb(bytes), most>>10, rest)
		left -= most >> 10
	}
	unknown := func(why string, list ...later) {
		for _, v := range list {
			fmt.Fprintf(out, "%-*s%8s%8d%8s  %s\n", first, v.what, "?", v.size, "?", why)
			left -= v.size
		}
	}
	free := func() { fmt.Fprintf(out, "%-*s%8s%8d\n", first, "Free", "", left) }

	begin("ROM, shared part, KB")
	known("Textures of walls", r.Walls*textureKB<<10, build.WallTextures*textureKB<<10)
	known("Textures of placed objects", r.Objects*textureKB<<10, build.ObjectTextures*textureKB<<10)
	known("Level geometry", r.Geometry, build.LevelBytes)
	unknown("not converted yet", sharedLater...)
	unknown("not from your file", later{"Engine and tables", engine})
	free()
	begin("ROM, extra part, KB")
	unknown("not converted yet", extraLater...)
	free()
	fmt.Fprintf(out, "The engine's tables will hold %s KB for the pictures of objects.\n", kb(r.Table))
}

// Widths of the columns that tell about views: 95% and most of each value, then the shares.
var (
	valueWide = [limits][2]int{{4, 4}, {5, 5}, {4, 4}, {4, 4}}
	shareWide = [limits + 1]int{7, 5, 7, 5, 5}
)

// PrintViews looks into the levels and writes what that takes. It empties the buffer after each line about
// a level, because the next one can take long.
func PrintViews(out *bufio.Writer, e *build.Episode, count int) {
	fmt.Fprintf(out, `
Views from %d places in each level, picked at random wherever someone can
stand, also where no player gets. First with the doors as they are at the start,
then from as many with all doors open: more than a player ever sees at once.
Pieces: how many are entered. List: bytes of the draw list. Things: objects and
see-through walls, which are drawn last; columns: those of all things together.
95%%: as much or less in 95%% of the views.

`, count)
	fmt.Fprintf(out, "%-15s%8s%10s%8s%8s   %% of views over a limit\n", "", "pieces", "list", "things", "columns")
	fmt.Fprintf(out, "%-15s", "")
	for _, w := range valueWide {
		fmt.Fprintf(out, "%*s%*s", w[0], "95%", w[1], "max")
	}
	for k, what := range []string{"pieces", "list", "things", "col.", "any"} {
		fmt.Fprintf(out, "%*s", shareWide[k], what)
	}
	fmt.Fprintf(out, "\n%-15s%8d%10d%8d%8d\n", "limit", Limits[Pieces], Limits[List], Limits[Things], Limits[Columns])
	var over []*Group
	Look(e, count, func(g *Group) {
		fmt.Fprintf(out, "%-15s", g.name(e))
		for k, w := range valueWide {
			fmt.Fprintf(out, "%*d%*d", w[0], g.Usual[k], w[1], g.Most[k])
		}
		for k, n := range append(g.Over[:], g.Any) {
			fmt.Fprintf(out, "%*s", shareWide[k], share(n, g.Count))
		}
		fmt.Fprintln(out)
		out.Flush()
		if g.Any > 0 {
			over = append(over, g)
		}
	})
	if over == nil {
		return
	}
	fmt.Fprintf(out, `
Views over a limit. Where: numbers of the room and of the piece, x, y and z in
1/2,048 unit, angle in 1/65,536 of a turn. Out: how many things are left out.

%-15s%5s%6s%9s%9s%9s%6s%4s  over
`, "", "room", "piece", "x", "y", "z", "angle", "out")
	for _, g := range over {
		for _, p := range g.Places {
			fmt.Fprintf(out, "%-15s%5d%6d%9d%9d%9d%6d%4d  %s\n", g.name(e), p.Room, p.Piece, p.X, p.Y, p.Z, p.Angle, p.LeftOut, p.reached())
		}
	}
}

func (g *Group) name(e *build.Episode) string {
	doors := "start"
	if g.Open {
		doors = "open"
	}
	return fmt.Sprintf("%s %s %s", levelName(e, g.Level), g.Shape, doors)
}

// reached names the limits that a view goes over.
func (c *Cost) reached() string {
	var out []string
	for k, over := range c.Over {
		if over {
			out = append(out, limitNames[k])
		}
	}
	return strings.Join(out, ", ")
}

// share is a part in percent, in at most 4 letters.
func share(n, of int) string {
	if of == 0 {
		return "-"
	}
	percent := 100 * float64(n) / float64(of)
	switch {
	case n == of:
		return "100"
	case percent >= 9.995:
		return fmt.Sprintf("%.1f", min(percent, 99.9))
	}
	return fmt.Sprintf("%.2f", percent)
}
