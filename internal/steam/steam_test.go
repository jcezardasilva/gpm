package steam

import (
	"strings"
	"testing"
)

func TestGUIDMatchesSteamFormat(t *testing.T) {
	// Steam stores the Ipega PG-9023 (1949:0402) as 03000000491900000204000000000000.
	if g := GUID(0x1949, 0x0402); g != "03000000491900000204000000000000" {
		t.Fatalf("GUID = %s", g)
	}
}

func dragonRise() Controller {
	return Controller{
		VID: 0x0079, PID: 0x0006, Name: "Generic, \"USB\" Joystick",
		Buttons: []uint16{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12},
		Axes:    []string{"X", "Y", "Z", "Rz"},
		Hat:     true,
	}
}

func TestBuildMapping(t *testing.T) {
	m, err := BuildMapping(dragonRise(), map[string]string{
		"btn:3": "south", "btn:2": "east", "btn:4": "west", "btn:1": "north",
		"btn:7": "l2", "btn:10": "start", "btn:99": "select",
	}, true)
	if err != nil {
		t.Fatal(err)
	}
	want := "03000000790000000600000000000000,Generic USB Joystick," +
		"a:b2,b:b1,dpdown:h0.4,dpleft:h0.8,dpright:h0.2,dpup:h0.1," +
		"lefttrigger:b6,leftx:a0,lefty:a1~,rightx:a2,righty:a3~,start:b9,x:b3,y:b0,platform:Windows,"
	if m.Line != want {
		t.Fatalf("line\n got %s\nwant %s", m.Line, want)
	}
	if len(m.Warnings) != 1 || !strings.Contains(m.Warnings[0], "btn:99") {
		t.Fatalf("warnings = %v", m.Warnings)
	}
}

func TestBuildMappingNeedsFaceButtons(t *testing.T) {
	if _, err := BuildMapping(dragonRise(), map[string]string{"btn:10": "start"}, false); err == nil {
		t.Fatal("expected error without face buttons")
	}
}

func TestBuildMappingRxRyRightStick(t *testing.T) {
	c := Controller{VID: 1, PID: 2, Buttons: []uint16{1}, Axes: []string{"X", "Y", "Z", "Rx", "Ry"}}
	m, err := BuildMapping(c, map[string]string{"btn:1": "south"}, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"rightx:a3,", "righty:a4,", "lefttrigger:a2,"} {
		if !strings.Contains(m.Line, f) {
			t.Errorf("missing %s in %s", f, m.Line)
		}
	}
}

const sample = "\"InstallConfigStore\"\n{\n\t\"Software\"\n\t{\n\t}\n" +
	"\t\"SDL_GamepadBind\"\t\t\"03000000aaaa,Old,a:b0,platform:Windows,\n03000000bbbb,Other,a:b1,platform:Windows,\"\n" +
	"\t\"streaming\"\n\t{\n\t}\n}\n"

func TestSetBindingReplacesSameGUID(t *testing.T) {
	out, err := SetBinding(sample, "03000000AAAA,New,a:b3,platform:Windows,")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, ",Old,") {
		t.Fatal("old mapping kept")
	}
	if !strings.Contains(out, "03000000bbbb,Other,a:b1,platform:Windows,\n03000000AAAA,New,a:b3,platform:Windows,\"\n\t\"streaming\"") {
		t.Fatalf("unexpected result:\n%s", out)
	}
	if l, ok := GetBinding(out, "03000000aaaa"); !ok || !strings.Contains(l, ",New,") {
		t.Fatalf("GetBinding = %q %v", l, ok)
	}
}

func TestSetBindingAddsKey(t *testing.T) {
	in := "\"InstallConfigStore\"\n{\n\t\"Software\"\n\t{\n\t}\n}\n"
	out, err := SetBinding(in, "03000000cccc,C,a:b0,platform:Windows,")
	if err != nil {
		t.Fatal(err)
	}
	want := "\"InstallConfigStore\"\n{\n\t\"Software\"\n\t{\n\t}\n\t\"SDL_GamepadBind\"\t\t\"03000000cccc,C,a:b0,platform:Windows,\"\n}\n"
	if out != want {
		t.Fatalf("got\n%q", out)
	}
}

func TestSetBindingRejectsUnknownFile(t *testing.T) {
	if _, err := SetBinding("\"Something\"\n{\n}\n", "03000000cccc,C,platform:Windows,"); err == nil {
		t.Fatal("expected error")
	}
}
