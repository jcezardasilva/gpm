package devices

import "testing"

func TestVidPidFromPath(t *testing.T) {
	cases := []struct{ path, vid, pid string }{
		{`\\?\hid#vid_054c&pid_09cc&mi_03#8&1a2b&0&0000#{4d1e55b2-f16f-11cf-88cb-001111000030}`, "054C", "09CC"},
		{`\\?\hid#{00001124-0000-1000-8000-00805f9b34fb}_vid&0002057e_pid&2009#9&2&0&0000#{4d1e55b2-f16f-11cf-88cb-001111000030}`, "057E", "2009"},
		{`\\?\usb#vid_045e&pid_0b12#3033363030#{ec87f1e3-c13b-4100-b5f7-8b84d54260cb}`, "045E", "0B12"},
	}
	for _, c := range cases {
		vid, pid, ok := vidPidFromPath(c.path)
		if !ok || vid != c.vid || pid != c.pid {
			t.Errorf("%s: got %s:%s ok=%v, want %s:%s", c.path, vid, pid, ok, c.vid, c.pid)
		}
	}
}

func TestBusFromPath(t *testing.T) {
	cases := map[string]Bus{
		`\\?\hid#vid_054c&pid_09cc#x`:                                              BusUSB,
		`\\?\HID#{00001124-0000-1000-8000-00805F9B34FB}_VID&0002054C_PID&09CC#x`:   BusBluetooth,
		`\\?\hid#{00001812-0000-1000-8000-00805f9b34fb}_dev_vid&02045e_pid&0b13#x`: BusBLE,
	}
	for path, want := range cases {
		if got := busFromPath(path); got != want {
			t.Errorf("%s: got %s, want %s", path, got, want)
		}
	}
}

func TestIdentify(t *testing.T) {
	if p, m := Identify("054C", "0CE6", APIHID); p != PlatformPlayStation || m != "DualSense" {
		t.Errorf("DualSense: %s %q", p, m)
	}
	if p, _ := Identify("057E", "FFFF", APIHID); p != PlatformSwitch {
		t.Errorf("unknown Nintendo PID should fall back to vendor: %s", p)
	}
	if p, _ := Identify("1234", "5678", APIXInput); p != PlatformXbox {
		t.Errorf("unknown XInput clone should be Xbox: %s", p)
	}
	if p, _ := Identify("1234", "5678", APIHID); p != PlatformGeneric {
		t.Errorf("unknown HID should be generic: %s", p)
	}
}

func TestProfileKey(t *testing.T) {
	d := Device{VID: "054C", PID: "09CC", Serial: "A4:AE:12:34:56:78"}
	if got := d.ProfileKey(); got != "054C:09CC:a4:ae:12:34:56:78" {
		t.Errorf("got %s", got)
	}
	d.Serial = ""
	if got := d.ProfileKey(); got != "054C:09CC" {
		t.Errorf("got %s", got)
	}
}
