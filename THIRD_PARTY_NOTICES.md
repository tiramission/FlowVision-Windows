# Third-party notices

FlowVision for Windows is distributed under GPL-3.0. The following third-party
components are included in the binary or used at build time.

## Onevra (组件代码已并入本仓库)

- Project: https://github.com/oneo-me/onevra
- Used for: 界面控件与交互组件，代码位于 `internal/components`。
- License: MIT

本仓库不再依赖 `github.com/oneo-me/onevra` 模块；需要的组件代码复制到
`internal/components` 后按本仓库的 MyGo 版本适配。

```
MIT License

Copyright (c) 2026 ONEO

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```

## Lucide Icons

- Project: https://lucide.dev
- Used for: 86 vector icons in `internal/lucide`, generated from upstream SVG.
- License: ISC（见 `internal/lucide/LICENSE`）

## MyGo

- Project: https://github.com/egoist/mygo
- Used for: native window, `ui` widgets, video, menus.
- License: MIT

```
MIT License

Copyright (c) 2026 MyGo contributors

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```

## Other Go dependencies

Other transitive Go modules are listed in `go.mod` / `go.sum`. Their license
texts are available in the corresponding upstream repositories and in the Go
module cache used to build this release.

This notice is informational; the GPL-3.0 license in `LICENSE` governs the
FlowVision source as a whole. The MIT and BSD licenses above apply only to
their respective components.

## LXGW Neo XiHei（霞鹜新晰黑）

- Project: https://github.com/lxgw/LxgwNeoXiHei
- Version: v1.309（2026-11-11），文件 `LXGWNeoXiHei.ttf`
- Used for: 默认界面字体。随应用安装在资源目录的 `fonts/` 下（`resources/fonts`），
  启动时注册为 `LXGW Neo XiHei`；关于窗口显示当前界面字体。设置里可切换为系统字体
  或导入本机的其他字体，导入文件只保存在用户数据目录，不随应用分发。
- License: IPA Font License 1.0（https://opensource.org/licenses/IPA/ 或
  https://moji.or.jp/ipafont/license ）。协议全文随字体放在
  `resources/fonts/LICENSE.md`，构建后位于资源目录的 `fonts/LICENSE.md`。

本字体是 IPA 字体（IPAex Gothic）的衍生字体，版权归 IPA 与 LXGW 所有：

```text
Copyright(c) 2021-2026 LXGW;
Information-technology Promotion Agency, Japan (IPA), 2003-2019.
You must accept "https://opensource.org/licenses/IPA/" to use this product.
```

字体按官方发布的原文件分发，未做子集化、格式转换或改名。按 IPA Font License
1.0 第 3 条第 1 款第 2 项，衍生字体再分发时必须提供恢复为 IPA 原始字体的方法：

1. 从 https://moji.or.jp/ipafont/ipafontdownload/ 下载 IPAex 字体；
2. 用其中的 `IPAexGothic.ttf` 替换资源目录 `fonts/` 下的 `LXGWNeoXiHei.ttf`
   （删除该文件则界面回退系统字体）；
3. 重启应用。应用按字体文件自身的名称表注册字体，替换后无需修改代码。

该文件不属于 GPL-3.0。
