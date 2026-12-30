package main

import (
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// gatherSysInfo reads the Windows version, the firmware's model and the
// processor's name from the registry, the memory, the drives and the
// time since start from the Windows API.
func gatherSysInfo() sysInfo {
	var si sysInfo
	si.OS = windowsName()
	si.Model = joinModel(regString(`HARDWARE\DESCRIPTION\System\BIOS`, "SystemManufacturer"),
		regString(`HARDWARE\DESCRIPTION\System\BIOS`, "SystemProductName"))
	si.CPU = regString(`HARDWARE\DESCRIPTION\System\CentralProcessor\0`, "ProcessorNameString")
	si.RAMMB = totalRAMMB()
	if ms, _, _ := procTick64.Call(); ms > 0 {
		si.UptimeS = int64(ms / 1000)
	}
	si.Disks = windowsDrives()
	si.Battery = windowsBattery()
	return si
}

func regString(path, name string) string {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, path, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close()
	v, _, err := k.GetStringValue(name)
	if err != nil {
		return ""
	}
	return v
}

// windowsName: "Windows 11 Pro 24H2 (26100)". Windows 11 still says
// "Windows 10" in ProductName; the build number tells them apart.
func windowsName() string {
	const cv = `SOFTWARE\Microsoft\Windows NT\CurrentVersion`
	return windowsLabel(regString(cv, "ProductName"), regString(cv, "DisplayVersion"), regString(cv, "CurrentBuild"))
}

func totalRAMMB() int64 {
	type memStatusEx struct {
		Length, MemoryLoad                                 uint32
		TotalPhys, AvailPhys, TotalPageFile, AvailPageFile uint64
		TotalVirtual, AvailVirtual, AvailExtendedVirtual   uint64
	}
	m := memStatusEx{}
	m.Length = uint32(unsafe.Sizeof(m))
	proc := windows.NewLazySystemDLL("kernel32.dll").NewProc("GlobalMemoryStatusEx")
	if r, _, _ := proc.Call(uintptr(unsafe.Pointer(&m))); r == 0 {
		return 0
	}
	return int64(m.TotalPhys >> 20)
}

// windowsDrives: fixed and removable drives with a size (C:\, D:\ …).
func windowsDrives() []sysDisk {
	mask, err := windows.GetLogicalDrives()
	if err != nil {
		return nil
	}
	var out []sysDisk
	for i := 0; i < 26; i++ {
		if mask&(1<<uint(i)) == 0 {
			continue
		}
		root := string(rune('A'+i)) + `:\`
		p, err := windows.UTF16PtrFromString(root)
		if err != nil {
			continue
		}
		if t := windows.GetDriveType(p); t != windows.DRIVE_FIXED && t != windows.DRIVE_REMOVABLE {
			continue
		}
		var free, total, totalFree uint64
		if windows.GetDiskFreeSpaceEx(p, &free, &total, &totalFree) != nil || total == 0 {
			continue
		}
		out = append(out, sysDisk{Name: root, TotalMB: int64(total >> 20), FreeMB: int64(free >> 20)})
	}
	return out
}
