package main

import (
	"image"
	"image/color"
	"log/slog"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

type (
	C = layout.Context
	D = layout.Dimensions
	W = layout.Widget
)

// ---- shapes -----------------------------------------------------------------

func spec(ops *op.Ops, p path, scale float32, off f32.Point) clip.PathSpec {
	at := func(q f32.Point) f32.Point { return q.Mul(scale).Add(off) }
	var cp clip.Path
	cp.Begin(ops)
	for _, s := range p {
		switch s.op {
		case 'M':
			cp.MoveTo(at(s.p[0]))
		case 'L':
			cp.LineTo(at(s.p[0]))
		case 'C':
			cp.CubeTo(at(s.p[0]), at(s.p[1]), at(s.p[2]))
		case 'Z':
			cp.Close()
		}
	}
	return cp.End()
}

func fillPath(ops *op.Ops, p path, c color.NRGBA) {
	paint.FillShape(ops, c, clip.Outline{Path: shapes.spec(p, 1, f32.Point{})}.Op())
}

func strokePath(ops *op.Ops, p path, width float32, c color.NRGBA) {
	paint.FillShape(ops, c, clip.Stroke{Path: shapes.spec(p, 1, f32.Point{}), Width: width}.Op())
}

// gioCanvas draws the controllers in the window.
type gioCanvas struct {
	u     *UI
	gtx   C
	scale float32
	off   f32.Point
}

func (g gioCanvas) fill(p path, c color.NRGBA) {
	paint.FillShape(g.gtx.Ops, c, clip.Outline{Path: shapes.spec(p, g.scale, g.off)}.Op())
}

func (g gioCanvas) stroke(p path, width float32, c color.NRGBA) {
	paint.FillShape(g.gtx.Ops, c, clip.Stroke{Path: shapes.spec(p, g.scale, g.off), Width: width * g.scale}.Op())
}

func (g gioCanvas) text(s string, x, y, size float32, bold bool, c color.NRGBA) {
	gtx := g.gtx
	gtx.Constraints = layout.Constraints{Max: image.Pt(1e5, 1e5)}
	t := txt{size: unit.Sp(size * g.scale / gtx.Metric.PxPerSp), c: c, bold: bold, max: 1}
	m := op.Record(gtx.Ops)
	d := g.u.text(gtx, s, t)
	call := m.Stop()
	at := f32.Pt(x*g.scale+g.off.X-float32(d.Size.X)/2, y*g.scale+g.off.Y-float32(d.Size.Y-d.Baseline))
	defer op.Affine(f32.AffineId().Offset(at)).Push(gtx.Ops).Pop()
	call.Add(gtx.Ops)
}

// pad draws a controller as large as it fits, in the middle.
func (u *UI) pad(gtx C, draw func(canvas)) D {
	size := gtx.Constraints.Max
	s := min(float32(size.X)/padW, float32(size.Y)/padH)
	if s > 0 {
		draw(gioCanvas{u, gtx, s, f32.Pt((float32(size.X)-padW*s)/2, (float32(size.Y)-padH*s)/2)})
	}
	return D{Size: size}
}

// fade applies the opacity of a CSS page. Gio blends in linear light, which
// makes the same value look brighter over a dark background.
func fade(gtx C, opacity float32) paint.OpacityStack {
	return paint.PushOpacity(gtx.Ops, opacity*opacity)
}

// ---- boxes ------------------------------------------------------------------

type box struct {
	bg, line color.NRGBA
	radius   unit.Dp
	dashed   bool
	inset    layout.Inset
}

func pads(v, h unit.Dp) layout.Inset { return layout.Inset{Top: v, Bottom: v, Left: h, Right: h} }

func (b box) layout(gtx C, w W) D {
	m := op.Record(gtx.Ops)
	d := b.inset.Layout(gtx, w)
	call := m.Stop()
	b.paint(gtx, d.Size)
	call.Add(gtx.Ops)
	return d
}

func (b box) paint(gtx C, size image.Point) {
	w, h := float32(size.X), float32(size.Y)
	r, lw := float32(gtx.Dp(b.radius)), max(1, gtx.Metric.PxPerDp)
	if b.bg.A > 0 {
		fillPath(gtx.Ops, rrect(0, 0, w, h, r), b.bg)
	}
	switch {
	case b.line.A == 0:
	case b.dashed:
		dashes(gtx.Ops, w, h, r, lw, b.line)
	default:
		strokePath(gtx.Ops, rrect(lw/2, lw/2, w-lw, h-lw, r-lw/2), lw, b.line)
	}
}

func dashes(ops *op.Ops, w, h, r, lw float32, c color.NRGBA) {
	const on, period = 3, 6
	var p path
	for x := r; x < w-r; x += period * lw {
		p = append(p, rrect(x, 0, min(on*lw, w-r-x), lw, 0)...)
		p = append(p, rrect(x, h-lw, min(on*lw, w-r-x), lw, 0)...)
	}
	for y := r; y < h-r; y += period * lw {
		p = append(p, rrect(0, y, lw, min(on*lw, h-r-y), 0)...)
		p = append(p, rrect(w-lw, y, lw, min(on*lw, h-r-y), 0)...)
	}
	fillPath(ops, p, c)
	a, k := lw/2, r*(1-kappa)
	var arcs path
	corner := func(from, c1, c2, to f32.Point) { arcs.move(from.X, from.Y); arcs.cube(c1, c2, to) }
	corner(f32.Pt(a, r), f32.Pt(a, k), f32.Pt(k, a), f32.Pt(r, a))
	corner(f32.Pt(w-r, a), f32.Pt(w-k, a), f32.Pt(w-a, k), f32.Pt(w-a, r))
	corner(f32.Pt(w-a, h-r), f32.Pt(w-a, h-k), f32.Pt(w-k, h-a), f32.Pt(w-r, h-a))
	corner(f32.Pt(r, h-a), f32.Pt(k, h-a), f32.Pt(a, h-k), f32.Pt(a, h-r))
	strokePath(ops, arcs, lw, c)
}

func (u *UI) card(gtx C, children ...W) D {
	return box{bg: cCard, line: cLine, radius: 12, inset: layout.UniformInset(16)}.layout(gtx, func(gtx C) D {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return col(gtx, 12, children...)
	})
}

// block takes the clicks, so that what is below doesn't get them.
func block(gtx C, tag event.Tag, size image.Point) {
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, tag)
	for {
		if _, ok := gtx.Event(pointer.Filter{Target: tag, Kinds: pointer.Press}); !ok {
			return
		}
	}
}

