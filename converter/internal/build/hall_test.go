// SPDX-License-Identifier: GPL-2.0-or-later

package build

import (
	"testing"

	"slipway/internal/made"
	"slipway/internal/mapv7"
)

// A made level for one test only.

func convertHall(t *testing.T, fill func(m *made.Maker)) *converted {
	t.Helper()
	m := &made.Maker{}
	fill(m)
	return convertMap(t, m.Map())
}

func convertMap(t *testing.T, m *mapv7.Map) *converted {
	t.Helper()
	out := convertLevels(m)
	if out.err != nil {
		t.Fatal(out.err)
	}
	return &out.levels[0]
}

// hall is a large room in which the level starts, near its last corner.
func hall(m *made.Maker) *made.Room {
	r := m.Room(-14336, 0, made.Rectangle(0, 0, 8192, 8192)...)
	m.Begin(r, 7000, 7000, 0)
	return r
}

// slab is a lower room with a tag in the middle of another one.
func slab(m *made.Maker, in *made.Room, tag int16, outline []made.Point) *made.Room {
	in.Hole(made.Reversed(outline)...)
	r := m.Room(-8192, 0, outline...)
	r.LoTag = tag
	return r
}
