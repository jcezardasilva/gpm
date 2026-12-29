package main

import (
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"io"
	"log/slog"
	"maps"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"gioui.org/f32"
	"gioui.org/io/clipboard"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"gpm/internal/core"
	"gpm/internal/profiles"
	"gpm/internal/tester"
)

var busLabel = map[string]string{"usb": "USB", "bluetooth": "Bluetooth", "ble": "Bluetooth LE", "unknown": "Desconhecido"}

// look is what the web version keeps in localStorage.
type look struct {
	Row         bool `json:"row"`         // controllers in a line instead of a grid
	OfflineMenu bool `json:"offlineMenu"` // disconnected controllers in the sidebar
	NoSidebar   bool `json:"noSidebar"`
}

type toast struct {
	title, sub string
	off        bool
	until      time.Time
}

// UI is the main window. Only its goroutine touches it, except for post.
type UI struct {
	b        *Backend
	th       *material.Theme
	fonts    fontLevel // see checkFonts
	lookPath string
	wake     func()              // asks for a frame
	perform  func(system.Action) // minimize, maximize...
	owner    uintptr             // window handle, for the Windows dialogs

	mu    sync.Mutex
	queue []func()

	// widgets
	clicks   map[string]*widget.Clickable
	floats   map[string]*widget.Float
	lists    map[string]*widget.List
	after    []func()
	openDrop string
	dropAt   f32.Point
	cursor   f32.Point
	size     image.Point
	metric   float32
	now      time.Time
	tipNow   tooltip
	copied   string
	focus    event.Tag

	// data
	devices  []core.DeviceView
	profiles []profiles.Profile
	settings Settings
	live     map[string]tester.State
	status   map[string]tester.Status
	power    map[string]core.Power
	look     look

	// screens
	selected    string // controller open in the panel; empty = mosaic
	help        bool
	prefs       bool
	dialog      W
	onEscape    func()
	maximized   bool
	toasts      []toast
	flash       map[string]time.Time
	lastColumns int

	// panel
	draft   profiles.Profile
	dirty   bool
	mapping string // logical button waiting for an input
	held    []string
	alias   widget.Editor
	vib     float64
}

func newUI(b *Backend, th *material.Theme, lookPath string) *UI {
	u := &UI{
		b: b, th: th, lookPath: lookPath, wake: func() {}, perform: func(system.Action) {},
		clicks: map[string]*widget.Clickable{}, floats: map[string]*widget.Float{}, lists: map[string]*widget.List{},
		live: map[string]tester.State{}, status: map[string]tester.Status{}, power: map[string]core.Power{},
		flash: map[string]time.Time{}, vib: 1, now: time.Now(),
	}
	u.alias.SingleLine, u.alias.MaxLen = true, 48
	if data, err := os.ReadFile(lookPath); err == nil {
		if err := json.Unmarshal(data, &u.look); err != nil {
			slog.Warn("look", "err", err)
		}
	}
	u.settings = b.settings()
	u.reload()
	u.setStatus(b.testers.Status())
	return u
}

func (u *UI) saveLook() {
	data, err := json.Marshal(u.look)
	if err == nil {
		err = os.WriteFile(u.lookPath, data, 0o644)
	}
	if err != nil {
		u.fail("Não foi possível salvar a preferência", err)
	}
}

// post runs f in the goroutine of the window, before the next frame.
func (u *UI) post(f func()) {
	u.mu.Lock()
	u.queue = append(u.queue, f)
	u.mu.Unlock()
	u.wake()
}

// run does something slow in the background and then f, if there is any.
func (u *UI) run(slow func() func()) {
	go func() {
		if f := slow(); f != nil {
			u.post(f)
		}
	}()
}

func (u *UI) drain() {
	u.mu.Lock()
	q := u.queue
	u.queue = nil
	u.mu.Unlock()
	for _, f := range q {
		f()
	}
}

