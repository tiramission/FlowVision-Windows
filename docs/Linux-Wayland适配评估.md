# Linux（仅 Wayland）适配评估

> **状态：评估存档，未排期。** 本文记录一次可行性评估的结论与依据，**不构成实施承诺**。若将来真的动手，以届时的代码为准——本文的数字和函数清单会随 Windows 版演进而过期。

评估对象：`v1.17.0` 之后的 `main`（`git archive HEAD` 的干净副本，避开工作区进行中的改动）。
评估方式：只读的交叉编译 + 依赖与调用点分析，未改动任何代码。

## 1. 结论

**中等偏大，但不是重写。** 技术选型恰好对 Linux 友好：业务层、UI 绘制层、SMB、远程读取全部是纯 Go，框架层（MyGo）已有成熟的 Linux 后端。真正的工作集中在少数几个 Windows 专有能力的替换上，而**仅做 Wayland 反而比 X11 更容易**——最难的全局鼠标钩子在 Wayland 上不存在，于是从"实现它"变成"删掉它"。

| 阶段 | 内容 | 估计 |
|---|---|---|
| MVP | 图片浏览能跑 | 3–4 天 |
| 功能可用 | + 凭据、缩略图回退、沉浸光标、打包 | 10–16 天 |
| 对齐 Windows 版质量 | + 真机联调打磨 | 约 20 天 |

**三个必须接受的功能降级**：物理鼠标侧键、全局指针轮询的精度、缩略图按需缩放性能。

## 2. 技术前提：框架层已经就绪

这一节是评估的立足点——如果 MyGo 没有 Linux 后端，下面的所有估算都不成立。

| 层 | 状态 |
|---|---|
| MyGo Linux 后端 | ✅ `internal/linux/` **18,568 行**，GTK/GLib，**Wayland-first** |
| Onevra 组件 | ✅ 纯 Go，无 Windows 调用 |
| `ui` 绘制层 | ✅ Go 侧虚拟化绘制，非 WebView |
| `go-smb2` | ✅ 纯 Go（只用 `syscall.ENOTDIR`，两个平台都有） |
| 视频播放 | ✅ MyGo 有 GStreamer 后端（`ui/video/gst_linux.go`，721 行） |

MyGo 的 Linux 后端已明确处理 Wayland：

- `gdk_wayland_window_announce_csd`：告诉 compositor 窗口自绘装饰
- `wl_surface` 获取（`gdk_wayland_window_get_wl_surface`）
- 全局快捷键走 `org.freedesktop.portal.GlobalShortcuts`（`hotkey_portal.go`）
- 源码注释直言：**"Wayland compositors do not tell where windows are"**

结论：**框架层不需要补 Wayland 支持**，只需要在 Wayland 的约束下重写上层逻辑。

## 3. Wayland 的硬约束

Wayland 的安全模型：应用不能查询全局指针位置、不能读其他进程输入、不能 hook 全局输入。这决定了后面每一项的可行性。

| 能力 | Wayland |
|---|---|
| 全局指针位置（屏幕坐标） | ❌ 不可能 |
| 窗口内指针位置 | ✅ 事件驱动可用 |
| 全局键盘状态查询 | ❌ 不可能 |
| 全局鼠标 hook | ❌ 不可能 |
| 强制设置光标 | ⚠️ 仅窗口内、事件响应时 |
| 窗口是否前台 | ❌ 不可能 |
| `/proc/meminfo` | ✅ |
| 剪贴板 | ✅（GDK，有焦点时） |
| 回收站 | ✅（FreeDesktop 规范） |

## 4. 实测：交叉编译的真实缺口

在干净副本上执行 `GOOS=linux GOARCH=amd64 go build -tags mygo_nowebview ./...`，报错集中在**没有平台后缀**的文件上——它们会被 Linux 一起编译：

```
remote_creds.go:24: undefined: syscall.NewLazyDLL
win32.go:17:      undefined: syscall.NewLazyDLL
win32.go:217:     undefined: syscall.UTF16FromString
win32.go:245:     undefined: syscall.UTF16PtrFromString
win32.go:249:     undefined: syscall.GetFileAttributes
win32.go:273:     undefined: syscall.NewLazyDLL
viewer_side_mouse.go:28: undefined: syscall.NewCallback
```

把这些文件移开后，剩余缺口是**确定且可枚举**的符号缺失：

```
actions.go:90:  undefined: setClipboardText
actions.go:140: undefined: recycle
actions.go:150: undefined: isReparsePoint
app.go:1827:    undefined: cursorPosition
app.go:1832:    a.installViewerSideMouseHook undefined
app.go:2030:    undefined: cursorPosition
app.go:2048:    undefined: restoreCursorOverWindow
app.go:2055:    undefined: cursorAtWindowVerticalEdge
app.go:2091:    a.stopViewerSideMouseHook undefined
dir.go:319:     undefined: isHidden
```

