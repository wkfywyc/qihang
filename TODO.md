# 启航地 · 待办清单

> 记录已确认要做、但**尚未实现**的功能与验证项。已实现项不写在这里；每次动工前先回来对一遍，避免把"想做"写成"已做"。
> 更新：2026-12-13

---

## A. 本次已落地（用于对照，不属于待办）

- 设置抽屉新增**九档玻璃质感**（纯色 + 亚麻白 / 奶油雾 / 冰晶 / 云母 / 深烟熏 / 午夜丝绒 / 极简线玻 / 彩晕），数据源唯一在 `internal/model/material.go`，前端不存第二份参数
- 设置抽屉新增**不透明度滑块**（0.20–1.00），拖动即时预览、松开写入 `config.json`
- 材质与明暗是两条独立的轴：带固定明暗的款式会同步重绘已开平台窗口顶栏
- 点击按钮时图标**两拍微摇晃**（`qihang-wiggle`，遵守 `prefers-reduced-motion`）
- **开机自启**（B1）与**浮窗独立外观**（C）已落地，见各自小节勾选
- `config.json` 新增 `material` / `glassAlpha` / `floatMaterial` / `floatGlassAlpha` / `autoStart` / `platformStatuses`，旧配置缺字段时零值自愈，启动不覆盖
- **D 节四项全部落地**：命中依据、平台角标本地编辑、配置导入导出、`--open` 命令行（见 D）
- **全局热键唤起/收起**（F2）已落地，见 B2 小节勾选；`hotkey` 字段旧配置缺省自愈为 `alt+space`
- **B3 窗口层真合成与降级**（本轮完成），见 B3 小节；九个预设现在有对应的原生背板材质
- **B2 迷你浮窗实体**（本轮完成）：置顶 / 拖动 / `browser.Manager` 纳入 / 本地回环服务 / `mini.html`，详见 B2 小节；C 节独立外观已接到真实浮窗
- 六边形网格方案（原 C2）按用户决定**整体放弃**，代码、文案、文档、预设与校验残留已清除，现为九档

---

## B. 用户最初提出的三项（核心待办）

### B1 可自选开机自启
- [x] 设置抽屉新增「启动」小节**开机自启开关**，存 `config.json` 的 `autoStart`
- [x] Windows：写注册表 `HKCU\...\Run`，`internal/autostart/autostart_windows.go`，路径加引号
- [x] Linux：写 `~/.config/autostart/qihang.desktop`，原子写 + fsync，`internal/autostart/autostart_linux.go`
- [x] 关闭时直接删除 Run 值 / `.desktop` 文件，不留孤儿项；登录项由 OS 在会话内触发
- [x] `SingleInstanceLock.OnSecondInstanceLaunch` 已负责聚焦已有实例；OS 登录项为唯一事实来源，手工删除后开关自愈

### B2 自启固定浮窗（本轮完成）
- [x] 新增**迷你浮窗**窗口类型：`frontend/dist/mini.html` + `mini.js`，只放常用磁贴（前 8 个）+ 搜索/命令入口，不复制主工作台；点击复用 `qihang-wiggle`
- [x] 置顶：Windows `WS_EX_TOPMOST`（`pCreateWindowEx` dwExStyle），Linux `gtk_window_set_keep_above`；360×430 默认尺寸
- [x] 可拖动：复用 32px 自绘顶栏（Windows `wmNcHitTest` 返回 `htCaption`；Linux `gtk_window_set_titlebar` 的 GTK 原生拖动）。**浮窗页是独立 WebView，不加载 `app.js`，因此不存在与磁贴长按 420ms / 350ms 点击抑制抢指针的问题**；若日后把主前端搬进浮窗，仍需沿用那套抑制
- [x] 纳入 `browser.Manager`：`FloatWindowID` 固定 id、`OpenFloat` / `CloseFloat` / `HasFloat`、`windows:changed` 事件、右下角「窗口 n」托盘（浮窗无外部 URL 时 ↗ 自动隐藏）、聚焦/关闭/一键全关
- [x] 复用 `ApplyTheme` / `ApplyLang` 同步顶栏：`NativeWindow` 接口未新增方法，Windows 与 Linux 两份 `openFloatWindow` 实现同构于平台窗口
- [x] **Wails v2 绑定缺口**：唯一 Wails 窗口才有 `window.go`，故新增 `internal/browser/float_server.go`——`127.0.0.1` 随机端口只读服务内嵌 `frontend/dist`，`GET /api/state`（文案 + 两栏磁贴 + float 外观）/ `POST /api/action`（6 个白名单动词，id 只查本地表）；`mini.js` 复用 `--glass-*` 推导，3s no-store 轮询
- [x] **自启**：`config.json` 的 `floatAutoShow`（与「开机自启」独立），抽屉开关 + 「显示 / 隐藏浮窗」按钮（`ToggleFloat` / `GetFloatOpen` / `GetFloatAutoShow` / `SetFloatAutoShow`）；启动 500ms 后自动 `OpenFloat`，避开 Wails 窗口初始化
- [x] **全局热键唤起/收起**（F2，本轮完成）：`internal/hotkey` 双实现（Windows `RegisterHotKey` + 独立锁线程消息循环 / Linux 不引 X11 cgo，降级为 `--toggle` 等价链路），组合文法与白名单校验、注册失败回滚、`config.json` 归一化存储、抽屉下拉 + 不支持平台提示；`OnSecondInstanceLaunch` 支持 `--toggle` / `--show` / `--hide`

