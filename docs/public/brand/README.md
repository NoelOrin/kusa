# 品牌资产

kusa 项目 logo 取自界面标题栏的像素字标（`internal/ui/brand.go`）：若草绿草字印标 + 像素 `kusa` wordmark。

| 文件 | 用途 |
| --- | --- |
| `logo.svg` / `logo.png` | 主 logo：印标 + wordmark 横排，透明底 |
| `wordmark.svg` / `wordmark.png` | 纯字体 logo |
| `icon.svg` / `icon.png` | 1024 方形项目图标：单草字印标居中、纸白底；发布流程据此生成 macOS `.app` 的 `AppIcon.icns` |
| `dmg-background.png` / `dmg-background@2x.png` | macOS 安装盘窗口背景（660×420 / 1320×840） |

- 若草绿 `#4a7436`：印标与品牌主色
- 暖墨 `#1f251b`：wordmark
- 纸白 `#f7f6ee`：图标底
- 字模：5×7 像素格、字距 1 格；印标 11×11 像素格；主 logo 逻辑网格 41×15（四周留 2 格）；单图标按 76 px/格居中，四周留 94 px
- Windows 可执行文件的图标与版本资源是 `cmd/kusa/rsrc_windows_amd64.syso`（由 `icon.png` 经 `go-winres simply` 生成，图标组 ID 为 1，供 MyGo 窗口类加载）；macOS 安装盘布局见 `scripts/dmg-settings.py`
