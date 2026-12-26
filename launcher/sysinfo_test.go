package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSysInfoParsesWhatLinuxSays(t *testing.T) {
	if got := parseOSRelease("NAME=\"Ubuntu\"\nVERSION=\"24.04 LTS\"\nPRETTY_NAME=\"Ubuntu 24.04.1 LTS\"\n"); got != "Ubuntu 24.04.1 LTS" {
		t.Fatalf("os-release: %q", got)
	}
	if got := parseOSRelease("NAME=orOS\nVERSION='1.0'\n"); got != "orOS 1.0" {
		t.Fatalf("os-release without PRETTY_NAME: %q", got)
	}
	cpu := "processor\t: 0\nvendor_id\t: GenuineIntel\nmodel name\t: Intel(R) Core(TM) i5-8250U CPU @ 1.60GHz\nprocessor\t: 1\nmodel name\t: Intel(R) Core(TM) i5-8250U CPU @ 1.60GHz\n"
	if got := parseCPUInfo(cpu); got != "Intel(R) Core(TM) i5-8250U CPU @ 1.60GHz" {
		t.Fatalf("cpuinfo: %q", got)
	}
	if got := parseCPUInfo("processor : 0\nHardware : BCM2835\nModel : Raspberry Pi 4 Model B Rev 1.4\n"); got != "BCM2835" {
		t.Fatalf("ARM cpuinfo: %q", got)
	}
	if got := parseMemTotal("MemTotal:       16303580 kB\nMemFree: 1 kB\n"); got != 15921 {
		t.Fatalf("meminfo: %d", got)
	}
	if got := parseUptime("35791.23 140000.00\n"); got != 35791 {
		t.Fatalf("uptime: %d", got)
	}
	if parseUptime("") != 0 || parseUptime("x") != 0 {
		t.Fatal("bad uptime must read as 0")
	}
}

func TestSysInfoShowsDisksOncePerDeviceAndNoSystemMounts(t *testing.T) {
	mounts := strings.Join([]string{
		"/dev/nvme0n1p2 /home ext4 rw 0 0",
		"/dev/nvme0n1p2 / ext4 rw 0 0",
		"proc /proc proc rw 0 0",
		"tmpfs /run tmpfs rw 0 0",
		"/dev/nvme0n1p1 /boot/efi vfat rw 0 0",
		"/dev/loop3 /snap/core/1 squashfs ro 0 0",
		"/dev/sdb1 /media/me/MY\\040STICK exfat rw 0 0",
		"/dev/sr0 /run/live/medium iso9660 ro 0 0",
		"overlay /var/lib/docker/overlay2/x/merged overlay rw 0 0",
		"/dev/sdc1 /mnt/win fuseblk rw 0 0",
	}, "\n")
	got := strings.Join(diskMounts(mounts), "|")
	if got != "/home|/media/me/MY STICK|/mnt/win" {
		// "/" shares /home's device: the first one listed wins.
		t.Fatalf("mounts: %q", got)
	}
	live := "overlay / overlay rw 0 0\n/dev/sda3 /run/live/persistence/sda3 ext4 rw 0 0\n/dev/sda4 /media/user/Data ext4 rw 0 0\n"
	if got := strings.Join(diskMounts(live), "|"); got != "/|/media/user/Data" {
		t.Fatalf("live system: %q", got)
	}
}

func TestSysInfoModelSkipsPlaceholders(t *testing.T) {
	for _, c := range [][3]string{
		{"LENOVO", "20KN001QGE", "LENOVO 20KN001QGE"},
		{"Dell Inc.", "Dell Inc. XPS 13 9370", "Dell Inc. XPS 13 9370"},
		{"To Be Filled By O.E.M.", "To Be Filled By O.E.M.", ""},
		{"System manufacturer", "System Product Name", ""},
		{"ASUS", "Default string", "ASUS"},
	} {
		if got := joinModel(c[0], c[1]); got != c[2] {
			t.Fatalf("joinModel(%q, %q) = %q, want %q", c[0], c[1], got, c[2])
		}
	}
	if got := windowsLabel("Windows 10 Pro", "24H2", "26100"); got != "Windows 11 Pro 24H2 (26100)" {
		t.Fatalf("Windows 11: %q", got)
	}
	if got := windowsLabel("Windows 10 Home", "22H2", "19045"); got != "Windows 10 Home 22H2 (19045)" {
		t.Fatalf("Windows 10: %q", got)
	}
}

