package main

import (
	"encoding/binary"
	"fmt"
	"image/color"
	"runtime"
	"strings"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"gpm/assets/brand"
	"gpm/internal/share"
)

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	gdi32    = windows.NewLazySystemDLL("gdi32.dll")
	shell32  = windows.NewLazySystemDLL("shell32.dll")
	comdlg32 = windows.NewLazySystemDLL("comdlg32.dll")

	procDefWindowProc        = user32.NewProc("DefWindowProcW")
	procRegisterClassEx      = user32.NewProc("RegisterClassExW")
	procCreateWindowEx       = user32.NewProc("CreateWindowExW")
	procDestroyWindow        = user32.NewProc("DestroyWindow")
	procShowWindow           = user32.NewProc("ShowWindow")
	procFindWindow           = user32.NewProc("FindWindowW")
	procPostMessage          = user32.NewProc("PostMessageW")
	procGetMessage           = user32.NewProc("GetMessageW")
	procPeekMessage          = user32.NewProc("PeekMessageW")
	procTranslateMessage     = user32.NewProc("TranslateMessage")
	procDispatchMessage      = user32.NewProc("DispatchMessageW")
	procPostQuitMessage      = user32.NewProc("PostQuitMessage")
	procRegisterWindowMsg    = user32.NewProc("RegisterWindowMessageW")
	procSetForegroundWindow  = user32.NewProc("SetForegroundWindow")
	procGetCursorPos         = user32.NewProc("GetCursorPos")
	procCreatePopupMenu      = user32.NewProc("CreatePopupMenu")
	procAppendMenu           = user32.NewProc("AppendMenuW")
	procTrackPopupMenu       = user32.NewProc("TrackPopupMenu")
	procDestroyMenu          = user32.NewProc("DestroyMenu")
	procCreateIconFromRes    = user32.NewProc("CreateIconFromResourceEx")
	procGetSystemMetrics     = user32.NewProc("GetSystemMetrics")
	procGetDpiForWindow      = user32.NewProc("GetDpiForWindow")
	procSetThreadDpi         = user32.NewProc("SetThreadDpiAwarenessContext")
	procSystemParametersInfo = user32.NewProc("SystemParametersInfoW")
	procUpdateLayeredWindow  = user32.NewProc("UpdateLayeredWindow")
	procCreateCompatibleDC   = gdi32.NewProc("CreateCompatibleDC")
	procCreateDIBSection     = gdi32.NewProc("CreateDIBSection")
	procSelectObject         = gdi32.NewProc("SelectObject")
	procDeleteDC             = gdi32.NewProc("DeleteDC")
	procDeleteObject         = gdi32.NewProc("DeleteObject")
	procNotifyIcon           = shell32.NewProc("Shell_NotifyIconW")
	procGetOpenFileName      = comdlg32.NewProc("GetOpenFileNameW")
	procGetSaveFileName      = comdlg32.NewProc("GetSaveFileNameW")
	procChooseColor          = comdlg32.NewProc("ChooseColorW")
)

func setThreadDPIAware() { procSetThreadDpi.Call(^uintptr(3)) } // per monitor, v2

type winMsg struct {
	hwnd           uintptr
	message        uint32
	wParam, lParam uintptr
	time           uint32
	x, y           int32
	_              uint32
}

func pumpMessages() {
	var m winMsg
	for {
		if ok, _, _ := procPeekMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0, 1); ok == 0 {
			return
		}
		procDispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
	}
}

var (
	classMu sync.Mutex
	classes = map[string]*uint16{}
)

// registerClass registers a window class once.
func registerClass(name string, proc uintptr) (*uint16, error) {
	classMu.Lock()
	defer classMu.Unlock()
	if classes[name] != nil {
		return classes[name], nil
	}
	n, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return nil, err
	}
	c := struct {
		size, style                          uint32
		proc                                 uintptr
		clsExtra, wndExtra                   int32
		instance, icon, cursor, brush, menu_ uintptr
		name                                 *uint16
		iconSm                               uintptr
	}{proc: proc, name: n}
	c.size = uint32(unsafe.Sizeof(c))
	if ok, _, err := procRegisterClassEx.Call(uintptr(unsafe.Pointer(&c))); ok == 0 {
		return nil, fmt.Errorf("registering %s: %w", name, err)
	}
	classes[name] = n
	return n, nil
}

