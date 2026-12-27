package profiles

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestStoreRoundTripAndModelTemplate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "GPM", "profiles.json")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	model := Profile{Key: "054C:09CC", VID: "054C", PID: "09CC", Platform: "playstation",
		ButtonMap: map[string]string{"btn:2": "south"}, Deadzone: 0.1}
	if err := s.Touch(model); err != nil {
		t.Fatal(err)
	}

	// Reopen from disk.
	s2, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := s2.Get("054C:09CC")
	if !ok || got.ButtonMap["btn:2"] != "south" || got.FirstSeen.IsZero() || got.LastSeen.IsZero() {
		t.Fatalf("round trip lost data: %+v", got)
	}

	// A unit with a serial and no profile of its own starts from the model profile.
	p, found := s2.Resolve("054C:09CC:aa:bb", "054C:09CC")
	if found || p.Key != "054C:09CC:aa:bb" || p.Platform != "playstation" || p.ButtonMap["btn:2"] != "south" {
		t.Fatalf("template resolve: found=%v %+v", found, p)
	}
	// Editing the template copy must not change the model profile.
	p.ButtonMap["btn:2"] = "east"
	if m, _ := s2.Get("054C:09CC"); m.ButtonMap["btn:2"] != "south" {
		t.Fatal("template shares map with stored profile")
	}

	// Put keeps FirstSeen/LastSeen when the UI sends a profile without them.
	ui := got
	ui.Alias = "sofá"
	ui.FirstSeen, ui.LastSeen = time.Time{}, time.Time{}
	if err := s2.Put(ui); err != nil {
		t.Fatal(err)
	}
	after, _ := s2.Get("054C:09CC")
	if !after.FirstSeen.Equal(got.FirstSeen) || !after.LastSeen.Equal(got.LastSeen) || after.Alias != "sofá" {
		t.Fatalf("timestamps not preserved: %+v", after)
	}
}

func TestCorruptFileIsMovedAside(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "profiles.json")
	os.WriteFile(path, []byte("{not json"), 0o644)
	if _, err := Open(path); err == nil {
		t.Fatal("expected error")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("corrupt file should have been moved aside")
	}
}
