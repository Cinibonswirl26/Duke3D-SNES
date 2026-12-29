// SPDX-License-Identifier: GPL-2.0-or-later

// Package damage changes good files at random, to test that a reader never crashes on a bad one.
package damage

import (
	"math/rand/v2"
	"os"
	"strconv"
	"testing"
)

// Count is how many damaged inputs each reader gets: SLIPWAY_DAMAGE, or 20,000.
func Count() int {
	if n, err := strconv.Atoi(os.Getenv("SLIPWAY_DAMAGE")); err == nil {
		return n
	}
	return 20000
}

// Run feeds damaged copies of good to read, which must return and not crash.
func Run(t *testing.T, good []byte, read func([]byte)) {
	r := rand.New(rand.NewPCG(1, uint64(len(good))))
	buf := make([]byte, 0, len(good)+16)
	for i := range Count() {
		buf = append(buf[:0], good...)
		for range 1 + r.IntN(4) {
			if len(buf) == 0 {
				break
			}
			at := r.IntN(len(buf))
			if r.IntN(2) == 0 {
				at = r.IntN(min(len(buf), 64)) // the beginning holds the counts
			}
			switch r.IntN(6) {
			case 0:
				buf = buf[:at]
			case 1:
				buf[at] ^= 1 << r.IntN(8)
			case 2:
				buf[at] = byte(r.Uint32())
			case 3:
				for j := at; j < min(len(buf), at+4); j++ {
					buf[j] = [...]byte{0, 0x7F, 0x80, 0xFF}[r.IntN(4)]
				}
			case 4:
				buf = append(buf, buf[:min(len(buf), 16)]...)
			case 5:
				copy(buf[at:], buf[r.IntN(len(buf)):])
			}
		}
		func() {
			defer func() {
				if e := recover(); e != nil {
					t.Fatalf("damaged input %d: %v", i, e)
				}
			}()
			read(buf)
		}()
	}
}
