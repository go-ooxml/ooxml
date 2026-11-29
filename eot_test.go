// Copyright (c) the go-ooxml authors.
// SPDX-License-Identifier: BSD-3-Clause

package ooxml

import (
	"bytes"
	"encoding/binary"
	"strings"
	"testing"
	"unicode/utf16"
)

// testTTF builds the smallest TrueType file eotWrap reads: head, name and
// OS/2 tables, no outlines.
func testTTF(family string, weight uint16, italic bool) []byte {
	be := binary.BigEndian
	head := make([]byte, 54)
	be.PutUint32(head[8:], 0xCAFEF00D) // checkSumAdjustment
	name := be.AppendUint16(nil, 0)
	name = be.AppendUint16(name, 1)
	fam := make([]byte, 0, 2*len(family))
	for _, c := range utf16.Encode([]rune(family)) {
		fam = be.AppendUint16(fam, c)
	}
	name = be.AppendUint16(name, 18) // string offset: 6 + one 12-byte record
	for _, v := range []uint16{3, 1, 0x409, 1, uint16(len(fam)), 0} {
		name = be.AppendUint16(name, v)
	}
	name = append(name, fam...)
	os2 := make([]byte, 96)
	be.PutUint16(os2[4:], weight)
	be.PutUint16(os2[8:], 8) // fsType: editable embedding
	for i := 0; i < 10; i++ {
		os2[32+i] = byte(i + 1)
	}
	be.PutUint32(os2[42:], 0x80000001)
	if italic {
		be.PutUint16(os2[62:], 1)
	}
	be.PutUint16(os2[0:], 1) // version 1 has the code page ranges
	be.PutUint32(os2[78:], 0x20000000)

	return sfnt(table{"OS/2", os2}, table{"head", head}, table{"name", name})
}

type table struct {
	tag  string
	data []byte
}

// sfnt assembles a font file from tables.
func sfnt(tabs ...table) []byte {
	be := binary.BigEndian
	out := be.AppendUint32(nil, 0x00010000)
	out = be.AppendUint16(out, uint16(len(tabs)))
	out = append(out, 0, 0, 0, 0, 0, 0)
	off := 12 + 16*len(tabs)
	for _, tb := range tabs {
		out = append(out, tb.tag...)
		out = be.AppendUint32(out, 0)
		out = be.AppendUint32(out, uint32(off))
		out = be.AppendUint32(out, uint32(len(tb.data)))
		off += len(tb.data)
	}
	for _, tb := range tabs {
		out = append(out, tb.data...)
	}
	return out
}

// TestEOTWrap reads the wrapper back with the layout of the W3C submission
// (version 0x00020001): sizes, magic, the OS/2 fields, the family name, and
// the font file last and untouched.
func TestEOTWrap(t *testing.T) {
	ttf := testTTF("Lato", 700, true)
	eot, err := eotWrap(ttf)
	if err != nil {
		t.Fatal(err)
	}
	le := binary.LittleEndian
	if got := le.Uint32(eot); int(got) != len(eot) {
		t.Errorf("EOTSize %d, file %d", got, len(eot))
	}
	if got := le.Uint32(eot[4:]); int(got) != len(ttf) {
		t.Errorf("FontDataSize %d, font %d", got, len(ttf))
	}
	if got := le.Uint32(eot[8:]); got != 0x00020001 {
		t.Errorf("version %#x", got)
	}
	if got := le.Uint32(eot[12:]); got != 0 {
		t.Errorf("flags %#x: the data is neither compressed nor encrypted", got)
	}
	if !bytes.Equal(eot[16:26], []byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}) {
		t.Errorf("panose %v", eot[16:26])
	}
	if eot[27] != 1 {
		t.Error("italic not set")
	}
	if got := le.Uint32(eot[28:]); got != 700 {
		t.Errorf("weight %d", got)
	}
	if got := le.Uint16(eot[32:]); got != 8 {
		t.Errorf("fsType %d", got)
	}
	if got := le.Uint16(eot[34:]); got != 0x504C {
		t.Errorf("magic %#x", got)
	}
	if got := le.Uint32(eot[36:]); got != 0x80000001 {
		t.Errorf("UnicodeRange1 %#x", got)
	}
	if got := le.Uint32(eot[52:]); got != 0x20000000 {
		t.Errorf("CodePageRange1 %#x", got)
	}
	if got := le.Uint32(eot[60:]); got != 0xCAFEF00D {
		t.Errorf("CheckSumAdjustment %#x", got)
	}
	// Padding1, FamilyNameSize, FamilyName follow the four reserved words.
	at := 60 + 4 + 16
	if le.Uint16(eot[at:]) != 0 || le.Uint16(eot[at+2:]) != 8 {
		t.Errorf("family name header % x", eot[at:at+4])
	}
	var fam []uint16
	for i := 0; i < 4; i++ {
		fam = append(fam, le.Uint16(eot[at+4+2*i:]))
	}
	if got := string(utf16.Decode(fam)); got != "Lato" {
		t.Errorf("family %q", got)
	}
	if !bytes.HasSuffix(eot, ttf) {
		t.Error("the font file is not the last thing in the EOT")
	}
}

