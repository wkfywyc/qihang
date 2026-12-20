package main

import (
	"embed"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
	"github.com/wailsapp/wails/v2/pkg/options/windows"

	"qihang/internal/browser"
	"qihang/internal/platforms"
	"qihang/internal/store"
)

//go:embed all:frontend/dist
var assets embed.FS

//go:embed platforms.json
var defaultPlatforms []byte

// startupOpenID is set from --open on a cold start. A second instance delivers
// its args through OnSecondInstanceLaunch instead (see app.go).
var startupOpenID string

// workbenchTranslucent records the decision startupBackdrop made before
// wails.Run. Wails v2 cannot change the host window's transparency at
// runtime, so this is the honest answer to "is the workbench actually
// compositing the desktop?" — used by the main scope's AppearanceState.
// OS capability alone is not enough: starting on "solid" leaves an opaque
// window even on a capable build.
var workbenchTranslucent bool

// parseOpenFlag accepts both "--open <id>" and "--open=<id>". It never
// executes anything: the value is only ever looked up in the platform list.
func parseOpenFlag(args []string) string {
	for i, v := range args {
		if v == "--open" && i+1 < len(args) {
			return strings.TrimSpace(args[i+1])
		}
		if strings.HasPrefix(v, "--open=") {
			return strings.TrimSpace(strings.TrimPrefix(v, "--open="))
		}
	}
	return ""
}

// parseLaunchAction maps the fixed set of second-instance actions. Anything
// else is ignored: no argument is ever interpreted as a command or a path.
func parseLaunchAction(args []string) string {
	for _, v := range args {
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "--toggle":
			return "toggle"
		case "--hide":
			return "hide"
		case "--show":
			return "show"
		}
	}
	return ""
}

// startupBackdrop resolves the ONE Wails window's native material before
// wails.Run: Wails v2 has no runtime BackdropType setter, so this is the only
// chance to ask the OS for a transparent host window. Native platform/mini
// windows are switchable at runtime (see app_backdrop.go / backdrop_*.go).
//
// The host window is created Acrylic-backed whenever the OS can composite —
// regardless of the preset chosen at startup. Reason: a user who starts on
// "solid" and later switches to a glass preset must still get the real,
// live-tracking backdrop, and that cannot be requested after creation. When
// the saved preset is solid, the frontend paints an opaque CSS plate over the
// Acrylic so the look stays fully solid; switching to glass just makes that
// plate transparent and the tracking Acrylic shows through. An unsupported
// OS still falls back to an opaque window + self-contained CSS frost.
func startupBackdrop() (windows.BackdropType, bool) {
	// No config read here on purpose: even a first launch (no config.json yet,
	// created later in app.startup) should be Acrylic-backed so switching to a
	// glass preset works without a restart.
	if !browser.BackdropCapable() {
		return windows.None, false
	}
	return windows.BackdropType(browser.BackdropAcrylic), true
}

func main() {
	startupOpenID = parseOpenFlag(os.Args[1:])
	// The mini window is a plain native WebView, so it cannot use Wails'
	// assetserver. Give browser the same embedded tree over loopback only.
	if tree, err := fs.Sub(assets, "frontend/dist"); err == nil {
		browser.SetFrontendFS(tree)
	}
	app := NewApp()
	platforms.SetDefaults(defaultPlatforms)
	backdrop, translucent := startupBackdrop()
	workbenchTranslucent = translucent
	// Wails only exposes the host window behind the webview when the startup
	// background alpha is 0; an opaque RGBA here would defeat Acrylic/Mica.
	bgAlpha := uint8(255)
	if translucent {
		bgAlpha = 0
	}

	err := wails.Run(&options.App{
		Title:            "qihang",
		Width:            1180,
		Height:           780,
		MinWidth:         900,
		MinHeight:        600,
		Frameless:        true,
		BackgroundColour: &options.RGBA{R: 15, G: 17, B: 21, A: bgAlpha},
		AssetServer:      &assetserver.Options{Assets: assets},

		CSSDragProperty: "--wails-draggable",
		CSSDragValue:    "drag",
		DragAndDrop: &options.DragAndDrop{
			EnableFileDrop:  true,
			CSSDropProperty: "--wails-drop-target",
			CSSDropValue:    "drop",
		},
		EnableDefaultContextMenu: false,

		// Repeated launches focus the existing workbench instead of creating
		// a second instance (named mutex on Windows, dbus name on Linux).
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId:               "qihang-6e9b1c2a-4d3f-4a88-9c21-7f0a5e3d8b41",
			OnSecondInstanceLaunch: app.onSecondInstanceLaunch,
		},

		OnStartup:  app.startup,
		OnShutdown: app.shutdown,
		Bind:       []interface{}{app},

		// Platform options are plain structs on every OS; no GOOS branching.
		Windows: &windows.Options{
			WebviewUserDataPath:  filepath.Join(store.Root(), "webview-main"),
			Theme:                windows.SystemDefault,
			WebviewIsTransparent: translucent,
			WindowIsTranslucent:  translucent,
			BackdropType:         backdrop,
		},
		Linux: &linux.Options{
			ProgramName:      "qihang",
			WebviewGpuPolicy: linux.WebviewGpuPolicyOnDemand,
		},
	})
	if err != nil {
		log.Fatalf("qihang: %v", err)
	}
}