// ---- arranging --------------------------------------------------------------

func col(gtx C, gap unit.Dp, children ...W) D {
	fc := make([]layout.FlexChild, 0, 2*len(children))
	for _, w := range children {
		if w == nil {
			continue
		}
		if len(fc) > 0 && gap > 0 {
			fc = append(fc, layout.Rigid(layout.Spacer{Height: gap}.Layout))
		}
		fc = append(fc, layout.Rigid(w))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, fc...)
}

// flex marks a child of row that takes the remaining space.
type flex struct{ w W }

// row lays out children, W or flex, in the middle of a line.
func row(gtx C, gap unit.Dp, children ...any) D {
	return rowAlign(gtx, gap, layout.Middle, children...)
}

func rowAlign(gtx C, gap unit.Dp, align layout.Alignment, children ...any) D {
	fc := make([]layout.FlexChild, 0, 2*len(children))
	add := func(c layout.FlexChild) {
		if len(fc) > 0 && gap > 0 {
			fc = append(fc, layout.Rigid(layout.Spacer{Width: gap}.Layout))
		}
		fc = append(fc, c)
	}
	loose := func(w W) W {
		return func(gtx C) D { gtx.Constraints.Min.Y = 0; return w(gtx) }
	}
	for _, c := range children {
		switch c := c.(type) {
		case W:
			if c != nil {
				add(layout.Rigid(loose(c)))
			}
		case func(C) D:
			add(layout.Rigid(loose(c)))
		case flex:
			add(layout.Flexed(1, loose(c.w)))
		}
	}
	return layout.Flex{Alignment: align}.Layout(gtx, fc...)
}

func gap(gtx C) D { return D{Size: image.Pt(gtx.Constraints.Min.X, 0)} }

