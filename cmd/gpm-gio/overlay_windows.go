package main

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"log/slog"
	"math"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
	"unsafe"

	"gioui.org/f32"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
	"golang.org/x/image/vector"
	"golang.org/x/sys/windows"

	"gpm/internal/core"
	"gpm/internal/inputlog"
	"gpm/internal/tester"
)

// The overlay is a plain layered window painted in memory: no GPU, no Gio.

const (
	overlayWidth, overlayHeight, overlayMargin = 340, 460, 12
	overlayFrame                               = time.Second / 30
	logLines                                   = 7
)

// raster paints in memory, and draws the controllers as a canvas.
type raster struct {
	img   *image.RGBA // premultiplied, as Windows wants
	fonts *overlayFonts
	scale float32
	x, y  float32
}

type overlayFonts struct {
	fonts map[fontKind]*sfnt.Font // nil if it could not be loaded
	faces map[string]font.Face
	buf   sfnt.Buffer
	level fontLevel
}

func newOverlayFonts() (*overlayFonts, error) {
	f := &overlayFonts{}
	return f, f.load(levelLatin)
}

func (f *overlayFonts) load(level fontLevel) error {
	fonts := map[fontKind]*sfnt.Font{}
	for _, k := range []fontKind{fontNormal, fontBold} {
		b, err := loadFont(k, level)
		if err != nil {
			return err
		}
		if fonts[k], err = opentype.Parse(b); err != nil {
			return err
		}
	}
	f.fonts, f.faces, f.level = fonts, map[string]font.Face{}, level
	return nil
}

// run is a piece of text that a single font can show.
type run struct {
	s    string
	kind fontKind
}

// split sends what the text font lacks, such as the PlayStation buttons, to the
// one with symbols, which is only loaded then.
func (f *overlayFonts) split(s string, bold bool) (out []run) {
	if level := levelFor(s, f.level); level > f.level {
		if err := f.load(level); err != nil {
			slog.Warn("overlay fonts", "err", err)
			f.level = level // do not try again
		}
	}
	kind := fontNormal
	if bold {
		kind = fontBold
	}
	src := f.fonts[kind]
	for _, c := range s {
		k := kind
		if i, err := src.GlyphIndex(&f.buf, c); (err != nil || i == 0) && f.loadSymbols() {
			k = fontSymbols
		}
		if n := len(out); n > 0 && out[n-1].kind == k {
			out[n-1].s += string(c)
		} else {
			out = append(out, run{string(c), k})
		}
	}
	return out
}

func (f *overlayFonts) loadSymbols() bool {
	if _, tried := f.fonts[fontSymbols]; !tried {
		f.fonts[fontSymbols] = nil
		b, err := loadFont(fontSymbols, f.level)
		if err == nil {
			f.fonts[fontSymbols], err = opentype.Parse(b)
		}
		if err != nil {
			slog.Warn("overlay symbols", "err", err)
		}
	}
	return f.fonts[fontSymbols] != nil
}

func (f *overlayFonts) face(px float32, kind fontKind) font.Face {
	key := fmt.Sprintf("%.1f %v", px, kind)
	if f.faces[key] == nil {
		face, err := opentype.NewFace(f.fonts[kind], &opentype.FaceOptions{Size: float64(px), DPI: 72, Hinting: font.HintingNone})
		if err != nil { // the font was already parsed: only a bad size gets here
			slog.Error("overlay font", "err", err)
			return nil
		}
		f.faces[key] = face
	}
	return f.faces[key]
}

func (r raster) at(x, y float32) (float32, float32) { return x*r.scale + r.x, y*r.scale + r.y }

