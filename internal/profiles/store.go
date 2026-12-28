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

	"gpm/internal/msix"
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
	// The app draws its own title bar instead of using the one from Windows.
	CustomTitleBar bool `json:"customTitleBar,omitempty"`
	// Leaves the drawings gray instead of using the color of each controller.
	PlainDrawings bool `json:"plainDrawings,omitempty"`
	// Never contacts GitHub on its own to look for new versions.
	NoUpdateCheck bool `json:"noUpdateCheck,omitempty"`
}

type fileFormat struct {
	Version  int                 `json:"version"`
	Settings Settings            `json:"settings"`
	Profiles map[string]*Profile `json:"profiles"`
}

// Store is a concurrency-safe JSON-backed profile store. Other processes may
// change the same file: every write starts from what is on disk, and Reload
// picks up their changes.
type Store struct {
	path string
	mu   sync.RWMutex
	data fileFormat
	seen fileStamp // file version that data came from
}

type fileStamp struct {
	mod  time.Time
	size int64
}

func stamp(path string) (fileStamp, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return fileStamp{}, err
	}
	return fileStamp{fi.ModTime(), fi.Size()}, nil
}

func emptyFile() fileFormat {
	return fileFormat{
		Version:  1,
		Settings: Settings{PopupOnChange: true},
		Profiles: map[string]*Profile{},
	}
}

// DefaultPath returns %APPDATA%\GPM\profiles.json, or the equivalent in the
// Microsoft Store version, which starts with a copy of the portable one's.
func DefaultPath() (string, error) {
	dir, err := msix.DataDir()
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, "profiles.json")
	if msix.Packaged() {
		old, err := msix.PortableDir()
		if err != nil {
			return "", err
		}
		if err := importFile(filepath.Join(old, "profiles.json"), path); err != nil {
			return "", err
		}
	}
	return path, nil
}

// importFile copies the profiles of another version, unless there are some.
func importFile(from, to string) error {
	unlock, err := lockFile(to + ".lock")
	if err != nil {
		return err
	}
	defer unlock()
	if _, err := os.Stat(to); !errors.Is(err, os.ErrNotExist) {
		return err
	}
	b, err := os.ReadFile(from)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return os.WriteFile(to, b, 0o644)
}

var errCorrupt = errors.New("profiles file is corrupt")

// Open loads the store, creating an empty one if the file does not exist.
func Open(path string) (*Store, error) {
	s := &Store{path: path, data: emptyFile()}
	unlock, err := lockFile(path + ".lock")
	if err != nil {
		return nil, err
	}
	defer unlock()
	if err := s.loadLocked(); err != nil {
		if errors.Is(err, errCorrupt) {
			// Keep the broken file for inspection instead of silently overwriting it.
			_ = os.Rename(path, path+".corrupt-"+time.Now().Format("20060102-150405"))
			return nil, fmt.Errorf("file moved aside: %w", err)
		}
		return nil, err
	}
	return s, nil
}

