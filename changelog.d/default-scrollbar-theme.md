### Added

- Add `Scrollbar.setDefaultTheme()` to `nsgo/ui`, which draws NSGo's overlay scroll bars over every scroll view from TSX, so an app and its `nsgo test` files need no Go root hook (#98 by @houko).

### Fixed

- Declare the static functions of components, such as `Scrollbar.setTheme` and `TextView.parse`, so `nsgo check` and editors know them (#98 by @houko).
