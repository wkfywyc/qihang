package main

// ------------------------------------------------------------ D. quality of life
//
// Four self-contained bindings:
//   * GetMatchReasons  — explain why a discovered tile exists (D1)
//   * GetPlatformStatuses / StatusOptions / SetPlatformStatus — local badges (D2)
//   * ExportConfig / ImportConfig — local config.json backup, no cloud (D3)
//   * applyConfig — shared re-load path used by ImportConfig
//
// The command-line --open flag is handled in main.go / app.go (D4).

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"qihang/internal/autostart"
	"qihang/internal/discover"
	"qihang/internal/hotkey"
	"qihang/internal/i18n"
	"qihang/internal/model"
	"qihang/internal/platforms"
	"qihang/internal/store"
)

const maxImportBytes = 8 << 20 // a config with icon data URLs can be large, but never this large

// ------------------------------------------------------------------ D1 matches

// GetMatchReasons re-runs the SAME rule engine used by discovery against the
// metadata we keep for each tile, and reports which keyword hit which field.
// Manual entries are labelled separately: no keyword was involved.
func (a *App) GetMatchReasons() []model.MatchInfo {
	a.mu.RLock()
	apps := append([]model.AppInfo(nil), a.apps...)
	a.mu.RUnlock()
	out := make([]model.MatchInfo, 0, len(apps))
	for _, x := range apps {
		mi := model.MatchInfo{ID: x.ID, Name: x.Name, Manual: x.IsManual}
		if x.IsManual {
			mi.FieldKey = "match.field.manual"
			out = append(out, mi)
			continue
		}
		k, f := discover.Explain(
			discover.Field{Label: "name", Value: x.Name},
			discover.Field{Label: "path", Value: x.Path},
			discover.Field{Label: "target", Value: x.Target},
			discover.Field{Label: "args", Value: x.Args},
			discover.Field{Label: "hint", Value: x.IconHint},
		)
		mi.Keyword = k
		if k != "" && f != "" {
			mi.FieldKey = "match.field." + f
		} else {
			mi.FieldKey = "match.field.none"
		}
		out = append(out, mi)
	}
	return out
}

// ------------------------------------------------------------------- D2 badges

// StatusOptions is the allow-list of badge states the drawer may pick from.
func (a *App) StatusOptions() []string { return platforms.StatusKeys() }

// GetPlatformStatuses returns the effective badges (shipped defaults merged
// with the user's local overrides), so the drawer can show the current value.
func (a *App) GetPlatformStatuses() map[string]string {
	out := map[string]string{}
	for k, v := range platforms.DefaultStatus {
		out[k] = v
	}
	a.mu.RLock()
	for k, v := range a.cfg.PlatformStatuses {
		if platforms.ValidStatus(v) {
			if v == "" {
				delete(out, k)
			} else {
				out[k] = v
			}
		}
	}
	a.mu.RUnlock()
	return out
}

// SetPlatformStatus stores a local annotation. An empty key clears the badge;
// anything outside the allow-list is rejected before it can reach a tile.
func (a *App) SetPlatformStatus(id, key string) error {
	id = strings.TrimSpace(id)
	if id == "" || !platforms.ValidStatus(key) {
		return fmt.Errorf("%s", i18n.T(a.lang, "err.status"))
	}
	a.mu.Lock()
	if a.cfg.PlatformStatuses == nil {
		a.cfg.PlatformStatuses = map[string]string{}
	}
	if key == "" {
		delete(a.cfg.PlatformStatuses, id)
	} else {
		a.cfg.PlatformStatuses[id] = key
	}
	a.mu.Unlock()
	if err := a.saveCfg(); err != nil {
		return err
	}
	if err := a.reloadPlatforms(); err != nil {
		return err
	}
	a.emit(EvtPlatforms, a.platformsSnapshot())
	a.emitStatus(i18n.T(a.lang, "status.badgeChanged"))
	return nil
}

// ---------------------------------------------------------- D3 export / import

func configFilter() []runtime.FileFilter {
	return []runtime.FileFilter{{DisplayName: "JSON", Pattern: "*.json"}}
}

// ExportConfig writes the current config to a user-chosen local file. Nothing
// leaves the machine; this is a plain file save, not sync or upload.
func (a *App) ExportConfig() error {
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           i18n.T(a.lang, "config.exportTitle"),
		DefaultFilename: "qihang-config.json",
		Filters:         configFilter(),
	})
	if err != nil {
		return fmt.Errorf("%s: %w", i18n.T(a.lang, "err.export"), err)
	}
	if path == "" { // cancelled
		return nil
	}
	a.mu.RLock()
	snap := a.cfg.Clone()
	a.mu.RUnlock()
	b, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return fmt.Errorf("%s: %w", i18n.T(a.lang, "err.export"), err)
	}
	if err := os.WriteFile(path, append(b, '\n'), 0o600); err != nil {
		return fmt.Errorf("%s: %w", i18n.T(a.lang, "err.export"), err)
	}
	a.emitStatus(i18n.T(a.lang, "status.configExported"))
	return nil
}

