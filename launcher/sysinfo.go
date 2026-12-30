package main

// "sysinfo" (orOS Q3, Soffitta wave 2 tool 10, Chris 2026-12-20): the
// Computer card in orOS Settings › Device. One read of what this
// computer is, for tech support: the system, the model, the processor,
// the memory, the disks, the local addresses and how long it has been
// on. Nothing is sent anywhere: the answer goes to the extension, which
// hands it to orOS on the same page, and the person copies or saves it
// if they want. No serial numbers, no user names, no MAC addresses, no
// public address (no network request at all).
//
// PC-BAT (orOS Soffitta round 2, Chris 2026-12-25): on a laptop also
// the battery's health (full charge against its design capacity, in %)
// and its charge cycles, from the battery itself (Linux sysfs, the
// Windows battery driver). No battery, or one that says neither, sends
// no "battery" at all.

import (
	"bufio"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
)

const (
	sysInfoMaxList = 16
	sysInfoMaxText = 120
)

type sysDisk struct {
	Name    string `json:"name"`
	TotalMB int64  `json:"totalMB"`
	FreeMB  int64  `json:"freeMB"`
}

type sysBattery struct {
	HealthPct int `json:"healthPct,omitempty"`
	Cycles    int `json:"cycles,omitempty"`
}

type sysInfo struct {
	OS      string      `json:"os"`
	Model   string      `json:"model,omitempty"`
	CPU     string      `json:"cpu,omitempty"`
	Cores   int         `json:"cores"`
	RAMMB   int64       `json:"ramMB,omitempty"`
	Disks   []sysDisk   `json:"disks"`
	IPs     []string    `json:"ips"`
	UptimeS int64       `json:"uptimeS,omitempty"`
	Battery *sysBattery `json:"battery,omitempty"`
}

// sysInfoReply gathers and tidies the answer.
func sysInfoReply() sysReply {
	si := gatherSysInfo()
	si.Cores = runtime.NumCPU()
	si.IPs = localIPs()
	return ok(sysReply{"info": tidySysInfo(si)})
}

// tidySysInfo keeps texts short and printable and lists bounded.
func tidySysInfo(si sysInfo) sysInfo {
	si.OS, si.Model, si.CPU = cleanText(si.OS), cleanText(si.Model), cleanText(si.CPU)
	if si.OS == "" {
		si.OS = runtime.GOOS
	}
	disks := si.Disks[:0:0]
	for _, d := range si.Disks {
		d.Name = cleanText(d.Name)
		if d.Name == "" || d.TotalMB <= 0 {
			continue
		}
		if d.FreeMB < 0 || d.FreeMB > d.TotalMB {
			d.FreeMB = 0
		}
		disks = append(disks, d)
		if len(disks) == sysInfoMaxList {
			break
		}
	}
	si.Disks = disks
	if len(si.IPs) > sysInfoMaxList {
		si.IPs = si.IPs[:sysInfoMaxList]
	}
	if si.IPs == nil {
		si.IPs = []string{}
	}
	if si.RAMMB < 0 {
		si.RAMMB = 0
	}
	if si.UptimeS < 0 {
		si.UptimeS = 0
	}
	si.Battery = tidyBattery(si.Battery)
	return si
}

// tidyBattery drops values a battery cannot mean: health above 150 %
// (a wrong design capacity) and cycle counts past 100 000. Nothing left
// means no battery row.
func tidyBattery(b *sysBattery) *sysBattery {
	if b == nil {
		return nil
	}
	c := *b
	if c.HealthPct <= 0 || c.HealthPct > 150 {
		c.HealthPct = 0
	}
	if c.Cycles <= 0 || c.Cycles > 100000 {
		c.Cycles = 0
	}
	if c.HealthPct == 0 && c.Cycles == 0 {
		return nil
	}
	return &c
}

// batteryHealth: full against design capacity, rounded to a whole %.
func batteryHealth(full, design int64) int {
	if full <= 0 || design <= 0 {
		return 0
	}
	return int((full*100 + design/2) / design)
}

// linuxBattery reads the first system battery under root
// (/sys/class/power_supply): energy_full and energy_full_design (µWh),
// else charge_full and charge_full_design (µAh), and cycle_count. A
// battery of a mouse or a headset (scope Device) is not the laptop's.
func linuxBattery(root string) *sysBattery {
	ents, err := os.ReadDir(root)
	if err != nil {
		return nil
	}
	num := func(dir, name string) int64 {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || len(b) > 64 {
			return 0
		}
		n, err := strconv.ParseInt(strings.TrimSpace(string(b)), 10, 64)
		if err != nil || n < 0 {
			return 0
		}
		return n
	}
	word := func(dir, name string) string {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || len(b) > 64 {
			return ""
		}
		return strings.TrimSpace(string(b))
	}
	for _, e := range ents {
		dir := filepath.Join(root, e.Name())
		if word(dir, "type") != "Battery" || word(dir, "scope") == "Device" {
			continue
		}
		h := batteryHealth(num(dir, "energy_full"), num(dir, "energy_full_design"))
		if h == 0 {
			h = batteryHealth(num(dir, "charge_full"), num(dir, "charge_full_design"))
		}
		if b := tidyBattery(&sysBattery{HealthPct: h, Cycles: int(num(dir, "cycle_count"))}); b != nil {
			return b
		}
	}
	return nil
}

// cleanText: one line, no control characters, collapsed spaces, short.
func cleanText(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return ' '
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if len([]rune(s)) > sysInfoMaxText {
		s = string([]rune(s)[:sysInfoMaxText])
	}
	return s
}

// Models a firmware leaves unset.
var noModel = map[string]bool{
	"": true, "to be filled by o.e.m.": true, "system product name": true, "system manufacturer": true,
	"default string": true, "not applicable": true, "none": true, "o.e.m.": true, "oem": true,
}