// TestEOTWrapMacFont: a font with only a Macintosh Roman name record, no OS/2
// table and a bold italic macStyle still wraps, taking weight and style from
// head.
func TestEOTWrapMacFont(t *testing.T) {
	be := binary.BigEndian
	head := make([]byte, 54)
	head[45] = 3 // macStyle: bold, italic
	name := be.AppendUint16(nil, 0)
	name = be.AppendUint16(name, 2)
	name = be.AppendUint16(name, 30)               // 6 + two 12-byte records
	for _, v := range []uint16{1, 0, 0, 2, 4, 0} { // id 2, not the family: skipped
		name = be.AppendUint16(name, v)
	}
	for _, v := range []uint16{1, 0, 0, 1, 3, 4} { // id 1, "Mac", after the first
		name = be.AppendUint16(name, v)
	}
	name = append(name, "BoldMac"...)
	eot, err := eotWrap(sfnt(table{"head", head}, table{"name", name}))
	if err != nil {
		t.Fatal(err)
	}
	le := binary.LittleEndian
	if eot[27] != 1 || le.Uint32(eot[28:]) != 700 {
		t.Errorf("italic %d weight %d, want 1 and 700", eot[27], le.Uint32(eot[28:]))
	}
	at := 60 + 4 + 16
	if le.Uint16(eot[at+2:]) != 6 || le.Uint16(eot[at+4:]) != 'M' {
		t.Errorf("family name % x", eot[at:at+10])
	}
}

func TestEOTWrapRefuses(t *testing.T) {
	good := testTTF("Lato", 400, false)
	cut := append([]byte(nil), good[:12]...)
	cut[5] = 9 // nine tables announced, none there
	beyond := append([]byte(nil), good...)
	binary.BigEndian.PutUint32(beyond[12+12:], 1<<20) // the first table's length
	noFamily := testTTF("", 400, false)
	for name, c := range map[string]struct {
		data []byte
		want string
	}{
		"empty":         {nil, "too short"},
		"text":          {[]byte("font data, not a font"), "signature"},
		"collection":    {append([]byte("ttcf"), make([]byte, 40)...), "signature"},
		"cff":           {append([]byte("OTTO"), make([]byte, 40)...), "signature"},
		"cut directory": {cut, "cut short"},
		"table outside": {beyond, "outside the file"},
		"no head":       {sfnt(table{"name", make([]byte, 6)}), "no head"},
		"short head":    {sfnt(table{"head", make([]byte, 20)}, table{"name", make([]byte, 6)}), "no head"},
		"short name":    {sfnt(table{"head", make([]byte, 54)}, table{"name", make([]byte, 5)}), "no head"},
		"no family":     {noFamily, "no family name"},
	} {
		_, err := eotWrap(c.data)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: error %v, want one saying %q", name, err, c.want)
		}
	}
}

// TestEmbeddedFontsAreFntdata is the defect: PowerPoint writes
// application/x-fontdata parts of Embedded OpenType, LibreOffice reads only
// those, and the bare .ttf parts that used to be written were ignored.
func TestEmbeddedFontsAreFntdata(t *testing.T) {
	files := unzip(t, writeDeck(t, editable(t)))
	if !strings.Contains(string(files["[Content_Types].xml"]), "application/x-fontdata") {
		t.Error("the font parts are not typed application/x-fontdata")
	}
	n := 0
	for name, data := range files {
		if strings.HasPrefix(name, "ppt/fonts/") {
			n++
			if !strings.HasSuffix(name, ".fntdata") {
				t.Errorf("%s is not a .fntdata part", name)
			}
			if len(data) < 36 || binary.LittleEndian.Uint16(data[34:]) != 0x504C {
				t.Errorf("%s is not Embedded OpenType", name)
			}
		}
	}
	if n != 2 {
		t.Errorf("%d font parts, want 2", n)
	}
	p := editable(t)
	p.Fonts[0].Regular = []byte("not a font")
	if _, err := WritePresentation(p); err == nil {
		t.Error("data that is not a font was embedded")
	}
}
