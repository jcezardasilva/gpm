package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"slices"

	"golang.org/x/image/font/sfnt"
)

// The font libraries keep every glyph of a font in memory, already parsed: tens
// of megabytes for the four of the interface, which shows a few hundred
// characters. subsetFont leaves only those.

// fontLevel is how much of the fonts is loaded. It starts low and only goes up
// when a text needs it, such as a nickname in Greek or with an emoji.
type fontLevel int

const (
	levelLatin  fontLevel = iota // the interface and western languages
	levelCommon                  // more alphabets and symbols
	levelWhole                   // everything
)

// levelRunes are the characters that each level has, except the last one. Each
// level includes the previous one.
var levelRunes = [levelWhole][][2]rune{
	levelLatin: {
		{0x20, 0x7e}, {0xa0, 0x17f}, // Latin
		{0x2010, 0x2027}, {0x2030, 0x203a}, // punctuation
		{0x2190, 0x2199}, {0x2212, 0x2212}, // arrows and minus
		{0x25a0, 0x25cf}, {0x26a0, 0x26a0}, {0x2713, 0x2718}, {0x27f3, 0x27f3}, // buttons and icons
	},
	levelCommon: {
		{0x20, 0x7e}, {0xa0, 0x24f}, // Latin
		{0x2bb, 0x2dd}, {0x300, 0x36f}, // accents
		{0x370, 0x3ff}, {0x400, 0x52f}, // Greek and Cyrillic
		{0x1e00, 0x1eff},                   // more Latin
		{0x2010, 0x2027}, {0x2030, 0x205e}, // punctuation
		{0x20a0, 0x20bf}, {0x2100, 0x214f}, // currencies and letterlike
		{0x2190, 0x21ff}, {0x2200, 0x22ff}, // arrows and math
		{0x25a0, 0x25ff}, {0x2600, 0x26ff}, {0x2700, 0x27ff}, // shapes and symbols
	},
}

func (l fontLevel) has(r rune) bool {
	if l == levelWhole || r < 0x20 { // line breaks and tabs are not drawn
		return true
	}
	for _, x := range levelRunes[l] {
		if r >= x[0] && r <= x[1] {
			return true
		}
	}
	return false
}

// levelFor is the lowest level, from l up, that shows the whole text.
func levelFor(s string, l fontLevel) fontLevel {
	for _, r := range s {
		for !l.has(r) {
			l++
		}
	}
	return l
}

var errFont = errors.New("unexpected font data")

// subsetFont returns a TrueType font with the characters of a level, of another
// one, that are wanted, at its default weight, without hinting nor ligatures. Kerning
// stays.
func subsetFont(b []byte, level fontLevel, want func(rune) bool) (out []byte, err error) {
	defer func() { // a damaged font: the caller uses it as it is
		if e := recover(); e != nil {
			out, err = nil, fmt.Errorf("%w: %v", errFont, e)
		}
	}()
	be := binary.BigEndian
	tables := map[string][]byte{}
	for i := range int(be.Uint16(b[4:])) {
		e := b[12+16*i:]
		tables[string(e[:4])] = b[be.Uint32(e[8:]):][:be.Uint32(e[12:])]
	}
	glyf, loca, head, hhea, hmtx := tables["glyf"], tables["loca"], tables["head"], tables["hhea"], tables["hmtx"]
	if glyf == nil || loca == nil {
		return nil, fmt.Errorf("%w: no TrueType outlines", errFont)
	}
	parsed, err := sfnt.Parse(b)
	if err != nil {
		return nil, err
	}
	glyph := func(id uint16) []byte {
		if be.Uint16(head[50:]) == 0 {
			return glyf[2*int(be.Uint16(loca[2*int(id):])) : 2*int(be.Uint16(loca[2*int(id)+2:]))]
		}
		return glyf[be.Uint32(loca[4*int(id):]):be.Uint32(loca[4*int(id)+4:])]
	}

	// Glyphs get new numbers, in the order they are found.
	oldIDs, newIDs := []uint16{0}, map[uint16]uint16{0: 0}
	add := func(id uint16) uint16 {
		n, ok := newIDs[id]
		if !ok {
			n = uint16(len(oldIDs))
			newIDs[id] = n
			oldIDs = append(oldIDs, id)
		}
		return n
	}
	var buf sfnt.Buffer
	var cmap []byte // groups of format 12, one for each character
	for _, x := range levelRunes[level] {
		for r := x[0]; r <= x[1]; r++ {
			if !want(r) {
				continue
			}
			id, err := parsed.GlyphIndex(&buf, r)
			if err != nil {
				return nil, err
			}
			if id != 0 {
				cmap = be.AppendUint32(cmap, uint32(r))
				cmap = be.AppendUint32(cmap, uint32(r))
				cmap = be.AppendUint32(cmap, uint32(add(uint16(id))))
			}
		}
	}

	var newGlyf, newLoca, newHmtx []byte
	metrics := int(be.Uint16(hhea[34:]))
	for i := 0; i < len(oldIDs); i++ { // grows with the parts of the compound ones
		id := oldIDs[i]
		g := slices.Clone(glyph(id))
		if len(g) > 0 && int16(be.Uint16(g)) < 0 {
			for at := 10; ; {
				flags := be.Uint16(g[at:])
				be.PutUint16(g[at+2:], add(be.Uint16(g[at+2:])))
				at += 6
				if flags&0x1 != 0 { // arguments of 16 bits
					at += 2
				}
				switch {
				case flags&0x8 != 0: // one scale
					at += 2
				case flags&0x40 != 0: // one for each axis
					at += 4
				case flags&0x80 != 0: // matrix
					at += 8
				}
				if flags&0x20 == 0 { // the last part
					break
				}
			}
		}
		newLoca = be.AppendUint32(newLoca, uint32(len(newGlyf)))
		newGlyf = append(newGlyf, g...)
		for len(newGlyf)%4 != 0 {
			newGlyf = append(newGlyf, 0)
		}
		// The last glyphs share the width of the last full metric.
		newHmtx = append(newHmtx, hmtx[4*min(int(id), metrics-1):][:2]...)
		if int(id) < metrics {
			newHmtx = append(newHmtx, hmtx[4*int(id)+2:][:2]...)
		} else {
			newHmtx = append(newHmtx, hmtx[4*metrics+2*(int(id)-metrics):][:2]...)
		}
	}
	newLoca = be.AppendUint32(newLoca, uint32(len(newGlyf)))

	count := uint16(len(oldIDs))
	head, hhea = slices.Clone(head), slices.Clone(hhea)
	be.PutUint16(head[50:], 1) // long offsets
	be.PutUint16(hhea[34:], count)
	maxp := slices.Clone(tables["maxp"])
	be.PutUint16(maxp[4:], count)

	header := be.AppendUint16(nil, 0) // version
	header = be.AppendUint16(header, 1)
	header = be.AppendUint16(header, 3) // Windows, full Unicode
	header = be.AppendUint16(header, 10)
	header = be.AppendUint32(header, 12)
	header = be.AppendUint16(header, 12)
	header = be.AppendUint16(header, 0)
	header = be.AppendUint32(header, uint32(16+len(cmap)))
	header = be.AppendUint32(header, 0)
	header = be.AppendUint32(header, uint32(len(cmap)/12))

	res := map[string][]byte{
		"cmap": append(header, cmap...), "glyf": newGlyf, "loca": newLoca, "head": head, "hhea": hhea,
		"hmtx": newHmtx, "maxp": maxp, "OS/2": tables["OS/2"], "name": tables["name"],
		"post": noGlyphNames(tables["post"]), "kern": subsetKern(tables["kern"], newIDs),
	}
	return writeFont(res), nil
}