func (r raster) fill(p path, c color.NRGBA) {
	lox, loy, hix, hiy := float32(math.Inf(1)), float32(math.Inf(1)), float32(math.Inf(-1)), float32(math.Inf(-1))
	for _, s := range p {
		n := map[byte]int{'M': 1, 'L': 1, 'C': 3}[s.op]
		for _, q := range s.p[:n] {
			x, y := r.at(q.X, q.Y)
			lox, loy, hix, hiy = min(lox, x), min(loy, y), max(hix, x), max(hiy, y)
		}
	}
	if lox > hix {
		return
	}
	b := image.Rect(int(math.Floor(float64(lox))), int(math.Floor(float64(loy))),
		int(math.Ceil(float64(hix))), int(math.Ceil(float64(hiy)))).Intersect(r.img.Bounds())
	if b.Empty() {
		return
	}
	z := vector.NewRasterizer(b.Dx(), b.Dy())
	pt := func(s seg, i int) (float32, float32) {
		x, y := r.at(s.p[i].X, s.p[i].Y)
		return x - float32(b.Min.X), y - float32(b.Min.Y)
	}
	for _, s := range p {
		switch s.op {
		case 'M':
			x, y := pt(s, 0)
			z.ClosePath()
			z.MoveTo(x, y)
		case 'L':
			x, y := pt(s, 0)
			z.LineTo(x, y)
		case 'C':
			ax, ay := pt(s, 0)
			bx, by := pt(s, 1)
			cx, cy := pt(s, 2)
			z.CubeTo(ax, ay, bx, by, cx, cy)
		case 'Z':
			z.ClosePath()
		}
	}
	z.ClosePath()
	z.Draw(r.img, b, image.NewUniform(c), image.Point{})
}

// stroke fills one small rectangle per piece of the line. At the size of the
// overlay the joints don't show.
func (r raster) stroke(p path, width float32, c color.NRGBA) {
	width = max(width, 1/r.scale) // never thinner than a pixel
	var out path
	var cur, start [2]float32
	line := func(x, y float32) {
		dx, dy := x-cur[0], y-cur[1]
		if n := float32(math.Hypot(float64(dx), float64(dy))); n > 1e-4 {
			e := width / 2 / n
			nx, ny := -dy*e, dx*e
			out.move(cur[0]+nx, cur[1]+ny)
			out.line(cur[0]-nx, cur[1]-ny)
			out.line(x-nx, y-ny)
			out.line(x+nx, y+ny)
			out.close()
		}
		cur = [2]float32{x, y}
	}
	for _, s := range p {
		switch s.op {
		case 'M':
			cur = [2]float32{s.p[0].X, s.p[0].Y}
			start = cur
		case 'L':
			line(s.p[0].X, s.p[0].Y)
		case 'C':
			a := cur
			const steps = 6
			for i := 1; i <= steps; i++ {
				t := float32(i) / steps
				k := 1 - t
				w := [4]float32{k * k * k, 3 * k * k * t, 3 * k * t * t, t * t * t}
				line(w[0]*a[0]+w[1]*s.p[0].X+w[2]*s.p[1].X+w[3]*s.p[2].X, w[0]*a[1]+w[1]*s.p[0].Y+w[2]*s.p[1].Y+w[3]*s.p[2].Y)
			}
		case 'Z':
			line(start[0], start[1])
		}
	}
	r.fill(out, c)
}

func (r raster) text(s string, x, y, size float32, bold bool, c color.NRGBA) {
	if size*r.scale < 5 {
		return // unreadable
	}
	r.write(s, x-r.width(s, size, bold)/2, y, size, bold, c)
}

func (r raster) width(s string, size float32, bold bool) float32 {
	var w fixed.Int26_6
	for _, p := range r.fonts.split(s, bold) {
		w += font.MeasureString(r.fonts.face(size*r.scale, p.kind), p.s)
	}
	return float32(w) / 64 / r.scale
}

// write starts at x, with the baseline on y, and returns where it ended.
func (r raster) write(s string, x, y, size float32, bold bool, c color.NRGBA) float32 {
	px, py := r.at(x, y)
	d := font.Drawer{Dst: r.img, Src: image.NewUniform(c),
		Dot: fixed.Point26_6{X: fixed.Int26_6(px * 64), Y: fixed.Int26_6(py * 64)}}
	for _, p := range r.fonts.split(s, bold) {
		d.Face = r.fonts.face(size*r.scale, p.kind)
		d.DrawString(p.s)
	}
	return (float32(d.Dot.X)/64 - r.x) / r.scale
}

// cut shortens a text to fit in a width.
func (r raster) cut(s string, size float32, bold bool, width float32) string {
	if r.width(s, size, bold) <= width {
		return s
	}
	runes := []rune(s)
	for len(runes) > 0 && r.width(string(runes)+"…", size, bold) > width {
		runes = runes[:len(runes)-1]
	}
	return string(runes) + "…"
}

// ---- contents ---------------------------------------------------------------

type overlayState struct {
	devices  []core.DeviceView
	live     map[string]tester.State
	off      map[string]bool // about to turn themselves off
	settings Settings
	log      []inputlog.Event
	warnings int
}

