package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"os/exec"
	"slices"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/sys/windows/registry"

	"gpm/internal/core"
	"gpm/internal/devices"
	"gpm/internal/inputlog"
	"gpm/internal/profiles"
	"gpm/internal/share"
	"gpm/internal/tester"
)

// Settings is what the preferences show.
type Settings struct {
	Autostart, Popup, Overlay, OverlayInputs, Debug bool
	CustomTitleBar, ColorDrawings, AutoUpdate       bool
	Corner                                          string
}

// Events sent to the window and the overlay.
type (
	evDevices      struct{}
	evProfiles     struct{}
	evSettings     struct{}
	evConnected    struct{ d core.DeviceView }
	evDisconnected struct{ d core.DeviceView }
	evFocus        struct{ id string }
	evState        struct{ st tester.State }
	evStatus       struct{ list []tester.Status }
	evSteam        struct{ err error }
	evDebug        struct{ e inputlog.Event }
	evSummary      struct{ s inputlog.Summary }
)

// Backend does what GPMService does in the Wails version, without Wails.
type Backend struct {
	store   *profiles.Store
	watcher *devices.Watcher
	list    func() []devices.Device // replaced in tests

	testers  *tester.Pool
	vibrator tester.Vibrator
	steam    core.SteamSync
	recorder atomic.Pointer[inputlog.Recorder]
	debugMu  sync.Mutex

	windowOpen atomic.Bool
	showWindow func(focus string)

	mu      sync.Mutex
	newKeys map[string]bool // profiles created during this session
	subs    map[int]func(any)
	nextSub int
	stop    chan struct{}
}

func newBackend(store *profiles.Store) *Backend {
	b := &Backend{store: store, newKeys: map[string]bool{}, subs: map[int]func(any){},
		stop: make(chan struct{}), showWindow: func(string) {}}
	b.watcher = devices.NewWatcher(b.onDevicesChanged)
	b.list = b.watcher.Devices
	b.testers = tester.NewPool(func() []tester.Target { return core.Targets(b.list()) },
		func(st tester.State) { b.emit(evState{st}) },
		func(st tester.State) {
			if rec := b.recorder.Load(); rec != nil {
				core.Record(rec, st)
			}
		},
		func(list []tester.Status) { b.emit(evStatus{list}) })
	b.steam.OnApplied = func(int) { b.emit(evSteam{}) }
	b.steam.OnError = func(err error) { b.emit(evSteam{err}) }
	return b
}

// subscribe receives the events until the returned function is called. The
// events come from several goroutines and must be handled quickly.
func (b *Backend) subscribe(f func(any)) (cancel func()) {
	b.mu.Lock()
	defer b.mu.Unlock()
	id := b.nextSub
	b.nextSub++
	b.subs[id] = f
	return func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		delete(b.subs, id)
	}
}

func (b *Backend) emit(e any) {
	b.mu.Lock()
	subs := make([]func(any), 0, len(b.subs))
	for _, f := range b.subs {
		subs = append(subs, f)
	}
	b.mu.Unlock()
	for _, f := range subs {
		f(e)
	}
}

// ---- lifecycle --------------------------------------------------------------

func (b *Backend) start() error {
	if err := b.watcher.Start(); err != nil {
		return err
	}
	for _, d := range b.list() {
		b.remember(d)
	}
	b.updateReading()
	b.testers.Start()
	go b.pollStore()
	return nil
}

func (b *Backend) close() {
	close(b.stop)
	b.vibrator.StopAll()
	b.steam.Stop()
	b.testers.Close()
	b.stopDebug()
	b.watcher.Stop()
}

// pollStore applies what other processes change in the profiles file.
func (b *Backend) pollStore() {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-b.stop:
			return
		case <-tick.C:
		}
		changed, err := b.store.Reload()
		if err != nil {
			slog.Warn("reloading profiles", "err", err)
			continue
		}
		if !changed {
			continue
		}
		if !b.store.Settings().Overlay {
			b.stopDebug()
		}
		b.updateReading()
		b.emit(evDevices{})
		b.emit(evSettings{})
	}
}

