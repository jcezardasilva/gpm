package main

import (
	"errors"
	"log/slog"
	"maps"
	"slices"
	"strconv"
	"sync"

	"gpm/internal/devices"
	"gpm/internal/hid"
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

// steamSync keeps mappings applied while Steam is open: Steam rewrites
// config.vdf from memory when it exits, which would drop our change, so GPM
// writes them again as soon as steam.exe ends.
type steamSync struct {
	mu      sync.Mutex
	pending map[string]string // GUID -> line
	waiting bool
	stop    chan struct{}
}

func (s *GPMService) steamStatus() (SteamStatus, string) {
	dir, err := steam.FindDir()
	if err != nil {
		return SteamStatus{Error: err.Error()}, ""
	}
	return SteamStatus{Found: true, Dir: dir, Running: steam.RunningPID() != 0}, dir
}

// SteamStatus reports whether Steam is installed and running.
func (s *GPMService) SteamStatus() SteamStatus {
	st, _ := s.steamStatus()
	return st
}

// buildSteamMapping turns the saved profile of a connected device into an SDL line.
func (s *GPMService) buildSteamMapping(deviceID string) (steam.Mapping, error) {
	d, ok := s.watcher.Get(deviceID)
	if !ok {
		return steam.Mapping{}, errors.New("conecte o controle para aplicar na Steam")
	}
	if d.API == devices.APIXInput {
		return steam.Mapping{}, errors.New("controles XInput (Xbox) já são reconhecidos nativamente pela Steam")
	}
	layout, err := hid.ReadLayout(d.ID)
	if err != nil {
		return steam.Mapping{}, err
	}
	p, _ := s.store.Resolve(d.ProfileKey(), d.ModelKey())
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

// SteamPreview shows the mapping that ApplyToSteam would write for a device.
func (s *GPMService) SteamPreview(deviceID string) (SteamPreview, error) {
	m, err := s.buildSteamMapping(deviceID)
	if err != nil {
		return SteamPreview{}, err
	}
	st, dir := s.steamStatus()
	pv := SteamPreview{Mapping: m, Status: st}
	if dir != "" {
		if cur, ok := steam.ReadBinding(dir, m.GUID); ok {
			pv.Current = cur
		}
	}
	return pv, nil
}

// ApplyToSteam writes the device's saved profile into Steam's controller
// mappings. Steam only reads them at startup, so it must be restarted.
func (s *GPMService) ApplyToSteam(deviceID string) (SteamResult, error) {
	m, err := s.buildSteamMapping(deviceID)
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
		s.steamRewriteOnExit(dir, pid, m)
	}
	return res, nil
}

func (s *GPMService) steamRewriteOnExit(dir string, pid uint32, m steam.Mapping) {
	ss := &s.steam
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
			s.app.Event.Emit("steam:error", err.Error())
			return
		}
		slog.Info("steam mappings rewritten after exit", "count", len(lines))
		s.app.Event.Emit("steam:applied", len(lines))
	}()
}

func (s *GPMService) stopSteamSync() {
	ss := &s.steam
	ss.mu.Lock()
	defer ss.mu.Unlock()
	if ss.stop != nil {
		close(ss.stop)
		ss.stop = nil
	}
}
