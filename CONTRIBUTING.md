# Contributing / 贡献规范

欢迎提 PR，尤其是**规则库**（平台清单、发现关键词、双语文案）。这是自用项目，规则质量比功能数量更重要：一个误报的关键词会让所有人的启动器多出一块没用的磁贴。

> 先分清两件事：**用户临时漏扫**在「右下角 ⚙ → 本机应用发现规则」里加一条关键词即可，立即重扫、不重新编译、只影响他自己的 `config.json`；**提 PR 改 `Keywords`** 是把规则给所有人用。后者才走下面的规范。

## 1. 新增 / 修改 AI 平台（`platforms.json`）

文件字段**严格五个**，多一个都不行：

```json
{ "id": "example", "nameKey": "platform.example", "url": "https://console.example.com", "color": "#4C8DFF", "category": "china" }
```

| 字段 | 规则 |
| --- | --- |
| `id` | 小写字母 / 数字 / 连字符，全表唯一，稳定不变（用户可能已经对它重命名、隐藏、改图标或拖动排序） |
| `nameKey` | `platform.<camelCase>`；**必须同时在 `internal/i18n/locales/zh-CN.json` 与 `en.json` 里补上对应文案** |
| `url` | 必须是 `https://` 的**开发者控制台 / API 控制台**，不是消费端首页、不是营销落地页、不是带 UTM 的推广链接 |
| `color` | 7 位 `#RRGGBB`，用于 favicon 抓取失败时的占位底色 |
| `category` | 只能是 `china` / `overseas` / `creative` 三者之一 |

硬性要求：

- **不要提交任何官方 logo、favicon、截图里的商标图**。仓库里出现品牌图片一律要求移除；图标在运行时抓取，缓存只落在用户本机。右键「自定义图标」弹窗里的「官方站点图标」也是运行时抓取，**不是让你把图片放进仓库**。
- PR 里请注明该 URL 的验证日期与依据（官方文档 / 控制台登录页 / 站点实际页面）。平台停服、域名迁移、控制台改版，请直接改 URL 并在 PR 描述里写清楚。
- 若页面其实是**门户页而非控制台**（如 `bigmodel.cn`、`hunyuan.tencent.com`），或已停服、另有海外站，请在 `internal/platforms/platforms.go` 的 `DefaultStatus` 映射里补运行时角标，并在两份 README 的「平台状态角标」表里写依据。角标是运行时派生的，**不许写进 `platforms.json` 的五个字段**。
- 若新增/删除导致总数变化，同步更新 `README.md` 与 `README.en.md` 的「内置 32 家」及分组数量。
- 提 PR 前本地校验：

```bash
python3 build/check.py
```

脚本会检查：所有 JSON 合法、两份 locale 键集合一致、`platforms.json` 恰好 32 条且 id 唯一 / 五字段 / URL 为 https / nameKey 已翻译、前端与 Go 引用的 i18n 键全部存在、前端 `call('X')` 全部有 Go 绑定、构建标签成对、Go 文件括号平衡、仓库内出现的所有图片（应只有 3 张实机截图）。

## 2. 发现关键词（`internal/discover/discover.go` 的 `Keywords`）

关键词命中「显示名 + 目标路径 + Exec + 描述」的拼接串，**大小写不敏感的子串匹配**，所以：

- 优先提交**软件正式全名**（如 `workbuddy`、`cherry studio`、`zcode`、`autoclaw`、`step code`），**不要提交 `ai`、`chat`、`gpt`、`agent`、`cherry` 这类过泛的词**（历史上曾造成大量误报，已清除，别再加回来）。
- 中文名与英文名都给（如 `豆包` / `doubao`），覆盖非英文系统。
- 各平台公开页面列出的官方工具名是好的来源（智谱页列 ZCode / AutoClaw，混元页列 WorkBuddy / 元宝 / ima，阶跃页列 Step Code / AI Studio，千帆页列千帆 CLI）。
- PR 描述里写：软件名、官方下载页、在 Windows 与 Linux 上的实际 `.lnk` / `.desktop` 名称，以及**会不会误伤**常见软件。
- 一个 PR 只改一组相关关键词，便于回退。
- 新增关键词若需要新的提示文案，记得两份 locale 同步；运行时自定义规则走 `discover.SetExtraKeywords`，不要绕过它直接改全局 `extra`。

## 3. 新增 UI 文案

所有用户可见文本都必须走 i18n：