// ImportConfig reads a previously exported config, validates it as JSON,
// atomically replaces config.json and applies it live without a restart.
func (a *App) ImportConfig() error {
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title:   i18n.T(a.lang, "config.importTitle"),
		Filters: configFilter(),
	})
	if err != nil {
		return fmt.Errorf("%s: %w", i18n.T(a.lang, "err.import"), err)
	}
	if path == "" { // cancelled
		return nil
	}
	b, err := os.ReadFile(path)
	if err != nil || len(b) > maxImportBytes {
		return fmt.Errorf("%s", i18n.T(a.lang, "err.import"))
	}
	var cfg model.Config
	if err := json.Unmarshal(b, &cfg); err != nil {
		return fmt.Errorf("%s: %w", i18n.T(a.lang, "config.importInvalid"), err)
	}
	if err := store.WriteJSON(store.ConfigFile, &cfg); err != nil {
		return fmt.Errorf("%s: %w", i18n.T(a.lang, "err.import"), err)
	}
	a.applyConfig(&cfg)
	a.emitStatus(i18n.T(a.lang, "status.configImported"))
	return nil
}

// applyConfig pushes a freshly loaded config into every live subsystem. It is
// the same order of operations as startup, minus the initial scan.
func (a *App) applyConfig(cfg *model.Config) {
	if cfg.ManualApps == nil {
		cfg.ManualApps = []model.AppInfo{}
	}
	if cfg.CustomPlatforms == nil {
		cfg.CustomPlatforms = []model.Platform{}
	}
	if cfg.Hidden == nil {
		cfg.Hidden = []string{}
	}
	if cfg.PlatformURLs == nil {
		cfg.PlatformURLs = map[string]string{}
	}
	if cfg.Renames == nil {
		cfg.Renames = map[string]string{}
	}
	if cfg.ExtraKeywords == nil {
		cfg.ExtraKeywords = []string{}
	}
	if cfg.CustomIcons == nil {
		cfg.CustomIcons = map[string]string{}
	}
	if cfg.PlatformStatuses == nil {
		cfg.PlatformStatuses = map[string]string{}
	}
	if cfg.AppOrder == nil {
		cfg.AppOrder = []string{}
	}
	if cfg.PlatformOrder == nil {
		cfg.PlatformOrder = []string{}
	}
	if cfg.FloatTiles == nil {
		cfg.FloatTiles = []string{}
	}
	cfg.Theme = normalizeTheme(cfg.Theme)
	cfg.Material = model.NormalizeMaterial(cfg.Material)
	cfg.GlassAlpha = model.ClampAlpha(cfg.GlassAlpha)
	cfg.FloatMaterial = normalizeFloatMaterial(cfg.FloatMaterial)
	cfg.FloatGlassAlpha = model.ClampAlpha(cfg.FloatGlassAlpha)
	cfg.Hotkey = hotkey.Normalize(cfg.Hotkey)
	// An imported config must not silently summon a mini window forever; the
	// switch is applied explicitly only when the user enables it in the drawer.
	// (Kept as-is here so a backup round-trips faithfully.)
	// The OS login item is authoritative; an imported preference must not
	// silently create a startup entry the user never asked for.
	cfg.AutoStart = autostart.Enabled()

	a.mu.Lock()
	a.cfg = cfg
	a.lang = i18n.Resolve(cfg.Lang)
	if cfg.Lang == "" {
		a.lang = i18n.Detect()
	}
	a.theme = cfg.Theme
	a.mu.Unlock()

	discover.SetExtraKeywords(cfg.ExtraKeywords)
	a.syncBackdrop()
	p := a.floatPosition()
	if a.browsers != nil {
		a.browsers.SetFloatPosition(p.X, p.Y)
	}
	if err := a.applyHotkey(cfg.Hotkey); err != nil {
		a.emitStatus(fmt.Sprintf("%s: %v", i18n.T(a.lang, "err.hotkey"), err))
	}
	if a.browsers != nil {
		a.browsers.SetLang(a.lang)
	}
	a.mergeApps()
	_ = a.reloadPlatforms()
	a.emit(EvtLang, map[string]any{"lang": a.lang, "strings": i18n.Strings(a.lang)})
	a.emit(EvtApps, a.appsSnapshot())
	a.emit(EvtPlatforms, a.platformsSnapshot())
	a.emitAppearance("main", "")
	a.emitAppearance("float", "")
}