// onEvent receives the events of the backend.
func (u *UI) onEvent(e any) {
	u.post(func() {
		switch e := e.(type) {
		case evDevices, evProfiles:
			u.reload()
		case evSettings:
			u.settings = u.b.settings()
		case evConnected:
			u.toast("Controle conectado", displayName(e.d)+" · "+busLabel[string(e.d.Bus)], false)
		case evDisconnected:
			u.toast("Controle desconectado", displayName(e.d), true)
		case evFocus:
			u.reload()
			if u.selected == "" { // unless one is being mapped
				u.flashTile(e.id)
			}
		case evState:
			if u.mapping != "" && e.st.DeviceID == u.selected {
				u.capture(e.st.Buttons)
			}
			u.live[e.st.DeviceID] = e.st
		case evStatus:
			u.setStatus(e.list)
		case evSteam:
			if e.err != nil {
				u.fail("Erro ao regravar na Steam", e.err)
			} else {
				u.toast("Steam fechada", "Mapeamento gravado de novo. Pode abrir a Steam.", false)
			}
		case evSummary:
			u.showSummary(e.s)
		}
	})
}

func (u *UI) toast(title, sub string, off bool) {
	u.toasts = append(u.toasts, toast{title, sub, off, time.Now().Add(4500 * time.Millisecond)})
}

func (u *UI) fail(title string, err error) { u.toast(title, err.Error(), true) }

// try reports the error of a quick action.
func (u *UI) try(title string, err error) {
	if err != nil {
		u.fail(title, err)
	}
}

// ---- state ------------------------------------------------------------------

func (u *UI) current() *core.DeviceView {
	for i := range u.devices {
		if u.devices[i].ID == u.selected {
			return &u.devices[i]
		}
	}
	return nil
}

func (u *UI) reload() {
	u.devices = u.b.devices()
	u.profiles = u.b.store.List()
	for id := range u.live {
		if !slices.ContainsFunc(u.devices, func(d core.DeviceView) bool { return d.ID == id }) {
			delete(u.live, id)
		}
	}
	u.refreshPower()
	if d := u.current(); d == nil {
		u.selected, u.mapping, u.dirty = "", "", false
	} else if !u.dirty {
		u.loadDraft(*d)
	}
}

func (u *UI) refreshPower() {
	u.run(func() func() {
		p := u.b.power()
		return func() { u.power = p }
	})
}

func (u *UI) setStatus(list []tester.Status) {
	u.status = map[string]tester.Status{}
	for _, s := range list {
		u.status[s.DeviceID] = s
	}
	for id := range u.live {
		if !u.status[id].Running {
			delete(u.live, id)
		}
	}
}

func (u *UI) state(id string) tester.State {
	if st, ok := u.live[id]; ok {
		return st
	}
	return idle
}

func (u *UI) offline() (out []profiles.Profile) {
	for _, p := range u.profiles {
		if !slices.ContainsFunc(u.devices, func(d core.DeviceView) bool { return d.Key == p.Key }) {
			out = append(out, p)
		}
	}
	return out
}

func (u *UI) offlineInMenu() bool { return u.look.OfflineMenu && !u.look.NoSidebar }

func (u *UI) loadDraft(d core.DeviceView) {
	u.draft = d.Profile
	u.draft.ButtonMap = maps.Clone(mapOf(d))
	u.dirty = false
	if u.alias.Text() != u.draft.Alias {
		u.alias.SetText(u.draft.Alias)
	}
}

func (u *UI) openPanel(id string) {
	u.help, u.selected, u.mapping = false, id, ""
	if d := u.current(); d != nil {
		u.loadDraft(*d)
	}
	u.list("panel").Position = layout.Position{}
}

// closePanel returns to the mosaic and then calls next, unless the user
// prefers to keep editing.
func (u *UI) closePanel(next func()) {
	done := func() {
		u.help, u.selected, u.mapping, u.dirty = false, "", "", false
		if next != nil {
			next()
		}
	}
	if u.selected != "" && u.dirty {
		u.confirm("Descartar alterações não salvas?", "Descartar", done)
		return
	}
	done()
}

func (u *UI) openHelp(notFound bool) {
	u.closePanel(func() {
		u.help = true
		l := u.list("help")
		l.Position = layout.Position{}
		if notFound {
			l.ScrollTo(helpNotFound + 2) // after the back button and the title
		}
	})
}

func (u *UI) flashTile(id string) {
	u.flash[id] = time.Now()
	if i := slices.IndexFunc(u.devices, func(d core.DeviceView) bool { return d.ID == id }); i >= 0 {
		u.list("tiles").ScrollTo(i / max(1, u.columns()))
	}
}

func (u *UI) rescan() {
	before := map[string]bool{}
	for _, d := range u.devices {
		before[d.ID] = true
	}
	u.run(func() func() {
		u.b.watcher.Rescan()
		return func() {
			u.reload()
			for _, d := range u.devices {
				if !before[d.ID] {
					return
				}
			}
			u.toast("Busca concluída", "Nenhum controle novo encontrado.", true)
		}
	})
}

