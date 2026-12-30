package main

import (
	"os"
	"strings"

	"golang.org/x/sys/unix"
)

// gatherSysInfo reads /etc/os-release, the firmware's model, /proc and
// the disks' sizes (statfs). A part that cannot be read stays empty.
func gatherSysInfo() sysInfo {
	var si sysInfo
	si.OS = parseOSRelease(readSmall("/etc/os-release"))
	if si.OS == "" {
		si.OS = parseOSRelease(readSmall("/usr/lib/os-release"))
	}
	si.Model = joinModel(readSmall("/sys/class/dmi/id/sys_vendor"), readSmall("/sys/class/dmi/id/product_name"))
	if si.Model == "" {
		si.Model = strings.TrimRight(readSmall("/proc/device-tree/model"), "\x00")
	}
	si.CPU = parseCPUInfo(readSmall("/proc/cpuinfo"))
	si.RAMMB = parseMemTotal(readSmall("/proc/meminfo"))
	si.UptimeS = parseUptime(readSmall("/proc/uptime"))
	si.Battery = linuxBattery("/sys/class/power_supply")
	for _, m := range diskMounts(readSmall("/proc/self/mounts")) {
		var st unix.Statfs_t
		if unix.Statfs(m, &st) != nil || st.Blocks == 0 {
			continue
		}
		bs := int64(st.Bsize)
		si.Disks = append(si.Disks, sysDisk{Name: m, TotalMB: int64(st.Blocks) * bs >> 20, FreeMB: int64(st.Bavail) * bs >> 20})
	}
	return si
}

// readSmall reads a small system file (at most 1 MB), or "".
func readSmall(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	b := make([]byte, 1<<20)
	n, _ := f.Read(b)
	for n < len(b) {
		m, err := f.Read(b[n:])
		n += m
		if err != nil || m == 0 {
			break
		}
	}
	return strings.TrimSpace(string(b[:n]))
}
