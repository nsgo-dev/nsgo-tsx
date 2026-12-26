---
title: Components and modules
description: Built-in TSX modules, styled UI controls, navigation, optional rich components and platform features.
group: Building apps
order: 20
---

TSX apps import NSGo primitives, components and platform services as ES modules. Go prop and method names carry over in lower camel case (for example, `HitTestAlpha` becomes `hitTestAlpha`). See [`examples/gallery`](../../../examples/gallery) for a live showcase.

## Use styled UI components

Import `github.com/nsgo-dev/nsgo-tsx/pkg/ui` for its side effect in Go to register NSGo's styled controls under `nsgo/ui`:

```go
import _ "github.com/nsgo-dev/nsgo-tsx/pkg/ui"
```

```tsx
import { signal, View } from "nsgo";
import { Button, Input } from "nsgo/ui";

function SignIn() {
  const email = signal("");
  return (
    <View class="gap-3 p-6">
      <Input value={email()} onChange={({ value }) => email.set(value)} placeholder="you@example.com" />
      <Button text="Continue" onPress={() => console.log(email())} />
    </View>
  );
}
```

## Navigate between screens

Use `createNavStack`, `NavStack` and `NavPage` from `nsgo/base` for push/pop screen navigation:

```tsx
import { Text, View } from "nsgo";
import { createNavStack, NavPage, NavStack } from "nsgo/base";
import { Button, NavHeader } from "nsgo/ui";

type Route = "home" | "details";

function App() {
  const nav = createNavStack<Route>(["home"]);

  return (
    <NavStack state={nav}>
      {(route) =>
        route === "home" ? (
          <NavPage title="Home" header={<NavHeader title="Home" />}>
            <View class="p-6">
              <Button text="Open details" onPress={() => nav.push("details")} />
            </View>
          </NavPage>
        ) : (
          <NavPage title="Details" header={<NavHeader title="Details" onBack={() => nav.pop()} />}>
            <View class="p-6">
              <Text>Detail screen</Text>
            </View>
          </NavPage>
        )
      }
    </NavStack>
  );
}
```

## Lay out columns, menus and sheets

```tsx
import { signal, Text } from "nsgo";
import { MenuButton, type SheetDetent } from "nsgo/base";
import { Sheet, SplitView } from "nsgo/ui";

function Mail() {
  const columns = signal<"all" | "doubleColumn" | "detailOnly">("all");
  const filters = signal(false);
  const detent = signal<SheetDetent>("medium");
  return (
    <>
      <SplitView
        visibility={columns()}
        onVisibilityChange={(e) => columns.set(e.visibility)}
        compactWidth={600}
        sidebarWidth={{ ideal: 240, max: 320 }}
        sidebar={<Folders />}
        content={<Messages onOpen={() => columns.set("detailOnly")} />}
        detail={<Message />}
      />
      <MenuButton items={[{ label: "Filter…", onSelect: () => filters.set(true) }, { type: "separator" }, { label: "Archive", onSelect: archive }]}>
        <Text>More</Text>
      </MenuButton>
      <Sheet open={filters()} onOpenChange={(e) => filters.set(e.open)} detents={[240, "medium", "large"]} detent={detent()} onDetentChange={(e) => detent.set(e.detent)} grabber>
        <Filters />
      </Sheet>
    </>
  );
}
```

- `<SplitView>` shows two columns, or three with `content`, the user resizing them within `sidebarWidth` and `contentWidth`; in a window narrower than `compactWidth` it shows the first column `visibility` shows.
- `<MenuButton>` opens the system's menu below it, with the items `Menu.popup` takes. The web shows no system menu: use `<Menu>` there. A sandbox gets it only when `Sandbox.Modules` names `nsgo/base.MenuButton`.
- A bottom `<Sheet>` with `detents` rests at those heights: `"medium"`, `"large"`, a height in points or `{ fraction }` of the room. `<Dialog>` in `nsgo/ui` takes them for the sheet it shows on phones.

## Built-in modules

| Module | What it provides | Go side-effect import |
| --- | --- | --- |
| `nsgo` | Signals (`signal`, `computed`, `effect`, `batch`, `untracked`, `cleanup`, `resource`, `context`, `ErrorBoundary`, `mount`), primitives (`View`, `Text`, `Image`, `Scroll`, `List`, `Canvas`, `WebView`, `Video`, `Overlay`, `Shader`), animations, gestures, `Storage`, `Secrets`, `Permissions`, `Keyboard`, `Clipboard`, `Picker`, `UrlScheme`, `shadersAvailable`, `host` | Built in |
| `nsgo/base` | Unstyled controls (`Input`, `Dialog`, `List`), `TitleBar`, `createNavStack`, `NavStack`, `NavPage`, `AlertDialog`, `ToastManager`, `ToastStack` | Built in (session components below are opt-in) |
| `nsgo/base/plot` | Declarative charts and marks | Built in |
| `nsgo/ui` | Styled UI controls (`Button`, `Input`, `Field`, `Tree`, `Toasts`, `NavHeader`, …) | `_ "github.com/nsgo-dev/nsgo-tsx/pkg/ui"` |
| `nsgo/ui/chat` | Chat transcript, turns, composer and `ConversationState` | `_ "github.com/nsgo-dev/nsgo-tsx/pkg/ui/chat"` |
| `nsgo/mobile` | Mobile APIs and components (`BackHandler`, …) | Built in |
| `nsgo/desktop` | Desktop APIs (`Window`, `currentWindow`, `Menu`, `Tray`, `Application`, `titleBar`, `displays`, `guide`, …) | Built in |
| `nsgo/web` | Web document `<Head>` component | Built in |
| `nsgo/gamepad` | Game controllers (`supported`, `pads`, `state`, `Button`, `Axis`); needs `gamepad` capability in sandboxes | Built in |
| `nsgo/audio` | Sound playback (`supported`, `loadSound`); needs `audio` capability in sandboxes | Built in |
| `nsgo/updater` | App updates (`checkForUpdate`, `checkInBackground`, `checkDaily`, `status`, …); withheld from sandboxes unless listed in `Sandbox.Modules` | Built in |
| `nsgo/i18n` | The app's text from its `locales/` files (`t`, `setLocale`, `language`, `availableLocales`, `addTranslations`); [localization](localization.md) | Built in |
| `nsgo/test` | Headless testing (`open`, `test`, `expect`, manual clock, pickers) | Enabled in `nsgo test` |