**这是好消息**：不是"不知道要改多少"，而是清单摆在那里。

需要加 `_windows` 后缀的四个文件：

| 文件 | 行数 | 性质 |
|---|---:|---|
| `win32.go` | 341 | 13 个 Win32 封装 |
| `viewer_side_mouse.go` | 311 | 低级鼠标钩子（`SetWindowsHookEx`） |
| `remote_creds.go` | 278 | DPAPI 加密 |
| `thumb_ico.go` | 94 | 纯 Go，但只服务 Windows 格式 |

项目规模参照：Go 代码 **32,057 行**，测试 **10,446 行**。

## 5. 逐项落地

### 5.1 简单（约 1–2 天）

| 项 | Linux 方案 |
|---|---|
| `totalMemoryBytes` | 读 `/proc/meminfo` |
| `isHidden` | 点文件前缀（Linux 无隐藏属性） |
| `isReparsePoint` | `os.Lstat` + `ModeSymlink` |
| `recycle` | FreeDesktop 回收站规范 |
| `setClipboardText` | GDK 剪贴板（MyGo 已有 `internal/linux/clipboard.go`） |

### 5.2 中等（约 3–4 天）

| 项 | Linux 方案 | 说明 |
|---|---|---|
| `windowDeviceScale` | GDK scale factor | 直接可查 |
| `cursorPosition` | **改用 `Element.PointerPosition()`** | MyGo 已提供窗口内相对坐标 |
| `cursorAtWindowVerticalEdge` | 同上，相对坐标算边缘带 | 逻辑不变，换坐标源 |
| `restoreCursorOverWindow` | 事件驱动时设 cursor | 只能被动响应 |

**关键洞察**：`cursorPosition` 的两个调用点（打开查看器时建立基线、沉浸态轮询是否移动）**只需要窗口内坐标**，不需要屏幕坐标。`Element.PointerPosition()` 完全够用——这块比 X11 方案更简单。

`windowVerticalEdgeHit` 是纯算术（无系统调用），可直接复用。

### 5.3 必须放弃：侧键鼠标钩子

`viewer_side_mouse.go` 用 `WH_MOUSE_LL`（全局低级钩子）接收所有进程的鼠标事件。**Wayland 下物理上不存在**——不向应用暴露其他应用的输入。

连带消失的符号（已验证在别处无调用点）：

- `asyncKeyDown`（全局键盘状态）
- `windowForeground`（窗口是否前台）
- `bindingHeld` / `bindingModsMatch`（按键状态匹配）

这些只服务侧键系统。

**两种处理方式**：

| 方案 | 做法 | 代价 |
|---|---|---|
| **A（推荐）** | 删除物理侧键录制与识别，改为普通键盘快捷键 | 净减约 400–500 行：`viewer_side_mouse.go` 全部 + 4 个设置字段（`SidePrev`/`SideNext`/`SidePrevHold`/`SideNextHold`）+ 设置页「鼠标侧键」分组 |
| B | 保留字段，Wayland 下静默不生效 | 保留死代码，设置页出现无效项——不建议 |

### 5.4 沉浸光标精度下降

Windows 版靠轮询**全局指针坐标**判断静止（`app.go:2030` 附近）。Wayland 下没有全局坐标：指针在窗口上移动才有事件，移出窗口后应用不知道它去哪了。

**影响**：光标静置 2.5 秒隐藏的逻辑，在指针离开窗口后无法准确计时。可用「最后事件时间」近似，但边界行为与 Windows 版不同。**约 0.5–1 天调整，无法完全对齐**。

沉浸边缘浮出（顶部/底部 64 DIP）不受影响——指针在窗口内时边缘判断可行。

### 5.5 凭据存储：DPAPI → libsecret

`remote_creds.go` 里只有 `protectSecret` / `unprotectSecret` 真正依赖 DPAPI，其余约 200 行是逻辑代码可复用。

**做法**：抽出加密接口，Windows 用 DPAPI，Linux 用 libsecret（cgo 或 D-Bus 直连）。**约 150 行 + 一个新依赖**。

## 6. 功能降级

### 6.1 缩略图：没有 WIC 对等物（最大损失）

| Windows 组件 | 行数 | 作用 |
|---|---:|---|
| `thumb_wic_windows.go` | 494 | `IWICBitmapSourceTransform` **按需缩放解码** |
| `thumb_shell_windows.go` | 175 | HEIC / RAW / ICO 格式扩展 |

Linux 上：

- **纯 Go 路径可用**（`renderThumbGo` 已存在，支持 JPEG/PNG/GIF/BMP/TIFF/WebP）
- **失去按需缩放**：大图必须全解压再缩放。按项目自己的基准，24 MP 单张 **71–75 ms → 165 ms**（WIC 缩放解码带来 2.3× 提速）
- **HEIC / AVIF / RAW 无支持**（无系统 codec）

