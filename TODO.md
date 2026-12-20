# 启航地 · 待办清单

> 记录已确认要做、但**尚未实现**的功能与验证项。已实现项不写在这里；每次动工前先回来对一遍，避免把"想做"写成"已做"。
> 更新：2026-12-20

---

## A. 本次已落地（用于对照，不属于待办）

- 设置抽屉新增**十档玻璃质感**（纯色 + 亚麻白 / 奶油雾 / 冰晶 / **液态玻璃** / 云母 / 深烟熏 / 午夜丝绒 / 极简线玻 / 彩晕），数据源唯一在 `internal/model/material.go`，前端不存第二份参数
- **迷你浮窗默认「液态玻璃」**（`liquidGlass`，随系统明暗），外观可单独设置；`floatMaterial` 为空 = 默认液态玻璃，`__follow__` 才表示跟随主窗口。开机自启在主页面设置抽屉「启动」里自选（`autoStart`，写入系统登录项）；勾选「启动时显示迷你浮窗」则登录后同时显示浮窗
- 设置抽屉新增**不透明度滑块**（0.20–1.00），拖动即时预览、松开写入 `config.json`
- 材质与明暗是两条独立的轴：带固定明暗的款式会同步重绘已开平台窗口顶栏
- 点击按钮时图标**两拍微摇晃**（`qihang-wiggle`，遵守 `prefers-reduced-motion`）
- **开机自启**（B1）与**浮窗独立外观**（C）已落地，见各自小节勾选
- `config.json` 新增 `material` / `glassAlpha` / `floatMaterial` / `floatGlassAlpha` / `autoStart` / `platformStatuses`，旧配置缺字段时零值自愈，启动不覆盖
- **D 节四项全部落地**：命中依据、平台角标本地编辑、配置导入导出、`--open` 命令行（见 D）
- **全局热键唤起/收起**（F2）已落地，见 B2 小节勾选；`hotkey` 字段旧配置缺省自愈为 `alt+space`
- **B3 窗口层真合成与降级**（本轮完成），见 B3 小节；十个预设中除纯色（`solid`）外的九个磨砂档对应原生 Acrylic 背板材质
- **B2 迷你浮窗实体**（本轮完成）：置顶 / 可拖动 / 位置可设 / `browser.Manager` 纳入 / 本地回环服务 / `mini.html`，详见 B2 小节；C 节独立外观已接到真实浮窗
- 六边形网格方案（原 C2）按用户决定**整体放弃**，代码、文案、文档、预设与校验残留已清除，现为十档
- **上传前加固（2026-12-20）**：配置读取失败不再被当作损坏覆盖；回环服务增加 Host/Origin/`application/json` 校验与超时；外链仅允许 `http(s)`；导入配置归一化后落盘并立即重扫；切换材质不再把旧预设的解析透明度写成显式覆盖；前端弹窗/导入/语言切换状态与快捷键可访问性修复；新增配置、存储、回环服务、外链、热键、图标测试

---

## B. 用户最初提出的三项（核心待办）

### B1 可自选开机自启
- [x] 设置抽屉新增「启动」小节**开机自启开关**，存 `config.json` 的 `autoStart`
- [x] Windows：写注册表 `HKCU\...\Run`，`internal/autostart/autostart_windows.go`，路径加引号
- [x] Linux：写 `~/.config/autostart/qihang.desktop`，原子写 + fsync，`internal/autostart/autostart_linux.go`
- [x] 关闭时直接删除 Run 值 / `.desktop` 文件，不留孤儿项；登录项由 OS 在会话内触发
- [x] `SingleInstanceLock.OnSecondInstanceLaunch` 已负责聚焦已有实例；OS 登录项为唯一事实来源，手工删除后开关自愈

