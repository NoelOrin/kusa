面向开发者的结构、实现与发布说明；用户使用说明见[快速开始](/guide/)。

## 结构

依赖方向单向：`cmd → internal/cli → internal/app → internal/ui → internal/mc/* → internal/{config,net,event,log,platform,store,theme}`。
领域包不 import `ui`，`net` 不 import 业务包。

| 路径 | 职责 |
| --- | --- |
| `cmd/kusa` | 入口，零逻辑，转交 `internal/cli` |
| `internal/cli` | 命令行：`version` / `info` / `help` / `modpack import` / `update check` / `config show\|reset`，无参数启动界面 |
| `internal/app` | 组装根：单实例、装配、命令注入、配置服务与 CLI 转发；业务编排在领域包 |
| `internal/update` | 更新检查：JSON 清单 + sha256 + 可选 Ed25519 验签，公告缓存 |
| `internal/ui` | 表现层：和风点阵卡片界面，纯白底铺疏朗像素纸纹（18px 间距、2.2px 方点、若草绿 14%）与右上角像素草叶水印、44px 透明标题栏（像素草字印标 + 像素 kusa wordmark）、188px 索引侧栏（启动页顶部是主题色启动卡：账号、带圆形播放图标的白色胶囊启动按钮、分段像素进度与实例入口）、主色胶囊选中态、两行大标题（页面名 + 灰色品牌续句）、18px 圆角带柔和投影白卡与草墨公告卡（像素草叶/太阳/方块小标、像素虚线、草坡点阵插画）；界面动效基于 MyGo 弹簧与缓动（导航胶囊滑动、页面进出场、主题色过渡、按钮弹性微动效）；事件快照与命令注入 |
| `internal/ui/i18n` | 文案唯一来源，中文默认 |
| `internal/theme` | 主题：规格、内置配色、品牌色派生、token 覆写、主题文件、明暗与外观 |
| `internal/mc/version` | 版本清单目录、继承链合并、规则求值、Library/native/classpath、资源索引 |
| `internal/mc/java` | Java 多来源探测、手动路径与托管目录管理、版本约束、偏好选择、自动下载与安装 |
| `internal/mc/launch` | 启动命令拼装、会话生命周期、GPU 偏好、日志与崩溃分析 |
| `internal/mc/memory` | 内存分配：按物理内存/当前可用内存/已启用模组/加载器档位自动计算，并合并全局与实例内存策略 |
| `internal/mc/instance` | 实例管理、版本隔离、扫描分类、mod 解析、导出 |
| `internal/mc/saves` + `internal/nbt` | 存档扫描与 level.dat 基础读取、NBT 编解码 |
| `internal/mc/install` | 安装规划与执行：加载器组合解析、版本清单合并、兼容评估、恢复/回滚、断点续装、native 解压 |
| `internal/mc/loader` | Fabric / LegacyFabric / Forge / NeoForge / OptiFine / LiteLoader / LabyMod |
| `internal/mc/comp` | 资源项目：Modrinth v2 / CurseForge v1 检索（mod/整合包/资源包/光影/数据包/世界）、依赖解析、收藏、缓存、浅分页排序、下载 |
| `internal/mc/auth` | 离线 / Microsoft OAuth2+PKCE / Yggdrasil、皮肤查询与上传、加密凭据 |
| `internal/mc/modpack` | 整合包格式解析、安装与导出：标准版本压缩包 / HMCL / MultiMC / CurseForge / Modrinth / MCBBS |
| `internal/mc/link` | McPing 1.7+/旧版、服务器列表、EasyTier 隧道与房间（L1） |
| `internal/net` | 多源下载：BMCLAPI/MirrorZ/官方排序、Range 自适应分段、配额限速、队列进度；断点续传、读空闲超时自动重连、单任务取消 |
| `internal/config` | 唯一配置源，只在 `Load` 迁移与校验、`Save` 原子落盘；含启动默认参数、下载镜像、更新源与 OAuth 配置 |
| `internal/serveraddr` | Minecraft 服务器地址 `host[:port]` 解析与格式化，供配置、实例与服务器列表复用 |
| `internal/store` | 实例分类/收藏/服务器/账号元数据、加密凭据读写 |
| `internal/event` | 进程内事件总线与 7 个只读事件 topic |
| `internal/log` | `slog` 薄封装 |
| `internal/platform` | OS 能力抽象，Windows + macOS 实现（剪贴板/对话框/通知/代理/GPU/密钥保护/单实例/轻量内存查询等） |

