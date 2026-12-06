# 启航地 / qihang

> 一个 AI 工具统一工作台：左栏自动发现本机 AI 桌面软件并一键启动（自动合并同一应用的快捷方式/注册表条目，只留一个磁贴），右栏内置 32 家 AI 开放平台，点击在**应用内无地址栏窗口**打开。MIT 开源，从自用出发，欢迎 issue / PR。

![工作台](docs/screenshots/01-workbench.png)
![开放平台](docs/screenshots/02-platforms.png)
![设置抽屉](docs/screenshots/03-settings.png)

> 以上为实机运行截图（Windows 10/11 + WebView2）。平台图标在运行时从各站公开 favicon 抓取并本地缓存，仓库不存放任何官方 logo；个别站点改版或网络受限时会回退为品牌色占位。

---

## ⚠️ 非官方关联免责声明

本项目与 OpenAI、Anthropic、Google、DeepSeek、火山引擎、阿里云、百度、智谱、月之暗面、MiniMax、科大讯飞、腾讯、零一万物、阶跃星辰等任何被列出的平台**均无隶属、授权、背书或合作关系**。所有商标、产品名称与图标归其各自所有者。仓库不存放任何官方 logo；平台图标在运行时抓取站点 favicon 并本地缓存，失败则渲染「品牌色 + 首字」占位。内置浏览器只是加载各平台公开控制台网页，不代理、不修改、不采集任何账号数据。

**右键磁贴 →「自定义图标…」弹出的小窗口里，还有一处小字二次声明**，说明「官方站点图标」是运行时抓取的公开资源、或由你自行提供，同样不构成任何官方关联。

---

## 技术栈与架构

| 项 | 实现 |
| --- | --- |
| 语言 / 框架 | Go 1.22+ / Wails v2.10.2（禁用 Electron / Tauri / Fyne） |
| 平台 | Windows 10/11 x64（WebView2）、Ubuntu 22.04+ x64（WebKitGTK） |
| 前端 | 纯 HTML + CSS Grid 磁贴，零 UI 框架，零构建步骤 |
| 平台代码 | `//go:build windows` / `//go:build linux` 构建标签隔离，无裸 `GOOS` 分支 |
| i18n | `internal/i18n/locales/*.json` embed，全量 UI 文案走 `t(key)`，切换即时生效 |
| 数据 | `<AppDataDir>/qihang/` 下 JSON 原子读写 + 自愈，单实例锁由 Wails `SingleInstanceLock` 提供 |

### 一个必须说清楚的架构取舍

**Wails v2 官方只支持单窗口**（官方 v2→v3 迁移文档明确写：v2 每应用仅一个窗口，多窗口是 v3 的核心特性）。这与「点磁贴弹出独立 Frameless WebView 窗口」存在硬冲突。本工程的解法是：

- **主工作台** = 那个唯一的 Wails v2 窗口（Frameless，自绘 32px 顶栏，双栏磁贴、设置抽屉、拖放）。
- **F4 平台窗口** = 由平台原生层创建的独立 WebView 窗口，同进程、无边框、自绘 32px 顶栏（标题 + 最小化/关闭 + ↗ 在系统浏览器打开），**没有地址栏、不用 iframe**：
  - Windows：Win32 `WS_POPUP` 窗口 + 子 HWND 挂载 `go-webview2/pkg/edge` 的 WebView2 控制器；
  - Linux：`gtk_window_set_decorated(FALSE)` + 32px `GtkBox` 顶栏 + `WebKitWebView`（自建 `WebKitWebsiteDataManager`）。

也就是说：**主界面是 Wails v2，平台窗口是 Wails v2 所用同一套 WebView 后端的原生多窗口**。这是规格内唯一能同时满足「Wails v2」与「多窗口」的落地方式。若日后放宽到 Wails v3，可把 `internal/browser` 换成 `app.Window.New()`，其余代码不动。

---

## 快速开始