### B2 自启固定浮窗（本轮完成）
- [x] 新增**迷你浮窗**窗口类型：`frontend/dist/mini.html` + `mini.js`，只放四个启动按钮 + 右上角一个关闭按钮（没有搜索框，也没有「打开工作台 / 隐藏浮窗」底部按钮），不复制主工作台；点击反馈沿用 `qihang-wiggle`
- [x] 置顶：Windows `WS_EX_TOPMOST`（`pCreateWindowEx` dwExStyle），Linux `gtk_window_set_keep_above`；260×260 默认尺寸，不可缩放（Windows 不带 `wsThickFrame`；Linux `gtk_window_set_resizable(FALSE)`）
- [x] 可拖动（页面 pointer 拖动 → `moveFloat` → `MoveFloatBy`；抬起 `moveFloatEnd` 写回 `floatPos`）、无原生标题栏、不可缩放（Windows 的 `wmNcHitTest` 对浮窗直接返回 `htClient`，创建样式不带 `wsThickFrame`；Linux 不挂 GTK titlebar、`gtk_window_set_resizable(FALSE)`），WebView 铺满整个窗口；位置同时支持拖动与在设置抽屉「浮窗内容与位置」里输入 X/Y 坐标设置（`config.json` 新增 `floatPos`，`nil` = 主屏工作区右下角（边距 24），失败回退 880,120；保存后已打开的浮窗立即移动）。**浮窗页是独立 WebView，不加载 `app.js`，因此不存在与磁贴长按 420ms / 350ms 点击抑制抢指针的问题**；若日后把主前端搬进浮窗，仍需沿用那套抑制
- [x] 纳入 `browser.Manager`：`FloatWindowID` 固定 id、`OpenFloat` / `CloseFloat` / `HasFloat`、`windows:changed` 事件、右下角「窗口 n」托盘（浮窗无外部 URL 时 ↗ 自动隐藏）、聚焦/关闭/一键全关
- [x] 复用 `ApplyTheme` / `ApplyLang`（行为不变）：浮窗已无自绘顶栏，`ApplyTheme` 仍更新主题状态与 DWM 暗色模式、`ApplyLang` 仍更新窗口标题；Windows 与 Linux 两份 `openFloatWindow` 实现同构于平台窗口。本轮窗口层为浮窗新增 `NativeWindow` 接口方法 `Move(x, y int)`（Windows 用 `SetWindowPos`、Linux 用 `g_idle_add` + `gtk_window_move`），`Manager` 新增 `SetFloatPosition(x, y int)`、`MoveFloatBy(dx, dy int)`、`FloatPosition()` 与常量 `FloatWidth` / `FloatHeight`，`openFloatWindow` 签名新增 `x, y` 参数；默认位置由 `DefaultFloatPosition` 计算（Windows `floatpos_windows.go`、Linux `floatpos_linux.go` + `browser_linux_c.go` 的 `qihang_browser_work_area`）
- [x] **Wails v2 绑定缺口**：唯一 Wails 窗口才有 `window.go`，故新增 `internal/browser/float_server.go`——`127.0.0.1` 随机端口只读服务内嵌 `frontend/dist`，`GET /api/state`（文案 + `tiles`（至多 4 个）+ float 外观）/ `POST /api/action`（8 个白名单动词，含 `moveFloat` / `moveFloatEnd`，请求体带 `dx` / `dy`，id 只查本地表，要求同源 `application/json`）；`mini.js` 复用 `--glass-*` 推导，3s no-store 轮询。浮窗内容由用户自选（`config.json` 新增 `floatTiles`，最多 4 个；未选满按 本机应用 → 开放平台 自动补足），位置可拖动或输入坐标，新增绑定 `GetFloatTiles` / `SetFloatTiles` / `GetFloatPosition` / `SetFloatPosition`
- [x] **自启**：`config.json` 的 `floatAutoShow`（与「开机自启」独立），抽屉开关 + 「显示 / 隐藏浮窗」按钮（`ToggleFloat` / `GetFloatOpen` / `GetFloatAutoShow` / `SetFloatAutoShow`）；启动 500ms 后自动 `OpenFloat`，避开 Wails 窗口初始化（启动时处于全屏 / 勿扰则默认不自动打开，见 G 节）
- [x] **全局热键唤起/收起**（F2，本轮完成）：`internal/hotkey` 双实现（Windows `RegisterHotKey` + 独立锁线程消息循环 / Linux 不引 X11 cgo，降级为 `--toggle` 等价链路），组合文法与白名单校验、注册失败回滚、`config.json` 归一化存储、抽屉下拉 + 不支持平台提示；`OnSecondInstanceLaunch` 支持 `--toggle` / `--show` / `--hide`

