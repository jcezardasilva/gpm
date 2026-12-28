// Package msix covers what changes when GPM runs from its Microsoft Store
// package: where the data is, starting with Windows and how it was opened.
package msix

import (
	"os"
	"path/filepath"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

var procFamilyName = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetCurrentPackageFamilyName")

// FamilyName identifies the package this process belongs to. It is empty in
// the portable version.
var FamilyName = sync.OnceValue(func() string {
	buf := make([]uint16, 256) // the limit is 64 characters
	n := uint32(len(buf))
	r, _, _ := procFamilyName.Call(uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(&buf[0])))
	if r != 0 { // APPMODEL_ERROR_NO_PACKAGE
		return ""
	}
	return windows.UTF16ToString(buf)
})

// Packaged tells if this is the Microsoft Store version.
func Packaged() bool { return FamilyName() != "" }

// PortableDir is the data folder of the portable version: %APPDATA%\GPM.
func PortableDir() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "GPM"), nil
}

// DataDir is the data folder of this version. Windows redirects what a package
// creates in %APPDATA% to a place other programs, such as Explorer, don't see.
// The package's own folder has the same path for everyone.
func DataDir() (string, error) {
	if !Packaged() {
		return PortableDir()
	}
	local, err := os.UserCacheDir() // %LOCALAPPDATA%
	if err != nil {
		return "", err
	}
	return filepath.Join(local, "Packages", FamilyName(), "LocalState"), nil
}
