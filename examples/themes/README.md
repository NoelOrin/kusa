# 主题文件

把 `.json` 放进应用数据目录的 `themes/` 下，然后在 `config.json` 里写 `"theme": "<主题名>"`。

- macOS：`~/Library/Application Support/kusa/themes/`
- Windows：`%APPDATA%/kusa/themes/`

## 字段

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `name` | string | 主题名，必填，也是 `config.json` 里引用的键；不能含路径分隔符或 `<>:"|?*` 等文件名字符 |
| `base` | `default` / `warm` | 起点配色，默认 `default` |
| `mode` | `light` / `dark` / `system` | 明暗模式，默认 `system`（跟随系统） |
| `brand` | `#RGB` 或 `#RRGGBB` | 品牌色；自动派生 Primary 整族并按亮度选前景色 |
| `overrides` | object | 按 token 名覆写任意颜色，键名须是 MyGo 的 token 名 |
| `appearance.background` | string | 背景图路径，相对该主题文件所在目录或绝对路径 |
| `appearance.opacity` | 0–1 | 内容层不透明度，默认 1 |
| `appearance.vibrancy` | `none` / `glass` / `glass-clear` / `mica` | 毛玻璃材质，默认 `none` |
| `appearance.blur` | int | 背景图模糊半径（DIP），默认 0 |

## 说明

- 配了 `background` 或非 `none` 的 `vibrancy` 时窗口会自动变为透明——否则系统会先画一层不透明底，底图与模糊都被盖住。
- `vibrancy` 与 `background` 可叠加：系统模糊作用在窗口背后，背景图叠在其上。
- 字段名拼错会直接报错，不会被静默忽略。
- 单个文件写坏只影响它自己，其余主题照常可用。
- 全部可覆写的 token 名见 `theme.KnownTokens()`（共 188 个颜色字段）。
