package main

// ------------------------------------------------------- B3 window composition
//
// The app layer owns the decision of WHICH native material each scope wants;
// internal/browser owns HOW to ask the OS for it. syncBackdrop is the single
// funnel called on startup, on every appearance change and after a config
// import, so the native windows can never drift away from config.json.

import (
	"qihang/internal/browser"
	"qihang/internal/model"
)

// syncBackdrop maps both appearance scopes onto native backdrops. The main
// scope covers platform windows (runtime switchable); the float scope covers
// only the mini window. The one Wails workbench window is set up in main.go
// at creation time, because Wails v2 has no runtime BackdropType setter.
func (a *App) syncBackdrop() {
	if a.browsers == nil {
		return
	}
	a.mu.RLock()
	mainSpec, _ := model.ResolveMaterial(a.cfg.Material, a.cfg.GlassAlpha)
	floatKey, floatAlpha := a.cfg.FloatMaterial, a.cfg.FloatGlassAlpha
	if floatKey == "" { // float follows main
		floatKey, floatAlpha = a.cfg.Material, a.cfg.GlassAlpha
	}
	a.mu.RUnlock()
	floatSpec, _ := model.ResolveMaterial(floatKey, floatAlpha)

	a.browsers.SetBackdrop(browser.BackdropForMaterial(mainSpec.Key, mainSpec.Frosted))
	a.browsers.SetFloatBackdrop(browser.BackdropForMaterial(floatSpec.Key, floatSpec.Frosted))
}

// GetBackdropCapable tells the drawer whether the OS can actually composite.
// It is also carried on every AppearanceState as "composited", so the
// frontend can pick the degraded look without an extra round trip.
func (a *App) GetBackdropCapable() bool { return browser.BackdropCapable() }
