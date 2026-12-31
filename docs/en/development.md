Developer-oriented structure, implementation and release notes; for user instructions see [Quick Start](/en/guide/).

## Structure

Dependencies flow in one direction: `cmd → internal/cli → internal/app → internal/ui → internal/mc/* → internal/{config,net,event,log,platform,store,theme}`.
Domain packages do not import `ui`, and `net` does not import business packages.

| Path | Responsibility |
| --- | --- |
| `cmd/kusa` | Entry point, zero logic; hands off to `internal/cli` |
| `internal/cli` | CLI: `version` / `info` / `help` / `modpack import` / `update check` / `config show\|reset`; starts the UI with no arguments |
| `internal/app` | Composition root: single instance, wiring, command injection, config service and CLI forwarding; business orchestration lives in domain packages |
| `internal/update` | Update checks: JSON manifest + sha256 + optional Ed25519 verification, announcement cache |
| `internal/ui` | Presentation layer: Japanese dot-matrix card UI with a sparse pixel-paper texture on white (18px spacing, 2.2px square dots, 14% wakakusa green), a pixel grass watermark in the upper right, a 44px transparent title bar (pixel grass seal + pixel kusa wordmark), a 188px index sidebar (with a theme-colored launch card at the top of the launch page: account, white pill launch button with a circular play icon, segmented pixel progress and instance entry), primary-color pill selection, two-line large headings (page name + muted brand continuation), 18px rounded white cards with soft shadows and grass-ink announcement cards (pixel grass/sun/block icons, pixel dashed lines, dot-matrix grassy slope illustration); UI motion uses MyGo spring and easing (nav pill sliding, page transitions, theme color transitions, button micro-interactions), event snapshots and command injection |
| `internal/ui/i18n` | Single source of UI text; Chinese by default |
| `internal/theme` | Themes: specs, built-in palettes, brand color derivation, token overrides, theme files, light/dark mode and appearance |
| `internal/mc/version` | Version manifest catalog, inheritance chain merging, rule evaluation, Library/native/classpath, asset index |
| `internal/mc/java` | Multi-source Java detection, version constraints, preference selection, automatic download and installation |
| `internal/mc/launch` | Launch command assembly, session lifecycle, GPU preference, logs and crash analysis |
| `internal/mc/memory` | Memory allocation: automatic calculation from physical/available memory, enabled mods and loader tier, merging global and instance memory policies |
| `internal/mc/instance` | Instance management, version isolation, scan classification, mod parsing and export |
| `internal/mc/saves` + `internal/nbt` | Save scanning, basic `level.dat` reading, NBT encoding/decoding |
| `internal/mc/install` | Install planning and execution: loader combination resolution, version manifest merging, compatibility assessment, recovery/rollback, resumable installs, native extraction |
| `internal/mc/loader` | Fabric / LegacyFabric / Forge / NeoForge / OptiFine / LiteLoader / LabyMod |
| `internal/mc/comp` | Resource projects: Modrinth v2 / CurseForge v1 search (mod/modpack/resource pack/shader/data pack/world), dependency resolution, favorites, caching, shallow pagination/sorting, download |
| `internal/mc/auth` | Offline / Microsoft OAuth2+PKCE / Yggdrasil, skin lookup and upload, encrypted credentials |
| `internal/mc/modpack` | Modpack format parsing, installation and export: standard version archive / HMCL / MultiMC / CurseForge / Modrinth / MCBBS |
| `internal/mc/link` | McPing 1.7+/legacy, server list, EasyTier tunnels and rooms (L1) |
| `internal/net` | Multi-source downloads: BMCLAPI/MirrorZ/official prioritization, adaptive ranged segmentation, quota throttling, queue progress; resume, idle-read timeout reconnect, per-task cancellation |
| `internal/config` | Single configuration source; `Load` migrates and validates, `Save` writes atomically; includes launch defaults, download mirrors, update feeds and OAuth config |
| `internal/serveraddr` | Minecraft server address `host[:port]` parsing and formatting, shared by config, instances and server lists |
| `internal/store` | Instance categories/favorites/servers/account metadata, encrypted credential read/write |
| `internal/event` | In-process event bus with 7 read-only event topics |
| `internal/log` | Thin `slog` wrapper |
| `internal/platform` | OS capability abstraction, Windows + macOS implementations (clipboard/dialogs/notifications/proxy/GPU/key protection/single instance/lightweight memory query, etc.) |

## Memory Allocation

Settings → Launch memory allocation defaults to **Automatic**; you can switch to **Manual** and enter 256–65536 MB.
Instance settings offer **Follow Global / Automatic / Custom**, with priority: instance custom > instance automatic > global manual > global automatic.
The automatic algorithm uses total physical memory and currently available memory, reserving `max(1 GiB, 10% of total)` for the system,
and caps the target at the smaller of "80% of total" and "available − reserved" (at least 0.5 GiB),
then raises the target according to loader tier and enabled mod count (at least 60% of total). 32-bit Java is capped at 1 GiB,
and unknown system memory falls back to 2048 MB. Memory queries use lightweight platform APIs (Windows `GlobalMemoryStatusEx`,
macOS `sysctl hw.memsize` + `vm_stat`) and do not call `system_profiler` or PowerShell CIM.

