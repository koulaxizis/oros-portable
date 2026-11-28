//go:build !windows && !linux

package main

// Other systems (Mac, best effort): no computer notifications from the
// launcher; orOS keeps the browser's own notification.
func newSysNotifier() osNotifier { return nil }