// ---- tray -------------------------------------------------------------------

const trayClass = "GPMGioTray"

const (
	msgTray   = 0x8001 // from the icon
	msgOpen   = 0x8002 // from a second instance
	wmDestroy = 0x0002
	wmSetting = 0x001A
)

type menuItem struct {
	text    string // empty = separator
	checked bool
	on      func()
}

type notifyIconData struct {
	size             uint32
	hwnd             uintptr
	id, flags, msg   uint32
	icon             uintptr
	tip              [128]uint16
	state, stateMask uint32
	info             [256]uint16
	version          uint32
	infoTitle        [64]uint16
	infoFlags        uint32
	guid             windows.GUID
	balloon          uintptr
}

// tray is the icon next to the clock. Its functions run in the thread of run.
type tray struct {
	open func()
	menu func() []menuItem
	hwnd uintptr
}

func (t *tray) notify(action uintptr) {
	const useMessage, useIcon, useTip = 1, 2, 4
	d := notifyIconData{hwnd: t.hwnd, id: 1, flags: useMessage | useIcon | useTip, msg: msgTray, icon: trayIcon()}
	d.size = uint32(unsafe.Sizeof(d))
	copy(d.tip[:127], windows.StringToUTF16("GPM (Gio) — Gerenciador de Gamepads"))
	procNotifyIcon.Call(action, uintptr(unsafe.Pointer(&d)))
}

var iconCache = map[bool]uintptr{}

// trayIcon follows the theme of the taskbar.
func trayIcon() uintptr {
	light := false
	if k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, registry.QUERY_VALUE); err == nil {
		v, _, _ := k.GetIntegerValue("SystemUsesLightTheme")
		light = v == 1
		k.Close()
	}
	if h := iconCache[light]; h != 0 {
		return h
	}
	ico := brand.TrayDark
	if light {
		ico = brand.TrayLight
	}
	const smCxSmIcon = 49
	want, _, _ := procGetSystemMetrics.Call(smCxSmIcon)
	// An .ico is a list of images: the smallest one that is large enough, or the last.
	var h uintptr
	for i := range int(binary.LittleEndian.Uint16(ico[4:])) {
		e := ico[6+16*i:]
		size, off := binary.LittleEndian.Uint32(e[8:]), binary.LittleEndian.Uint32(e[12:])
		h, _, _ = procCreateIconFromRes.Call(uintptr(unsafe.Pointer(&ico[off])), uintptr(size), 1, 0x30000, want, want, 0)
		if e[0] == 0 || uintptr(e[0]) >= want {
			break
		}
	}
	iconCache[light] = h
	return h
}

func (t *tray) popup() {
	const (
		mfString, mfChecked, mfSeparator = 0, 8, 0x800
		returnCmd, rightButton           = 0x100, 2
	)
	items := t.menu()
	m, _, _ := procCreatePopupMenu.Call()
	defer procDestroyMenu.Call(m)
	for i, it := range items {
		flags := uintptr(mfString)
		if it.text == "" {
			flags = mfSeparator
		}
		if it.checked {
			flags |= mfChecked
		}
		s, _ := windows.UTF16PtrFromString(it.text)
		procAppendMenu.Call(m, flags, uintptr(i+1), uintptr(unsafe.Pointer(s)))
	}
	var p [2]int32
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&p)))
	procSetForegroundWindow.Call(t.hwnd) // or the menu doesn't close by itself
	id, _, _ := procTrackPopupMenu.Call(m, returnCmd|rightButton, uintptr(p[0]), uintptr(p[1]), 0, t.hwnd, 0)
	if id > 0 {
		items[id-1].on()
	}
}

func (t *tray) quit() { procDestroyWindow.Call(t.hwnd) }

