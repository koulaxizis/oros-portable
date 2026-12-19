//go:build !linux && !windows

package main

// awakeHold: the Mac build has no hold (best effort, as for power).
func awakeHold(mode string) (func(), error) { return nil, errUnsupported }
