// Package inputlog records button presses to a file and points out the ones
// that look like a failing switch.
package inputlog

import (
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	// A finger can't release and press again this fast: the contact dropped.
	bounceGap = 20 * time.Millisecond
	// Presses shorter than this are more likely noise than a finger.
	shortPress = 10 * time.Millisecond
	// Inputs active this soon after a controller is added were already held.
	baselineWindow = 100 * time.Millisecond

	axisOn, axisOff = 0.6, 0.4 // hysteresis for sticks and triggers
)

// Device describes a controller being recorded.
type Device struct {
	ID     string
	Name   string
	Inputs []string          // inputs expected to work, to report the ones never seen
	Labels map[string]string // physical input -> label shown to the user
}

// Sample is one raw reading.
type Sample struct {
	DeviceID string
	Buttons  []string
	Axes     map[string]float64
	Hat      int // degrees, -1 = centered
}

// Event is one line of the log.
type Event struct {
	Time   time.Time `json:"time"`
	Device string    `json:"device"`
	Kind   string    `json:"kind"`
	Input  string    `json:"input,omitempty"`
	Label  string    `json:"label,omitempty"`
	Ms     int64     `json:"ms"` // how long it was held, for releases
	Note   string    `json:"note,omitempty"`
}

// InputStats sums up one input.
type InputStats struct {
	Input   string `json:"input"`
	Label   string `json:"label,omitempty"`
	Presses int    `json:"presses"`
	Bounces int    `json:"bounces"`
	Short   int    `json:"short"`
	MinMs   int64  `json:"minMs"`
	MaxMs   int64  `json:"maxMs"`
	Held    bool   `json:"held"` // still pressed when the recording ended
}

// DeviceSummary sums up one controller.
type DeviceSummary struct {
	Name    string       `json:"name"`
	Inputs  []InputStats `json:"inputs"`
	Missing []string     `json:"missing"` // expected inputs that never registered
}

// Summary is the result of a recording.
type Summary struct {
	LogPath    string          `json:"logPath"`
	ReportPath string          `json:"reportPath"`
	Seconds    int             `json:"seconds"`
	Devices    []DeviceSummary `json:"devices"`
	Error      string          `json:"error,omitempty"` // the files are incomplete
}

type input struct {
	stats    InputStats
	down     bool
	unknown  bool // held since before the recording: no start time
	pressed  time.Time
	released time.Time
}

type device struct {
	Device
	added    time.Time
	online   bool
	seen     bool
	triggers map[string]bool // axis -> rests at one end
	inputs   map[string]*input
}

// Recorder writes the log. It is safe for concurrent use.
type Recorder struct {
	onEvent func(Event)
	path    string
	started time.Time

	mu      sync.Mutex
	f       *os.File
	w       *csv.Writer
	err     error
	order   []*device
	devices map[string]*device
	closed  bool
}

// Start creates a new log file in dir. onEvent (optional) receives every line.
func Start(dir string, now time.Time, onEvent func(Event)) (*Recorder, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "botoes-"+now.Format("20060102-150405.000")+".csv")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, err
	}
	r := &Recorder{onEvent: onEvent, path: path, started: now, f: f, devices: map[string]*device{}}
	f.WriteString("\ufeff") // so Excel reads the accents
	r.w = csv.NewWriter(f)
	r.w.Comma = ';'
	r.w.UseCRLF = true
	r.write("data_hora", "controle", "evento", "entrada", "botao", "duracao_ms", "observacao")
	if r.err != nil {
		f.Close()
		return nil, r.err
	}
	return r, nil
}

func (r *Recorder) write(cols ...string) {
	r.w.Write(cols)
	r.w.Flush() // events come at human speed; don't lose any in a crash
	if err := r.w.Error(); err != nil && r.err == nil {
		r.err = err
	}
}

func (r *Recorder) emit(e Event) {
	ms := ""
	if e.Kind == "soltou" && e.Ms >= 0 {
		ms = fmt.Sprint(e.Ms)
	}
	r.write(e.Time.Format("2006-01-02 15:04:05.000"), e.Device, e.Kind, e.Input, e.Label, ms, e.Note)
	if r.onEvent != nil {
		r.onEvent(e)
	}
}