// seenText tells when a controller was used. Imported ones have the zero date.
func seenText(p profiles.Profile) string {
	if p.LastSeen.IsZero() {
		return "importado"
	}
	return "visto em " + p.LastSeen.Local().Format("02/01/2006, 15:04")
}

func (u *UI) pxPerDp() float32 { return u.metric }

// ---- frame ------------------------------------------------------------------

// Layout draws the window.
func (u *UI) Layout(gtx C) {
	shapes.next()
	u.drain()
	u.size, u.now, u.metric = gtx.Constraints.Max, gtx.Now, gtx.Metric.PxPerDp
	gtx.Constraints = layout.Exact(u.size)
	for {
		if _, ok := gtx.Event(key.Filter{Name: key.NameEscape}); !ok {
			break
		}
		u.after = append(u.after, u.escape)
	}
	for {
		e, ok := gtx.Event(pointer.Filter{Target: &u.cursor, Kinds: pointer.Move | pointer.Press | pointer.Drag})
		if !ok {
			break
		}
		if e, ok := e.(pointer.Event); ok {
			u.cursor = e.Position
		}
	}
	root := clip.Rect{Max: u.size}.Push(gtx.Ops)
	paint.Fill(gtx.Ops, cBg)
	event.Op(gtx.Ops, &u.cursor)
	u.window(gtx)
	u.layoutToasts(gtx)
	u.layoutTip(gtx)
	root.Pop()

	if u.copied != "" {
		gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(u.copied))})
		u.copied = ""
	}
	if u.focus != nil {
		gtx.Execute(key.FocusCmd{Tag: u.focus})
		u.focus = nil
	}
	if len(u.after) > 0 {
		todo := u.after
		u.after = nil
		for _, f := range todo {
			f()
		}
		gtx.Execute(op.InvalidateCmd{})
	}
}

func (u *UI) escape() {
	switch {
	case u.openDrop != "":
		u.openDrop = ""
	case u.dialog != nil:
		if u.onEscape != nil {
			u.onEscape()
		}
	case u.prefs:
		u.prefs = false
	}
}

func (u *UI) window(gtx C) {
	bar := u.look.NoSidebar || u.settings.CustomTitleBar
	modal := u.dialog != nil || u.prefs
	page := gtx
	if modal {
		page = gtx.Disabled()
	}
	top := 0
	if bar {
		top = gtx.Dp(44)
		tb := gtx
		tb.Constraints = layout.Exact(image.Pt(u.size.X, top))
		u.topbar(tb, page)
	}
	st := op.Offset(image.Pt(0, top)).Push(gtx.Ops)
	page.Constraints = layout.Exact(image.Pt(u.size.X, u.size.Y-top))
	var kids []layout.FlexChild
	if !u.look.NoSidebar {
		kids = append(kids, layout.Rigid(func(gtx C) D { return u.sidebar(gtx, bar) }))
	}
	kids = append(kids, layout.Flexed(1, u.main))
	layout.Flex{}.Layout(page, kids...)
	st.Pop()

	if !modal {
		return
	}
	// Dialogs leave the window controls in sight.
	if !u.settings.CustomTitleBar {
		top = 0
	}
	defer op.Offset(image.Pt(0, top)).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(image.Pt(u.size.X, u.size.Y-top))
	if u.prefs {
		g := gtx
		if u.dialog != nil {
			g = gtx.Disabled()
		}
		u.scrim(g, "prefs/out", .35, func() { u.prefs = false })
		u.drawer(g)
	}
	if u.dialog != nil {
		u.scrim(gtx, "dialog/out", .55, nil)
		u.layoutDialog(gtx)
	}
}

func (u *UI) scrim(gtx C, key string, a float32, on func()) {
	u.click(gtx, key, on).Layout(gtx, func(gtx C) D {
		paint.FillShape(gtx.Ops, alpha(color.NRGBA{A: 255}, 1-(1-a)*(1-a)), clip.Rect{Max: gtx.Constraints.Max}.Op())
		return D{Size: gtx.Constraints.Max}
	})
}

