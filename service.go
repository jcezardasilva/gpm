package main

import (
	"errors"
	"log/slog"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"gpm/internal/core"
	"gpm/internal/devices"
	"gpm/internal/msix"
	"gpm/internal/profiles"
	"gpm/internal/tester"
)

// DeviceView is a connected controller together with its remembered profile.
type DeviceView = core.DeviceView

// SettingsView is what the settings panel shows.
type SettingsView struct {
	Autostart      bool   `json:"autostart"`
	PopupOnChange  bool   `json:"popupOnChange"`
	Overlay        bool   `json:"overlay"`
	OverlayCorner  string `json:"overlayCorner"`
	Debug          bool   `json:"debug"`         // recording the pressed buttons
	OverlayInputs  bool   `json:"overlayInputs"` // the overlay shows the pressed buttons
	CustomTitleBar bool   `json:"customTitleBar"`
	ColorDrawings  bool   `json:"colorDrawings"` // drawings use the color of each controller
}

// GPMService is bound to the frontend (methods are callable as main.GPMService.X).
type GPMService struct {
	app     *application.App
	store   *profiles.Store
	watcher *devices.Watcher
	window  *application.WebviewWindow

	testers  *tester.Pool // live input of all controllers while the window is visible
	vibrator tester.Vibrator

	mu      sync.Mutex
	newKeys map[string]bool // profiles created during this session

	steam   core.SteamSync
	overlay overlay
	updates updates

	stopPolling chan struct{}

	customTitleBar atomic.Bool        // what the window has now
	onSettings     func(SettingsView) // keeps the tray menu in step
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
	s.stopPolling = make(chan struct{})
	go s.pollStore(s.stopPolling)
	go s.autoUpdateLoop(s.stopPolling)
	return nil
}

// pollStore applies what other processes, such as gpm-mcp, change in the
// profiles file.
func (s *GPMService) pollStore(stop <-chan struct{}) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-stop:
			return
		case <-tick.C:
		}
		changed, err := s.store.Reload()
		if err != nil {
			slog.Warn("reloading profiles", "err", err)
			continue
		}
		if !changed {
			continue
		}
		s.app.Event.Emit("profiles:changed", nil)
		s.app.Event.Emit("devices:changed", s.ListDevices())
		// Not worth comparing the settings: a write of ours may already have
		// loaded the new ones, and applying the same ones does nothing.
		if !s.store.Settings().Overlay {
			s.stopDebug()
		}
		s.applyOverlay()
		s.applyTitleBar()
		s.settingsChanged()
	}
}

// newTesters creates the pool that streams every controller as "tester:state" events.
func (s *GPMService) newTesters() *tester.Pool {
	return tester.NewPool(s.testerTargets,
		func(st tester.State) { s.app.Event.Emit("tester:state", st) },
		s.recordRaw,
		func(list []tester.Status) { s.app.Event.Emit("tester:status", list) })
}

func (s *GPMService) testerTargets() []tester.Target {
	return core.Targets(s.watcher.Devices())
}

func (s *GPMService) shutdown() {
	if s.stopPolling != nil {
		close(s.stopPolling)
	}
	s.vibrator.StopAll()
	s.steam.Stop()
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
			rec.Add(core.LogDevice(v), time.Now())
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
	p, err := s.store.Update(v.Key, d.ModelKey(), func(p *profiles.Profile) error {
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

func (s *GPMService) view(d devices.Device) DeviceView {
	v := core.View(s.store, d)
	s.mu.Lock()
	defer s.mu.Unlock()
	v.KnownProfile = v.KnownProfile && !s.newKeys[v.Key]
	return v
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
	if err := core.ValidateProfile(p); err != nil {
		return err
	}
	if err := s.store.Put(p); err != nil {
		return err
	}
	s.app.Event.Emit("profiles:changed", nil)
	return nil
}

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
	autostart, err := s.autostart()
	if err != nil {
		slog.Warn("autostart status", "err", err)
	}
	p := s.store.Settings()
	if p.OverlayCorner == "" {
		p.OverlayCorner = core.DefaultCorner
	}
	return SettingsView{
		Autostart: autostart, PopupOnChange: p.PopupOnChange,
		Overlay: p.Overlay, OverlayCorner: p.OverlayCorner, OverlayInputs: !p.OverlayHideInputs,
		Debug: s.overlay.recorder.Load() != nil, CustomTitleBar: p.CustomTitleBar,
		ColorDrawings: !p.PlainDrawings,
	}
}

func (s *GPMService) autostart() (bool, error) {
	if msix.Packaged() {
		return msix.Autostart()
	}
	st, err := s.app.Autostart.Status()
	return st.Enabled, err
}

// SetAutostart enables or disables launching at login (tray only).
func (s *GPMService) SetAutostart(on bool) error {
	if msix.Packaged() {
		return msix.SetAutostart(on)
	}
	if on {
		return s.app.Autostart.Enable() // HKCU\...\Run, no admin needed
	}
	return s.app.Autostart.Disable()
}

// SetPopupOnChange toggles opening the window on connect/disconnect.
func (s *GPMService) SetPopupOnChange(on bool) error {
	return s.store.UpdateSettings(func(st *profiles.Settings) { st.PopupOnChange = on })
}

// SetCustomTitleBar switches between the title bar of Windows and the one that
// the page draws.
func (s *GPMService) SetCustomTitleBar(on bool) error {
	if err := s.store.UpdateSettings(func(st *profiles.Settings) { st.CustomTitleBar = on }); err != nil {
		return err
	}
	s.applyTitleBar()
	s.settingsChanged()
	return nil
}

// SetColorDrawings chooses whether the drawings use the color of each controller.
func (s *GPMService) SetColorDrawings(on bool) error {
	if err := s.store.UpdateSettings(func(st *profiles.Settings) { st.PlainDrawings = !on }); err != nil {
		return err
	}
	s.settingsChanged()
	return nil
}

func (s *GPMService) applyTitleBar() {
	// Only when it changes: it redraws the whole window.
	if on := s.store.Settings().CustomTitleBar; s.customTitleBar.Swap(on) != on {
		s.window.SetFrameless(on)
	}
}

// ---- Steam --------------------------------------------------------------------

// SteamStatus reports whether Steam is installed and running.
func (s *GPMService) SteamStatus() core.SteamStatus { return core.GetSteamStatus() }

// SteamPreview shows the mapping that ApplyToSteam would write for a device.
func (s *GPMService) SteamPreview(deviceID string) (core.SteamPreview, error) {
	d, ok := s.watcher.Get(deviceID)
	if !ok {
		return core.SteamPreview{}, errSteamOffline
	}
	return core.PreviewSteam(s.store, d)
}

// ApplyToSteam writes the device's saved profile into Steam.
func (s *GPMService) ApplyToSteam(deviceID string) (core.SteamResult, error) {
	d, ok := s.watcher.Get(deviceID)
	if !ok {
		return core.SteamResult{}, errSteamOffline
	}
	return s.steam.Apply(s.store, d)
}

var errSteamOffline = errors.New("conecte o controle para aplicar na Steam")