```bash
git clone <your-repo-url> qihang && cd qihang
./build.sh                     # 自动 go mod tidy → 装 Wails CLI → wails build
```

等价手动步骤：

```bash
go mod tidy                   # 仓库已带 go.sum；升级依赖时重新生成
go install github.com/wailsapp/wails/v2/cmd/wails@v2.10.2
wails build -platform windows/amd64 -o qihang.exe   # Windows
wails build -platform linux/amd64  -o qihang        # Linux
```

> **Go 版本提示**：Wails v2.10.2 的绑定生成器与 Go 1.23+（实测 1.27）不兼容，会报 `internal error: package ... without types was imported from ...`。请用 Go 1.22.x；若本机是新版 Go，可执行 `GOTOOLCHAIN=go1.22.12 wails build ...` 让工具链自动切换。生成 `go.sum` 时若 `proxy.golang.org` 不通，可用 `GOPROXY=https://goproxy.cn,direct`。

**系统依赖**

- Windows 10/11 x64：WebView2 Runtime（一般随 Edge 预装）；构建需 Go 1.22+ 与 Wails CLI。
- Ubuntu 22.04：`sudo apt install libgtk-3-dev libwebkit2gtk-4.0-dev librsvg2-bin`（SVG 图标栅格化）。
- Ubuntu 24.04 只有 `webkit2gtk-4.1`：CI 会自动生成一个 `webkit2gtk-4.0.pc` 别名，本地同理（见 `.github/workflows/build.yml`）。

产物：`build/bin/qihang.exe` / `build/bin/qihang`，**单文件可执行**。Linux 二进制仍动态链接系统 GTK/WebKitGTK（Wails 的既定行为）。

静态自校验（不需要 Go 工具链）：

```bash
python3 build/check.py
```

---

## 界面与交互

### 右下角：设置抽屉，不是一个 Tab

顶部只有「① 本机应用 / ② 开放平台」两个主任务。设置是低频动作，收进**状态栏右端的操作区**：

```
[状态文本]                    [应用 n 项 · 平台 n 家]  [☾/☀] [⌕] [窗口 n] [⚙]
```

- **⚙** 打开右侧抽屉（不切走当前 Tab），`Esc` 或点遮罩关闭；`Ctrl+,` 也能唤起。
- **☾ / ☀** 一键切换深/浅，不必进抽屉。
- **⌕ / Ctrl+K** 唤起命令面板，同时搜两栏，↑↓ 选择、回车直接启动/打开。
- **窗口 n** 列出当前已开的 Frameless 平台窗口，可逐条聚焦 / 关闭 / 转系统浏览器，也可一键全关。这把「无地址栏窗口开多了找不到」这个代价显性化了。

### 深浅外观

`跟随系统` / `深色` / `浅色` 三选，存进 `config.json`，**即时生效、无需重启**；「跟随系统」通过 `matchMedia('(prefers-color-scheme: dark)')` 监听系统变化。切换时不止主界面换 CSS 变量，**已经打开的平台窗口顶栏也会同步重绘**（Windows 走 `InvalidateRect` 重画 GDI 顶栏并修掉深色底下黑字看不清的问题；Linux 走 `g_idle_add` 在 GTK 主线程换 `override_background_color` / 前景色）。中英切换同理会重算已开窗口的标题与三个顶栏按钮文案。

### 长按拖动磁贴（Win10 开始菜单手感）

按住磁贴约 420ms 后「拿起」：`position: fixed` 跟随指针、放大 1.07 倍、轻微倾斜与投影；原位留一个虚线占位块，邻近磁贴用 FLIP 平滑让位；松开落位并把整组顺序写回 `config.json`。**拖动只在所属网格内**，平台磁贴不会被误拖进别的分类；加号瓦片不参与排序；拖拽结束有 350ms 点击抑制，不会一松手就误启动软件。

### 右键 → 自定义图标

每个磁贴右键菜单新增「自定义图标…」，弹窗内提供：

