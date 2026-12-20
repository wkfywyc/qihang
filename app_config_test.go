package main

import (
	"testing"

	"qihang/internal/autostart"
	"qihang/internal/model"
)

func TestNormalizeLangPref(t *testing.T) {
	cases := map[string]string{
		"":          "",
		"  ":        "",
		"zh":        "zh-CN",
		"zh-TW":     "zh-CN",
		"en-US":     "en",
		"bogus":     "en",
		" English ": "en",
	}
	for in, want := range cases {
		if got := normalizeLangPref(in); got != want {
			t.Errorf("normalizeLangPref(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNormalizeConfigFillsDefaultsAndClamps(t *testing.T) {
	cfg := &model.Config{
		Lang:            "zh",
		Theme:           "LIGHT",
		Material:        "bogus",
		GlassAlpha:      2.5,
		FloatMaterial:   "",
		FloatGlassAlpha: -1,
		Hotkey:          " CTRL+SHIFT+K ",
	}
	normalizeConfig(cfg)

	if cfg.ManualApps == nil || cfg.CustomPlatforms == nil || cfg.Hidden == nil ||
		cfg.PlatformURLs == nil || cfg.Renames == nil || cfg.ExtraKeywords == nil ||
		cfg.CustomIcons == nil || cfg.PlatformStatuses == nil || cfg.AppOrder == nil ||
		cfg.PlatformOrder == nil || cfg.FloatTiles == nil {
		t.Fatal("normalizeConfig left a nil collection; JSON should marshal [] / {} consistently")
	}
	if cfg.Lang != "zh-CN" {
		t.Errorf("Lang = %q, want zh-CN", cfg.Lang)
	}
	if cfg.Theme != "light" {
		t.Errorf("Theme = %q, want light", cfg.Theme)
	}
	if cfg.Material != "solid" {
		t.Errorf("Material = %q, want solid", cfg.Material)
	}
	if cfg.GlassAlpha != model.MaxGlassAlpha {
		t.Errorf("GlassAlpha = %v, want %v", cfg.GlassAlpha, model.MaxGlassAlpha)
	}
	if cfg.FloatMaterial != model.DefaultFloatMaterial {
		t.Errorf("FloatMaterial = %q, want %q", cfg.FloatMaterial, model.DefaultFloatMaterial)
	}
	if cfg.FloatGlassAlpha != 0 {
		t.Errorf("FloatGlassAlpha = %v, want 0 (preset default)", cfg.FloatGlassAlpha)
	}
	if cfg.Hotkey != "ctrl+shift+k" {
		t.Errorf("Hotkey = %q, want ctrl+shift+k", cfg.Hotkey)
	}
	// Normalisation is idempotent.
	again := *cfg
	normalizeConfig(&again)
	if again.Material != cfg.Material || again.Hotkey != cfg.Hotkey || again.Lang != cfg.Lang {
		t.Errorf("normalizeConfig is not idempotent: first=%+v second=%+v", cfg, again)
	}
	normalizeConfig(nil) // must not panic
}

func TestAppearanceStateExposesStoredAlphaOverride(t *testing.T) {
	a := &App{cfg: &model.Config{
		Material:        "smokedBlack",
		GlassAlpha:      0.42,
		FloatMaterial:   model.DefaultFloatMaterial,
		FloatGlassAlpha: 0.55,
	}}
	main := a.appearanceState("main", "dark")
	if main.AlphaOverride != 0.42 || main.Alpha != 0.42 {
		t.Errorf("main alpha override/alpha = %v/%v, want 0.42/0.42", main.AlphaOverride, main.Alpha)
	}
	flt := a.appearanceState("float", "dark")
	if flt.Selected != model.DefaultFloatMaterial || flt.AlphaOverride != 0.55 || flt.Alpha != 0.55 {
		t.Errorf("float look = %q alpha=%v override=%v", flt.Selected, flt.Alpha, flt.AlphaOverride)
	}

	// When following, switching presets must fall back to the new preset's
	// default, not carry the followed window's resolved alpha as an override.
	a.cfg.FloatMaterial = autostart.FollowValue
	a.cfg.FloatGlassAlpha = 0
	flt = a.appearanceState("float", "dark")
	if !flt.Follows || flt.Selected != "smokedBlack" || flt.AlphaOverride != 0 || flt.Alpha != 0.42 {
		t.Errorf("follow float: follows=%v selected=%q alpha=%v override=%v", flt.Follows, flt.Selected, flt.Alpha, flt.AlphaOverride)
	}
}

func TestFloatStatePayloadOmitsFullLists(t *testing.T) {
	a := &App{
		cfg:  &model.Config{Material: "solid", FloatMaterial: model.DefaultFloatMaterial},
		lang: "en",
		apps: []model.AppInfo{{ID: "app:1", Name: "One", Path: `C:\secret\app.exe`}},
		platforms: []model.Platform{
			{ID: "platform-1", Name: "Platform One", Color: "#112233", URL: "https://example.com"},
		},
	}
	st, ok := a.floatState().(map[string]any)
	if !ok {
		t.Fatal("floatState did not return a JSON-ready map")
	}
	// mini.js only reads strings/lang/tiles/appearance; leaking the full app
	// list (local paths) and icon data on every poll is unnecessary.
	for _, forbidden := range []string{"apps", "platforms"} {
		if _, exists := st[forbidden]; exists {
			t.Errorf("floatState payload still contains %q", forbidden)
		}
	}
	for _, required := range []string{"strings", "lang", "tiles", "appearance"} {
		if _, exists := st[required]; !exists {
			t.Errorf("floatState payload is missing %q", required)
		}
	}
}