// wrap puts the children side by side, in as many lines as needed.
func wrap(gtx C, gapX, gapY unit.Dp, children ...W) D {
	gx, gy := gtx.Dp(gapX), gtx.Dp(gapY)
	width := gtx.Constraints.Max.X
	gtx.Constraints.Min = image.Point{}
	type item struct {
		call op.CallOp
		size image.Point
	}
	var line []item
	var x, y, lineH, maxX int
	flush := func() {
		at := 0
		for _, it := range line {
			t := op.Offset(image.Pt(at, y+(lineH-it.size.Y)/2)).Push(gtx.Ops)
			it.call.Add(gtx.Ops)
			t.Pop()
			at += it.size.X + gx
		}
		maxX = max(maxX, at-gx)
		y += lineH + gy
		line, x, lineH = line[:0], 0, 0
	}
	for _, w := range children {
		m := op.Record(gtx.Ops)
		d := w(gtx)
		it := item{m.Stop(), d.Size}
		if len(line) > 0 && x+d.Size.X > width {
			flush()
		}
		line = append(line, it)
		x += d.Size.X + gx
		lineH = max(lineH, d.Size.Y)
	}
	if len(line) > 0 {
		flush()
	}
	return D{Size: image.Pt(maxX, max(0, y-gy))}
}

// ---- text -------------------------------------------------------------------

type txt struct {
	size  unit.Sp
	c     color.NRGBA
	bold  bool
	mono  bool
	max   int // lines
	align text.Alignment
	anywhere,
	upper bool
}

func (t txt) font() font.Font {
	f := font.Font{Typeface: faceUI}
	if t.mono {
		f.Typeface = faceMono
	}
	if t.bold {
		f.Weight = font.SemiBold
	}
	return f
}

// checkFonts loads more of the fonts if s has a character that is missing.
func (u *UI) checkFonts(s string) {
	if level := levelFor(s, u.fonts); level > u.fonts {
		u.fonts = level
		u.after = append(u.after, func() {
			th, err := newTheme(u.fonts)
			if err != nil {
				slog.Warn("fonts", "err", err)
				return
			}
			u.th = th
		})
	}
}

func (u *UI) text(gtx C, s string, t txt) D {
	if t.size == 0 {
		t.size = 14
	}
	if t.c == (color.NRGBA{}) {
		t.c = cText
	}
	if t.upper {
		s = strings.ToUpper(s)
	}
	u.checkFonts(s)
	m := op.Record(gtx.Ops)
	paint.ColorOp{Color: t.c}.Add(gtx.Ops)
	material := m.Stop()
	l := widget.Label{Alignment: t.align, MaxLines: t.max, LineHeight: t.size, LineHeightScale: 1.45}
	if t.anywhere {
		l.WrapPolicy = text.WrapGraphemes
	}
	return l.Layout(gtx, u.th.Shaper, t.font(), t.size, s, material)
}

func (u *UI) label(s string, t txt) W { return func(gtx C) D { return u.text(gtx, s, t) } }

func (u *UI) hint(s string) W { return u.label(s, txt{size: 12, c: cMuted}) }

func (u *UI) h3(s string) W { return u.label(s, txt{bold: true}) }

