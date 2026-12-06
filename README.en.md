# Qihang / 启航地

> A unified workbench for AI tools. The left column discovers local AI desktop apps and launches them (shortcuts and registry entries for the same install directory are merged into one tile); the right column ships 32 AI developer consoles that open in **frameless, address-bar-free in-app windows**. MIT licensed — born from personal use, issues and PRs welcome.

![Workbench](docs/screenshots/01-workbench.png)
![Platforms](docs/screenshots/02-platforms.png)
![Settings drawer](docs/screenshots/03-settings.png)

> Real screenshots captured on Windows 10/11 with WebView2. Platform favicons are fetched at runtime and cached locally — the repo stores no official logos; a brand-colour tile is used when a fetch fails.

---

## ⚠️ Non-affiliation disclaimer

This project is **not affiliated with, endorsed by, or authorised by** any listed platform (OpenAI, Anthropic, Google, DeepSeek, Volcengine, Alibaba Cloud, Baidu, Zhipu, Moonshot, MiniMax, iFlytek, Tencent, 01.AI, StepFun, etc.). All trademarks, product names and icons belong to their respective owners. The repository stores **no official logos**: platform favicons are fetched at runtime and cached locally, with a brand-colour initial tile as fallback. The built-in browser simply loads public console pages; it does not proxy, modify, or collect account data.

**Right-click a tile → "Custom icon…" opens a small dialog that repeats this notice in fine print**, clarifying that the "official site icon" is a public resource fetched at runtime (or an image you supplied) and implies no affiliation.

---

## Stack and architecture

| Item | Implementation |
| --- | --- |
| Language / framework | Go 1.22+ / Wails v2.10.2 (no Electron / Tauri / Fyne) |
| Platforms | Windows 10/11 x64 (WebView2), Ubuntu 22.04+ x64 (WebKitGTK) |
| Frontend | Plain HTML + CSS Grid tiles, no UI framework, no build step |
| Platform code | `//go:build windows` / `//go:build linux`, no bare `GOOS` branches |
| i18n | Embedded `internal/i18n/locales/*.json`; every string goes through `t(key)`; switching applies instantly |
| Data | Atomic JSON + self-healing under `<AppDataDir>/qihang/`; single-instance lock via Wails `SingleInstanceLock` |

### The one architectural compromise you should know about

**Wails v2 officially supports exactly one window per application** (the official v2→v3 migration guide states that multi-window is a v3 core feature). That conflicts with "click a tile → open a separate frameless WebView window". This project resolves it as follows:

- **The workbench** is that single Wails v2 window (frameless, self-drawn 32px title bar, two columns, settings drawer, file drop).
- **F4 platform windows** are independent native WebView windows in the same process — frameless, 32px self-drawn bar (title + minimise/close + ↗ Open in system browser), **no address bar, no iframe**:
  - Windows: a Win32 `WS_POPUP` window whose child HWND hosts a WebView2 controller from `go-webview2/pkg/edge`;
  - Linux: `gtk_window_set_decorated(FALSE)` + a 32px `GtkBox` bar + `WebKitWebView` with an explicit `WebKitWebsiteDataManager`.

So: **the main UI is Wails v2; the platform windows use the same WebView backends that Wails v2 itself uses, created natively.** This is the only way to satisfy both "Wails v2" and "multiple windows". If the constraint is ever relaxed to Wails v3, `internal/browser` can be swapped for `app.Window.New()` without touching anything else.

---

## Quick start

```bash
git clone <your-repo-url> qihang && cd qihang
./build.sh                     # go mod tidy -> install Wails CLI -> wails build
```

Manual equivalent:

```bash
go mod tidy                   # go.sum is committed; only needed after dependency changes
go install github.com/wailsapp/wails/v2/cmd/wails@v2.10.2
wails build -platform windows/amd64 -o qihang.exe   # Windows
wails build -platform linux/amd64  -o qihang        # Linux
```

> **Go version**: Wails v2.10.2's binding generator is incompatible with Go 1.23+ (tested with 1.27) and fails with `internal error: package ... without types was imported from ...`. Use Go 1.22.x, or run `GOTOOLCHAIN=go1.22.12 wails build ...` to switch automatically. If `proxy.golang.org` is unreachable, use `GOPROXY=https://goproxy.cn,direct`.

**System dependencies**

- Windows 10/11 x64: WebView2 Runtime (normally shipped with Edge); Go 1.22+ and the Wails CLI to build.
- Ubuntu 22.04: `sudo apt install libgtk-3-dev libwebkit2gtk-4.0-dev librsvg2-bin` (SVG rasterisation).
- Ubuntu 24.04 ships only `webkit2gtk-4.1`: CI generates a `webkit2gtk-4.0.pc` alias (see `.github/workflows/build.yml`); do the same locally.