替代选项：

| 方案 | 效果 | 代价 |
|---|---|---|
| 不写替代，接受纯 Go 回退 | 功能可用，性能回退 | 1 天 |
| `gdk-pixbuf` | GTK 自带，格式有限 | 1–2 天 |
| `libvips` | 最快，接近 WIC 体验 | 3–5 天 + cgo 构建链 |

### 6.2 其他降级

| 项 | Linux 现状 |
|---|---|
| Windows 11 snap layouts | 无对等物（GTK 无此概念），删除该功能 |
| 自绘标题栏 | MyGo 支持 `TitleBarHidden` + CSD，需真机验证装饰行为 |
| 资源管理器集成 | 换 `xdg-open` / 文件管理器 |
| `flowvision-setup.exe` | 换 `.deb` / AppImage / Flatpak，MyGo 打包需验证 |
| 签名更新 | 更新源与签名机制跨平台可用，但需为 Linux 产出独立归档 |

## 7. 工作量汇总

| 类别 | 内容 | 估计 |
|---|---|---|
| 机械改名 | 4 个文件加 `_windows` 后缀 + stub | 0.5 天 |
| `win32.go` Linux 版 | 8 个函数（排除侧键相关） | 2–3 天 |
| **删除侧键系统** | `viewer_side_mouse.go` + 设置项 + 绑定模型 | 1–2 天（净删代码） |
| 沉浸光标适配 | 用事件时间近似全局轮询 | 0.5–1 天 |
| 凭据存储 | DPAPI → libsecret | 1–2 天 |
| 缩略图 | 纯 Go 回退（或 libvips） | 1 天 / 3–5 天 |
| 测试适配 | 10,446 行测试中 4 个文件依赖 Windows | 1–2 天 |
| 打包发布 | AppImage/Flatpak + CI 加 Linux runner | 1–2 天 |
| 真机联调 | GTK/Wayland 桌面实测 | 2–4 天 |

**合计约 10–16 人日**（纯开发，不含测试轮次），比 X11+Wayland 双支持略少——不用写 XInput2，反而删代码。

### 建议阶段

1. **MVP（3–4 天）**：改名 + `win32.go` 的 8 个函数 + 删侧键 → 图片浏览可用
2. **功能可用（+6–8 天）**：凭据 + 缩略图回退 + 沉浸光标
3. **发布（+2 天）**：打包 + CI。建议 **Flatpak**——能把 GStreamer / libsecret / GTK 版本钉死，避开发行版碎片化

## 8. 与 X11 方案的对比

| 维度 | X11 | 仅 Wayland |
|---|---|---|
| 侧键 hook | 需写 XInput2（2–4 天，最难） | **删除**（净减代码） |
| 全局指针 | `QueryPointer` 可用 | 只能用窗口内事件 |
| 光标控制 | `XDefineCursor` 可用 | 仅事件驱动 |
| 全局键盘状态 | `XQueryKeymap` 可用 | 不可能 |
| 双实现负担 | 有 | 无 |

**仅 Wayland 反而更容易**，因为最难的侧键 hook 变成「删掉它」。

## 9. 需要拍板的决策

**侧键功能是「彻底删除」还是「改成可自定义的键盘快捷键」？**

- 前者净减代码，最省事
- 后者保留功能，但需改设置页与绑定模型，多约 1 天

这个决定影响 `viewer_side_mouse.go`、`settings.go`、`settings_ui.go` 三处，建议在动手前定。

## 10. 风险

1. **Wayland 下光标与边缘行为的近似实现**：无法与 Windows 版完全一致，属于平台差异而非缺陷，需要在文档和 UI 文案上如实说明。
2. **MyGo Linux 后端的真实成熟度**：18.5k 行说明投入很大，但 GStreamer 视频、剪贴板、portal 集成在真实桌面上的稳定性未知。这是**外部依赖风险**，不受本项目控制。
3. **缩略图性能回退是用户可感知的体验下降**，不是纯技术债。若 Linux 用户主要浏览大图库，落差会明显。
4. **发行版碎片化**：GStreamer / libsecret / GTK 版本各异，Flatpak 最省心但体积大。
5. **双平台维护成本**：一旦 Linux 版存在，每个新功能都要考虑两套平台实现，长期成本高于一次性移植成本。

## 11. 如果将来要做

建议的顺序（对 Windows 版也是纯收益）：

1. 先把 `win32.go` 和 `viewer_side_mouse.go` 拆成平台文件——架构更干净，Windows 版行为不变
2. 再补 Linux 实现，从简单的 8 个函数开始
3. 侧键按第 9 节的决策处理
4. 缩略图先接受回退，性能不够再上 libvips
5. 打包从 Flatpak 起步

**不要一开始就追求功能对等。** 先跑通图片浏览，验证 MyGo 的 Wayland 后端在真实桌面上确实可用，再决定是否继续投入。