// rich lays out words one by one: *bold* and `mono`.
func (u *UI) rich(s string, t txt) W {
	return func(gtx C) D {
		type word struct {
			s     string
			style txt
			space bool // before it
		}
		var words []word
		style, space, start := t, false, 0
		cut := func(end int) {
			if end > start {
				words = append(words, word{s[start:end], style, space})
				space = false
			}
		}
		for i := 0; i < len(s); i++ {
			switch s[i] {
			case ' ':
				cut(i)
				start, space = i+1, true
			case '*':
				cut(i)
				start, style.bold = i+1, !style.bold
			case '`':
				cut(i)
				start, style.mono = i+1, !style.mono
			}
		}
		cut(len(s))

		width := gtx.Constraints.Max.X
		gtx.Constraints.Min = image.Point{}
		size := t.size
		if size == 0 {
			size = 14
		}
		spaceW, lineH := gtx.Sp(size*.274), gtx.Sp(size*1.55)
		x, y := 0, 0
		type placed struct {
			call op.CallOp
			d    D
			x    int
		}
		var line []placed
		flush := func() {
			for _, p := range line {
				// Same baseline for every word, whatever its font.
				top := y + lineH*3/4 - (p.d.Size.Y - p.d.Baseline)
				st := op.Offset(image.Pt(p.x, top)).Push(gtx.Ops)
				p.call.Add(gtx.Ops)
				st.Pop()
			}
			line, x = line[:0], 0
			y += lineH
		}
		// Pieces without a space between them must stay together.
		for i := 0; i < len(words); {
			var group []placed
			w := 0
			for first := true; i < len(words) && (first || !words[i].space); i++ {
				ws := words[i].style
				ws.max = 1
				if ws.mono {
					ws.size = size * .87
				}
				m := op.Record(gtx.Ops)
				d := u.text(gtx, words[i].s, ws)
				group = append(group, placed{m.Stop(), d, w})
				w += d.Size.X
				if first && len(line) > 0 && !words[i].space {
					x -= spaceW
				}
				first = false
			}
			if len(line) > 0 && x+w > width {
				flush()
			}
			for _, g := range group {
				g.x += x
				line = append(line, g)
			}
			x += w + spaceW
		}
		if len(line) > 0 {
			flush()
		}
		return D{Size: image.Pt(width, y)}
	}
}

// ---- icons ------------------------------------------------------------------

type icon struct {
	x, y, size float32 // view box
	fills      []path
	strokes    []path
	width      float32
}

var (
	icLogo  = icon{x: 4, y: 4, size: 56, fills: []path{svg("M52.065 13.933A27 27 0 1 0 58.579 27.25H36.75V21.25a1.75 1.75 0 0 0 -1.75 -1.75H29a1.75 1.75 0 0 0 -1.75 1.75V27.25H21.25a1.75 1.75 0 0 0 -1.75 1.75V35a1.75 1.75 0 0 0 1.75 1.75H27.25V42.75a1.75 1.75 0 0 0 1.75 1.75H35a1.75 1.75 0 0 0 1.75 -1.75V36.75H50.913A19.5 19.5 0 1 1 46.491 18.952Z")}}
	icPrefs = lineIcon(svg("M4 7h9M19 7h1M4 17h1M11 17h9"), circle(16, 7, 2.5), circle(8, 17, 2.5))
	icTrash = lineIcon(svg("M4 7h16M9 7V4.5h6V7M6.5 7l1 12.5h9l1-12.5M10 11v5.5M14 11v5.5"))
	icShare = lineIcon(circle(18, 5.5, 2.5), circle(6, 12, 2.5), circle(18, 18.5, 2.5), svg("M8.2 10.8l7.6-4.1M8.2 13.2l7.6 4.1"))
	icSave  = lineIcon(svg("M5 4h11l3 3v13H5Z"), svg("M8 4v5h7V4M8 20v-6h8v6"))
	icMin   = icon{size: 10, width: 1, strokes: []path{svg("M0 5.5h10")}}
	icMax   = icon{size: 10, width: 1, strokes: []path{svg("M.5 .5h9v9h-9z")}}
	icBack  = icon{size: 10, width: 1, strokes: []path{svg("M.5 2.5h7v7h-7zM2.5 2.5v-2h7v7h-2")}}
	icClose = icon{size: 10, width: 1, strokes: []path{svg("M0 0l10 10M10 0L0 10")}}
	icDown  = icon{size: 10, width: 1.4, strokes: []path{svg("M1.5 3.5l3.5 3.5l3.5-3.5")}}
)

func lineIcon(p ...path) icon { return icon{size: 24, width: 1.8, strokes: p} }

func (ic icon) draw(size unit.Dp, c color.NRGBA) W {
	return func(gtx C) D {
		px := gtx.Dp(size)
		s := float32(px) / ic.size
		g := gioCanvas{gtx: gtx, scale: s, off: f32.Pt(-ic.x*s, -ic.y*s)}
		for _, p := range ic.fills {
			g.fill(p, c)
		}
		for _, p := range ic.strokes {
			g.stroke(p, ic.width, c)
		}
		return D{Size: image.Pt(px, px)}
	}
}