func (u *UI) layoutToasts(gtx C) {
	u.toasts = slices.DeleteFunc(u.toasts, func(t toast) bool { return !gtx.Now.Before(t.until) })
	if len(u.toasts) == 0 {
		return
	}
	gtx.Execute(op.InvalidateCmd{At: u.toasts[0].until})
	items := make([]W, len(u.toasts))
	for i, t := range u.toasts {
		items[i] = func(gtx C) D {
			gtx.Constraints.Min.X = gtx.Dp(240)
			m := op.Record(gtx.Ops)
			d := box{bg: cCard, line: cLine, radius: 8, inset: pads(10, 16)}.layout(gtx, func(gtx C) D {
				return col(gtx, 0, u.label(t.title, txt{bold: true}), u.label(t.sub, txt{size: 12, c: cMuted}))
			})
			call := m.Stop()
			call.Add(gtx.Ops)
			c := cOk
			if t.off {
				c = cWarn
			}
			defer clip.Rect{Max: image.Pt(gtx.Dp(4), d.Size.Y)}.Push(gtx.Ops).Pop()
			fillPath(gtx.Ops, rrect(0, 0, float32(d.Size.X), float32(d.Size.Y), float32(gtx.Dp(8))), c)
			return d
		}
	}
	gtx.Constraints = layout.Constraints{Max: image.Pt(gtx.Dp(420), u.size.Y)}
	m := op.Record(gtx.Ops)
	d := col(gtx, 8, items...)
	call := m.Stop()
	defer op.Offset(u.size.Sub(d.Size).Sub(image.Pt(gtx.Dp(18), gtx.Dp(18)))).Push(gtx.Ops).Pop()
	call.Add(gtx.Ops)
}

// ---- top bar and sidebar ----------------------------------------------------

func (u *UI) actions(topbar bool) (rescan, imp, help, prefs W) {
	rescan = u.iconButton("rescan", "⟳", "Procurar novamente", u.rescan)
	imp = u.button(btn{key: "import", text: "Importar perfil", ghost: true, small: !topbar, topbar: topbar, on: u.openImport})
	help = u.button(btn{key: "help", text: "Ajuda", ghost: true, small: !topbar, topbar: topbar, on: func() { u.openHelp(false) }})
	prefs = u.button(btn{key: "prefs", text: "Preferências", icon: fromIcon(icPrefs), topbar: topbar, wide: !topbar,
		on: func() { u.prefs = true }})
	return
}

// topbar replaces the title bar of Windows, the sidebar or both. page is
// disabled while a dialog is open, but the window controls are not.
func (u *UI) topbar(gtx, page C) {
	size := gtx.Constraints.Max
	paint.FillShape(gtx.Ops, cPanel, clip.Rect{Max: size}.Op())
	paint.FillShape(gtx.Ops, cLine, clip.Rect{Min: image.Pt(0, size.Y-gtx.Dp(1)), Max: size}.Op())

	m := op.Record(gtx.Ops)
	gtx.Constraints.Min.X = 0
	right := layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			if !u.look.NoSidebar {
				return D{}
			}
			page.Constraints = gtx.Constraints
			page.Constraints.Min = image.Point{}
			rescan, imp, help, prefs := u.actions(true)
			return layout.Inset{Right: 12}.Layout(page, func(gtx C) D { return row(gtx, 8, rescan, imp, help, prefs) })
		}),
		layout.Rigid(func(gtx C) D {
			if !u.settings.CustomTitleBar {
				return D{}
			}
			ic, tip, act := icMax, "Maximizar", system.ActionMaximize
			if u.maximized {
				ic, tip, act = icBack, "Restaurar", system.ActionUnmaximize
			}
			return layout.Flex{}.Layout(gtx,
				layout.Rigid(u.winButton("win/min", icMin, "Minimizar", system.ActionMinimize)),
				layout.Rigid(u.winButton("win/max", ic, tip, act)),
				layout.Rigid(u.winButton("win/close", icClose, "Fechar (o GPM continua na bandeja)", system.ActionClose)))
		}))
	call := m.Stop()

	left := image.Pt(size.X-right.Size.X, size.Y)
	if u.settings.CustomTitleBar {
		st := clip.Rect{Max: left}.Push(gtx.Ops)
		system.ActionInputOp(system.ActionMove).Add(gtx.Ops)
		st.Pop()
	}
	brand := gtx
	brand.Constraints = layout.Exact(left)
	layout.W.Layout(brand, func(gtx C) D {
		return layout.Inset{Left: 16}.Layout(gtx, func(gtx C) D {
			return row(gtx, 8, icLogo.draw(22, cAccent), u.label("GPM", txt{bold: true}))
		})
	})
	defer op.Offset(image.Pt(left.X, (size.Y-right.Size.Y)/2)).Push(gtx.Ops).Pop()
	call.Add(gtx.Ops)
}

