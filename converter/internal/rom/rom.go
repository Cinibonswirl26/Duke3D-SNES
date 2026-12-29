// SPDX-License-Identifier: GPL-2.0-or-later

// Package rom puts data into the 32 KB banks of the ROM.
package rom

import "fmt"

const BankSize = 0x8000

// Pointer is where something lies: the address that the GSU sees, and its bank.
type Pointer struct {
	Address uint16
	Bank    uint8
}

func (p Pointer) offset() int { return int(p.Bank)<<15 | int(p.Address)&0x7FFF }

// Image is a range of banks that is being filled.
type Image struct {
	First, Banks int
	Data         []byte // all banks, one after the other
	used         []int
}

func New(first, banks int) *Image {
	return &Image{First: first, Banks: banks, Data: make([]byte, banks*BankSize), used: make([]int, banks)}
}

// Reserve finds room for size bytes in one bank, at an even address.
func (m *Image) Reserve(size int) (Pointer, error) {
	for i, used := range m.used {
		if used+size <= BankSize {
			m.used[i] += (size + 1) &^ 1
			return Pointer{uint16(BankSize + used), uint8(m.First + i)}, nil
		}
	}
	return Pointer{}, fmt.Errorf("no bank has %d bytes left", size)
}

// Put writes data at a place that Reserve gave.
func (m *Image) Put(p Pointer, data []byte) {
	copy(m.Data[p.offset()-m.First*BankSize:], data)
}

// Used is how many bytes are taken.
func (m *Image) Used() (n int) {
	for _, u := range m.used {
		n += u
	}
	return n
}
