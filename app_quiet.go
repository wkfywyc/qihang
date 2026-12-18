package main

// --------------------------------------------------- quiet in full-screen
//
// The mini floating window is always-on-top, so when the user starts watching
// a video in full screen or playing a full-screen game it would cover the
// content. Unless the user explicitly opts out (PopupOverFullscreen), the
// app watches for full-screen / do-not-disturb transitions and closes the
// float window once at the moment the session starts. It never reopens it
// when the session ends and never steals focus.

import (
	"time"

	"qihang/internal/browser"
	"qihang/internal/i18n"
)

// GetPopupOverFullscreen returns the stored opt-out switch. false (the zero
// value, and the default) means the mini window stays quiet in full-screen.
func (a *App) GetPopupOverFullscreen() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.cfg.PopupOverFullscreen
}

// SetPopupOverFullscreen persists the switch. A failed write restores the
// previous value so the in-memory config never disagrees with config.json.
func (a *App) SetPopupOverFullscreen(enabled bool) error {
	a.mu.Lock()
	prev := a.cfg.PopupOverFullscreen
	a.cfg.PopupOverFullscreen = enabled
	a.mu.Unlock()
	if err := a.saveCfg(); err != nil {
		a.mu.Lock()
		a.cfg.PopupOverFullscreen = prev
		a.mu.Unlock()
		return err
	}
	a.mu.RLock()
	lang := a.lang
	a.mu.RUnlock()
	a.emitStatus(i18n.T(lang, "settings.saved"))
	return nil
}

// quietNow reports whether popups must stay quiet at this instant: the user
// has not opted out and the OS reports a full-screen or do-not-disturb state.
func (a *App) quietNow() bool {
	a.mu.RLock()
	allow := a.cfg.PopupOverFullscreen
	a.mu.RUnlock()
	return !allow && browser.FullscreenActive()
}

// quietWatch polls for a full-screen session and closes the mini window only
// at the moment the session begins (previous tick not quiet, this tick quiet).
// A float the user opens manually while already in full-screen is therefore
// left alone, and ending the session never reopens the float automatically.
// Nothing is emitted and no window is focused from here.
func (a *App) quietWatch() {
	ticker := time.NewTicker(1500 * time.Millisecond)
	defer ticker.Stop()
	// Start from the current state rather than from false: if startup already
	// happened in full-screen, a float the user opens manually before the
	// first tick must not be mistaken for a new transition.
	prevQuiet := a.quietNow()
	for {
		select {
		case <-a.ctx.Done():
			return
		case <-ticker.C:
			nowQuiet := a.quietNow()
			if nowQuiet && !prevQuiet && a.browsers != nil && a.browsers.HasFloat() {
				a.browsers.CloseFloat()
			}
			prevQuiet = nowQuiet
		}
	}
}
