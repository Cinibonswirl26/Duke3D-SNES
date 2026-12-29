// SPDX-License-Identifier: GPL-2.0-or-later

// Command slipway reads the game file of the player's own copy of the game, on the player's own PC.
package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"slices"
	"strings"

	"slipway/internal/build"
	"slipway/internal/grp"
	"slipway/internal/stats"
)

const usage = `slipway needs the game file of your own copy of the game, usually called
DUKE3D.GRP. What it makes from it contains data of the game: do not share it.

  slipway stats FILE.GRP    print numbers about the first six levels: how large
                            they get, what is changed or left out, and which
                            views go over a limit of the engine
      -views N              look into each level from N places (1000 if you do
                            not say, at most 1000000; 0 leaves this out)
  slipway help              print this text
`

const ownFile = "slipway needs the game file of your own copy of the game, usually called DUKE3D.GRP."

// A larger file cannot be a GRP: the one of version 1.4 has 44 MB.
const largest = 1 << 30

const mostViews = 1_000_000

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

// run does what the arguments say and returns the exit code.
func run(args []string, stdout, errs io.Writer) (code int) {
	out := bufio.NewWriter(stdout)
	defer func() {
		if v := recover(); v != nil {
			out.Flush()
			fmt.Fprintf(errs, "slipway: something is wrong with this program. Please report the next line, but\n"+
				"never send your game file:\n  %s\n", stats.Caught(v))
			code = 1
		}
	}()
	err := flag.ErrHelp
	if len(args) > 0 && !slices.Contains([]string{"help", "-h", "-help", "--help"}, args[0]) {
		if command := commands[args[0]]; command != nil {
			err = command(args[1:], out)
		} else {
			err = fmt.Errorf("there is no command %q. \"slipway help\" tells which there are", args[0])
		}
	}
	if errors.Is(err, flag.ErrHelp) {
		_, err = fmt.Fprint(out, usage)
	}
	if full := out.Flush(); full != nil {
		err = fmt.Errorf("the text cannot be written: %w", full)
	}
	if err != nil {
		fmt.Fprintf(errs, "slipway: %v\n", err)
		return 1
	}
	return 0
}

var commands = map[string]func(args []string, out *bufio.Writer) error{"stats": runStats}

func runStats(args []string, out *bufio.Writer) error {
	flags := flag.NewFlagSet("stats", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	count := flags.Int("views", 1000, "")
	// The file may stand before the options, too.
	var files []string
	for rest := args; ; rest = flags.Args()[1:] {
		if err := flags.Parse(rest); err != nil {
			return err
		}
		if flags.NArg() == 0 {
			break
		}
		files = append(files, flags.Arg(0))
	}
	if len(files) != 1 {
		return fmt.Errorf("stats needs one file: slipway stats FILE.GRP\n%s", ownFile)
	}
	if *count < 0 {
		return fmt.Errorf("-views must not be below 0")
	}
	if *count > mostViews {
		return fmt.Errorf("-views must not be above %d", mostViews)
	}
	data, err := read(files[0])
	if err == nil {
		err = printStats(data, *count, out)
	}
	if err != nil {
		return fmt.Errorf("%w\n%s", err, ownFile)
	}
	return nil
}

// printStats prints what is known as early as possible: the views take the longest.
func printStats(data []byte, count int, out *bufio.Writer) error {
	archive, err := grp.Read(data)
	if err != nil {
		return err
	}
	episode, err := build.Convert(data, build.FirstEpisode)
	if err != nil {
		return err
	}
	report, err := stats.Count(episode)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Your file can be read. It has %d bytes and holds %d files.\n", len(data), len(archive.Files))
	report.Print(out)
	if err := out.Flush(); err != nil {
		return err
	}
	if count > 0 {
		stats.PrintViews(out, episode, count)
	}
	if over := report.Over(); over != nil {
		return fmt.Errorf("the levels need more than the ROM has for them:\n  %s", strings.Join(over, "\n  "))
	}
	return nil
}

func read(name string) ([]byte, error) {
	info, err := os.Stat(name)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, fmt.Errorf("there is no file %s", name)
	case err != nil:
		return nil, fmt.Errorf("the file cannot be read: %w", err)
	case !info.Mode().IsRegular():
		return nil, fmt.Errorf("%s is not a file", name)
	case info.Size() > largest:
		return nil, fmt.Errorf("%s is too large to be a GRP file", name)
	}
	data, err := os.ReadFile(name)
	if err != nil {
		return nil, fmt.Errorf("the file cannot be read: %w", err)
	}
	return data, nil
}