func (u *UI) winButton(key string, ic icon, tip string, act system.Action) W {
	return func(gtx C) D {
		ck := u.click(gtx, key, func() { u.perform(act) })
		u.tip(ck, tip)
		return ck.Layout(gtx, func(gtx C) D {
			gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(46), gtx.Dp(43)))
			c := cText
			if ck.Hovered() {
				bg := cCard
				if act == system.ActionClose {
					bg, c = hex("#c42b1c"), cWhite
				}
				paint.FillShape(gtx.Ops, bg, clip.Rect{Max: gtx.Constraints.Max}.Op())
			}
			return layout.Center.Layout(gtx, ic.draw(10, c))
		})
	}
}

func (u *UI) sidebar(gtx C, topbar bool) D {
	size := image.Pt(gtx.Dp(300), gtx.Constraints.Max.Y)
	gtx.Constraints = layout.Exact(size)
	paint.FillShape(gtx.Ops, cPanel, clip.Rect{Max: size}.Op())
	paint.FillShape(gtx.Ops, cLine, clip.Rect{Min: image.Pt(size.X-gtx.Dp(1), 0), Max: size}.Op())
	rescan, imp, help, prefs := u.actions(false)

	var items []W
	if !topbar {
		items = append(items, func(gtx C) D {
			return pads(0, 6).Layout(gtx, func(gtx C) D {
				return row(gtx, 10, icLogo.draw(34, cAccent), func(gtx C) D {
					return col(gtx, 0, u.label("GPM", txt{size: 18, bold: true}), u.hint("Gerenciador de gamepads"))
				})
			})
		})
	}
	title := func(s string, extra ...any) W {
		return func(gtx C) D {
			return layout.Inset{Left: 6, Right: 6, Bottom: 6}.Layout(gtx, func(gtx C) D {
				return row(gtx, 0, append([]any{flex{u.label(s, txt{size: 11, bold: true, upper: true, c: cMuted})}}, extra...)...)
			})
		}
	}
	items = append(items, func(gtx C) D {
		rows := []W{title("Conectados", rescan)}
		for _, d := range u.devices {
			ck := func() { u.closePanel(func() { u.flashTile(d.ID) }) }
			rows = append(rows, u.deviceRow("side/"+d.ID, displayName(d), platformOf(d.Profile.Platform).Name,
				busLabel[string(d.Bus)], colorOf(d.Profile), d.ID == u.selected, ck))
		}
		if len(u.devices) == 0 {
			rows = append(rows, func(gtx C) D {
				return pads(4, 6).Layout(gtx, u.label("Nenhum controle conectado.\nConecte por USB ou Bluetooth.", txt{size: 13, c: cMuted}))
			})
		}
		rows = append(rows, u.link("side/notfound", "Meu controle não foi encontrado", func() { u.openHelp(true) }))
		return col(gtx, 4, rows...)
	})
	if off := u.offline(); u.offlineInMenu() && len(off) > 0 {
		items = append(items, func(gtx C) D {
			rows := []W{title("Desconectados")}
			for _, p := range off {
				rows = append(rows, u.deviceRow("", profileName(p), seenText(p), "", colorOf(p), false, nil))
			}
			return col(gtx, 4, rows...)
		})
	}
	layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Flexed(1, u.scroll("side", layout.Inset{Top: 18, Left: 14, Right: 14, Bottom: 12}, 18, items...)),
		layout.Rigid(func(gtx C) D {
			return layout.Inset{Left: 20, Right: 20, Bottom: 18}.Layout(gtx, func(gtx C) D {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return col(gtx, 10, func(gtx C) D {
					sz := image.Pt(gtx.Constraints.Max.X, gtx.Dp(1))
					paint.FillShape(gtx.Ops, cLine, clip.Rect{Max: sz}.Op())
					return D{Size: sz}
				}, prefs, func(gtx C) D { return wrap(gtx, 8, 8, imp, help) })
			})
		}))
	return D{Size: size}
}

