---
title: Components and modules
description: Built-in TSX modules, UI components, rich content, routing and platform features.
group: Building apps
order: 20
---

TSX apps import NSGo's primitives, components and platform services as ES modules. What NSGo's guides describe for Go apps carries over to TSX with lower camel case prop and method names (for example, `HitTestAlpha` becomes `hitTestAlpha`). [`examples/gallery`](../../../examples/gallery) demonstrates the full component set.

## Built-in modules

| Module | Contents | Go side-effect import (if required) |
| --- | --- | --- |
| `nsgo` | Reactive primitives (`signal`, `memo`, `effect`, `mount`, `context`, `ErrorBoundary`), host elements (`View`, `Text`, `Image`, `ScrollView`, `List`, `Canvas`, `WebView`, `Video`, `Dialog`, `Overlay`), animations, gestures, `Storage`, `Permissions`, `Keyboard`, `UrlScheme`, `host` | Built in |
| `nsgo/base` | Unstyled `base` components, `NavStack`, `NavPage`, `createNavStack`, `AlertDialog`, `ToastManager`, `ToastStack` | Built in (session components below are opt-in) |
| `nsgo/base/plot` | Declarative charts and marks | Built in |
| `nsgo/ui` | Styled NSGo UI controls (`Button`, `Input`, `Field`, `Tree`, `Toasts`, …) | `_ "github.com/nsgo-dev/nsgo-tsx/pkg/ui"` |
| `nsgo/ui/chat` | Chat transcript, turns, composer and `ConversationState` | `_ "github.com/nsgo-dev/nsgo-tsx/pkg/ui/chat"` |
| `nsgo/mobile` | Mobile-specific APIs and components (`BackHandler`, …) | Built in |
| `nsgo/desktop` | Desktop-specific APIs and components (`guide`, menus, windows, …) | Built in |
| `nsgo/web` | Web document `<Head>` component | Built in |
| `nsgo/gamepad` | Connected game controllers (`pads`, `state`, `supported`, `Button`, `Axis`); requires `gamepad` capability in sandboxes | Built in |
| `nsgo/audio` | Sound playback (`supported`, `loadSound`); requires `audio` capability in sandboxes | Built in |
| `nsgo/updater` | App updates (`checkForUpdate`, `checkInBackground`, `checkDaily`, `capability`, `status`, `setAutomaticChecks`, `setAutomaticDownloads`, `setChannel`); withheld from sandboxes unless listed in `Sandbox.Modules` | Built in |
| `nsgo/test` | Headless app testing (`open`, assertions, manual clock, pickers) | Enabled by the TSX plugin in `nsgo test` |

`nsgo/mobile` and `nsgo/desktop` can be imported on every platform; where they do not apply, their calls are no-ops and their components render nothing.

## Optional session and rich components

Heavyweight components with their own sessions live in separate Go packages so apps only link what they use. Import the packages you need for their side effect in Go:

| Go import | Registers |
| --- | --- |
| `_ "github.com/nsgo-dev/nsgo-tsx/pkg/textview"` | `<TextView>` in `nsgo/base` (and styled form with `pkg/ui`) |
| `_ "github.com/nsgo-dev/nsgo-tsx/pkg/editor"` | `<Editor>` in `nsgo/base` |
| `_ "github.com/nsgo-dev/nsgo-tsx/pkg/diff"` | `<DiffView>` in `nsgo/base` (and styled form with `pkg/ui`) |
| `_ "github.com/nsgo-dev/nsgo-tsx/pkg/richeditor"` | `<RichEditor>`, sessions, commands and extensions in `nsgo/base` |
| `_ "github.com/nsgo-dev/nsgo-tsx/pkg/ui/richeditor"` | Styled `<RichEditor>` in `nsgo/ui` |
| `_ "github.com/nsgo-dev/nsgo-tsx/pkg/terminal"` | `<Terminal>` in `nsgo/base` |

