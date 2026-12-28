//go:build windows

package devices

import (
	"fmt"
	"sync/atomic"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	modCfgMgr = windows.NewLazySystemDLL("cfgmgr32.dll")

	procGetIfListSize   = modCfgMgr.NewProc("CM_Get_Device_Interface_List_SizeW")
	procGetIfList       = modCfgMgr.NewProc("CM_Get_Device_Interface_ListW")
	procGetIfProperty   = modCfgMgr.NewProc("CM_Get_Device_Interface_PropertyW")
	procLocateDevNode   = modCfgMgr.NewProc("CM_Locate_DevNodeW")
	procGetDevNodeProp  = modCfgMgr.NewProc("CM_Get_DevNode_PropertyW")
	procGetParent       = modCfgMgr.NewProc("CM_Get_Parent")
	procRegisterNotify  = modCfgMgr.NewProc("CM_Register_Notification")
	procUnregisterNotif = modCfgMgr.NewProc("CM_Unregister_Notification")
)

const (
	crSuccess     = 0x00
	crBufferSmall = 0x1A

	devpropTypeByte = 3
)

// Interface classes we watch.
var (
	GUIDInterfaceHID  = windows.GUID{Data1: 0x4D1E55B2, Data2: 0xF16F, Data3: 0x11CF, Data4: [8]byte{0x88, 0xCB, 0x00, 0x11, 0x11, 0x00, 0x00, 0x30}}
	GUIDInterfaceXUSB = windows.GUID{Data1: 0xEC87F1E3, Data2: 0xC13B, Data3: 0x4100, Data4: [8]byte{0xB5, 0xF7, 0x8B, 0x84, 0xD5, 0x42, 0x60, 0xCB}}
)

type devPropKey struct {
	FmtID windows.GUID
	PID   uint32
}

var (
	devpkeyInstanceID = devPropKey{windows.GUID{Data1: 0x78c34fc8, Data2: 0x104a, Data3: 0x4aca, Data4: [8]byte{0x9e, 0xa4, 0x52, 0x4d, 0x52, 0x99, 0x6e, 0x57}}, 256}
	devpkeyBattery    = devPropKey{windows.GUID{Data1: 0x104ea319, Data2: 0x6ee2, Data3: 0x4701, Data4: [8]byte{0xbd, 0x47, 0x8d, 0xdb, 0xf4, 0x25, 0xbb, 0xe5}}, 2}
	devpkeyName       = devPropKey{windows.GUID{Data1: 0xb725f130, Data2: 0x47ef, Data3: 0x101a, Data4: [8]byte{0xa5, 0xf1, 0x02, 0x60, 0x8c, 0x9e, 0xba, 0xc0}}, 10}
)

// listInterfaces returns the symbolic links of present interfaces of a class.
func listInterfaces(class *windows.GUID) ([]string, error) {
	for attempt := 0; attempt < 4; attempt++ {
		var size uint32
		if r, _, _ := procGetIfListSize.Call(uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(class)), 0, 0); r != crSuccess {
			return nil, fmt.Errorf("CM_Get_Device_Interface_List_Size: 0x%x", r)
		}
		if size <= 1 {
			return nil, nil
		}
		buf := make([]uint16, size)
		r, _, _ := procGetIfList.Call(uintptr(unsafe.Pointer(class)), 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(size), 0)
		if r == crBufferSmall { // list grew between the two calls
			continue
		}
		if r != crSuccess {
			return nil, fmt.Errorf("CM_Get_Device_Interface_List: 0x%x", r)
		}
		return splitMultiSz(buf), nil
	}
	return nil, fmt.Errorf("CM_Get_Device_Interface_List: list kept changing")
}

func splitMultiSz(buf []uint16) []string {
	var out []string
	start := 0
	for i, c := range buf {
		if c == 0 {
			if i == start {
				break
			}
			out = append(out, windows.UTF16ToString(buf[start:i]))
			start = i + 1
		}
	}
	return out
}

func interfaceInstanceID(symlink string) string {
	p, err := windows.UTF16PtrFromString(symlink)
	if err != nil {
		return ""
	}
	buf := make([]uint16, 512)
	size := uint32(len(buf) * 2)
	var typ uint32
	r, _, _ := procGetIfProperty.Call(uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(&devpkeyInstanceID)),
		uintptr(unsafe.Pointer(&typ)), uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)), 0)
	if r != crSuccess {
		return ""
	}
	return windows.UTF16ToString(buf)
}