func noGlyphNames(post []byte) []byte {
	if len(post) < 32 {
		return nil
	}
	post = slices.Clone(post[:32])
	binary.BigEndian.PutUint32(post, 0x30000)
	return post
}

// subsetKern keeps the pairs of the first table, if it is a plain one.
func subsetKern(kern []byte, ids map[uint16]uint16) []byte {
	be := binary.BigEndian
	if len(kern) < 18 || be.Uint16(kern) != 0 || be.Uint16(kern[8:])>>8 != 0 {
		return nil
	}
	var pairs [][3]uint16
	for p := kern[18:]; len(p) >= 6 && len(pairs) < int(be.Uint16(kern[10:])); p = p[6:] {
		l, okL := ids[be.Uint16(p)]
		r, okR := ids[be.Uint16(p[2:])]
		if okL && okR {
			pairs = append(pairs, [3]uint16{l, r, be.Uint16(p[4:])})
		}
	}
	if len(pairs) == 0 {
		return nil
	}
	slices.SortFunc(pairs, func(a, b [3]uint16) int { return slices.Compare(a[:], b[:]) })
	search := 1
	shift := 0
	for search*2 <= len(pairs) {
		search *= 2
		shift++
	}
	out := be.AppendUint16(nil, 0)
	for _, v := range []int{1, 0, 14 + 6*len(pairs), 1, len(pairs), 6 * search, shift, 6 * (len(pairs) - search)} {
		out = be.AppendUint16(out, uint16(v))
	}
	for _, p := range pairs {
		for _, v := range p {
			out = be.AppendUint16(out, v)
		}
	}
	return out
}

func writeFont(tables map[string][]byte) []byte {
	be := binary.BigEndian
	var tags []string
	for t, b := range tables {
		if len(b) > 0 {
			tags = append(tags, t)
		}
	}
	slices.Sort(tags)
	search, shift := 1, 0
	for search*2 <= len(tags) {
		search *= 2
		shift++
	}
	out := be.AppendUint32(nil, 0x10000)
	for _, v := range []int{len(tags), 16 * search, shift, 16 * (len(tags) - search)} {
		out = be.AppendUint16(out, uint16(v))
	}
	at := 12 + 16*len(tags)
	for _, t := range tags {
		out = append(out, t...)
		out = be.AppendUint32(out, 0) // checksum: nobody here looks at it
		out = be.AppendUint32(out, uint32(at))
		out = be.AppendUint32(out, uint32(len(tables[t])))
		at += (len(tables[t]) + 3) &^ 3
	}
	for _, t := range tags {
		out = append(out, tables[t]...)
		for len(out)%4 != 0 {
			out = append(out, 0)
		}
	}
	return slices.Clip(out)
}