func TestSysInfoAnswerIsShortAndBounded(t *testing.T) {
	si := sysInfo{OS: "A\x00B\n  C", CPU: strings.Repeat("x", 500), RAMMB: -5}
	for i := 0; i < 40; i++ {
		si.Disks = append(si.Disks, sysDisk{Name: "/d", TotalMB: 10, FreeMB: 20})
		si.IPs = append(si.IPs, "10.0.0.1")
	}
	si.Disks = append([]sysDisk{{Name: "", TotalMB: 5}, {Name: "/z", TotalMB: 0}}, si.Disks...)
	got := tidySysInfo(si)
	if got.OS != "A B C" || len([]rune(got.CPU)) != sysInfoMaxText || got.RAMMB != 0 {
		t.Fatalf("texts: %+v", got)
	}
	if len(got.Disks) != sysInfoMaxList || len(got.IPs) != sysInfoMaxList || got.Disks[0].FreeMB != 0 {
		t.Fatalf("lists: %d disks, %d ips, free %d", len(got.Disks), len(got.IPs), got.Disks[0].FreeMB)
	}
	r := sysInfoReply()
	if r["ok"] != true {
		t.Fatalf("reply: %v", r)
	}
	b, err := json.Marshal(r)
	if err != nil || !strings.Contains(string(b), `"cores":`) || !strings.Contains(string(b), `"ips":[`) {
		t.Fatalf("json: %s %v", b, err)
	}
	for _, bad := range []string{"127.0.0.1", "fe80:", "::1\""} {
		if strings.Contains(string(b), bad) {
			t.Fatalf("answer holds %s: %s", bad, b)
		}
	}
}

// PC-BAT (orOS Soffitta round 2): the laptop's battery, never a mouse's.
func TestSysInfoBatteryHealthAndCycles(t *testing.T) {
	root := t.TempDir()
	put := func(dev string, kv map[string]string) {
		d := filepath.Join(root, dev)
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		for k, v := range kv {
			if err := os.WriteFile(filepath.Join(d, k), []byte(v+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	put("AC", map[string]string{"type": "Mains"})
	put("hidpp_battery_0", map[string]string{"type": "Battery", "scope": "Device", "energy_full": "10", "energy_full_design": "10", "cycle_count": "7"})
	if b := linuxBattery(root); b != nil {
		t.Fatalf("a mouse battery is not the laptop's: %+v", b)
	}
	put("BAT0", map[string]string{"type": "Battery", "energy_full": "43210000", "energy_full_design": "50000000", "cycle_count": "312"})
	if b := linuxBattery(root); b == nil || *b != (sysBattery{HealthPct: 86, Cycles: 312}) {
		t.Fatalf("energy: %+v", b)
	}
	root2 := t.TempDir()
	root = root2
	put("BAT1", map[string]string{"type": "Battery", "charge_full": "4500000", "charge_full_design": "5000000", "cycle_count": "0"})
	if b := linuxBattery(root2); b == nil || *b != (sysBattery{HealthPct: 90}) {
		t.Fatalf("charge, unknown cycles: %+v", b)
	}
	if linuxBattery(filepath.Join(root2, "missing")) != nil {
		t.Fatal("no power_supply folder")
	}
	if tidyBattery(&sysBattery{HealthPct: 400, Cycles: -1}) != nil || tidyBattery(nil) != nil {
		t.Fatal("junk gives no battery")
	}
	if got := tidyBattery(&sysBattery{HealthPct: 400, Cycles: 12}); *got != (sysBattery{Cycles: 12}) {
		t.Fatalf("keep the good half: %+v", got)
	}
	if batteryHealth(0, 50) != 0 || batteryHealth(50, 0) != 0 || batteryHealth(1, 3) != 33 {
		t.Fatal("batteryHealth")
	}
	si := tidySysInfo(sysInfo{OS: "x", Battery: &sysBattery{}})
	b, _ := json.Marshal(si)
	if strings.Contains(string(b), "battery") {
		t.Fatalf("no battery key without values: %s", b)
	}
	si = tidySysInfo(sysInfo{OS: "x", Battery: &sysBattery{HealthPct: 91, Cycles: 3}})
	b, _ = json.Marshal(si)
	if !strings.Contains(string(b), `"battery":{"healthPct":91,"cycles":3}`) {
		t.Fatalf("battery json: %s", b)
	}
}