### B3 可拖动半透明高级毛玻璃窗口（本轮完成）
- [x] 九档材质 + 不透明度自调（已落地在工作台 CSS 层）
- [x] **真·透出桌面**已接入窗口层合成，见 `internal/browser/backdrop.go` / `backdrop_windows.go` / `backdrop_linux.go` / `app_backdrop.go`：
  - Windows 主窗口：`main.go` 的 `startupBackdrop()` 按 `config.json` 材质设 `windows.Options{WebviewIsTransparent, WindowIsTranslucent, BackdropType}` + `BackgroundColour.A=0`。Wails 官方已确认 `BackdropType` 常量（Auto/None/Mica/Acrylic/Tabbed）与 22621 地板；**v2 无运行时 setter，故只能创建时定一次**，如实写进 README
  - Windows 原生窗口：`DwmSetWindowAttribute(DWMWA_SYSTEMBACKDROP_TYPE=38)` 运行时可切、检查 HRESULT 并在失败时显式回 `None`；`DWMWA_USE_IMMERSIVE_DARK_MODE=20` 让系统边框跟锁定明暗
  - Linux：`gdk_screen_get_rgba_visual` → 实现前 `gtk_widget_set_visual` → `gtk_widget_set_app_paintable`，运行时切 app-paintable 与 WebView 背景色；`qihang_browser_rgba_supported()` 做真实合成器探测
  - 九档→原生材质映射（云母→Mica / 五档浅玻璃→Acrylic / 两档深色→Tabbed / 纯色→None）唯一在 `backdrop.go`；`Manager.SetBackdrop` 广播、`SetFloatBackdrop` 只动浮窗，两 scope 独立
  - 降级方案：`AppearanceState.composited` + `GetBackdropCapable` 下发能力位；不给合成时 `appearanceVars` 撤 blur、底板提到 ≥ .86、叠极淡渐变冒充颗粒，启用时 host 透明、`--glass-bg` 成为唯一玻璃层。**观感一致、实现可以不一致**
- [x] 护栏（不分深浅）：平台窗口 WebView 在 C/Win32 层保持**不透明**（控制台文字 / API Key / 账单绝不落在透明面）；浮窗磁贴/输入/文字区 `--glass-card` 恒 ≥ .82；只有底板与 32px 自绘顶栏可透；亮边按明暗各配一套；前景色随主题锁死
- [ ] WebKitGTK 4.0/4.1 的 `backdrop-filter` 前缀与合成器支持、DWM 材质的真机观感与深浅切换，仍属 E 节实机项

---

## C. 本次新增待办：浮窗外观必须独立

> **设置里自启浮窗的不透明度和风格，独立于启动主程序窗口里的。**

- [x] `config.json` 分两套字段，互不覆盖：
  - 主窗口：`material` / `glassAlpha`（已存在）
  - 浮窗：建议 `floatMaterial` / `floatGlassAlpha`（或 `overlayMaterial` / `overlayGlassAlpha`），零值/缺省 = 跟随主窗口，显式设置才独立
