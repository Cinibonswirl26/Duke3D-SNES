// SPDX-License-Identifier: GPL-2.0-or-later

// Package grp reads and writes the archive that holds a game's files.
// Layout: docs/input-formats.md.
package grp

import (
	"encoding/binary"
	"fmt"
	"strings"
)

const signature = "KenSilverman"

type File struct {
	Name string // upper case
	Data []byte
}

type Archive struct {
	Files  []File
	byName map[string]int
}

// Read splits an archive into its files. They share memory with data.
func Read(data []byte) (*Archive, error) {
	if len(data) < 16 || string(data[:12]) != signature {
		return nil, fmt.Errorf("this is not a GRP file")
	}
	count := int64(binary.LittleEndian.Uint32(data[12:]))
	at := 16 + 16*count
	if at > int64(len(data)) {
		return nil, fmt.Errorf("the GRP file is damaged: its list of %d files is cut off", count)
	}
	a := &Archive{byName: map[string]int{}}
	for i := range count {
		entry := data[16+16*i:]
		name, _, _ := strings.Cut(string(entry[:12]), "\x00")
		name = strings.ToUpper(strings.TrimRight(name, " "))
		size := int64(binary.LittleEndian.Uint32(entry[12:]))
		if size > int64(len(data))-at {
			return nil, fmt.Errorf("the GRP file is damaged: file %d of %d is cut off", i+1, count)
		}
		if _, twice := a.byName[name]; !twice {
			a.byName[name] = len(a.Files)
		}
		a.Files = append(a.Files, File{name, data[at : at+size : at+size]})
		at += size
	}
	return a, nil
}

// Get returns a file by its name in any case, or nil. If a name occurs twice, the first counts.
func (a *Archive) Get(name string) []byte {
	if i, ok := a.byName[strings.ToUpper(name)]; ok {
		return a.Files[i].Data
	}
	return nil
}

// Write is the reverse of Read, for tests. Names are at most 12 bytes long.
func Write(files []File) []byte {
	out := binary.LittleEndian.AppendUint32([]byte(signature), uint32(len(files)))
	for _, f := range files {
		var name [12]byte
		copy(name[:], f.Name)
		out = binary.LittleEndian.AppendUint32(append(out, name[:]...), uint32(len(f.Data)))
	}
	for _, f := range files {
		out = append(out, f.Data...)
	}
	return out
}
