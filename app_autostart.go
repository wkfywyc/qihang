package main

// -------------------------------------------------------------- auto start
//
// The OS login item lives in its own package; this file is just the binding
// plus the config write. A failure from the OS is returned to the frontend
// (the call wrapper shows it in the status bar) and never persisted, so
// config.json cannot drift away from reality.

import (
	"fmt"

	"qihang/internal/autostart"
	"qihang/internal/i18n"
)

// GetAutoStart reports the actual OS state, not the stored preference. If the
// user deleted the Run value / .desktop by hand, the drawer shows the truth.
func (a *App) GetAutoStart() bool { return autostart.Enabled() }

func (a *App) SetAutoStart(enabled bool) error {
	if err := autostart.Set(enabled); err != nil {
		return fmt.Errorf("%s: %w", i18n.T(a.lang, "err.autoStart"), err)
	}
	a.mu.Lock()
	changed := a.cfg.AutoStart != enabled
	a.cfg.AutoStart = enabled
	a.mu.Unlock()
	if changed {
		if err := a.saveCfg(); err != nil {
			return err
		}
	}
	if enabled {
		a.emitStatus(i18n.T(a.lang, "status.autoStartOn"))
	} else {
		a.emitStatus(i18n.T(a.lang, "status.autoStartOff"))
	}
	return nil
}

// hasAutoStart is the stored preference, used by Bootstrap/Diagnostics.
func (a *App) hasAutoStart() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.cfg.AutoStart
}
