# 内置界面字体

`NotoSansSC.ttf` 是 [Noto Sans SC](https://fonts.google.com/noto/specimen/Noto+Sans+SC) 可变字体（`wght 100-900`）的子集，
来源为 `google/fonts` 仓库的 `ofl/notosanssc/NotoSansSC[wght].ttf`，按 SIL Open Font License 1.1 分发，许可全文见同目录 `OFL.txt`。

## 子集范围

- ASCII 与 Latin-1/Latin Extended-A
- 常用标点、箭头、数学与几何符号、假名与全角形式
- GB2312 全部汉字（6763 个）
- 仓库源码与文档中出现的全部非 ASCII 字符

原始字体约 17.7MB，子集后约 4.16MB，保留可变字重（400/500/600/700 经 CoreText 验证有效）。
新增界面用语若超出 GB2312，可重新生成子集；缺字会回退到系统 UI 字体。
