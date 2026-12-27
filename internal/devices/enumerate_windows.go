//go:build windows

package devices

import (
	"fmt"
	"log/slog"
	"sort"
	"strings"

	"golang.org/x/sys/windows"

	"gpm/internal/hid"
)

// Enumerate lists every game controller currently present.
func Enumerate() ([]Device, error) {
	var out []Device

	hidPaths, err := listInterfaces(&GUIDInterfaceHID)
	if err != nil {
		return nil, err
	}
	for _, p := range hidPaths {
		if d, ok := probeHID(p); ok {
			out = append(out, d)
		}
	}

	xusbPaths, err := listInterfaces(&GUIDInterfaceXUSB)
	if err != nil {
		slog.Warn("listing XUSB interfaces", "err", err)
	}
	for _, p := range xusbPaths {
		if d, ok := probeXUSB(p); ok {
			out = append(out, d)
		}
	}

	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func probeHID(path string) (Device, bool) {
	h, err := hid.Open(path, 0, false)
	if err != nil {
		return Device{}, false // not openable yet, or exclusive; next enumeration retries
	}
	defer windows.CloseHandle(h)

	info, err := hid.Query(h)
	if err != nil || !hid.IsGameController(info.UsagePage, info.Usage) {
		return Device{}, false
	}

	d := Device{
		ID:           path,
		VID:          fmt.Sprintf("%04X", info.VendorID),
		PID:          fmt.Sprintf("%04X", info.ProductID),
		Serial:       strings.TrimSpace(info.Serial),
		Manufacturer: cleanName(info.Manufacturer),
		Bus:          busFromPath(path),
		API:          APIHID,
	}
	// "IG_" marks controllers driven by xinputhid (Xbox over Bluetooth): their
	// HID reports are incomplete (triggers share an axis), XInput is the right reader.
	if strings.Contains(strings.ToLower(path), "&ig_") {
		d.API = APIXInput
	}
	d.Platform, d.Model = Identify(d.VID, d.PID, d.API)
	d.Name = firstNonEmpty(d.Model, cleanName(info.Product), "Controle HID")
	return d, true
}

func probeXUSB(path string) (Device, bool) {
	inst := interfaceInstanceID(path)
	// xinputhid also publishes XUSB on the HID devnode; that controller is
	// already listed through its HID interface.
	if strings.HasPrefix(strings.ToUpper(inst), `HID\`) {
		return Device{}, false
	}
	vid, pid, ok := vidPidFromPath(path)
	if !ok {
		vid, pid, ok = vidPidFromPath(inst)
	}
	if !ok {
		vid, pid = "0000", "0000"
	}
	d := Device{ID: path, VID: vid, PID: pid, Bus: BusUSB, API: APIXInput}
	if i := strings.LastIndex(inst, `\`); i >= 0 {
		if s := inst[i+1:]; s != "" && !strings.Contains(s, "&") {
			d.Serial = s // a real USB serial; '&' means a port-derived ID
		}
	}
	var nodeName string
	if dn, found := locateDevNode(inst); found {
		nodeName = devNodeName(dn)
		if nodeName == "" {
			if parent, ok := devNodeParent(dn); ok {
				nodeName = devNodeName(parent)
			}
		}
	}
	d.Platform, d.Model = Identify(d.VID, d.PID, d.API)
	d.Name = firstNonEmpty(d.Model, nodeName, "Controle XInput")
	return d, true
}

// cleanName collapses the padding many cheap controllers put in USB strings.
func cleanName(s string) string { return strings.Join(strings.Fields(s), " ") }

func firstNonEmpty(s ...string) string {
	for _, v := range s {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
