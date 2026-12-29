package main

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

// The small fonts must draw every common character as the whole ones do.
func TestSubsetFont(t *testing.T) {
	for _, level := range []fontLevel{levelLatin, levelCommon} {
		testSubset(t, level)
	}
	if _, err := subsetFont([]byte("not a font at all"), levelLatin, everything); err == nil {
		t.Error("took garbage")
	}
}

func everything(rune) bool { return true }

func testSubset(t *testing.T, level fontLevel) {
	for _, name := range []string{"segoeui.ttf", "seguisb.ttf", "segoeuib.ttf", "CascadiaMono.ttf", "consola.ttf", "seguisym.ttf"} {
		whole, err := os.ReadFile(filepath.Join(os.Getenv("SystemRoot"), "Fonts", name))
		if err != nil {
			t.Logf("%s is not on this computer", name)
			continue
		}
		small, err := subsetFont(whole, level, everything)
		if err != nil {
			t.Fatal(name, err)
		}
		a, err := sfnt.Parse(whole)
		if err != nil {
			t.Fatal(name, err)
		}
		b, err := sfnt.Parse(small)
		if err != nil {
			t.Fatal(name, err)
		}
		var buf sfnt.Buffer
		runes, em := 0, fixed.I(64)
		for _, x := range levelRunes[level] {
			for r := x[0]; r <= x[1]; r++ {
				i, _ := a.GlyphIndex(&buf, r)
				j, _ := b.GlyphIndex(&buf, r)
				if (i == 0) != (j == 0) {
					t.Fatalf("%s: %c is glyph %d, was %d", name, r, j, i)
				}
				if i == 0 {
					continue
				}
				runes++
				wa, _ := a.GlyphAdvance(&buf, i, em, 0)
				wb, _ := b.GlyphAdvance(&buf, j, em, 0)
				ga, errA := a.LoadGlyph(&buf, i, em, nil)
				want := append(sfnt.Segments(nil), ga...)
				gb, errB := b.LoadGlyph(&buf, j, em, nil)
				if wa != wb || (errA == nil) != (errB == nil) || len(want) != len(gb) {
					t.Fatalf("%s: %c differs", name, r)
				}
				for k := range want {
					if want[k] != gb[k] {
						t.Fatalf("%s: %c differs", name, r)
					}
				}
			}
		}
		t.Logf("%s: %d characters, %d KB of %d", name, runes, len(small)/1024, len(whole)/1024)
	}
}