// loadLocked replaces the data with what is on disk. A missing file changes
// nothing. The caller holds the file lock and, once shared, s.mu.
func (s *Store) loadLocked() error {
	st, err := stamp(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	b, err := os.ReadFile(s.path)
	if err != nil {
		return err
	}
	data := emptyFile()
	if err := json.Unmarshal(b, &data); err != nil {
		return fmt.Errorf("%w: %w", errCorrupt, err)
	}
	if data.Profiles == nil {
		data.Profiles = map[string]*Profile{}
	}
	s.data, s.seen = data, st
	return nil
}

// Reload picks up changes made by another process and reports whether there
// were any. It is cheap when the file has not changed.
func (s *Store) Reload() (changed bool, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, err := stamp(s.path)
	if errors.Is(err, os.ErrNotExist) || (err == nil && st == s.seen) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	unlock, err := lockFile(s.path + ".lock")
	if err != nil {
		return false, err
	}
	defer unlock()
	if err := s.loadLocked(); err != nil {
		return false, err
	}
	return true, nil
}

// mutate applies fn to the current contents of the file and saves the result.
// Nothing is written if fn fails; fn must not change the data in that case.
func (s *Store) mutate(fn func() error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	unlock, err := lockFile(s.path + ".lock")
	if err != nil {
		return err
	}
	defer unlock()
	before := s.seen
	if err := s.loadLocked(); err != nil {
		return err
	}
	// Loading here must not hide another process' change from Reload.
	foreign := s.seen != before
	if err := fn(); err != nil {
		if foreign {
			s.seen = before
		}
		return err
	}
	if err := s.saveLocked(); err != nil {
		return err
	}
	if foreign {
		s.seen = before
		return nil
	}
	s.seen, err = stamp(s.path)
	return err
}

// Get returns a copy of the profile with the exact key.
func (s *Store) Get(key string) (Profile, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.getLocked(key)
}

func (s *Store) getLocked(key string) (Profile, bool) {
	p, ok := s.data.Profiles[key]
	if !ok {
		return Profile{}, false
	}
	return clone(p), true
}

// Resolve returns the profile for a device: exact key first, then the model
// profile as a template (re-keyed, not yet saved). found reports an exact match.
func (s *Store) Resolve(key, modelKey string) (p Profile, found bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.resolveLocked(key, modelKey)
}

func (s *Store) resolveLocked(key, modelKey string) (p Profile, found bool) {
	if p, ok := s.getLocked(key); ok {
		return p, true
	}
	if key != modelKey {
		if tmpl, ok := s.getLocked(modelKey); ok {
			tmpl.Key, tmpl.Alias, tmpl.Color = key, "", ""
			tmpl.FirstSeen, tmpl.LastSeen = time.Time{}, time.Time{}
			return tmpl, false
		}
	}
	return Profile{Key: key, ButtonMap: map[string]string{}, Deadzone: 0.08}, false
}

// Put saves a profile and writes the file.
func (s *Store) Put(p Profile) error {
	return s.mutate(func() error { return s.putLocked(p) })
}

// Update edits a profile starting from its latest saved version (or from the
// template that Resolve gives) and saves it. Nothing is saved if fn fails.
func (s *Store) Update(key, modelKey string, fn func(*Profile) error) (Profile, error) {
	var out Profile
	err := s.mutate(func() error {
		p, _ := s.resolveLocked(key, modelKey)
		if err := fn(&p); err != nil {
			return err
		}
		if err := s.putLocked(p); err != nil {
			return err
		}
		out, _ = s.getLocked(p.Key)
		return nil
	})
	return out, err
}

func (s *Store) putLocked(p Profile) error {
	if p.Key == "" {
		return errors.New("profile key is empty")
	}
	if p.ButtonMap == nil {
		p.ButtonMap = map[string]string{}
	}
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
	return nil
}

// Touch records that a device was seen, creating its profile if needed.
func (s *Store) Touch(p Profile) error {
	p.LastSeen = time.Now().UTC()
	return s.Put(p)
}

// Delete removes a profile.
func (s *Store) Delete(key string) error {
	return s.mutate(func() error {
		delete(s.data.Profiles, key)
		return nil
	})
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

// UpdateSettings edits the app preferences, keeping what others changed.
func (s *Store) UpdateSettings(fn func(*Settings)) error {
	return s.mutate(func() error {
		fn(&s.data.Settings)
		return nil
	})
}

// saveLocked writes atomically: temp file in the same folder, then rename.
func (s *Store) saveLocked() error {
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
	if err := os.Rename(tmp.Name(), s.path); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return nil
}

func clone(p *Profile) Profile {
	c := *p
	c.ButtonMap = make(map[string]string, len(p.ButtonMap))
	for k, v := range p.ButtonMap {
		c.ButtonMap[k] = v
	}
	return c
}
