// Package devices detects game controllers and identifies their platform.
package devices

import (
	"fmt"
	"strconv"
	"strings"

	"gpm/internal/hid"
)

// Bus is how the controller is attached.
type Bus string

const (
	BusUSB       Bus = "usb"
	BusBluetooth Bus = "bluetooth"
	BusBLE       Bus = "ble"
	BusUnknown   Bus = "unknown"
)

// API is how GPM reads the controller's inputs.
type API string

const (
	APIHID    API = "hid"
	APIXInput API = "xinput"
)

// Device is one connected controller as seen in the current session.
type Device struct {
	// ID is the interface symbolic link: unique while connected, not stable across reboots.
	ID           string   `json:"id"`
	VID          string   `json:"vid"` // 4 upper-case hex digits
	PID          string   `json:"pid"`
	Serial       string   `json:"serial,omitempty"`
	Name         string   `json:"name"`
	Manufacturer string   `json:"manufacturer,omitempty"`
	Bus          Bus      `json:"bus"`
	API          API      `json:"api"`
	Platform     Platform `json:"platform"` // detected, before user override
	Model        string   `json:"model,omitempty"`
}

// ProfileKey identifies the physical device for remembering its configuration.
func (d Device) ProfileKey() string {
	if d.Serial != "" {
		return fmt.Sprintf("%s:%s:%s", d.VID, d.PID, strings.ToLower(d.Serial))
	}
	return d.ModelKey()
}

// ModelKey identifies the controller model (all units share it).
func (d Device) ModelKey() string { return d.VID + ":" + d.PID }

// Sony reports whether it is a DualShock 4 or DualSense, whose battery and
// motors GPM knows how to use.
func (d Device) Sony() bool {
	vid, _ := strconv.ParseUint(d.VID, 16, 16)
	pid, _ := strconv.ParseUint(d.PID, 16, 16)
	return d.API == APIHID && hid.NewSony(uint16(vid), uint16(pid), false) != nil
}

// busFromPath infers the transport from a HID interface path.
func busFromPath(path string) Bus {
	p := strings.ToLower(path)
	switch {
	case strings.Contains(p, "00001124-0000-1000-8000-00805f9b34fb"):
		return BusBluetooth
	case strings.Contains(p, "00001812-0000-1000-8000-00805f9b34fb"), strings.Contains(p, "bthledevice"):
		return BusBLE
	case strings.Contains(p, "vid_") || strings.HasPrefix(p, `\\?\usb#`):
		return BusUSB
	}
	return BusUnknown
}

// vidPidFromPath extracts VID/PID from paths like "...vid_045e&pid_0b12..." or
// Bluetooth forms "..._vid&0002054c_pid&09cc...".
func vidPidFromPath(path string) (vid, pid string, ok bool) {
	p := strings.ToLower(path)
	if i := strings.Index(p, "vid_"); i >= 0 && len(p) >= i+8 {
		vid = p[i+4 : i+8]
	} else if i := strings.Index(p, "vid&"); i >= 0 && len(p) >= i+12 {
		vid = p[i+8 : i+12] // skip the 4-digit vendor-source prefix
	}
	if i := strings.Index(p, "pid_"); i >= 0 && len(p) >= i+8 {
		pid = p[i+4 : i+8]
	} else if i := strings.Index(p, "pid&"); i >= 0 && len(p) >= i+8 {
		pid = p[i+4 : i+8]
	}
	return strings.ToUpper(vid), strings.ToUpper(pid), vid != "" && pid != ""
}
