<p align="center">
  <img src="docs/public/brand/logo.svg" width="320" alt="kusa">
</p>

<p align="center">
  <a href="https://github.com/NoelOrin/kusa/actions/workflows/ci.yml"><img src="https://github.com/NoelOrin/kusa/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="https://github.com/NoelOrin/kusa/actions/workflows/release.yml"><img src="https://github.com/NoelOrin/kusa/actions/workflows/release.yml/badge.svg" alt="Release"></a>
  <a href="https://github.com/NoelOrin/kusa/releases"><img src="https://img.shields.io/github/v/release/NoelOrin/kusa?color=4a7436&label=release" alt="Release version"></a>
  <a href="https://github.com/NoelOrin/kusa/releases"><img src="https://img.shields.io/github/v/release/NoelOrin/kusa?include_prereleases&color=c9a23a&label=pre-release" alt="Pre-release version"></a>
  <img src="https://img.shields.io/badge/platform-Windows%20%7C%20macOS-4a7436" alt="Platform">
  <img src="https://img.shields.io/badge/UI-Lobe%20MyGo-4a7436" alt="UI">
  <img src="https://img.shields.io/badge/license-Apache--2.0-4a7436" alt="License: Apache 2.0">
</p>

<p align="center">
  <a href="https://github.com/NoelOrin/kusa/stargazers"><img src="https://img.shields.io/github/stars/NoelOrin/kusa?style=social" alt="Stars"></a>
  <a href="https://github.com/NoelOrin/kusa/forks"><img src="https://img.shields.io/github/forks/NoelOrin/kusa?style=social" alt="Forks"></a>
  <a href="https://github.com/NoelOrin/kusa/watchers"><img src="https://img.shields.io/github/watchers/NoelOrin/kusa?style=social" alt="Watchers"></a>
</p>

<h1 align="center">kusa</h1>

<p align="center">和风点阵风格的 Minecraft 启动器 · Windows / macOS</p>

<p align="center">
  <img src="docs/public/screenshots/launch-light.png" width="720" alt="kusa 启动页（浅色）">
</p>

<p align="center">
  <img src="docs/public/screenshots/launch-dark.png" width="720" alt="kusa 启动页（深色）">
</p>

## 关于 kusa

kusa 是一款面向 Minecraft 玩家的桌面启动器，界面采用和风点阵设计。
安装、管理实例、下载资源、登录账号和启动游戏都在一个窗口里完成，无需在多个工具之间来回切换。

## 功能

- **账号登录**：支持离线、Microsoft（OAuth2 + PKCE）与 Yggdrasil 账号，支持皮肤查询与上传
- **实例管理**：管理多个游戏实例，支持版本隔离、扫描分类、mod 解析与导出
- **版本与加载器**：支持 Fabric、Forge、NeoForge、OptiFine、LiteLoader、LabyMod 等；Java 自动探测与安装
- **资源下载**：从 Modrinth / CurseForge 检索 mod、整合包、资源包、光影、数据包与世界，依赖自动解析
- **整合包导入**：支持标准版本压缩包，以及 HMCL、MultiMC、CurseForge、Modrinth、MCBBS 整合包格式
- **内存自动分配**：根据物理内存、可用内存、加载器档位与 mod 数量自动计算合适的分配值，也可手动指定
- **联机与服务器**：服务器列表、McPing 延迟检测、EasyTier 隧道与房间
- **主题外观**：9 套和风色板、浅色 / 深色切换、自定义主题编辑器；默认「草」主题采用若草绿与像素字标
- **多源下载**：BMCLAPI / MirrorZ / 官方源自动排序，支持断点续传、分段下载与限速
- **更新与诊断**：启动日志与崩溃分析，更新清单支持 sha256 与可选 Ed25519 验签

## 下载

前往 [Releases](https://github.com/NoelOrin/kusa/releases) 下载对应系统与架构的安装包：

| 系统 | 架构 | 产物 |
| --- | --- | --- |
| Windows | amd64 / arm64 | `kusa-<版本>-windows-<架构>.zip` |
| macOS | amd64 / arm64 | `kusa-<版本>-darwin-<架构>.tar.gz` |

每个 Release 附带 `SHA256SUMS.txt`，下载后可校验文件完整性。

## 使用

1. 解压后运行 `kusa`（Windows 为 `kusa.exe`），无参数启动界面。
2. 在「账号」页添加离线、Microsoft 或 Yggdrasil 账号。
3. 在「下载」页选择游戏版本与加载器，或导入现有整合包。
4. 在「实例」页选择实例，按需调整内存与 Java 设置。
5. 回到「启动」页点击「启动游戏」。

### 内存分配

设置 → 启动的内存分配默认「自动」，也可切换为「手动」并填写 256–65536 MB。
实例设置可选「跟随全局 / 自动分配 / 自定义」，优先级为实例自定义 > 实例自动 > 全局手动 > 全局自动。

### 主题与外观

设置 → 启动器 → 个性化可在 9 套和风色板之间切换：
草（默认）、朱、藍、抹茶、山吹、藤、桜、墨、常磐；左下角按钮可随时切换浅色 / 深色并记住选择。

主题是数据：把 `themes/*.json` 放进数据目录即可自定义品牌色、任意颜色 token、明暗模式、背景图、不透明度与毛玻璃材质；
也可在自定义主题编辑器中调整并即时预览。完整字段见 [主题文件说明](examples/themes/README.md)。

## 开源协议

本项目采用 [Apache License 2.0](LICENSE) 开源。

## 反馈与贡献

- 遇到问题或有建议：[Issues](https://github.com/NoelOrin/kusa/issues)
- 查看版本与更新日志：[Releases](https://github.com/NoelOrin/kusa/releases)
- 使用与功能说明：[文档站](https://noelorin.github.io/kusa/)
- 参与开发、构建与发布流程：[开发文档](docs/development.md)

---

<p align="center">
  <sub>kusa · 从一棵草开始，长出一个世界。</sub>
</p>