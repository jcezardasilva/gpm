//go:build windows

package msix

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPortable(t *testing.T) {
	if Packaged() {
		t.Skip("running in a package")
	}
	got, err := DataDir()
	if err != nil {
		t.Fatal(err)
	}
	if want, _ := PortableDir(); got != want {
		t.Errorf("DataDir = %q, want %q", got, want)
	}
}

// TestPackage needs the identity of a package. Copy bin\msix-dev elsewhere, add
// the output of "go test -c ./internal/msix", put it as the Executable of
// everything in AppxManifest.xml, with other Name and Alias, register it with
// Add-AppxPackage -Register and run the alias with -test.v.
func TestPackage(t *testing.T) {
	if !Packaged() {
		t.Skip("not running in a package")
	}
	dir, err := DataDir()
	if err != nil || !strings.HasSuffix(dir, filepath.Join("Packages", FamilyName(), "LocalState")) {
		t.Errorf("DataDir = %q, %v", dir, err)
	}
	if yes, err := StartedWithWindows(); yes || err != nil {
		t.Errorf("StartedWithWindows = %v, %v", yes, err)
	}
	start := time.Now()
	before, err := Autostart()
	t.Log("Autostart took", time.Since(start))
	if err != nil {
		t.Fatal(err)
	}
	defer SetAutostart(before)
	for _, want := range []bool{true, false} {
		if err := SetAutostart(want); err != nil {
			t.Fatalf("SetAutostart(%v): %v", want, err)
		}
		if got, err := Autostart(); got != want || err != nil {
			t.Errorf("after SetAutostart(%v): %v, %v", want, got, err)
		}
	}
}