### B3 可拖动半透明高级毛玻璃窗口（本轮完成）
- [x] 十档材质 + 不透明度自调（已落地在工作台 CSS 层）
- [x] **真·透出桌面**已接入窗口层合成，见 `internal/browser/backdrop.go` / `backdrop_windows.go` / `backdrop_linux.go` / `app_backdrop.go`：
  - Windows 主窗口：`main.go` 的 `startupBackdrop()` 按 `config.json` 材质设 `windows.Options{WebviewIsTransparent, WindowIsTranslucent, BackdropType}` + `BackgroundColour.A=0`。Wails 官方已确认 `BackdropType` 常量（Auto/None/Mica/Acrylic/Tabbed）与 22621 地板；**v2 无运行时 setter，故只能创建时定一次**，如实写进 README
  - Windows 原生窗口：`DwmSetWindowAttribute(DWMWA_SYSTEMBACKDROP_TYPE=38)` 运行时可切、检查 HRESULT 并在失败时显式回 `None`；`DWMWA_USE_IMMERSIVE_DARK_MODE=20` 让系统边框跟锁定明暗
  - Linux：`gdk_screen_get_rgba_visual` → 实现前 `gtk_widget_set_visual` → `gtk_widget_set_app_paintable`，运行时切 app-paintable 与 WebView 背景色；`qihang_browser_rgba_supported()` 做真实合成器探测
  - 十档→原生材质映射（纯色→None / 其余磨砂档→Acrylic）唯一在 `backdrop.go`；`Manager.SetBackdrop` 广播、`SetFloatBackdrop` 只动浮窗，两 scope 独立
  - 降级方案：`AppearanceState.composited` + `GetBackdropCapable` 下发能力位；不给合成时 `appearanceVars` 撤 blur、底板提到 ≥ .86、叠极淡渐变冒充颗粒，启用时 host 透明、`--glass-bg` 成为唯一玻璃层。**观感一致、实现可以不一致**
- [x] 护栏（不分深浅）：平台窗口 WebView 在 C/Win32 层保持**不透明**（控制台文字 / API Key / 账单绝不落在透明面）；浮窗磁贴与文字按所选预设渲染（无额外不透明度下限；浮窗已无自绘顶栏，可透的只有底板）；亮边按明暗各配一套；前景色随主题锁死
- [x] Windows 10 1809+（本机 19045）实机：主窗口（Wails `WindowIsTranslucent` → `ACCENT_ENABLE_BLURBEHIND`）与原生浮窗（`ACCENT_ENABLE_ACRYLICBLURBEHIND`）均能透出桌面并模糊，深浅切换生效（2026-12-16 截屏验证）
- [ ] Windows 11 22H2+（≥ 22621）的 DWM 材质真机观感与深浅切换、WebKitGTK 4.0/4.1 的 `backdrop-filter` 前缀与合成器支持，仍属 E 节实机项

---

## C. 本次新增待办：浮窗外观必须独立

> **设置里自启浮窗的不透明度和风格，独立于启动主程序窗口里的。**

- [x] `config.json` 分两套字段，互不覆盖：
  - 主窗口：`material` / `glassAlpha`（已存在）
  - 浮窗：`floatMaterial` / `floatGlassAlpha`，零值/缺省 = 默认液态玻璃（独立）；`__follow__` = 跟随主窗口
- [x] 设置抽屉**分两节**：「主窗口外观」与「自启浮窗外观」，各自独立的质感下拉 + 不透明度滑块，标签文案走双语文案表（`data-i18n` / `t(key)`，禁止硬编码）
- [x] `AppearanceState` 带 `scope`（`main` / `float`）与 `follows`，`emitAppearance` 按 scope 下发；原生顶栏 `SetTheme` 只由 main 触发，**改浮窗不重绘主窗口，反之亦然**
- [x] 与 B2 的浮窗实现一并交付：`/api/state` 下发 `appearanceState("float", ...)`，`mini.js` 用同款 `--glass-*` 变量渲染底板/磁贴文字色，主工作台维持原样；实测冰晶 .42 与深烟熏 .85 两档、follows 标记切换均生效
- [x] 深/浅跟随系统时，两套外观各自按自己的固定明暗规则解析，不互相污染
- [x] `Diagnostics` 上报两套材质与透度、自启状态，仍**不含 Cookie / 登录态 / 账号数据 / 文件内容**

---

## D. 其他候选（本轮已完成）

