package share

import (
	"bytes"
	"encoding/json"
	"image/png"
	"reflect"
	"strings"
	"testing"

	"gpm/internal/profiles"
)

var full = profiles.Profile{Key: "054C:09CC:a4:ae:12:34:56:78", VID: "054C", PID: "09CC", Serial: "A4:AE:12:34:56:78",
	Name: "DualShock 4 (v2)", Alias: "Controle do sofá", Platform: "playstation", Layout: "arcade", Color: "#4f9dff",
	Deadzone: 0.12, InvertY: true, ButtonMap: map[string]string{
		"btn:1": "west", "btn:2": "south", "btn:3": "east", "btn:4": "north", "btn:5": "l1", "btn:6": "r1",
		"btn:7": "l2", "btn:8": "r2", "btn:9": "select", "btn:10": "start", "btn:11": "l3", "btn:12": "r3", "btn:13": "home"}}

func TestRoundTripInEveryForm(t *testing.T) {
	want := From(full)
	file, err := want.File()
	if err != nil {
		t.Fatal(err)
	}
	code, err := want.Code()
	if err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{
		"file": string(file), "file with BOM and CRLF": "\ufeff" + strings.ReplaceAll(string(file), "\n", "\r\n"),
		"code": code, "link": Link(code), "link in a message": "olha meu perfil: " + Link(code) + " valeu!\n",
		"code broken into lines": code[:40] + "\r\n" + code[40:90] + "\n " + code[90:],
	} {
		got, err := Parse(text)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %+v, %v", name, got, err)
		}
	}
	t.Logf("link with %d characters", len(Link(code)))
}

func TestSerialNeverLeaves(t *testing.T) {
	file, _ := From(full).File()
	if s := strings.ToLower(string(file)); strings.Contains(s, "a4:ae") || strings.Contains(s, "serial") || strings.Contains(s, "seen") {
		t.Fatal(s)
	}
}

func TestParseRejects(t *testing.T) {
	code, _ := From(full).Code()
	huge := From(full)
	huge.Name = strings.Repeat("a", maxText*4) // compresses well: a small bomb
	bomb, _ := huge.Code()
	flipped := []byte(code)
	flipped[len(flipped)/2] ^= 1
	for name, text := range map[string]string{
		"empty": "", "text": "oi", "other JSON": `{"a":1}`, "no profile": `{"gpm":1}`,
		"newer version": `{"gpm":2,"profile":{"vid":"054C","pid":"09CC"}}`,
		"bad id":        `{"gpm":1,"profile":{"vid":"../x","pid":"09CC"}}`,
		"truncated":     code[:len(code)-9], "altered": string(flipped), "bomb": bomb,
	} {
		if p, err := Parse(text); err == nil {
			t.Errorf("%s accepted: %+v", name, p)
		}
	}
}

func TestNamesAreCleaned(t *testing.T) {
	b, _ := json.Marshal(envelope{1, &Profile{VID: "054c", PID: "09cc", Alias: "a\u202eb\n" + strings.Repeat("ç", 100)}})
	p, err := Parse(string(b))
	if err != nil || !strings.HasPrefix(p.Alias, "abç") || len([]rune(p.Alias)) != maxAlias || p.Name != "054C:09CC" {
		t.Fatalf("%+v, %v", p, err)
	}
	if n := (Profile{Alias: `..\a/b:c`}).FileName(); strings.ContainsAny(n, `\/:`) {
		t.Fatal(n)
	}
}

func TestApplyKeepsIdentityAndAlias(t *testing.T) {
	p := profiles.Profile{Key: "k", VID: "1111", PID: "2222", Serial: "s", Name: "Meu", Alias: "Meu apelido"}
	From(full).ApplyTo(&p)
	if p.Key != "k" || p.VID != "1111" || p.Serial != "s" || p.Name != "Meu" || p.Alias != "Meu apelido" ||
		p.Platform != "playstation" || p.Deadzone != 0.12 || len(p.ButtonMap) != 13 {
		t.Fatalf("%+v", p)
	}
}

func TestQR(t *testing.T) {
	code, _ := From(full).Code()
	b, err := QR(Link(code))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := png.Decode(bytes.NewReader(b)); err != nil {
		t.Fatal(err)
	}
	if _, err := QR(strings.Repeat("x", 5000)); err == nil {
		t.Fatal("expected error")
	}
}
