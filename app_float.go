package main

// ---------------------------------------------------------- B2 mini floating window
//
// The mini workbench is a third native window type managed by browser.Manager.
// This file holds the app-layer bindings plus the two callbacks consumed by
// the loopback server in internal/browser/float_server.go. No login state,
// cookies or account data ever travel over that channel: /api/state carries
// the same sanitised snapshots the drawer already shows.

import (
	"fmt"

	"qihang/internal/browser"
	"qihang/internal/i18n"
)

// floatState is the JSON snapshot behind GET /api/state. It is deliberately
// small: strings, the two tile lists, and the FLOAT-scope appearance only.
func (a *App) floatState() any {
	a.mu.RLock()
	lang := a.lang
	a.mu.RUnlock()
	return map[string]any{
		"strings":    i18n.Strings(lang),
		"lang":       lang,
		"apps":       a.appsSnapshot(),
		"platforms":  a.platformsSnapshot(),
		"appearance": a.appearanceState("float", a.currentEffective()),
	}
}

// floatAction maps a fixed verb + a local id onto existing app methods. The
// loopback server already rejects any verb outside this list, so a hand-crafted
// request can never name an arbitrary method or pass a URL.
func (a *App) floatAction(action, id string) error {
	switch action {
	case "launch":
		return a.Launch(id)
	case "openPlatform":
		return a.OpenPlatform(id)
	case "show":
		a.setVisible(true)
	case "hide":
		a.setVisible(false)
	case "toggle":
		a.toggleWorkbench()
	case "close":
		if a.browsers != nil {
			a.browsers.CloseFloat()
		}
	default:
		return fmt.Errorf("unknown action")
	}
	return nil
}

func (a *App) currentEffective() string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.effective
}

// SetFloatHooks is called once on startup, after the browser manager exists.
func (a *App) registerFloatHooks() {
	browser.SetFloatHooks(a.floatState, a.floatAction)
}

// ToggleFloat shows the mini window, or closes it when already open.
func (a *App) ToggleFloat() error {
	if a.browsers == nil {
		return fmt.Errorf("%s", i18n.T(a.lang, "err.float"))
	}
	if a.browsers.HasFloat() {
		a.browsers.CloseFloat()
		a.emitStatus(i18n.T(a.lang, "status.floatHidden"))
		return nil
	}
	if err := a.browsers.OpenFloat(); err != nil {
		return fmt.Errorf("%s: %w", i18n.T(a.lang, "err.float"), err)
	}
	a.emitStatus(i18n.T(a.lang, "status.floatShown"))
	return nil
}

func (a *App) GetFloatOpen() bool {
	return a.browsers != nil && a.browsers.HasFloat()
}

func (a *App) GetFloatAutoShow() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.cfg.FloatAutoShow
}

// SetFloatAutoShow persists the "summon the mini window at startup" switch.
// It does not touch the OS login item; that is owned by autostart.Set.
func (a *App) SetFloatAutoShow(enabled bool) error {
	a.mu.Lock()
	changed := a.cfg.FloatAutoShow != enabled
	a.cfg.FloatAutoShow = enabled
	a.mu.Unlock()
	if changed {
		if err := a.saveCfg(); err != nil {
			return err
		}
	}
	if enabled {
		a.emitStatus(i18n.T(a.lang, "status.floatAutoShowOn"))
	} else {
		a.emitStatus(i18n.T(a.lang, "status.floatAutoShowOff"))
	}
	return nil
}
