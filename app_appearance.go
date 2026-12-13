package main

// ---------------------------------------------------------------- appearance
//
// The ten presets live in internal/model/material.go as the single source of
// truth. Go owns validation, persistence, the effective light/dark palette
// handed to native title bars, and the event that carries the resolved spec;
// the frontend only turns those numbers into CSS variables.
//
// Appearance has two scopes: "main" (the Wails workbench) and "float" (the
// self-start floating window, see TODO.md B2). They are stored separately in
// config.json; an empty floatMaterial means "follow the main window". A change
// in one scope never repaints the other.

import (
	"qihang/internal/autostart"
	"qihang/internal/browser"
	"qihang/internal/i18n"
	"qihang/internal/model"
)

// appearanceState resolves one scope. The float scope falls back to the main
// look when it has no independent settings, and marks Follows accordingly.
func (a *App) appearanceState(scope, effective string) model.AppearanceState {
	a.mu.RLock()
	mainKey, mainAlpha := a.cfg.Material, a.cfg.GlassAlpha
	floatKey, floatAlpha := a.cfg.FloatMaterial, a.cfg.FloatGlassAlpha
	a.mu.RUnlock()

	eff := normalizeEffective(effective)
	key, alpha := mainKey, mainAlpha
	follows := false
	if scope == "float" {
		follows = floatKey == ""
		if follows {
			key, alpha = mainKey, mainAlpha
		} else {
			// An independent opacity of 0 means "use the preset's own default".
			key, alpha = floatKey, floatAlpha
		}
	}
	spec, shown := model.ResolveMaterial(key, alpha)
	// "composited" must mean "this window really shows the desktop through",
	// not merely "the OS could do it". The Wails window's translucency is
	// fixed at creation (see startupBackdrop); a solid start stays opaque even
	// if a glass preset is picked later. The native float window composes at
	// runtime, so its answer is capability AND a translucent material.
	composited := workbenchTranslucent
	if scope == "float" {
		composited = browser.BackdropCapable() && spec.Frosted
	}
	return model.AppearanceState{
		Materials: model.Materials(),
		Selected:  spec.Key,
		Alpha:     shown,
		Effective: model.EffectiveTheme(spec, eff),
		Scope:      scope,
		Follows:    follows,
		Composited: composited,
	}
}

// GetAppearance is the main-window state used on first paint.
func (a *App) GetAppearance(effective string) (model.AppearanceState, error) {
	return a.appearanceState("main", effective), nil
}

// GetFloatAppearance is the independent floating-window state.
func (a *App) GetFloatAppearance(effective string) (model.AppearanceState, error) {
	return a.appearanceState("float", effective), nil
}

// SetAppearance persists the main-window look. Changing it also refreshes the
// float state, because the float scope may be following the main window.
func (a *App) SetAppearance(key string, alpha float64, effective string) error {
	k := model.NormalizeMaterial(key)
	v := model.ClampAlpha(alpha)

	a.mu.Lock()
	changed := a.cfg.Material != k || a.cfg.GlassAlpha != v
	follows := a.cfg.FloatMaterial == ""
	a.cfg.Material = k
	a.cfg.GlassAlpha = v
	a.mu.Unlock()

	if changed {
		if err := a.saveCfg(); err != nil {
			return err
		}
	}
	a.syncBackdrop()
	a.emitAppearance("main", effective)
	if follows {
		a.emitAppearance("float", effective)
	}
	if changed {
		a.emitStatus(i18n.T(a.lang, "status.appearanceChanged"))
	}
	return nil
}

// SetFloatAppearance persists an independent floating-window look. Passing
// autostart.FollowValue clears both fields and puts the float back in
// follow-main mode.
func (a *App) SetFloatAppearance(key string, alpha float64, effective string) error {
	follow := key == autostart.FollowValue
	var k string
	var v float64
	if !follow {
		k = model.NormalizeMaterial(key)
		v = model.ClampAlpha(alpha)
	}

	a.mu.Lock()
	changed := a.cfg.FloatMaterial != k || a.cfg.FloatGlassAlpha != v
	a.cfg.FloatMaterial = k
	a.cfg.FloatGlassAlpha = v
	a.mu.Unlock()

	if changed {
		if err := a.saveCfg(); err != nil {
			return err
		}
	}
	a.syncBackdrop()
	// Only the float scope is repainted; the workbench must not flicker.
	a.emitAppearance("float", effective)
	if changed {
		a.emitStatus(i18n.T(a.lang, "status.floatAppearanceChanged"))
	}
	return nil
}

// emitAppearance resolves one scope and broadcasts it. Native title bars are
// owned by the main scope only, so a float change never calls SetTheme.
func (a *App) emitAppearance(scope, systemEffective string) {
	if scope != "float" {
		scope = "main"
	}
	st := a.appearanceState(scope, systemEffective)
	if scope == "main" {
		if a.browsers != nil {
			a.browsers.SetTheme(st.Effective)
		}
		a.emit(EvtTheme, map[string]string{
			"preference": a.themePref(),
			"effective":  st.Effective,
		})
	}
	a.emit(EvtAppearance, st)
}

func (a *App) themePref() string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.theme
}
