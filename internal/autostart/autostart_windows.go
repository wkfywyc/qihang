//go:build windows

package autostart

import (
	"golang.org/x/sys/windows/registry"
)

// Windows uses the per-user Run key. HKCU needs no elevation, which matters
// for a self-use tool that should never prompt for admin rights.
const (
	runKeyPath = `Software\Microsoft\Windows\CurrentVersion\Run`
	valueName  = "qihang"
)

// Enabled reports whether our value exists. A missing key or value is simply
// "off"; no error is surfaced because the drawer only needs a boolean.
func Enabled() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKeyPath, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	v, _, err := k.GetStringValue(valueName)
	return err == nil && v != ""
}

// Set writes or removes the Run value. The executable path is quoted so a
// space in the install directory cannot split the command line.
func Set(enabled bool) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKeyPath, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()

	if !enabled {
		// Idempotent clean-up: a missing value is already the desired state.
		if _, _, err := k.GetStringValue(valueName); err != nil {
			return nil
		}
		return k.DeleteValue(valueName)
	}

	exe, err := Command()
	if err != nil {
		return err
	}
	return k.SetStringValue(valueName, `"`+exe+`"`)
}
