//go:build linux

package main

import (
	"github.com/godbus/dbus/v5"
)

func isTrayHostAvailable() bool {
	conn, err := dbus.SessionBus()
	if err != nil || conn == nil {
		return false
	}
	var hasOwner bool
	err = conn.BusObject().Call("org.freedesktop.DBus.NameHasOwner", 0, "org.kde.StatusNotifierWatcher").Store(&hasOwner)
	if err != nil {
		return false
	}
	return hasOwner
}