// draw paints the cards from the top or the bottom of the corner.
func (s *overlayState) draw(img *image.RGBA, fonts *overlayFonts, scale float32, now time.Time) {
	draw.Draw(img, img.Bounds(), image.Transparent, image.Point{}, draw.Src)
	r := raster{img: img, fonts: fonts, scale: scale}
	w, h := float32(img.Rect.Dx())/scale, float32(img.Rect.Dy())/scale
	right, bottom := strings.HasSuffix(s.settings.Corner, "right"), strings.HasPrefix(s.settings.Corner, "bottom")
	back := color.NRGBA{17, 19, 24, 209}

	type card struct {
		h    float32
		draw func(y float32)
	}
	var cards []card
	place := func(cw float32) float32 {
		if right {
			return w - cw
		}
		return 0
	}
	// A stripe on the left with the color of the controller.
	frame := func(x, y, cw, ch float32, bg, c color.NRGBA) {
		r.fill(rrect(x, y, cw, ch, 10), bg)
		var stripe path
		k := float32(10 * (1 - kappa))
		stripe.move(x+4, y+2)
		stripe.line(x+4, y+ch-2)
		stripe.cube(f32.Pt(x+k, y+ch-1), f32.Pt(x, y+ch-k), f32.Pt(x, y+ch-10))
		stripe.line(x, y+10)
		stripe.cube(f32.Pt(x, y+k), f32.Pt(x+k, y+1), f32.Pt(x+4, y+2))
		stripe.close()
		r.fill(stripe, c)
	}
	if len(s.devices) == 0 {
		const msg = "Nenhum controle conectado"
		cards = append(cards, card{29, func(y float32) {
			cw := r.width(msg, 13, false) + 28
			x := place(cw)
			frame(x, y, cw, 29, back, cLine)
			r.write(msg, x+16, y+19, 13, false, cMuted)
		}})
	}
	for _, d := range s.devices {
		ch := float32(48)
		off := s.off[d.ID]
		cards = append(cards, card{ch, func(y float32) {
			const note = "Sem uso: vai desligar em cerca de 1 min"
			st := idle
			if v, ok := s.live[d.ID]; ok && s.settings.OverlayInputs {
				st = v
			}
			ps := readPad(st, d.Profile, mapOf(d))
			bg, c := back, colorOf(d.Profile)
			if len(ps.on) > 0 || len(st.Buttons) > 0 {
				bg = color.NRGBA{38, 46, 66, 230}
			}
			name := r.cut(displayName(d), 13, true, w-96)
			tw := r.width(name, 13, true)
			if off {
				tw, c = max(tw, r.width(note, 12, false)), cWarn
			}
			cw := min(w, 84+tw+12)
			x := place(cw)
			dst := r
			if off { // blinks
				dst.img = image.NewRGBA(img.Rect)
			}
			keep := r
			r = dst
			frame(x, y, cw, ch, bg, c)
			pad := dst
			pad.scale = scale * 62 / padW
			pad.x, pad.y = (x+12)*scale, (y+5.4)*scale
			drawPad(pad, d.Profile, ps, s.settings.ColorDrawings, "")
			if off {
				r.write(name, x+84, y+21, 13, true, cText)
				r.write(note, x+84, y+37, 12, false, cWarn)
				t := float64(now.UnixMilli()%2000) / 1000 // down and up
				a := 1 - .7*(1-math.Cos(t*math.Pi))/2
				draw.DrawMask(img, img.Rect, dst.img, image.Point{}, image.NewUniform(color.Alpha{uint8(a * 255)}), image.Point{}, draw.Over)
			} else {
				r.write(name, x+84, y+28.5, 13, true, cText)
			}
			r = keep
		}})
	}
	if s.settings.Debug {
		lines := s.log
		if !s.settings.OverlayInputs {
			lines = nil // still counted and recorded, but not revealed
		}
		ch := 35 + float32(len(lines))*17
		if len(lines) > 0 {
			ch += 6
		}
		cards = append(cards, card{ch, func(y float32) {
			r.fill(rrect(0, y, w, ch, 10), back)
			r.fill(circle(16.5, y+17.5, 4.5), cErr)
			r.write("Gravando botões", 29, y+22, 13, true, cText)
			if s.warnings > 0 {
				n := fmt.Sprintf("⚠ %d", s.warnings)
				r.write(n, w-12-r.width(n, 13, false), y+22, 13, false, cWarn)
			}
			for i, e := range lines {
				ly, c := y+46+float32(i)*17, cMuted
				if e.Note != "" {
					c = cWarn
				}
				x := r.write(e.Device+": "+e.Kind, 12, ly, 12, false, c)
				if e.Input != "" {
					in := " " + e.Input
					if e.Label != "" {
						in += " (" + e.Label + ")"
					}
					ic := cText
					if e.Note != "" {
						ic = cWarn
					}
					x = r.write(in, x, ly, 12, true, ic)
				}
				tail := ""
				if e.Kind == "soltou" && e.Ms >= 0 {
					tail = fmt.Sprintf(" %d ms", e.Ms)
				}
				if e.Note != "" {
					tail += " — " + e.Note
				}
				if tail != "" && x < w-24 {
					r.write(r.cut(tail, 12, false, w-12-x), x, ly, 12, false, c)
				}
			}
		}})
	}
	y := float32(0)
	for _, c := range cards {
		if bottom {
			c.draw(h - y - c.h)
		} else {
			c.draw(y)
		}
		y += c.h + 6
	}
}

