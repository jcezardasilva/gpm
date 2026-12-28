//go:build windows

package core

import (
	"errors"
	"log/slog"
	"maps"
	"slices"
	"strconv"
	"sync"

	"gpm/internal/devices"
	"gpm/internal/hid"
	"gpm/internal/profiles"
	"gpm/internal/steam"
)

// SteamStatus describes the local Steam installation.
type SteamStatus struct {
	Found   bool   `json:"found"`
	Dir     string `json:"dir,omitempty"`
	Running bool   `json:"running"`
	Error   string `json:"error,omitempty"`
}

// SteamPreview is the mapping that "apply" would write, before writing it.
type SteamPreview struct {
	steam.Mapping
	Current string      `json:"current,omitempty"` // mapping Steam has today for this GUID
	Status  SteamStatus `json:"status"`
}

// SteamResult is what happened when applying.
type SteamResult struct {
	steam.Mapping
	SteamRunning bool `json:"steamRunning"` // GPM will rewrite the mapping when Steam exits
}

// SteamSync writes profiles into Steam. It keeps mappings applied while Steam
// is open: Steam rewrites config.vdf from memory when it exits, which would
// drop our change, so GPM writes them again as soon as steam.exe ends.
type SteamSync struct {
	OnApplied func(count int) // written again after Steam exited
	OnError   func(error)

	mu      sync.Mutex
	pending map[string]string // GUID -> line
	waiting bool
	stop    chan struct{}
}

func steamStatus() (SteamStatus, string) {
	dir, err := steam.FindDir()
	if err != nil {
		return SteamStatus{Error: err.Error()}, ""
	}
	return SteamStatus{Found: true, Dir: dir, Running: steam.RunningPID() != 0}, dir
}

// GetSteamStatus reports whether Steam is installed and running.
func GetSteamStatus() SteamStatus {
	st, _ := steamStatus()
	return st
}

// buildSteamMapping turns the saved profile of a connected device into an SDL line.
func buildSteamMapping(store *profiles.Store, d devices.Device) (steam.Mapping, error) {
	if d.API == devices.APIXInput {
		return steam.Mapping{}, errors.New("controles XInput (Xbox) já são reconhecidos nativamente pela Steam")
	}
	layout, err := hid.ReadLayout(d.ID)
	if err != nil {
		return steam.Mapping{}, err
	}
	p, _ := store.Resolve(d.ProfileKey(), d.ModelKey())
	vid, _ := strconv.ParseUint(d.VID, 16, 16)
	pid, _ := strconv.ParseUint(d.PID, 16, 16)
	name := d.Name
	if p.Alias != "" {
		name = p.Alias
	}
	return steam.BuildMapping(steam.Controller{
		VID: uint16(vid), PID: uint16(pid), Name: name,
		Buttons: layout.Buttons, Axes: layout.Axes, Hat: layout.Hat,
	}, p.ButtonMap, p.InvertY)
}

// PreviewSteam shows the mapping that Apply would write for a device.
func PreviewSteam(store *profiles.Store, d devices.Device) (SteamPreview, error) {
	m, err := buildSteamMapping(store, d)
	if err != nil {
		return SteamPreview{}, err
	}
	st, dir := steamStatus()
	pv := SteamPreview{Mapping: m, Status: st}
	if dir != "" {
		if cur, ok := steam.ReadBinding(dir, m.GUID); ok {
			pv.Current = cur
		}
	}
	return pv, nil
}

// Apply writes the device's saved profile into Steam's controller
// mappings. Steam only reads them at startup, so it must be restarted.
func (ss *SteamSync) Apply(store *profiles.Store, d devices.Device) (SteamResult, error) {
	m, err := buildSteamMapping(store, d)
	if err != nil {
		return SteamResult{}, err
	}
	dir, err := steam.FindDir()
	if err != nil {
		return SteamResult{}, err
	}
	if err := steam.WriteBindings(dir, []string{m.Line}); err != nil {
		return SteamResult{}, err
	}
	slog.Info("steam mapping written", "guid", m.GUID, "dir", dir)

	res := SteamResult{Mapping: m}
	if pid := steam.RunningPID(); pid != 0 {
		res.SteamRunning = true
		ss.rewriteOnExit(dir, pid, m)
	}
	return res, nil
}

func (ss *SteamSync) rewriteOnExit(dir string, pid uint32, m steam.Mapping) {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	if ss.pending == nil {
		ss.pending = map[string]string{}
		ss.stop = make(chan struct{})
	}
	ss.pending[m.GUID] = m.Line
	if ss.waiting {
		return
	}
	ss.waiting = true
	go func() {
		exited := steam.WaitExit(pid, ss.stop)
		ss.mu.Lock()
		lines := slices.Sorted(maps.Values(ss.pending))
		clear(ss.pending)
		ss.waiting = false
		ss.mu.Unlock()
		if !exited {
			return
		}
		if err := steam.WriteBindings(dir, lines); err != nil {
			slog.Error("rewriting steam mappings", "err", err)
			if ss.OnError != nil {
				ss.OnError(err)
			}
			return
		}
		slog.Info("steam mappings rewritten after exit", "count", len(lines))
		if ss.OnApplied != nil {
			ss.OnApplied(len(lines))
		}
	}()
}

// Stop gives up on the mappings that were waiting for Steam to exit.
func (ss *SteamSync) Stop() {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	if ss.stop != nil {
		close(ss.stop)
		ss.stop = nil
	}
}
