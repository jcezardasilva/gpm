//go:build windows

package core

import (
	"context"
	"errors"
	"time"

	"gpm/internal/devices"
	"gpm/internal/hid"
	"gpm/internal/tester"
)

// Battery is the charge of a controller, as precisely as it tells.
type Battery struct {
	Known    bool   `json:"known"`             // false: the controller tells nothing
	Wired    bool   `json:"wired"`             // powered by the cable, without telling a charge
	Percent  *int   `json:"percent,omitempty"` // only some controllers have it
	Level    string `json:"level,omitempty"`   // "empty", "low", "medium" or "full"
	Charging bool   `json:"charging"`
}

// Power is what is known about the energy of a connected controller.
type Power struct {
	DeviceID string  `json:"deviceId"`
	Battery  Battery `json:"battery"`
	// Seconds since the last input; absent if the controller is not being read.
	IdleSeconds *int `json:"idleSeconds,omitempty"`
	// false: no input since GPM started reading, so it may be idle for longer.
	IdleExact bool `json:"idleExact"`
	// After how many idle minutes the controller turns itself off. No controller
	// tells it: this is the usual value of the model, absent if not known.
	AutoOffMinutes *int `json:"autoOffMinutes,omitempty"`
	// About a minute from turning itself off, by that estimate.
	TurningOff bool `json:"turningOff"`
	CanVibrate bool `json:"canVibrate"`
}

// xboxAutoOff is widely reported, but not in the official documentation.
const xboxAutoOff = 15

var levels = []string{"empty", "low", "medium", "full"}

// GetPower joins what the live reading, Windows and XInput know. reading is
// nil if the controller is not being read.
func GetPower(d devices.Device, slot int, reading *tester.Reading) Power {
	p := Power{DeviceID: d.ID, CanVibrate: canVibrate(d)}
	var report *hid.Battery
	if reading != nil {
		report = reading.Battery
		s := int(reading.Idle.Seconds())
		p.IdleSeconds, p.IdleExact = &s, reading.IdleExact
	}
	percent, hasPercent := d.BatteryPercent()
	xi, hasXI := tester.XInputBattery{}, false
	if d.API == devices.APIXInput {
		xi, hasXI = tester.ReadXInputBattery(slot)
	}
	switch {
	case report != nil:
		p.Battery = Battery{Known: true, Percent: &report.Percent, Charging: report.Charging, Level: levelOf(report.Percent)}
	case hasPercent:
		p.Battery = Battery{Known: true, Percent: &percent, Level: levelOf(percent)}
	case hasXI && xi.Wired:
		p.Battery = Battery{Known: true, Wired: true}
	case hasXI:
		p.Battery = Battery{Known: true, Level: levels[xi.Level]}
	}
	if d.API == devices.APIXInput && d.VID == "045E" && p.Battery.Known && !p.Battery.Wired {
		m := xboxAutoOff
		p.AutoOffMinutes = &m
		p.TurningOff = reading != nil && turningOff(reading.Idle, xboxAutoOff*time.Minute)
	}
	return p
}

// offWarning is how long before the limit the user is warned.
const offWarning = time.Minute

// turningOff also gives up some time after the limit: a controller that is
// still on by then does not follow the estimate, and the warning would never end.
func turningOff(idle, limit time.Duration) bool {
	return idle >= limit-offWarning && idle < limit+offWarning
}

func levelOf(percent int) string {
	switch {
	case percent <= 5:
		return levels[0]
	case percent <= 25:
		return levels[1]
	case percent <= 75:
		return levels[2]
	}
	return levels[3]
}

func canVibrate(d devices.Device) bool { return d.API == devices.APIXInput || d.Sony() }

// Vibrate tests the motors (0-1) of a controller and returns when they stop.
func Vibrate(ctx context.Context, v *tester.Vibrator, d devices.Device, slot int, strong, weak float64, dur time.Duration) error {
	if !canVibrate(d) {
		return tester.ErrNoVibration
	}
	if strong == 0 && weak == 0 {
		return errors.New("escolha ao menos um motor")
	}
	return v.Run(ctx, tester.Target{ID: d.ID, XInput: d.API == devices.APIXInput}, slot, strong, weak, dur)
}