## 内存分配

设置 → 启动的内存分配默认「自动」，也可切换为「手动」并填写 256–65536 MB；
实例设置可选「跟随全局 / 自动分配 / 自定义」，优先级为实例自定义 > 实例自动 > 全局手动 > 全局自动。
自动算法基于物理总内存与当前可用内存，为系统预留 `max(1 GiB, 总内存 10%)`，
上限取「总内存 80%」与「可用内存 − 预留」的较小值（不低于 0.5 GiB），
再按加载器档位与已启用 mod 数量上调目标值（至少为总内存 60%）；32 位 Java 上限 1 GiB，
系统内存未知时回退 2048 MB。系统内存查询走轻量平台接口（Windows `GlobalMemoryStatusEx`、
macOS `sysctl hw.memsize` + `vm_stat`），不调用 `system_profiler` 或 PowerShell CIM。

## 主题

默认主题是「草」：纯白底、暖墨文字、若草绿（`#4a7436`）主色，草字印标 wordmark、若草绿点阵纸纹、圆角白卡与主题色/墨色块，不使用渐变，标题与正文使用内嵌的思源黑体（Noto Sans SC，子集化可变字体，SIL OFL 1.1），
窗口内主背景一律为白色。设置 → 启动器 → 个性化可在 9 套和风色板之间切换：
草（默认）、朱、藍、抹茶、山吹、藤、桜、墨、常磐；每套是完整的 40 个 token，
定义在 `internal/theme/preset.go`，主色取自日本传统色。

左下角常驻明暗切换按钮可在浅色与暗色之间切换并记住选择；深色不是独立主题，而是由当前主题的 token 实时派生（底色带主题主色色相，文字与主色按深底可读性提亮）。

