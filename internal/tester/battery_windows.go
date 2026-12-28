//go:build windows

package tester

import (
	"context"
	"time"
	"unsafe"

	"gpm/internal/hid"
)

var (
	procXInputSetState   = modXInput.NewProc("XInputSetState")
	procXInputGetBattery = modXInput.NewProc("XInputGetBatteryInformation")
)

// XInputBattery is the coarse information that XInput gives.
type XInputBattery struct {
	Wired bool
	Level int // 0 (empty) to 3 (full), -1 if unknown
}

// ReadXInputBattery asks for the battery of a slot. ok is false if the
// controller does not tell anything.
func ReadXInputBattery(slot int) (b XInputBattery, ok bool) {
	if slot < 0 || slot > 3 || procXInputGetBattery.Find() != nil {
		return b, false
	}
	var info struct{ kind, level uint8 }
	if r, _, _ := procXInputGetBattery.Call(uintptr(slot), 0, uintptr(unsafe.Pointer(&info))); r != 0 {
		return b, false
	}
	switch info.kind {
	case 1:
		return XInputBattery{Wired: true, Level: -1}, true
	case 2, 3: // alkaline, NiMH
		if info.level <= 3 {
			return XInputBattery{Level: int(info.level)}, true
		}
	}
	return b, false
}

// SampleBattery reads a HID controller for a moment, just to find its battery.
func SampleBattery(ctx context.Context, id string, wait time.Duration) *hid.Battery {
	sess, err := StartHID(id, Sink{})
	if err != nil {
		return nil
	}
	defer sess.Stop()
	end := time.After(wait)
	for {
		if b := sess.battery.Load(); b != nil {
			return b
		}
		select {
		case <-ctx.Done():
			return nil
		case <-end:
			return nil
		case <-time.After(20 * time.Millisecond):
		}
	}
}

// Reading is what the live reading knows besides the inputs.
type Reading struct {
	Slot      int           // XInput user index, -1 for HID or not assigned yet
	Battery   *hid.Battery  // from the input reports; nil if they don't have it
	Idle      time.Duration // since the last input
	IdleExact bool          // false: no input seen yet, it may be longer
}

// Reading returns ok = false if the controller is not being read now.
func (p *Pool) Reading(id string) (r Reading, ok bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	e := p.entries[id]
	if e == nil {
		return Reading{Slot: -1}, false
	}
	r.Slot = e.slot
	if e.sess == nil {
		return r, false
	}
	r.Battery = e.sess.battery.Load()
	r.Idle, r.IdleExact = e.activity.idle(time.Now())
	return r, true
}
