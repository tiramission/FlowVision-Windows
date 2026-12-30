# AGENTS.md

本文件面向在本仓库工作的编码助手。约定是为了让改动可追溯、可回滚、可发布。

## 每次改动都要更新 CHANGELOG.md

**这是硬性要求：任何改变用户可见行为的提交，必须在同一个提交里更新 `CHANGELOG.md`。**

不要攒到最后一次性补写——发布流程直接从 `CHANGELOG.md` 提取发布说明（见 `.github/workflows/release.yml`），漏写会让用户看到的更新面板是空的。

### 写在哪里

按「[Keep a Changelog](https://keepachangelog.com/zh-CN/1.1.0/)」的格式，写入最顶部的**未发布**章节：

```markdown
## [Unreleased]

### 新增

- 一段话说明用户能看到什么。

### 修复

- 什么问题、根因是什么、现在怎样。
```

`mygo.json` 的 `version` 升级时，把 `## [Unreleased]` 改成 `## [1.20.0] - YYYY-MM-DD`，并在其上方新起一个空的 `## [Unreleased]`。

### 用什么章节

沿用已有用词（中文为主，早期少量英文标题保持原样不动）：

| 章节 | 用于 |
|---|---|
| `### 新增` | 新的用户功能 |
| `### 变更` | 已有行为、外观、默认值的变化 |
| `### 修复` | bug 修复 |
| `### 优化` | 性能、内存、启动时间 |
| `### 文档` | 只改文档 |
| `### 内部` | 重构、依赖升级、构建流程——用户不可见但值得记录 |

一个版本可以有多节，也可以一节都没有。

### 怎么写

- **写给用户看，不是写给 diff 看。** 说清「以前怎样、现在怎样、为什么」，不要罗列改了哪个函数。
- 一条一个主题，用完整句子；同一条里不要把无关改动塞在一起。
- 修 bug 时写根因，因为它决定以后会不会重犯。例如「装载曾在 UI 线程同步解压，返回时又删掉临时文件，而 Media Foundation 是异步打开的」。
- 涉及具体数字（性能、内存、体积）就写出来，那是版本之间唯一可比的凭据。
- 不要写「优化了代码」「修复了一些问题」这类空话。

## 版本号

三处必须一致，发布 CI 会校验 tag 与 `mygo.json`：

- `mygo.json` 的 `version`——打包版本的唯一来源
- `internal/app/version.go` 的 `devVersion`——`go build` 时的兜底
- `CHANGELOG.md` 的章节标题

发布步骤见 [`docs/发布流程.md`](docs/发布流程.md)。

## MyGo skills

- 使用 `go tool mygo install-skills` 管理 MyGo 的 agent skills，不要手工编辑或保留旧版复制出来的指南。
- 只要 `go.mod` 里的 `github.com/egoist/mygo` 版本发生变化，就必须重新运行 `go tool mygo install-skills` 更新 skills，并把仓库跟踪的 `.agents/skills` 变更与 MyGo 升级放在同一次提交。

## 代码约定

### 构建与测试

```powershell
go build -tags mygo_nowebview ./...
go test -tags mygo_nowebview -count=1 ./...
```

**构建 tag `mygo_nowebview` 是必须的。** 不带时 MyGo 会走 WebView 模式，二进制体积和依赖都不同。

### 界面

界面基于 MyGo 1.0 的信号驱动模型，视图**只在窗口打开时构建一次**。改界面前先读 [`docs/架构说明.md`](docs/架构说明.md)。

- 状态放在 `App` 的普通字段里，改完调 `refresh()`。
- 界面通过 `a.memo(fn)` / `a.memoS(fn, equal)` 派生值并绑定；只有值变化时才更新。
- 结构真的会变的地方（换标签、换文件夹、换协议）才用 `ui.DynamicOn(key, fn)`，key 不变不重建。
- **不要用 `ui.Dynamic` 包整块区域。** `TestRefreshRemakesNothing` 会以引擎的重建计数抓到它。
- 新增的可见文案用中文，与现有措辞一致。

### 文件布局

根目录只保留 `main.go` 作为进程入口（`package main`，只调用 `app.Main()`）；应用实现在 `internal/app`（`package app`）内按职责分文件（状态、标签页、选择、设置、查看器、缩略图…），改哪块就找对应文件；文件清单见 [`docs/架构说明.md`](docs/架构说明.md)。界面控件在 `internal/components`，图标在 `internal/lucide`。

### 测试

- 新增行为配测试。测试文件按被测对象命名（`viewer_*_test.go`、`archive_*_test.go`）。
- 界面测试用 `ui.NewTester` + `refreshFrame(a, tt)`，它请求一帧并绘制。
- 修 bug 时优先写能复现该 bug 的测试。

## 不要做的事

- **不要重新生成更新签名密钥。** 换了密钥，所有已安装的旧版本都无法验证新更新。备份在 `C:\Users\jaign\Documents\快捷方式\sync\FlowVision-Update-Keys\`。
- **不要在本地运行安装包验证安装。** 会静默卸载用户真实安装的 FlowVision。发布后只用只读方式检查（资产列表、`SHA256SUMS`、更新清单 JSON）。
- **不要在用户工作时启动应用。** 需要实机验证时先问。
- **不要猜屏幕坐标去模拟点击。** 需要视觉确认时请用户看。
- **不要提交** `.claude/`、`build/`、`testdata/`、`*.exe`、更新密钥。
- **不要把私人照片放进仓库。** README 截图用合成图生成。

## 提交信息

中文，先说做了什么，再（必要时）说为什么。一次提交只做一件事；重构和功能改动分开，这样 review 和回滚都容易。