For Mermaid diagrams and typeset math, import `github.com/nsgo-dev/nsgo-rich/tsx` for its side effect in the Go host to add both `Diagram` and `Formula` to the `nsgo-rich` module (or `github.com/nsgo-dev/nsgo-rich/diagram/tsx` for `Diagram` only, or `github.com/nsgo-dev/nsgo-rich/formula/tsx` for `Formula` only). See [NSGo Rich](https://github.com/nsgo-dev/nsgo-rich) for using them in `TextView`'s `plugins` and in `Sandbox.Modules`.

## Application addresses

`UrlScheme` from `nsgo` tracks and updates the current application address:

- `UrlScheme.url()` reads the tracked application address.
- `UrlScheme.setUrl(url, { history: "push" })` pushes a new address entry, or replaces the current entry when options are omitted.
- `UrlScheme.on("change", fn)` observes browser back, forward and hash changes and returns an unsubscribe function.

See [Application addresses](https://nsgo.dev/docs/addresses/) in NSGo's guides for routing, same-origin validation and deep-link hosting.

## Platform features

Where TSX differs from NSGo's Go APIs:

- **Terminal.** Import `github.com/nsgo-dev/nsgo-tsx/pkg/terminal` for its side effect to register `<Terminal>` in `nsgo/base`. Appearance props (`cursorBlink`, `minimumContrast`, `paddingColor` as `background`, `extend` or `extend-always`, `mouseReporting` defaulting to `true`, `mouseScrollPrecision`, `mouseScrollDiscrete`) update while the session continues.
- **Terminal actions.** Reactive `keybinds` (Ghostty action names such as `increase_font_size`) and `rightClickAction` (`context-menu`, `paste`, `copy`, `copy-or-paste`, `ignore`) update the view without restarting the session. `menuClass`, `menuStyle`, `menuItemClass` and `menuItemStyle` style its menu; style functions, `MenuItemLeading` and `ui/terminal` are Go-only.
- **Web pages.** Import `Head` from `nsgo/web` and render `<Head title={title()} description="Your saved notes" />` to update the running document. For static HTML previews, prerender each URL during deployment.
- **Web views.** Changing `injectedJavaScriptBeforeContentLoaded` reloads the source in the same web view; changing `injectedJavaScript`, `userAgent`, `userAgentSuffix` or `mobile` creates a new web view. On HarmonyOS, changing either script creates a new web view.
- **Sounds.** `nsgo/audio` provides `supported()` and `loadSound(uri)` (under the `audio` capability in signed packages). `sound.play({ volume, rate, pan, loop, muted })` returns a playback handle with `setVolume`, `setRate`, `setPan`, `stop` and a reactive `ended`. Rejected loads fail with an `Error` carrying `reason` and `code` (`ERR_ACCESS_DENIED`, `ERR_NSH_QUOTA_EXCEEDED` or `ERR_FEATURE_UNAVAILABLE_ON_PLATFORM`). Release sounds with `close()` or when their view unmounts; in a sandbox, each load counts against `Limits.Sounds` (256 by default) until it fails or closes.
- **Sensors.** `Sensors` mirrors Go's motion and activity methods, using milliseconds for intervals.
- **Permissions.** `Permissions` from `nsgo` exposes `status(permission)`, `request(permission)` and `openSettings(permission)`. `guide(permission, options?)` from `nsgo/desktop` returns `{ result, stop() }` backed by `desktop.GuidePermission`. Sandboxed packages must declare the keys they access in `capabilities.permissions` (and sensor or notification capabilities for sensor/notification `status` and `request`); ungranted keys answer `"unavailable"` or `false`.
- **Canvas.** `ctx.imageSmoothingEnabled = false` draws pixel art without smoothing, and `drawTintedImage(image, tint, ...args)` accepts the coordinate forms of `drawImage`.
- **Debugging.** Source maps name TSX signals, computations and writes by their `.tsx` lines in NSGo's DevTools. On Apple platforms, `console` output writes to the unified log alongside Go's logger.