// joinModel puts maker and product together, skipping placeholders and
// a maker the product already names.
func joinModel(vendor, product string) string {
	vendor, product = cleanText(vendor), cleanText(product)
	if noModel[strings.ToLower(vendor)] {
		vendor = ""
	}
	if noModel[strings.ToLower(product)] {
		product = ""
	}
	if vendor != "" && product != "" && strings.HasPrefix(strings.ToLower(product), strings.ToLower(vendor)) {
		return product
	}
	return strings.TrimSpace(vendor + " " + product)
}

// windowsLabel puts the registry's parts together (any OS, for tests).
func windowsLabel(product, display, build string) string {
	product = cleanText(product)
	if n, err := strconv.Atoi(build); err == nil && n >= 22000 && strings.HasPrefix(product, "Windows 10") {
		product = "Windows 11" + strings.TrimPrefix(product, "Windows 10")
	}
	if product == "" {
		product = "Windows"
	}
	if display = cleanText(display); display != "" {
		product += " " + display
	}
	if build = cleanText(build); build != "" {
		product += " (" + build + ")"
	}
	return product
}

// parseOSRelease reads PRETTY_NAME (else NAME VERSION) of /etc/os-release.
func parseOSRelease(text string) string {
	vals := map[string]string{}
	sc := bufio.NewScanner(strings.NewReader(text))
	for sc.Scan() {
		k, v, ok := strings.Cut(strings.TrimSpace(sc.Text()), "=")
		if !ok {
			continue
		}
		if u, err := strconv.Unquote(v); err == nil {
			v = u
		} else {
			v = strings.Trim(v, `"'`)
		}
		vals[k] = v
	}
	if vals["PRETTY_NAME"] != "" {
		return vals["PRETTY_NAME"]
	}
	return strings.TrimSpace(vals["NAME"] + " " + vals["VERSION"])
}

// parseCPUInfo: the first "model name" (x86), else "Hardware"/"Model" (ARM).
func parseCPUInfo(text string) string {
	var hw string
	sc := bufio.NewScanner(strings.NewReader(text))
	for sc.Scan() {
		k, v, ok := strings.Cut(sc.Text(), ":")
		if !ok {
			continue
		}
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		switch k {
		case "model name":
			if v != "" {
				return v
			}
		case "Hardware", "Model":
			if hw == "" {
				hw = v
			}
		}
	}
	return hw
}

// parseMemTotal: MemTotal of /proc/meminfo in MB.
func parseMemTotal(text string) int64 {
	sc := bufio.NewScanner(strings.NewReader(text))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) >= 2 && f[0] == "MemTotal:" {
			kb, err := strconv.ParseInt(f[1], 10, 64)
			if err == nil {
				return kb / 1024
			}
		}
	}
	return 0
}

// parseUptime: the first number of /proc/uptime.
func parseUptime(text string) int64 {
	f := strings.Fields(text)
	if len(f) == 0 {
		return 0
	}
	v, err := strconv.ParseFloat(f[0], 64)
	if err != nil {
		return 0
	}
	return int64(v)
}

// Disk file systems a person keeps files on. The live system's root is
// an overlay, so overlay counts only at "/".
var diskFS = map[string]bool{
	"ext2": true, "ext3": true, "ext4": true, "btrfs": true, "xfs": true, "f2fs": true, "zfs": true,
	"vfat": true, "exfat": true, "ntfs": true, "ntfs3": true, "fuseblk": true, "hfsplus": true, "apfs": true,
}

// diskMounts picks the mount points of /proc/self/mounts worth showing,
// once per device, in a stable order ("/" first).
func diskMounts(text string) []string {
	seen := map[string]bool{}
	var out []string
	sc := bufio.NewScanner(strings.NewReader(text))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) < 3 {
			continue
		}
		src, mnt, fs := f[0], mountUnescape(f[1]), f[2]
		if !(diskFS[fs] || (fs == "overlay" && mnt == "/")) {
			continue
		}
		if strings.HasPrefix(mnt, "/snap/") || strings.HasPrefix(mnt, "/var/lib/") || strings.HasPrefix(mnt, "/proc") ||
			strings.HasPrefix(mnt, "/sys") || strings.HasPrefix(mnt, "/boot") || strings.HasPrefix(mnt, "/run/live") {
			continue
		}
		key := src
		if fs == "overlay" {
			key = "overlay:" + mnt
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, mnt)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i] == "/" && out[j] != "/" })
	return out
}

// mountUnescape undoes the octal escapes of /proc/mounts (\040 = space).
func mountUnescape(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+3 < len(s) {
			if n, err := strconv.ParseUint(s[i+1:i+4], 8, 8); err == nil {
				b.WriteByte(byte(n))
				i += 3
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// localIPs: this computer's addresses on its networks (IPv4 and global
// IPv6), never loopback, link-local or container bridges.
func localIPs() []string {
	ifs, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var out []string
	for _, ifc := range ifs {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 || virtualIface(ifc.Name) {
			continue
		}
		addrs, err := ifc.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			if s := usableIP(a); s != "" {
				out = append(out, s)
			}
		}
	}
	return out
}

func virtualIface(name string) bool {
	for _, p := range []string{"docker", "veth", "virbr", "br-", "vmnet", "vboxnet", "lxc", "cni", "flannel"} {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}

func usableIP(a net.Addr) string {
	var ip net.IP
	switch v := a.(type) {
	case *net.IPNet:
		ip = v.IP
	case *net.IPAddr:
		ip = v.IP
	}
	if ip == nil || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsUnspecified() || ip.IsMulticast() {
		return ""
	}
	return ip.String()
}
