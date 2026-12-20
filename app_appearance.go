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
// config.json. The float starts with its own "liquidGlass" look; the
// "__follow__" sentinel (autostart.FollowValue) is the opt-in way to mirror
// the main window. A change in one scope never repaints the other.

import (
	"strings"

	"qihang/internal/autostart"
	"qihang/internal/browser"
	"qihang/internal/i18n"
	"qihang/internal/model"
)

// normalizeFloatMaterial maps a stored floatMaterial value onto the current
// grammar. "" (absent in old configs, or "use the default") becomes liquid
// glass; the follow sentinel is preserved; anything else is a preset key.
func normalizeFloatMaterial(v string) string {
	v = strings.TrimSpace(v)
	switch v {
	case autostart.FollowValue:
		return autostart.FollowValue
	case "":
		return model.DefaultFloatMaterial
	default:
		return model.NormalizeMaterial(v)
	}
}

// floatLookLocked resolves the float scope from config. The caller must hold
// a.mu (read or write). It returns the preset key, the opacity override
// (0 = use the preset's own alpha) and whether the float follows main.
func (a *App) floatLookLocked(mainKey string, mainAlpha float64) (key string, alpha float64, follows bool) {
	switch a.cfg.FloatMaterial {
	case autostart.FollowValue:
		return mainKey, mainAlpha, true
	case "":
		return model.DefaultFloatMaterial, 0, false
	default:
		return a.cfg.FloatMaterial, a.cfg.FloatGlassAlpha, false
	}
}

// appearanceState resolves one scope. The float scope falls back to the main
// look only when it opts into following, and marks Follows accordingly.
func (a *App) appearanceState(scope, effective string) model.AppearanceState {
	a.mu.RLock()
	mainKey, mainAlpha := a.cfg.Material, a.cfg.GlassAlpha
	override := a.cfg.GlassAlpha

	eff := normalizeEffective(effective)
	key, alpha := mainKey, mainAlpha
	follows := false
	if scope == "float" {
		key, alpha, follows = a.floatLookLocked(mainKey, mainAlpha)
		override = a.cfg.FloatGlassAlpha
		// An independent opacity of 0 means "use the preset's own default"
		// (ResolveMaterial treats a non-positive override that way).
	}
	a.mu.RUnlock()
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
		Materials:     model.Materials(),
		Selected:      spec.Key,
		Alpha:         shown,
		AlphaOverride: override,
		Effective:     model.EffectiveTheme(spec, eff),
		Scope:         scope,
		Follows:       follows,
		Composited:    composited,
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
	prevKey, prevAlpha := a.cfg.Material, a.cfg.GlassAlpha
	changed := a.cfg.Material != k || a.cfg.GlassAlpha != v
	follows := a.cfg.FloatMaterial == autostart.FollowValue
	a.cfg.Material = k
	a.cfg.GlassAlpha = v
	a.mu.Unlock()

	if changed {
		if err := a.saveCfg(); err != nil {
			a.mu.Lock()
			a.cfg.Material, a.cfg.GlassAlpha = prevKey, prevAlpha
			a.mu.Unlock()
			a.emitAppearance("main", effective)
			if follows {
				a.emitAppearance("float", effective)
			}
			return err
		}
	}
	a.syncBackdrop()
	a.emitAppearance("main", effective)
	if follows {
		a.emitAppearance("float", effective)
	}
	if changed {
		a.emitStatus(i18n.T(a.langNow(), "status.appearanceChanged"))
	}
	return nil
}

// SetFloatAppearance persists an independent floating-window look. Passing
// autostart.FollowValue stores the follow sentinel; an empty key means the
// float's own default (liquid glass).
func (a *App) SetFloatAppearance(key string, alpha float64, effective string) error {
	follow := key == autostart.FollowValue
	var k string
	var v float64
	if !follow {
		if strings.TrimSpace(key) == "" {
			k = model.DefaultFloatMaterial
		} else {
			k = model.NormalizeMaterial(key)
		}
		v = model.ClampAlpha(alpha)
	}
	if follow {
		k = autostart.FollowValue
	}

	a.mu.Lock()
	prevKey, prevAlpha := a.cfg.FloatMaterial, a.cfg.FloatGlassAlpha
	changed := a.cfg.FloatMaterial != k || a.cfg.FloatGlassAlpha != v
	a.cfg.FloatMaterial = k
	a.cfg.FloatGlassAlpha = v
	a.mu.Unlock()

	if changed {
		if err := a.saveCfg(); err != nil {
			a.mu.Lock()
			a.cfg.FloatMaterial, a.cfg.FloatGlassAlpha = prevKey, prevAlpha
			a.mu.Unlock()
			a.emitAppearance("float", effective)
			return err
		}
	}
	a.syncBackdrop()
	// Only the float scope is repainted; the workbench must not flicker.
	a.emitAppearance("float", effective)
	if changed {
		a.emitStatus(i18n.T(a.langNow(), "status.floatAppearanceChanged"))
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
