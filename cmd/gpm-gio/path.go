package main

import (
	"math"
	"strconv"

	"gioui.org/f32"
)

// path is a drawing independent of who paints it: Gio in the window, a software
// rasterizer in the overlay.
type path []seg

// seg moves ('M'), draws a line ('L') or a cubic curve ('C'), or closes ('Z').
type seg struct {
	op byte
	p  [3]f32.Point
}

func (p *path) move(x, y float32) { *p = append(*p, seg{'M', [3]f32.Point{{X: x, Y: y}}}) }
func (p *path) line(x, y float32) { *p = append(*p, seg{'L', [3]f32.Point{{X: x, Y: y}}}) }
func (p *path) cube(a, b, c f32.Point) {
	*p = append(*p, seg{'C', [3]f32.Point{a, b, c}})
}
func (p *path) close() { *p = append(*p, seg{op: 'Z'}) }

// kappa places the control points that approximate a quarter of a circle.
const kappa = 0.5522848

func circle(cx, cy, r float32) path { return rrect(cx-r, cy-r, 2*r, 2*r, r) }

func rrect(x, y, w, h, r float32) path {
	r = max(0, min(r, w/2, h/2))
	k := r * (1 - kappa)
	if r == 0 {
		p := make(path, 0, 5)
		p.move(x, y)
		p.line(x+w, y)
		p.line(x+w, y+h)
		p.line(x, y+h)
		p.close()
		return p
	}
	p := make(path, 0, 10)
	pt := f32.Pt
	// A circle has no straight sides. Left in with a length of almost zero, they
	// make Gio draw specks next to its stroke.
	wide, tall := w-2*r > .01, h-2*r > .01
	p.move(x+r, y)
	if wide {
		p.line(x+w-r, y)
	}
	p.cube(pt(x+w-k, y), pt(x+w, y+k), pt(x+w, y+r))
	if tall {
		p.line(x+w, y+h-r)
	}
	p.cube(pt(x+w, y+h-k), pt(x+w-k, y+h), pt(x+w-r, y+h))
	if wide {
		p.line(x+r, y+h)
	}
	p.cube(pt(x+k, y+h), pt(x, y+h-k), pt(x, y+h-r))
	if tall {
		p.line(x, y+r)
	}
	p.cube(pt(x, y+k), pt(x+k, y), pt(x+r, y))
	p.close()
	return p
}

// svg parses the path data that the web interface uses. It panics on what it
// does not know, because all the data is in this program.
func svg(d string) path {
	var (
		out        path
		cur, start f32.Point
		cmd        byte
		i          int
	)
	skip := func() {
		for i < len(d) && (d[i] == ' ' || d[i] == ',') {
			i++
		}
	}
	num := func() float32 {
		skip()
		from, dot := i, false
		if i < len(d) && (d[i] == '-' || d[i] == '+') {
			i++
		}
		for i < len(d) && (d[i] >= '0' && d[i] <= '9' || d[i] == '.' && !dot) {
			dot = dot || d[i] == '.'
			i++
		}
		v, err := strconv.ParseFloat(d[from:i], 32)
		if err != nil {
			panic("svg: " + d + ": " + err.Error())
		}
		return float32(v)
	}
	for skip(); i < len(d); skip() {
		if c := d[i] | 0x20; c >= 'a' && c <= 'z' {
			cmd = d[i]
			i++
		}
		var base f32.Point
		if cmd >= 'a' {
			base = cur
		}
		pt := func() f32.Point { x := num(); return base.Add(f32.Pt(x, num())) }
		switch cmd | 0x20 {
		case 'm':
			cur = pt()
			start = cur
			out.move(cur.X, cur.Y)
			cmd-- // further pairs are lines
		case 'l':
			cur = pt()
			out.line(cur.X, cur.Y)
		case 'h':
			cur.X = base.X + num()
			out.line(cur.X, cur.Y)
		case 'v':
			cur.Y = base.Y + num()
			out.line(cur.X, cur.Y)
		case 'c':
			a, b := pt(), pt()
			cur = pt()
			out.cube(a, b, cur)
		case 'a':
			rx, ry := num(), num()
			num() // rotation: always 0 in our circles
			large, sweep := num() != 0, num() != 0
			to := pt()
			out.arc(cur, to, rx, ry, large, sweep)
			cur = to
		case 'z':
			out.close()
			cur = start
		default:
			panic("svg: unknown command in " + d)
		}
	}
	return out
}

// arc converts an SVG arc without rotation into curves (SVG 1.1, F.6.5).
func (p *path) arc(from, to f32.Point, rxf, ryf float32, large, sweep bool) {
	rx, ry := float64(rxf), float64(ryf)
	dx, dy := float64(from.X-to.X)/2, float64(from.Y-to.Y)/2
	if l := dx*dx/(rx*rx) + dy*dy/(ry*ry); l > 1 {
		rx, ry = rx*math.Sqrt(l), ry*math.Sqrt(l)
	}
	den := rx*rx*dy*dy + ry*ry*dx*dx
	if den == 0 {
		return
	}
	k := math.Sqrt(max(0, (rx*rx*ry*ry-den)/den))
	if large == sweep {
		k = -k
	}
	cx1, cy1 := k*rx*dy/ry, -k*ry*dx/rx
	cx, cy := cx1+float64(from.X+to.X)/2, cy1+float64(from.Y+to.Y)/2
	a0 := math.Atan2((dy-cy1)/ry, (dx-cx1)/rx)
	da := math.Atan2((-dy-cy1)/ry, (-dx-cx1)/rx) - a0
	if sweep && da < 0 {
		da += 2 * math.Pi
	} else if !sweep && da > 0 {
		da -= 2 * math.Pi
	}
	n := int(math.Ceil(math.Abs(da)/(math.Pi/2) - 1e-6))
	step := da / float64(n)
	t := 4.0 / 3 * math.Tan(step/4)
	at := func(x, y float64) f32.Point { return f32.Pt(float32(cx+rx*x), float32(cy+ry*y)) }
	for i := range n {
		a := a0 + float64(i)*step
		s0, c0 := math.Sincos(a)
		s1, c1 := math.Sincos(a + step)
		p.cube(at(c0-t*s0, s0+t*c0), at(c1+t*s1, s1-t*c1), at(c1, s1))
	}
}
