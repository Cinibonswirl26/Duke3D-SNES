// SPDX-License-Identifier: GPL-2.0-or-later

package spec

import (
	"fmt"
	"os"
	"testing"

	"slipway/internal/build"
)

// TestRealViews compares views of the player's own levels, if there are any. It prints numbers only.
func TestRealViews(t *testing.T) {
	path := os.Getenv("SLIPWAY_GRP")
	if path == "" {
		t.Skip("SLIPWAY_GRP does not name a file")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	e, err := build.Convert(data, build.FirstEpisode)
	if err != nil {
		t.Fatal(err)
	}
	for n, l := range e.Levels {
		for _, shape := range []string{"tall", "wide"} {
			views(t, fmt.Sprintf("level %d %s", n+1, shape), l, shape, 300, usual)
		}
	}
}
