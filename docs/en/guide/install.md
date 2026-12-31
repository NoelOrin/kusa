# Download & Install

<Downloads />

## Supported systems and architectures

kusa supports Windows (amd64) and macOS (arm64) as a single executable with no WebView installation required.

| OS | Architecture | Asset |
| --- | --- | --- |
| Windows | amd64 | `kusa-<version>-windows-amd64.exe` |
| macOS | arm64 | `kusa-<version>-darwin-arm64.dmg` (contains `kusa.app`) |

## Asset naming

| Platform | Asset name |
| --- | --- |
| Windows x64 | `kusa-<version>-windows-amd64.exe` |
| macOS Apple Silicon | `kusa-<version>-darwin-arm64.dmg` |

Here `<version>` is the tag without the `v` prefix, for example `0.1.0-rc.1`, `0.1.0-alpha.1`, or `0.1.0`.

Every Release includes `SHA256SUMS.txt`. Verify the download from the same directory:

```bash
# macOS
shasum -a 256 -c SHA256SUMS.txt

# Windows (Git Bash / WSL)
sha256sum -c SHA256SUMS.txt
```

## First launch

1. On Windows, run the downloaded `.exe`; on macOS, open the `.dmg` and drag `kusa.app` into **Applications** before launching;
2. Add an offline, Microsoft or Yggdrasil account on the **Accounts** page;
3. Choose a game version and loader on the **Download** page, or import an existing modpack;
4. Adjust memory and Java settings on the **Instances** page;
5. Return to the **Launch** page and click **Launch Game**.

## Data and configuration

Configuration is stored as JSON in the data directory, and themes are data files. See [Themes & Appearance](/en/guide/themes) and [Configuration](/en/guide/configuration).

## Updates

kusa includes an update checker. Under Settings → Software Update you can switch between the stable and development channels. See [Updates & Channels](/en/guide/updates).
