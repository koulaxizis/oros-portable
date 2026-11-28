//go:build !linux && !windows

package main

// Other systems (the Mac): no fingerprint or face unlock for orOS's
// screen lock. Touch ID needs an app signed by an Apple Developer
// account, which orOS.app is not (macos.go).
type noBio struct{}

func hostBio() bioOps { return noBio{} }

func (noBio) kind() string                  { return "" }
func (noBio) can() string                   { return "no-hw" }
func (noBio) verify(string) error           { return bioError("no-hw") }
func (noBio) seal([]byte) ([]byte, error)   { return nil, bioError("no-hw") }
func (noBio) unseal([]byte) ([]byte, error) { return nil, bioError("no-hw") }
