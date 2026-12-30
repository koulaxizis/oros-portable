package main

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// windowsBattery asks the first system battery's driver (the battery
// device class, IOCTL_BATTERY_QUERY_INFORMATION) for its design and
// full charge capacity and its cycle count. Nothing is written.
func windowsBattery() *sysBattery {
	setupapi := windows.NewLazySystemDLL("setupapi.dll")
	getClassDevs := setupapi.NewProc("SetupDiGetClassDevsW")
	enumIfaces := setupapi.NewProc("SetupDiEnumDeviceInterfaces")
	ifaceDetail := setupapi.NewProc("SetupDiGetDeviceInterfaceDetailW")
	destroy := setupapi.NewProc("SetupDiDestroyDeviceInfoList")
	if getClassDevs.Find() != nil || enumIfaces.Find() != nil || ifaceDetail.Find() != nil || destroy.Find() != nil {
		return nil
	}
	// GUID_DEVCLASS_BATTERY {72631E54-78A4-11D0-BCF7-00AA00B7B32A}
	guid := windows.GUID{Data1: 0x72631E54, Data2: 0x78A4, Data3: 0x11D0, Data4: [8]byte{0xBC, 0xF7, 0x00, 0xAA, 0x00, 0xB7, 0xB3, 0x2A}}
	const digcfPresent, digcfDeviceInterface = 0x2, 0x10
	h, _, _ := getClassDevs.Call(uintptr(unsafe.Pointer(&guid)), 0, 0, digcfPresent|digcfDeviceInterface)
	if h == 0 || h == uintptr(windows.InvalidHandle) {
		return nil
	}
	defer destroy.Call(h)
	type ifaceData struct {
		Size     uint32
		Class    windows.GUID
		Flags    uint32
		Reserved uintptr
	}
	for i := 0; i < 4; i++ {
		d := ifaceData{}
		d.Size = uint32(unsafe.Sizeof(d))
		if r, _, _ := enumIfaces.Call(h, 0, uintptr(unsafe.Pointer(&guid)), uintptr(i), uintptr(unsafe.Pointer(&d))); r == 0 {
			return nil
		}
		var need uint32
		ifaceDetail.Call(h, uintptr(unsafe.Pointer(&d)), 0, 0, uintptr(unsafe.Pointer(&need)), 0)
		if need < 8 || need > 4096 {
			continue
		}
		buf := make([]uint16, (need+1)/2+1)
		// cbSize of SP_DEVICE_INTERFACE_DETAIL_DATA_W: 8 on 64-bit, 6 on 32-bit.
		cb := uint32(6)
		if unsafe.Sizeof(uintptr(0)) == 8 {
			cb = 8
		}
		*(*uint32)(unsafe.Pointer(&buf[0])) = cb
		if r, _, _ := ifaceDetail.Call(h, uintptr(unsafe.Pointer(&d)), uintptr(unsafe.Pointer(&buf[0])), uintptr(need), 0, 0); r == 0 {
			continue
		}
		path := windows.UTF16ToString(buf[2:])
		if b := queryBattery(path); b != nil {
			return b
		}
	}
	return nil
}

func queryBattery(path string) *sysBattery {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil
	}
	f, err := windows.CreateFile(p, windows.GENERIC_READ, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(f)
	const ioctlQueryTag, ioctlQueryInfo = 0x294040, 0x294044
	var wait, tag, n uint32
	if windows.DeviceIoControl(f, ioctlQueryTag, (*byte)(unsafe.Pointer(&wait)), 4, (*byte)(unsafe.Pointer(&tag)), 4, &n, nil) != nil || tag == 0 {
		return nil
	}
	q := batQueryInfo{Tag: tag}
	var bi batInfo
	if windows.DeviceIoControl(f, ioctlQueryInfo, (*byte)(unsafe.Pointer(&q)), uint32(unsafe.Sizeof(q)), (*byte)(unsafe.Pointer(&bi)), uint32(unsafe.Sizeof(bi)), &n, nil) != nil {
		return nil
	}
	const systemBattery = 0x80000000
	if bi.Capabilities&systemBattery == 0 {
		return nil
	}
	return tidyBattery(&sysBattery{HealthPct: batteryHealth(int64(bi.FullChargedCapacity), int64(bi.DesignedCapacity)), Cycles: int(bi.CycleCount)})
}

// BATTERY_QUERY_INFORMATION and BATTERY_INFORMATION (batclass.h).
type batQueryInfo struct {
	Tag    uint32
	Level  int32 // BatteryInformation = 0
	AtRate int32
}
type batInfo struct {
	Capabilities        uint32
	Technology          uint8
	Reserved            [3]uint8
	Chemistry           [4]uint8
	DesignedCapacity    uint32
	FullChargedCapacity uint32
	DefaultAlert1       uint32
	DefaultAlert2       uint32
	CriticalBias        uint32
	CycleCount          uint32
}

// Their sizes are checked when building: 12 and 36 bytes.
var _ = [1]struct{}{}[unsafe.Sizeof(batQueryInfo{})-12]
var _ = [1]struct{}{}[unsafe.Sizeof(batInfo{})-36]
