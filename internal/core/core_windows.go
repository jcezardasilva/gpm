//go:build windows

// Package core holds the GPM operations shared by the tray app and the MCP server.
package core

import (
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"gpm/internal/devices"
	"gpm/internal/hid"
	"gpm/internal/inputlog"
	"gpm/internal/msix"
	"gpm/internal/profiles"
	"gpm/internal/tester"
)

// DefaultCorner is where the overlay goes if the user never chose a corner.
const DefaultCorner = "top-right"

// OverlayCorners are the accepted overlay positions.
var OverlayCorners = []string{"top-left", "top-right", "bottom-left", "bottom-right"}

// DeviceView is a connected controller together with its remembered profile.
type DeviceView struct {
	devices.Device
	Key          string           `json:"key"`
	Profile      profiles.Profile `json:"profile"`
	KnownProfile bool             `json:"knownProfile"` // false = first time seen
}

// View joins a device with its profile, without saving anything.
func View(store *profiles.Store, d devices.Device) DeviceView {
	key := d.ProfileKey()
	p, found := store.Resolve(key, d.ModelKey())
	FillDevice(&p, d) // a forgotten or new profile has no identity yet
	return DeviceView{Device: d, Key: key, Profile: p, KnownProfile: found}
}

// FillDevice copies what was detected into the profile of the device.
func FillDevice(p *profiles.Profile, d devices.Device) {
	p.VID, p.PID, p.Serial, p.Name = d.VID, d.PID, d.Serial, d.Name
	if p.Platform == "" {
		p.Platform = string(d.Platform)
	}
}

var colorRe = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// extraLayouts are the drawings of frontend/layouts.js besides the one of each
// platform.
var extraLayouts = []string{"playstation4", "ipega"}

// ValidateProfile checks the values a user can edit.
func ValidateProfile(p profiles.Profile) error {
	if p.Deadzone < 0 || p.Deadzone > 0.5 {
		return errors.New("zona morta deve estar entre 0 e 0,5")
	}
	if p.Color != "" && !colorRe.MatchString(p.Color) {
		return errors.New("cor inválida")
	}
	if p.Platform != "" && !validPlatform(p.Platform) {
		return fmt.Errorf("plataforma desconhecida: %q", p.Platform)
	}
	if p.Layout != "" && !validPlatform(p.Layout) && !slices.Contains(extraLayouts, p.Layout) {
		return fmt.Errorf("layout desconhecido: %q", p.Layout)
	}
	logical := devices.Platforms[0].Faces
	for in, out := range p.ButtonMap {
		if !inputRe.MatchString(in) {
			return fmt.Errorf("entrada física inválida: %q (ex.: btn:1)", in)
		}
		if _, ok := logical[out]; !ok {
			return fmt.Errorf("botão lógico desconhecido: %q (aceitos: %s)", out,
				strings.Join(slices.Sorted(maps.Keys(logical)), ", "))
		}
	}
	return nil
}

// inputRe matches the physical inputs that a button map can use.
var inputRe = regexp.MustCompile(`^(btn:\d{1,5}|xi:[a-z]+|axis:\w+|hat(:\w+)?)$`)

func validPlatform(id string) bool {
	return slices.ContainsFunc(devices.Platforms, func(p devices.PlatformInfo) bool { return string(p.ID) == id })
}

// Targets lists what a tester.Pool should read, in a stable order.
func Targets(list []devices.Device) []tester.Target {
	list = slices.SortedFunc(slices.Values(list), func(a, b devices.Device) int { return strings.Compare(a.ID, b.ID) })
	out := make([]tester.Target, 0, len(list))
	for _, d := range list {
		out = append(out, tester.Target{ID: d.ID, XInput: d.API == devices.APIXInput})
	}
	return out
}

// Record sends a raw reading to a recording.
func Record(rec *inputlog.Recorder, st tester.State) {
	if st.Source == "xinput" && len(st.Axes) == 0 { // no axes: the slot is empty
		return
	}
	rec.Push(inputlog.Sample{DeviceID: st.DeviceID, Buttons: st.Buttons, Axes: st.Axes, Hat: st.Hat}, time.Now())
}

// LogDir is the folder of the button recordings.
func LogDir() (string, error) {
	dir, err := msix.DataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "logs"), nil
}

// LogDevice lists the inputs worth checking: the mapped ones, or everything
// the controller declares if it has no saved map.
func LogDevice(v DeviceView) inputlog.Device {
	d := inputlog.Device{ID: v.ID, Name: v.Name, Labels: map[string]string{}}
	if v.Profile.Alias != "" {
		d.Name = v.Profile.Alias
	}
	var faces map[string]string
	for _, p := range devices.Platforms {
		if string(p.ID) == v.Profile.Platform {
			faces = p.Faces
		}
	}
	for phys, logical := range v.Profile.ButtonMap {
		d.Labels[phys] = logical
		if f := faces[logical]; f != "" {
			d.Labels[phys] = f
		}
	}
	switch {
	case v.API == devices.APIXInput:
		d.Inputs = append(tester.XInputButtonNames(), "LT", "RT")
	case len(v.Profile.ButtonMap) > 0:
		d.Inputs = slices.SortedFunc(maps.Keys(v.Profile.ButtonMap), inputlog.Compare)
	default:
		if l, err := hid.ReadLayout(v.ID); err == nil {
			for _, u := range l.Buttons {
				d.Inputs = append(d.Inputs, hid.ButtonName(u))
			}
		}
	}
	return d
}