func (u *UI) deviceRow(key, title, sub, bus string, c color.NRGBA, active bool, on func()) W {
	return func(gtx C) D {
		b := box{radius: 8, inset: pads(9, 10)}
		if active {
			b.bg, b.line = cAccentSoft, mix(cAccent, cPanel, .35)
		}
		content := func(gtx C) D {
			return b.layout(gtx, func(gtx C) D {
				return row(gtx, 10, dot(10, c), flex{func(gtx C) D {
					return col(gtx, 0, u.label(title, txt{max: 1}), u.label(sub, txt{size: 12, c: cMuted, max: 1}))
				}}, u.label(bus, txt{size: 11, c: cMuted}))
			})
		}
		if on == nil {
			defer fade(gtx, .75).Pop()
			return content(gtx)
		}
		ck := u.click(gtx, key, on)
		if ck.Hovered() && !active {
			b.bg = cCard
		}
		return ck.Layout(gtx, func(gtx C) D {
			pointer.CursorPointer.Add(gtx.Ops)
			return content(gtx)
		})
	}
}

func (u *UI) main(gtx C) D {
	size := gtx.Constraints.Max
	margin := pads(22, 26)
	switch {
	case u.help:
		u.layoutHelp(gtx, margin)
	case u.current() != nil:
		u.panel(gtx, margin)
	default:
		margin.Layout(gtx, u.mosaic)
	}
	return D{Size: size}
}

// ---- mosaic -----------------------------------------------------------------

func plural(n int, s string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, s)
	}
	return fmt.Sprintf("%d %ss", n, s)
}

func (u *UI) mosaic(gtx C) D {
	size := gtx.Constraints.Max
	var off []profiles.Profile
	if !u.offlineInMenu() {
		off = u.offline()
	}
	var count []string
	if n := len(u.devices); n > 0 {
		count = append(count, plural(n, "conectado"))
	}
	if n := len(off); n > 0 {
		count = append(count, plural(n, "desconectado"))
	}
	total := len(u.devices) + len(off)
	notFound := func() { u.openHelp(true) }
	layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			kids := []any{u.label("Controles", txt{size: 18, bold: true}),
				flex{func(gtx C) D {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return u.text(gtx, strings.Join(count, " · "), txt{size: 18, c: cMuted, max: 1})
				}}}
			if u.look.NoSidebar && len(u.devices) == 0 && total > 0 { // otherwise it is elsewhere
				kids = append(kids, u.link("mosaic/notfound", "Meu controle não foi encontrado", notFound))
			}
			value := "grid"
			if u.look.Row {
				value = "row"
			}
			kids = append(kids, layout.Spacer{Width: 6}.Layout,
				u.segmented("arrange/", []option{{"grid", "Grade"}, {"row", "Linha"}}, value, false, false, func(v string) {
					u.look.Row = v == "row"
					u.saveLook()
				}))
			return row(gtx, 6, kids...)
		}),
		layout.Rigid(layout.Spacer{Height: 16}.Layout),
		layout.Flexed(1, func(gtx C) D {
			if total > 0 {
				return u.tiles(gtx, off)
			}
			return layout.Center.Layout(gtx, func(gtx C) D {
				gtx.Constraints.Min = image.Point{}
				return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(u.label("Conecte um controle por USB ou Bluetooth para vê-lo aqui.", txt{c: cMuted})),
					layout.Rigid(layout.Spacer{Height: 14}.Layout),
					layout.Rigid(u.button(btn{key: "empty/notfound", text: "Meu controle não foi encontrado", on: notFound})))
			})
		}))
	return D{Size: size}
}

const tileGap, tileMinW, tileMinH = 14, 250, 230

// gridColumns picks the number of columns that draws the controllers as large
// as possible.
func gridColumns(n int, w, h float32) int {
	cols, best := 1, float32(-1e9)
	for c := 1; c <= max(1, min(n, int((w+tileGap)/(tileMinW+tileGap)))); c++ {
		rows := float32((n + c - 1) / c)
		tw := (w - tileGap*float32(c-1)) / float32(c)
		th := max(tileMinH, (h-tileGap*(rows-1))/rows)
		scale := min((tw-28)/padW, (th-144)/padH)
		if rows*(tileMinH+tileGap)-tileGap > h {
			scale -= float32(10 - c)
		}
		if scale > best {
			best, cols = scale, c
		}
	}
	return cols
}

func (u *UI) columns() int { return max(1, u.lastColumns) }

