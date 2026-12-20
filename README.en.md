# Qihang / 启航地

> A unified workbench for AI tools. The left column discovers and launches local AI desktop apps; the right column ships 32 AI developer consoles that open in frameless, address-bar-free in-app windows. MIT licensed — born from personal use.

![Workbench](docs/screenshots/01-workbench.png)

[![Go](https://img.shields.io/badge/Go-1.22%2B-00ADD8?logo=go)](https://go.dev) [![Wails](https://img.shields.io/badge/Wails-v2.10.2-00B3A4)](https://wails.io) [![Platform](https://img.shields.io/badge/platform-Windows%20%7C%20Linux-lightgrey)](#quick-start) [![License: MIT](https://img.shields.io/badge/license-MIT-green)](LICENSE)

[中文](README.md) · [TODO](TODO.md) · [Contributing](CONTRIBUTING.md)

> Platform icons are fetched at runtime from each site's public favicon and cached locally — the repo stores no official logos. A brand-colour initial tile is used when a fetch fails.

---

## Features at a glance

- **Local app discovery**: scans Desktop / Start Menu shortcuts (`.lnk` on Windows, `.desktop` on Linux) and registry / app-centre entries at startup, recognises AI apps, and merges duplicates from the same install into one tile. Drag in, hide, rename, long-press to reorder, right-click to swap the icon. Missed an app? Add a keyword in settings and rescan instantly — no rebuild.
- **32 AI platforms**: developer consoles across Chinese, global and creative categories. The list lives in `platforms.json` and can be edited or extended with instant reload.
- **Address-bar-free windows**: clicking a tile opens a frameless WebView window; same-site links reuse it, cross-site / OAuth popups go to the system browser. A permanent "↗ Open in system browser" button is the escape hatch.
- **Themes + ten glass materials**: follow-system or manual light/dark, ten material presets and a 0.20–1.00 opacity slider with live preview. On **Windows 11 22H2+**, glass presets use system Acrylic that **samples the content behind the window and updates as it moves**; **Windows 10 1809+** gets the same desktop see-through through the compatible system blur path. When the OS cannot composite, it falls back to a self-contained CSS frosted look (see "Glass and system requirements" below). The mini window defaults to **Liquid Glass** and its look can be configured independently of the workbench.
- **Everything in a drawer**: the bottom-right settings drawer holds language (Chinese / English, instant), appearance, discovery rules, platform badges, config import/export and diagnostics. Config writes are atomic and self-healing.
- **Productivity touches**: `Ctrl+K` command palette, global hotkey (`Alt+Space` by default) to summon/hide, start-at-login, an always-on-top mini window, and a window tray.
- **Quiet in fullscreen**: with a fullscreen app (game / video) in the foreground, the mini window stays hidden by default — startup won't auto-show it, and an open popup closes when you switch from non-fullscreen into fullscreen (it does not pop back afterwards). When the launch was triggered by the login item, the workbench also hides after ~600 ms; a manual launch still shows it. Turn this off in the drawer's Start section.

![Platforms](docs/screenshots/02-platforms.png)
![Settings drawer](docs/screenshots/03-settings.png)

---

## ⚠️ Non-affiliation disclaimer

This project is **not affiliated with, endorsed by, or authorised by** any listed platform (OpenAI, Anthropic, Google, DeepSeek, Volcengine, Alibaba Cloud, Baidu, Zhipu, Moonshot, MiniMax, iFlytek, Tencent, 01.AI, StepFun, etc.). All trademarks, product names and icons belong to their respective owners. The repository stores **no official logos**; the built-in browser simply loads public console pages and does not proxy, modify, or collect account data.

---

## Quick start

```bash
git clone https://github.com/wkfywyc/qihang.git && cd qihang
./build.sh                     # go mod tidy -> install Wails CLI -> wails build
```

Or build manually:

```bash
go mod tidy
go install github.com/wailsapp/wails/v2/cmd/wails@v2.10.2
wails build -platform windows/amd64 -o qihang.exe   # Windows
wails build -platform linux/amd64  -o qihang        # Linux
```

Output lands in `build/bin/` as a single-file executable.

**Requirements**

| Platform | Needs |
| --- | --- |
| Windows 10/11 x64 | WebView2 Runtime (usually shipped with Edge), Go 1.22.x, Wails CLI |
| Ubuntu 22.04+ x64 | `sudo apt install libgtk-3-dev libwebkit2gtk-4.0-dev librsvg2-bin` |

> **Go version**: Wails v2.10.2's binding generator is incompatible with Go 1.23+ (it fails with `internal error: package ... without types was imported from ...`). Use Go 1.22.x, or `GOTOOLCHAIN=go1.22.12 wails build ...` to switch automatically. If `proxy.golang.org` is unreachable, use `GOPROXY=https://goproxy.cn,direct`. Ubuntu 24.04 ships only `webkit2gtk-4.1`, so create a `webkit2gtk-4.0.pc` alias (CI does this automatically — see `.github/workflows/build.yml`).

Static self-check (no Go toolchain needed) and the Go unit tests:

```bash
python3 build/check.py
go test ./...
```

---

## Stack and architecture

| Item | Implementation |
| --- | --- |
| Language / framework | Go 1.22+ / Wails v2.10.2 (no Electron / Tauri / Fyne) |
| Platforms | Windows 10/11 x64 (WebView2), Ubuntu 22.04+ x64 (WebKitGTK) |
| Frontend | Plain HTML + CSS Grid, no UI framework, no build step, bundled via `//go:embed` |
| Platform code | `//go:build windows` / `//go:build linux` tags, no bare `GOOS` branches |
| i18n | Embedded `internal/i18n/locales/*.json`, strings via `t(key)`, instant zh/en switch |
| Data | Atomic JSON + self-healing under `<AppDataDir>/qihang/`; single-instance lock via Wails `SingleInstanceLock` |

### The multi-window compromise

Wails v2 officially supports exactly one window (multi-window is a v3 feature), which conflicts with "click a tile → open a separate window". This project resolves it as follows:

- **The workbench** is that single Wails v2 window (frameless, self-drawn 32px title bar).
- **Platform / mini windows** are native WebView windows in the same process — Windows: a Win32 `WS_POPUP` hosting a WebView2 controller; Linux: `gtk_window_set_decorated(FALSE)` + `WebKitWebView`. **No address bar, no iframe**.
- Wails v2 injects `window.go` bindings into only the main window, so native windows obtain the same embedded frontend and a JSON API through `internal/browser/float_server.go` — a read-only, loopback-only (`127.0.0.1`, random port) server.

So: **the main UI is Wails v2; other windows reuse Wails' own WebView backends**. Relaxing the constraint to Wails v3 later only requires replacing `internal/browser`.

---

## Usage

- **Status bar**: `[n apps · n platforms] [☾/☀] [⌕] [Windows n] [⚙]`. ☾/☀ toggles the theme; ⌕ / `Ctrl+K` opens a command palette searching both columns; "Windows n" manages open windows.
- **⚙ Drawer**: opens without switching tabs; `Esc` or `Ctrl+,` also opens it. Holds language, ten materials and opacity, match explanations, platform badges, discovery rules, start-at-login, global hotkey, fullscreen quieting, startup mini window, config import/export and diagnostics.
- **Tiles**: long-press (~420ms) to reorder; right-click for a custom icon (official favicon / local image / reset to brand-colour initial); hide scanned apps or delete manual ones.
- **CLI**: `--open <id>` cold-starts straight into a platform; `--toggle` / `--show` / `--hide` are forwarded to the running instance via the single-instance lock, for desktop environments to bind a global shortcut (the Linux equivalent of the hotkey).

### Data layout

```
<AppDataDir>/qihang/            # Win: %AppData%  Linux: $XDG_CONFIG_HOME or ~/.config
├── config.json                language / appearance / manual apps / hidden / renames / keywords / icons / order
├── platforms.json             32 platforms (editable)
├── scan_cache.json            last scan result (instant first paint)
├── icons/apps/  icons/favicon/   icon caches
├── webview/                   shared user data for platform windows (sessions)
└── webview-main/              Windows main-window user data
```

Source layout: `main.go` / `app*.go` are the entry point and bindings; `internal/{model,store,i18n,platforms,icon,discover,launch,browser,autostart,hotkey}` are subsystems; `frontend/dist/` is the plain static frontend; `build/` holds packaging and the static check.

---

## CI and releases

Pushing a `v*` tag triggers cross-platform builds and attaches artifacts to the GitHub Release:

| job | runner | output |
| --- | --- | --- |
| `static-check` | ubuntu-latest | dependency-free static checks (PRs run only this) |
| `build-windows` | windows-latest | `qihang.exe` + Inno Setup installer |
| `build-linux` | ubuntu-latest | single `qihang` binary + AppImage + `.deb` |

The Windows build job runs the full `go test ./...` before packaging; the Linux job runs `go test ./internal/...` (avoiding GDK queries on a headless runner).

The repository root ships a committed pre-built `qihang.exe` (kept by an explicit `!/qihang.exe` exception in `.gitignore`); outputs under `/build/bin/` and `/build/dist/` are not committed and come from local builds or Actions.

## Glass and system requirements

Whether the glass can show and track live content behind the window is defined by the operating system's official APIs, not by an app bug:

| Environment | Result |
| --- | --- |
| **Windows 11 22H2+ (build ≥ 22621)** | System **Acrylic** backdrop samples the content behind the window and updates as it moves. Per Windows policy it falls back to a solid colour when the window is inactive, Battery Saver is on, or "Transparency effects" is disabled. |
| **Windows 10 1809+ (build ≥ 17763)** | System blur via `SetWindowCompositionAttribute` (the workbench uses Wails' `ACCENT_ENABLE_BLURBEHIND`, native mini windows use `ACCENT_ENABLE_ACRYLICBLURBEHIND`): the desktop shows through and is blurred. Older builds fall back to the self-contained CSS frost. |
| **Linux** | No system material API; always CSS frost. Native windows can show the desktop where an rgba visual is available. |

Detection is at runtime (`BackdropCapable()`: reads `CurrentBuild` and probes the system APIs on Windows, queries an rgba visual on Linux); the composition state appears in the drawer's About / diagnostics. Windows 11 prefers the documented DWM API; Windows 10 1809+ uses the `SetWindowCompositionAttribute` compatibility path. No screen-capture emulation is used.

## Known limitations

- Built-in windows do not share cookies with the system browser, so each console needs one login inside the app (the session then persists).
- Cross-site links in built-in windows send only `http(s)` URLs to the system browser; `file:`, custom URI schemes and other protocols are refused so a console page cannot launch local protocol handlers.
- Platform icons depend on runtime favicon fetching and may fail or change when a site redesigns; use "Choose a local image…" for a stable result.
- The Windows native-window coupling to `go-webview2` is confined to `newChromium()` in `internal/browser/browser_windows.go`; Linux pins the `webkit2gtk-4.0` pkg-config name.
- Fullscreen quieting relies on system state detection: Windows uses `SHQueryUserNotificationState` — states 3/4/6 always count as fullscreen or do-not-disturb, while state 2 counts only when the foreground window fills its display, has no caption and belongs to another process; on failure the same foreground check is used. Linux does not detect fullscreen yet. Real-device behaviour on Windows 10 still needs confirmation.
- Some newer interactions are covered by static / front-end checks only; real Linux hardware and OS-level glass composition still need local confirmation — see [TODO.md](TODO.md).

## Non-goals

Full-disk scanning, auto-update, a plugin system, macOS, cloud sync, AI chat, and any account proxying or telemetry.

## Licence

MIT. See [LICENSE](LICENSE); contribution rules in [CONTRIBUTING.md](CONTRIBUTING.md); Chinese docs in [README.md](README.md).
