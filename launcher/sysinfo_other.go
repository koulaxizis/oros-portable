//go:build !linux && !windows

package main

// The Mac build (best effort): the processor count and the addresses
// only; the card says what it has.
func gatherSysInfo() sysInfo { return sysInfo{OS: "macOS"} }
