// Package profiles persists per-device configuration as JSON.
package profiles

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// Profile is the remembered configuration of one physical controller.
type Profile struct {
	Key       string            `json:"key"`
	VID       string            `json:"vid"`
	PID       string            `json:"pid"`
	Serial    string            `json:"serial,omitempty"`
	Name      string            `json:"name"`            // last detected name
	Alias     string            `json:"alias,omitempty"` // user-given name
	Platform  string            `json:"platform"`
	Layout    string            `json:"layout,omitempty"` // drawing used by the GUI; empty = platform default
	Color     string            `json:"color,omitempty"`  // "#rrggbb"; empty = platform color
	ButtonMap map[string]string `json:"buttonMap"`        // physical input ("btn:1") -> logical button ("south")
	Deadzone  float64           `json:"deadzone"`
	InvertY   bool              `json:"invertY"`
	FirstSeen time.Time         `json:"firstSeen"`
	LastSeen  time.Time         `json:"lastSeen"`
}

// Settings are app-wide preferences.
type Settings struct {
	PopupOnChange bool   `json:"popupOnChange"`
	Overlay       bool   `json:"overlay"`
	OverlayCorner string `json:"overlayCorner,omitempty"` // "top-right" if empty
	// Hides what is being pressed from the overlay, for fair local matches.
	OverlayHideInputs bool `json:"overlayHideInputs,omitempty"`
}

type fileFormat struct {
	Version  int                 `json:"version"`
	Settings Settings            `json:"settings"`
	Profiles map[string]*Profile `json:"profiles"`
}

// Store is a concurrency-safe JSON-backed profile store.
type Store struct {
	path string
	mu   sync.RWMutex
	data fileFormat
}

// DefaultPath returns %APPDATA%\GPM\profiles.json.
func DefaultPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "GPM", "profiles.json"), nil
}

// Open loads the store, creating an empty one if the file does not exist.
func Open(path string) (*Store, error) {
	s := &Store{path: path, data: fileFormat{
		Version:  1,
		Settings: Settings{PopupOnChange: true},
		Profiles: map[string]*Profile{},
	}}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &s.data); err != nil {
		// Keep the broken file for inspection instead of silently overwriting it.
		_ = os.Rename(path, path+".corrupt-"+time.Now().Format("20060102-150405"))
		return nil, fmt.Errorf("profiles file is corrupt (moved aside): %w", err)
	}
	if s.data.Profiles == nil {
		s.data.Profiles = map[string]*Profile{}
	}
	return s, nil
}

// Get returns a copy of the profile with the exact key.
func (s *Store) Get(key string) (Profile, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	p, ok := s.data.Profiles[key]
	if !ok {
		return Profile{}, false
	}
	return clone(p), true
}

// Resolve returns the profile for a device: exact key first, then the model
// profile as a template (re-keyed, not yet saved). found reports an exact match.
func (s *Store) Resolve(key, modelKey string) (p Profile, found bool) {
	if p, ok := s.Get(key); ok {
		return p, true
	}
	if key != modelKey {
		if tmpl, ok := s.Get(modelKey); ok {
			tmpl.Key, tmpl.Alias, tmpl.Color = key, "", ""
			tmpl.FirstSeen, tmpl.LastSeen = time.Time{}, time.Time{}
			return tmpl, false
		}
	}
	return Profile{Key: key, ButtonMap: map[string]string{}, Deadzone: 0.08}, false
}

// Put saves a profile and writes the file.
func (s *Store) Put(p Profile) error {
	if p.Key == "" {
		return errors.New("profile key is empty")
	}
	if p.ButtonMap == nil {
		p.ButtonMap = map[string]string{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if old, ok := s.data.Profiles[p.Key]; ok {
		if p.FirstSeen.IsZero() {
			p.FirstSeen = old.FirstSeen
		}
		if p.LastSeen.IsZero() {
			p.LastSeen = old.LastSeen
		}
	}
	if p.FirstSeen.IsZero() {
		p.FirstSeen = time.Now().UTC()
	}
	c := clone(&p)
	s.data.Profiles[p.Key] = &c
	return s.saveLocked()
}

// Touch records that a device was seen, creating its profile if needed.
func (s *Store) Touch(p Profile) error {
	p.LastSeen = time.Now().UTC()
	return s.Put(p)
}

// Delete removes a profile.
func (s *Store) Delete(key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.data.Profiles, key)
	return s.saveLocked()
}

// List returns all profiles, most recently seen first.
func (s *Store) List() []Profile {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Profile, 0, len(s.data.Profiles))
	for _, p := range s.data.Profiles {
		out = append(out, clone(p))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].LastSeen.After(out[j].LastSeen) })
	return out
}

// Settings returns the app preferences.
func (s *Store) Settings() Settings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.data.Settings
}

// SetSettings saves the app preferences.
func (s *Store) SetSettings(v Settings) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data.Settings = v
	return s.saveLocked()
}

// saveLocked writes atomically: temp file in the same folder, then rename.
func (s *Store) saveLocked() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(s.path), "profiles-*.tmp")
	if err != nil {
		return err
	}
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return os.Rename(tmp.Name(), s.path)
}

func clone(p *Profile) Profile {
	c := *p
	c.ButtonMap = make(map[string]string, len(p.ButtonMap))
	for k, v := range p.ButtonMap {
		c.ButtonMap[k] = v
	}
	return c
}
