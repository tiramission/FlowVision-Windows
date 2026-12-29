# FlowVision for Windows

[![Release](https://img.shields.io/github/v/release/tiramission/FlowVision-Windows?label=release)](https://github.com/tiramission/FlowVision-Windows/releases/latest)
[![License](https://img.shields.io/badge/license-GPL--3.0-blue)](LICENSE)
[![Platform](https://img.shields.io/badge/platform-Windows%2010%2F11%20x64-lightgrey)](#下载与安装)
[![Listed on Awesome MyGo](https://awesomemygo.dev/badge.svg)](https://awesomemygo.dev/apps/flowvision-for-windows)

把本地图片和视频变成可浏览、可沉浸查看的瀑布流。

FlowVision for Windows 是 [netdcy/FlowVision](https://github.com/netdcy/FlowVision)（macOS，Swift/AppKit）的 Windows 重写版：**Go + MyGo 原生界面**，不使用 WebView2、HTML 或 JavaScript，也不需要 cgo、Swift 或 Xcode。

![瀑布流浏览](docs/images/grid.jpg)

## 下载与安装

从 [Releases](https://github.com/tiramission/FlowVision-Windows/releases/latest) 下载 `flowvision-setup-<version>-amd64.exe`，或运行一行安装脚本：

```powershell
irm https://github.com/tiramission/FlowVision-Windows/releases/latest/download/install.ps1 | iex
```

安装包写入 `%LOCALAPPDATA%\Programs\FlowVision`，按当前用户安装，不需要管理员权限。安装版启动后自动检查一次签名更新。不需要安装时也可以解压 `flowvision-<version>-windows-amd64.tar.gz` 直接运行便携版，数据保存在 exe 旁的 `data\` 目录。

## 界面

| 查看器 | 设置 |
|---|---|
| ![查看器](docs/images/viewer.jpg) | ![设置](docs/images/settings.jpg) |

暗色主题：

![暗色主题](docs/images/dark.jpg)

界面采用 MyGo `plugins/glass` 的 Liquid Glass 设计——随主题变化的柔和环境背景，侧栏、标题栏、工具栏、状态栏、弹窗和常用控件都是半透明磨砂玻璃，强调色为系统蓝（浅色 `#0067c0`、深色 `#4cc2ff`），查看器为中性暗房。基于 MyGo 1.0 的信号驱动模型：视图只构建一次，只有变化的绑定重画。

## 功能

### 浏览

- **瀑布流**：按窗口宽度和缩略图尺寸计算列数，按图片宽高比分配最短列；只绘制可见卡片、只请求可见缩略图，大目录也能流畅滚动。
- **文件夹与标签页**：子文件夹作为卡片进入；名称、日期、大小、类型排序；递归模式生成纯媒体墙；多标签页各自保存路径、历史、排序、搜索、选中和滚动位置。
- **媒体筛选**：命令栏常驻「全部 / 视图 / 图片 / 视频」分段控件；每个标签页独立记忆筛选，文件夹始终保留，筛选与搜索叠加。
- **补载状态**：状态栏右侧常驻一个胶囊，统一以「补载」开头说明当前文件夹的缩略图补载：进行中显示百分比，可点开查看进度并取消；其余状态说明「为什么不补」——`就绪`、`按需`（网络文件夹或超过张数上限）、`关闭`、`已停止`、`失败`。

### 查看器

- **渐进载入**：打开瞬间用网格缩略图占位，随即显示 2560 px 预览；相邻预览就绪后在后台自动解码当前图的原图（可在设置里关闭）。
- **真正的 1:1**：`100%` 按屏幕**物理像素**算——150% 缩放的屏上也是 1 个图像像素对 1 个设备像素。按需解码原图，不设像素上限。
- **底栏读数**：常驻三项——当前是**缩略图**、**大图**还是**原图**，**前后图预取**进度，以及**缩放比**。沉浸模式下控制栏淡出后，三项缩成照片角上一枚深色胶囊，静置 2 秒隐去，任何一项变化立刻回来；胶囊穿透点击，不挡拖动。
- **长按手势**：左键长按临时放大到 100% 并可拖动，松开回到原缩放；右键长按临时适合窗口。两者都能在设置里改成「保持」或关闭。
- **操作**：缩放（滚轮/触控板以指针为锚点）、旋转、拖动平移、居中、适应窗口、实际大小。拖动和精确滚动不会把图片完全移出画布。
- **视频**：原生解码播放，支持拖动进度、±10 秒、0.5×–2× 倍速、静音和循环；信息卡显示时长、大小、分辨率、帧率与随播放位置变化的实时码率。

### 位置

- **远程位置（只读）**：侧栏「远程」可添加 SMB 或 WebDAV 位置，连接完全在应用进程内建立——不映射盘符、不创建系统会话、不写凭据管理器，资源管理器看不到也访问不了。可起别名；写操作在右键菜单和快捷键里都不出现，服务层也会拒绝。远程视频经应用内的本机回环 HTTP 服务播放。
- **压缩包**：zip / 7z / rar 当作虚拟文件夹浏览，包内条目照常出缩略图、开查看器、播放视频。只读，不能收藏。
- **收藏夹**：一个虚拟目录，只收图片和视频。文件不复制不移动，条目指向原文件，所以本机、NAS、WebDAV 上的照片可以混在同一个视图里；在里面打开查看器，前后翻页就在收藏集内。
- **收藏的路径**：「收藏」区里收藏夹下面的条目是文件夹位置，点路径栏的星标加入。它和收藏夹是两份独立的清单：收藏文件夹不会出现在收藏夹里，也不计入它的条目数。

### 操作

- **多选**：`Ctrl+点击`、`Shift+点击`、`Ctrl+M` 或右键「选择…」进入；「选择…」提供全选、按类型选择、选择同类、反向选择。
- **文件操作**：回收站删除、永久删除、重命名、新建文件夹、资源管理器定位、默认程序打开、复制路径。
- **签名更新**：Ed25519 校验，支持增量补丁；应用内中文更新面板负责检查、显示发布说明、下载进度、安装与重启。
- **界面字体**：默认使用随安装包分发的霞鹜新晰黑；设置「外观 → 界面字体」可选系统默认、系统字体或导入本机的 `.ttf` / `.otf` / `.ttc` 字体（复制到数据目录的 `fonts/`，下次启动继续生效）。

## 快捷键

| 场景 | 按键 |
|---|---|
| 浏览 | `W` 上一级 · `S` 返回 · `A` 上一文件夹 · `D` 下一文件夹 · `F5` 刷新 · `Ctrl+M` 多选 · `Space` 收藏 |
| 标签与搜索 | `Ctrl+O` 打开文件夹 · `Ctrl+T` 新建标签 · `Ctrl+W` 关闭标签 · `Ctrl+F` 搜索 |
| 布局 | `Ctrl+B` 侧栏 · `Ctrl+R` 递归 · `Ctrl+=` / `Ctrl+-` 缩略图大小 · `Ctrl+,` 设置 · `F11` 全屏 · `F1` 帮助 |
| 网格 | 方向键移动 · `Home`/`End` 首尾 · `Enter`/`Space` 打开 · `Delete` 回收站 · `F2` 重命名 · `Ctrl+A` 全选 |
| 图片查看器 | `←`/`→` 翻页 · `Ctrl+←`/`Ctrl+→` 跨文件夹 · `+`/`-` 缩放 · `0` 适应窗口 · `1` 实际大小 · `C` 居中 · `R`/`Shift+R` 旋转 · `I` 信息 · `F11` 沉浸 · `Esc` 关闭 |
| 查看器鼠标 | 长按左键临时 100% · 长按右键临时适合窗口 · 侧键上一张/下一张 · 滚轮以指针为锚点缩放 |
| 视频查看器 | `Space` 播放/暂停 · `J`/`L` 或 `Shift+←`/`Shift+→` ±10 秒 · `M` 静音 · `F11` 切换沉浸 |

## 从源码构建

需要 Go 1.27+。国内网络建议设置代理：

```powershell
$env:GOPROXY = "https://goproxy.cn,direct"
$env:GOFLAGS = "-tags=mygo_nowebview"
go tool mygo build -platform windows/amd64
```

产物在 `build\windows-amd64\`：`FlowVision.exe`、`flowvision-setup-<version>-amd64.exe`、更新归档、`update-windows-amd64.json`、`install.ps1`。

直接 `go build` 可用于本地调试，但不会注入更新公钥，因此更新面板会说明此构建不可自更新：

```powershell
go build -trimpath -tags mygo_nowebview -ldflags "-H=windowsgui -s -w" -o FlowVision-dev.exe .
```

带本地调试端点的构建（release 不包含）：

```powershell
go build -tags "debug mygo_nowebview" -o fvdebug.exe .
```

**数据目录**

所有非程序文件集中放在一个数据目录：设置 `settings.json`、导入字体 `fonts/`、日志 `logs/`、远程凭据 `remote-credentials.json`、窗口状态 `window-state.json`，以及缩略图缓存 `thumbs/`（网格卡片）和 `previews/`（查看器 2560 预览），共用一个缓存上限额度。

- 安装版（setup）：`%LOCALAPPDATA%\FlowVision`。旧版放在 `%APPDATA%\FlowVision` 的设置、字体、日志、凭据和窗口状态会在首次启动时自动迁入，已有同名文件不覆盖。
- 便携版（非 setup，包括解压 `flowvision-<version>-windows-amd64.tar.gz` 或直接构建的 exe）：可执行文件所在目录的 `data\`；若该目录不可写，会回退到 `%LOCALAPPDATA%\FlowVision`。`go run` / `go test` 的临时可执行文件使用工作目录下的 `data\`。
- 安装目录：`%LOCALAPPDATA%\Programs\FlowVision`。

## 测试

```powershell
go test -tags mygo_nowebview ./...
```

350+ 个测试，覆盖目录扫描、自然排序、递归与隐藏文件、缩略图缓存与并发生成、EXIF、设置合并、Windows 保留名、文件操作、文件夹卡片、查看器翻页与缩放、指针锚定缩放、长按手势、侧键翻页、沉浸边缘命中、视频控件与码率、自绘标题栏、设置页、压缩包浏览、远程后端，以及界面不被无谓重建（以引擎的重建计数为证）。

真实窗口回归通过 debug 构建的本地端点完成（`/ready`、`/state`、`/shot`、`/command`），覆盖多种窗口尺寸与主题、瀑布流滚动与恢复、多标签、最大化/全屏、查看器沉浸、设置、文件操作、菜单快捷键和窗口控制。

性能基准需要本地语料，默认不随仓库分发：

```powershell
python tools/make_thumb_corpus.py --full
pwsh tools/bench_thumb.ps1 -Go "C:\path\to\go.exe" -Backend auto
pwsh tools/bench_viewer.ps1 -Go "C:\path\to\go.exe" -Runs 10 -Out docs\viewer-bench-app.json
```

诊断用的环境变量：`FLOWVISION_THUMB_BACKEND=go|wic|shell|embedded` 切换缩略图后端（默认 `auto`）；`FLOWVISION_VIEWER_PREVIEW=fast|hq|legacy`、`FLOWVISION_VIEWER_SCALER=fast|hq`、`FLOWVISION_VIEWER_CACHE=off` 用于查看器的对照实验；`FLOWVISION_VIEWER_PRELOAD=off` 只用于基准隔离。

## 已知限制

| 项目 | 处理方式 |
|---|---|
| Finder 标签（xattr） | Windows 没有等价机制，改为应用内「收藏」 |
| HDR | 按 SDR 显示，不做色调映射 |
| HEIC / AVIF / RAW | 缩略图：有系统 codec 时走 WIC/Shell；无 codec 时显示占位。查看器无法预览时交系统关联程序打开 |
| 视频缩略图 | 依赖外部 `ffmpeg.exe`（PATH 或 exe 同级）；缺失时显示渐变占位图 |
| 视频播放 | 依赖本机解码器；部分 MKV/HEVC 只能外部打开 |
| 超大图 | 默认显示最长边 2,560 px 预览；1:1 按需解码原图，受单张纹理和可用内存限制 |
| 右键八向手势 | 未迁移；右键用于原生上下文菜单 |
| 系统主题实时跟随 | 启动时检测系统深浅色；运行中可在设置里立即切换主题 |
| 远程位置写操作 | 只读：不提供重命名、新建、删除、移动 |
| 收藏夹 | 虚拟目录，只收图片和视频；不复制文件，原文件被删除或移动后条目自动略过 |
| 远程位置密码 | 「记住密码」用 DPAPI 按当前 Windows 账户加密存到应用数据目录，换账户或换机器后需重新输入 |
| 远程位置证书 | HTTPS 默认校验证书；NAS 用自签名或过期证书时，可在连接设置里打开「跳过证书验证」 |

## 文档

- [架构说明](docs/架构说明.md)——文件布局、界面模型、缩略图与查看器管线、远程与压缩包、踩过的坑
- [发布流程](docs/发布流程.md)——构建、签名、GitHub Actions、更新清单
- [性能基准](docs/性能基准.md)——可对照的优化数字与测试语料
- [CHANGELOG](CHANGELOG.md)——版本历史
- [AGENTS.md](AGENTS.md)——给编码助手与贡献者的约定（改动要同步更新 CHANGELOG）

## 来源与许可

原项目 [FlowVision](https://github.com/netdcy/FlowVision) 是 macOS Swift/AppKit 应用，GPL-3.0。本仓库是独立重写，沿用 GPL-3.0，未包含上游二进制或 AppKit 代码。

界面控件与 Lucide 图标源自 [Onevra](https://github.com/oneo-me/onevra)（MIT）与 [Lucide](https://lucide.dev)（ISC），代码已放在本仓库的 `internal/components`、`internal/lucide` 中，不再依赖外部模块。界面字体为 [LXGW Neo XiHei 霞鹜新晰黑](https://github.com/lxgw/LxgwNeoXiHei)（IPA Font License 1.0，随安装包分发，字体文件与许可全文在 `resources/fonts`）。完整第三方声明见 [`THIRD_PARTY_NOTICES.md`](THIRD_PARTY_NOTICES.md)。