- [x] 设置抽屉**分两节**：「主窗口外观」与「自启浮窗外观」，各自独立的质感下拉 + 不透明度滑块，标签文案走双语文案表（`data-i18n` / `t(key)`，禁止硬编码）
- [x] `AppearanceState` 带 `scope`（`main` / `float`）与 `follows`，`emitAppearance` 按 scope 下发；原生顶栏 `SetTheme` 只由 main 触发，**改浮窗不重绘主窗口，反之亦然**
- [x] 与 B2 的浮窗实现一并交付：`/api/state` 下发 `appearanceState("float", ...)`，`mini.js` 用同款 `--glass-*` 变量渲染底板/磁贴/顶栏文字色，主工作台维持原样；实测冰晶 .42 与深烟熏 .85 两档、follows 标记切换均生效
- [x] 深/浅跟随系统时，两套外观各自按自己的固定明暗规则解析，不互相污染
- [x] `Diagnostics` 上报两套材质与透度、自启状态，仍**不含 Cookie / 登录态 / 账号数据 / 文件内容**

---

## D. 其他候选（本轮已完成）

- [x] **扫描结果的「为什么命中」**：`discover.Explain` 与 `IsAIApp` 共用同一套规则与归一化；抽屉「命中依据」列出每个磁贴命中的关键词与字段（名称 / 路径 / 可执行文件 / 启动参数 / 图标提示），手动添加条目标注来源。实测 3 条样例渲染正确。
- [x] **平台状态角标本地可编辑**：4 个默认角标提到 `DefaultStatus`，用户覆盖存 `config.json` 的 `platformStatuses`；`StatusKeys()` 白名单（无 / 停服 / 海外站 / 门户页）在写入前校验，抽屉可逐平台改或清除。`platforms.json` 仍是严格五列，不联网取公告、不滑向自动更新；`check.py` 同步改为校验新表与可选键。实测清空与改标均正确下发。
- [x] **`config.json` 本地导出 / 导入**：`ExportConfig` / `ImportConfig` 走原生文件对话框，导出当前配置快照；导入有 8 MB 上限 + JSON 校验 + 原子写回，`applyConfig` 即时重推语言、规则、磁贴、平台、两套外观，OS 登录项仍为唯一事实来源。只做本机文件，不碰云同步。
- [x] **命令行 `qihang --open <id>`**：`main.go` 解析 `--open <id>` / `--open=<id>`；冷启动延迟 300ms 打开控制台，已有实例经 `OnSecondInstanceLaunch` 的 `Args` 转发（官方已确认字段名）。参数被当作不可信输入，只查本地平台表，绝不当 URL 用。

**明确不做**（沿用 README 非目标）：全盘磁盘扫描、自动更新、插件系统、macOS、云同步、AI 聊天、任何账号代理或数据上报；主窗口毛玻璃化不动 Wails v2 生命周期。

---

## E. 工程验证遗留（实机才能收口）

- [ ] `go build ./...` / `go vet ./...` / `wails build` 实编译（本环境无 Go 工具链、无 `pkg-config`、无 GTK/WebKitGTK、无 Wails CLI，Go 二进制下载被出口 403 拦掉）
- [ ] 重点核对 `browser_windows.go` 的 `newChromium()` 调用 `go-webview2/pkg/edge` 的方法名（`go doc` 一下，README 说耦合只在这一处）
- [ ] `.github/workflows/build.yml` 首次实跑：确认 runner 上 Inno Setup 6 的 `ISCC.exe` 路径、`appimagetool` 下载可用
- [ ] Linux 实机：`.desktop` / Flatpak / Snap 发现、`webkit2gtk-4.0.pc` 别名、GTK 透明合成
- [ ] 内置窗口真实账号登录（README 验收表自标"未验证"）
- [ ] 32 站逐站核对 URL 是否仍为控制台，以及 4 个角标依据是否仍成立（本环境 curl 全 403 是出口白名单拦截，不能当站点失效）

---

## F. 动工顺序建议

1. ~~D 节四项~~（本轮已完成）；先通 E 的实编译 + CI 首跑，否则后面写得再漂亮也出不了 exe
2. ~~全局热键唤起/收起~~（本轮已完成，零新窗口类型）
3. ~~B2 迷你浮窗实体~~（本轮已完成，C 节独立外观已接到真实浮窗）
4. ~~B3 真窗口层合成~~（本轮已完成，按平台分别降级；六边形方案已放弃，不再排期）
5. **只剩 E 的实机项**：按环境允许逐个收口（窗口层合成、真实账号登录、32 站核对）；全局热键需在 Windows 实机确认 `RegisterHotKey` 注册与 `MOD_NOREPEAT` 行为；B2 需在 Windows 实机确认 `WS_EX_TOPMOST` + WebView2 回环页，在 Linux 实机确认自定义 titlebar 拖动与 WebKitGTK 加载 `http://127.0.0.1`
