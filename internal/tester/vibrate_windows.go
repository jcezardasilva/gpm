//go:build windows

package tester

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"gpm/internal/hid"
)

// MaxVibration limits a vibration test.
const MaxVibration = 5 * time.Second

// ErrNoVibration means that GPM does not know how to make a controller vibrate.
var ErrNoVibration = errors.New("o GPM só testa a vibração de controles XInput (Xbox), DualShock 4 e DualSense")

// motors sets the intensity (0-1) of the strong (left) and weak (right) motors.
type motors interface {
	set(strong, weak float64) error
	close()
}

// Vibrator runs vibration tests, one at a time per controller. The zero value
// is ready to use.
type Vibrator struct {
	mu   sync.Mutex
	jobs map[string]*vibration

	open func(t Target, slot int) (motors, error) // replaced in tests
}

type vibration struct {
	cancel context.CancelFunc
	done   chan struct{}
}

// Run makes a controller vibrate for d and always turns the motors off at the
// end. It replaces the test in progress on the same controller, if any.
func (v *Vibrator) Run(ctx context.Context, t Target, slot int, strong, weak float64, d time.Duration) error {
	if !(strong >= 0 && strong <= 1 && weak >= 0 && weak <= 1) {
		return errors.New("a intensidade deve estar entre 0 e 1")
	}
	if d <= 0 || d > MaxVibration {
		return fmt.Errorf("a duração deve ser de até %d s", int(MaxVibration.Seconds()))
	}
	ctx, cancel := context.WithTimeout(ctx, d)
	defer cancel()
	me := &vibration{cancel: cancel, done: make(chan struct{})}
	v.mu.Lock()
	if v.jobs == nil {
		v.jobs = map[string]*vibration{}
	}
	prev := v.jobs[t.ID]
	v.jobs[t.ID] = me
	open := v.open
	v.mu.Unlock()
	defer func() {
		v.mu.Lock()
		if v.jobs[t.ID] == me {
			delete(v.jobs, t.ID)
		}
		v.mu.Unlock()
		close(me.done)
	}()
	if prev != nil {
		prev.cancel()
		<-prev.done
	}

	if open == nil {
		open = openMotors
	}
	m, err := open(t, slot)
	if err != nil {
		return err
	}
	defer m.close()
	if ctx.Err() != nil { // stopped before it started
		return nil
	}
	err = m.set(strong, weak)
	if err == nil {
		<-ctx.Done()
	}
	return errors.Join(err, m.set(0, 0))
}

// Stop ends the test of a controller and waits for the motors to be off.
func (v *Vibrator) Stop(id string) {
	v.mu.Lock()
	j := v.jobs[id]
	v.mu.Unlock()
	if j != nil {
		j.cancel()
		<-j.done
	}
}

// StopAll ends every test, for when the program exits.
func (v *Vibrator) StopAll() {
	v.mu.Lock()
	ids := make([]string, 0, len(v.jobs))
	for id := range v.jobs {
		ids = append(ids, id)
	}
	v.mu.Unlock()
	for _, id := range ids {
		v.Stop(id)
	}
}

func openMotors(t Target, slot int) (motors, error) {
	if t.XInput {
		if slot < 0 || slot > 3 {
			return nil, errors.New(errNoSlot)
		}
		if err := procXInputSetState.Find(); err != nil {
			return nil, err
		}
		return xinputMotors(slot), nil
	}
	return openHIDMotors(t.ID)
}

// ---- XInput -----------------------------------------------------------------

type xinputMotors int

func (slot xinputMotors) set(strong, weak float64) error {
	vib := struct{ left, right uint16 }{uint16(strong * 65535), uint16(weak * 65535)}
	if r, _, _ := procXInputSetState.Call(uintptr(slot), uintptr(unsafe.Pointer(&vib))); r != 0 {
		return fmt.Errorf("vibração XInput: %w", windows.Errno(r))
	}
	return nil
}

func (xinputMotors) close() {}

// ---- HID --------------------------------------------------------------------

type hidMotors struct {
	h      windows.Handle
	sony   *hid.Sony
	length int
}

func openHIDMotors(path string) (motors, error) {
	h, err := hid.Open(path, windows.GENERIC_READ|windows.GENERIC_WRITE, true)
	if err != nil {
		return nil, fmt.Errorf("não foi possível abrir o controle para vibrar: %w", err)
	}
	sony := hid.SonyOf(h, path)
	if sony == nil {
		windows.CloseHandle(h)
		return nil, ErrNoVibration
	}
	n, err := hid.OutputLen(h)
	if err != nil {
		windows.CloseHandle(h)
		return nil, err
	}
	return &hidMotors{h, sony, n}, nil
}

func (m *hidMotors) set(strong, weak float64) error {
	r := m.sony.Rumble(byte(strong*255), byte(weak*255))
	if len(r) < m.length { // Windows wants the longest report of the descriptor
		r = append(r, make([]byte, m.length-len(r))...)
	}
	ev, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(ev)
	ov := &windows.Overlapped{HEvent: ev}
	if err := windows.WriteFile(m.h, r, nil, ov); err != nil && !errors.Is(err, windows.ERROR_IO_PENDING) {
		return fmt.Errorf("vibração HID: %w", err)
	}
	if s, _ := windows.WaitForSingleObject(ev, 1000); s != windows.WAIT_OBJECT_0 {
		windows.CancelIoEx(m.h, ov)
	}
	var n uint32
	if err := windows.GetOverlappedResult(m.h, ov, &n, true); err != nil {
		return fmt.Errorf("vibração HID: %w", err)
	}
	return nil
}

func (m *hidMotors) close() { windows.CloseHandle(m.h) }
