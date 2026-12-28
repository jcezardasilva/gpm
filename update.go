package main

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/updater"

	"gpm/internal/msix"
	"gpm/internal/profiles"
	"gpm/internal/update"
)

// version is set by the release build: -ldflags "-X main.version=0.2.0".
// Development builds don't look for updates, which could replace them.
var version = "dev"

const (
	updateInterval = 24 * time.Hour
	updateRetry    = time.Hour        // also how often the interval is checked
	updateDelay    = 10 * time.Second // the network may not be ready at login
	checkTimeout   = 30 * time.Second

	// Tells the relaunched app which version was replaced.
	envUpdatedFrom = "GPM_UPDATED_FROM"
)

// UpdateView is what the settings panel shows about updates.
type UpdateView struct {
	Version   string `json:"version"`
	Supported bool   `json:"supported"` // false in development and Store builds
	Store     bool   `json:"store"`     // the Microsoft Store updates it
	Auto      bool   `json:"auto"`
	// "", "checking", "current", "available", "downloading", "restarting" or "error"
	State   string `json:"state"`
	Latest  string `json:"latest,omitempty"`
	Notes   string `json:"notes,omitempty"`
	Percent int    `json:"percent"`
	Error   string `json:"error,omitempty"`
	// Set after an update; the same as Version if it could not be installed.
	UpdatedFrom string `json:"updatedFrom,omitempty"`
}

type updates struct {
	busy sync.Mutex // held during a check or an installation

	mu      sync.Mutex
	view    UpdateView
	checked time.Time // last successful check
	wake    chan struct{}

	onChange func(UpdateView) // keeps the tray menu in step
}

func (s *GPMService) initUpdates() {
	u := &s.updates
	u.wake = make(chan struct{}, 1)
	u.view = UpdateView{Version: version, Store: msix.Packaged(), UpdatedFrom: os.Getenv(envUpdatedFrom)}
	os.Unsetenv(envUpdatedFrom)
	if u.view.UpdatedFrom != "" {
		go removeReplaced()
	}
	if version == "dev" || u.view.Store {
		return
	}
	p, err := update.NewProvider()
	if err == nil {
		p.OnProgress = func(written, total int64) {
			if total > 0 {
				s.setUpdate(func(v *UpdateView) { v.Percent = int(written * 100 / total) })
			}
		}
		err = s.app.Updater.Init(updater.Config{
			CurrentVersion: version, Providers: []updater.Provider{p}, Window: updater.WindowNone,
		})
	}
	if err != nil {
		slog.Error("updater", "err", err)
		return
	}
	u.view.Supported = true
}

// plainError removes what the updater adds for developers.
func plainError(err error) string {
	msg := strings.TrimPrefix(err.Error(), "updater: all providers failed: github: ")
	if strings.Contains(msg, "digest mismatch") {
		return "o arquivo baixado não é o que o autor assinou, então foi descartado"
	}
	return msg
}

// removeReplaced deletes the previous executable, which the updater can only
// rename because it is still in use at that moment.
func removeReplaced() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	time.Sleep(3 * time.Second)
	old, _ := filepath.Glob(exe + ".old.*")
	for _, f := range old {
		if err := os.Remove(f); err != nil {
			slog.Warn("removing the previous version", "err", err)
		}
	}
}

// setUpdate changes the state and tells the page, if there is any difference.
func (s *GPMService) setUpdate(change func(*UpdateView)) {
	u := &s.updates
	u.mu.Lock()
	before := u.view
	change(&u.view)
	same := u.view == before
	u.mu.Unlock()
	if same {
		return
	}
	v := s.GetUpdate()
	s.app.Event.Emit("update:changed", v)
	if u.onChange != nil {
		u.onChange(v)
	}
}

