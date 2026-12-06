package main

import (
	"embed"
	"log"
	"path/filepath"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
	"github.com/wailsapp/wails/v2/pkg/options/windows"

	"qihang/internal/platforms"
	"qihang/internal/store"
)

//go:embed all:frontend/dist
var assets embed.FS

//go:embed platforms.json
var defaultPlatforms []byte

func main() {
	app := NewApp()
	platforms.SetDefaults(defaultPlatforms)

	err := wails.Run(&options.App{
		Title:     "qihang",
		Width:     1180,
		Height:    780,
		MinWidth:  900,
		MinHeight: 600,
		Frameless: true,
		BackgroundColour: &options.RGBA{R: 15, G: 17, B: 21, A: 255},
		AssetServer: &assetserver.Options{Assets: assets},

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
			UniqueId:              "qihang-6e9b1c2a-4d3f-4a88-9c21-7f0a5e3d8b41",
			OnSecondInstanceLaunch: app.onSecondInstanceLaunch,
		},

		OnStartup:  app.startup,
		OnShutdown: app.shutdown,
		Bind:       []interface{}{app},

		// Platform options are plain structs on every OS; no GOOS branching.
		Windows: &windows.Options{
			WebviewUserDataPath: filepath.Join(store.Root(), "webview-main"),
			Theme:               windows.SystemDefault,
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
