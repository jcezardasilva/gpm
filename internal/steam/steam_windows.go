//go:build windows

package steam

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// FindDir returns the Steam installation folder.
func FindDir() (string, error) {
	var candidates []string
	if k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Valve\Steam`, registry.QUERY_VALUE); err == nil {
		if v, _, err := k.GetStringValue("SteamPath"); err == nil {
			candidates = append(candidates, filepath.FromSlash(v))
		}
		k.Close()
	}
	if k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\WOW6432Node\Valve\Steam`, registry.QUERY_VALUE); err == nil {
		if v, _, err := k.GetStringValue("InstallPath"); err == nil {
			candidates = append(candidates, v)
		}
		k.Close()
	}
	if pf := os.Getenv("ProgramFiles(x86)"); pf != "" {
		candidates = append(candidates, filepath.Join(pf, "Steam"))
	}
	for _, dir := range candidates {
		if _, err := os.Stat(ConfigPath(dir)); err == nil {
			return dir, nil
		}
	}
	return "", errors.New("instalação da Steam não encontrada")
}

// ConfigPath is the file holding Steam's generic controller mappings.
func ConfigPath(dir string) string { return filepath.Join(dir, "config", "config.vdf") }

// RunningPID returns the PID of steam.exe, or 0 when Steam is closed.
func RunningPID() uint32 {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return 0
	}
	defer windows.CloseHandle(snap)
	pe := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err = windows.Process32First(snap, &pe); err == nil; err = windows.Process32Next(snap, &pe) {
		if strings.EqualFold(windows.UTF16ToString(pe.ExeFile[:]), "steam.exe") {
			return pe.ProcessID
		}
	}
	return 0
}

// WaitExit blocks until process pid ends or stop is closed. It returns true
// when the process ended.
func WaitExit(pid uint32, stop <-chan struct{}) bool {
	h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, pid)
	if err != nil {
		return true // already gone (or not ours to watch): treat as exited
	}
	defer windows.CloseHandle(h)
	for {
		ev, _ := windows.WaitForSingleObject(h, 500)
		if ev == windows.WAIT_OBJECT_0 {
			return true
		}
		select {
		case <-stop:
			return false
		default:
		}
	}
}

// WriteBindings stores the mapping lines in config.vdf. Before the first
// change ever it saves config.vdf.gpm-original; every write refreshes
// config.vdf.gpm-bak. The file is replaced atomically.
func WriteBindings(dir string, lines []string) error {
	path := ConfigPath(dir)
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	content := string(raw)
	for _, l := range lines {
		if content, err = SetBinding(content, l); err != nil {
			return err
		}
	}
	if content == string(raw) {
		return nil
	}

	if _, err := os.Stat(path + ".gpm-original"); errors.Is(err, os.ErrNotExist) {
		if err := os.WriteFile(path+".gpm-original", raw, 0o644); err != nil {
			return fmt.Errorf("backup: %w", err)
		}
	}
	if err := os.WriteFile(path+".gpm-bak", raw, 0o644); err != nil {
		return fmt.Errorf("backup: %w", err)
	}
	tmp := fmt.Sprintf("%s.gpm-%d.tmp", path, time.Now().UnixNano())
	if err := os.WriteFile(tmp, []byte(content), 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// ReadBinding returns the mapping Steam currently stores for guid.
func ReadBinding(dir, guid string) (string, bool) {
	raw, err := os.ReadFile(ConfigPath(dir))
	if err != nil {
		return "", false
	}
	return GetBinding(string(raw), guid)
}