| 选项 | 行为 |
| --- | --- |
| **使用官方站点图标** / **从程序文件重新提取图标** | 平台：运行时从官网抓公开 favicon 并缓存到本机（需联网，仓库不内置 logo）；本机应用：从 `.lnk` 目标 / `.desktop` 的 `Icon` 字段强制重提，不联网 |
| **从本地图片选择…** | 原生文件选择，PNG/JPG/GIF/WEBP/SVG/ICO/BMP，≤512 KB，转成 data URL 存进 `config.json` |
| **恢复为品牌色首字** | 删掉自定义，后台重新派生默认图标 |

用户选定的图标优先级最高：扫描图标回填、favicon 抓取、重抓全部图标都会跳过它。弹窗底部常驻**小字非官方关联声明**。

### 抽屉里还有什么

- **外观与语言**：语言 `zh-CN` / `en`（空值 = 跟随系统，重启后仍跟随）、外观三选、即时生效说明。
- **本机应用发现规则**：显示上次扫描耗时、命中数、各来源分布；可直接增删用户关键词，保存**立即重扫，不用重新编译**；显示内置规则数 / 自定义数。
- **数据与维护**：打开数据目录、重抓全部平台图标、恢复默认 `platforms.json`、**复制诊断信息**（版本 / Go / Wails / 平台 / 语言 / 外观 / 数据目录 / 应用与平台数 / 窗口数 / 隐藏数 / 来源分布 / 上次扫描时间；**不含 Cookie、登录态与任何账号数据**）。
- **关于**：版本号、运行时版本，以及两处非官方关联说明。

---

## 功能

### F1 本地应用发现（启动时执行并缓存）

| Windows | Linux |
| --- | --- |
| ① 用户 + 公共桌面 `.lnk` | ① `/usr/share/applications`、`/usr/local/share/applications` |
| ② 用户 + 全局开始菜单 `.lnk` | ② `~/.local/share/applications`、`XDG_DATA_DIRS` |
| ③ 注册表 `Uninstall` 键兜底 | ③ Flatpak / Snap 导出目录的 `.desktop` |
| COM `IShellLinkW` 主解析，失败降级 `WScript.Shell` | 解析 `Name` / `Name[zh_CN]` / `Exec` / `Icon` / `NoDisplay` / `Hidden` |
| `PrivateExtractIconsW` 请求 256×256，降级 `ExtractIconEx` / `SHGetFileInfo` | freedesktop `hicolor` / `pixmap` 查找，SVG 用 `rsvg-convert` 栅格化 |
| 剥离「快捷方式」后缀、过滤断裂快捷方式 | 剥离 `%U %F %u %f` 等全部 field codes，保留 `flatpak run` / `snap run` 包装命令 |

规则库在 `internal/discover/discover.go` 的 `Keywords`（命中名称 / 目标路径 / Exec / 描述，大小写不敏感子串匹配）。**已移除裸 `gpt` / `agent` / `cherry` / `ai studio` 这类过泛词**，改用官方全名；并按各平台公开页面列出的官方工具名补入 `ZCode`、`AutoClaw`、`Step Code`、`千帆 CLI`、`Hy AI Studio` 等。漏扫的软件**在设置抽屉里加一条关键词即可**，不必改 Go、不必重编译。

图标提取走 `internal/icon` 的 **worker pool，并发上限 8**；首屏先渲染缓存名称，图标异步回填，保证 3 秒内出列表且高 DPI 不糊。

**拖入 / 手动添加**：把 `.lnk`（Windows）或 `.desktop`（Linux）拖进窗口即入库，写入 `config.json` 的 `manualApps`，重启后仍在；也可用「＋ 手动添加」选文件。扫描项右键可隐藏，手动项可删除，均可重命名、换图标、长按排序。

### F3 AI 平台栏

