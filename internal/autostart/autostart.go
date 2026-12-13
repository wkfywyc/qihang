// Package autostart manages the OS login item for the workbench.
//
// The switch is user-owned and stored in config.json; this package only talks
// to the OS. Both backends are deliberately idempotent: enabling twice and
// disabling something that is already gone both return nil. Nothing here runs
// at startup — Wails starts the app, the OS merely asks for it at login.
package autostart

import (
	"fmt"
	"os"
)

// FollowValue is the sentinel used by the settings dropdown for "follow the
// main window". It is not a material key, so NormalizeMaterial never sees it.
const FollowValue = "__follow__"

// Command returns the executable path in the shape an OS login item expects.
// Quoting is done by the platform backends (registry value vs Desktop Entry).
func Command() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("resolve executable: %w", err)
	}
	return exe, nil
}