- [x] **扫描结果的「为什么命中」**：`discover.Explain` 与 `IsAIApp` 共用同一套规则与归一化；抽屉「命中依据」列出每个磁贴命中的关键词与字段（名称 / 路径 / 可执行文件 / 启动参数 / 图标提示），手动添加条目标注来源。实测 3 条样例渲染正确。
- [x] **平台状态角标本地可编辑**：4 个默认角标提到 `DefaultStatus`，用户覆盖存 `config.json` 的 `platformStatuses`；`StatusKeys()` 白名单（无 / 停服 / 海外站 / 门户页）在写入前校验，抽屉可逐平台改或清除。`platforms.json` 仍是严格五列，不联网取公告、不滑向自动更新；`check.py` 同步改为校验新表与可选键。实测清空与改标均正确下发。
- [x] **`config.json` 本地导出 / 导入**：`ExportConfig` / `ImportConfig` 走原生文件对话框，导出当前配置快照；导入有 64 MB 上限（与多枚自定义图标的导出体积对齐）+ JSON 校验 + 归一化后原子写回，`applyConfig` 即时重推语言、规则、磁贴、平台、两套外观，并立即按新规则重扫，OS 登录项仍为唯一事实来源。只做本机文件，不碰云同步。
- [x] **命令行 `qihang --open <id>`**：`main.go` 解析 `--open <id>` / `--open=<id>`；冷启动延迟 300ms 打开控制台，已有实例经 `OnSecondInstanceLaunch` 的 `Args` 转发（官方已确认字段名）。参数被当作不可信输入，只查本地平台表，绝不当 URL 用。

**明确不做**（沿用 README 非目标）：全盘磁盘扫描、自动更新、插件系统、macOS、云同步、AI 聊天、任何账号代理或数据上报；主窗口毛玻璃化不动 Wails v2 生命周期。

---

## E. 工程验证遗留（实机才能收口）

- [x] `go build ./...` / `go vet ./...` / `wails build` 实编译（已在 Windows 10 实机使用 `GOTOOLCHAIN=go1.22.12` 验证通过，产物 `build/bin/qihang.exe`）
- [x] 重点核对 `browser_windows.go` 的 `newChromium()` 调用 `go-webview2/pkg/edge` 的方法名（已核对 `go-webview2@v1.0.19`，`NewChromium` / `Embed` / `SetBackgroundColour` / `Init` / `Navigate` 全部匹配并编译通过）
- [x] **Windows 实机（2026-12-16，Win10 19045）**：`--open deepseek` 原生平台窗口能加载已登录的控制台并完成自绘顶栏绘制；浮窗 `floatAutoShow` + `WS_EX_TOPMOST` 可见、回环页正常渲染；`RegisterHotKey(alt+space)` 已被本进程占用（外部探测返回 1409）；再次启动的 `--hide` / `--show` / `--toggle` 均正确转发到已有实例；`wails build` 后 `go test ./...` 全绿（仓库现有测试文件：`float_default_test.go`、`internal/autostart/autostart_windows_test.go`）
- [x] **修复实机发现的绘制竞态**：原生窗口（平台/浮窗）以 `WS_VISIBLE` 创建，首次 `WM_SIZE` / `WM_PAINT` 在 `newChromium().Embed()` 的内部消息循环里触发时 `states[main]` 尚未登记（`s == nil`），导致顶栏从未绘制、WebView2 子窗未重排（整窗白色）。现在登记状态后补发 `WM_SIZE` + `InvalidateRect`（`browser_windows.go` 两处）
- [x] **Win10 窗口层合成**：`BackdropCapable()` 扩展为「Win11 ≥ 22621 用 DWM 材质 / Win10 ≥ 17763 用 `SetWindowCompositionAttribute` 亚克力」，`main.go` 在 Win10 获得 `WindowIsTranslucent` 真实模糊；原生窗口 `SetBackdrop` 在 Win10 走 `ACCENT_ENABLE_ACRYLICBLURBEHIND`（`GradientColor` 仅 1/255 透明，色调仍由 CSS `--glass-*` 决定）；无能力仍回退 CSS 磨砂
- [x] **配置读取容忍 UTF-8 BOM**：`store.ReadJSON` 与 `platforms.parse` 会剥掉 BOM（记事本另存的手改配置不再被自愈默认值覆盖）；实测中途发现的配置被重置问题根因即此
- [ ] `.github/workflows/build.yml` 首次实跑：确认 runner 上 Inno Setup 6 的 `ISCC.exe` 路径、`appimagetool` 下载可用
- [ ] Linux 实机：`.desktop` / Flatpak / Snap 发现、`webkit2gtk-4.0.pc` 别名、GTK 透明合成
- [x] 内置窗口真实账号登录：原生窗口打开 DeepSeek 控制台时已带出该站点已登录会话（用量页可见）。「首次登录 / OAuth 全流程」仍未逐站实测
- [ ] 32 站逐站核对 URL 是否仍为控制台，以及 4 个角标依据是否仍成立：
  - 2026-12-16 抽查（web_fetch）：openai / anthropic / azure / cohere / groq / together / fireworks / replicate / suno / runway / deepseek / volcengine-ark / aliyun-bailian / zhipu / xfyun / tencent-hunyuan / lingyiwanwu / stepfun 可访问；
  - 重定向/改地址已更新 4 条：`baidu-qianfan` → `https://console.bce.baidu.com/qianfan/overview`；`elevenlabs` → `https://elevenlabs.io/app/developers/api-keys`；`moonshot-kimi` → `https://platform.kimi.com/`；`minimax` → `https://platform.minimax.cn/`
  - 被 Cloudflare / JS 挑战、超时或 403 无法确认的：google-ai-studio、gemini-api、mistral、xai、perplexity、huggingface、stability、midjourney、character-ai、poe（需在带正常网络与浏览器的机器上人工打开确认）
  - 4 个默认角标依据（lingyiwanwu 停服 / stepfun 海外站 / zhipu-bigmodel 门户页 / tencent-hunyuan 门户页）本次仅能确认页面可开，业务状态未逐条复核