`platforms.json`，字段严格为 `{id, nameKey, url, color, category}`，可增删、可自定义 URL。运行时副本在 `<AppDataDir>/platforms.json`，改完点「↻ 刷新平台」即时生效；手工删掉后重启从 embed 默认自愈重建。

内置 32 家，全部指向**开发者控制台**而非消费端首页：

- **国产（11）**：DeepSeek `platform.deepseek.com`、火山方舟 `console.volcengine.com/ark`、阿里百炼 `bailian.console.aliyun.com`、百度千帆 `qianfan.cloud.baidu.com`、智谱 `bigmodel.cn`、Moonshot Kimi `platform.moonshot.cn`、MiniMax `platform.minimaxi.com`、讯飞 `console.xfyun.cn`、腾讯混元 `hunyuan.tencent.com`、零一万物 `platform.lingyiwanwu.com`、阶跃星辰 `platform.stepfun.com`
- **海外（14）**：OpenAI、Anthropic、Google AI Studio、Gemini API、Azure OpenAI、Mistral、xAI、Cohere、Perplexity、Groq、Together AI、Fireworks AI、Replicate、Hugging Face
- **创作 / 多媒体（7）**：Stability AI、ElevenLabs、Suno、Runway、Midjourney、Character.AI、Poe

**平台状态角标**（运行时派生，不写进 `platforms.json` 的五个字段；角标文案走 i18n）：

| 平台 | 角标 | 依据 |
| --- | --- | --- |
| 零一万物 | 已停服 | 官网公告：2026-09-03 24:00 起停止模型体验 / API 调用 / 充值，保留账号登录与账单查询；退款申请开放至 2026-12-03 24:00。**只适合查账单、退余额，不要再当可用 API 平台** |
| 阶跃星辰 | 另有海外站 | 开放平台页面 Notice 推荐海外版 `platform.stepfun.ai`（页面本身含 API Key、快速开始、Step Code、AI Studio） |
| 智谱 BigModel | 门户页 | `bigmodel.cn` 是门户：模型 / 文档 / 定价 / Coding Plan / 「控制台」入口，并列有官方 Agent 工具 ZCode、AutoClaw |
| 腾讯混元 | 门户页 | `hunyuan.tencent.com` 是研究 / 模型门户，页脚列 Hy AI Studio、WorkBuddy、元宝、ima 等产品入口 |

其余备注（按各站实际页面核对）：

- **阿里百炼** `bailian.console.aliyun.com` 页面标题即「大模型服务平台百炼控制台」，含 API Key、Token Plan、免费额度、应用管理 → 确为控制台。
- **百度千帆** 页面是门户 + 「立即体验控制台」，含获取 API Key、千帆 CLI、Token Plan；**火山方舟**是控制台首页（模型开放公告）；**讯飞 / MiniMax** 打开即控制台登录页（MiniMax 会按地区跳国内站）；**DeepSeek / Kimi** 为开放平台控制台/首页。
- **Suno / Midjourney / Character.AI / Poe** 没有独立的开发者 API 控制台，按官方实际入口填写；这几家更接近消费端，与「一律开发者控制台」的口径有出入，特此说明。
- 图标：运行时抓 favicon 本地缓存，失败渲染品牌色 + 首字；右键可换成本地图或重抓官方图标。

### F4 内置浏览器窗口

- 点磁贴：已有窗口则聚焦复用，否则新建；同站链接在当前窗口打开，跨站 / OAuth 弹窗转系统浏览器（Linux 侧通过 `create` + `decide-policy` 的 `NEW_WINDOW_ACTION` 真实拦截；Windows 侧由 go-webview2 的 `NewWindowRequested` 默认策略 + 注入导航守卫等价处理）。
- 顶栏常驻 **「↗ 在系统浏览器打开」**，作为登录异常逃生通道。顶栏随深/浅外观与中英切换即时重绘。
- 所有平台窗口共用 `<AppDataDir>/webview` 作为 user data 目录，登录态持久且窗口间互通。
- 右下角「窗口 n」托盘可管理已开窗口，Go 侧 `Manager` 在窗口创建 / 销毁 / 关闭时推 `windows:changed` 事件，前端不轮询。
- Windows 主工作台另用 `webview-main`，避免与主窗口的 WebView2 数据目录争用；Linux 主窗口由 Wails 使用 WebKit 默认缓存目录（**v2 没有 `WebviewUserDataPath`，该 feature request 已在 2026-02 关闭未合并**），平台窗口则显式指定了目录。