// steamIcon has cuts in the color of what is behind it.
func steamIcon(c, cut color.NRGBA) W {
	return func(gtx C) D {
		px := gtx.Dp(18)
		g := gioCanvas{gtx: gtx, scale: float32(px) / 24}
		g.fill(circle(12, 12, 11), c)
		g.stroke(svg("M15.6 8.4L7.9 15.6L1.6 13.2"), 2.2, cut)
		g.fill(circle(15.6, 8.4, 4), cut)
		g.fill(circle(15.6, 8.4, 2.9), c)
		g.fill(circle(15.6, 8.4, 1.7), cut)
		g.fill(circle(7.9, 15.6, 2.6), cut)
		g.fill(circle(7.9, 15.6, 1.3), c)
		return D{Size: image.Pt(px, px)}
	}
}

func dot(size unit.Dp, c color.NRGBA) W {
	return func(gtx C) D {
		px := gtx.Dp(size)
		r := float32(px) / 2
		fillPath(gtx.Ops, circle(r, r, r), c)
		return D{Size: image.Pt(px, px)}
	}
}

// ---- controls ---------------------------------------------------------------

// click returns the state of a clickable. Handlers run after the frame, so they
// can change anything without breaking the layout in progress.
func (u *UI) click(gtx C, key string, on func()) *widget.Clickable {
	b := u.clicks[key]
	if b == nil {
		b = new(widget.Clickable)
		u.clicks[key] = b
	}
	for b.Clicked(gtx) {
		if on != nil {
			u.after = append(u.after, on)
		}
	}
	return b
}

type btn struct {
	key, text, tip string
	icon           func(color.NRGBA) W
	primary, ghost bool
	small, topbar  bool
	active, danger bool
	plain          bool // no border, muted
	off            bool
	wide           bool
	badge          bool
	on             func()
}

func (u *UI) button(b btn) W {
	return func(gtx C) D {
		if b.off {
			gtx = gtx.Disabled()
		}
		ck := u.click(gtx, b.key, b.on)
		bg, line, fg := cCard, cLine, cText
		size, inset := unit.Sp(14), pads(7, 14)
		if b.ghost {
			bg = color.NRGBA{}
		}
		if b.small {
			size, inset = 12, pads(3, 10)
		}
		if b.topbar {
			size, inset = 13, pads(4, 12)
		}
		hover := ck.Hovered() && !b.off
		if hover {
			line = cMuted
		}
		switch {
		case b.primary:
			bg, line, fg = cAccent, cAccent, cWhite
		case b.active:
			bg, line, fg = cWarn, cWarn, hex("#111111")
		case b.plain:
			fg, line = cMuted, color.NRGBA{}
			if hover {
				fg, line = cText, cMuted
			}
		case b.danger && hover:
			fg, line = cWarn, cWarn
		}
		if b.off {
			defer fade(gtx, .5).Pop()
		} else {
			u.tip(ck, b.tip)
		}
		return ck.Layout(gtx, func(gtx C) D {
			if !b.off {
				pointer.CursorPointer.Add(gtx.Ops)
			}
			gtx.Constraints.Min.X = 0
			if b.wide {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
			}
			return box{bg: bg, line: line, radius: 8, inset: inset}.layout(gtx, func(gtx C) D {
				var kids []any
				if b.icon != nil {
					kids = append(kids, b.icon(fg))
				}
				if b.text != "" {
					kids = append(kids, u.label(b.text, txt{size: size, c: fg, max: 1}))
				}
				if b.badge {
					kids = append(kids, dot(8, cAccent))
				}
				return layout.Center.Layout(gtx, func(gtx C) D { return row(gtx, 7, kids...) })
			})
		})
	}
}

func fromIcon(ic icon) func(color.NRGBA) W {
	return func(c color.NRGBA) W { return ic.draw(18, c) }
}

// iconButton is a small symbol without border.
func (u *UI) iconButton(key, symbol, tip string, on func()) W {
	return func(gtx C) D {
		ck := u.click(gtx, key, on)
		u.tip(ck, tip)
		b, c := box{radius: 6, inset: pads(2, 6)}, cMuted
		if ck.Hovered() {
			b.bg, c = cCard, cText
		}
		return ck.Layout(gtx, func(gtx C) D {
			pointer.CursorPointer.Add(gtx.Ops)
			return b.layout(gtx, u.label(symbol, txt{size: 16, c: c, max: 1}))
		})
	}
}

