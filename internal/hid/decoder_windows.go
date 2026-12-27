//go:build windows

package hid

import (
	"fmt"
	"slices"
	"sort"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Generic Desktop usages for axes and the hat switch.
var axisNames = map[uint16]string{
	0x30: "X", 0x31: "Y", 0x32: "Z", 0x33: "Rx", 0x34: "Ry", 0x35: "Rz",
	0x36: "Slider", 0x37: "Dial", 0x38: "Wheel",
}

const usageHat = 0x39

type valueUsage struct {
	page, usage uint16
	min, max    int32
	bits        uint16
	name        string
}

// State is a decoded snapshot of a controller's inputs.
type State struct {
	Buttons []string           `json:"buttons"` // pressed inputs, e.g. "btn:1"
	Axes    map[string]float64 `json:"axes"`    // normalized to -1..1
	Hat     int                `json:"hat"`     // angle in degrees, -1 = centered
}

// Decoder decodes input reports using the device's HID report descriptor.
type Decoder struct {
	pp          uintptr
	buttonPages []uint16
	maxUsages   map[uint16]uint32
	values      []valueUsage
	// InputLen is the input report length, including the report ID byte.
	InputLen int
}

// NewDecoder builds a decoder for an open HID handle. Call Close when done.
func NewDecoder(h windows.Handle) (*Decoder, error) {
	pp, err := preparsed(h)
	if err != nil {
		return nil, err
	}
	caps, err := getCaps(pp)
	if err != nil {
		freePreparsed(pp)
		return nil, err
	}
	d := &Decoder{pp: pp, maxUsages: map[uint16]uint32{}, InputLen: int(caps.InputReportByteLength)}

	if n := caps.NumberInputButtonCaps; n > 0 {
		bc := make([]rawCaps, n)
		procGetButtonCaps.Call(hidpInput, uintptr(unsafe.Pointer(&bc[0])), uintptr(unsafe.Pointer(&n)), pp)
		seen := map[uint16]bool{}
		for _, c := range bc[:n] {
			// Only the Button page: vendor pages (e.g. 0xFF00 on DragonRise) report
			// constant junk that would look like a held button.
			if c.UsagePage == 0x09 && !seen[c.UsagePage] {
				seen[c.UsagePage] = true
				d.buttonPages = append(d.buttonPages, c.UsagePage)
				r, _, _ := procMaxUsageListLength.Call(hidpInput, uintptr(c.UsagePage), pp)
				d.maxUsages[c.UsagePage] = uint32(r)
			}
		}
	}

	if n := caps.NumberInputValueCaps; n > 0 {
		vc := make([]rawCaps, n)
		procGetValueCaps.Call(hidpInput, uintptr(unsafe.Pointer(&vc[0])), uintptr(unsafe.Pointer(&n)), pp)
		for i := range vc[:n] {
			c := &vc[i]
			lo, hi := int(c.UsageMin), int(c.UsageMin)
			if c.IsRange != 0 {
				hi = min(int(c.UsageMax), lo+63) // guard against absurd ranges
			}
			for i := lo; i <= hi; i++ {
				u := uint16(i)
				d.values = append(d.values, valueUsage{
					page: c.UsagePage, usage: u,
					min: c.logicalMin(), max: c.logicalMax(), bits: c.bitSize(),
					name: valueName(c.UsagePage, u),
				})
			}
		}
	}
	return d, nil
}

// ButtonName is how a Button-page usage appears in State.Buttons.
func ButtonName(usage uint16) string { return fmt.Sprintf("btn:%d", usage) }

func valueName(page, usage uint16) string {
	if page == 0x01 {
		if n, ok := axisNames[usage]; ok {
			return n
		}
		if usage == usageHat {
			return "hat"
		}
	}
	return fmt.Sprintf("val:%02x:%02x", page, usage)
}

// Close releases the preparsed data.
func (d *Decoder) Close() {
	if d.pp != 0 {
		freePreparsed(d.pp)
		d.pp = 0
	}
}

// Decode parses one input report (first byte is the report ID).
// Usages that don't belong to the report's ID are skipped silently.
func (d *Decoder) Decode(report []byte, into *State) {
	if len(report) == 0 {
		return
	}
	rp, rl := uintptr(unsafe.Pointer(&report[0])), uintptr(len(report))

	for _, page := range d.buttonPages {
		maxN := d.maxUsages[page]
		if maxN == 0 {
			continue
		}
		list := make([]uint16, maxN)
		n := maxN
		r, _, _ := procGetUsages.Call(hidpInput, uintptr(page), 0,
			uintptr(unsafe.Pointer(&list[0])), uintptr(unsafe.Pointer(&n)), d.pp, rp, rl)
		if uint32(r) != hidpStatusSuccess {
			continue
		}
		for _, u := range list[:n] {
			name := ButtonName(u)
			if !slices.Contains(into.Buttons, name) {
				into.Buttons = append(into.Buttons, name)
			}
		}
	}

	for _, v := range d.values {
		var raw uint32
		r, _, _ := procGetUsageValue.Call(hidpInput, uintptr(v.page), 0, uintptr(v.usage),
			uintptr(unsafe.Pointer(&raw)), d.pp, rp, rl)
		if uint32(r) != hidpStatusSuccess {
			continue
		}
		if v.name == "hat" {
			into.Hat = hatAngle(raw, v)
			continue
		}
		into.Axes[v.name] = normalize(raw, v)
	}
	sort.Strings(into.Buttons)
}

func signExtend(raw uint32, bits uint16) int64 {
	if bits == 0 || bits >= 32 {
		return int64(int32(raw))
	}
	shift := 64 - uint(bits)
	return int64(raw) << shift >> shift
}

func normalize(raw uint32, v valueUsage) float64 {
	lo, hi := int64(v.min), int64(v.max)
	val := int64(raw)
	if hi <= lo { // descriptor declares an unsigned range that overflowed int32
		lo, hi = 0, int64(1)<<v.bits-1
	} else if lo < 0 {
		val = signExtend(raw, v.bits)
	}
	if hi == lo {
		return 0
	}
	n := float64(val-lo)/float64(hi-lo)*2 - 1
	if n < -1 {
		n = -1
	} else if n > 1 {
		n = 1
	}
	return n
}

func hatAngle(raw uint32, v valueUsage) int {
	lo, hi := int64(v.min), int64(v.max)
	idx := int64(raw) - lo
	positions := hi - lo + 1
	if positions <= 0 || idx < 0 || idx >= positions {
		return -1
	}
	return int(idx * 360 / positions)
}
