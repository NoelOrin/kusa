# 下载与安装

<Downloads />

## 系统与架构

kusa 支持 Windows（amd64）与 macOS（arm64），单个可执行文件，无需安装 WebView。

| 系统 | 架构 | 产物 |
| --- | --- | --- |
| Windows | amd64 | `kusa-<版本>-windows-amd64.exe` |
| macOS | arm64 | `kusa-<版本>-darwin-arm64.dmg`（内含 `kusa.app`） |

## 产物命名格式

| 平台 | 产物名 |
| --- | --- |
| Windows x64 | `kusa-<版本>-windows-amd64.exe` |
| macOS Apple Silicon | `kusa-<版本>-darwin-arm64.dmg` |

其中 `<版本>` 是去掉前缀 `v` 的 tag，例如 `0.1.0-rc.1`、`0.1.0-alpha.1`、`0.1.0`。

每个 Release 附带 `SHA256SUMS.txt`。下载后在同一目录校验：

```bash
# macOS
shasum -a 256 -c SHA256SUMS.txt

# Windows（Git Bash / WSL）
sha256sum -c SHA256SUMS.txt
```

## 首次启动

1. Windows 直接运行下载的 `.exe`；macOS 打开 `.dmg`，将 `kusa.app` 拖入「应用程序」后运行；
2. 在「账号」页添加离线、Microsoft 或 Yggdrasil 账号；
3. 在「下载」页选择游戏版本与加载器，或导入已有整合包；
4. 在「实例」页调整内存与 Java 设置；
5. 回到「启动」页点击「启动游戏」。

## 数据与配置

配置保存在数据目录的 JSON 中，主题是数据文件，详见[主题与外观](/guide/themes)与[设置说明](/guide/configuration)。

## 更新

启动器内置更新检查，可在设置 → 软件更新中选择切换到稳定版或开发版渠道，详见[更新与渠道](/guide/updates)。