Output: `build/bin/qihang.exe` / `build/bin/qihang` — **single-file executables**. The Linux binary still links dynamically against system GTK/WebKitGTK, as all Wails apps do.

Static self-check (no Go toolchain needed):

```bash
python3 build/check.py
```

---

## Layout and interactions

### Bottom-right: a settings drawer, not a tab

The top bar carries only the two primary tasks, "① Local apps" and "② AI platforms". Settings are low-frequency and live in the **status bar's right-hand action strip**:

```
[status text]              [n apps · n platforms]  [☾/☀] [⌕] [Windows n] [⚙]
```

- **⚙** opens a right-hand drawer without switching the active tab; `Esc` or the overlay closes it (`Ctrl+,` also opens it).
- **☾ / ☀** toggles dark / light on the spot, no drawer needed.
- **⌕ / Ctrl+K** opens the command palette, searching both columns; ↑↓ to select, Enter to launch/open.
- **Windows n** lists the frameless platform windows currently open, with per-row focus / close / open-in-system-browser, plus Close all. This makes the "too many address-bar-free windows" cost visible instead of implicit.

### Dark / light appearance

`Follow system` / `Dark` / `Light`, persisted in `config.json`, **applied instantly with no restart**. "Follow system" listens to `matchMedia('(prefers-color-scheme: dark)')`. A switch does not just swap CSS variables in the workbench: **already-open platform windows re-skin their self-drawn bars too** (Windows repaints the GDI bar via `InvalidateRect` and fixes the near-black text on the dark bar; Linux re-applies `override_background_color` / foreground on the GTK main thread through `g_idle_add`). A language switch likewise recomputes the window title and all three bar button labels.

### Long-press tile reordering (Windows 10 Start feel)

Hold a tile for ~420 ms to lift it: `position: fixed` follows the pointer at 1.07× scale with a slight tilt and shadow; a dashed placeholder holds its slot; neighbours slide aside with a FLIP transition; releasing commits the whole group's order to `config.json`. **Drag stays inside its own grid**, so a platform tile can never land in another category; the "+" tile is excluded; a 350 ms click-suppression window prevents an accidental launch on release.

### Right-click → Custom icon

Every tile's context menu has "Custom icon…". The dialog offers:

| Option | Behaviour |
| --- | --- |
| **Use the official site icon** / **Re-extract icon from the app** | Platforms: fetch the site's public favicon at runtime and cache it locally (network required, no logo ships in the repo). Local apps: force a fresh extraction from the `.lnk` target or the `.desktop` `Icon` field, offline |
| **Choose a local image…** | Native file picker, PNG/JPG/GIF/WEBP/SVG/ICO/BMP, ≤512 KB, stored as a data URL in `config.json` |
| **Reset to colour initial** | Drop the override and re-derive the default icon in the background |

A user-chosen icon always wins: icon backfill, favicon fetching and "refresh all icons" all skip it. A **fine-print non-affiliation notice** is permanently shown at the bottom of the dialog.

### What else is in the drawer

- **Appearance & language**: `zh-CN` / `en` (empty = follow system, still follows after a restart), the three appearance modes, and the instant-apply note.
- **Local app discovery rules**: last scan duration, hit count and per-source breakdown; add/remove user keywords and **rescan immediately without rebuilding**; built-in vs custom rule counts.
- **Data & maintenance**: open data folder, refresh all platform icons, restore default `platforms.json`, **copy diagnostics** (version / Go / Wails / OS / language / appearance / data dirs / app & platform counts / open windows / hidden count / source breakdown / last scan time — **no cookies, login state or account data**).
- **About**: version, runtime versions, and two non-affiliation notices.

---

## Features

### F1 Local app discovery (runs at startup, then cached)

| Windows | Linux |
| --- | --- |
| ① user + public Desktop `.lnk` | ① `/usr/share/applications`, `/usr/local/share/applications` |
| ② user + global Start Menu `.lnk` | ② `~/.local/share/applications`, `XDG_DATA_DIRS` |
| ③ `Uninstall` registry keys as fallback | ③ Flatpak / Snap export directories |
| COM `IShellLinkW` primary, `WScript.Shell` fallback | `Name` / `Name[zh_CN]` / `Exec` / `Icon` / `NoDisplay` / `Hidden` |
| `PrivateExtractIconsW` asks for 256×256, falls back to `ExtractIconEx` / `SHGetFileInfo` | freedesktop `hicolor` / `pixmap` lookup, SVG via `rsvg-convert` |

The rule library is `Keywords` in `internal/discover/discover.go` (case-insensitive substring match against name / target path / Exec / description). **Bare `gpt` / `agent` / `cherry` / `ai studio` were removed** because they matched far more unrelated products than real ones; official full names are used instead, including `ZCode`, `AutoClaw`, `Step Code`, `Qianfan CLI` and `Hy AI Studio` taken from the vendors' own public pages. A missed app can be fixed by **adding one keyword in the settings drawer** — no Go edit, no rebuild.

