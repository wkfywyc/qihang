package main

// ------------------------------------------------------- global hotkey / summon
//
// The "always available" part of the floating-window idea without creating a
// second window type: one OS-level hotkey toggles the single Wails workbench.
// On platforms without native registration the same action is reachable via
// `qihang --toggle`, forwarded by SingleInstanceLock (see main.go / app.go).

import (
	"fmt"
	"strings"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"qihang/internal/hotkey"
	"qihang/internal/i18n"
)

// GetHotkey returns the stored combo (normalised) or "none" when disabled.
func (a *App) GetHotkey() string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.cfg.Hotkey
}

// HotkeySupported tells the drawer whether an OS-level grab is available.
func (a *App) HotkeySupported() bool { return hotkey.Supported() }

// HotkeyOptions is the fixed allow-list shown in the drawer.
func (a *App) HotkeyOptions() []string { return hotkey.Allowed() }

func (a *App) setVisible(v bool) {
	a.visOp.Lock()
	defer a.visOp.Unlock()
	a.visMu.Lock()
	a.visible = v
	a.visMu.Unlock()
	if a.ctx == nil {
		return
	}
	if v {
		runtime.WindowUnminimise(a.ctx)
		runtime.Show(a.ctx)
	} else {
		runtime.Hide(a.ctx)
	}
}

func (a *App) toggleWorkbench() {
	a.visOp.Lock()
	defer a.visOp.Unlock()
	a.visMu.Lock()
	next := !a.visible
	a.visible = next
	a.visMu.Unlock()
	if a.ctx == nil {
		return
	}
	if next {
		runtime.WindowUnminimise(a.ctx)
		runtime.Show(a.ctx)
	} else {
		runtime.Hide(a.ctx)
	}
}

// applyHotkey (re)registers the combo from a config value. It is also used by
// applyConfig after an import, so an imported config takes effect immediately.
func (a *App) applyHotkey(raw string) error {
	norm := hotkey.Normalize(raw)
	if norm == hotkey.Disabled || !hotkey.Supported() {
		hotkey.Stop()
		return nil
	}
	c, err := hotkey.ParseCombo(norm)
	if err != nil {
		hotkey.Stop()
		return err
	}
	return hotkey.Start(c, a.toggleWorkbench)
}

// SetHotkey validates, registers, and only then persists. If another app owns
// the combo, RegisterHotKey fails and the previous value is restored — the
// drawer never claims a hotkey that does not work.
func (a *App) SetHotkey(combo string) error {
	combo = strings.ToLower(strings.TrimSpace(combo))
	if !hotkey.IsAllowed(combo) {
		return fmt.Errorf("%s", i18n.T(a.langNow(), "err.hotkey"))
	}
	a.mu.RLock()
	previous := a.cfg.Hotkey
	a.mu.RUnlock()
	if err := a.applyHotkey(combo); err != nil {
		_ = a.applyHotkey(previous)
		return fmt.Errorf("%s: %w", i18n.T(a.langNow(), "err.hotkey"), err)
	}
	a.mu.Lock()
	changed := a.cfg.Hotkey != combo
	a.cfg.Hotkey = combo
	a.mu.Unlock()
	if changed {
		if err := a.saveCfg(); err != nil {
			// Registration already succeeded, so undo it and restore the old
			// in-memory value to keep config.json, memory and the OS in sync.
			a.mu.Lock()
			a.cfg.Hotkey = previous
			a.mu.Unlock()
			_ = a.applyHotkey(previous)
			return err
		}
	}
	a.emitStatus(i18n.T(a.langNow(), "status.hotkeyChanged"))
	return nil
}