func (u *UI) tiles(gtx C, off []profiles.Profile) D {
	var tiles []func(gtx C, natural bool) D
	for _, d := range u.devices {
		tiles = append(tiles, func(gtx C, natural bool) D { return u.tile(gtx, d, natural) })
	}
	for _, p := range off {
		tiles = append(tiles, func(gtx C, natural bool) D { return u.offlineTile(gtx, p, natural) })
	}
	n, size, g := len(tiles), gtx.Constraints.Max, gtx.Dp(tileGap)
	if u.look.Row {
		u.lastColumns = 1
		w := max(gtx.Dp(160), (size.X-g*(n-1))/n)
		l := u.list("tiles/row")
		l.Axis = layout.Horizontal
		return layout.W.Layout(gtx, func(gtx C) D {
			gtx.Constraints.Min = image.Point{}
			return u.scrollStyle(l).Layout(gtx, n, func(gtx C, i int) D {
				gtx.Constraints = layout.Constraints{Min: image.Pt(w, 0), Max: image.Pt(w, size.Y)}
				in := layout.Inset{}
				if i < n-1 {
					in.Right = tileGap
				}
				gtx.Constraints.Max.X += gtx.Dp(in.Right)
				return in.Layout(gtx, func(gtx C) D {
					gtx.Constraints.Min.X = w
					return tiles[i](gtx, true)
				})
			})
		})
	}
	dp := gtx.Metric.PxPerDp
	cols := gridColumns(n, float32(size.X)/dp, float32(size.Y)/dp)
	u.lastColumns = cols
	rows := (n + cols - 1) / cols
	h := max(gtx.Dp(tileMinH), (size.Y-g*(rows-1))/rows)
	w := (size.X - g*(cols-1)) / cols
	return u.scrollStyle(u.list("tiles")).Layout(gtx, rows, func(gtx C, r int) D {
		for c := range cols {
			if i := r*cols + c; i < n {
				st := op.Offset(image.Pt(c*(w+g), 0)).Push(gtx.Ops)
				tg := gtx
				tg.Constraints = layout.Exact(image.Pt(w, h))
				tiles[i](tg, false)
				st.Pop()
			}
		}
		if r < rows-1 {
			return D{Size: image.Pt(size.X, h+g)}
		}
		return D{Size: image.Pt(size.X, h)}
	})
}

// tileBody places the parts of a tile. The drawing takes the space that is
// left, or its natural height.
func tileBody(gtx C, b box, natural bool, header, pad W, rest ...W) D {
	b.radius, b.inset = 12, pads(12, 14)
	return b.layout(gtx, func(gtx C) D {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		kids := []layout.FlexChild{layout.Rigid(header), layout.Rigid(layout.Spacer{Height: 10}.Layout)}
		if natural {
			gtx.Constraints.Min.Y = 0
			kids = append(kids, layout.Rigid(func(gtx C) D {
				gtx.Constraints.Max.Y = gtx.Constraints.Max.X * padH / padW
				return pad(gtx)
			}))
		} else {
			kids = append(kids, layout.Flexed(1, pad))
		}
		for _, w := range rest {
			if w != nil {
				kids = append(kids, layout.Rigid(layout.Spacer{Height: 10}.Layout), layout.Rigid(w))
			}
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, kids...)
	})
}

func (u *UI) tile(gtx C, d core.DeviceView, natural bool) D {
	st := u.state(d.ID)
	ps := readPad(st, d.Profile, mapOf(d))
	status := u.status[d.ID]
	b := box{bg: cCard, line: cLine}
	if len(ps.on) > 0 || len(st.Buttons) > 0 {
		b.line = cAccent
	}
	const flashTime = 1600 * time.Millisecond
	if at, ok := u.flash[d.ID]; ok {
		if t := float32(gtx.Now.Sub(at)) / float32(flashTime); t < 1 {
			left := (1 - t) * (1 - t)
			b.bg = mix(mix(cAccent, cCard, .3), cCard, left)
			b.line = mix(cAccent, b.line, left)
			gtx.Execute(op.InvalidateCmd{})
		} else {
			delete(u.flash, d.ID)
		}
	}
	header := func(gtx C) D {
		kids := []any{dot(10, colorOf(d.Profile)), flex{func(gtx C) D {
			lines := []W{u.label(displayName(d), txt{bold: true, max: 1}),
				u.label(platformOf(d.Profile.Platform).Name+" · "+busLabel[string(d.Bus)], txt{size: 12, c: cMuted, max: 1})}
			if s, low := powerLine(u.power[d.ID]); s != "" {
				c := cMuted
				if low {
					c = cWarn
				}
				lines = append(lines, u.label(s, txt{size: 12, c: c, max: 1}))
			}
			return col(gtx, 0, lines...)
		}}}
		if d.API == "xinput" {
			kids = append(kids, u.slotSelect(d.ID, status))
		}
		return row(gtx, 10, kids...)
	}
	pad := func(gtx C) D {
		return u.pad(gtx, func(c canvas) { drawPad(c, d.Profile, ps, u.settings.ColorDrawings, "") })
	}
	var problem W
	if status.Error != "" {
		problem = u.label(status.Error, txt{size: 13, c: cErr})
	}
	pressed := strings.Join(st.Buttons, " ")
	if pressed == "" {
		pressed = "—"
	}
	return tileBody(gtx, b, natural, header, pad, problem, func(gtx C) D {
		return row(gtx, 10, flex{func(gtx C) D {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return u.text(gtx, pressed, txt{size: 12, mono: true, c: cMuted, max: 1})
		}}, u.button(btn{key: "tile/" + d.ID, text: "Configurar", small: true, on: func() { u.openPanel(d.ID) }}))
	})
}

