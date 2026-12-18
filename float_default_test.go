package main

import (
	"reflect"
	"testing"

	"qihang/internal/autostart"
	"qihang/internal/browser"
	"qihang/internal/model"
)

func TestNormalizeFloatMaterial(t *testing.T) {
	cases := map[string]string{
		"":                    model.DefaultFloatMaterial,
		"   ":                 model.DefaultFloatMaterial,
		autostart.FollowValue: autostart.FollowValue,
		"iceCrystal":          "iceCrystal",
		"bogus":               "solid",
	}
	for in, want := range cases {
		if got := normalizeFloatMaterial(in); got != want {
			t.Errorf("normalizeFloatMaterial(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFloatLookDefaultsToLiquidGlass(t *testing.T) {
	a := &App{cfg: &model.Config{Material: "linenWhite", GlassAlpha: 0.93}}

	key, alpha, follows := a.floatLookLocked("linenWhite", 0.93)
	if key != model.DefaultFloatMaterial || alpha != 0 || follows {
		t.Fatalf("default float look = (%q, %v, follows=%v), want (liquidGlass, 0, false)", key, alpha, follows)
	}

	a.cfg.FloatMaterial = autostart.FollowValue
	key, alpha, follows = a.floatLookLocked("linenWhite", 0.93)
	if key != "linenWhite" || alpha != 0.93 || !follows {
		t.Fatalf("follow float look = (%q, %v, follows=%v)", key, alpha, follows)
	}

	a.cfg.FloatMaterial = "smokedBlack"
	a.cfg.FloatGlassAlpha = 0.65
	key, alpha, follows = a.floatLookLocked("linenWhite", 0.93)
	if key != "smokedBlack" || alpha != 0.65 || follows {
		t.Fatalf("explicit float look = (%q, %v, follows=%v)", key, alpha, follows)
	}

	a.cfg.FloatMaterial = ""
	st := a.appearanceState("float", "light")
	if st.Selected != model.DefaultFloatMaterial || st.Follows {
		t.Fatalf("appearanceState(float) = %q follows=%v, want liquidGlass independent", st.Selected, st.Follows)
	}
	if browser.BackdropCapable() && !st.Composited {
		t.Fatalf("liquid glass should be composited on this machine")
	}
}

func TestLiquidGlassPresetIsFrosted(t *testing.T) {
	spec, shown := model.ResolveMaterial(model.DefaultFloatMaterial, 0)
	if spec.Key != "liquidGlass" || !spec.Frosted {
		t.Fatalf("liquidGlass preset = %+v", spec)
	}
	if spec.Theme != "auto" {
		t.Fatalf("liquidGlass theme = %q, want auto", spec.Theme)
	}
	if shown < model.MinGlassAlpha || shown > model.MaxGlassAlpha {
		t.Fatalf("liquidGlass alpha = %v", shown)
	}
	found := false
	for _, m := range model.Materials() {
		if m.Key == model.DefaultFloatMaterial {
			found = true
		}
	}
	if !found {
		t.Fatalf("liquidGlass missing from Materials()")
	}
}

func TestNormalizeFloatTiles(t *testing.T) {
	cases := []struct {
		name string
		in   []string
		want []string
	}{
		{"nil", nil, []string{}},
		{"blanks", []string{"", "   ", "\t"}, []string{}},
		{"trim-and-dedupe", []string{" a ", "b", "a", "", " b "}, []string{"a", "b"}},
		{"keep-first-order", []string{"z", "y", "z", "x", "w", "v"}, []string{"z", "y", "x", "w"}},
		{"cap-four", []string{"1", "2", "3", "4", "5"}, []string{"1", "2", "3", "4"}},
	}
	for _, c := range cases {
		got := normalizeFloatTiles(c.in)
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: normalizeFloatTiles(%q) = %q, want %q", c.name, c.in, got, c.want)
		}
	}
}

func TestFloatTilesSelectionAndFill(t *testing.T) {
	apps := []model.AppInfo{
		{ID: "a1", Name: "App One", IconData: "a1icon"},
		{ID: "a2", Name: "App Two", IconData: "a2icon"},
		{ID: "a3", Name: "App Three"},
	}
	platforms := []model.Platform{
		{ID: "p1", Name: "Platform One", Color: "#111111", IconData: "p1icon"},
		{ID: "p2", Name: "Platform Two", Color: "#222222", IconData: "p2icon"},
	}
	a := &App{
		cfg:       &model.Config{FloatTiles: []string{"p2", "gone", "a2"}},
		apps:      apps,
		platforms: platforms,
	}

	got := a.floatTiles()
	if len(got) != 4 {
		t.Fatalf("floatTiles() returned %d tiles, want 4: %+v", len(got), got)
	}
	wantIDs := []string{"p2", "a2", "a1", "a3"}
	wantActs := []string{"openPlatform", "launch", "launch", "launch"}
	wantColors := []string{"#222222", "", "", ""}
	for i := range wantIDs {
		if got[i].ID != wantIDs[i] {
			t.Errorf("tile[%d].ID = %q, want %q (order: %+v)", i, got[i].ID, wantIDs[i], got)
		}
		if got[i].Act != wantActs[i] {
			t.Errorf("tile[%d].Act = %q, want %q", i, got[i].Act, wantActs[i])
		}
		if got[i].Color != wantColors[i] {
			t.Errorf("tile[%d].Color = %q, want %q", i, got[i].Color, wantColors[i])
		}
	}
	if got[0].Name != "Platform Two" || got[0].IconData != "p2icon" {
		t.Errorf("platform tile = %+v, want name/icon from platform", got[0])
	}
	if got[1].Name != "App Two" || got[1].IconData != "a2icon" {
		t.Errorf("local tile = %+v, want name/icon from app", got[1])
	}
	for _, tile := range got {
		if tile.ID == "gone" {
			t.Errorf("unknown selected id must be dropped, got %+v", tile)
		}
	}
}

func TestFloatTilesAutoOrderAndShortList(t *testing.T) {
	apps := []model.AppInfo{
		{ID: "a1", Name: "App One"},
		{ID: "a2", Name: "App Two"},
		{ID: "a3", Name: "App Three"},
	}
	platforms := []model.Platform{
		{ID: "p1", Name: "Platform One", Color: "#111111"},
		{ID: "p2", Name: "Platform Two", Color: "#222222"},
	}

	// No selection: local apps first, then platforms, current order, capped at 4.
	a := &App{cfg: &model.Config{}, apps: apps, platforms: platforms}
	got := a.floatTiles()
	want := []string{"a1", "a2", "a3", "p1"}
	if len(got) != len(want) {
		t.Fatalf("auto floatTiles() returned %d tiles, want %d: %+v", len(got), len(want), got)
	}
	for i := range want {
		if got[i].ID != want[i] {
			t.Errorf("auto tile[%d].ID = %q, want %q", i, got[i].ID, want[i])
		}
	}

	// Fewer than four real tiles: return only what exists, never placeholders.
	small := &App{
		cfg:       &model.Config{FloatTiles: []string{"p1"}},
		apps:      []model.AppInfo{{ID: "a1", Name: "App One"}},
		platforms: []model.Platform{{ID: "p1", Name: "Platform One", Color: "#111111"}},
	}
	got = small.floatTiles()
	if len(got) != 2 || got[0].ID != "p1" || got[1].ID != "a1" {
		t.Fatalf("short floatTiles() = %+v, want [p1 a1]", got)
	}
}

func TestFloatPositionDefault(t *testing.T) {
	a := &App{cfg: &model.Config{}}
	// With no stored position the app follows the platform's primary work
	// area (bottom-right corner, 24px margin), so the expectation comes from
	// the same helper instead of a fixed 880,120 literal.
	wantX, wantY := browser.DefaultFloatPosition(browser.FloatWidth, browser.FloatHeight)
	if got := a.GetFloatPosition(); got.X != wantX || got.Y != wantY {
		t.Fatalf("nil FloatPos = %+v, want {%d %d}", got, wantX, wantY)
	}
	a.cfg.FloatPos = &model.FloatPosition{X: 30, Y: 40}
	if got := a.GetFloatPosition(); got.X != 30 || got.Y != 40 {
		t.Fatalf("stored FloatPos = %+v, want {30 40}", got)
	}
}

func TestConfigCloneDeepCopiesFloatFields(t *testing.T) {
	orig := &model.Config{
		FloatTiles: []string{"a", "b"},
		FloatPos:   &model.FloatPosition{X: 10, Y: 20},
	}
	cp := orig.Clone()
	cp.FloatTiles[0] = "changed"
	cp.FloatPos.X = 99
	if orig.FloatTiles[0] != "a" {
		t.Errorf("Clone shares FloatTiles backing array: %v", orig.FloatTiles)
	}
	if orig.FloatPos.X != 10 || cp.FloatPos == orig.FloatPos {
		t.Errorf("Clone shares FloatPos pointer: orig=%+v copy=%+v", orig.FloatPos, cp.FloatPos)
	}
	def := model.NewConfig()
	if def.FloatTiles == nil || len(def.FloatTiles) != 0 {
		t.Errorf("NewConfig FloatTiles = %#v, want empty non-nil slice", def.FloatTiles)
	}
	if def.FloatPos != nil {
		t.Errorf("NewConfig FloatPos = %+v, want nil", def.FloatPos)
	}
}

// TestQuietNowDisabledWhenPopupOverFullscreen: once the user opts in to
// "popup over full screen", quietNow must never suppress popups, regardless
// of what the machine's real full-screen state happens to be while tests run.
func TestQuietNowDisabledWhenPopupOverFullscreen(t *testing.T) {
	a := &App{cfg: &model.Config{PopupOverFullscreen: true}}
	if a.quietNow() {
		t.Fatal("quietNow() = true with PopupOverFullscreen enabled, want false")
	}
	// The zero value is the default: quiet in full-screen.
	def := model.NewConfig()
	if def.PopupOverFullscreen {
		t.Fatal("NewConfig PopupOverFullscreen = true, want zero-value false")
	}
}