// updateReading reads the controllers only while something shows them.
func (b *Backend) updateReading() {
	b.testers.SetActive(b.windowOpen.Load() || b.store.Settings().Overlay)
}

func (b *Backend) setWindowOpen(on bool) {
	b.windowOpen.Store(on)
	b.updateReading()
}

func (b *Backend) onDevicesChanged(ch devices.Change) {
	rec := b.recorder.Load()
	for _, d := range ch.Added {
		v := b.remember(d)
		b.emit(evConnected{v})
		if rec != nil {
			rec.Add(core.LogDevice(v), time.Now())
		}
	}
	for _, d := range ch.Removed {
		b.emit(evDisconnected{b.view(d)})
		if rec != nil {
			rec.Remove(d.ID, time.Now())
		}
	}
	b.emit(evDevices{})
	b.testers.Refresh()
	if b.store.Settings().PopupOnChange {
		focus := ""
		if len(ch.Added) > 0 {
			focus = ch.Added[0].ID
		}
		b.showWindow(focus)
	}
}

// remember creates or refreshes the profile of a device that was just seen.
func (b *Backend) remember(d devices.Device) core.DeviceView {
	v := b.view(d)
	if !v.KnownProfile {
		b.mu.Lock()
		b.newKeys[v.Key] = true
		b.mu.Unlock()
	}
	p, err := b.store.Update(v.Key, d.ModelKey(), func(p *profiles.Profile) error {
		core.FillDevice(p, d)
		p.LastSeen = time.Now().UTC()
		return nil
	})
	if err != nil {
		slog.Error("saving profile", "key", v.Key, "err", err)
		return v
	}
	v.Profile = p
	return v
}

func (b *Backend) view(d devices.Device) core.DeviceView {
	v := core.View(b.store, d)
	b.mu.Lock()
	defer b.mu.Unlock()
	v.KnownProfile = v.KnownProfile && !b.newKeys[v.Key]
	return v
}

// ---- controllers ------------------------------------------------------------

func (b *Backend) devices() []core.DeviceView {
	list := slices.Clone(b.list())
	sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	out := make([]core.DeviceView, 0, len(list))
	for _, d := range list {
		out = append(out, b.view(d))
	}
	return out
}

func (b *Backend) device(id string) (devices.Device, error) {
	for _, d := range b.list() {
		if d.ID == id {
			return d, nil
		}
	}
	return devices.Device{}, errors.New("o controle não está conectado")
}

func (b *Backend) saveProfile(p profiles.Profile) error {
	if err := core.ValidateProfile(p); err != nil {
		return err
	}
	if err := b.store.Put(p); err != nil {
		return err
	}
	b.emit(evProfiles{})
	return nil
}

func (b *Backend) forget(key string) error {
	if err := b.store.Delete(key); err != nil {
		return err
	}
	b.emit(evProfiles{})
	return nil
}

func (b *Backend) power() map[string]core.Power {
	out := map[string]core.Power{}
	for _, d := range b.list() {
		r, ok := b.testers.Reading(d.ID)
		var reading *tester.Reading
		if ok {
			reading = &r
		}
		out[d.ID] = core.GetPower(d, r.Slot, reading)
	}
	return out
}

func (b *Backend) vibrate(id string, strong, weak float64) error {
	d, err := b.device(id)
	if err != nil {
		return err
	}
	r, _ := b.testers.Reading(id)
	return core.Vibrate(context.Background(), &b.vibrator, d, r.Slot, strong, weak, 1500*time.Millisecond)
}

func (b *Backend) steamPreview(id string) (core.SteamPreview, error) {
	d, err := b.device(id)
	if err != nil {
		return core.SteamPreview{}, err
	}
	return core.PreviewSteam(b.store, d)
}

