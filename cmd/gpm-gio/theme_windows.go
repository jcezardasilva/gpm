package main

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"unsafe"

	"gioui.org/font"
	"gioui.org/font/opentype"
	"gioui.org/text"
	"gioui.org/widget/material"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/sys/windows"
)

const (
	faceUI   = font.Typeface("UI, Symbols")
	faceMono = font.Typeface("Mono, UI, Symbols")
)

// withFont maps the first of the files that exists while f runs. Reading only
// touches the needed parts, which Windows shares between programs. f must not
// keep the data.
func withFont(files []string, f func([]byte) error) error {
	dir := filepath.Join(os.Getenv("SystemRoot"), "Fonts")
	var err error
	for _, n := range files {
		var file *os.File
		if file, err = os.Open(filepath.Join(dir, n)); err == nil {
			defer file.Close()
			return withMapped(file, f)
		}
	}
	return err
}

func withMapped(file *os.File, f func([]byte) error) error {
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if info.Size() == 0 {
		return errFont
	}
	h, err := windows.CreateFileMapping(windows.Handle(file.Fd()), nil, windows.PAGE_READONLY, 0, 0, nil)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	at, err := windows.MapViewOfFile(h, windows.FILE_MAP_READ, 0, 0, 0)
	if err != nil {
		return err
	}
	defer windows.UnmapViewOfFile(at)
	// The address is not from Go: this conversion is what vet accepts for it.
	data := *(*unsafe.Pointer)(unsafe.Pointer(&at))
	return f(unsafe.Slice((*byte)(data), info.Size()))
}

const (
	memoryLimit      = 24 << 20
	memoryLimitWhole = 56 << 20 // with the whole fonts, which take most of it
)

// limitMemory makes Go collect and return memory more often. The limit must stay
// well above what is in use, or it would do nothing else.
func limitMemory(level fontLevel) {
	switch {
	case os.Getenv("GOMEMLIMIT") != "":
	case level == levelWhole:
		debug.SetMemoryLimit(memoryLimitWhole)
	default:
		debug.SetMemoryLimit(memoryLimit)
	}
}

type fontKind int

const (
	fontNormal fontKind = iota
	fontBold
	fontMono
	fontSymbols
)

var fontFiles = [...][]string{
	fontNormal:  {"segoeui.ttf"},
	fontBold:    {"seguisb.ttf", "segoeuib.ttf"},
	fontMono:    {"CascadiaMono.ttf", "consola.ttf"},
	fontSymbols: {"seguisym.ttf"},
}

// loadFont returns a font of Windows. Below the last level, it only has the
// characters that are its job: the others come from the next font.
func loadFont(kind fontKind, level fontLevel) (out []byte, err error) {
	want := func(rune) bool { return true }
	switch kind {
	case fontMono:
		want = func(r rune) bool { return r < 0x250 || r >= 0x2010 && r <= 0x205e }
	case fontSymbols:
		if level < levelWhole {
			missing := map[rune]bool{}
			err := withFont(fontFiles[fontNormal], func(b []byte) error {
				f, err := sfnt.Parse(b)
				if err != nil {
					return err
				}
				var buf sfnt.Buffer
				for _, x := range levelRunes[level] {
					for r := x[0]; r <= x[1]; r++ {
						if i, err := f.GlyphIndex(&buf, r); err != nil || i == 0 {
							missing[r] = true
						}
					}
				}
				return nil
			})
			if err == nil {
				want = func(r rune) bool { return missing[r] }
			}
		}
	}
	err = withFont(fontFiles[kind], func(b []byte) error {
		if level < levelWhole {
			var err error
			if out, err = subsetFont(b, level, want); err == nil {
				return nil
			}
			slog.Warn("font kept whole", "file", fontFiles[kind][0], "err", err)
		}
		out = slices.Clone(b)
		return nil
	})
	return out, err
}

// newTheme loads only the fonts the interface uses. Letting Gio look for the
// system fonts would index all of them.
func newTheme(level fontLevel) (*material.Theme, error) {
	limitMemory(level)
	var faces []font.FontFace
	for _, f := range []struct {
		face   font.Typeface
		weight font.Weight
		kind   fontKind
	}{
		{"UI", font.Normal, fontNormal},
		{"UI", font.SemiBold, fontBold},
		{"Mono", font.Normal, fontMono},
		{"Symbols", font.Normal, fontSymbols},
	} {
		b, err := loadFont(f.kind, level)
		if err == nil {
			var face opentype.Face
			if face, err = opentype.Parse(b); err == nil {
				faces = append(faces, font.FontFace{Font: font.Font{Typeface: f.face, Weight: f.weight}, Face: face})
			}
		}
		if err != nil {
			slog.Warn("font", "face", f.face, "err", err)
		}
	}
	if len(faces) == 0 {
		return nil, fmt.Errorf("nenhuma fonte do Windows pôde ser lida")
	}
	th := material.NewTheme()
	th.Shaper = text.NewShaper(text.NoSystemFonts(), text.WithCollection(faces))
	th.Face = faceUI
	th.TextSize = 14
	th.Palette = material.Palette{Bg: cBg, Fg: cText, ContrastBg: cAccent, ContrastFg: cWhite}
	return th, nil
}
