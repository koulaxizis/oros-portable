//go:build !linux && !windows

package main

import "io/fs"

// The Mac build offers no clean-up (best effort, as for power).
func platformCleanCats() map[string]cleanCat { return map[string]cleanCat{} }
func runningBrowsers() map[string]bool       { return map[string]bool{} }
func devOf(fs.FileInfo) uint64               { return 0 }
func ownedByMe(fs.FileInfo) bool             { return true }
func binQuery() (int64, int64, error)        { return 0, 0, errUnsupported }
func binEmpty() error                        { return errUnsupported }