func (b *Backend) steamApply(id string) (core.SteamResult, error) {
	d, err := b.device(id)
	if err != nil {
		return core.SteamResult{}, err
	}
	return b.steam.Apply(b.store, d)
}

func (b *Backend) importProfile(key, text string) (profiles.Profile, error) {
	p, err := core.ImportProfile(b.store, b.list(), key, text)
	if err == nil {
		b.emit(evProfiles{})
	}
	return p, err
}

// exportProfile asks where to save a profile; the path is empty if the user gave up.
func exportProfile(owner uintptr, p profiles.Profile) (string, error) {
	sp := share.From(p)
	data, err := sp.File()
	if err != nil {
		return "", err
	}
	path := pickFile(owner, true, sp.FileName())
	if path == "" {
		return "", nil
	}
	return path, os.WriteFile(path, data, 0o644)
}

// ---- settings ---------------------------------------------------------------

func (b *Backend) settings() Settings {
	p := b.store.Settings()
	if p.OverlayCorner == "" {
		p.OverlayCorner = core.DefaultCorner
	}
	return Settings{
		Autostart: autostart(), Popup: p.PopupOnChange, Overlay: p.Overlay, Corner: p.OverlayCorner,
		OverlayInputs: !p.OverlayHideInputs, Debug: b.recorder.Load() != nil,
		CustomTitleBar: p.CustomTitleBar, ColorDrawings: !p.PlainDrawings, AutoUpdate: !p.NoUpdateCheck,
	}
}

func (b *Backend) change(f func(*profiles.Settings)) error {
	if err := b.store.UpdateSettings(f); err != nil {
		return err
	}
	b.updateReading()
	b.emit(evSettings{})
	return nil
}

// setOverlay shows or hides the overlay. Hiding it also ends the debug mode.
func (b *Backend) setOverlay(on bool) error {
	if !on {
		b.stopDebug()
	}
	return b.change(func(s *profiles.Settings) { s.Overlay = on })
}

func (b *Backend) setDebug(on bool) error {
	defer b.emit(evSettings{})
	if !on {
		b.stopDebug()
		return nil
	}
	if !b.store.Settings().Overlay {
		return errors.New("ative o overlay para usar o modo debug")
	}
	b.debugMu.Lock()
	defer b.debugMu.Unlock()
	if b.recorder.Load() != nil {
		return nil
	}
	dir, err := core.LogDir()
	if err != nil {
		return err
	}
	rec, err := inputlog.Start(dir, time.Now(), func(e inputlog.Event) { b.emit(evDebug{e}) })
	if err != nil {
		return err
	}
	for _, v := range b.devices() {
		rec.Add(core.LogDevice(v), time.Now())
	}
	b.recorder.Store(rec)
	return nil
}

func (b *Backend) stopDebug() {
	if rec := b.recorder.Swap(nil); rec != nil {
		b.emit(evSummary{rec.Close(time.Now())})
	}
}

// The experiment has its own entry, so it never touches the one of the real GPM.
const runKey, runValue = `Software\Microsoft\Windows\CurrentVersion\Run`, "GPM-Gio"

func autostart() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	_, _, err = k.GetStringValue(runValue)
	return err == nil
}

func (b *Backend) setAutostart(on bool) error {
	defer b.emit(evSettings{})
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if !on {
		if err := k.DeleteValue(runValue); !errors.Is(err, registry.ErrNotExist) {
			return err
		}
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return k.SetStringValue(runValue, `"`+exe+`"`)
}

func openTool(name string) error {
	switch name {
	case "bluetooth":
		return exec.Command("explorer.exe", "ms-settings:bluetooth").Start()
	case "controllers":
		return exec.Command("control.exe", "joy.cpl").Start()
	}
	dir, err := core.LogDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return exec.Command("explorer.exe", dir).Start()
}