`nsgo/mobile` and `nsgo/desktop` are safe to import on every platform; where they do not apply, calls are no-ops and components render nothing.

## Optional session and rich components

Heavyweight components with their own sessions live in separate Go packages so apps only link what they use:

| Go side-effect import | Registers |
| --- | --- |
| `_ "github.com/nsgo-dev/nsgo-tsx/pkg/textview"` | `<TextView>` in `nsgo/base` (styled when `pkg/ui` is also imported) |
| `_ "github.com/nsgo-dev/nsgo-tsx/pkg/editor"` | `<Editor>` in `nsgo/base` |
| `_ "github.com/nsgo-dev/nsgo-tsx/pkg/diff"` | `<DiffView>` in `nsgo/base` (styled when `pkg/ui` is also imported) |
| `_ "github.com/nsgo-dev/nsgo-tsx/pkg/richeditor"` | `<RichEditor>`, sessions, commands and extensions in `nsgo/base` |
| `_ "github.com/nsgo-dev/nsgo-tsx/pkg/ui/richeditor"` | Styled `<RichEditor>` in `nsgo/ui` |
| `_ "github.com/nsgo-dev/nsgo-tsx/pkg/terminal"` | `<Terminal>` in `nsgo/base` |

For Mermaid diagrams and typeset math, import `github.com/nsgo-dev/nsgo-rich/tsx` for its side effect in Go to add `Diagram` and `Formula` to `nsgo-rich` (or `.../diagram/tsx` / `.../formula/tsx` individually). See [NSGo Rich](https://github.com/nsgo-dev/nsgo-rich).

## Run from the menu bar and draw the title bar

A desktop app adds a tray icon, follows the app's own events and draws its own title bar:

```tsx
import { Application, Tray } from "nsgo/desktop";
import { TitleBar } from "nsgo/base";
import icon from "./icon.png";

Tray.set({
  icon,
  tooltip: "Nine",
  menu: [{ label: "Open", onSelect: open }, { label: "Quit", role: "quit" }],
  onClick: open,
});
Application.on("reopen", open);

function Bar() {
  return (
    <TitleBar class="h-11 gap-2 bg-white dark:bg-zinc-950">
      <Text class="font-semibold">Nine</Text>
    </TitleBar>
  );
}
```

- `Tray.set(options)` adds the icon, follows a later call and takes it away with `Tray.set(null)`; `icon` is an imported image or an inline SVG document.
- `Application.on("reopen", listener)` runs the listener when the user opens the app again while it runs, and returns the function that stops it; `Application.quit()` ends the app.
- `displays()` reports the screens, tracked, and `currentWindow()` is the app's window, which `Window` acts on, also from a view in another window.
- `<TitleBar>` reads the title bar area of the window it draws in, so a bar in a second window keeps clear of that window's controls.

## Track application addresses

`UrlScheme` from `nsgo` reads and updates the current application address:

- `UrlScheme.url()` returns the current tracked address.
- `UrlScheme.setUrl(url, { history: "push" })` pushes an entry, or replaces the current one when options are omitted.
- `UrlScheme.on("change", fn)` listens for back, forward and hash changes and returns an unsubscribe function.

See [Application addresses](https://nsgo.dev/docs/addresses/) in NSGo's guides for routing and deep-link hosting.

## Platform-specific behavior

| Feature | TSX behavior |
| --- | --- |
| Terminal | Appearance props, `keybinds` (Ghostty action names) and `rightClickAction` update live without restarting the session; `menuClass`/`menuStyle` style its menu. Style functions, `MenuItemLeading` and `ui/terminal` are Go-only. |
| Web `<Head>` | `<Head title={title()} description="..." />` from `nsgo/web` updates the running document; prerender URLs during deployment for static previews. |
| `<WebView>` scripts | Changing `injectedJavaScriptBeforeContentLoaded` reloads in place; changing `injectedJavaScript`, `userAgent`, `userAgentSuffix` or `mobile` recreates the web view (on HarmonyOS, either script recreates it). |
| Audio (`nsgo/audio`) | `sound.play({ volume, rate, pan, loop, muted })` returns a handle with setters, `stop` and reactive `ended`. Release sounds with `close()` or view unmount; sandboxes count active loads against `Limits.Sounds` (default 256). |
| Tray (`nsgo/desktop`) | A drawn icon follows its options live, and `title` shows beside it on macOS only. Linux needs a StatusNotifier host (GNOME needs its AppIndicator extension). |
| Sensors | `Sensors` mirrors Go's motion and activity methods using millisecond intervals. |
| Permissions | `Permissions` (`status`, `request`, `openSettings`) and `nsgo/desktop`'s `guide` require matching `capabilities.permissions` in sandboxes; ungranted keys return `"unavailable"` or `false`. |
| Canvas | `ctx.imageSmoothingEnabled = false` disables smoothing; `drawTintedImage(image, tint, ...args)` accepts `drawImage` coordinates. |
| Debugging | Source maps report `.tsx` line numbers in NSGo DevTools. On Apple platforms, `console` logs write to the unified log alongside Go's logger. |
