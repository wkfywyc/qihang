package main

// ---------------------------------------------------------- B2 mini floating window
//
// The mini workbench is a third native window type managed by browser.Manager.
// This file holds the app-layer bindings plus the two callbacks consumed by
// the loopback server in internal/browser/float_server.go. No login state,
// cookies or account data ever travel over that channel: /api/state carries
// only the localized labels, the chosen float tiles and the float appearance.

import (
	"fmt"
	"strings"

	"qihang/internal/browser"
	"qihang/internal/i18n"
	"qihang/internal/model"
)

const (
	maxFloatTiles = 4
)

// floatState is the JSON snapshot behind GET /api/state. It is deliberately
// small: strings, the two tile lists, and the FLOAT-scope appearance only.
func (a *App) floatState() any {
	a.mu.RLock()
	lang := a.lang
	a.mu.RUnlock()
	// Deliberately small: mini.js only reads lang/strings, the selected tiles
	// and the float-scope appearance. The full app/platform lists would add
	// every icon data URL to a payload polled every three seconds.
	return map[string]any{
		"strings":    i18n.Strings(lang),
		"lang":       lang,
		"tiles":      a.floatTiles(),
		"appearance": a.appearanceState("float", a.currentEffective()),
	}
}

// floatAction maps a fixed verb + a local id onto existing app methods. The
// loopback server already rejects any verb outside this list, so a hand-crafted
// request can never name an arbitrary method or pass a URL. dx/dy carry the
// drag delta for the two mini-window drag verbs and are ignored by every other
// verb.
func (a *App) floatAction(action, id string, dx, dy int) error {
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
	case "moveFloat":
		// Live drag: move the open mini window and remember the new spot.
		if a.browsers == nil {
			return nil
		}
		a.browsers.MoveFloatBy(dx, dy)
	case "moveFloatEnd":
		// Drag finished: persist the position the window actually reached.
		if a.browsers == nil {
			return nil
		}
		x, y := a.browsers.FloatPosition()
		a.mu.Lock()
		prev := a.cfg.FloatPos
		a.cfg.FloatPos = &model.FloatPosition{X: x, Y: y}
		a.mu.Unlock()
		if err := a.saveCfg(); err != nil {
			a.mu.Lock()
			a.cfg.FloatPos = prev
			a.mu.Unlock()
			return err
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
		return fmt.Errorf("%s", i18n.T(a.langNow(), "err.float"))
	}
	if a.browsers.HasFloat() {
		a.browsers.CloseFloat()
		a.emitStatus(i18n.T(a.langNow(), "status.floatHidden"))
		return nil
	}
	if err := a.browsers.OpenFloat(); err != nil {
		return fmt.Errorf("%s: %w", i18n.T(a.langNow(), "err.float"), err)
	}
	a.emitStatus(i18n.T(a.langNow(), "status.floatShown"))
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
	prev := a.cfg.FloatAutoShow
	changed := a.cfg.FloatAutoShow != enabled
	a.cfg.FloatAutoShow = enabled
	a.mu.Unlock()
	if changed {
		if err := a.saveCfg(); err != nil {
			a.mu.Lock()
			a.cfg.FloatAutoShow = prev
			a.mu.Unlock()
			return err
		}
	}
	if enabled {
		a.emitStatus(i18n.T(a.langNow(), "status.floatAutoShowOn"))
	} else {
		a.emitStatus(i18n.T(a.langNow(), "status.floatAutoShowOff"))
	}
	return nil
}

// ---------------------------------------------------- custom tiles & position

// normalizeFloatTiles trims each id, drops blanks, removes duplicates while
// keeping the first occurrence, and caps the list at maxFloatTiles entries.
// Ids that no longer resolve to an app or platform are kept here (they are
// dropped by floatTiles) so a temporarily missing tile does not lose the
// user's slot.
func normalizeFloatTiles(ids []string) []string {
	out := make([]string, 0, maxFloatTiles)
	seen := make(map[string]struct{}, len(ids))
	for _, raw := range ids {
		id := strings.TrimSpace(raw)
		if id == "" {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
		if len(out) == maxFloatTiles {
			break
		}
	}
	return out
}

// GetFloatTiles returns the stored custom tile ids (a copy, never the live
// slice). An empty list means the mini window picks the first four tiles.
func (a *App) GetFloatTiles() []string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return append([]string{}, a.cfg.FloatTiles...)
}

