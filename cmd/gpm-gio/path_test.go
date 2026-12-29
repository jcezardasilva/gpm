package main

import (
	"image"
	"image/color"
	"testing"

	"gioui.org/gpu/headless"
	"gioui.org/op"
	"gioui.org/op/paint"

	"gioui.org/f32"
)

// The stroke of a circle must not leave specks around it.
func TestCircleStroke(t *testing.T) {
	const side, cell = 1000, 50
	w, err := headless.NewWindow(side, side)
	if err != nil {
		t.Skip("no GPU: ", err)
	}
	defer w.Release()
	var ops op.Ops
	paint.Fill(&ops, color.NRGBA{A: 255})
	at := func(i int) (x, y, r float32) {
		return float32(i%20*cell) + 25 + float32(i)*.0137, float32(i/20*cell) + 25 - float32(i)*.0071, 6 + float32(i)*.031
	}
	for i := range 400 {
		x, y, r := at(i)
		strokePath(&ops, circle(x, y, r), 1.7, cWhite)
	}
	if err := w.Frame(&ops); err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, side, side))
	if err := w.Screenshot(img); err != nil {
		t.Fatal(err)
	}
	bad := 0
	for i := range 400 {
		x, y, r := at(i)
		for py := i / 20 * cell; py < i/20*cell+cell; py++ {
			for px := i % 20 * cell; px < i%20*cell+cell; px++ {
				d := f32.Pt(float32(px)+.5-x, float32(py)+.5-y)
				far := r + .85 + 1.5
				if d.X*d.X+d.Y*d.Y > far*far && img.RGBAAt(px, py).R > 40 {
					bad++
				}
			}
		}
	}
	if bad > 0 {
		t.Errorf("%d pixels painted outside the circles", bad)
	}
}
