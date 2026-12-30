### Added

- Expose `animateLayout(config, onEnd?)` on `YNode` for scoped per-node layout animations backed by `core.Ref.AnimateLayout` (#111 by @rxliuli).
- Expose `onItemPress` (`{ id, press }`) on `Tree` in `nsgo/base` (#111 by @rxliuli).

### Changed

- Upgrade `github.com/nsgo-dev/nsgo` to `ab25c58ecab4`, migrating `LayoutAnimation.configureNext` from the removed `core.Scope.AnimateLayout` to `core.Ref.AnimateLayout` on the TSX root element (#111 by @rxliuli).

### Fixed

- Register `RichPluginSpec.keys` as its own `richeditor.Keymap` plugin so NSGo's selective `Mod-*` shortcut binding picks up custom TSX plugin shortcuts (#111 by @rxliuli).
