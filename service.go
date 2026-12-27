package main

import (
	"errors"
	"log/slog"
	"regexp"
	"sort"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"gpm/internal/devices"
	"gpm/internal/profiles"
	"gpm/internal/tester"
)

// DeviceView is a connected controller together with its remembered profile.
type DeviceView struct {
	devices.Device
	Key          string           `json:"key"`
	Profile      profiles.Profile `json:"profile"`
	KnownProfile bool             `json:"knownProfile"` // false = first time seen
}

// SettingsView is what the settings panel shows.
type SettingsView struct {
	Autostart     bool   `json:"autostart"`
	PopupOnChange bool   `json:"popupOnChange"`
	Overlay       bool   `json:"overlay"`
	OverlayCorner string `json:"overlayCorner"`
	Debug         bool   `json:"debug"`         // recording the pressed buttons
	OverlayInputs bool   `json:"overlayInputs"` // the overlay shows the pressed buttons
}

// GPMService is bound to the frontend (methods are callable as main.GPMService.X).
type GPMService struct {
	app     *application.App
	store   *profiles.Store
	watcher *devices.Watcher
	window  *application.WebviewWindow

	testers *tester.Pool // live input of all controllers while the window is visible

	mu      sync.Mutex
	newKeys map[string]bool // profiles created during this session

	steam   steamSync
	overlay overlay

	onSettings func(SettingsView) // keeps the tray menu in step
}

// ---- lifecycle --------------------------------------------------------------

func (s *GPMService) startWatching() error {
	s.watcher = devices.NewWatcher(s.onDevicesChanged)
	if err := s.watcher.Start(); err != nil {
		return err
	}
	for _, d := range s.watcher.Devices() {
		s.remember(d)
	}
	s.testers.Start()
	return nil
}

// newTesters creates the pool that streams every controller as "tester:state" events.
func (s *GPMService) newTesters() *tester.Pool {
	return tester.NewPool(s.testerTargets,
		func(st tester.State) { s.app.Event.Emit("tester:state", st) },
		s.recordRaw,
		func(list []tester.Status) { s.app.Event.Emit("tester:status", list) })
}

func (s *GPMService) testerTargets() []tester.Target {
	list := s.watcher.Devices()
	sort.Slice(list, func(i, j int) bool { return list[i].ID < list[j].ID })
	out := make([]tester.Target, 0, len(list))
	for _, d := range list {
		out = append(out, tester.Target{ID: d.ID, XInput: d.API == devices.APIXInput})
	}
	return out
}

func (s *GPMService) shutdown() {
	s.stopSteamSync()
	s.testers.Close()
	s.stopDebug()
	if s.watcher != nil {
		s.watcher.Stop()
	}
}

func (s *GPMService) onDevicesChanged(ch devices.Change) {
	for _, d := range ch.Added {
		v := s.remember(d)
		s.app.Event.Emit("device:connected", v)
		if rec := s.overlay.recorder.Load(); rec != nil {
			rec.Add(s.logDevice(v), time.Now())
		}
	}
	for _, d := range ch.Removed {
		s.app.Event.Emit("device:disconnected", s.view(d))
		if rec := s.overlay.recorder.Load(); rec != nil {
			rec.Remove(d.ID, time.Now())
		}
	}
	s.app.Event.Emit("devices:changed", s.ListDevices())
	s.testers.Refresh()

	if s.store.Settings().PopupOnChange {
		focus := ""
		if len(ch.Added) > 0 {
			focus = ch.Added[0].ID
		}
		s.showWindow(focus)
	}
}

// remember creates or refreshes the profile of a device that was just seen.
func (s *GPMService) remember(d devices.Device) DeviceView {
	v := s.view(d)
	if !v.KnownProfile {
		s.mu.Lock()
		if s.newKeys == nil {
			s.newKeys = map[string]bool{}
		}
		s.newKeys[v.Key] = true
		s.mu.Unlock()
	}
	p := v.Profile
	p.VID, p.PID, p.Serial, p.Name = d.VID, d.PID, d.Serial, d.Name
	if p.Platform == "" {
		p.Platform = string(d.Platform)
	}
	if err := s.store.Touch(p); err != nil {
		slog.Error("saving profile", "key", p.Key, "err", err)
	}
	v.Profile, _ = s.store.Get(p.Key)
	return v
}

