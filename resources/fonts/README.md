# 界面字体

这里随应用分发 **LXGW Neo XiHei（霞鹜新晰黑）** 的官方发布文件，作为默认界面
字体。应用启动时读取 `fonts/` 目录中的字体文件，按文件自带的名字注册；目录为空
或没有可读的字体文件时，「随应用」选项回退为系统字体。设置「外观 → 界面字体」
可以切换系统字体或导入本机字体，导入的文件放在用户数据目录的 `fonts/` 下。

```text
resources/fonts/
  LXGWNeoXiHei.ttf   7.1 MB   （v1.309 官方原文件，未做任何修改）
  LICENSE.md                  （IPA Font License 1.0 原文）
```

## 来源与许可

- 项目：https://github.com/lxgw/LxgwNeoXiHei
- 版本：v1.309（2026-11-11），取自发布页的 `LXGWNeoXiHei.ttf`
- 许可：IPA Font License 1.0（https://opensource.org/licenses/IPA/），全文见
  同目录的 `LICENSE.md` 与 `THIRD_PARTY_NOTICES.md`。

本字体是 IPA 字体（IPAex Gothic）的衍生字体。按许可协议要求：

- 字体文件按官方原样分发，**不得**子集化、转换格式或更改字体名；
- 许可协议随字体一并分发；关于窗口注明字体来源；
- 用户需能自行恢复为 IPA 原始字体：从 https://moji.or.jp/ipafont/ipafontdownload/
  下载 IPAex Gothic，用其中的 `IPAexGothic.ttf` 替换本目录的 `LXGWNeoXiHei.ttf`
  （或删除字体文件，让界面回退系统字体）。应用按字体文件自身的名称注册，替换后
  无需改代码。