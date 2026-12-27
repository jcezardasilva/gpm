package inputlog

import (
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestRecorder(t *testing.T) {
	t0 := time.Date(2026, 1, 2, 3, 4, 5, 0, time.Local)
	at := func(ms int) time.Time { return t0.Add(time.Duration(ms) * time.Millisecond) }
	r, err := Start(t.TempDir(), t0, nil)
	if err != nil {
		t.Fatal(err)
	}
	dev := Device{ID: "a", Name: "Pad", Inputs: []string{"btn:1", "btn:2", "btn:10", "btn:3"}, Labels: map[string]string{"btn:1": "A"}}
	r.Add(dev, t0)
	dev.ID = "b"
	r.Add(dev, t0) // same name: must be told apart
	push := func(ms int, x float64, hat int, b ...string) {
		r.Push(Sample{DeviceID: "a", Buttons: b, Axes: map[string]float64{"X": x, "Rx": -1}, Hat: hat}, at(ms))
	}
	push(5, 0, -1, "btn:10") // held since before
	push(200, 0, -1)
	push(300, 0, -1, "btn:1")
	push(400, 0, -1)          // 100 ms
	push(410, 0, -1, "btn:1") // back after 10 ms: bounce
	push(415, 0, -1)          // 5 ms: too short
	push(1000, -1, 45)
	push(1100, -0.5, 45) // inside the hysteresis
	push(1200, 0, -1)
	push(2000, 0, -1, "btn:2") // never released

	s := r.Close(at(3000))
	if s.Error != "" || len(s.Devices) != 2 || s.Devices[1].Name != "Pad (2)" || s.Seconds != 3 {
		t.Fatalf("%+v", s)
	}
	got := map[string]InputStats{}
	for _, in := range s.Devices[0].Inputs {
		got[in.Input] = in
	}
	want := map[string]InputStats{
		"btn:1":       {Input: "btn:1", Label: "A", Presses: 2, Bounces: 1, Short: 1, MinMs: 5, MaxMs: 100},
		"btn:2":       {Input: "btn:2", Presses: 1, Held: true},
		"btn:10":      {Input: "btn:10"},
		"X-":          {Input: "X-", Presses: 1, MinMs: 200, MaxMs: 200},
		"hat:cima":    {Input: "hat:cima", Presses: 1, MinMs: 200, MaxMs: 200},
		"hat:direita": {Input: "hat:direita", Presses: 1, MinMs: 200, MaxMs: 200},
	}
	if len(got) != len(want) {
		t.Errorf("inputs: %+v", got)
	}
	for k, w := range want {
		if got[k] != w {
			t.Errorf("%s: got %+v, want %+v", k, got[k], w)
		}
	}
	if m := s.Devices[0].Missing; !slices.Equal(m, []string{"btn:3", "hat:baixo", "hat:esquerda", "X+", "Y-", "Y+"}) {
		t.Errorf("missing %v", m)
	}

	log, _ := os.ReadFile(s.LogPath)
	if !strings.Contains(string(log), "2026-01-02 03:04:05.410;Pad;pressionou;btn:1;A;;possível mau contato: soltou por só 10 ms\r\n") {
		t.Errorf("log:\n%s", log)
	}
	rep, _ := os.ReadFile(s.ReportPath)
	if !strings.Contains(string(rep), "possível mau contato: 1x") {
		t.Errorf("report:\n%s", rep)
	}
}

// HID controllers that only report changes send their first report on the
// first press; and a reconnection must not look like a bounce.
func TestFirstReportAndReconnect(t *testing.T) {
	t0 := time.Now()
	r, err := Start(t.TempDir(), t0, nil)
	if err != nil {
		t.Fatal(err)
	}
	r.Add(Device{ID: "a", Name: "Pad"}, t0)
	press := Sample{DeviceID: "a", Buttons: []string{"btn:1"}, Hat: -1}
	r.Push(press, t0.Add(time.Second))
	r.Remove("a", t0.Add(2*time.Second))
	r.Push(press, t0.Add(2*time.Second)) // late report of a gone device
	r.Add(Device{ID: "a", Name: "Pad"}, t0.Add(3*time.Second))
	r.Push(press, t0.Add(4*time.Second))
	s := r.Close(t0.Add(5 * time.Second))
	if in := s.Devices[0].Inputs; len(s.Devices) != 1 || len(in) != 1 || in[0].Presses != 2 || in[0].Bounces != 0 || !in[0].Held {
		t.Errorf("%+v", s.Devices)
	}
}
