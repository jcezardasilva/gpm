package hid

import (
	"encoding/binary"
	"hash/crc32"
)

// Battery is what a controller tells about its charge.
type Battery struct {
	Percent  int // -1 if unknown
	Charging bool
	Full     bool
}

type sonyModel int

const (
	dualShock4 sonyModel = iota + 1
	dualSense
)

// Sony handles what the HID descriptor of a DualShock 4 or DualSense does not
// tell: battery, rumble and, over Bluetooth, the extended input reports. The
// layouts are the ones documented by the Linux driver hid-playstation.
type Sony struct {
	model     sonyModel
	bluetooth bool
	seq       byte
}

// NewSony returns nil if the controller is not one of these.
func NewSony(vid, pid uint16, bluetooth bool) *Sony {
	if vid != 0x054C {
		return nil
	}
	switch pid {
	case 0x05C4, 0x09CC, 0x0BA0:
		return &Sony{model: dualShock4, bluetooth: bluetooth}
	case 0x0CE6, 0x0DF2:
		return &Sony{model: dualSense, bluetooth: bluetooth}
	}
	return nil
}

// Input returns the report to be decoded and the battery, if the report has it.
//
// Over Bluetooth these controllers start with a short report 0x01, the one
// their descriptor explains. After any program sends them an output report, or
// reads some feature reports, they switch until reconnected to an extended one
// that the descriptor does not explain. Input rewrites it as the short one.
func (s *Sony) Input(report []byte) ([]byte, *Battery) {
	if len(report) == 0 {
		return report, nil
	}
	if !s.bluetooth {
		at := 30
		if s.model == dualSense {
			at = 53
		}
		if report[0] != 0x01 || len(report) <= at {
			return report, nil
		}
		return report, s.battery(report[at])
	}

	short := make([]byte, len(report))
	short[0] = 0x01
	switch {
	case s.model == dualShock4 && report[0] == 0x11 && len(report) > 32:
		copy(short[1:10], report[3:12])
		return short, s.battery(report[32])
	case s.model == dualSense && report[0] == 0x31 && len(report) > 54:
		d := report[2:]           // sticks (4), triggers (2), sequence, buttons
		copy(short[1:5], d[0:4])  // sticks
		copy(short[5:8], d[7:10]) // buttons
		short[7] &= 0x03          // the short report has a counter in the other bits
		copy(short[8:10], d[4:6]) // triggers
		return short, s.battery(report[54])
	}
	return report, nil
}

func (s *Sony) battery(status byte) *Battery {
	level, state := int(status&0x0F), status>>4
	b := &Battery{Percent: min(level*10+5, 100)} // each step covers 10%: use the middle
	if s.model == dualSense {
		switch state {
		case 0:
		case 1:
			b.Charging = true
		case 2:
			b.Percent, b.Full = 100, true
		default: // charging error
			return nil
		}
		return b
	}
	if state&1 == 0 { // no cable
		return b
	}
	switch {
	case level <= 10:
		b.Charging = true
	case level == 11:
		b.Percent, b.Full = 100, true
	default: // charging error
		return nil
	}
	return b
}

// Rumble builds the output report that sets both motors (0-255). strong is the
// left motor and weak the right one. Lights and sound are not touched.
func (s *Sony) Rumble(strong, weak byte) []byte {
	var r []byte
	if s.model == dualShock4 {
		if s.bluetooth {
			r = make([]byte, 78)
			r[0], r[1] = 0x11, 0xC0 // HID data followed by a CRC
			r[3], r[6], r[7] = 0x01, weak, strong
		} else {
			r = make([]byte, 32)
			r[0], r[1], r[4], r[5] = 0x05, 0x01, weak, strong
		}
	} else {
		at := 1 // where the part common to USB and Bluetooth starts
		if s.bluetooth {
			r = make([]byte, 78)
			r[0], r[1], r[2] = 0x31, s.seq<<4, 0x10
			s.seq = (s.seq + 1) & 0x0F
			at = 3
		} else {
			r = make([]byte, 48)
			r[0] = 0x02
		}
		// Old and new firmwares use different flags for the same thing.
		r[at], r[at+2], r[at+3], r[at+38] = 0x03, weak, strong, 0x04
	}
	if s.bluetooth {
		crc := crc32.NewIEEE()
		crc.Write([]byte{0xA2}) // Bluetooth header of an output report
		crc.Write(r[:74])
		binary.LittleEndian.PutUint32(r[74:], crc.Sum32())
	}
	return r
}