> 已知代价：内置窗口与系统浏览器 Cookie 不互通，各平台官网要在内置窗口里重新登录一次（登录态会保留）。

### F5 设置

全部收进右下角抽屉。语言、外观、平台文件修改**即时全量生效、无需重启**；配置原子写入，启动不覆盖用户数据，损坏/缺失才自愈重建；「跟随系统」的语言与外观都是真实存空值，重启后仍跟随。

---

## 数据与目录

```
<AppDataDir>/qihang/
├── config.json        语言 / 外观 / 手动项 / 隐藏项 / 重命名 / 自定义平台 / URL 覆盖
│                       / 自定义发现关键词 / 自定义图标 data URL / 两栏磁贴顺序
├── platforms.json     32 家清单（可编辑）
├── scan_cache.json    上次扫描结果（启动秒开）
├── icons/apps/        本机应用图标 PNG 缓存
├── icons/favicon/     平台 favicon 缓存
├── webview/           平台窗口共享的用户数据（Cookie / 登录态）
└── webview-main/      Windows 主 Wails 窗口的用户数据
```

`AppDataDir`：Windows 为 `%AppData%`，Linux 为 `$XDG_CONFIG_HOME`（或 `~/.config`）。

```
qihang/
├── main.go / app.go / platforms.json / wails.json / go.mod
├── internal/
│   ├── model/      数据结构
│   ├── store/      原子读写 + 自愈 + 缓存目录清理
│   ├── i18n/       locales/zh-CN.json, en.json
│   ├── platforms/  清单加载 / 校验 / 热重载 / 状态角标
│   ├── icon/       cache.go(worker pool) / favicon.go / icon_windows.go / icon_linux.go
│   ├── discover/   discover.go(规则库 + 运行时自定义规则) / windows.go / linux.go
│   ├── launch/     launch.go / launch_windows.go / launch_linux.go
│   └── browser/    browser.go / browser_windows.go / browser_linux.go / browser_linux_c.go
├── frontend/dist/  index.html + style.css + app.js（纯静态）
├── build/          windows/qihang.iss, linux/*, check.py（静态自校验）
├── docs/screenshots/  3 张实机截图
└── .github/workflows/build.yml
```

---

## CI 与安装包

打 tag（`v*`）自动触发双 job：

| job | 环境 | 产物 / 作用 |
| --- | --- | --- |
| `static-check` | `ubuntu-latest` | `python3 build/check.py`，零依赖校验 JSON / i18n / 绑定 / 构建标签；**PR 只跑这一个** |
| `build-windows` | `windows-latest` | `qihang.exe` + Inno Setup 安装包 `qihang-setup.exe` |
| `build-linux` | `ubuntu-latest` | 单文件 `qihang` + `AppImage` + `.deb` |

打 `v*` tag 或 `workflow_dispatch` 时三个 job 顺序执行（两个构建 job `needs: static-check`），都先 `go mod tidy` 生成 `go.sum`，产物自动挂到 GitHub Release。PR 只跑静态校验，不占用 Windows runner。

---

## 验收标准对照（逐条如实）

