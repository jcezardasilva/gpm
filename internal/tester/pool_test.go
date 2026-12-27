//go:build windows

package tester

import (
	"errors"
	"testing"
	"time"
)

type fakePool struct {
	*Pool
	targets []Target
	live    []bool
	hidErr  error
	sinks   map[string]Sink
	starts  map[string]int
}

func newFakePool(targets ...Target) *fakePool {
	f := &fakePool{targets: targets, live: make([]bool, 4), sinks: map[string]Sink{}, starts: map[string]int{}}
	f.Pool = NewPool(func() []Target { return f.targets }, nil, nil, nil)
	start := func(id string, sink Sink) (*Session, error) {
		f.sinks[id] = sink
		f.starts[id]++
		s := newSession()
		go func() { <-s.stop; close(s.done) }()
		return s, nil
	}
	f.startHID = func(id string, sink Sink) (*Session, error) {
		if f.hidErr != nil {
			return nil, f.hidErr
		}
		return start(id, sink)
	}
	f.startXInput = func(id string, _ int, sink Sink) (*Session, error) { return start(id, sink) }
	f.slots = func() []bool { return append([]bool(nil), f.live...) }
	f.active.Store(true)
	return f
}

func (f *fakePool) get(t *testing.T, id string) Status {
	t.Helper()
	for _, s := range f.Status() {
		if s.DeviceID == id {
			return s
		}
	}
	t.Fatalf("no status for %s", id)
	return Status{}
}

func TestPoolReadsAllAtOnce(t *testing.T) {
	f := newFakePool(Target{ID: "a"}, Target{ID: "b"}, Target{ID: "x", XInput: true})
	f.live[0] = true
	f.sync()
	f.sync() // must not restart what is running
	for _, id := range []string{"a", "b", "x"} {
		if !f.get(t, id).Running || f.starts[id] != 1 {
			t.Errorf("%s: %+v, starts %d", id, f.get(t, id), f.starts[id])
		}
	}
	f.active.Store(false)
	f.sync()
	if n := len(f.Status()); n != 0 {
		t.Errorf("inactive pool still reports %d devices", n)
	}
}

func TestPoolSlots(t *testing.T) {
	f := newFakePool(Target{ID: "x", XInput: true})
	f.live[1] = true
	f.sync()
	// A second controller sorts first but must not steal the slot in use.
	f.targets = []Target{{ID: "w", XInput: true}, {ID: "x", XInput: true}}
	f.sync()
	if s := f.get(t, "w"); s.Running || s.Error == "" {
		t.Errorf("w has no slot yet: %+v", s)
	}
	f.live[0] = true
	f.sync()
	if w, x := f.get(t, "w").Slot, f.get(t, "x").Slot; w != 0 || x != 1 {
		t.Fatalf("slots w=%d x=%d, want 0 and 1", w, x)
	}
	if err := f.SetSlot("w", 1); err != nil {
		t.Fatal(err)
	}
	f.sync()
	if w, x := f.get(t, "w"), f.get(t, "x"); w.Slot != 1 || x.Slot != 0 || !w.Running || !x.Running {
		t.Errorf("after swap: w=%+v x=%+v", w, x)
	}
	if err := f.SetSlot("w", 3); err == nil {
		t.Error("empty slot accepted")
	}
}

func TestPoolRetries(t *testing.T) {
	f := newFakePool(Target{ID: "a"})
	f.hidErr = errors.New("busy")
	f.sync()
	if s := f.get(t, "a"); s.Running || s.Error != "busy" {
		t.Errorf("%+v", s)
	}
	f.hidErr = nil
	f.sync()
	f.sinks["a"].OnError(errors.New("read failed"))
	f.sync()
	if s := f.get(t, "a"); !s.Running || s.Error != "" || f.starts["a"] != 2 {
		t.Errorf("not restarted after a failure: %+v", s)
	}
}

func TestPoolCloseStops(t *testing.T) {
	f := newFakePool(Target{ID: "a"})
	f.Start()
	f.Close()
	if len(f.Status()) != 0 {
		t.Error("sessions left running")
	}
}

// A quick press and release inside one interval must not leave the press stuck.
func TestThrottleDropsStalePending(t *testing.T) {
	var got []State
	th := &throttle{sink: Sink{OnState: func(s State) { got = append(got, s) }}}
	idle, down := State{Hat: -1}, State{Hat: -1, Buttons: []string{"btn:1"}}
	th.push(idle)
	th.push(down)
	th.push(idle)
	time.Sleep(2 * minInterval)
	th.flush()
	if last := got[len(got)-1]; len(last.Buttons) != 0 {
		t.Errorf("stuck on %v", last.Buttons)
	}
}
