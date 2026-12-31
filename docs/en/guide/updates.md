# Updates & Channels

kusa offers two update channels corresponding to two release tracks:

| Channel | Branch | Versions | Description |
| --- | --- | --- | --- |
| Stable | `release` | `vX.Y.Z-rc.N`, `vX.Y.Z` | Everyday use; official releases only |
| Development | `develop` | `vX.Y.Z-alpha.N` | Early prereleases, updated more frequently |

## Switching channels

Open Settings → Software Update and click **Stable** or **Development (alpha)** next to **Update Version**.
The choice is saved and used for the next update check.

## Checking and applying updates

1. Click **Check for Updates**;
2. When an update is available, its version number and release notes are shown;
3. Click **Download and Install Update**: kusa downloads the package and verifies its SHA-256 (and Ed25519 signature when a public key is configured);
4. Follow the installer prompts and restart kusa manually to apply the update.

With the update feed left blank (the default), kusa reads the project's GitHub Releases directly:
the stable channel takes official releases and the development channel takes alpha prereleases,
selecting the package for the current platform and verifying it with the sha256 digest provided by GitHub — no extra setup required.

## Update feed configuration

Under Settings → Launcher → Software Update you can set separately:

- Stable update feed URL;
- Development update feed URL;
- Signature verification public key (Ed25519 Base64, optional).

The corresponding JSON manifest fields are `version`, `url`, `sha256`, `notes`, `publishedAt`, `mandatory` and optional `signature`.
Leaving the URL blank uses the built-in GitHub Releases source; setting a custom URL switches to that manifest.
A custom manifest is verified with Ed25519 when a public key is configured.

## Release tracks

`rc` and stable releases are published from `release`, while `alpha` releases come from `develop`;
see the [Development documentation](/en/development#branching) for the full branching convention and release process.
