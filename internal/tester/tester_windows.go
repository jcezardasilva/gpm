//go:build windows

// Package tester reads a controller's live input state for the GUI.
package tester

import (
	"errors"
	"fmt"
	"reflect"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"gpm/internal/hid"
)

// State is a snapshot sent to the GUI.
type State struct {
	DeviceID string             `json:"deviceId"`
	Source   string             `json:"source"` // "hid" or "xinput"
	Slot     int                `json:"slot"`   // XInput user index, -1 for HID
	Buttons  []string           `json:"buttons"`
	Axes     map[string]float64 `json:"axes"`
	Hat      int                `json:"hat"`
}

// Sink receives states (only when changed, at most ~60 Hz) and fatal errors.
type Sink struct {
	OnState func(State)
	OnRaw   func(State) // optional: every reading, not rate-limited; must be quick
	OnError func(error)
}

// Session is a running tester; Stop is idempotent.
type Session struct {
	stop chan struct{}
	done chan struct{}
	once sync.Once

	battery atomic.Pointer[hid.Battery] // last one seen in the input reports
}

// Stop ends the session and waits for the reader to exit.
func (s *Session) Stop() {
	s.once.Do(func() { close(s.stop) })
	<-s.done
}

const minInterval = 16 * time.Millisecond

func newSession() *Session {
	return &Session{stop: make(chan struct{}), done: make(chan struct{})}
}

// throttle forwards states that differ from the previous one, rate-limited.
type throttle struct {
	sink    Sink
	last    State
	lastAt  time.Time
	pending *State
}

func (t *throttle) push(s State) {
	if t.sink.OnRaw != nil {
		t.sink.OnRaw(s)
	}
	if reflect.DeepEqual(s, t.last) {
		t.pending = nil // back to what the GUI already shows
		return
	}
	if time.Since(t.lastAt) < minInterval {
		t.pending = &s
		return
	}
	t.emit(s)
}

func (t *throttle) flush() {
	if t.pending != nil && time.Since(t.lastAt) >= minInterval {
		t.emit(*t.pending)
	}
}

func (t *throttle) emit(s State) {
	t.last, t.lastAt, t.pending = s, time.Now(), nil
	if t.sink.OnState != nil {
		t.sink.OnState(s)
	}
}

// ---- HID --------------------------------------------------------------------

// StartHID reads input reports from a HID interface path.
func StartHID(deviceID string, sink Sink) (*Session, error) {
	h, err := hid.Open(deviceID, windows.GENERIC_READ, true)
	if err != nil {
		return nil, fmt.Errorf("não foi possível abrir o dispositivo para leitura (pode estar em uso exclusivo): %w", err)
	}
	dec, err := hid.NewDecoder(h)
	if err != nil {
		windows.CloseHandle(h)
		return nil, err
	}
	ev, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		dec.Close()
		windows.CloseHandle(h)
		return nil, err
	}

	s := newSession()
	sony := hid.SonyOf(h, deviceID)
	go func() {
		defer close(s.done)
		defer windows.CloseHandle(ev)
		defer windows.CloseHandle(h)
		defer dec.Close()

		th := &throttle{sink: sink}
		buf := make([]byte, max(dec.InputLen, 64))
		ov := new(windows.Overlapped)
		pending := false

		for {
			if !pending {
				*ov = windows.Overlapped{HEvent: ev}
				windows.ResetEvent(ev)
				err := windows.ReadFile(h, buf, nil, ov)
				if err != nil && !errors.Is(err, windows.ERROR_IO_PENDING) {
					reportErr(sink, fmt.Errorf("leitura HID: %w", err))
					return
				}
				pending = true
			}

			r, _ := windows.WaitForSingleObject(ev, 50)
			select {
			case <-s.stop:
				windows.CancelIoEx(h, ov)
				var n uint32
				windows.GetOverlappedResult(h, ov, &n, true) // wait for cancel to complete before freeing buf/ov
				return
			default:
			}
			if r == uint32(windows.WAIT_TIMEOUT) {
				th.flush()
				continue
			}
			var n uint32
			if err := windows.GetOverlappedResult(h, ov, &n, false); err != nil {
				reportErr(sink, fmt.Errorf("dispositivo desconectado ou leitura falhou: %w", err))
				return
			}
			pending = false
			st := State{DeviceID: deviceID, Source: "hid", Slot: -1, Hat: -1, Axes: map[string]float64{}}
			hs := hid.State{Axes: st.Axes, Hat: -1}
			report := buf[:n]
			if sony != nil {
				var b *hid.Battery
				if report, b = sony.Input(report); b != nil {
					s.battery.Store(b)
				}
			}
			dec.Decode(report, &hs)
			st.Buttons, st.Hat = hs.Buttons, hs.Hat
			th.push(st)
		}
	}()
	return s, nil
}

