// SPDX-License-Identifier: GPL-2.0-or-later
package grp

import (
	"reflect"
	"testing"

	"slipway/internal/damage"
)

func sample() []byte {
	return Write([]File{{"ONE.TXT", []byte("abc")}, {"TWELVE12.TXT", nil}, {"ONE.TXT", []byte("second")}, {"LAST.BIN", make([]byte, 40)}})
}

func TestRead(t *testing.T) {
	a, err := Read(sample())
	if err != nil {
		t.Fatal(err)
	}
	if got := string(a.Get("one.txt")); got != "abc" {
		t.Errorf("ONE.TXT holds %q", got)
	}
	if a.Get("TWELVE12.TXT") == nil || a.Get("NONE") != nil || len(a.Get("LAST.BIN")) != 40 {
		t.Error("a file is missing, or there is one too many")
	}
	if got := Write(a.Files); !reflect.DeepEqual(got, sample()) {
		t.Error("written again, the archive differs")
	}
}

func TestCutOff(t *testing.T) {
	good := sample()
	for n := range good {
		if _, err := Read(good[:n]); err == nil {
			t.Fatalf("no error after %d of %d bytes", n, len(good))
		}
	}
}

func TestDamaged(t *testing.T) { damage.Run(t, sample(), func(b []byte) { Read(b) }) }

func FuzzRead(f *testing.F) {
	f.Add(sample())
	f.Fuzz(func(t *testing.T, b []byte) { Read(b) })
}