func (u *UI) link(key, s string, on func()) W {
	return func(gtx C) D {
		ck := u.click(gtx, key, on)
		return ck.Layout(gtx, func(gtx C) D {
			pointer.CursorPointer.Add(gtx.Ops)
			return pads(4, 6).Layout(gtx, func(gtx C) D {
				d := u.text(gtx, s, txt{size: 13, c: cAccent})
				if ck.Hovered() {
					y := d.Size.Y - d.Baseline + gtx.Dp(2)
					paint.FillShape(gtx.Ops, cAccent, clip.Rect{Min: image.Pt(0, y), Max: image.Pt(d.Size.X, y+gtx.Dp(1))}.Op())
				}
				return d
			})
		})
	}
}

type option struct{ id, name string }

// segmented picks one of a few options side by side.
func (u *UI) segmented(key string, opts []option, value string, wide, off bool, on func(string)) W {
	return func(gtx C) D {
		if off {
			gtx = gtx.Disabled()
			defer fade(gtx, .45).Pop()
		}
		if !wide {
			gtx.Constraints.Min.X = 0
		}
		m := op.Record(gtx.Ops)
		var kids []layout.FlexChild
		for _, o := range opts {
			ck := u.click(gtx, key+o.id, func() { on(o.id) })
			w := func(gtx C) D {
				return ck.Layout(gtx, func(gtx C) D {
					pointer.CursorPointer.Add(gtx.Ops)
					b, c := box{inset: pads(5, 14)}, cMuted
					if o.id == value {
						b.bg = cAccentSoft
					}
					if o.id == value || ck.Hovered() {
						c = cText
					}
					return b.layout(gtx, func(gtx C) D {
						return layout.Center.Layout(gtx, u.label(o.name, txt{size: 13, c: c, max: 1}))
					})
				})
			}
			if wide {
				kids = append(kids, layout.Flexed(1, w))
			} else {
				kids = append(kids, layout.Rigid(w))
			}
		}
		d := layout.Flex{}.Layout(gtx, kids...)
		call := m.Stop()
		st := clip.UniformRRect(image.Rectangle{Max: d.Size}, gtx.Dp(8)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		st.Pop()
		box{line: cLine, radius: 8}.paint(gtx, d.Size)
		return d
	}
}

func (u *UI) toggle(key, s string, value, off bool, on func(bool)) W {
	return func(gtx C) D {
		if off {
			gtx = gtx.Disabled()
			defer fade(gtx, .5).Pop()
		}
		ck := u.click(gtx, key, func() { on(!value) })
		return ck.Layout(gtx, func(gtx C) D {
			pointer.CursorPointer.Add(gtx.Ops)
			return row(gtx, 10, func(gtx C) D {
				w, h := float32(gtx.Dp(32)), float32(gtx.Dp(18))
				bg, x := cLine, h/2
				if value {
					bg, x = cAccent, w-h/2
				}
				fillPath(gtx.Ops, rrect(0, 0, w, h, h/2), bg)
				fillPath(gtx.Ops, circle(x, h/2, h/2-float32(gtx.Dp(2))), cText)
				return D{Size: image.Pt(int(w), int(h))}
			}, u.label(s, txt{size: 13}))
		})
	}
}

// field puts a caption over a control.
func (u *UI) field(caption string, w W) W {
	return func(gtx C) D { return col(gtx, 6, u.label(caption, txt{size: 12, c: cMuted}), w) }
}

// slider edits a value in steps.
func (u *UI) slider(key string, value, lo, hi, step float64, on func(float64)) W {
	return func(gtx C) D {
		f := u.floats[key]
		if f == nil {
			f = new(widget.Float)
			u.floats[key] = f
		}
		if f.Update(gtx) {
			v := lo + float64(f.Value)*(hi-lo)
			v = float64(int((v-lo)/step+.5))*step + lo
			if v != value {
				u.after = append(u.after, func() { on(v) })
				value = v
			}
		}
		if !f.Dragging() {
			f.Value = float32((value - lo) / (hi - lo))
		}
		size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(16))
		gtx.Constraints = layout.Exact(size)
		pointer.CursorPointer.Add(gtx.Ops)
		f.Layout(gtx, layout.Horizontal, 8)
		w, mid, r, th := float32(size.X), float32(size.Y)/2, float32(gtx.Dp(7)), float32(gtx.Dp(5))
		x := r + float32((value-lo)/(hi-lo))*(w-2*r)
		fillPath(gtx.Ops, rrect(0, mid-th/2, w, th, th/2), cBg)
		fillPath(gtx.Ops, rrect(0, mid-th/2, x, th, th/2), cAccent)
		fillPath(gtx.Ops, circle(x, mid, r), cAccent)
		return D{Size: size}
	}
}

