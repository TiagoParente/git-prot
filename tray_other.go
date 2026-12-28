//go:build !linux

package main

func isTrayHostAvailable() bool {
	return true
}