func reportErr(sink Sink, err error) {
	if sink.OnError != nil {
		sink.OnError(err)
	}
}

// ---- XInput -----------------------------------------------------------------

var (
	modXInput          = windows.NewLazySystemDLL("xinput1_4.dll")
	procXInputGetState = modXInput.NewProc("XInputGetState")
)

type xinputState struct {
	PacketNumber uint32
	Buttons      uint16
	LeftTrigger  uint8
	RightTrigger uint8
	ThumbLX      int16
	ThumbLY      int16
	ThumbRX      int16
	ThumbRY      int16
}

var xinputButtons = []struct {
	mask uint16
	name string
}{
	{0x1000, "xi:a"}, {0x2000, "xi:b"}, {0x4000, "xi:x"}, {0x8000, "xi:y"},
	{0x0100, "xi:lb"}, {0x0200, "xi:rb"}, {0x0020, "xi:back"}, {0x0010, "xi:start"},
	{0x0040, "xi:ls"}, {0x0080, "xi:rs"},
}

// XInputButtonNames lists the buttons XInput reports.
func XInputButtonNames() []string {
	out := make([]string, len(xinputButtons))
	for i, b := range xinputButtons {
		out[i] = b.name
	}
	return out
}

func xinputGet(slot int) (xinputState, bool) {
	var st xinputState
	r, _, _ := procXInputGetState.Call(uintptr(slot), uintptr(unsafe.Pointer(&st)))
	return st, r == 0
}

// XInputSlots reports which of the four XInput user indexes are connected.
func XInputSlots() []bool {
	out := make([]bool, 4)
	if procXInputGetState.Find() != nil {
		return out
	}
	for i := range out {
		_, out[i] = xinputGet(i)
	}
	return out
}

// StartXInput polls an XInput slot (0-3); slot < 0 picks the first connected one.
func StartXInput(deviceID string, slot int, sink Sink) (*Session, error) {
	if err := procXInputGetState.Find(); err != nil {
		return nil, fmt.Errorf("xinput1_4.dll indisponível: %w", err)
	}
	if slot < 0 {
		for i, ok := range XInputSlots() {
			if ok {
				slot = i
				break
			}
		}
		if slot < 0 {
			return nil, errors.New("nenhum controle XInput conectado")
		}
	}
	if slot > 3 {
		return nil, errors.New("slot XInput inválido")
	}

	s := newSession()
	go func() {
		defer close(s.done)
		th := &throttle{sink: sink}
		tick := time.NewTicker(8 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-s.stop:
				return
			case <-tick.C:
			}
			raw, ok := xinputGet(slot)
			st := State{DeviceID: deviceID, Source: "xinput", Slot: slot, Hat: -1, Axes: map[string]float64{}}
			if ok {
				for _, b := range xinputButtons {
					if raw.Buttons&b.mask != 0 {
						st.Buttons = append(st.Buttons, b.name)
					}
				}
				st.Hat = dpadAngle(raw.Buttons & 0x000F)
				st.Axes["LX"] = float64(raw.ThumbLX) / 32767
				st.Axes["LY"] = float64(raw.ThumbLY) / 32767
				st.Axes["RX"] = float64(raw.ThumbRX) / 32767
				st.Axes["RY"] = float64(raw.ThumbRY) / 32767
				st.Axes["LT"] = float64(raw.LeftTrigger)/127.5 - 1
				st.Axes["RT"] = float64(raw.RightTrigger)/127.5 - 1
			}
			th.push(st)
			th.flush()
		}
	}()
	return s, nil
}

func dpadAngle(bits uint16) int {
	up, down, left, right := bits&1 != 0, bits&2 != 0, bits&4 != 0, bits&8 != 0
	switch {
	case up && right:
		return 45
	case down && right:
		return 135
	case down && left:
		return 225
	case up && left:
		return 315
	case up:
		return 0
	case right:
		return 90
	case down:
		return 180
	case left:
		return 270
	}
	return -1
}
