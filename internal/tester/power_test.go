//go:build windows

package tester

import (
	"context"
	"errors"
	"math"
	"sync"
	"testing"
	"time"
)

func TestActivity(t *testing.T) {
	t0 := time.Now()
	at := func(s int) time.Time { return t0.Add(time.Duration(s) * time.Second) }
	rest := func(x float64) State { return State{Source: "xinput", Hat: -1, Axes: map[string]float64{"LX": x}} }
	a := newActivity(t0)
	check := func(now int, want time.Duration, exact bool) {
		t.Helper()
		if d, e := a.idle(at(now)); d != want*time.Second || e != exact {
			t.Errorf("at %d s: idle %v exact %v", now, d, e)
		}
	}
	a.push(rest(0.01), at(1))
	a.push(rest(0.05), at(2)) // noise
	a.push(State{Source: "xinput", Hat: -1}, at(3))
	check(10, 10, false)
	a.push(rest(0.5), at(20))
	check(25, 5, true)
	pressed := rest(0.5)
	pressed.Buttons = []string{"xi:a"}
	a.push(pressed, at(30))
	a.push(pressed, at(40)) // still held
	check(41, 1, true)
	a.push(rest(0.5), at(42)) // released
	check(45, 3, true)
}

func TestReadingKeepsIdleAcrossRestart(t *testing.T) {
	f := newFakePool(Target{ID: "a"})
	f.sync()
	f.sinks["a"].OnRaw(State{Hat: -1})
	f.sinks["a"].OnRaw(State{Hat: -1, Buttons: []string{"btn:1"}})
	f.sinks["a"].OnError(errors.New("read failed"))
	f.sync()
	if r, ok := f.Reading("a"); !ok || !r.IdleExact || r.Slot != -1 {
		t.Errorf("%+v %v", r, ok)
	}
	if _, ok := f.Reading("zzz"); ok {
		t.Error("reading of an unknown controller")
	}
}

type fakeMotors struct {
	mu     sync.Mutex
	log    [][2]float64
	closed int
	err    error
}

func (m *fakeMotors) set(s, w float64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.log = append(m.log, [2]float64{s, w})
	if s != 0 || w != 0 {
		return m.err
	}
	return nil
}
func (m *fakeMotors) close() { m.mu.Lock(); m.closed++; m.mu.Unlock() }

func (m *fakeMotors) last() (n int, v [2]float64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.log) == 0 {
		return 0, v
	}
	return len(m.log), m.log[len(m.log)-1]
}

func TestVibratorAlwaysTurnsOff(t *testing.T) {
	m := &fakeMotors{}
	v := &Vibrator{open: func(Target, int) (motors, error) { return m, nil }}
	tg, ctx := Target{ID: "a"}, context.Background()

	if err := v.Run(ctx, tg, 0, 1, 0.5, 20*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if n, last := m.last(); n != 2 || last != [2]float64{} || m.closed != 1 {
		t.Fatalf("%v closed %d", m.log, m.closed)
	}

	m.err = errors.New("gone")
	if err := v.Run(ctx, tg, 0, 1, 1, time.Second); err == nil {
		t.Error("error lost")
	}
	if _, last := m.last(); last != [2]float64{} {
		t.Error("left on after an error")
	}
	m.err = nil

	// A new test replaces the running one, and StopAll ends it early.
	start := time.Now()
	var wg sync.WaitGroup
	for range 3 {
		wg.Add(1)
		go func() { defer wg.Done(); v.Run(ctx, tg, 0, 1, 1, MaxVibration) }()
		time.Sleep(20 * time.Millisecond)
	}
	v.StopAll()
	wg.Wait()
	if _, last := m.last(); last != [2]float64{} || time.Since(start) > 2*time.Second || len(v.jobs) != 0 {
		t.Errorf("last %v after %v, %d jobs", last, time.Since(start), len(v.jobs))
	}
}

func TestVibratorRejects(t *testing.T) {
	v := &Vibrator{open: func(Target, int) (motors, error) { t.Error("opened"); return nil, nil }}
	for _, c := range []struct {
		s, w float64
		d    time.Duration
	}{{2, 0, time.Second}, {0, -1, time.Second}, {math.NaN(), 0, time.Second}, {1, 1, 0}, {1, 1, time.Minute}} {
		if v.Run(context.Background(), Target{ID: "a"}, 0, c.s, c.w, c.d) == nil {
			t.Errorf("accepted %+v", c)
		}
	}
}
