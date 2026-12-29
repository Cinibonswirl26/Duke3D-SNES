// SPDX-License-Identifier: GPL-2.0-or-later

package views

import (
	"encoding/binary"
	"reflect"

	"slipway/internal/build"
	"slipway/internal/spec"
)

// Images reads the table of pictures as the engine will.
func Images(e *build.Episode) (out []spec.Image) {
	for t := e.Store.Table(build.FirstTexture); len(t) > 0; t = t[8:] {
		first := int(binary.LittleEndian.Uint16(t))
		out = append(out, spec.Image{Bank: int(t[2]), Slot: first >> 12, Column: int(t[3]), Row: first & 63,
			Columns: int(t[4]), Rows: int(t[5])})
	}
	return out
}

// Numbers returns the fields of a record that holds whole numbers only.
func Numbers(record any) (out []int) {
	v := reflect.ValueOf(record)
	for i := range v.NumField() {
		out = append(out, int(v.Field(i).Int()))
	}
	return out
}
