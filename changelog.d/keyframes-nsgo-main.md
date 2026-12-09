### Fixed

- Build against NSGo main at 81128a9, where `core.Keyframes` is no longer an integer, so `animationName: "none"` maps to `core.Keyframes{}` (#43 by @houko).

### Added

- Accept the `tracking` permission (App Tracking Transparency) that NSGo main adds in `Permissions` and in package `permissions` capabilities (#43 by @houko).