Icon extraction uses a **worker pool capped at 8**; the first paint shows cached names immediately and fills icons asynchronously, so the 3-second target holds and high-DPI tiles stay crisp.

**Drop / manual add**: dragging a `.lnk` (Windows) or `.desktop` (Linux) onto the window persists it into `config.json` → `manualApps`, surviving restarts. "＋ Add manually" does the same via a file picker. Scanned items can be hidden, manual items deleted; either can be renamed, given a custom icon, or reordered by long press.

### F3 AI platform column

`platforms.json` uses exactly `{id, nameKey, url, color, category}`; entries can be added, removed, or given custom URLs. The runtime copy lives at `<AppDataDir>/platforms.json`; edit it and click "↻ Reload platforms" — no restart. Deleting it by hand is healed from the embedded default on the next start.

32 built-in consoles, all **developer consoles rather than consumer homepages**:

- **China (11)**: DeepSeek, Volcengine Ark, Alibaba Bailian, Baidu Qianfan, Zhipu BigModel, Moonshot Kimi, MiniMax, iFlytek, Tencent Hunyuan, 01.AI / Yi, StepFun
- **Global (14)**: OpenAI, Anthropic, Google AI Studio, Gemini API, Azure OpenAI, Mistral, xAI, Cohere, Perplexity, Groq, Together AI, Fireworks AI, Replicate, Hugging Face
- **Creative / media (7)**: Stability AI, ElevenLabs, Suno, Runway, Midjourney, Character.AI, Poe

**Runtime status badges** (derived at runtime so the five `platforms.json` columns stay untouched; badge text is i18n):

| Platform | Badge | Basis |
| --- | --- | --- |
| 01.AI / Yi | Sunset | Official notice: model experience / API calls / top-ups stopped on 2026-09-03 24:00; login and billing remain; refund window open until 2026-12-03 24:00. **Billing and refunds only — do not treat as a live API platform** |
| StepFun | Overseas site | The open-platform page recommends `platform.stepfun.ai` (the page itself has API Key, Quick start, Step Code, AI Studio) |
| Zhipu BigModel | Portal | `bigmodel.cn` is a portal: models / docs / pricing / Coding Plan / a "Console" entry, plus official Agent tools ZCode and AutoClaw |
| Tencent Hunyuan | Portal | `hunyuan.tencent.com` is a research/model portal whose footer lists Hy AI Studio, WorkBuddy, Yuanbao and ima |

Other notes, checked against the actual pages:

- **Alibaba Bailian** `bailian.console.aliyun.com` is literally titled "Bailian Console" and contains API Key, Token Plan, free quota and app management — a genuine console.
- **Baidu Qianfan** is a portal with "Open console", API Key, Qianfan CLI and Token Plan; **Volcengine Ark** is the console home (model availability notices); **iFlytek / MiniMax** open straight into console login pages (MiniMax redirects by region); **DeepSeek / Kimi** are open-platform console/home pages.
- **Suno / Midjourney / Character.AI / Poe** have no independent developer API console; their official entry points are used, which is a deliberate deviation from the "developer consoles only" rule.
- Icons: favicons fetched at runtime and cached; failure renders a brand-colour initial. Right-click lets you pick a local image or re-fetch the official icon.

### F4 Built-in browser windows

