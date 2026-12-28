//go:build windows

// Package hid wraps the parts of hid.dll that GPM needs: device attributes,
// top-level capabilities and generic input-report decoding.
package hid

import (
	"errors"
	"fmt"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	modHID = windows.NewLazySystemDLL("hid.dll")

	procGetAttributes      = modHID.NewProc("HidD_GetAttributes")
	procGetProductString   = modHID.NewProc("HidD_GetProductString")
	procGetManufacturerStr = modHID.NewProc("HidD_GetManufacturerString")
	procGetSerialString    = modHID.NewProc("HidD_GetSerialNumberString")
	procGetPreparsedData   = modHID.NewProc("HidD_GetPreparsedData")
	procFreePreparsedData  = modHID.NewProc("HidD_FreePreparsedData")
	procGetCaps            = modHID.NewProc("HidP_GetCaps")
	procGetButtonCaps      = modHID.NewProc("HidP_GetButtonCaps")
	procGetValueCaps       = modHID.NewProc("HidP_GetValueCaps")
	procGetUsages          = modHID.NewProc("HidP_GetUsages")
	procGetUsageValue      = modHID.NewProc("HidP_GetUsageValue")
	procMaxUsageListLength = modHID.NewProc("HidP_MaxUsageListLength")
)

const (
	hidpStatusSuccess = 0x00110000
	hidpInput         = 0 // HIDP_REPORT_TYPE HidP_Input
)

// Attributes mirrors HIDD_ATTRIBUTES.
type Attributes struct {
	Size          uint32
	VendorID      uint16
	ProductID     uint16
	VersionNumber uint16
}

// Caps mirrors HIDP_CAPS (64 bytes).
type Caps struct {
	Usage                     uint16
	UsagePage                 uint16
	InputReportByteLength     uint16
	OutputReportByteLength    uint16
	FeatureReportByteLength   uint16
	Reserved                  [17]uint16
	NumberLinkCollectionNodes uint16
	NumberInputButtonCaps     uint16
	NumberInputValueCaps      uint16
	NumberInputDataIndices    uint16
	NumberOutputButtonCaps    uint16
	NumberOutputValueCaps     uint16
	NumberOutputDataIndices   uint16
	NumberFeatureButtonCaps   uint16
	NumberFeatureValueCaps    uint16
	NumberFeatureDataIndices  uint16
}

// rawCaps mirrors both HIDP_BUTTON_CAPS and HIDP_VALUE_CAPS (72 bytes each).
// Only the fields shared by both layouts at identical offsets are named;
// value-specific fields are read from the padding via helper accessors.
type rawCaps struct {
	UsagePage      uint16   // 0
	ReportID       uint8    // 2
	IsAlias        uint8    // 3
	BitField       uint16   // 4
	LinkCollection uint16   // 6
	LinkUsage      uint16   // 8
	LinkUsagePage  uint16   // 10
	IsRange        uint8    // 12
	IsStringRange  uint8    // 13
	IsDesigRange   uint8    // 14
	IsAbsolute     uint8    // 15
	Middle         [40]byte // 16..55 (value caps: HasNull, BitSize, ReportCount, Units, Logical/Physical Min/Max)
	UsageMin       uint16   // 56 (Range.UsageMin or NotRange.Usage)
	UsageMax       uint16   // 58
	Tail           [12]byte // 60..71
}

func (c *rawCaps) bitSize() uint16   { return *(*uint16)(unsafe.Pointer(&c.Middle[18-16])) }
func (c *rawCaps) logicalMin() int32 { return *(*int32)(unsafe.Pointer(&c.Middle[40-16])) }
func (c *rawCaps) logicalMax() int32 { return *(*int32)(unsafe.Pointer(&c.Middle[44-16])) }

func init() {
	if unsafe.Sizeof(Caps{}) != 64 || unsafe.Sizeof(rawCaps{}) != 72 {
		panic("hid: struct layout mismatch")
	}
}