---

## F. 动工顺序建议

1. ~~D 节四项~~（本轮已完成）；先通 E 的实编译 + CI 首跑，否则后面写得再漂亮也出不了 exe
2. ~~全局热键唤起/收起~~（本轮已完成，零新窗口类型）
3. ~~B2 迷你浮窗实体~~（本轮已完成，C 节独立外观已接到真实浮窗）
4. ~~B3 真窗口层合成~~（本轮已完成，按平台分别降级；六边形方案已放弃，不再排期）
5. **只剩 E / G 的剩余实机项**：CI 首跑、Linux 实机、Win11 22621+ DWM 观感、被挑战/超时站点的复核、全屏静默的 Win10 实机确认；Linux 侧全屏检测方案待评估（G 节）；Win10（主窗口/浮窗合成、热键、`--hide/--show/--toggle`、`--open`）已于 2026-12-16 实测

---

## G. 全屏静默（本轮新增，待实机验证与 Linux 补齐）

> 机制：全屏应用（游戏 / 视频）时默认保持安静。`config.json` 的 `popupOverFullscreen` 零值 `false` = 安静，置 `true` 则全屏时仍照常弹出；抽屉「启动」小节对应开关「全屏应用（游戏 / 视频）时不弹出窗口」。Win10 实现见 `internal/browser/fullscreen_windows.go`：状态 3/4/6 无条件视为全屏或勿扰，状态 2（`BUSY`）需前景窗口铺满所在显示器、样式不含 `WS_CAPTION` 且非本进程才算，探测失败回退同一前景判断；Linux 见 `fullscreen_linux.go`（恒返回 `false`）。

- [ ] **Win10 实机确认**：进入 / 退出各种全屏（独占全屏游戏、无边框全屏、网页全屏视频、演示 / 勿扰模式）时，确认迷你浮窗按预期自动关闭（后台每 1.5s 轮询一次，核对实际延迟）、全屏结束后不自动弹回、全屏期间手动打开的浮窗不被再次关闭；启动时处于全屏则不自动打开浮窗；主窗口仅在开机自启开启（`autostart.Enabled()`）时于约 600ms 后隐藏，开机自启未开 / 用户主动启动时主窗口照常显示。核对 `SHQueryUserNotificationState` 在各场景的返回值与判定：状态 3/4/6 无条件命中，状态 2（`BUSY`）需前景窗口铺满所在显示器、样式不含 `WS_CAPTION` 且非本进程，调用失败时回退到同一前景判断（背景残留的全屏覆盖层不应触发）；本机曾见 `state=2` 但前景不满足 → `FullscreenActive()=false`、启动不隐藏，需在真实全屏状态下复测。另确认全屏下全局热键 / `qihang --show` 能否正常唤起
- [ ] **Linux 侧全屏检测方案待评估**：当前 `FullscreenActive()` 恒返回 `false`、未做全屏判断；可评估 X11 `_NET_WM_STATE_FULLSCREEN`（经 `_NET_ACTIVE_WINDOW` 查活动窗口属性）与 Wayland（合成器 / portal 是否有可用信号）两条路径，选定方案后再实现并在真实桌面环境验证