// autoUpdateLoop looks for updates at startup and once a day, if allowed.
func (s *GPMService) autoUpdateLoop(stop <-chan struct{}) {
	wait := time.NewTimer(updateDelay)
	defer wait.Stop()
	for {
		select {
		case <-stop:
			return
		case <-s.updates.wake:
		case <-wait.C:
		}
		wait.Reset(updateRetry)
		s.updates.mu.Lock()
		// Round removes the monotonic clock, which stops while the PC sleeps.
		due := time.Now().Round(0).Sub(s.updates.checked.Round(0)) >= updateInterval
		s.updates.mu.Unlock()
		if due && !s.store.Settings().NoUpdateCheck {
			s.checkUpdate(false)
		}
	}
}

// checkUpdate looks for a new version. A failure is only shown if the user
// asked for the check: being offline is common.
func (s *GPMService) checkUpdate(asked bool) {
	if !s.GetUpdate().Supported || !s.updates.busy.TryLock() {
		return
	}
	defer s.updates.busy.Unlock()
	if asked {
		s.setUpdate(func(v *UpdateView) { v.State, v.Error = "checking", "" })
	}
	ctx, cancel := context.WithTimeout(context.Background(), checkTimeout)
	defer cancel()
	rel, err := s.app.Updater.Check(ctx)
	if err != nil {
		slog.Warn("checking for updates", "err", err)
		if asked {
			s.setUpdate(func(v *UpdateView) {
				v.State, v.Latest, v.Notes = "error", "", ""
				v.Error = "Não foi possível procurar atualizações: " + plainError(err)
			})
		}
		return
	}
	s.updates.mu.Lock()
	s.updates.checked = time.Now()
	s.updates.mu.Unlock()
	s.setUpdate(func(v *UpdateView) {
		v.State, v.Latest, v.Notes, v.Error = "current", "", "", ""
		if rel != nil {
			v.State, v.Latest, v.Notes = "available", rel.Version, rel.Notes
		}
	})
}

// GetUpdate returns the version and what is known about updates.
func (s *GPMService) GetUpdate() UpdateView {
	s.updates.mu.Lock()
	defer s.updates.mu.Unlock()
	v := s.updates.view
	v.Auto = !s.store.Settings().NoUpdateCheck
	return v
}

// CheckForUpdate looks for a new version now.
func (s *GPMService) CheckForUpdate() UpdateView {
	s.checkUpdate(true)
	return s.GetUpdate()
}

// SetAutoUpdate turns the automatic check on or off. It never installs anything.
func (s *GPMService) SetAutoUpdate(on bool) error {
	if err := s.store.UpdateSettings(func(st *profiles.Settings) { st.NoUpdateCheck = !on }); err != nil {
		return err
	}
	if on {
		select {
		case s.updates.wake <- struct{}{}:
		default:
		}
	}
	return nil
}

// InstallUpdate downloads the version that was found, checks its signature and
// restarts the app with it.
func (s *GPMService) InstallUpdate() error {
	if !s.updates.busy.TryLock() {
		return errors.New("já há uma atualização em andamento")
	}
	defer s.updates.busy.Unlock()
	if s.GetUpdate().Latest == "" {
		return errors.New("nenhuma atualização para instalar")
	}
	fail := func(err error) error {
		slog.Error("installing the update", "err", err)
		if errors.Is(err, fs.ErrPermission) {
			err = errors.New("sem permissão para gravar na pasta do GPM. Mova o gpm.exe para uma pasta sua, ou baixe a nova versão")
		}
		// It can be tried again: the version found is kept.
		s.setUpdate(func(v *UpdateView) { v.State, v.Error = "error", "Não foi possível atualizar: "+plainError(err) })
		return nil // already shown
	}
	s.setUpdate(func(v *UpdateView) { v.State, v.Percent, v.Error = "downloading", 0, "" })
	if err := s.app.Updater.DownloadAndInstall(context.Background()); err != nil {
		return fail(err)
	}
	s.setUpdate(func(v *UpdateView) { v.State = "restarting" })
	os.Setenv(envUpdatedFrom, version)
	if err := s.app.Updater.Restart(context.Background()); err != nil {
		os.Unsetenv(envUpdatedFrom)
		return fail(err)
	}
	return nil
}
