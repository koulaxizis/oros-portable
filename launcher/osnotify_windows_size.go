//go:build windows && (amd64 || arm64)

package main

// NOTIFYICONDATAW is 976 bytes on 64-bit Windows; a wrong layout would
// put the text in the wrong place, so the build fails instead.
var _ [976 - notifyIconDataSize]byte
var _ [notifyIconDataSize - 976]byte