- Clicking a tile focuses an existing window or creates a new one; same-site links stay in the current window, cross-site / OAuth popups go to the system browser (Linux really hooks `create` and `decide-policy` `NEW_WINDOW_ACTION`; Windows uses go-webview2's internal `NewWindowRequested` policy plus an injected navigation guard, an equivalent implementation).
- A permanent **"↗ Open in system browser"** button is the escape hatch for login problems. The bar re-skins on every appearance / language switch.
- All platform windows share `<AppDataDir>/webview` as user data: one persistent cookie jar across consoles and restarts.
- The bottom-right "Windows n" tray manages open windows; the Go `Manager` emits `windows:changed` on create / destroy / close, so the frontend never polls.
- On Windows the Wails workbench uses `webview-main` to avoid clashing with that directory; on Linux the workbench uses WebKit's default cache (**Wails v2 has no `WebviewUserDataPath`; that feature request was closed in Feb 2026 without being merged**), while platform windows set it explicitly.

> Known cost: cookies are not shared with your system browser, so each console needs one login inside the built-in window (the session then persists).

### F5 Settings

Everything lives in the bottom-right drawer. Language, appearance and platform-file changes apply **instantly and completely, no restart**. Writes are atomic; startup never overwrites valid user data and only heals missing/corrupt files. An empty language / appearance preference really is stored as empty, so "follow system" survives a restart.

---

## Data layout

```
<AppDataDir>/qihang/
├── config.json        language / appearance / manual apps / hidden / renames / custom platforms
│                       / URL overrides / custom discovery keywords / custom icon data URLs
│                       / tile order for both columns
├── platforms.json     32 consoles (editable)
├── scan_cache.json    last discovery result (instant first paint)
├── icons/apps/        local app icon PNG cache
├── icons/favicon/     platform favicon cache
├── webview/           shared user data for platform windows
└── webview-main/      Windows workbench user data
```

`AppDataDir` is `%AppData%` on Windows and `$XDG_CONFIG_HOME` (or `~/.config`) on Linux.

CI has three jobs. `static-check` (ubuntu-latest) runs the dependency-free `python3 build/check.py` over JSON / i18n / bindings / build tags — **PRs run only this job**. On a `v*` tag or `workflow_dispatch`, both build jobs run after it (`needs: static-check`): `windows-latest` produces `qihang.exe` + an Inno Setup installer, `ubuntu-latest` produces the single `qihang` binary + AppImage + `.deb`. All build jobs run `go mod tidy` first to generate `go.sum`, and artifacts are attached to the GitHub Release.

---

## Acceptance criteria — honest status

| # | Criterion | Status |
| --- | --- | --- |
| 1 | `wails build` with zero errors on both OSes, single-file output | Windows build verified locally with Go 1.22.12 + Wails v2.10.2 (~9.6 MB exe); Linux is covered by CI |
| 2 | Windows first start <3s, crisp high-DPI icons | Implemented (cache-first + 256px icons + 8 workers + DPI awareness); needs a real machine |
| 3 | Linux first start <3s incl. Flatpak/Snap | Implemented (three directory tiers + field-code stripping); needs a real machine |
| 4 | Dropped `.lnk` / `.desktop` appear instantly and survive restarts | Implemented (Wails `OnFileDrop` + `config.json`) |
| 5 | Address-bar-free window; DeepSeek / Zhipu / Ark login tested | Window and URLs implemented; **"login tested" requires real accounts and a graphical session — not verified here** |
| 6 | zh/en switch instant, no hardcoded strings | Implemented (`data-i18n` + `t(key)` + `lang:changed` + two complete dictionaries + already-open native bars re-translated) |
| 7 | Valid JSON / self-heal after deletion / no second instance | Implemented (atomic writes + healing + `SingleInstanceLock`) |

New interactions: long-press reordering, `Ctrl+K` palette, window tray, in-drawer runtime rule editing, diagnostics copy, dark/light propagation to native bars, and right-click custom icons (including runtime official-icon fetch and the fine-print disclaimer). The Chinese UI, settings drawer and platform window were confirmed on Windows; the rest are implemented but not individually automated.

### Known differences

1. **No pre-built exe / AppImage is shipped.** Source + one-command script + CI are the deliverable; binaries come from your machine or Actions.
2. **Windows native coupling point**: `newChromium()` in `internal/browser/browser_windows.go` calls `NewChromium / DataPath / Embed / Init / Navigate / Resize` from `github.com/wailsapp/go-webview2/pkg/edge`. Different Wails tags may vendor a slightly different API; **all coupling is in that one function** — check `go doc .../pkg/edge` and adjust there.
3. **cgo pkg-config name** is fixed to `webkit2gtk-4.0` (Ubuntu 22.04 baseline); CI creates a 4.0→4.1 alias on 24.04. The C half now declares all four Go-exported functions explicitly, avoiding C99 implicit declarations.
4. **NewWindowRequested equivalence**: Linux hooks `create` + `decide-policy`; Windows relies on go-webview2's internal same-WebView policy plus an injected guard, with the permanent ↗ button as the deterministic cross-site/OAuth escape hatch. This differs in implementation layer from a direct COM event registration, and is called out explicitly.
5. **Static checks and compilation passed** (all JSON valid, both locale key sets identical at 190 keys, 32 unique 5-column platform ids with valid https URLs, 93 frontend + 37 Go i18n keys all resolved, all 29 frontend calls bound, build tags paired, brace balance on 22 Go files — see `build/check.py`); `go build ./...` and `go vet ./...` both pass.
6. **"Official site icon" is not a bundled asset**: the button fetches the vendor's public favicon at runtime (or re-reads the local app binary). It can fail (the current icon is kept and a status message shown) or change when the vendor redesigns. Use "Choose a local image…" for a stable result.

---

## Non-goals

Full-disk scanning, auto-update, plugin system, macOS, cloud sync, AI chat, account proxying, telemetry.

## Licence

MIT — see [LICENSE](LICENSE), [CONTRIBUTING.md](CONTRIBUTING.md), and the Chinese [README.md](README.md).
