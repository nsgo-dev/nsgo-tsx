# TSX apps

Write an app in TSX with Tailwind classes, compiled ahead with no Node.

## A TSX app

A TSX app is a Go package that embeds its sources and runs its entry:

```go
//go:embed *.tsx nsgo.yaml
var src embed.FS

var Root = compiler.App(src, "App.tsx")

func main() { nsgo.Run(Root) }
```

```tsx
import { mount, signal, Text, View } from "nsgo";

function App() {
  const count = signal(0);
  return (
    <View class="gap-3 p-6" onPress={() => count.update((n) => n + 1)}>
      <Text class="text-lg font-bold">Pressed {count()} {count() === 1 ? "time" : "times"}</Text>
    </View>
  );
}

mount(App);
```

`nsgo init -template github.com/nsgo-dev/nsgo-tsx#tsx` writes one (`#mixed` adds Go components, functions and classes, `#notes` keeps notes on the device behind a navigation stack, `#server-todolist` adds a gin, GORM and Postgres server, and `#plugin` scaffolds a dynamic TSX plugin package ready to test and sign into a `.nsgopkg`), and [`examples/tasks`](../../examples/tasks) is another. With the TSX plugin, `nsgo dev` and `nsgo build` compile the TSX ahead of time, so packages ship no compiler; `go run` and `go test` compile it as the app starts. No Node is needed either way.

## The TSX plugin

