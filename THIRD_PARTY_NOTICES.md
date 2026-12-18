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

## MiSans（可选）

- Project: https://hyperos.mi.com/font/zh
- Used for: the interface font, when the build ships it in `resources/fonts`.
- License: MiSans 字体知识产权许可协议（小米科技有限责任公司）。字体按官方发布
  的原文件使用，未做子集化、转换或改名；About 窗口与本文档注明使用了 MiSans。
  随应用分发的字体文件不属于 GPL-3.0。
