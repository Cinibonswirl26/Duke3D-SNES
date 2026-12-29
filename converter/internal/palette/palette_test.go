// SPDX-License-Identifier: GPL-2.0-or-later
package palette

import (
	"reflect"
	"testing"

	"slipway/internal/damage"
)

func sample() *Palette {
	p := &Palette{Shades: make([][256]uint8, 3)}
	for i := range 256 {
		p.Colours[i] = [3]uint8{uint8(i / 4), uint8(i % 64), 63}
		for s := range p.Shades {
			p.Shades[s][i] = uint8(i / (s + 1))
		}
	}
	return p
}

func TestRead(t *testing.T) {
	p, err := Read(sample().Write())
	if err != nil || !reflect.DeepEqual(p, sample()) {
		t.Errorf("written and read again, the palette differs (%v)", err)
	}
	for _, n := range []int{0, 767, 769, 770 + 3*256 - 1} {
		if _, err := Read(sample().Write()[:n]); err == nil {
			t.Errorf("no error after %d bytes", n)
		}
	}
}

func TestReadSwaps(t *testing.T) {
	data := append([]byte{2, 7}, make([]byte, 256)...)
	data = append(append(data, 9), make([]byte, 256)...)
	data[2+5] = 77
	swaps, err := ReadSwaps(data)
	if err != nil || len(swaps) != 2 || swaps[7][5] != 77 || swaps[9] == nil {
		t.Errorf("read %d swaps, %v", len(swaps), err)
	}
	if _, err := ReadSwaps(data[:300]); err == nil {
		t.Error("no error when a swap is cut off")
	}
}

func TestDamaged(t *testing.T) {
	data := sample().Write()[:2000]
	damage.Run(t, data, func(b []byte) { Read(b); ReadSwaps(b) })
}

func FuzzRead(f *testing.F) {
	f.Add(sample().Write()[:2000])
	f.Fuzz(func(t *testing.T, b []byte) { Read(b); ReadSwaps(b) })
}