The `nsgo` tool builds, runs, checks and tests an app's TSX through its TSX plugin, a Go tool the app's module pins as it pins `nsgo` ([plugins](https://github.com/nsgo-dev/nsgo/blob/main/docs/public/en/building.md#plugins)). The templates enable it; another app adds it to `go.mod`:

```sh
go get -tool github.com/nsgo-dev/nsgo-tsx/cmd/nsgo-tsx
```

and enables it in `nsgo.yaml`:

```yaml
plugins:
  github.com/nsgo-dev/nsgo-tsx/cmd/nsgo-tsx:
```

With it, `nsgo build` and `nsgo dev` compile the app's TSX ahead, `nsgo dev` reloads a save of its TSX without building Go, `nsgo check` type-checks it, and `nsgo test` runs its `*.test.tsx` files. Its `limits` setting runs the app under `nsgo dev` as `tsx.View` runs a package, within the default limits (`limits: default`) or those given (`limits: nodes=1000,call=500ms`) and its `capabilities` setting ([signed packages](#signed-packages)); `nsgo dev -plugin tsx.limits=default` sets it for one run. Mini programs and mini games refuse an app linking `tsx`.

Its `theme` setting names the app's theme file, relative to `nsgo.yaml`, `tailwind` extends Tailwind's theme for its classes, and `status_bar` sets its default status bar on iOS and Android (`foreground`: `auto`, `light` or `dark`, `hidden`, `immersive`); a build checks them:

```yaml
plugins:
  github.com/nsgo-dev/nsgo-tsx/cmd/nsgo-tsx:
    theme: theme.json
    tailwind:
      colors: { brand: { 500: "#7c3aed" } }
    status_bar:
      foreground: light
```

## Components and modules

TSX imports the primitives from `nsgo`, `base`'s components from `nsgo/base`, game controllers from `nsgo/gamepad` (under the `gamepad` capability in signed packages), sounds from `nsgo/audio` (under `audio`), app updates from `nsgo/updater` (`checkForUpdate`, `checkInBackground`, `checkDaily`, `capability`, `status`, `setAutomaticChecks`, `setAutomaticDownloads` and `setChannel`, withheld from sandboxes unless `Sandbox.Modules` names it) and `ui`'s from `nsgo/ui`, once the app imports `github.com/nsgo-dev/nsgo-tsx/pkg/ui`; [`examples/gallery`](../../examples/gallery) shows them.

For Mermaid diagrams, import `github.com/nsgo-dev/nsgo-diagram/tsx` for its effect in the Go host, which adds `Diagram` to the module `nsgo-diagram`; [NSGo Diagram](https://github.com/nsgo-dev/nsgo-diagram) shows it in a TextView's `plugins`.

For typeset math, import `github.com/nsgo-dev/nsgo-formula/tsx` for its effect in the Go host, which adds `Formula` to the module `nsgo-formula`; [NSGo Formula](https://github.com/nsgo-dev/nsgo-formula) shows it in a TextView's `plugins`.

`UrlScheme.url()` reads the tracked application address; `UrlScheme.setUrl(url, { history: "push" })` adds an address entry, or replaces it when options are omitted. `UrlScheme.on("change", fn)` observes browser back, forward and hash changes and returns an unsubscribe function. See [Application addresses](https://github.com/nsgo-dev/nsgo/blob/main/docs/public/en/addresses.md) for routing, same-origin validation and deep-link hosting.

## Go from TSX

Register Go for TSX to import:

```go
tsx.Register("app/native", map[string]core.Node{"Badge": Badge{}})
tsx.RegisterFunctions("app/native", map[string]any{
	"greet": func(name string) string { return "Hello, " + name },
})
```

`import { Badge, greet } from "app/native"` then takes `Badge`'s fields as props and calls `greet`. Functions taking a `context.Context` become promises, and `tsx.RegisterClass` makes Go types classes TSX creates with `new`.

A package's types are declared under their own names; `tsx.TypePrefix("Chip")` among `tsx.Register`'s options declares those of the registered components' package with the prefix, so `chips.Size` becomes `ChipSize`.

An optional prop forwarded as `undefined` uses its default. When registering a Go component with a getter whose default differs from its type's zero, add an option such as `tsx.Default("Max", float64(100))`; the same default applies while a reactive prop returns undefined, without replacing the component.

Data fields with documented Go defaults can be omitted too: a `Flow` node's `width` and `height` measure its JSX content when absent, an edge's omitted `width` uses the default stroke, and a quota row's omitted `pace` leaves its pace mark hidden.

Registering Go components and classes finds their exported fields and methods by reflection as the app runs. That lookup keeps the Go linker from dropping exported methods nothing calls, in the whole app and not only in what TSX registers, so linking `tsx` adds about 20 MB to a stripped desktop binary, more the more packages the app links.

## Signed packages

An app can run TSX it downloads, such as its own screens delivered anew or plugins, once it verifies the package. To start a standalone plugin package without writing host Go code, scaffold it from `#plugin`:

```sh
nsgo init -template github.com/nsgo-dev/nsgo-tsx#plugin myplugin
cd myplugin
go tool nsgo check
go tool nsgo test
```

The template configures `limits: default` and `capabilities` in `nsgo.yaml` so `go tool nsgo dev` previews the plugin under the same sandbox and capabilities a host grants, while `go tool nsgo tsx publish` packages `App.tsx` alone into a signed `.nsgopkg`. Declare what the package's code may reach in the TSX plugin's `capabilities` setting, in the package's `nsgo.yaml`; it is refused everything else:

```yaml
plugins:
  github.com/nsgo-dev/nsgo-tsx/cmd/nsgo-tsx:
    capabilities:
      network:
        hosts: [api.example.com, "*.cdn.example.com"]
      fs:
        read: ["/path/to/media"] # local directory roots for images, videos, audio and menu icons
      open_url: true # or { schemes: [https] }
      host: [search, "player.*"] # the app's handlers it may call
      permissions: [camera, microphone] # system permission keys it may check, request, open settings for or guide
      # webview: { hosts: [...], input: true, media: [microphone, camera] }, clipboard, picker, speech, text_to_speech, status_bar, notifications, biometrics, sign_in_with_apple, purchases, secrets, audio, gamepad, auth_session
```

Keep a root key offline and certify release keys with it, then sign the app in that directory with the TSX plugin's commands, which `nsgo tsx` runs in a module whose `go.mod` declares the plugin. `nsgo tsx keygen` prints a key pair and writes no file; run it once for the root and once for each release key. Public keys go in flags and the app's code; secret keys stay out of the repository and reach the plugin only through `NSGO_ROOT_KEY` and `NSGO_RELEASE_KEY`:

```sh
nsgo tsx keygen # once for the root, once for the release key
NSGO_ROOT_KEY=<root secret> nsgo tsx certify -key <release public> -apps 'com.example.*'
NSGO_RELEASE_KEY=<release secret> nsgo tsx publish -cert release.cert plugin
nsgo tsx verify -root <root public> plugin/dist/Plugin-1.0.0.nsgopkg
```

The app trusts the root's public key, written in its code, verifies the package off the engine's goroutine and shows it in `tsx.View`, sandboxed beside its own views. The package reaches the app only through the host channel the view gives it, and keeps its own part of the app's storage and secrets:

```go
trust, err := nsgopkg.OpenTrust(filepath.Join(cx.DataDir(), "trust"))
trust.AddRoot(root)
p, err := trust.Verify(data) // refuses tampered, revoked and older builds
channel := core.NewHost()
channel.Handle("search", func(c *core.HostCall) { c.Resolve(results(c.Data)) })
view := tsx.View{Package: p, Sandbox: tsx.Sandbox{Host: channel}}
core.Catch{Try: view.Render, Fallback: failed}
trust.Accept(p) // once it ran, older builds are refused
```

`Sandbox.Grant` gives it less than it declares, `Sandbox.Limits` other time budgets and quotas, and `Sandbox.Modules` Go functions and components beyond NSGo's own. Its keyboard shortcuts, back handlers and navigation stacks take effect only while the keyboard focus is in its view, and it moves the focus itself (`focus()`, `autoFocus`, `Keyboard.dismiss`, `setAccessibilityFocus`) only while the focus is already there or in answer to the user's press in it. It shows in a view of its own that fills the room its parent gives it, no more, and clips it, menus, popovers and toasts included; in a scroll view, put it in a view to let it take its content's height. A dialog, an alert, a context menu or an announcement of its shows only in the same way, and back closes a dialog of its even if it does not remove it. `View.Export` names a component the package's entry module exports, shown in place of the root the entry mounts, whose `mount` then neither renders nor runs its component, and given `View.Props`, a JSON-encodable map copied for each view, so one package provides several views, each with state of its own, under the same capabilities and limits; a missing export panics with `tsx.ErrNoViewExport` and one that is not a function with `tsx.ErrViewExportNotComponent`. A package whose entry exports functions is a plugin of functions: `tsx.Load(cx, p, tsx.Sandbox{})` runs it unseen and synchronously on the caller's goroutine, under a `cx` that belongs to a view tree (without one it returns `tsx.ErrNoTree`), or returns what its entry module threw as it loaded, and `Plugin.Call` calls them. `nsgo dev -plugin tsx.limits=default` runs an app as such a view would ([the TSX plugin](#the-tsx-plugin)), and `nsgo tsx revoke` signs a list of revoked release keys and packages for `Trust.UpdateRevocations`. [`examples/plugins`](../../examples/plugins) asks the user to grant a package's capabilities, installs it and runs it. `Limits.Memory`, 64 MiB by default, bounds what a package's JavaScript keeps on native targets, beyond what the runtime keeps as it starts: objects, closures, strings, arrays and buffers alike. `memory=<bytes>` in the plugin's `limits` changes the budget, and `memory=0` turns it off. Past the budget the engine measures what is still reachable, from the package's globals and from what the host holds of it, and a package that keeps too much stops with `ERR_NSH_QUOTA_EXCEEDED` and resource `memory`. A built-in that knows the size it would allocate, such as `new ArrayBuffer`, a typed array or `repeat`, throws a catchable `RangeError` instead, and what a built-in allocates counts once it returns. The browser keeps its own heap. An app that signs packages itself with `nsgopkg.Build`, or `nsgo tsx publish -extra <file>` with that file's bytes, can put metadata of its own in `nsgopkg.Contents.Extra`, such as what a plugin adds to its menus: it is signed with the package, and `Verify` returns it unchanged as `p.Extra` for the app to parse, so the app reads it without running the package's code.

Set `Sandbox.DisableStorage` to `true` to deny all reads and writes through `Storage` from `nsgo`. Each method throws an `Error` with the message `tsx: Storage is disabled for this sandbox`; existing data is left alone. A zero `Limits.Storage` still means no byte quota.

An app can sign its own JSON documents, such as a catalog of its plugins, with `nsgopkg.SignDocument` and verify them with `Signed.Open`, with the keys `nsgo tsx keygen` prints. Give each kind of document an `app:` context of its own with a version, as `app:catalog-v1`: a document never passes for another kind, nor for a package, certificate or revocation list. `Open` trusts exactly the public keys it is given, with no certificate or revocation list, and refuses body fields the type it decodes into lacks. The envelope holds no time or sequence, so an older document verifies as well as a newer one: put a version or expiry in the body and check it.
On native targets, `JSON.stringify` and `JSON.parse` throw a catchable `RangeError` for data nested more than 10,000 levels deep, and the built-ins that go down arrays, `Array.prototype.join`, `toString`, `toLocaleString` and `flat`, and so `String()` of an array, throw one past the call depth; deeper data would otherwise hang the call or end the app. The web uses the browser's built-ins.

On native targets, JavaScript calls nest at most 4,096 deep, and a deeper recursion throws a catchable `RangeError`. The web uses the browser's stack limit.

Native functions calling each other count against that depth as JS calls do: a getter, `toString` or `valueOf` that is a built-in, a regular expression whose `exec` is another of its methods, nested `Reflect.apply`, and chains of bound functions or proxies throw a catchable `RangeError` past it rather than ending the app, and a plugin's value nested deeper than it fails the call that converts it to Go with a `RangeError`.

On native targets, `Limits.Call` bounds each slice of JavaScript, including timer callbacks and promise continuations after `await`. Each promise reaction runs under the `Plugin.Call` that registered it: when a slice is cut, only the call that owns the cut reaction reports `tsx.ErrBudget` once, stops its remaining timers, drops its remaining queued reactions and ignores late host answers, while independent calls' queued reactions continue to run and the call that happened to drain the queue keeps its own result. Regular expressions stop with the slice that runs them.

`Limits.CallTotal` adds a wall-clock deadline for each plugin call and sandboxed view event. It includes time spent waiting and holds its timers, intervals, frames, promise continuations and host answers even after the call settles. At the deadline the pending work is dropped and a still-waiting call fails with `tsx.ErrBudget`. The entry module's work is held to `Limits.Load`, using `CallTotal` if `Load` is zero. Standalone host events use `CallTotal` from delivery. Use `Plugin.CallWithBudget` to get a handle to a waiting call's deadline. In a host's `Scope.Post`, call `budget.Extend(duration)` before that deadline to give only this call more time.

`Plugin.Interrupt` stops the runtime from any goroutine, drops its pending timers and fails current and later calls. `Plugin.Stopped()` and `Plugin.Err()` can also be read from any goroutine. `Err()` is nil while the runtime runs and returns its first stop reason once stopped. Closing the plugin or disposing its owner normally runs its cleanups and stops it with `tsx.ErrPluginClosed`. Set `Sandbox.OnStop` when calling `tsx.Load` to receive that reason once on the engine's goroutine, after waiting calls fail.

Set `Sandbox.OnError` when loading a function plugin to receive uncaught timer, animation-frame, `queueMicrotask` and `reportError` failures outside a waiting `Plugin.Call`. Each plugin’s handler runs on the engine goroutine, so a host can attribute failures and call `Plugin.Interrupt` when its breaker opens. Native slice-budget cuts also report `tsx.ErrBudget`, including a promise job whose call already settled. Ordinary callback errors leave the plugin running. Load and call-result errors still return to their callers, and views still use `core.Catch`; without a handler, existing boundary and app-report behavior remains.

Set `Sandbox.OnViewRuntime` to receive each view's `*tsx.ViewRuntime` on the engine goroutine before its entry module runs. Call `Interrupt` from any goroutine to stop its work and leave the last rendered view in place. `Stopped` and `Err` report its terminal state, with `tsx.ErrViewClosed` on normal disposal. `Sandbox.OnStop` also reports a view's terminal reason once.

`Plugin.JSTime` and `ViewRuntime.JSTime` report the elapsed time spent in the native runtime's JavaScript entries, including the current entry. Waiting between entries and time inside registered synchronous Go functions are excluded. `ViewRuntime.EngineTime` also includes synchronous Go calls and owned reactive, mounting, commit and layout work, including work still running. It excludes waiting between engine entries, work belonging to the host or another view, shared commit bookkeeping and native drawing. Both counters are safe to read from any goroutine. The browser's JavaScript turns outside NSGo cannot be measured or preempted. There both counters report unavailable and `Interrupt` stops future NSGo callbacks when the host regains control.

On the web, `tsx.View`, `tsx.Load` and any `tsx.Sandboxed` with capabilities, a `Grant` or `DisableStorage` run the package in an opaque-origin `<iframe sandbox="allow-scripts">` with a strict `Content-Security-Policy` (`connect-src 'none'`) and communicate with Go over a private `MessagePort` bridge. Package code cannot reach the page's `XMLHttpRequest`, `WebSocket`, clipboard, `localStorage`, cookies, trust store or window, so its capabilities hold as on moejs (though the browser engine still cannot interrupt a running synchronous JS slice). On JS hosts without DOM iframes, they refuse with `tsx.ErrUnisolated`. Set `Sandbox.WebUnisolated` only if you want to opt into running a trusted package in the page's own origin; it does not restore disabled NSGo `Storage` or protect the page's own storage.

## OTA updates

Releases that change only an app's TSX can ship as signed `.nsgopkg` packages referenced by a signed OTA manifest (`nsgopkg.Manifest`), across iOS, Android, desktop and web. Sign a manifest from a published package with `nsgo tsx manifest` (using `NSGO_ROOT_KEY`, or `NSGO_RELEASE_KEY` together with `-cert`) and verify it with `nsgo tsx verify-manifest`:

```sh
NSGO_RELEASE_KEY=<release secret> nsgo tsx publish -cert release.cert .
NSGO_RELEASE_KEY=<release secret> nsgo tsx manifest -cert release.cert \
  -url https://updates.example.com/App-1.0.2.nsgopkg \
  -channel stable -out ota-manifest.json dist/App-1.0.2.nsgopkg
nsgo tsx verify-manifest -root <root public> ota-manifest.json
```

Wrap `compiler.App` with `ota.AppWithConfig` (or `ota.App` with an `ota.Open` client) to enable OTA updates:

```go
func main() {
	nsgo.Run(ota.AppWithConfig(compiler.App(src, "App.tsx"), ota.Config{
		AppID:        "com.example.app",
		BuiltinBuild: 1,
		Roots:        []ed25519.PublicKey{rootKey},
		ManifestURL:  "https://updates.example.com/ota-manifest.json",
		Channel:      "stable",
	}, ota.AppOptions{
		CheckOnStart: true,
		Sandbox:      tsx.Sandbox{Grant: &hostCaps},
	}))
}
```

Downloaded packages are verified against `nsgopkg.Trust` (signature, certificate, revocations, minimum runtime, monotonic build) and staged atomically without hot-replacing the running process. On the next start the new package runs in trial mode; once its first frame mounts (or the host calls `Client.ConfirmHealthy` when `ManualHealthConfirm` is set) it becomes `current` and `Trust.Accept` raises the minimum accepted build. If a trial throws on load or crashes before confirmation, the client rolls back to the previous `current` package or the built-in bundle and marks the bad package's SHA-256 so it is skipped on future checks. `Sandbox.Grant` caps the package's capabilities (defaulting to empty capabilities when unset), so an OTA package never gains wider authority than the host app grants.

## Editors and tests

A `tsconfig.json` extending `.nsgo/tsconfig.json` gives editors the TSX's types, which the TSX plugin writes in `nsgo dev` and `nsgo check`. `*.test.tsx` files beside the app, written with `nsgo/test`, run with its Go tests ([Testing](#tests)).

## Tests

A TSX app's `*.test.tsx` files, written with `nsgo/test`, run with its Go tests once it enables the [TSX plugin](#the-tsx-plugin). Run `go tool nsgo test` in the app's directory, where its `nsgo.yaml` enables the plugin.

`open("App.tsx", { clock: {} })` runs the app on the manual clock, and `app.clock` moves it: `app.clock.runFor(ms)`, like `app.wait(ms)`, moves it a frame at a time, as `Advance` does, and `app.clock.fastForward(ms)` jumps ahead, as `FastForward` does. `clock: { time }` starts what `Date.now()` and `new Date()` read at `time`, a `Date` or milliseconds since 1970, and `app.clock.setSystemTime(time)` sets it later; neither moves a timer. Without `clock`, a headless app's time also passes while `waitFor` and `waitUntil` wait, a frame at a time, as it would on a device.

`open("App.tsx", { camera: true })` gives the test environment a camera so `Picker.canTakePhoto()` resolves `true` and `Picker.takePhoto` is recorded in `app.picks()` (with `camera: true`) and answered by `app.onPick`: return a `PickFile` or `PickFile[]` for the taken photo, `null` or `[]` to cancel, or throw an error to reject `Picker.takePhoto`. Without `camera: true`, `Picker.canTakePhoto()` is `false` and `Picker.takePhoto()` rejects.

To script a TSX app without a test file, pass its entry and the steps on standard input, written as a `*.test.tsx` test's body with `app` the app:

```sh
go tool nsgo test App.tsx < steps.ts
```

NSGo's [testing guide](https://github.com/nsgo-dev/nsgo/blob/main/docs/public/en/testing.md) covers the rest: running on a platform, time, and Go tests with `nsgotest`.

## Platform features

What NSGo's guides describe for Go apps, TSX apps reach as props and modules of the same names in lower camel case, such as `HitTestAlpha` as `hitTestAlpha`. Where TSX differs:

- **Terminal.** Import `github.com/nsgo-dev/nsgo-tsx/pkg/nsgopkg/terminal` for its effect to register `<Terminal>` in `nsgo/base`. Its props are `cursorBlink`, `minimumContrast`, `paddingColor` (`background`, `extend` or `extend-always`), `mouseReporting` (true by default), `mouseScrollPrecision` and `mouseScrollDiscrete`; appearance props change while the session continues.
- **Terminal actions.** The reactive `keybinds` and `rightClickAction` props update the view while keeping the session. Actions use Ghostty's names, such as `increase_font_size`; right-click values are `context-menu`, `paste`, `copy`, `copy-or-paste` and `ignore`. `menuClass`, `menuStyle`, `menuItemClass` and `menuItemStyle` style its menu; the style functions, `MenuItemLeading` and `ui/terminal` are Go only.
- **Web pages.** Import `Head` from `nsgo/web` and write `<Head title={title()} description="Your saved notes" />`; it updates the running document. For static HTML previews, prerender each URL as part of the site's deployment.
- **Web views.** A change of `injectedJavaScriptBeforeContentLoaded` loads the source again with the new script in the same web view; a change of `injectedJavaScript` makes a new web view, as a change of `userAgent`, `userAgentSuffix` or `mobile` does. On HarmonyOS a change of either script makes a new web view.
- **Sounds.** `nsgo/audio` gives `supported()` and `loadSound(uri)`, under the `audio` capability in signed packages. A sound's `play({ volume, rate, pan, loop, muted })` returns a playback with `setVolume`, `setRate`, `setPan`, `stop` and a reactive `ended`. A refused load rejects with an `Error` whose `reason` names the audio error and whose `code` is `ERR_ACCESS_DENIED`, `ERR_NSH_QUOTA_EXCEEDED` or `ERR_FEATURE_UNAVAILABLE_ON_PLATFORM`.
- **Releasing sounds.** A sound is released only by `close()` or when its view goes; in a sandbox each load counts against `Limits.Sounds` (256 by default) until it fails or its sound closes.
- **Sensors.** `Sensors` mirrors Go's motion and activity methods, in milliseconds.
- **Permissions.** `Permissions` from `nsgo` exposes `status(permission)`, `request(permission)` and `openSettings(permission)`, and `guide(permission, options?)` from `nsgo/desktop` returns `{ result, stop() }` on `desktop.GuidePermission`. Sandboxed packages must declare the permission keys they ask for in `capabilities.permissions` (and sensor/notification capabilities for sensor or notification `status`/`request`); ungranted keys answer `"unavailable"` or `false`.
- **Canvas.** `ctx.imageSmoothingEnabled = false` draws pixel art without smoothing, and `drawTintedImage(image, tint, ...args)` takes the coordinate forms of `drawImage`.
- **Debugging.** A TSX app's state, computations and writes are named by their TSX lines in NSGo's DevTools, through the bundles' source maps, and on Apple platforms its console output goes to the unified log, as the Go logger's does.
