// gpm-gio is an experiment: the GPM app with a native interface made with Gio
// instead of a web page. It shares the profiles with the real app and can run
// at the same time.
package main

import (
	"flag"
	"log"
	"log/slog"
	"os"
	"path/filepath"
	"runtime/debug"
	"runtime/metrics"
	"sync"
	"sync/atomic"
	"time"

	"gioui.org/app"
	"gioui.org/io/system"
	"gioui.org/op"

	"gpm/internal/profiles"
)

func main() {
	show := flag.Bool("show", false, "open the window at startup")
	data := flag.String("data", "", "folder of the profiles, instead of the one of the real GPM")
	flag.Parse()
	if !firstInstance() {
		return
	}
	limitMemory(levelLatin)
	path := filepath.Join(*data, "profiles.json")
	if *data == "" {
		var err error
		if path, err = profiles.DefaultPath(); err != nil {
			log.Fatal(err)
		}
	} else if err := os.MkdirAll(*data, 0o755); err != nil {
		log.Fatal(err)
	}
	store, err := profiles.Open(path)
	if err != nil {
		log.Fatal(err)
	}
	b := newBackend(store)
	w := &mainWindow{b: b, lookPath: filepath.Join(filepath.Dir(path), "gio-ui.json")}
	b.showWindow = w.show
	if err := b.start(); err != nil {
		slog.Error("device watcher", "err", err)
	}
	overlay := startOverlay(b)
	if *show {
		w.show("")
	}

	t := &tray{open: func() { w.show("") }}
	report := func(what string, err error) {
		if err != nil {
			slog.Error(what, "err", err)
		}
	}
	t.menu = func() []menuItem {
		s := b.settings()
		return []menuItem{
			{text: "Abrir GPM", on: t.open},
			{text: "Overlay na tela", checked: s.Overlay, on: func() { report("overlay", b.setOverlay(!s.Overlay)) }},
			{text: "Mostrar botões no overlay", checked: s.OverlayInputs, on: func() {
				report("overlay inputs", b.change(func(p *profiles.Settings) { p.OverlayHideInputs = s.OverlayInputs }))
			}},
			{text: "Modo debug (gravar botões)", checked: s.Debug, on: func() {
				if s.Debug {
					w.show("") // the report is shown there
				} else if !s.Overlay {
					report("overlay", b.setOverlay(true))
				}
				report("debug mode", b.setDebug(!s.Debug))
			}},
			{},
			{text: "Iniciar com o Windows", checked: s.Autostart, on: func() { report("autostart", b.setAutostart(!s.Autostart)) }},
			{},
			{text: "Sair", on: t.quit},
		}
	}
	if err := t.run(); err != nil {
		slog.Error("tray", "err", err)
	}
	overlay.close()
	b.close()
}

// returnMemory gives Windows what Go holds without using, if it is worth the
// work. Drawing takes some of it back.
func returnMemory() {
	free := []metrics.Sample{{Name: "/memory/classes/heap/free:bytes"}}
	metrics.Read(free)
	if free[0].Value.Kind() == metrics.KindUint64 && free[0].Value.Uint64() > 3<<20 {
		debug.FreeOSMemory()
	}
}

// mainWindow creates the window when it is needed. Closing it frees everything
// it used: only the tray and the overlay remain.
type mainWindow struct {
	b        *Backend
	lookPath string

	mu  sync.Mutex
	win *app.Window
	ui  *UI
}

func (m *mainWindow) show(focus string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.win != nil {
		// Perform waits for the thread of the window, which may be waiting for us.
		go m.win.Perform(system.ActionRaise)
		if focus != "" {
			m.ui.onEvent(evFocus{focus})
		}
		return
	}
	th, err := newTheme(levelLatin)
	if err != nil {
		slog.Error("theme", "err", err)
		return
	}
	m.b.setWindowOpen(true)
	m.win, m.ui = new(app.Window), newUI(m.b, th, m.lookPath)
	if focus != "" {
		m.ui.onEvent(evFocus{focus})
	}
	go m.run(m.win, m.ui)
}

func (m *mainWindow) run(w *app.Window, u *UI) {
	custom := u.settings.CustomTitleBar
	w.Option(app.Title("GPM (Gio) — Gerenciador de Gamepads"), app.Size(1080, 720), app.MinSize(760, 520), app.Decorated(!custom))
	u.wake, u.perform = w.Invalidate, w.Perform
	unsubscribe := m.b.subscribe(u.onEvent)
	stop := make(chan struct{})
	var frames atomic.Int32
	go func() { // battery and idle time
		tick := time.NewTicker(time.Second)
		defer tick.Stop()
		for {
			select {
			case <-stop:
				return
			case <-tick.C:
				if frames.Swap(0) <= 2 { // nothing moving
					returnMemory()
				}
				p := m.b.power()
				if len(p) > 0 {
					u.post(func() { u.power = p })
				}
			}
		}
	}()

	var ops op.Ops
	for open := true; open; {
		switch e := w.Event().(type) {
		case app.DestroyEvent:
			if e.Err != nil {
				slog.Error("window", "err", e.Err)
			}
			open = false
		case app.ConfigEvent:
			u.maximized = e.Config.Mode == app.Maximized
		case app.Win32ViewEvent:
			u.owner = e.HWND
		case app.FrameEvent:
			gtx := app.NewContext(&ops, e)
			frames.Add(1)
			u.Layout(gtx)
			e.Frame(gtx.Ops)
			if on := u.settings.CustomTitleBar; on != custom {
				custom = on
				w.Option(app.Decorated(!on))
			}
		}
	}
	unsubscribe()
	close(stop)
	shapes.clear()
	m.mu.Lock()
	m.win, m.ui = nil, nil
	m.mu.Unlock()
	m.b.setWindowOpen(false)
	go func() { // after this function lets go of the interface
		time.Sleep(500 * time.Millisecond)
		debug.FreeOSMemory()
	}()
}
