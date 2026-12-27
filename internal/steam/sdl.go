// Package steam writes GPM controller profiles into Steam's generic-controller
// mappings (config.vdf "SDL_GamepadBind"), so Steam Input exposes the
// controller to games as a correctly laid-out virtual Xbox pad.
package steam

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// Controller is what BuildMapping needs to know about the physical device.
type Controller struct {
	VID, PID uint16
	Name     string
	Buttons  []uint16 // Button-page usages in DirectInput order (SDL "b<i>")
	Axes     []string // axis names in DirectInput order (SDL "a<i>")
	Hat      bool
}

// Mapping is a Steam/SDL mapping line and what could not be represented.
type Mapping struct {
	GUID     string   `json:"guid"`
	Line     string   `json:"line"`
	Warnings []string `json:"warnings"`
}

// sdlButton is the SDL field for each GPM logical button. SDL fields are
// positional: "a" is always the bottom face button, whatever its label.
var sdlButton = map[string]string{
	"south": "a", "east": "b", "west": "x", "north": "y",
	"l1": "leftshoulder", "r1": "rightshoulder", "l2": "lefttrigger", "r2": "righttrigger",
	"select": "back", "start": "start", "l3": "leftstick", "r3": "rightstick", "home": "guide",
	"dpad_up": "dpup", "dpad_down": "dpdown", "dpad_left": "dpleft", "dpad_right": "dpright",
}

// GUID builds the SDL joystick GUID Steam uses for a generic USB/HID
// controller read through DirectInput: bus 0x03, VID and PID little-endian,
// version, name CRC and driver bytes zero (SDL ignores them when matching).
func GUID(vid, pid uint16) string {
	return fmt.Sprintf("03000000%02x%02x0000%02x%02x000000000000",
		vid&0xff, vid>>8, pid&0xff, pid>>8)
}

// BuildMapping converts a GPM button map (physical "btn:N" -> logical) into
// an SDL mapping line. invertY flips both sticks' vertical axes.
func BuildMapping(c Controller, buttonMap map[string]string, invertY bool) (Mapping, error) {
	m := Mapping{GUID: GUID(c.VID, c.PID)}
	fields := map[string]string{}

	physical := make([]string, 0, len(buttonMap))
	for p := range buttonMap {
		physical = append(physical, p)
	}
	slices.Sort(physical)
	for _, p := range physical {
		logical := buttonMap[p]
		field, ok := sdlButton[logical]
		if !ok {
			m.Warnings = append(m.Warnings, fmt.Sprintf("botão lógico %q ignorado", logical))
			continue
		}
		usage, ok := strings.CutPrefix(p, "btn:")
		n, err := strconv.Atoi(usage)
		if !ok || err != nil {
			m.Warnings = append(m.Warnings, fmt.Sprintf("entrada %q não é um botão HID; ignorada", p))
			continue
		}
		idx := slices.Index(c.Buttons, uint16(n))
		if idx < 0 {
			m.Warnings = append(m.Warnings, fmt.Sprintf("%s não existe no descritor do controle; ignorado", p))
			continue
		}
		fields[field] = fmt.Sprintf("b%d", idx)
	}
	if fields["a"] == "" && fields["b"] == "" && fields["x"] == "" && fields["y"] == "" {
		return m, errors.New("mapeie ao menos os botões de face antes de aplicar na Steam")
	}

	// Fields already mapped to buttons (e.g. digital triggers) win over axes.
	setAxis := func(field, name string, vertical bool) {
		i := slices.Index(c.Axes, name)
		if i < 0 || fields[field] != "" {
			return
		}
		v := fmt.Sprintf("a%d", i)
		if vertical && invertY {
			v += "~"
		}
		fields[field] = v
	}

	// Same stick/trigger heuristic as the GUI tester: DirectInput pads put the
	// right stick on Z/Rz when both exist, otherwise on Rx/Ry.
	rightX, rightY, trigL, trigR := "Rx", "Ry", "Z", "Rz"
	if slices.Contains(c.Axes, "Z") && slices.Contains(c.Axes, "Rz") {
		rightX, rightY, trigL, trigR = "Z", "Rz", "Rx", "Ry"
	}
	setAxis("leftx", "X", false)
	setAxis("lefty", "Y", true)
	setAxis("rightx", rightX, false)
	setAxis("righty", rightY, true)
	setAxis("lefttrigger", trigL, false)
	setAxis("righttrigger", trigR, false)

	if c.Hat {
		for field, v := range map[string]string{"dpup": "h0.1", "dpright": "h0.2", "dpdown": "h0.4", "dpleft": "h0.8"} {
			if fields[field] == "" {
				fields[field] = v
			}
		}
	}

	keys := make([]string, 0, len(fields))
	for k := range fields {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	var b strings.Builder
	b.WriteString(m.GUID)
	b.WriteByte(',')
	b.WriteString(sanitizeName(c.Name))
	b.WriteByte(',')
	for _, k := range keys {
		b.WriteString(k + ":" + fields[k] + ",")
	}
	b.WriteString("platform:Windows,")
	m.Line = b.String()
	return m, nil
}

// sanitizeName drops characters that would break the SDL line or the VDF string.
func sanitizeName(s string) string {
	s = strings.Map(func(r rune) rune {
		switch {
		case r == ',' || r == '"' || r == '\\' || r < 0x20:
			return -1
		}
		return r
	}, s)
	s = strings.TrimSpace(s)
	if s == "" {
		return "GPM Controller"
	}
	return s
}
