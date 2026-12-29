// SPDX-License-Identifier: GPL-2.0-or-later

package made_test

import (
	"testing"

	"slipway/internal/build"
	"slipway/internal/made"
)

func TestConverts(t *testing.T) {
	levels := made.Levels()
	e, err := build.Convert(made.GRP(levels...), build.FirstEpisode[:len(levels)])
	if err != nil {
		t.Fatal(err)
	}
	for i, l := range e.Levels {
		t.Logf("level %d: %d rooms, %d pieces, %d objects, %+v", i+1, len(l.Rooms), len(l.Pieces), len(l.Objects), *e.Notes[i])
	}
}
