package profiles

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func openTwo(t *testing.T) (a, b *Store, path string) {
	t.Helper()
	path = filepath.Join(t.TempDir(), "profiles.json")
	a, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if b, err = Open(path); err != nil {
		t.Fatal(err)
	}
	return a, b, path
}

func reload(t *testing.T, s *Store, want bool) {
	t.Helper()
	if got, err := s.Reload(); err != nil || got != want {
		t.Fatalf("Reload = %v, %v; want %v", got, err, want)
	}
}

// The tray app and the MCP server each have their own Store on the same file.
func TestTwoStoresKeepEachOthersChanges(t *testing.T) {
	app, srv, _ := openTwo(t)
	if err := app.Put(Profile{Key: "A"}); err != nil {
		t.Fatal(err)
	}
	reload(t, app, false) // its own write
	if err := srv.UpdateSettings(func(s *Settings) { s.Overlay = true }); err != nil {
		t.Fatal(err)
	}
	if err := app.Put(Profile{Key: "B"}); err != nil { // app has not reloaded yet
		t.Fatal(err)
	}
	if !app.Settings().Overlay {
		t.Fatal("write dropped the other store's settings")
	}
	reload(t, app, true) // must still learn that the settings changed
	reload(t, app, false)
	reload(t, srv, true)
	if len(srv.List()) != 2 {
		t.Fatalf("profiles: %+v", srv.List())
	}
}

func TestUpdateStartsFromLatestAndFailsClean(t *testing.T) {
	a, b, _ := openTwo(t)
	if err := a.Put(Profile{Key: "A", Alias: "sofá"}); err != nil {
		t.Fatal(err)
	}
	boom := errors.New("boom")
	if _, err := b.Update("A", "A", func(p *Profile) error { p.Alias = "x"; p.ButtonMap["btn:1"] = "south"; return boom }); err != boom {
		t.Fatal(err)
	}
	p, err := b.Update("A", "A", func(p *Profile) error { p.Deadzone = 0.2; return nil })
	if err != nil || p.Alias != "sofá" || p.Deadzone != 0.2 || len(p.ButtonMap) != 0 {
		t.Fatalf("%+v, %v", p, err)
	}
}

func TestWritesNeverReplaceACorruptFile(t *testing.T) {
	a, _, path := openTwo(t)
	os.WriteFile(path, []byte("{broken"), 0o644)
	if err := a.Put(Profile{Key: "A"}); err == nil {
		t.Fatal("expected error")
	}
	if b, _ := os.ReadFile(path); string(b) != "{broken" {
		t.Fatalf("file was replaced: %s", b)
	}
}

func TestConcurrentWritersAndReaders(t *testing.T) {
	a, b, path := openTwo(t)
	const n = 25
	var wg sync.WaitGroup
	for i, s := range []*Store{a, b} {
		wg.Add(2)
		go func() {
			defer wg.Done()
			for j := range n {
				if err := s.Put(Profile{Key: fmt.Sprintf("%d-%d", i, j)}); err != nil {
					t.Error(err)
				}
			}
		}()
		go func() {
			defer wg.Done()
			for range n {
				if _, err := s.Reload(); err != nil {
					t.Error(err)
				}
			}
		}()
	}
	wg.Wait()
	c, err := Open(path)
	if err != nil || len(c.List()) != 2*n {
		t.Fatalf("lost writes: %d of %d, %v", len(c.List()), 2*n, err)
	}
}
