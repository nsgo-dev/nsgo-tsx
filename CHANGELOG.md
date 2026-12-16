# Changelog

What the next release changes; the notes of released versions are on [Releases](https://github.com/nsgo-dev/nsgo-tsx/releases).

## 0.1.0

### Breaking changes

- TSX moves out of NSGo into the module `github.com/nsgo-dev/nsgo-tsx`; import it from there and pin its plugin as a tool (#2 by @oneo-me).
- The templates are `nsgo init -template github.com/nsgo-dev/nsgo-tsx#tsx` and `#mixed` (#2 by @oneo-me).
- Move public Go packages under `pkg/` and rename `pkg` to `pkg/nsgopkg`. (#38 by @oneo-me)
- `Button` and `AlertAction` in `nsgo/ui` take no `color` prop; choose `variant` or set the subtree's theme accent. (#69 by @carvalab)
- A test file's realm defines `fetch`, `URL`, `URLSearchParams` and `Intl`, so code that reads `typeof fetch` to tell whether it has a network takes the other branch; its requests fail with a `TypeError` (#62 by @carvalab).
- `toEqual` needs the same class on both sides: two `Date`s at different times, two `Map`s or `Set`s with different entries and two `Error`s with different names or messages no longer pass. Compare the time, the entries or the message instead (#62 by @carvalab).
- `atob` and `btoa` throw a `DOMException` (`InvalidCharacterError`) for a character outside Latin-1, as the web's do, where they threw a `TypeError`. Catch `DOMException` instead (#62 by @carvalab).
- Move `theme`, `tailwind` and `status_bar` under `plugins`' `github.com/nsgo-dev/nsgo-tsx/cmd/nsgo-tsx` in `nsgo.yaml` (#6 by @oneo-me).
- Remove automatic device adaptation, `Switch.variant`, and popup `presentation` in `nsgo/ui` in favor of `setAdapt` (#28 by @oneo-me).

### Added

- Add the `#notes` template for an offline TSX notes app: a list and an editor on a navigation stack, with the notes kept on the device through `Storage` (#17 by @houko).
- Expose `Permissions` (`status`, `request`, `openSettings`) in `nsgo`, `guide` in `nsgo/desktop`, and the `permissions` sandbox capability (#30 by @oneo-me).
- Add the `#server-todolist` template for a TSX to-do list backed by a gin, GORM and Postgres server (#16 by @oneo-me).
- Add the `#plugin` template and standalone TSX plugin workflow (`check`, `test`, `publish`, `verify`) without Go files (#29 by @oneo-me).
- `nsgo/desktop`'s `Tray.set`, `Application.on("reopen")`, `Application.quit()`, `displays()` and `currentWindow()`, and `<TitleBar>` in `nsgo/base` for a window whose title bar is hidden (#57 by @carvalab).
- Export `Certificate.Verify`, `CertificateInfo.Covers`, `Revocations.Verify`, `Trust.CheckKey`, and `Trust.CheckDigest` in `pkg/nsgopkg` so signed documents can verify certificates and revocations outside `Trust.Verify` (#39 by @houko).
- Expose reactive `canSetWindowLevel` and `canPlaceWindows` window capability accessors in `nsgo/desktop` (#26 by @oneo-me).
- Add signed TSX OTA updates with `pkg.Manifest`, `nsgo tsx manifest` / `verify-manifest`, and package `ota` (#31 by @oneo-me).
- Accept the `tracking` permission (App Tracking Transparency) that NSGo main adds in `Permissions` and in package `permissions` capabilities (#43 by @houko).
- `nsgo/i18n`: `t`, `setLocale`, `language`, `availableLocales` and `addTranslations` over an app's `locales/` files, falling back through the locale's CLDR parents, then English (#56 by @carvalab).
- Register `ListRow` and `Masonry` of `nsgo/ui`. (#69 by @carvalab)
- Add `ui.SidebarItem`'s optional `leadingWidth`. (#69 by @carvalab)
- `shadersAvailable()` tells whether this runtime draws a shader, false for good once one finds the platform cannot, so a view draws one only where it shows (#54 by @carvalab).
- `onKeyDown` and `onKeyUp` on a focusable view, which receive the key in the web's `KeyboardEvent.key` spelling, its `code`, its modifiers and `repeat`; returning `true` consumes the key (#55 by @carvalab).
- Register `EmojiPicker`, `FloatingWindow` and `SwipeActions` from `nsgo/base`, and `EmojiPicker`, `SwipeActions`, `SettingsDialog`, `FormField`, `FormRow`, `FormSection`, `SidebarButton`, `HStack` and `Wrap` from `nsgo/ui`, for TSX (#64 by @carvalab).
- Add `registerFont(source)` to register a font while the app runs, from TrueType, OpenType, WOFF or WOFF2 data or a URL, resolving with `{ family }` (#73 by @carvalab).
- Give a test file's realm the web APIs' globals the app's has (URL, URLSearchParams, TextEncoder, Intl), with `fetch` failing every request but a `data:` URL (#62 by @carvalab).
- Add `toMatchObject`, `rejects.toMatchObject`, `resolves.toMatchObject` and their `not`, to `nsgo/test` (#62 by @carvalab).
- Log at every `console` level in a test file, and check `toBeUndefined` and `toBeDefined` with `expect` (#53 by @carvalab).
- Register `Scrollbar` and `Settings` in `nsgo/ui` for TSX, and declare `Scrollbar.scroll` as `YNode | null` in `nsgo/base` and `nsgo/ui` (#63 by @houko).
- Expose `nsgo/ui` device adaptation (`setAdapt`, `adaptOf`) and `Dialog`'s `backdropStyle` override (#28 by @oneo-me).
- Expose `YNode.scrollBy`, `List` `rowType`/`maxCells`, `View` text selection actions, `Input.onTextCommand`, `Image.maxPixels`, and `keymap.bind` `focusWithin` (#28 by @oneo-me).
- Expose new `Terminal` props, command-mark/scroll actions, and `TerminalRef` methods (#28 by @oneo-me).
- Attribute `ViewRuntime.JSTime`, `ViewRuntime.EngineTime` and `Plugin.JSTime` per view on the web across unisolated realms and isolated sandbox iframes (#33 by @oneo-me).

### Changed

- Keep `#tsx` and `#mixed` templates' content clear of the safe area (#16 by @oneo-me).
- An `<Each>` renders its first 32 rows at once and leaves each later row as a one-view placeholder that the core builds when culling brings it near the viewport, as NSH does (#72 by @carvalab).
- A `List` of more than 4,096 rows reads its items and keys only for the rows near its viewport, not every row when it mounts or changes (#74 by @carvalab).
- Draw text on iPhone at the font sizes the app sets, without the 17/13 scaling of earlier NSGo. (#69 by @carvalab)

### Fixed

- Auto-generate `TestMain` calling `nsgotest.Main` for TSX tests so `nsgo test -target` works without hand-written Go test files (#24 by @oneo-me).
- Reversing an `<Each>` of an even number of rows no longer moves a middle row to the end (#72 by @carvalab).
- Run `tsxtest` async steps and promise reactions on the browser event loop under `-target web` instead of hanging with pending test promises (#25 by @oneo-me).
- Guard deep `Function.prototype.bind` chains on moejs so `new` and `Reflect.construct` throw a catchable `RangeError` instead of exhausting the call budget (#34 by @oneo-me).
- Build against NSGo main at 81128a9, where `core.Keyframes` is no longer an integer, so `animationName: "none"` maps to `core.Keyframes{}` (#43 by @houko).
- Build against NSGo main at cdf33663: `onCaretMove` reads `core.CaretEvent`'s `Frame` and `Page`, and a style's `currentColor` and `color-mix()` expressions go to `core.Style.DeferredColors`. (#69 by @carvalab)
- Run moejs promise reactions under their registering `Plugin.Call` owner so a budget cut fails only that call (#32 by @oneo-me).
- Run registered Go functions taking `*core.Scope` under the bundle's scope so `Key.Use` finds bundle values during host renders (#21 by @oneo-me).
- Run TSX test files inside a TSX runtime so tests can import the app's own modules, NSGo modules (`nsgo`, `nsgo/base`, `nsgo/ui`), registered Go modules and bundled assets directly alongside `open()` (#67 by @houko).
- Forward `WebView` ref methods across the isolated web sandbox bridge and verify restricted `WebView` navigation enforcement on the web (#27 by @oneo-me).
- Elements a Go render prop makes for a window opened with `desktop.OpenWindow` are made on that window's tree, so their images show there instead of being sent to the main window (#58 by @carvalab).

### Security

- Enforce `Limits.Memory` inside high-allocation JS built-ins on native sandboxes. (#35 by @oneo-me)