// Add starts recording a controller, or resumes one that was reconnected.
func (r *Recorder) Add(d Device, now time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return
	}
	dev := r.devices[d.ID]
	if dev == nil {
		base := d.Name
		for n := 2; slices.ContainsFunc(r.order, func(o *device) bool { return o.Name == d.Name }); n++ {
			d.Name = fmt.Sprintf("%s (%d)", base, n)
		}
		dev = &device{Device: d, inputs: map[string]*input{}}
		r.devices[d.ID] = dev
		r.order = append(r.order, dev)
	} else if dev.online {
		return
	}
	dev.added, dev.online, dev.seen, dev.triggers = now, true, false, map[string]bool{}
	r.emit(Event{Time: now, Device: dev.Name, Kind: "conectado"})
}

// Remove records a disconnection. Inputs held at that moment are not releases.
func (r *Recorder) Remove(id string, now time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	dev := r.devices[id]
	if r.closed || dev == nil || !dev.online {
		return
	}
	dev.online = false
	note := ""
	for _, in := range dev.inputs {
		if in.down {
			in.down = false
			note = "havia botões pressionados"
		}
		in.released = time.Time{}
	}
	r.emit(Event{Time: now, Device: dev.Name, Kind: "desconectado", Note: note})
}

// Push records what changed since the previous sample of the same controller.
func (r *Recorder) Push(s Sample, now time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	dev := r.devices[s.DeviceID]
	if r.closed || dev == nil || !dev.online {
		return
	}
	on := dev.active(s)
	baseline := !dev.seen && now.Sub(dev.added) < baselineWindow
	dev.seen = true

	for name, in := range dev.inputs {
		if in.down && !on[name] {
			r.release(dev, in, now)
		}
	}
	names := make([]string, 0, len(on))
	for name := range on {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		in := dev.inputs[name]
		if in == nil {
			in = &input{stats: InputStats{Input: name, Label: dev.Labels[name], MinMs: -1}}
			dev.inputs[name] = in
		}
		if !in.down {
			r.press(dev, in, now, baseline)
		}
	}
}

func (r *Recorder) press(dev *device, in *input, now time.Time, baseline bool) {
	in.down, in.unknown, in.pressed = true, baseline, now
	e := Event{Time: now, Device: dev.Name, Kind: "pressionou", Input: in.stats.Input, Label: in.stats.Label}
	if baseline {
		e.Note = "já estava pressionado"
	} else {
		in.stats.Presses++
		if gap := now.Sub(in.released); !in.released.IsZero() && gap <= bounceGap {
			in.stats.Bounces++
			e.Note = fmt.Sprintf("possível mau contato: soltou por só %d ms", gap.Milliseconds())
		}
	}
	r.emit(e)
}

func (r *Recorder) release(dev *device, in *input, now time.Time) {
	in.down, in.released = false, now
	e := Event{Time: now, Device: dev.Name, Kind: "soltou", Input: in.stats.Input, Label: in.stats.Label, Ms: -1}
	if !in.unknown {
		d := now.Sub(in.pressed)
		e.Ms = d.Milliseconds()
		in.stats.MaxMs = max(in.stats.MaxMs, e.Ms)
		if in.stats.MinMs < 0 || e.Ms < in.stats.MinMs {
			in.stats.MinMs = e.Ms
		}
		if d < shortPress {
			in.stats.Short++
			e.Note = "toque curto demais"
		}
	}
	r.emit(e)
}

// stick axes rest in the middle even if first seen pushed to one end.
var stickAxes = []string{"X", "Y", "LX", "LY", "RX", "RY"}

// active turns a sample into the set of inputs that are on. Stick directions
// become "X-"/"X+"; axes that rest at -1 are triggers and keep their name.
func (d *device) active(s Sample) map[string]bool {
	on := make(map[string]bool, len(s.Buttons)+2)
	for _, b := range s.Buttons {
		on[b] = true
	}
	if s.Hat >= 0 {
		a := s.Hat % 360
		on["hat:cima"] = a > 270 || a < 90
		on["hat:direita"] = a > 0 && a < 180
		on["hat:baixo"] = a > 90 && a < 270
		on["hat:esquerda"] = a > 180
	}
	for name, v := range s.Axes {
		trigger, known := d.triggers[name]
		if !known {
			trigger = v < -0.9 && !slices.Contains(stickAxes, name)
			d.triggers[name] = trigger
		}
		if trigger {
			on[name] = v > d.limit(name, 0.1, -0.1)
			continue
		}
		on[name+"-"] = -v > d.limit(name+"-", axisOn, axisOff)
		on[name+"+"] = v > d.limit(name+"+", axisOn, axisOff)
	}
	for k, v := range on {
		if !v {
			delete(on, k)
		}
	}
	return on
}

