# 启航地 / qihang

> 一个 AI 工具统一工作台：左栏自动发现本机 AI 桌面应用并一键启动，右栏内置 32 家 AI 开放平台控制台，点击在无地址栏的应用内窗口打开。MIT 开源，从自用出发。

![工作台](docs/screenshots/01-workbench.png)

[![Go](https://img.shields.io/badge/Go-1.22%2B-00ADD8?logo=go)](https://go.dev) [![Wails](https://img.shields.io/badge/Wails-v2.10.2-00B3A4)](https://wails.io) [![Platform](https://img.shields.io/badge/platform-Windows%20%7C%20Linux-lightgrey)](#快速开始) [![License: MIT](https://img.shields.io/badge/license-MIT-green)](LICENSE)

[English](README.en.md) · [待办清单](TODO.md) · [贡献规范](CONTRIBUTING.md)

> 平台图标在运行时从各站公开 favicon 抓取并本地缓存，仓库不存放任何官方 logo；网络受限或站点改版时会回退为「品牌色 + 首字」占位。

---

## 功能一览

- **本机应用发现**：启动时扫描桌面 / 开始菜单快捷方式（Windows `.lnk`、Linux `.desktop`）与注册表 / 软件中心条目，自动识别 AI 应用，同源项合并成一块磁贴；支持拖入、隐藏、重命名、长按排序、右键换图标。漏扫的软件可在设置里加关键词即时重扫，无需重编译。
- **32 家开放平台**：覆盖国产、海外与创作类 AI 平台的**开发者控制台**，清单可在 `platforms.json` 增删、改 URL，改动即时生效。
- **无地址栏窗口**：点击磁贴即打开独立无边框 WebView 窗口，同站链接复用、跨站 / OAuth 转系统浏览器；顶栏常驻「↗ 在系统浏览器打开」作为逃生通道。
- **深浅外观 + 十档玻璃质感**：明暗随系统 / 手动切换，十档材质与 0.20–1.00 不透明度滑块即时预览；在 **Windows 11 22H2+** 上用系统 Acrylic 透出桌面，**Windows 10 1809+** 走兼容的系统模糊路径同样能透出桌面，玻璃档**采样窗口背后的实时内容并随窗口移动更新**；能力不足时自动降级为自包含的 CSS 磨砂（详见下方「玻璃与系统要求」）。迷你浮窗默认「液态玻璃」，其外观可独立于主窗口单独设置。
- **设置即取即用**：右下角抽屉收纳语言（中 / 英即时切换）、外观、发现规则、平台角标、配置导入导出、诊断复制等；配置原子写入、缺失自愈。
- **效率交互**：`Ctrl+K` 命令面板、全局热键（默认 `Alt+Space`）唤起 / 收起、开机自启、可置顶的自启迷你浮窗、窗口托盘。
- **全屏时保持安静**：全屏应用（游戏 / 视频）时默认不弹出迷你浮窗——启动时不会自动显示，从非全屏切入全屏时已打开的浮窗会自动关闭（全屏结束后不会自动弹回）；此时若由开机自启触发，主窗口也会在约 600ms 后隐藏，主动启动则照常显示。可在设置抽屉「启动」小节关闭。

![开放平台](docs/screenshots/02-platforms.png)
![设置抽屉](docs/screenshots/03-settings.png)

---

## ⚠️ 非官方关联声明

本项目与 OpenAI、Anthropic、Google、DeepSeek、火山引擎、阿里云、百度、智谱、月之暗面、MiniMax、科大讯飞、腾讯、零一万物、阶跃星辰等任何列出的平台**均无隶属、授权、背书或合作关系**。所有商标、产品名称与图标归各自所有者。仓库不存放官方 logo；内置浏览器只加载各平台公开控制台网页，不代理、不修改、不采集任何账号数据。

---

## 快速开始

```bash
git clone https://github.com/wkfywyc/qihang.git && cd qihang
./build.sh                     # go mod tidy → 安装 Wails CLI → wails build
```

或手动构建：

```bash
go mod tidy
go install github.com/wailsapp/wails/v2/cmd/wails@v2.10.2
wails build -platform windows/amd64 -o qihang.exe   # Windows
wails build -platform linux/amd64  -o qihang        # Linux
```

产物在 `build/bin/`，为单文件可执行程序。

**环境要求**

| 平台 | 要求 |
| --- | --- |
| Windows 10/11 x64 | WebView2 Runtime（一般随 Edge 预装）、Go 1.22.x、Wails CLI |
| Ubuntu 22.04+ x64 | `sudo apt install libgtk-3-dev libwebkit2gtk-4.0-dev librsvg2-bin` |

> **Go 版本**：Wails v2.10.2 的绑定生成器与 Go 1.23+ 不兼容（实测报 `internal error: package ... without types was imported from ...`）。请用 Go 1.22.x；本机为新版 Go 时可用 `GOTOOLCHAIN=go1.22.12 wails build ...` 自动切换。`proxy.golang.org` 不通时用 `GOPROXY=https://goproxy.cn,direct`。Ubuntu 24.04 只有 `webkit2gtk-4.1`，需建一个 `webkit2gtk-4.0.pc` 别名（CI 已自动处理，见 `.github/workflows/build.yml`）。

静态自校验（无需 Go 工具链）与 Go 单元测试：

```bash
python3 build/check.py
go test ./...
```

---

## 技术栈与架构

| 项 | 实现 |
| --- | --- |
| 语言 / 框架 | Go 1.22+ / Wails v2.10.2（不用 Electron / Tauri / Fyne） |
| 平台 | Windows 10/11 x64（WebView2）、Ubuntu 22.04+ x64（WebKitGTK） |
| 前端 | 纯 HTML + CSS Grid，零 UI 框架、零构建步骤，随 `//go:embed` 打包 |
| 平台代码 | `//go:build windows` / `//go:build linux` 构建标签隔离，无裸 `GOOS` 分支 |
| i18n | `internal/i18n/locales/*.json` embed，文案走 `t(key)`，中英切换即时生效 |
| 数据 | `<AppDataDir>/qihang/` 下 JSON 原子读写 + 自愈；单实例锁由 Wails `SingleInstanceLock` 提供 |

### 关于多窗口的架构取舍

Wails v2 官方只支持单窗口（多窗口是 v3 的核心特性），与「点磁贴弹独立窗口」存在硬冲突。本工程的解法：

- **主工作台** = 那个唯一的 Wails v2 窗口（无边框、自绘 32px 顶栏）。
- **平台窗口 / 迷你浮窗** = 同进程内由原生层创建的 WebView 窗口：Windows 用 Win32 `WS_POPUP` + WebView2 控制器，Linux 用 `gtk_window_set_decorated(FALSE)` + `WebKitWebView`。**没有地址栏、不用 iframe**。
- Wails v2 只向主窗口注入 `window.go` 绑定，原生窗口通过 `internal/browser/float_server.go` 的 `127.0.0.1` 随机端口回环服务（只读、仅本机）取得同一份内嵌前端与 JSON 接口。

即：**主界面是 Wails v2，其余窗口复用 Wails 同款 WebView 后端**。若日后放宽到 Wails v3，只需替换 `internal/browser`。

---

## 使用说明

- **状态栏**：`[应用 n 项 · 平台 n 家] [☾/☀] [⌕] [窗口 n] [⚙]`。☾/☀ 直接切明暗；⌕ / `Ctrl+K` 打开命令面板同时搜两栏；窗口 n 统一管理已开窗口。
- **⚙ 设置抽屉**：不切走当前 Tab，`Esc` 或 `Ctrl+,` 唤起。内含语言、十档材质与不透明度、命中依据、平台角标、发现规则、开机自启、全局热键、全屏静默、自启浮窗、配置导入导出、诊断信息等。
- **磁贴操作**：长按约 420ms 拖动排序；右键自定义图标（官方 favicon / 本地图片 / 恢复品牌色）；本机应用可隐藏、手动项可删除。
- **命令行**：`--open <id>` 冷启动直达某平台；`--toggle` / `--show` / `--hide` 经单实例锁转发给已运行实例，供桌面环境绑定全局快捷键（Linux 的等价唤起链路）。

### 数据与目录

```
<AppDataDir>/qihang/            # Win: %AppData%  Linux: $XDG_CONFIG_HOME 或 ~/.config
├── config.json                语言 / 外观 / 手动项 / 隐藏 / 重命名 / 关键词 / 图标 / 排序
├── platforms.json             32 家平台清单（可编辑）
├── scan_cache.json            上次扫描结果（秒开）
├── icons/apps/  icons/favicon/   图标缓存
├── webview/                   平台窗口共享用户数据（登录态）
└── webview-main/              Windows 主窗口用户数据
```

源码结构：`main.go` / `app*.go` 为入口与绑定，`internal/{model,store,i18n,platforms,icon,discover,launch,browser,autostart,hotkey}` 为各子系统，`frontend/dist/` 为纯静态前端，`build/` 为打包与静态校验脚本。

---

## CI 与发布

推送 `v*` tag 触发双平台构建，产物自动挂到 GitHub Release：

| job | 环境 | 产物 |
| --- | --- | --- |
| `static-check` | ubuntu-latest | 零依赖静态校验（PR 只跑此项） |
| `build-windows` | windows-latest | `qihang.exe` + Inno Setup 安装包 |
| `build-linux` | ubuntu-latest | 单文件 `qihang` + AppImage + `.deb` |

Windows 构建 job 在打包前执行完整 `go test ./...`，Linux job 执行 `go test ./internal/...`（无显示器环境不触发 GDK 查询）。

仓库根目录的 `qihang.exe` 是随仓库提交的预编译二进制（`.gitignore` 用显式 `!/qihang.exe` 例外保留，其余 `*.exe` 被忽略）；`/build/bin/` 与 `/build/dist/` 下的产物不入库，由本地构建或 Actions 产出。

## 玻璃效果与系统要求

玻璃能否"透出并跟踪窗口背后的实时内容"完全取决于操作系统，这是 Windows 官方 API 的能力边界，不是应用 bug：

| 环境 | 效果 |
| --- | --- |
| **Windows 11 22H2+（内部版本 ≥ 22621）** | 用系统 **Acrylic** 背板，采样窗口背后内容并随窗口移动更新；窗口失焦、节电模式、关闭系统"透明效果"时按系统策略回退为纯色。 |
| **Windows 10 1809+（内部版本 ≥ 17763）** | 通过 `SetWindowCompositionAttribute` 启用系统级透明模糊（主窗口由 Wails 启用 `ACCENT_ENABLE_BLURBEHIND`，原生浮窗启用 `ACCENT_ENABLE_ACRYLICBLURBEHIND`），可透出桌面并随窗口移动更新。更低版本自动降级为自包含的 CSS 磨砂。 |
| **Linux** | 无系统级材质 API，始终走 CSS 磨砂；原生窗口在有 rgba visual 时可透出桌面。 |

判断依据为运行时能力探测（`BackdropCapable()`：Windows 读注册表 `CurrentBuild` 并探测系统 API，Linux 查 rgba visual），抽屉「关于 / 诊断」里可见合成状态。Win11 优先走官方 DWM API，Win10 1809+ 兼容路径使用 `SetWindowCompositionAttribute`，不使用抓屏模拟。

## 已知限制

- 内置窗口与系统浏览器 Cookie 不互通，各平台需在内置窗口重新登录一次（之后保持）。
- 内置窗口里的跨站链接只把 `http(s)` 地址送往系统浏览器；`file:`、自定义 URI 等其它协议会被拒绝，避免误触本机协议处理器。
- 平台图标依赖运行时抓取 favicon，可能失败或随站点改版变化；要稳定可用「从本地图片选择…」。
- Windows 原生窗口层与 `go-webview2` 的耦合集中在 `internal/browser/browser_windows.go` 的 `newChromium()` 一个函数；Linux 固定 `webkit2gtk-4.0` 的 pkg-config 名。
- 全屏静默依赖系统状态检测：Windows 用 `SHQueryUserNotificationState`——状态 3/4/6 无条件视为全屏或勿扰，状态 2 需前景窗口铺满所在显示器、样式不含标题栏且非本进程才算，调用失败时回退到同一前景判断；Linux 暂不判断全屏；Win10 实机表现仍待确认。
- 部分新交互已通过静态与前端级验证，Linux 实机与系统级透明合成仍待本机确认，详见 [TODO.md](TODO.md)。

## 非目标

全盘磁盘扫描、自动更新、插件系统、macOS、云同步、AI 聊天、任何账号代理或数据上报。

## 许可

MIT。见 [LICENSE](LICENSE)；贡献规则见 [CONTRIBUTING.md](CONTRIBUTING.md)；英文说明见 [README.en.md](README.en.md)。