// run shows the icon until quit.
func (t *tray) run() error {
	runtime.LockOSThread()
	setThreadDPIAware()
	s, _ := windows.UTF16PtrFromString("TaskbarCreated")
	restarted, _, _ := procRegisterWindowMsg.Call(uintptr(unsafe.Pointer(s)))
	const add, modify, remove = 0, 1, 2
	class, err := registerClass(trayClass, windows.NewCallback(func(h, m, wp, lp uintptr) uintptr {
		const leftUp, rightUp = 0x202, 0x205
		switch {
		case m == msgTray && lp == leftUp, m == msgOpen:
			t.open()
		case m == msgTray && lp == rightUp:
			t.popup()
		case m == restarted: // Explorer lost the icons
			t.notify(add)
		case m == wmSetting:
			t.notify(modify)
		case m == wmDestroy:
			t.notify(remove)
			procPostQuitMessage.Call(0)
			return 0
		}
		r, _, _ := procDefWindowProc.Call(h, m, wp, lp)
		return r
	}))
	if err != nil {
		return err
	}
	t.hwnd, _, err = procCreateWindowEx.Call(0, uintptr(unsafe.Pointer(class)), 0, 0, 0, 0, 0, 0, 0, 0, 0, 0)
	if t.hwnd == 0 {
		return err
	}
	t.notify(add)
	var m winMsg
	for {
		if r, _, _ := procGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0); int32(r) <= 0 {
			return nil
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
	}
}

// firstInstance is false if the app is already running, after asking it to
// open its window.
func firstInstance() bool {
	name, _ := windows.UTF16PtrFromString(`Local\io.github.gpm.gio`)
	if _, err := windows.CreateMutex(nil, false, name); err != windows.ERROR_ALREADY_EXISTS {
		return true // the handle stays open while the process lives
	}
	class, _ := windows.UTF16PtrFromString(trayClass)
	if h, _, _ := procFindWindow.Call(uintptr(unsafe.Pointer(class)), 0); h != 0 {
		procPostMessage.Call(h, msgOpen, 0, 0)
	}
	return false
}

// ---- dialogs of Windows -----------------------------------------------------

// pickFile asks for a profile file, to open or to save. It blocks, and returns
// an empty path if the user gives up.
func pickFile(owner uintptr, save bool, name string) string {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	filter := windows.StringToUTF16(strings.ReplaceAll("Perfil do GPM (*.gpm.json)|*"+share.FileSuffix+"|JSON (*.json)|*.json|", "|", "\x01"))
	for i, c := range filter {
		if c == 1 {
			filter[i] = 0
		}
	}
	buf := make([]uint16, 4096)
	copy(buf, windows.StringToUTF16(name))
	const overwritePrompt, noChangeDir, mustExist, explorer = 2, 8, 0x1000, 0x80000
	o := struct {
		size                uint32
		owner, instance     uintptr
		filter              *uint16
		customFilter        *uint16
		maxCustom, filterIx uint32
		file                *uint16
		maxFile             uint32
		title               *uint16
		maxTitle            uint32
		dir, caption        *uint16
		flags               uint32
		offset, extension   uint16
		defExt              *uint16
		data, hook          uintptr
		template            *uint16
		reserved            uintptr
		reserved2, flagsEx  uint32
	}{owner: owner, filter: &filter[0], filterIx: 1, file: &buf[0], maxFile: uint32(len(buf)), flags: noChangeDir | explorer}
	o.size = uint32(unsafe.Sizeof(o))
	proc := procGetOpenFileName
	if save {
		proc = procGetSaveFileName
		o.flags |= overwritePrompt
	} else {
		o.flags |= mustExist
	}
	if ok, _, _ := proc.Call(uintptr(unsafe.Pointer(&o))); ok == 0 {
		return ""
	}
	return windows.UTF16ToString(buf)
}

var customColors [16]uint32

func pickColor(owner uintptr, from color.NRGBA) (string, bool) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	const initial, fullOpen = 1, 2
	c := struct {
		size            uint32
		owner, instance uintptr
		rgb             uint32
		custom          *uint32
		flags           uint32
		data, hook      uintptr
		template        *uint16
	}{owner: owner, rgb: uint32(from.R) | uint32(from.G)<<8 | uint32(from.B)<<16, custom: &customColors[0], flags: initial | fullOpen}
	c.size = uint32(unsafe.Sizeof(c))
	if ok, _, _ := procChooseColor.Call(uintptr(unsafe.Pointer(&c))); ok == 0 {
		return "", false
	}
	return fmt.Sprintf("#%02x%02x%02x", byte(c.rgb), byte(c.rgb>>8), byte(c.rgb>>16)), true
}