func (s *GPMService) view(d devices.Device) DeviceView {
	key := d.ProfileKey()
	p, found := s.store.Resolve(key, d.ModelKey())
	if p.Platform == "" {
		p.Platform = string(d.Platform)
	}
	s.mu.Lock()
	isNew := s.newKeys[key]
	s.mu.Unlock()
	return DeviceView{Device: d, Key: key, Profile: p, KnownProfile: found && !isNew}
}

func (s *GPMService) showWindow(focusDeviceID string) {
	if s.window == nil {
		return
	}
	s.overlay.mainVisible.Store(true)
	s.updateReading()
	s.window.Show()
	s.window.Restore()
	s.window.Focus()
	if focusDeviceID != "" {
		// The GUI highlights the device in the mosaic.
		s.app.Event.Emit("ui:focus-device", focusDeviceID)
	}
}

// ---- bound methods ----------------------------------------------------------

// ListDevices returns the connected controllers.
func (s *GPMService) ListDevices() []DeviceView {
	if s.watcher == nil {
		return nil
	}
	list := s.watcher.Devices()
	sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	out := make([]DeviceView, 0, len(list))
	for _, d := range list {
		out = append(out, s.view(d))
	}
	return out
}

// ListProfiles returns every remembered device, connected or not.
func (s *GPMService) ListProfiles() []profiles.Profile { return s.store.List() }

// Platforms returns the selectable platforms and their button labels.
func (s *GPMService) Platforms() []devices.PlatformInfo { return devices.Platforms }

// SaveProfile stores the user's edits for a device.
func (s *GPMService) SaveProfile(p profiles.Profile) error {
	if p.Deadzone < 0 || p.Deadzone > 0.5 {
		return errors.New("zona morta deve estar entre 0 e 0,5")
	}
	if p.Color != "" && !colorRe.MatchString(p.Color) {
		return errors.New("cor inválida")
	}
	if err := s.store.Put(p); err != nil {
		return err
	}
	s.app.Event.Emit("profiles:changed", nil)
	return nil
}

var colorRe = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// ForgetProfile deletes a remembered device.
func (s *GPMService) ForgetProfile(key string) error {
	if err := s.store.Delete(key); err != nil {
		return err
	}
	s.app.Event.Emit("profiles:changed", nil)
	return nil
}

// Rescan forces a new enumeration.
func (s *GPMService) Rescan() []DeviceView {
	if s.watcher != nil {
		s.watcher.Rescan()
	}
	return s.ListDevices()
}

// TesterStatus reports the live reading of every connected controller. It is
// also sent as a "tester:status" event whenever it changes.
func (s *GPMService) TesterStatus() []tester.Status { return s.testers.Status() }

// SetXInputSlot picks the XInput slot (0-3) of a controller, swapping with the
// controller that has it, if any.
func (s *GPMService) SetXInputSlot(deviceID string, slot int) error {
	return s.testers.SetSlot(deviceID, slot)
}

// GetSettings returns the preferences.
func (s *GPMService) GetSettings() SettingsView {
	st, err := s.app.Autostart.Status()
	if err != nil {
		slog.Warn("autostart status", "err", err)
	}
	p := s.store.Settings()
	if p.OverlayCorner == "" {
		p.OverlayCorner = defaultCorner
	}
	return SettingsView{
		Autostart: st.Enabled, PopupOnChange: p.PopupOnChange,
		Overlay: p.Overlay, OverlayCorner: p.OverlayCorner, OverlayInputs: !p.OverlayHideInputs,
		Debug: s.overlay.recorder.Load() != nil,
	}
}

// SetAutostart enables or disables launching at login (tray only).
func (s *GPMService) SetAutostart(on bool) error {
	if on {
		return s.app.Autostart.Enable() // HKCU\...\Run, no admin needed
	}
	return s.app.Autostart.Disable()
}

// SetPopupOnChange toggles opening the window on connect/disconnect.
func (s *GPMService) SetPopupOnChange(on bool) error {
	st := s.store.Settings()
	st.PopupOnChange = on
	return s.store.SetSettings(st)
}