- Go 侧错误前缀用 `i18n.T(lang, "err.xxx")`；错误信息本身用 `fmt.Errorf("上下文: %w", err)` 包装，不要吞掉原始错误。
- 前端 HTML 用 `data-i18n="key"` / `data-i18n-title="key"`，动态文本用 `t('key', {n})`。**禁止在 HTML/JS/Go 里写死任何界面文案**（符号如 ＋、↻、×、⚙、↗、☾、☀、⌕ 不算文案）。
- 运行时派生的键（如 `category.` + cat、`platform.status.*`）也要在两份 locale 里存在；`build/check.py` 会抽查这些动态键。
- 两个 locale 的键集合必须完全一致；缺一个键，前端会直接把 key 显示给用户。
- 中英切换必须**即时全量生效**：新增的静态文案挂 `data-i18n`，动态渲染的文本要在 `applyI18n()` 里重算，已打开的平台窗口顶栏走 `NativeWindow.ApplyLang`。

## 4. 新增交互的边界

- 磁贴长按拖拽只在本网格内改顺序，顺序写 `config.json` 的 `appOrder` / `platformOrder`；**不要改 `apps:list` / `platforms:list` 的数据本身**，新发现的项目自然落在末尾。
- 自定义图标以 data URL 存在 `config.json` 的 `customIcons`，**用户选定图标优先级最高**：扫描图标回填、favicon 抓取、`RefreshFavicons` 都必须跳过它。本地图片 ≤512 KB，扩展名白名单在 `app.go` 的 `allowedIconExt`。
- 自定义图标弹窗底部的小字非官方关联声明**不许删**；新增的图标来源选项要在弹窗里说明是联网抓取还是离线提取。
- 平台窗口的增删通过 `browser.Manager` 的 `SetOnChange` 推 `windows:changed`，前端不轮询。
- 诊断信息（`Diagnostics`）**只能放脱敏的运行时信息**，永远不许包含 Cookie、登录态、账号数据或任何文件内容。

## 5. 平台代码与工程约束

- 平台相关代码一律 `//go:build windows` / `//go:build linux` 文件级隔离，**禁止在通用文件里写 `if runtime.GOOS == ...` 分支**（`main.go` 里同时传 `Windows:`/`Linux:` 的 Wails 配置结构不算分支；`Diagnostics` 里把 `runtime.GOOS` 当字符串上报也不算分支）。
- 外部命令调用必须设超时（`launch.RunWithTimeout` / `context.WithTimeout`），GUI 程序用 `StartDetached` 只 `Start()` 不等待。运行时抓 favicon 已有 8s context 超时。
- 图标提取必须走 `icon.ExtractAll` 的 worker pool（并发上限 8）或 `icon.ExtractFresh`（单条、自定义图标弹窗专用），不要在循环里直接同步提取。
- 配置文件写入必须走 `store.WriteJSON`（临时文件 + fsync + rename）；**启动时绝不覆盖合法配置**，只有缺失/损坏才自愈重建；旧配置缺新字段时在 `startup` 里补零值，不要整份重置。
- 语言、外观、平台文件刷新、重命名、自定义图标、拖拽顺序必须即时生效，不允许要求重启。「跟随系统」要存空值而不是解析后的具体值。
- `internal/browser` 的平台窗口必须保持：无地址栏、无 iframe、32px 自绘顶栏、常驻「↗ 在系统浏览器打开」、共享 `<AppDataDir>/webview`；新增 `NativeWindow` 接口方法时，**Windows 与 Linux 两份实现都要补**，否则双平台必有一份编译失败。
- C 侧（`browser_linux_c.go`）调用 Go 的 `//export` 函数必须在该文件 preamble 里显式 `extern` 声明，不能依赖隐式声明。

## 6. 截图与文档

- `docs/screenshots/` 只放**不含账号信息的实机截图**，不放任何官方 logo / 品牌图标。当前 3 张分别是工作台、开放平台页与设置抽屉。
- 每次改功能，同步更新中英两份 README 的「验收标准对照」与「已知差异」，**不要把未验证的东西写成已验证**；新增交互要单独列出实现状态。

## 7. PR 检查清单

```
[ ] go mod tidy && wails build 在本机（Windows 或 Ubuntu 22.04）通过
[ ] go test ./... 通过（注册表权限受限的沙箱会自动跳过自启往返用例）
[ ] python3 build/check.py 全绿
[ ] 两份 locale 键集合一致，platforms.json 32 条 / 五字段 / id 唯一 / URL 均为 https 控制台
[ ] 未新增任何品牌图片、favicon 或商标素材；自定义图标弹窗的小字免责声明仍在
[ ] 新增错误都带上下文且 %w 包装；新增外部命令都有超时
[ ] 平台代码用构建标签隔离，没有裸 GOOS 分支；NativeWindow 新方法两份实现齐全
[ ] 中英切换即时生效（含已开平台窗口顶栏）；外观切换同步到原生顶栏
[ ] 中英 README 与 CONTRIBUTING 已同步
```

维护者保留因「误报风险」「商标风险」「自用定位」而拒绝规则 PR 的权利，拒绝时会在 PR 里说明理由。