// ---- window -----------------------------------------------------------------

// Overlay shows and hides the window as the settings change.
type Overlay struct {
	b     *Backend
	kick  chan struct{}
	quit  chan struct{}
	done  chan struct{}
	mu    sync.Mutex // guards state
	state overlayState
}

func startOverlay(b *Backend) *Overlay {
	o := &Overlay{b: b, kick: make(chan struct{}, 1), quit: make(chan struct{}), done: make(chan struct{})}
	o.state = overlayState{live: map[string]tester.State{}, off: map[string]bool{}, settings: b.settings(), devices: b.devices()}
	b.subscribe(o.onEvent)
	go o.run()
	return o
}

func (o *Overlay) close() { close(o.quit); <-o.done }

func (o *Overlay) wake() {
	select {
	case o.kick <- struct{}{}:
	default:
	}
}

func (o *Overlay) onEvent(e any) {
	var list []core.DeviceView
	var set Settings
	switch e.(type) { // outside the lock: these read the store
	case evDevices, evProfiles:
		list = o.b.devices()
	case evSettings:
		set = o.b.settings()
	}
	o.mu.Lock()
	s := &o.state
	switch e := e.(type) {
	case evDevices, evProfiles:
		s.devices = list
	case evSettings:
		if set.Debug && !s.settings.Debug {
			s.log, s.warnings = nil, 0
		}
		s.settings = set
	case evState:
		s.live[e.st.DeviceID] = e.st
	case evStatus:
		for _, st := range e.list {
			if !st.Running {
				delete(s.live, st.DeviceID)
			}
		}
	case evDebug:
		if strings.HasPrefix(e.e.Note, "possível") || strings.HasPrefix(e.e.Note, "toque") {
			s.warnings++
		}
		s.log = append(s.log, e.e)
		if len(s.log) > logLines {
			s.log = slices.Delete(s.log, 0, len(s.log)-logLines)
		}
	default:
		o.mu.Unlock()
		return
	}
	on := s.settings.Overlay
	o.mu.Unlock()
	if _, frequent := e.(evState); on || !frequent {
		o.wake()
	}
}

// run owns the window: Windows ties it to one thread.
func (o *Overlay) run() {
	defer close(o.done)
	runtime.LockOSThread()
	setThreadDPIAware()
	var win *layered
	var fonts *overlayFonts
	defer func() { win.destroy() }()
	power := time.NewTicker(time.Second)
	defer power.Stop()
	pump := time.NewTicker(100 * time.Millisecond) // the window gets few messages
	pump.Stop()
	defer pump.Stop()
	for {
		blinking := false
		o.mu.Lock()
		on := o.state.settings.Overlay
		if !on && win != nil {
			win.destroy()
			win, fonts = nil, nil
			pump.Stop()
		}
		if on && win == nil {
			var err error
			if fonts, err = newOverlayFonts(); err == nil {
				win, err = newLayered(overlayWidth, overlayHeight)
			}
			if err != nil {
				slog.Error("overlay", "err", err)
			} else {
				pump.Reset(100 * time.Millisecond)
			}
		}
		if win != nil {
			o.state.draw(win.img, fonts, win.scale, time.Now())
			corner := o.state.settings.Corner
			blinking = len(o.state.off) > 0
			o.mu.Unlock()
			win.show(corner)
			time.Sleep(overlayFrame)
		} else {
			o.mu.Unlock()
		}
		for waiting := true; waiting; {
			waiting = false
			select {
			case <-o.quit:
				return
			case <-o.kick:
			case <-power.C:
				waiting = !(win != nil && o.refreshPower())
			case <-pump.C:
				pumpMessages()
				waiting = !blinking
			}
		}
	}
}