// SetFloatTiles persists the normalised selection. A failed write leaves the
// in-memory configuration untouched.
func (a *App) SetFloatTiles(ids []string) error {
	normalized := normalizeFloatTiles(ids)
	a.mu.Lock()
	prev := append([]string(nil), a.cfg.FloatTiles...)
	a.cfg.FloatTiles = normalized
	a.mu.Unlock()
	if err := a.saveCfg(); err != nil {
		a.mu.Lock()
		a.cfg.FloatTiles = prev
		a.mu.Unlock()
		return err
	}
	a.emitStatus(i18n.T(a.langNow(), "settings.saved"))
	return nil
}

// floatPosition is the effective top-left corner of the mini window. With no
// stored position it is the primary work area's bottom-right corner (24px
// margin), computed fresh so a resolution change is reflected.
func (a *App) floatPosition() model.FloatPosition {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.cfg != nil && a.cfg.FloatPos != nil {
		return *a.cfg.FloatPos
	}
	x, y := browser.DefaultFloatPosition(browser.FloatWidth, browser.FloatHeight)
	return model.FloatPosition{X: x, Y: y}
}

func (a *App) GetFloatPosition() model.FloatPosition {
	return a.floatPosition()
}

// SetFloatPosition persists the mini-window position and moves an already-open
// window immediately. Negative coordinates are clamped to zero.
func (a *App) SetFloatPosition(x, y int) error {
	if x < 0 {
		x = 0
	}
	if y < 0 {
		y = 0
	}
	a.mu.Lock()
	prev := a.cfg.FloatPos
	a.cfg.FloatPos = &model.FloatPosition{X: x, Y: y}
	a.mu.Unlock()
	if err := a.saveCfg(); err != nil {
		a.mu.Lock()
		a.cfg.FloatPos = prev
		a.mu.Unlock()
		return err
	}
	if a.browsers != nil {
		a.browsers.SetFloatPosition(x, y)
	}
	return nil
}

// floatTiles builds the four launcher buttons the mini window renders.
// Selected ids that still resolve come first in the user's order; the rest is
// filled from local apps, then platforms, following their current order.
// Unknown selections are dropped. When fewer than four tiles exist in total,
// every real tile is returned and no placeholder is invented.
func (a *App) floatTiles() []model.FloatTile {
	apps := a.appsSnapshot()
	platforms := a.platformsSnapshot()
	a.mu.RLock()
	selected := append([]string(nil), a.cfg.FloatTiles...)
	a.mu.RUnlock()

	appTile := func(app model.AppInfo) model.FloatTile {
		return model.FloatTile{ID: app.ID, Name: app.Name, IconData: app.IconData, Act: "launch"}
	}
	platformTile := func(p model.Platform) model.FloatTile {
		return model.FloatTile{ID: p.ID, Name: p.Name, IconData: p.IconData, Color: p.Color, Act: "openPlatform"}
	}
	// resolve maps an id to its tile using the snapshot order (apps win ties).
	resolve := func(id string) (model.FloatTile, bool) {
		for i := range apps {
			if apps[i].ID == id {
				return appTile(apps[i]), true
			}
		}
		for i := range platforms {
			if platforms[i].ID == id {
				return platformTile(platforms[i]), true
			}
		}
		return model.FloatTile{}, false
	}

	tiles := make([]model.FloatTile, 0, maxFloatTiles)
	used := make(map[string]struct{}, maxFloatTiles+len(selected))
	add := func(t model.FloatTile) {
		if len(tiles) >= maxFloatTiles {
			return
		}
		if _, dup := used[t.ID]; dup {
			return
		}
		used[t.ID] = struct{}{}
		tiles = append(tiles, t)
	}

	for _, id := range normalizeFloatTiles(selected) {
		if len(tiles) >= maxFloatTiles {
			break
		}
		if t, ok := resolve(id); ok {
			add(t)
		}
	}
	for i := range apps {
		if len(tiles) >= maxFloatTiles {
			break
		}
		add(appTile(apps[i]))
	}
	for i := range platforms {
		if len(tiles) >= maxFloatTiles {
			break
		}
		add(platformTile(platforms[i]))
	}
	return tiles
}
