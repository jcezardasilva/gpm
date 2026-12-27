//go:build windows

package hid

import (
	"slices"
	"unsafe"

	"golang.org/x/sys/windows"
)

// diAxisOrder is the order DirectInput packs axes into DIJOYSTATE2 (X, Y, Z,
// Rx, Ry, Rz, then sliders). SDL — and therefore Steam — numbers a generic
// controller's axes "a0, a1…" in this order, skipping axes the device lacks.
var diAxisOrder = []uint16{0x30, 0x31, 0x32, 0x33, 0x34, 0x35, 0x36, 0x37, 0x38}

// Layout lists the inputs a controller declares, ordered the way DirectInput
// (and so SDL/Steam) numbers them: Buttons[i] is SDL "b<i>", Axes[i] is "a<i>".
type Layout struct {
	Buttons []uint16 // Button-page usages, ascending
	Axes    []string // axis names as the decoder reports them ("X", "Rz"…)
	Hat     bool
}

// ReadLayout reads the input layout of a HID interface (metadata only).
func ReadLayout(path string) (Layout, error) {
	var l Layout
	h, err := Open(path, 0, false)
	if err != nil {
		return l, err
	}
	defer windows.CloseHandle(h)
	pp, err := preparsed(h)
	if err != nil {
		return l, err
	}
	defer freePreparsed(pp)
	caps, err := getCaps(pp)
	if err != nil {
		return l, err
	}

	if n := caps.NumberInputButtonCaps; n > 0 {
		bc := make([]rawCaps, n)
		procGetButtonCaps.Call(hidpInput, uintptr(unsafe.Pointer(&bc[0])), uintptr(unsafe.Pointer(&n)), pp)
		for _, c := range bc[:n] {
			if c.UsagePage != 0x09 {
				continue
			}
			lo, hi := int(c.UsageMin), int(c.UsageMin)
			if c.IsRange != 0 {
				hi = min(int(c.UsageMax), lo+127)
			}
			for u := lo; u <= hi; u++ {
				if !slices.Contains(l.Buttons, uint16(u)) {
					l.Buttons = append(l.Buttons, uint16(u))
				}
			}
		}
		slices.Sort(l.Buttons)
	}

	present := map[uint16]bool{}
	if n := caps.NumberInputValueCaps; n > 0 {
		vc := make([]rawCaps, n)
		procGetValueCaps.Call(hidpInput, uintptr(unsafe.Pointer(&vc[0])), uintptr(unsafe.Pointer(&n)), pp)
		for _, c := range vc[:n] {
			if c.UsagePage != 0x01 {
				continue
			}
			lo, hi := int(c.UsageMin), int(c.UsageMin)
			if c.IsRange != 0 {
				hi = min(int(c.UsageMax), lo+63)
			}
			for u := lo; u <= hi; u++ {
				if u == usageHat {
					l.Hat = true
				} else {
					present[uint16(u)] = true
				}
			}
		}
	}
	for _, u := range diAxisOrder {
		if present[u] {
			l.Axes = append(l.Axes, axisNames[u])
		}
	}
	return l, nil
}