| # | 标准 | 状态 |
| --- | --- | --- |
| 1 | 双平台 `wails build` 零错误、单文件产物 | Windows 已在本机用 Go 1.22.12 + Wails v2.10.2 实测编译通过，产物约 9.6 MB；Linux 侧由 CI 构建验证 |
| 2 | Windows 首启 3 秒列出桌面+开始菜单 AI 快捷方式、高 DPI 清晰 | 已实测：自动发现并按安装目录合并同源项，真实图标正常显示（见截图） |
| 3 | Linux 首启 3 秒列出 `.desktop`，含 Flatpak/Snap | 已实现（三级目录 + field code 剥离）；Linux 实机待验证 |
| 4 | 拖入 `.lnk` / `.desktop` 立即出现，重启仍在 | 已实现（Wails `OnFileDrop` + `config.json` 持久化） |
| 5 | 无地址栏窗口，DeepSeek / 智谱 / 火山方舟实测可登录 | 窗口与 URL 已实现；**「实测可登录」需要真实账号与图形会话，本次未验证** |
| 6 | 中英切换即时全量生效、无硬编码 | 已实现（`data-i18n` + `t(key)` + `lang:changed` 事件 + 双语文案表 + 已开平台窗口顶栏同步重算） |
| 7 | JSON 合法 / 删除后自愈 / 重复启动不产生第二实例 | 已实现（原子写 + 自愈 + `SingleInstanceLock`） |

新增交互：长按拖拽排序、`Ctrl+K` 命令面板、窗口托盘、抽屉内运行时编辑发现规则、诊断复制、深浅外观同步到原生顶栏、右键自定义图标（含官方图标运行时抓取与小字免责声明）。其中中文界面、设置抽屉、平台窗口已在 Windows 实机确认；其余交互已实现但未逐一自动化验证。

### 已知差异 / 需要你留意

1. **仓库不附带预编译 exe / AppImage**：源码 + 一键脚本 + CI 已齐备，二进制由你的机器或 GitHub Actions 产出（Release 由 `v*` tag 触发）。
2. **Windows 原生窗口层耦合点**：`internal/browser/browser_windows.go` 的 `newChromium()` 调用了 `github.com/wailsapp/go-webview2/pkg/edge` 的 `NewChromium / DataPath / Embed / Init / Navigate / Resize`。Wails 不同 tag 带的 go-webview2 版本可能有方法名差异；**所有耦合只在这一个函数**，用 `go doc github.com/wailsapp/go-webview2/pkg/edge` 核对即可，其余代码不用动。
3. **cgo pkg-config 名**：固定 `webkit2gtk-4.0`（Ubuntu 22.04 基准）；24.04 由 CI 生成 4.0→4.1 别名。C 侧已显式声明 4 个 Go 导出函数，避免 C99 隐式声明问题。
4. **NewWindowRequested 的等价实现**：Linux 真的挂了 `create` 与 `decide-policy` 回调；Windows 依赖 go-webview2 内部把新窗口请求收进同一 WebView，配合注入的导航守卫做同站/跨站分流，跨站与 OAuth 的确定性逃生通道是常驻「↗」按钮。这一条与字面要求「直接注册 COM 事件」存在实现层级差异，如实标注。
5. **静态校验与编译已做**：全部 JSON 合法、两份 i18n 各 190 键完全一致、32 条平台 id 唯一且 URL 合法、前端 93 个字面 i18n 键 / Go 37 个键全部命中、29 个前端调用全部有对应 Go 绑定、构建标签成对、22 个 Go 文件括号平衡（脚本见 `build/check.py`）；`go build ./...`、`go vet ./...` 均已通过。
6. **「官方站点图标」不是仓库内置资源**：按钮只是运行时访问该平台官网公开的 favicon / 重读本机程序图标，可能失败（会保留原图标并给状态提示），也可能因对方改版而变；想稳定就用「从本地图片选择…」。

---

## 非目标

全盘磁盘扫描、自动更新、插件系统、macOS、云同步、AI 聊天、任何账号代理或数据上报。

## 许可

MIT。见 [LICENSE](LICENSE)；贡献规则见 [CONTRIBUTING.md](CONTRIBUTING.md)；英文说明见 [README.en.md](README.en.md)。