// refreshPower tells if a warning has to appear or go away.
func (o *Overlay) refreshPower() (changed bool) {
	off := map[string]bool{}
	for id, p := range o.b.power() {
		if p.TurningOff {
			off[id] = true
		}
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	changed = len(off) != len(o.state.off)
	for id := range off {
		changed = changed || !o.state.off[id]
	}
	o.state.off = off
	return changed
}

// layered is a window that lets the clicks pass and never takes the focus.
type layered struct {
	hwnd  uintptr
	dc    uintptr
	bmp   uintptr
	img   *image.RGBA // over the memory of bmp
	scale float32
}

func newLayered(w, h int) (*layered, error) {
	const (
		exStyle = 0x8 | 0x20 | 0x80 | 0x80000 | 0x8000000 // topmost, transparent, toolwindow, layered, noactivate
		popup   = 0x80000000
	)
	class, err := registerClass("GPMGioOverlay", windows.NewCallback(func(h, m, wp, lp uintptr) uintptr {
		r, _, _ := procDefWindowProc.Call(h, m, wp, lp)
		return r
	}))
	if err != nil {
		return nil, err
	}
	hwnd, _, err := procCreateWindowEx.Call(exStyle, uintptr(unsafe.Pointer(class)), 0, popup, 0, 0, 0, 0, 0, 0, 0, 0)
	if hwnd == 0 {
		return nil, err
	}
	dpi, _, _ := procGetDpiForWindow.Call(hwnd)
	l := &layered{hwnd: hwnd, scale: max(1, float32(dpi)/96)}
	pw, ph := int(float32(w)*l.scale), int(float32(h)*l.scale)
	l.dc, _, _ = procCreateCompatibleDC.Call(0)
	info := struct {
		size                              uint32
		w, h                              int32
		planes, bits                      uint16
		compress, image, xp, yp, used, im uint32
	}{size: 40, w: int32(pw), h: -int32(ph), planes: 1, bits: 32}
	var bits unsafe.Pointer
	l.bmp, _, err = procCreateDIBSection.Call(l.dc, uintptr(unsafe.Pointer(&info)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if l.bmp == 0 {
		l.destroy()
		return nil, err
	}
	l.img = &image.RGBA{Pix: unsafe.Slice((*byte)(bits), pw*ph*4), Stride: pw * 4, Rect: image.Rect(0, 0, pw, ph)}
	procSelectObject.Call(l.dc, l.bmp)
	return l, nil
}

func (l *layered) destroy() {
	if l == nil {
		return
	}
	procDestroyWindow.Call(l.hwnd)
	procDeleteDC.Call(l.dc)
	procDeleteObject.Call(l.bmp)
	l.img = nil
}

// show puts what was drawn on the screen. It leaves the image in the order of
// colors of Windows: the next drawing has to start from scratch.
func (l *layered) show(corner string) {
	for i := 0; i+3 < len(l.img.Pix); i += 4 {
		l.img.Pix[i], l.img.Pix[i+2] = l.img.Pix[i+2], l.img.Pix[i]
	}
	var area windows.Rect
	const getWorkArea = 0x30
	procSystemParametersInfo.Call(getWorkArea, 0, uintptr(unsafe.Pointer(&area)), 0)
	m := int32(overlayMargin * l.scale)
	size := [2]int32{int32(l.img.Rect.Dx()), int32(l.img.Rect.Dy())}
	at := [2]int32{area.Left + m, area.Top + m}
	if strings.HasSuffix(corner, "right") {
		at[0] = area.Right - size[0] - m
	}
	if strings.HasPrefix(corner, "bottom") {
		at[1] = area.Bottom - size[1] - m
	}
	var origin [2]int32
	blend := [4]byte{0, 0, 255, 1} // over, whole window at full opacity, alpha of each pixel
	const useAlpha, showNoActivate = 2, 4
	if ok, _, err := procUpdateLayeredWindow.Call(l.hwnd, 0, uintptr(unsafe.Pointer(&at)), uintptr(unsafe.Pointer(&size)), l.dc,
		uintptr(unsafe.Pointer(&origin)), 0, uintptr(unsafe.Pointer(&blend)), useAlpha); ok == 0 {
		slog.Error("overlay", "err", err)
	}
	procShowWindow.Call(l.hwnd, showNoActivate)
}