// input is a text field; placeholder shows while it is empty.
func (u *UI) input(e *widget.Editor, placeholder string, mono bool, height unit.Dp, on func(string)) W {
	return func(gtx C) D {
		for {
			ev, ok := e.Update(gtx)
			if !ok {
				break
			}
			if _, ok := ev.(widget.ChangeEvent); ok && on != nil {
				u.after = append(u.after, func() { on(e.Text()) })
			}
		}
		line := cLine
		if gtx.Focused(e) {
			line = cAccent
		}
		return box{bg: cBg, line: line, radius: 8, inset: pads(7, 10)}.layout(gtx, func(gtx C) D {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			if height > 0 {
				gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = gtx.Dp(height), gtx.Dp(height)
			}
			u.checkFonts(e.Text())
			st := material.Editor(u.th, e, placeholder)
			st.HintColor, st.SelectionColor = alpha(cMuted, .7), alpha(cAccent, .4)
			if mono {
				st.Font.Typeface, st.TextSize = faceMono, 12
			}
			return st.Layout(gtx)
		})
	}
}

// dropdown picks one of many options from a list that opens over the rest.
func (u *UI) dropdown(key string, opts []option, value string, small bool, tip string, on func(string)) W {
	return func(gtx C) D {
		open := u.openDrop == key
		ck := u.click(gtx, key, func() {
			if u.openDrop == key {
				u.openDrop = ""
			} else {
				u.openDrop, u.dropAt = key, u.cursor
			}
		})
		if !open {
			u.tip(ck, tip)
		}
		name := ""
		for _, o := range opts {
			if o.id == value {
				name = o.name
			}
		}
		size, inset := unit.Sp(14), pads(7, 10)
		if small {
			size, inset = 12, pads(3, 6)
		}
		line := cLine
		if open {
			line = cAccent
		}
		d := ck.Layout(gtx, func(gtx C) D {
			pointer.CursorPointer.Add(gtx.Ops)
			return box{bg: cBg, line: line, radius: 8, inset: inset}.layout(gtx, func(gtx C) D {
				text := u.label(name, txt{size: size, max: 1})
				if gtx.Constraints.Min.X > 0 {
					return row(gtx, 8, flex{text}, icDown.draw(10, cMuted))
				}
				return row(gtx, 8, text, icDown.draw(10, cMuted))
			})
		})
		if open {
			u.dropList(gtx, key, opts, value, size, d.Size, on)
		}
		return d
	}
}

