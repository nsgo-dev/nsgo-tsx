### Changed

- Build on NSGo 0.7.0, whose built-in signed updater replaces Sparkle and WinSparkle under `nsgo/updater` (#83 by @oneo-me).
- `setAutomaticDownloads` in `nsgo/updater` now applies to direct builds that install their own updates on Linux, Windows, macOS and Android, and `status().notes` holds the available release's Markdown notes in the app's language (#83 by @oneo-me).