func (d *device) limit(name string, on, off float64) float64 {
	if in := d.inputs[name]; in != nil && in.down {
		return off
	}
	return on
}

// Close ends the recording and writes the report next to the log.
func (r *Recorder) Close(now time.Time) Summary {
	r.mu.Lock()
	defer r.mu.Unlock()
	report := strings.TrimSuffix(r.path, ".csv") + "-resumo.txt"
	s := Summary{LogPath: r.path, ReportPath: report, Seconds: int(now.Sub(r.started).Seconds()), Devices: []DeviceSummary{}}
	for _, d := range r.order {
		s.Devices = append(s.Devices, d.summary())
	}
	if !r.closed {
		r.closed = true
		if err := r.f.Close(); err != nil && r.err == nil {
			r.err = err
		}
		if err := os.WriteFile(report, []byte("\ufeff"+strings.ReplaceAll(s.text(), "\n", "\r\n")), 0o644); err != nil && r.err == nil {
			r.err = err
		}
	}
	if r.err != nil {
		s.Error = r.err.Error()
	}
	return s
}

// Directions are only expected if the same stick or d-pad was used at all:
// many controllers declare ones they don't have.
var directionGroups = [][]string{
	{"hat:cima", "hat:baixo", "hat:esquerda", "hat:direita"},
	{"X-", "X+", "Y-", "Y+"},
	{"LX-", "LX+", "LY-", "LY+"},
	{"RX-", "RX+", "RY-", "RY+"},
}

func (d *device) summary() DeviceSummary {
	s := DeviceSummary{Name: d.Name, Inputs: []InputStats{}, Missing: []string{}}
	for _, in := range d.inputs {
		st := in.stats
		st.Held, st.MinMs = in.down, max(st.MinMs, 0)
		s.Inputs = append(s.Inputs, st)
	}
	sort.Slice(s.Inputs, func(i, j int) bool { return Compare(s.Inputs[i].Input, s.Inputs[j].Input) < 0 })

	expected := slices.Clone(d.Inputs)
	for _, g := range directionGroups {
		if slices.ContainsFunc(g, func(n string) bool { return d.inputs[n] != nil }) {
			expected = append(expected, g...)
		}
	}
	for _, name := range expected {
		if d.inputs[name] == nil {
			if l := d.Labels[name]; l != "" {
				name += " (" + l + ")"
			}
			s.Missing = append(s.Missing, name)
		}
	}
	return s
}

// Compare orders input names, with "btn:2" before "btn:10".
func Compare(a, b string) int {
	if strings.HasPrefix(a, "btn:") && strings.HasPrefix(b, "btn:") && len(a) != len(b) {
		return len(a) - len(b)
	}
	return strings.Compare(a, b)
}

func (s Summary) text() string {
	var b strings.Builder
	fmt.Fprintf(&b, "GPM - resumo da gravação de botões\nLog: %s\nDuração: %d s\n", filepath.Base(s.LogPath), s.Seconds)
	for _, d := range s.Devices {
		fmt.Fprintf(&b, "\n== %s ==\n", d.Name)
		for _, in := range d.Inputs {
			name := in.Input
			if in.Label != "" {
				name += " (" + in.Label + ")"
			}
			fmt.Fprintf(&b, "%-22s %4d toque(s)  %d-%d ms", name, in.Presses, in.MinMs, in.MaxMs)
			if in.Bounces > 0 {
				fmt.Fprintf(&b, "  [possível mau contato: %dx]", in.Bounces)
			}
			if in.Short > 0 {
				fmt.Fprintf(&b, "  [toque curto demais: %dx]", in.Short)
			}
			if in.Held {
				b.WriteString("  [ainda pressionado no fim]")
			}
			b.WriteByte('\n')
		}
		if len(d.Missing) > 0 {
			fmt.Fprintf(&b, "Sem registro (não apertado, inexistente ou com defeito): %s\n", strings.Join(d.Missing, ", "))
		}
	}
	return b.String()
}