主题是数据：`themes/*.json` 放进数据目录即可，支持品牌色（自动派生 Primary 整族）、
按名覆写任意颜色 token、明暗模式、背景图、不透明度与毛玻璃材质。
设置 → 启动器 → 个性化里的自定义主题编辑器可直接调整这些字段：保存后写入
`themes/<主题名>.json` 与配置并立即生效，也可恢复默认主题或删除自定义主题；
内置的 9 套色板与中性主题不可被覆盖或删除。
完整字段见 [examples/themes/README.md](https://github.com/NoelOrin/kusa/blob/main/examples/themes/README.md)。

## 品牌

项目 logo 取自界面标题栏的像素字标：若草绿草字印标 + 像素 `kusa` wordmark，字模定义在 [`internal/ui/brand.go`](https://github.com/NoelOrin/kusa/blob/main/internal/ui/brand.go)。
矢量与 PNG 资产见 [`docs/public/brand/`](https://github.com/NoelOrin/kusa/tree/main/docs/public/brand)，色值与网格规格见 [品牌资产说明](https://github.com/NoelOrin/kusa/blob/main/docs/public/brand/README.md)。

## 运行

```bash
go build -o bin/kusa ./cmd/kusa
./bin/kusa              # 启动界面
./bin/kusa info         # 打印运行时环境
./bin/kusa update check # 检查更新（未配置 feed 时提示未配置）
```

## 检查

```bash
go tool golangci-lint run ./...
go vet ./...
go test ./...
GOOS=windows go build ./...
```

首次克隆后运行 `lefthook install` 安装钩子：pre-commit 会格式化暂存的 Go 文件并跑全仓 lint，失败即阻断提交；CI 同样执行 lint。

## 性能基准

`benchmark/` 只保留界面性能基准：通过 MyGo 无头软件渲染器（1280×720）逐帧渲染真实数据规模的界面快照，覆盖：

- 整帧渲染 `BenchmarkUIFrame`：启动页、版本下载、社区搜索、实例列表（60 个实例）、实时日志（512 行）、设置页、联机页。
- 状态变化重绘 `BenchmarkUIFrameUpdate`：下载/安装进度刷新、实例搜索输入、日志过滤输入。
- 日志缓冲 `BenchmarkLogRing`：push / lines 快照读取。

```bash
go test -run '^$' -bench . -benchmem ./benchmark     # 本地直接跑
bash scripts/benchmark-run.sh out.txt                # 正式参数：5 次采样、300ms
python3 scripts/benchmark-report.py report --raw out.txt --history history.json \
  --branch develop --result result.json --markdown report.md
```

- 每次对各基准的多次采样取中位数；参考数据为同分支 `benchmark-data` 分支 `history.json` 中最近三次记录，逐指标取中位数作为基线。
- 超过基线阈值即阻断（退出码 1）：`ns/op` +30%，`B/op` 与 `allocs/op` +10%。
- CI 的 `benchmark` job 在每个 PR / push 上运行并把报告写入 Step Summary 与 artifact；仅 `push` 到 `develop` / `release` 且通过时写回历史（`scripts/benchmark-history.sh`）。
- Release workflow 同样运行基准检查（alpha 参考 `develop`，其余参考 `release`），失败阻断发布；结果表通过 `BENCHMARK_NOTES` 注入 `scripts/release-notes.sh` 生成的发布说明。

## 分支管理

采用 `release` / `develop` 双分支：

| 分支 | 角色 | 发布 | 更新渠道 |
| --- | --- | --- | --- |
| `release` | 稳定分支，始终保持可发布；默认分支 | `vX.Y.Z-rc.N` / `vX.Y.Z` 正式版 | 稳定版 |
| `develop` | 开发分支，日常集成 | `vX.Y.Z-alpha.N` 预发布 | 开发版 |
| `feature/*`、`fix/*` | 从 `develop` 切出的短生命周期分支，PR 回合 `develop` | 不直接发布 | — |
| `hotfix/*` | 从 `release` 切出的线上修复分支，合并回 `release` 后再回合 `develop` | 补丁正式版 | — |

- 功能与修复先进入 `develop`；通过 CI 并确认稳定后合并到 `release`。
- `rc` / 正式版 tag 只能打在 `release` 上，`alpha` tag 只能打在 `develop` 上，release workflow 会校验 tag 所在分支。
- 更新渠道与分支对应：稳定版读取 `release` 的 rc / 正式版 Release，开发版读取 `develop` 的 alpha 预发布。

## 发布

推送 tag 触发 `.github/workflows/release.yml`：先跑检查，再交叉构建 Windows（amd64）与 macOS（arm64）产物、
生成 `SHA256SUMS.txt` 并创建 GitHub Release。版本号经 `-ldflags -X` 注入 `internal/cli.Version`。

macOS 包把 `docs/public/brand/icon.png` 打成 `AppIcon.icns` 并写入 `Info.plist` 的 `CFBundleIconFile`，
再用 `scripts/dmg-settings.py`（dmgbuild）生成带品牌背景、图标布局和卷图标的 DMG；
Windows 图标资源随 `cmd/kusa/rsrc_windows_amd64.syso` 链接进可执行文件。

双版本轨道：

| tag | 渠道 | GitHub Release |
| --- | --- | --- |
| `v1.2.3-alpha.1` | alpha（develop） | Pre-release（不更新 latest） |
| `v1.2.3-rc.1` | rc（release） | 正式 Release（latest） |
| `v1.2.3` | stable（release） | 正式 Release（latest） |

```bash
git tag v0.1.0-alpha.1 && git push origin v0.1.0-alpha.1
git tag v0.1.0-rc.1 && git push origin v0.1.0-rc.1
git tag v0.1.0 && git push origin v0.1.0
```
