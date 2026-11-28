//go:build !windows && !darwin

package main

func platformLang() (string, bool) { return "", false }
