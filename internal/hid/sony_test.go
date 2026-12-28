package hid

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"testing"
)

func TestSonyModels(t *testing.T) {
	if NewSony(0x054C, 0x09CC, false) == nil || NewSony(0x054C, 0x0CE6, true) == nil {
		t.Error("known model refused")
	}
	if NewSony(0x054C, 0x0268, false) != nil || NewSony(0x045E, 0x09CC, false) != nil {
		t.Error("unknown model accepted")
	}
}

func TestSonyBluetoothExtendedReports(t *testing.T) {
	// The same inputs in both layouts: sticks 1-4, buttons 5-7, triggers 8-9.
	want := []byte{0x01, 11, 12, 13, 14, 0x28, 0x22, 0x01, 21, 22}

	ds4 := make([]byte, 78)
	ds4[0] = 0x11
	copy(ds4[3:], want[1:])
	ds4[32] = 0x07
	got, b := NewSony(0x054C, 0x09CC, true).Input(ds4)
	if !bytes.Equal(got[:10], want) || len(got) != len(ds4) || b == nil || b.Percent != 75 || b.Charging {
		t.Errorf("DS4: % x %+v", got[:10], b)
	}

	ds := make([]byte, 78)
	ds[0] = 0x31
	copy(ds[2:], []byte{11, 12, 13, 14, 21, 22, 99, 0x28, 0x22, 0x01 | 0x04})
	ds[54] = 0x14
	got, b = NewSony(0x054C, 0x0CE6, true).Input(ds)
	if !bytes.Equal(got[:10], want) || b == nil || b.Percent != 45 || !b.Charging {
		t.Errorf("DualSense: % x %+v", got[:10], b)
	}

	// The short report has no battery: zeros after it are not "5%".
	short := append(bytes.Clone(want), make([]byte, 68)...)
	if got, b = NewSony(0x054C, 0x0CE6, true).Input(short); b != nil || !bytes.Equal(got, short) {
		t.Error("short report changed or read as having a battery")
	}
}

func TestSonyBattery(t *testing.T) {
	ds4, ds := NewSony(0x054C, 0x09CC, false), NewSony(0x054C, 0x0CE6, false)
	for _, c := range []struct {
		s      *Sony
		at     int
		status byte
		want   *Battery
	}{
		{ds4, 30, 0x0A, &Battery{Percent: 100}},
		{ds4, 30, 0x13, &Battery{Percent: 35, Charging: true}},
		{ds4, 30, 0x1B, &Battery{Percent: 100, Full: true}},
		{ds4, 30, 0x1F, nil},
		{ds, 53, 0x00, &Battery{Percent: 5}},
		{ds, 53, 0x2A, &Battery{Percent: 100, Full: true}},
		{ds, 53, 0xA0, nil},
	} {
		r := make([]byte, 64)
		r[0], r[c.at] = 0x01, c.status
		_, got := c.s.Input(r)
		if (got == nil) != (c.want == nil) || (got != nil && *got != *c.want) {
			t.Errorf("status %#x: %+v, want %+v", c.status, got, c.want)
		}
	}
	if _, b := ds.Input([]byte{0x01, 2}); b != nil {
		t.Error("truncated report has no battery")
	}
}

func TestSonyRumble(t *testing.T) {
	const strong, weak = 200, 100
	for _, c := range []struct {
		pid             uint16
		bt              bool
		id              byte
		size, left, rgt int
	}{
		{0x09CC, false, 0x05, 32, 5, 4}, {0x09CC, true, 0x11, 78, 7, 6},
		{0x0CE6, false, 0x02, 48, 4, 3}, {0x0CE6, true, 0x31, 78, 6, 5},
	} {
		r := NewSony(0x054C, c.pid, c.bt).Rumble(strong, weak)
		if len(r) != c.size || r[0] != c.id || r[c.left] != strong || r[c.rgt] != weak {
			t.Errorf("%04X bt=%v: % x", c.pid, c.bt, r)
		}
		if c.bt {
			sum := crc32.ChecksumIEEE(append([]byte{0xA2}, r[:74]...))
			if binary.LittleEndian.Uint32(r[74:]) != sum {
				t.Errorf("%04X: bad CRC", c.pid)
			}
		}
	}
}
