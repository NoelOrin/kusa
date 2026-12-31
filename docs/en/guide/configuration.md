# Configuration

Settings are grouped by page. This section introduces the commonly used options.

## Launcher

- **Download source**: official source or domestic mirror; you can supply a prioritized list of download mirrors.
- **Concurrency and speed limit**: concurrent downloads, connections per task and speed limit (KB/s).
- **Announcement feed URL**: leave blank to disable fetching announcements.
- **Update feeds**: stable / development feed URLs and signature verification key; see [Updates & Channels](/en/guide/updates).
- **Microsoft authentication method**: authorization code flow (browser authorization plus a local random-port callback) or device code flow (opens the verification page and copies the code automatically; default).
- **Java path**: global default Java; auto-detected when blank. Manage runtimes on the **Java** subpage: add a local Java, download and install a managed Java (8 / 17 / 21), remove managed installations or manual entries, and set any runtime as default.

## Game

- **Memory allocation**: automatic by default, calculated from physical memory, available memory, loader tier and mod count; switch to manual to enter 256–65536 MB.
- **Global launch arguments**: extra JVM arguments, game arguments, window size and fullscreen, auto-join server.
- Fields with the same names in instance settings override the global defaults.

## Personalization

- 9 Japanese-inspired palettes: Kusa (default), Shu, Ai, Matcha, Yamabuki, Fuji, Sakura, Sumi and Tokiwa;
- Light / dark switching;
- Custom theme editor: theme name, brand color, light/dark mode, background image, etc. See [Themes & Appearance](/en/guide/themes).

## Build-time embedded secrets

The Microsoft Client ID and CurseForge API Key are injected at release build time (`-ldflags -X` into `internal/secrets`);
there are no input fields for them in the UI or configuration files:

- Release builds: CI reads repository secrets `KUSA_MS_CLIENT_ID` and `KUSA_CURSEFORGE_API_KEY` and injects them.
- Development builds: set the same environment variables `KUSA_MS_CLIENT_ID` and `KUSA_CURSEFORGE_API_KEY`.
- When not embedded: Microsoft login shows an "unconfigured" error on the Accounts page before sign-in; the CurseForge source shows as unavailable in the search area, while Modrinth is unaffected.

## Other

- **Language**: Chinese / English.
- **Software Update**: choose between the stable and development channels.