// slotSelect lets the user fix the XInput slot: Windows doesn't tell which one
// belongs to which controller.
func (u *UI) slotSelect(id string, st tester.Status) W {
	value := "Sem slot"
	opts := []option{}
	for i := range 4 {
		opts = append(opts, option{fmt.Sprint(i), fmt.Sprintf("Slot %d", i+1)})
	}
	if s, ok := u.status[id]; ok && s.Slot >= 0 {
		value = fmt.Sprint(st.Slot)
	} else {
		opts = append(opts, option{value, value})
	}
	return u.dropdown("slot/"+id, opts, value, true, "Slot XInput deste controle. Se outro controle já usa o slot, os dois trocam.", func(v string) {
		if v == "Sem slot" {
			return
		}
		u.run(func() func() {
			err := u.b.testers.SetSlot(id, int(v[0]-'0'))
			return func() { u.try("Não foi possível trocar o slot", err) }
		})
	})
}

// offlineTile is a remembered controller: nothing to read or test.
func (u *UI) offlineTile(gtx C, p profiles.Profile, natural bool) D {
	return tileBody(gtx, box{line: cLine, dashed: true}, natural, func(gtx C) D {
		return row(gtx, 10, dot(10, colorOf(p)), flex{func(gtx C) D {
			return col(gtx, 0, u.label(profileName(p), txt{bold: true, c: cMuted, max: 1}),
				u.label(platformOf(p.Platform).Name+" · "+seenText(p), txt{size: 12, c: cMuted, max: 1}))
		}})
	}, func(gtx C) D {
		defer fade(gtx, .35).Pop()
		return u.pad(gtx, func(c canvas) { drawPad(c, p, padState{}, u.settings.ColorDrawings, "") })
	}, nil, u.label("Desconectado", txt{c: cMuted}))
}

// ---- battery and idle time ----------------------------------------------------

var levelText = map[string]string{"empty": "vazia", "low": "baixa", "medium": "média", "full": "cheia"}

func batteryText(b core.Battery) string {
	switch {
	case !b.Known:
		return ""
	case b.Wired:
		return "ligado por cabo"
	}
	s := levelText[b.Level]
	if b.Percent != nil {
		s = fmt.Sprintf("%d%%", *b.Percent)
	}
	if b.Charging {
		s += ", carregando"
	}
	return s
}

func idleText(p core.Power) string {
	s, m := *p.IdleSeconds, *p.IdleSeconds/60
	out := fmt.Sprintf("%d s", s)
	if m >= 60 {
		out = fmt.Sprintf("%d h %d min", m/60, m%60)
	} else if m > 0 {
		out = fmt.Sprintf("%d min", m)
	}
	if !p.IdleExact {
		out = "pelo menos " + out
	}
	return out
}

// powerLine sums up the energy for a tile, and tells if the battery is low.
func powerLine(p core.Power) (s string, low bool) {
	var parts []string
	if p.Battery.Wired {
		parts = append(parts, "No cabo")
	} else if t := batteryText(p.Battery); t != "" {
		parts = append(parts, "Bateria "+t)
	}
	if p.IdleSeconds != nil && *p.IdleSeconds >= 60 {
		parts = append(parts, "sem uso há "+idleText(p))
	}
	low = (p.Battery.Level == "empty" || p.Battery.Level == "low") && !p.Battery.Charging
	return strings.Join(parts, " · "), low
}