// Open opens a HID interface path. access may be 0 to query metadata only.
func Open(path string, access uint32, overlapped bool) (windows.Handle, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return windows.InvalidHandle, err
	}
	var flags uint32
	if overlapped {
		flags = windows.FILE_FLAG_OVERLAPPED
	}
	return windows.CreateFile(p, access,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil,
		windows.OPEN_EXISTING, flags, 0)
}

// Info is the metadata GPM reads from a HID interface.
type Info struct {
	VendorID, ProductID, Version  uint16
	Product, Manufacturer, Serial string
	UsagePage, Usage              uint16
	InputReportLen                uint16
}

// Query reads attributes, strings and top-level usage from an open handle.
func Query(h windows.Handle) (Info, error) {
	var info Info
	attr := Attributes{Size: uint32(unsafe.Sizeof(Attributes{}))}
	if r, _, _ := procGetAttributes.Call(uintptr(h), uintptr(unsafe.Pointer(&attr))); r == 0 {
		return info, errors.New("HidD_GetAttributes failed")
	}
	info.VendorID, info.ProductID, info.Version = attr.VendorID, attr.ProductID, attr.VersionNumber
	info.Product = getString(procGetProductString, h)
	info.Manufacturer = getString(procGetManufacturerStr, h)
	info.Serial = getString(procGetSerialString, h)

	pp, err := preparsed(h)
	if err != nil {
		return info, err
	}
	defer freePreparsed(pp)
	caps, err := getCaps(pp)
	if err != nil {
		return info, err
	}
	info.UsagePage, info.Usage, info.InputReportLen = caps.UsagePage, caps.Usage, caps.InputReportByteLength
	return info, nil
}

func getString(proc *windows.LazyProc, h windows.Handle) string {
	buf := make([]uint16, 128)
	if r, _, _ := proc.Call(uintptr(h), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)*2)); r == 0 {
		return ""
	}
	return windows.UTF16ToString(buf)
}

func preparsed(h windows.Handle) (uintptr, error) {
	var pp uintptr
	if r, _, _ := procGetPreparsedData.Call(uintptr(h), uintptr(unsafe.Pointer(&pp))); r == 0 {
		return 0, errors.New("HidD_GetPreparsedData failed")
	}
	return pp, nil
}

func freePreparsed(pp uintptr) { procFreePreparsedData.Call(pp) }

func getCaps(pp uintptr) (Caps, error) {
	var caps Caps
	if r, _, _ := procGetCaps.Call(pp, uintptr(unsafe.Pointer(&caps))); uint32(r) != hidpStatusSuccess {
		return caps, fmt.Errorf("HidP_GetCaps: 0x%08x", uint32(r))
	}
	return caps, nil
}

// OutputLen is the size of the longest output report, with its ID.
func OutputLen(h windows.Handle) (int, error) {
	pp, err := preparsed(h)
	if err != nil {
		return 0, err
	}
	defer freePreparsed(pp)
	caps, err := getCaps(pp)
	return int(caps.OutputReportByteLength), err
}

// SonyOf returns nil if the open controller is not a DualShock 4 or DualSense.
func SonyOf(h windows.Handle, path string) *Sony {
	attr := Attributes{Size: uint32(unsafe.Sizeof(Attributes{}))}
	if r, _, _ := procGetAttributes.Call(uintptr(h), uintptr(unsafe.Pointer(&attr))); r == 0 {
		return nil
	}
	// Service of HID devices over classic Bluetooth.
	bluetooth := strings.Contains(strings.ToLower(path), "{00001124-")
	return NewSony(attr.VendorID, attr.ProductID, bluetooth)
}

// IsGameController reports whether a top-level collection is a joystick,
// gamepad or multi-axis controller (Generic Desktop page).
func IsGameController(usagePage, usage uint16) bool {
	return usagePage == 0x01 && (usage == 0x04 || usage == 0x05 || usage == 0x08)
}
