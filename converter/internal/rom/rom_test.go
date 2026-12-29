// SPDX-License-Identifier: GPL-2.0-or-later

package rom

import (
	"bytes"
	"math/rand/v2"
	"testing"
)

func TestReserve(t *testing.T) {
	m := New(5, 2)
	if len(m.Data) != 2*32768 || m.Used() != 0 {
		t.Fatalf("%d bytes, %d of them used", len(m.Data), m.Used())
	}
	for i, step := range []struct {
		size int
		want Pointer
		used int
	}{
		{3, Pointer{0x8000, 5}, 4}, // takes one byte more, so that the next one begins at an even address
		{1, Pointer{0x8004, 5}, 6},
		{2, Pointer{0x8006, 5}, 8},
		{32768, Pointer{0x8000, 6}, 32776}, // the first bank is too short for it
		{32760, Pointer{0x8008, 5}, 65536}, // and is filled to its last byte
	} {
		got, err := m.Reserve(step.size)
		if err != nil || got != step.want || m.Used() != step.used {
			t.Fatalf("step %d: %X, %v; %d bytes are used", i, got, err, m.Used())
		}
	}
	if p, err := m.Reserve(1); err == nil {
		t.Errorf("both banks are full, but %X is free", p)
	}
}

func TestReserveTooMuch(t *testing.T) {
	m := New(0, 3)
	if _, err := m.Reserve(BankSize + 1); err == nil {
		t.Error("something larger than a bank fits")
	}
	if m.Used() != 0 {
		t.Errorf("what does not fit takes %d bytes", m.Used())
	}
	if _, err := m.Reserve(BankSize - 1); err != nil {
		t.Error(err)
	}
	if m.Used() != BankSize {
		t.Errorf("%d bytes are used", m.Used())
	}
	if _, err := New(0, 0).Reserve(1); err == nil {
		t.Error("something fits into nothing")
	}
}

func TestPut(t *testing.T) {
	m := New(16, 3)
	m.Put(Pointer{0x8000, 16}, []byte{1, 2})
	m.Put(Pointer{0xFFFE, 17}, []byte{3, 4})
	m.Put(Pointer{0x9234, 18}, []byte{5})
	want := make([]byte, 3*32768)
	want[0], want[1] = 1, 2
	want[65534], want[65535] = 3, 4
	want[65536+0x1234] = 5
	if !bytes.Equal(m.Data, want) {
		t.Error("something lies in the wrong place")
	}
}

// Many pieces of any size: none crosses the end of a bank, touches another one, or begins at an odd address.
func TestMany(t *testing.T) {
	const first, banks = 0x3A, 6
	m, r := New(first, banks), rand.New(rand.NewPCG(1, 2))
	taken, sum := make([]byte, banks*BankSize), 0
	refused := 0
	for refused < 100 {
		size := 1 + r.IntN(2000)
		p, err := m.Reserve(size)
		if err != nil {
			refused++
			continue
		}
		at := int(p.Address) - 0x8000
		if at < 0 || at%2 != 0 || at+size > BankSize || p.Bank < first || p.Bank >= first+banks {
			t.Fatalf("%d bytes at $%02X:%04X", size, p.Bank, p.Address)
		}
		at += int(p.Bank-first) * BankSize
		mark := bytes.Repeat([]byte{byte(1 + sum%255)}, size)
		for i := range mark {
			if taken[at+i] != 0 {
				t.Fatalf("%d bytes at $%02X:%04X lie on something else", size, p.Bank, p.Address)
			}
			taken[at+i] = mark[i]
		}
		m.Put(p, mark)
		sum += size
	}
	if !bytes.Equal(m.Data, taken) {
		t.Error("the bytes are not where they were put")
	}
	// it was refused so often that every bank must be nearly full
	if sum < banks*BankSize*9/10 {
		t.Errorf("only %d of %d bytes could be used", sum, banks*BankSize)
	}
}