func (u *UI) dropList(gtx C, key string, opts []option, value string, size unit.Sp, at image.Point, on func(string)) {
	m := op.Record(gtx.Ops)
	defer func() { op.Defer(gtx.Ops, m.Stop()) }()

	// Anything outside closes the list.
	far := op.Offset(image.Pt(-10000, -10000)).Push(gtx.Ops)
	out := u.click(gtx, key+"/out", func() { u.openDrop = "" })
	big := gtx
	big.Constraints = layout.Exact(image.Pt(20000, 20000))
	out.Layout(big, func(gtx C) D { return D{Size: gtx.Constraints.Min} })
	far.Pop()

	gtx.Constraints = layout.Constraints{Max: image.Pt(gtx.Dp(420), 10000)}
	items := make([]W, len(opts))
	width := at.X
	for i, o := range opts {
		probe := op.Record(gtx.Ops)
		width = max(width, u.text(gtx, o.name, txt{size: size, max: 1}).Size.X+gtx.Dp(26))
		probe.Stop()
		ck := u.click(gtx, key+"/"+o.id, func() {
			u.openDrop = ""
			if o.id != value {
				on(o.id)
			}
		})
		items[i] = func(gtx C) D {
			return ck.Layout(gtx, func(gtx C) D {
				pointer.CursorPointer.Add(gtx.Ops)
				b := box{radius: 6, inset: pads(5, 8)}
				if o.id == value {
					b.bg = cAccentSoft
				}
				if ck.Hovered() {
					b.bg = cLine
				}
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return b.layout(gtx, u.label(o.name, txt{size: size, max: 1}))
			})
		}
	}
	list := op.Record(gtx.Ops)
	d := box{bg: cPanel, line: cLine, radius: 8, inset: layout.UniformInset(4)}.layout(gtx, func(gtx C) D {
		gtx.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, 10000)}
		return col(gtx, 0, items...)
	})
	call := list.Stop()
	// Gio doesn't tell where a widget is in the window: the click does.
	y := at.Y + gtx.Dp(4)
	if int(u.dropAt.Y)+at.Y+d.Size.Y > u.size.Y {
		y = max(-d.Size.Y-gtx.Dp(4), gtx.Dp(4)-int(u.dropAt.Y))
	}
	x := 0
	if int(u.dropAt.X)+d.Size.X > u.size.X {
		x = at.X - d.Size.X
	}
	defer op.Offset(image.Pt(x, y)).Push(gtx.Ops).Pop()
	call.Add(gtx.Ops)
}

// ---- scrolling --------------------------------------------------------------

func (u *UI) list(key string) *widget.List {
	l := u.lists[key]
	if l == nil {
		l = &widget.List{List: layout.List{Axis: layout.Vertical}}
		u.lists[key] = l
	}
	return l
}

func (u *UI) scrollStyle(l *widget.List) material.ListStyle {
	st := material.List(u.th, l)
	st.AnchorStrategy = material.Overlay
	st.Indicator.Color, st.Indicator.HoverColor = alpha(cMuted, .45), alpha(cMuted, .8)
	st.Indicator.MinorWidth = 6
	return st
}

// scroll shows the items one below the other, with a margin.
func (u *UI) scroll(key string, margin layout.Inset, gap unit.Dp, items ...W) W {
	return func(gtx C) D {
		return u.scrollStyle(u.list(key)).Layout(gtx, len(items), func(gtx C, i int) D {
			in := layout.Inset{Left: margin.Left, Right: margin.Right, Bottom: gap}
			if i == 0 {
				in.Top = margin.Top
			}
			if i == len(items)-1 {
				in.Bottom = margin.Bottom
			}
			return in.Layout(gtx, func(gtx C) D {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return items[i](gtx)
			})
		})
	}
}

// ---- tooltips ---------------------------------------------------------------

const tipDelay = 600 * time.Millisecond

type tooltip struct {
	over  *widget.Clickable
	since time.Time
	text  string
	seen  bool
}

func (u *UI) tip(b *widget.Clickable, s string) {
	if s == "" || !b.Hovered() {
		return
	}
	if u.tipNow.over != b {
		u.tipNow = tooltip{over: b, since: u.now}
	}
	u.tipNow.text, u.tipNow.seen = s, true
}

func (u *UI) layoutTip(gtx C) {
	t := &u.tipNow
	if !t.seen {
		*t = tooltip{}
		return
	}
	t.seen = false
	if at := t.since.Add(tipDelay); gtx.Now.Before(at) {
		gtx.Execute(op.InvalidateCmd{At: at})
		return
	}
	gtx.Constraints = layout.Constraints{Max: image.Pt(gtx.Dp(320), 10000)}
	m := op.Record(gtx.Ops)
	d := box{bg: cBg, line: cLine, radius: 6, inset: pads(5, 8)}.layout(gtx, u.label(t.text, txt{size: 12}))
	call := m.Stop()
	p := u.cursor.Round().Add(image.Pt(gtx.Dp(8), gtx.Dp(20)))
	p.X = max(0, min(p.X, u.size.X-d.Size.X-gtx.Dp(4)))
	if p.Y+d.Size.Y > u.size.Y {
		p.Y = int(u.cursor.Y) - d.Size.Y - gtx.Dp(8)
	}
	defer op.Offset(p).Push(gtx.Ops).Pop()
	call.Add(gtx.Ops)
}
