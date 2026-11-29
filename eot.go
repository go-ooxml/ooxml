// Copyright (c) the go-ooxml authors.
// SPDX-License-Identifier: BSD-3-Clause

package ooxml

import (
	"encoding/binary"
	"errors"
	"fmt"
)

// Embedded OpenType (EOT), the format of the .fntdata parts PowerPoint writes
// and reads for embedded fonts (p:embeddedFont, ECMA-376 §19.2.1.9; the part's
// content type is application/x-fontdata). W3C Member Submission "Embedded
// OpenType (EOT) File Format", version 0x00020001: a header describing the
// font, then the font file itself. Neither of the header's options is used:
// the data is not MicroType Express compressed (Flags TTEMBED_TTCOMPRESSED)
// and not XOR-encrypted, both of which are optional, so the font file is
// stored as it is.

const (
	eotVersion = 0x00020001
	eotMagic   = 0x504C
)

// sfntTables indexes a TrueType font file's tables by tag. It refuses what is
// not a single TrueType font: a collection (ttcf) or CFF-flavoured OpenType
// (OTTO), which EOT cannot carry.
func sfntTables(font []byte) (map[string][]byte, error) {
	if len(font) < 12 {
		return nil, errors.New("not a TrueType font: too short")
	}
	switch binary.BigEndian.Uint32(font) {
	case 0x00010000, 0x74727565: // 1.0, "true"
	default:
		return nil, fmt.Errorf("not a TrueType font: signature %#08x", binary.BigEndian.Uint32(font))
	}
	n := int(binary.BigEndian.Uint16(font[4:]))
	if len(font) < 12+16*n {
		return nil, errors.New("not a TrueType font: table directory is cut short")
	}
	tabs := make(map[string][]byte, n)
	for i := 0; i < n; i++ {
		rec := font[12+16*i:]
		off, size := uint64(binary.BigEndian.Uint32(rec[8:])), uint64(binary.BigEndian.Uint32(rec[12:]))
		if off+size > uint64(len(font)) {
			return nil, fmt.Errorf("not a TrueType font: table %q is outside the file", rec[:4])
		}
		tabs[string(rec[:4])] = font[off : off+size]
	}
	return tabs, nil
}

// fontName returns name record id, as UTF-16 code units, preferring the
// Windows Unicode records over the Macintosh Roman ones.
func fontName(name []byte, id uint16) []uint16 {
	// name is at least 6 bytes: eotWrap checks.
	count, strOff := int(binary.BigEndian.Uint16(name[2:])), int(binary.BigEndian.Uint16(name[4:]))
	var mac []uint16
	for i := 0; i < count && 6+12*(i+1) <= len(name); i++ {
		r := name[6+12*i:]
		plat, enc, nid := binary.BigEndian.Uint16(r), binary.BigEndian.Uint16(r[2:]), binary.BigEndian.Uint16(r[6:])
		length, off := int(binary.BigEndian.Uint16(r[8:])), strOff+int(binary.BigEndian.Uint16(r[10:]))
		if nid != id || off+length > len(name) {
			continue
		}
		s := name[off : off+length]
		switch {
		case plat == 3 && (enc == 1 || enc == 10), plat == 0:
			u := make([]uint16, len(s)/2)
			for k := range u {
				u[k] = binary.BigEndian.Uint16(s[2*k:])
			}
			return u
		case plat == 1 && enc == 0 && mac == nil:
			for _, b := range s {
				mac = append(mac, uint16(b)) // ASCII is what names use
			}
		}
	}
	return mac
}

// eotWrap wraps a TrueType font file in an EOT header (version 0x00020001).
func eotWrap(font []byte) ([]byte, error) {
	tabs, err := sfntTables(font)
	if err != nil {
		return nil, err
	}
	head, nameTab, os2 := tabs["head"], tabs["name"], tabs["OS/2"]
	if len(head) < 54 || len(nameTab) < 6 {
		return nil, errors.New("not a usable TrueType font: no head or name table")
	}
	family := fontName(nameTab, 1)
	if len(family) == 0 {
		return nil, errors.New("not a usable TrueType font: no family name")
	}
	style, version, full := fontName(nameTab, 2), fontName(nameTab, 5), fontName(nameTab, 4)

	weight, italic := uint32(400), head[45]&2 != 0 // macStyle bit 1
	if head[45]&1 != 0 {
		weight = 700
	}
	var panose [10]byte
	var fsType, charset = uint16(0), byte(1) // DEFAULT_CHARSET
	var uni [4]uint32
	var cp [2]uint32
	if len(os2) >= 64 {
		weight = uint32(binary.BigEndian.Uint16(os2[4:]))
		fsType = binary.BigEndian.Uint16(os2[8:])
		copy(panose[:], os2[32:42])
		for i := range uni {
			uni[i] = binary.BigEndian.Uint32(os2[42+4*i:])
		}
		italic = binary.BigEndian.Uint16(os2[62:])&1 != 0
		if len(os2) >= 86 && binary.BigEndian.Uint16(os2) >= 1 {
			cp[0], cp[1] = binary.BigEndian.Uint32(os2[78:]), binary.BigEndian.Uint32(os2[82:])
		}
	}

	le := binary.LittleEndian
	var h []byte
	u32 := func(v uint32) { h = le.AppendUint32(h, v) }
	u16 := func(v uint16) { h = le.AppendUint16(h, v) }
	str := func(s []uint16) {
		u16(0) // padding
		u16(uint16(2 * len(s)))
		for _, c := range s {
			u16(c)
		}
	}
	u32(0) // EOTSize, set below
	u32(uint32(len(font)))
	u32(eotVersion)
	u32(0) // Flags: neither compressed nor XOR-encrypted
	h = append(h, panose[:]...)
	b := byte(0)
	if italic {
		b = 1
	}
	h = append(h, charset, b)
	u32(weight)
	u16(fsType)
	u16(eotMagic)
	for _, v := range uni {
		u32(v)
	}
	u32(cp[0])
	u32(cp[1])
	u32(binary.BigEndian.Uint32(head[8:])) // CheckSumAdjustment
	for i := 0; i < 4; i++ {
		u32(0) // Reserved1-4
	}
	str(family)
	str(style)
	str(version)
	str(full)
	str(nil) // RootString: no URL restriction
	le.PutUint32(h, uint32(len(h)+len(font)))
	return append(h, font...), nil
}