## Themes

The default theme is **Kusa**: pure white background, warm ink text, wakakusa green (`#4a7436`) primary color,
grass-seal wordmark, wakakusa green dot-matrix paper texture, rounded white cards and primary/ink blocks, with no gradients.
Headings and body text use embedded Noto Sans SC (a subsetted variable font, SIL OFL 1.1), and the main window background is always white.
Settings → Launcher → Personalization switches between 9 Japanese-inspired palettes:
Kusa (default), Shu, Ai, Matcha, Yamabuki, Fuji, Sakura, Sumi and Tokiwa; each defines all 40 tokens, with primary colors drawn from traditional Japanese colors.

The persistent light/dark toggle in the lower-left corner switches between light and dark and remembers your choice.
Dark mode is not a separate theme: its tokens are derived on the fly from the current theme (the background takes the hue of the primary color, while text and primary colors are brightened for readability on dark surfaces).

Themes are data: place `themes/*.json` in the data directory to use a custom brand color (deriving the full Primary family),
override any color token by name, choose light/dark mode, a background image, opacity and frosted-glass materials.
The custom theme editor in Settings → Launcher → Personalization adjusts these fields directly: saving writes
`themes/<name>.json` and the configuration and applies the theme immediately; you can also restore the default theme or delete custom themes.
The 9 built-in palettes and the neutral theme cannot be overwritten or deleted.
For the full field reference, see [theme file documentation](https://github.com/NoelOrin/kusa/blob/main/examples/themes/README.md).

## Brand

The project logo comes from the pixel wordmark in the UI title bar (`internal/ui/brand.go`): a wakakusa green grass seal + pixel `kusa` wordmark.
Vector and PNG assets are in [`docs/public/brand/`](https://github.com/NoelOrin/kusa/tree/main/docs/public/brand); color values and grid specs are in the [brand assets README](https://github.com/NoelOrin/kusa/blob/main/docs/public/brand/README.md).

## Build

```bash
go build -o bin/kusa ./cmd/kusa
./bin/kusa              # launch the UI
./bin/kusa info         # print runtime environment
./bin/kusa update check # check for updates (reports unconfigured when no feed is set)
```

## Checks

```bash
go tool golangci-lint run ./...
go vet ./...
go test ./...
GOOS=windows go build ./...
```

Run `lefthook install` after the first clone to install hooks: pre-commit formats staged Go files and runs repo-wide lint, blocking the commit on failure; CI runs lint as well.

## Branching

The project uses two branches, `release` and `develop`:

| Branch | Role | Release | Update channel |
| --- | --- | --- | --- |
| `release` | Stable branch, always releasable; default branch | `vX.Y.Z-rc.N` / `vX.Y.Z` official | Stable |
| `develop` | Development branch for daily integration | `vX.Y.Z-alpha.N` prerelease | Development |
| `feature/*`, `fix/*` | Short-lived branches from `develop`, merged back via PR | Not released directly | — |
| `hotfix/*` | Production fix branch from `release`, merged back to `release` then `develop` | Patch release | — |

- Features and fixes land in `develop` first; after passing CI and stability checks, they are merged into `release`.
- `rc` / official tags may only be placed on `release`, and `alpha` tags only on `develop`; the release workflow verifies the tag's branch.
- Update channels map to branches: stable reads rc / official Releases from `release`, development reads alpha prereleases from `develop`.

## Releasing

Pushing a tag triggers `.github/workflows/release.yml`: it runs checks, cross-builds Windows (amd64) and macOS (arm64) artifacts,
generates `SHA256SUMS.txt` and creates a GitHub Release. The version is injected into `internal/cli.Version` via `-ldflags -X`.

The macOS package bundles `docs/public/brand/icon.png` as `AppIcon.icns`, sets `CFBundleIconFile` in `Info.plist`,
and uses `scripts/dmg-settings.py` (dmgbuild) to create a DMG with the branded background, icon layout and volume icon;
Windows icon resources are linked via `cmd/kusa/rsrc_windows_amd64.syso`.

Two release tracks:

| Tag | Channel | GitHub Release |
| --- | --- | --- |
| `v1.2.3-alpha.1` | alpha (develop) | Pre-release (does not update latest) |
| `v1.2.3-rc.1` | rc (release) | Official Release (latest) |
| `v1.2.3` | stable (release) | Official Release (latest) |

```bash
git tag v0.1.0-alpha.1 && git push origin v0.1.0-alpha.1
git tag v0.1.0-rc.1 && git push origin v0.1.0-rc.1
git tag v0.1.0 && git push origin v0.1.0
```
