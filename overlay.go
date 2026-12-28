package main

import (
	"errors"
	"log/slog"
	"os"
	"os/exec"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"golang.org/x/sys/windows"

	"gpm/internal/core"
	"gpm/internal/inputlog"
	"gpm/internal/profiles"
	"gpm/internal/tester"
)

const (
	overlayWidth, overlayHeight, overlayMargin = 340, 460, 12

	hwndTopmost     = ^uintptr(0) // -1
	swpNoSize       = 0x0001
	swpNoMove       = 0x0002
	swpNoActivate   = 0x0010
	wsExTopmost     = 0x00000008
	wsExTransparent = 0x00000020 // clicks go to the window below
	wsExToolWindow  = 0x00000080 // not on the taskbar or Alt+Tab
	wsExLayered     = 0x00080000
	wsExNoActivate  = 0x08000000 // never takes the focus from a game
	// Without it, an opaque white surface shows behind the transparent page.
	wsExNoRedirectionBitmap = 0x00200000
	overlayExStyle          = wsExTopmost | wsExTransparent | wsExToolWindow | wsExLayered | wsExNoActivate | wsExNoRedirectionBitmap
	overlayWindowURL        = "/overlay.html"
)

var (
	procSetWindowPos = windows.NewLazySystemDLL("user32.dll").NewProc("SetWindowPos")
)

// overlay is the click-through window with the connected controllers, and its
// debug mode, which records the pressed buttons.
type overlay struct {
	mainVisible atomic.Bool
	recorder    atomic.Pointer[inputlog.Recorder]

	mu     sync.Mutex // guards window and turning things on and off
	window *application.WebviewWindow
}

// updateReading reads the controllers only while something shows them.
func (s *GPMService) updateReading() {
	s.testers.SetActive(s.overlay.mainVisible.Load() || s.store.Settings().Overlay)
}

func (s *GPMService) settingsChanged() {
	v := s.GetSettings()
	s.app.Event.Emit("settings:changed", v)
	if s.onSettings != nil {
		s.onSettings(v)
	}
}

// SetOverlay shows or hides the overlay. Hiding it also ends the debug mode.
func (s *GPMService) SetOverlay(on bool) error {
	if err := s.store.UpdateSettings(func(st *profiles.Settings) { st.Overlay = on }); err != nil {
		return err
	}
	if !on {
		s.stopDebug()
	}
	s.applyOverlay()
	s.settingsChanged()
	return nil
}

// SetOverlayCorner moves the overlay to a corner of the primary screen.
func (s *GPMService) SetOverlayCorner(corner string) error {
	if !slices.Contains(core.OverlayCorners, corner) {
		return errors.New("posição inválida")
	}
	if err := s.store.UpdateSettings(func(st *profiles.Settings) { st.OverlayCorner = corner }); err != nil {
		return err
	}
	s.applyOverlay()
	s.settingsChanged()
	return nil
}

// SetOverlayInputs chooses whether the overlay shows the pressed buttons.
// Players sharing a screen could use them to read the opponent.
func (s *GPMService) SetOverlayInputs(on bool) error {
	if err := s.store.UpdateSettings(func(st *profiles.Settings) { st.OverlayHideInputs = !on }); err != nil {
		return err
	}
	s.settingsChanged()
	return nil
}

func (s *GPMService) applyOverlay() {
	s.updateReading()
	o := &s.overlay
	o.mu.Lock()
	defer o.mu.Unlock()
	st := s.GetSettings()
	if !st.Overlay {
		if o.window != nil {
			o.window.Hide()
		}
		return
	}
	x, y := s.overlayPosition(st.OverlayCorner)
	if o.window == nil {
		o.window = s.app.Window.NewWithOptions(application.WebviewWindowOptions{
			Name: "overlay", Title: "GPM Overlay", URL: overlayWindowURL,
			X: x, Y: y, Width: overlayWidth, Height: overlayHeight,
			Frameless: true, DisableResize: true, AlwaysOnTop: true, IgnoreMouseEvents: true,
			InitialPosition: application.WindowXY,
			BackgroundType:  application.BackgroundTypeTransparent,
			Hidden:          true,
			Windows: application.WindowsWindow{
				DisableFramelessWindowDecorations: true, HiddenOnTaskbar: true, ExStyle: overlayExStyle,
			},
		})
	}
	o.window.SetPosition(x, y)
	o.window.Show()
	// Wails' own SetAlwaysOnTop would activate the window.
	if h := uintptr(o.window.NativeWindow()); h != 0 {
		procSetWindowPos.Call(h, hwndTopmost, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoActivate)
	}
}

func (s *GPMService) overlayPosition(corner string) (x, y int) {
	scr := s.app.Screen.GetPrimary()
	if scr == nil {
		return overlayMargin, overlayMargin
	}
	a := scr.WorkArea
	x, y = a.X+overlayMargin, a.Y+overlayMargin
	if corner == "top-right" || corner == "bottom-right" {
		x = a.X + a.Width - overlayWidth - overlayMargin
	}
	if corner == "bottom-left" || corner == "bottom-right" {
		y = a.Y + a.Height - overlayHeight - overlayMargin
	}
	return x, y
}

// ---- debug mode -------------------------------------------------------------

// SetDebug starts or stops recording the pressed buttons to a file. The result
// of a recording is sent as a "debug:summary" event.
func (s *GPMService) SetDebug(on bool) error {
	defer s.settingsChanged()
	if !on {
		s.stopDebug()
		return nil
	}
	if !s.store.Settings().Overlay {
		return errors.New("ative o overlay para usar o modo debug")
	}
	s.overlay.mu.Lock()
	defer s.overlay.mu.Unlock()
	if s.overlay.recorder.Load() != nil {
		return nil
	}
	dir, err := core.LogDir()
	if err != nil {
		return err
	}
	rec, err := inputlog.Start(dir, time.Now(), func(e inputlog.Event) { s.app.Event.Emit("debug:event", e) })
	if err != nil {
		return err
	}
	for _, v := range s.ListDevices() {
		rec.Add(core.LogDevice(v), time.Now())
	}
	s.overlay.recorder.Store(rec)
	slog.Info("recording buttons", "dir", dir)
	return nil
}

func (s *GPMService) stopDebug() {
	rec := s.overlay.recorder.Swap(nil)
	if rec == nil {
		return
	}
	sum := rec.Close(time.Now())
	slog.Info("recording finished", "log", sum.LogPath, "err", sum.Error)
	s.app.Event.Emit("debug:summary", sum)
}

// OpenWindowsTool opens a Windows screen that helps finding a controller.
func (s *GPMService) OpenWindowsTool(name string) error {
	switch name {
	case "bluetooth":
		return exec.Command("explorer.exe", "ms-settings:bluetooth").Start()
	case "controllers":
		return exec.Command("control.exe", "joy.cpl").Start()
	}
	return errors.New("ferramenta desconhecida")
}

// OpenLogFolder shows the recordings in Explorer.
func (s *GPMService) OpenLogFolder() error {
	dir, err := core.LogDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return exec.Command("explorer.exe", dir).Start()
}

func (s *GPMService) recordRaw(st tester.State) {
	if rec := s.overlay.recorder.Load(); rec != nil {
		core.Record(rec, st)
	}
}
