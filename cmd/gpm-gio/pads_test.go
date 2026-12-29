package main

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"gpm/internal/core"
	"gpm/internal/profiles"
	"gpm/internal/tester"
)

// bounds is a canvas that only tells how far a drawing goes.
type bounds struct{ t *testing.T }

func (b bounds) check(p path, grow float32) {
	for _, s := range p {
		n := map[byte]int{'M': 1, 'L': 1, 'C': 3}[s.op]
		for _, q := range s.p[:n] {
			if q.X < -grow || q.Y < -grow || q.X > padW+grow || q.Y > padH+grow {
				b.t.Errorf("%v is outside the drawing", q)
			}
		}
	}
}

func TestLayouts(t *testing.T) {
	if len(layoutOrder) != len(layouts) {
		t.Errorf("%d layouts offered, of %d", len(layoutOrder), len(layouts))
	}
	fonts, err := newOverlayFonts()
	if err != nil {
		t.Fatal(err)
	}
	const scale, columns = 1.6, 3
	cellW, cellH := int(padW*scale), int(padH*scale)
	rows := (len(layoutOrder) + columns - 1) / columns
	img := image.NewRGBA(image.Rect(0, 0, columns*cellW, rows*cellH))
	for i := 3; i < len(img.Pix); i += 4 {
		img.Pix[i] = 255
	}
	for i, id := range layoutOrder {
		t.Run(id, func(t *testing.T) {
			l := layouts[id]
			if l == nil {
				t.Fatal("offered, but not drawn")
			}
			p := profiles.Profile{Layout: id, Platform: "generic"}
			if err := core.ValidateProfile(p); err != nil {
				t.Error("cannot be saved: ", err)
			}
			for platform := range platformColor {
				if platform == id {
					p.Platform = id
				}
			}
			switch id {
			case "playstation4":
				p.Platform = "playstation"
			case "ipega":
				p.Platform = "switch"
			}
			b := bounds{t}
			b.check(l.body, 0)
			for _, e := range l.elems {
				switch {
				case e.shape != nil:
					b.check(e.shape, 0)
				case e.kind == kDpad:
					b.check(rrect(e.x-1.5*e.w, e.y-1.5*e.w, 3*e.w, 3*e.w, 0), 0)
				case e.r > 0:
					b.check(circle(e.x, e.y, e.r), 0)
				default:
					b.check(rrect(e.x, e.y, e.w, e.h, 0), 0)
				}
			}
			st := readPad(tester.State{Hat: 90, Buttons: []string{"btn:1"}, Axes: map[string]float64{"Rx": .2}}, p,
				map[string]string{"btn:1": "l1"})
			drawPad(raster{img: img, fonts: fonts, scale: scale, x: float32(i % columns * cellW), y: float32(i / columns * cellH)},
				p, st, true, "")
		})
	}
	if dir := os.Getenv("GPM_SHOTS"); dir != "" {
		f, err := os.Create(filepath.Join(dir, "layouts.png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, img); err != nil {
			t.Fatal(err)
		}
	}
}

// A DualShock 4 is drawn as one, unless the user picked another drawing.
func TestLayoutOfPlayStation(t *testing.T) {
	for _, c := range []struct{ pid, layout, want string }{
		{"09CC", "", "playstation4"}, {"05C4", "", "playstation4"}, {"0CE6", "", "playstation"}, {"09CC", "arcade", "arcade"},
	} {
		p := profiles.Profile{Platform: "playstation", VID: "054C", PID: c.pid, Layout: c.layout}
		if layoutOf(p) != layouts[c.want] {
			t.Errorf("%+v got %s", c, layoutOf(p).name)
		}
	}
}
