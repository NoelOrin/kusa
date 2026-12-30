# 下载与安装

## 系统与架构

kusa 支持 Windows 与 macOS，均为 amd64 / arm64 双架构，单个可执行文件，无需安装 WebView。

| 系统 | 架构 | 产物 |
| --- | --- | --- |
| Windows | amd64 / arm64 | `kusa-<版本>-windows-<架构>.zip`（内含 `kusa.exe`） |
| macOS | amd64 / arm64 | `kusa-<版本>-darwin-<架构>.tar.gz`（内含 `kusa`） |

## 下载

前往 [GitHub Releases](https://github.com/NoelOrin/kusa/releases) 选择版本：

- **稳定版**：`rc` 与正式版，日常使用选它；
- **开发版**：`alpha` 预发布，想尝鲜新功能时选它。

每个 Release 附带 `SHA256SUMS.txt`。下载后在同一目录校验：

```bash
# macOS
shasum -a 256 -c SHA256SUMS.txt

# Windows（Git Bash / WSL）
sha256sum -c SHA256SUMS.txt
```

## 首次启动

1. 解压压缩包到任意目录，运行 `kusa` / 双击 `kusa.exe`；
2. 在「账号」页添加离线、Microsoft 或 Yggdrasil 账号；
3. 在「下载」页选择游戏版本与加载器，或导入已有整合包；
4. 在「实例」页调整内存与 Java 设置；
5. 回到「启动」页点击「启动游戏」。

## 数据与配置

配置保存在数据目录的 JSON 中，主题是数据文件，详见[主题与外观](/guide/themes)与[设置说明](/guide/configuration)。

## 更新

启动器内置更新检查，可在设置 → 软件更新中选择切换到稳定版或开发版渠道，详见[更新与渠道](/guide/updates)。
