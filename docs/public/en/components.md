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
| `nsgo` | Signals (`signal`, `computed`, `effect`, `batch`, `untracked`, `cleanup`, `resource`, `context`, `ErrorBoundary`, `mount`), primitives (`View`, `Text`, `Image`, `Scroll`, `List`, `Canvas`, `WebView`, `Video`, `Overlay`, `Shader`), animations, gestures, `Storage`, `Secrets`, `Permissions`, `Keyboard`, `Clipboard`, `Picker`, `UrlScheme`, `MediaSession`, `shadersAvailable`, `host` | Built in |
| `nsgo/base` | Unstyled controls (`Input`, `Dialog`, `List`), `TitleBar`, `createNavStack`, `NavStack`, `NavPage`, `AlertDialog`, `ToastManager`, `ToastStack` | Built in (session components below are opt-in) |
| `nsgo/base/plot` | Declarative charts and marks | Built in |
| `nsgo/ui` | Styled UI controls (`Button`, `Input`, `Field`, `Tree`, `Toasts`, `NavHeader`, …) | `_ "github.com/nsgo-dev/nsgo-tsx/pkg/ui"` |
| `nsgo/ui/chat` | Chat transcript, turns, composer and `ConversationState` | `_ "github.com/nsgo-dev/nsgo-tsx/pkg/ui/chat"` |
| `nsgo/mobile` | Mobile APIs and components (`BackHandler`, …) | Built in |
| `nsgo/desktop` | Desktop APIs (`Window`, `currentWindow`, `Menu`, `Tray`, `Application`, `titleBar`, `displays`, `guide`, `FileDialog`, `openPath`, `revealPath`, …) | Built in |
| `nsgo/web` | Web document `<Head>` component | Built in |
| `nsgo/gamepad` | Game controllers (`supported`, `pads`, `state`, `Button`, `Axis`); needs `gamepad` capability in sandboxes | Built in |
| `nsgo/audio` | Sound playback (`supported`, `loadSound`); needs `audio` capability in sandboxes | Built in |
| `nsgo/updater` | App updates (`checkForUpdate`, `checkInBackground`, `checkDaily`, `status`, …); withheld from sandboxes unless listed in `Sandbox.Modules` | Built in |
| `nsgo/i18n` | The app's text from its `locales/` files (`t`, `setLocale`, `language`, `availableLocales`, `addTranslations`); [localization](localization.md) | Built in |
| `nsgo/test` | Headless testing (`open`, `test`, `expect`, manual clock, pickers) | Enabled in `nsgo test` |

`nsgo/mobile` and `nsgo/desktop` are safe to import on every platform; where they do not apply, calls are no-ops and components render nothing, but for the [file dialogs and local paths](#open-and-save-files), which reject.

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

## Open and save files

A desktop app asks for paths with the system's dialogs and hands them to their default app or the file manager:

```tsx
import { FileDialog, revealPath } from "nsgo/desktop";
import { exportReport } from "app/native"; // a Go function the app registers

async function save() {
  const path = await FileDialog.saveFile({
    fileName: "Report.md",
    filters: [{ name: "Markdown", extensions: ["md"] }],
  });
  if (!path) return;
  await exportReport(path);
  await revealPath(path);
}
```

- `FileDialog.openFile`, `openFolder` and `saveFile` resolve with an absolute path, or `null` when the user cancels; `openFiles` and `openFolders` resolve with at most 100 paths, or `[]`.
- All take `title`, `buttonLabel` and `directory`, the absolute folder to start in; `openFile`, `openFiles` and `saveFile` take `filters`, and `saveFile` a `fileName`. The open dialog has one group of file types, so several filters offer all their extensions together.
- A dialog reads and writes nothing, and TSX has no file system module: a [Go function](go-interop.md#register-go-functions-and-statics) reads or writes the path.
- `openPath(path)` opens a file or folder in its default app, which runs a program or a script; `revealPath(path)` shows it in the file manager.
- They are macOS's, Windows' and Linux's: elsewhere they reject with `ERR_FEATURE_UNAVAILABLE_ON_PLATFORM`.
- A sandbox needs `nsgo/desktop` in `Sandbox.Modules`. `openPath` and `revealPath` can run programs, so naming another export does not give them: name the module, `"*"` or each of them. Under capabilities the dialogs need `picker`, and `openPath` and `revealPath` reject with `ERR_ACCESS_DENIED`.

## Control playback from the system

`MediaSession` from `nsgo` shows what the app plays in the system's media controls (Lock Screen and Control Center, Android's media controls, Windows and Linux media widgets, the browser's) and takes their play, pause and stop, with `navigator.mediaSession`'s shape:

```tsx
import { MediaSession } from "nsgo";

MediaSession.metadata = { title: "Episode 12", artist: "Ada", album: "Field Notes" };
MediaSession.playbackState = "playing";
MediaSession.setActionHandler("play", () => {
  player.play(); // the app's own player
  MediaSession.playbackState = "playing";
});
MediaSession.setActionHandler("pause", () => {
  player.pause();
  MediaSession.playbackState = "paused";
});
```

- `metadata` is `{ title, artist?, album? }` or `null`; `playbackState` is `"playing"`, `"paused"` or `"none"`. Assign them again when the track or state changes.
- `setActionHandler("play" | "pause" | "stop", handler)` replaces that action's handler; `null` removes it and its control. A headset's play/pause button runs the handler `playbackState` calls for.
- The controls appear once there is `metadata` or a `playbackState`, and go with `metadata = null` and `playbackState = "none"`. `metadata` with `"none"` shows as paused.
- Packages need the `media_session` capability to write. Sandboxes also need `nsgo.MediaSession` in `Sandbox.Modules`, the controls being the whole app's. Bundles the web isolates in a frame have no `MediaSession`.
- Android shows the media notification only once the app may post notifications, and keeps playing in the background only with `android: { media_playback: true }` in `nsgo.yaml`. Its notification has no stop button. A headset's buttons and the other media keys reach only an app that has played sound, so play the audio before expecting them.
- Where the system has no media controls, the values are only read back.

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
| Media controls | [`MediaSession`](#control-playback-from-the-system) is the system's media controls; it does not play audio. |
| Sensors | `Sensors` mirrors Go's motion and activity methods using millisecond intervals. |
| Permissions | `Permissions` (`status`, `request`, `openSettings`) and `nsgo/desktop`'s `guide` require matching `capabilities.permissions` in sandboxes; ungranted keys return `"unavailable"` or `false`. |
| Canvas | `ctx.imageSmoothingEnabled = false` disables smoothing; `drawTintedImage(image, tint, ...args)` accepts `drawImage` coordinates. |
| Debugging | Source maps report `.tsx` line numbers in NSGo DevTools. On Apple platforms, `console` logs write to the unified log alongside Go's logger. |
