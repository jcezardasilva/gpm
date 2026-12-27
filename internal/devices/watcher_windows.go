//go:build windows

package devices

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"golang.org/x/sys/windows"
)

// Change is the result of comparing two enumerations.
type Change struct {
	Added   []Device
	Removed []Device
	All     []Device
}

// Watcher keeps the list of connected controllers up to date and reports changes.
type Watcher struct {
	Debounce time.Duration
	OnChange func(Change)

	mu       sync.RWMutex
	current  map[string]Device
	handles  []uintptr
	signal   chan struct{}
	stopOnce sync.Once
	cancel   context.CancelFunc
}

// NewWatcher creates a watcher; call Start to begin monitoring.
func NewWatcher(onChange func(Change)) *Watcher {
	return &Watcher{
		Debounce: 300 * time.Millisecond,
		OnChange: onChange,
		current:  map[string]Device{},
		signal:   make(chan struct{}, 1),
	}
}

// Start takes the initial snapshot (without reporting it as changes) and
// subscribes to device-interface arrival/removal notifications.
func (w *Watcher) Start() error {
	if list, err := Enumerate(); err == nil {
		w.mu.Lock()
		for _, d := range list {
			w.current[d.ID] = d
		}
		w.mu.Unlock()
	} else {
		slog.Error("initial enumeration", "err", err)
	}

	sink := func(uint32) {
		select {
		case w.signal <- struct{}{}:
		default: // a rescan is already pending
		}
	}
	notifySink.Store(&sink)
	for _, class := range []windows.GUID{GUIDInterfaceHID, GUIDInterfaceXUSB} {
		h, err := registerInterfaceNotification(class)
		if err != nil {
			w.Stop()
			return err
		}
		w.handles = append(w.handles, h)
	}

	ctx, cancel := context.WithCancel(context.Background())
	w.cancel = cancel
	go w.loop(ctx)
	return nil
}

func (w *Watcher) loop(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-w.signal:
		}
		// Debounce: one controller creates several interfaces in a burst.
		timer := time.NewTimer(w.Debounce)
	drain:
		for {
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-w.signal:
				timer.Reset(w.Debounce)
			case <-timer.C:
				break drain
			}
		}
		w.Rescan()
	}
}

// Rescan re-enumerates and reports the difference to the last snapshot.
func (w *Watcher) Rescan() {
	list, err := Enumerate()
	if err != nil {
		slog.Error("enumeration", "err", err)
		return
	}
	next := make(map[string]Device, len(list))
	for _, d := range list {
		next[d.ID] = d
	}

	w.mu.Lock()
	var ch Change
	for id, d := range next {
		if _, ok := w.current[id]; !ok {
			ch.Added = append(ch.Added, d)
		}
	}
	for id, d := range w.current {
		if _, ok := next[id]; !ok {
			ch.Removed = append(ch.Removed, d)
		}
	}
	w.current = next
	w.mu.Unlock()

	if len(ch.Added) == 0 && len(ch.Removed) == 0 {
		return
	}
	ch.All = list
	for _, d := range ch.Added {
		slog.Info("controller connected", "name", d.Name, "vid", d.VID, "pid", d.PID, "bus", d.Bus)
	}
	for _, d := range ch.Removed {
		slog.Info("controller disconnected", "name", d.Name, "vid", d.VID, "pid", d.PID)
	}
	if w.OnChange != nil {
		w.OnChange(ch)
	}
}

// Devices returns the current snapshot.
func (w *Watcher) Devices() []Device {
	w.mu.RLock()
	defer w.mu.RUnlock()
	out := make([]Device, 0, len(w.current))
	for _, d := range w.current {
		out = append(out, d)
	}
	return out
}

// Get returns a connected device by ID.
func (w *Watcher) Get(id string) (Device, bool) {
	w.mu.RLock()
	defer w.mu.RUnlock()
	d, ok := w.current[id]
	return d, ok
}

// Stop unsubscribes from notifications.
func (w *Watcher) Stop() {
	w.stopOnce.Do(func() {
		for _, h := range w.handles {
			unregisterNotification(h)
		}
		w.handles = nil
		notifySink.Store(nil)
		if w.cancel != nil {
			w.cancel()
		}
	})
}