func locateDevNode(instanceID string) (uint32, bool) {
	p, err := windows.UTF16PtrFromString(instanceID)
	if err != nil {
		return 0, false
	}
	var dn uint32
	r, _, _ := procLocateDevNode.Call(uintptr(unsafe.Pointer(&dn)), uintptr(unsafe.Pointer(p)), 0)
	return dn, r == crSuccess
}

func devNodeName(dn uint32) string {
	buf := make([]uint16, 256)
	size := uint32(len(buf) * 2)
	var typ uint32
	r, _, _ := procGetDevNodeProp.Call(uintptr(dn), uintptr(unsafe.Pointer(&devpkeyName)),
		uintptr(unsafe.Pointer(&typ)), uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)), 0)
	if r != crSuccess {
		return ""
	}
	return windows.UTF16ToString(buf)
}

// devNodeBattery reads the percentage that Bluetooth LE devices publish.
func devNodeBattery(dn uint32) (int, bool) {
	var v uint8
	size, typ := uint32(1), uint32(0)
	r, _, _ := procGetDevNodeProp.Call(uintptr(dn), uintptr(unsafe.Pointer(&devpkeyBattery)),
		uintptr(unsafe.Pointer(&typ)), uintptr(unsafe.Pointer(&v)), uintptr(unsafe.Pointer(&size)), 0)
	return int(v), r == crSuccess && typ == devpropTypeByte && v <= 100
}

// BatteryPercent returns the battery that Windows knows for a controller. Only
// Bluetooth LE ones have it.
func (d Device) BatteryPercent() (int, bool) {
	if d.Bus != BusBLE {
		return 0, false
	}
	dn, ok := locateDevNode(interfaceInstanceID(d.ID))
	// The property is on the device itself, one or two levels above its HID
	// service. Going further would reach the radio and the other devices.
	for i := 0; ok && i < 4; i++ {
		if v, found := devNodeBattery(dn); found {
			return v, true
		}
		dn, ok = devNodeParent(dn)
	}
	return 0, false
}

func devNodeParent(dn uint32) (uint32, bool) {
	var parent uint32
	r, _, _ := procGetParent.Call(uintptr(unsafe.Pointer(&parent)), uintptr(dn), 0)
	return parent, r == crSuccess
}

// ---- Notifications ----------------------------------------------------------

// cmNotifyFilter mirrors CM_NOTIFY_FILTER (416 bytes on amd64/arm64).
type cmNotifyFilter struct {
	CbSize     uint32
	Flags      uint32
	FilterType uint32 // CM_NOTIFY_FILTER_TYPE_DEVICEINTERFACE = 0
	Reserved   uint32
	ClassGUID  windows.GUID
	_          [400 - 16]byte
}

const (
	cmNotifyActionArrival = 0
	cmNotifyActionRemoval = 1
)

// notifySink receives raw notifications; set by the watcher. Atomic because
// the callback runs on foreign threads.
var notifySink atomic.Pointer[func(action uint32)]

// notifyCallback runs on a Windows thread-pool thread. It must stay tiny and
// must never call CM_Unregister_Notification.
var notifyCallback = syscall.NewCallback(func(hNotify, ctx, action, data, size uintptr) uintptr {
	if s := notifySink.Load(); s != nil && (action == cmNotifyActionArrival || action == cmNotifyActionRemoval) {
		(*s)(uint32(action))
	}
	return 0 // ERROR_SUCCESS
})

func registerInterfaceNotification(class windows.GUID) (uintptr, error) {
	f := cmNotifyFilter{FilterType: 0, ClassGUID: class}
	f.CbSize = uint32(unsafe.Sizeof(f))
	var h uintptr
	r, _, _ := procRegisterNotify.Call(uintptr(unsafe.Pointer(&f)), 0, notifyCallback, uintptr(unsafe.Pointer(&h)))
	if r != crSuccess {
		return 0, fmt.Errorf("CM_Register_Notification: 0x%x", r)
	}
	return h, nil
}

func unregisterNotification(h uintptr) {
	if h != 0 {
		procUnregisterNotif.Call(h)
	}
}

func init() {
	if unsafe.Sizeof(cmNotifyFilter{}) != 416 {
		panic("devices: CM_NOTIFY_FILTER layout mismatch")
	}
}
