# Sandbox

How TSX runs code it does not trust: the limits, capabilities and isolation a package runs under, on moejs and in the browser.

Limits and checks are Go's, never JS's, since a bundle holds only the app's code. Go code, an app's and its components', is trusted native code; only TSX modules are sandboxed, signed and held to capabilities. `tsx.Sandboxed(name, bundle, sandbox)` runs a bundle within a `tsx.Sandbox` (`sandbox.go`), which the Go code running it sets; `tsx.View` runs a package so.

- **Stack depth.** moejs bounds JS and nested native calls at 4,096 frames (`engine.MaxCallDepth`) and stops Go conversion (`Export`) at the same depth with a catchable `RangeError`.

  The moejs adapter also wraps `Function.prototype.bind` before hardening so bound chains past `engine.MaxCallDepth` return guarded functions throwing `RangeError` on call, `new` and `Reflect.construct` in O(1). NSH lets hosts choose depth; moejs fixes it and browsers set their own.
- **Time budgets.** A native sandbox has `Limits.Load` and `Limits.Call` (10 seconds to load and 2 seconds per JS slice by default).

  Each `Plugin.Call` owns its timers, frames and host promises. The moejs adapter wraps `Promise` and `Promise.prototype.then` before hardening so `.then` and `await` reactions capture the registering call's owner (`AsyncContextTracker`) and drain untracked in a Go-managed queue. `within` interrupts slices at the earlier of their budget and `CallTotal` deadline.

  Go reading a bundle's value may run its code too: an accessor, a proxy's trap, a `toString`. Whole operations, such as listing or looking up an export, converting a result or describing an error, take one slice (`runtime.reading`), and any other read outside a slice gets one of its own (`js.SetEntryGuard`). Exports are read live rather than copied at load, because bundles export ES bindings as accessors.

  A cut slice fails its call with `ErrBudget`, stops its timers and filters out its queued reactions (`SetPromiseJobFilter`), without panicking into `Catch`. Independent calls' queued reactions stay queued and resume on the next turn (`DrainPromiseJobs`). Regular expressions stop with the slice.

  `CallTotal` holds a call, standalone host events and (when `Load` is zero) the entry module to a wall-clock deadline. Its watchdog posts expiration to the engine goroutine; `Plugin.Interrupt` stops the runtime from any goroutine (`markStopped` under `stopMu`, moejs interrupt, then `failCalls` on the engine goroutine).
- **Other limits.** Hardening deletes `eval`, refuses `Function` constructors and freezes language intrinsics. moejs built-ins count against call depth, and `JSON.stringify`/`JSON.parse` stop at 10,000 levels with a catchable `RangeError` (#875, #928).

  The web uses the browser's built-ins. Elements past `Nodes` (200 000) stop the VM: it is interrupted with `ERR_NSH_QUOTA_EXCEEDED`, which no `catch` stops, panics into the nearest `core.Catch`, and runs no JS after. Waiting timers past `Timers`, fetches past `Requests`, `nsgo/audio` loads pending or open past `Sounds` (core's sound quotas count distinct sources, while each load holds a handle until its sound closes or the view goes), a body past `Body` and storage past `Storage` fail the call with the same code.

  `Memory` (64 MiB in `DefaultLimits`) is moejs's memory limit on the realm, above what the realm keeps as the limit is set (`js.SetMemoryLimit`): moejs counts what the JS allocates and, past the limit, measures what is reachable from the realm and from the objects Go holds (the adapter's wrappers, weakly registered as live roots), stopping the VM with `ERR_NSH_QUOTA_EXCEEDED` once that does not fit. Each outermost entry rebases the count on a paced measurement, so what calls drop does not add up.

  With `Limits.Memory`, the moejs adapter wraps high-allocation array, string and buffer built-ins before hardening freezes intrinsics. Each wrapper checks allocation size against the remaining budget and stops the VM with `ERR_NSH_QUOTA_EXCEEDED` instead of hitting the time budget or throwing a catchable `RangeError`. Runtimes without `Limits.Memory` install no wrappers; the web keeps its own heap.

  A length costs JS nothing, while Go's slice has room for every element, so what Go makes of a bundle's values is counted by itself (`js.Runtime.Converting`): a conversion, nested values included, takes about 1M missing elements at most on every target and, natively, as many bytes as `Limits.Memory`, else it throws a catchable `RangeError`. A number that has a component make as many of something, such as `Rating`'s `max`, is held to `Limits.Nodes`, and one that counts rows to `Limits.Memory` (`runtime.count`): name a new component's count in `counts`.
- **Capabilities** (`nsgopkg.Capabilities`, [signed packages](packages.md)): undeclared capabilities are refused and `Sandbox.Grant` narrows them. On the web, sandboxes run in an opaque-origin `<iframe sandbox="allow-scripts">` over `MessagePort` unless `Sandbox.WebUnisolated` is set ([the page's engine](engines.md#the-pages-engine)).

  Core enforces grants (`core.Access`, `Scope.ProvideAccess`) wherever requests originate, including Go components showing package data: media/image loads check canonicalized `http(s)` URLs (including redirect hops in `imageload`) against `network` and symlink-resolved local paths against `fs.read`; `OpenURL`, `statusBar`, `authSession`, `audio`, `gamepad`, `secrets` (partitioned per app ID), `textToSpeech`, `host` calls and `permissions` (including `nsgo/desktop`'s `guide`) check their matching capabilities.

  `WebView` sources require `webview` (never `fs.read`), and each platform refuses disallowed top-level navigations and downloads (`WebConfig.Navigable`, with `input` and `media` sub-grants). On the web, restricted iframes enforce `sandbox`, CSP, static sanitization and bridge guards for `HTML`/`data:text/html` sources, while cross-origin `http(s)` iframes remain opaque after loading.

  A refused source shows nothing and reports `OnError`, once; a refused service answers as the system would with nothing there and logs once. A screen's or modal's status bar asks for `statusBar` only when its setting sets something, so a TSX `Dialog` or `Screen` without a `statusBar` prop asks nothing and does not use up that log line (`Tree.bindStatusBar`).

  The runtime checks what only it makes: `fetch`, every redirect hop included, which refuses `file:` URLs; `Clipboard`, `Picker`, `Speech.start`, `Notifications`, which `notifications` grants, and `AuthSession.start`, which `authSession` grants. Its calls fail with `ERR_ACCESS_DENIED`, `permission` and `resource`; `fetch` with a `TypeError` carrying them.
- **Imports.** A sandboxed bundle imports `SandboxModules`, NSGo's own, with what is registered into them `SandboxSafe()`: a component, part, class or static is hidden from sandboxes until its registration says so, so a new one reaches plugins only by a decision.

  Not so marked are `Terminal`, `MenuButton` (whose menu item roles act on the whole app, such as `quit`), `Scrollbar.setTheme`, `nsgo/ui`'s `Scrollbar.setDefaultTheme`, and functions registered with `RegisterFunctions`. The runtime also withholds `setColorScheme`, `BackHandler.exitApp`, `openPath` and `revealPath` (`appWide`).

  A bundle imports those, other modules and the embedding app's native components only when `Sandbox.Modules` names them (`myapp`, `nsgo/base.Terminal`, `nsgo/base.Scrollbar.setTheme`, `nsgo.setColorScheme`, `native:MapView`, `*`).

  `pkg/tsx/testdata/sandbox-surface.txt` lists what a default sandbox imports, its exports' members included, and a test fails when it changes. As a sandbox reads the registry when it first imports a module, `Register` and its kin panic once an app has started, and into the `nsgo` modules from a package outside this module and NSGo's, told by the caller's function name.
- **Host controls.** `Plugin.CallWithBudget` extends one waiting call's wall deadline on the engine goroutine, between VM entries. An expiration posted before the extension checks the current deadline. A sandboxed view applies `CallTotal` to events and the work they start.

  `Sandbox.OnViewRuntime` publishes an interruptible view handle before the entry script, leaving the view mounted on host interruption and reporting `ErrViewClosed` when normally disposed. The host reads `JSTime` across completed and active entries. Synchronous registered Go functions pause the measurement, and a nested JavaScript entry resumes it for as long as it runs. `ViewRuntime.EngineTime` additionally measures synchronous Go calls and the view's owned reactive, mounting, commit and layout work, including an active span.

  Core scopes switch attribution at ownership boundaries (`ObserveWork`, `BeginWork`); layout nodes carry the same optional hook, so nested work counts once and host or sibling work pauses the counter. Ordinary graphs install no observers. Waiting, shared commit bookkeeping and native drawing are excluded.

  On the web, interruption cooperatively drops future NSGo callbacks and attributes `JSTime` and `EngineTime` per view. Unisolated realms wrap `Promise.prototype.then` before hardening so promise reactions enter both clocks and synchronous Go calls pause `JSTime`. Isolated iframes time guest turns with a private `performance.now` handle and report them over `MessagePort`.

  Engine-internal `async`/`await` continuations, browser-owned callbacks outside wrapped hooks, and browser timer coarsening remain outside the runtime's measurement.
- **The window around it.** Key bindings and back handlers fire only while focus is inside the sandbox's view (`Scope.Confine`), so `when: "always"` reaches only its own fields and unhandled presses pass to the host.

  Nor does it take the focus on its own: a ref's `focus()`, `autoFocus`, `Keyboard.dismiss` and `setAccessibilityFocus`, its Go components' too, move the focus only while it is already in its view or as the user's input on its view is handled, until the commit after it ([keyboard focus](https://github.com/nsgo-dev/nsgo/blob/main/docs/architecture/interaction.md#keyboard-focus)), so a timer cannot pull the host's keys and typing into it.

  It shows in a view of its own that the host's scope owns (`Sandboxed`), which grows into the room its parent gives it and shrinks to it, so it cannot grow over the host's views (in a scroll view it takes the scroll view's height unless the host puts it in a view of its own), and clips it: its views take no touch outside it, and its overlays, popovers, menus and toasts are hosted, sized and placed in it, so a host that gives it a small view gets small popups.

  What that view cannot clip, a dialog the platform presents, an alert or a context menu, and `announce`, wait for the same window as the focus; its overlays and navigation stacks hear back only while the focus is in it, and back closes a dialog it showed whether or not it removes the dialog.
- **Host and storage.** `Sandbox.Host` is the only host its `host` module reaches (`Scope.ProvideHost`); the app's handlers run outside the plugin's owner and are held to the [scope they call services on](https://github.com/nsgo-dev/nsgo/blob/main/docs/architecture/core.md#access).

  A package stores data in its own partition under its app ID (`Scope.ProvideStorage`), which the app's own `Storage` neither lists nor clears. `Sandbox.DisableStorage` makes the NSGo `Storage` methods throw `tsx: Storage is disabled for this sandbox` without accessing the partition. A zero `Limits.Storage` still means no byte quota.
- **Plugins of functions.** `tsx.Load` runs a headless package in a tree-attached scope and returns entry throws directly. `Plugin.Call` invokes bundle exports (`__nsgo_exports`), resolving promises with JSON arguments and results and preserving `*core.Error` codes.

  A scope without a tree returns `tsx.ErrNoTree`. `Plugin.Stopped()` and `Err()` read the first terminal reason under `stopMu`. Close and owner disposal record `ErrPluginClosed` after the plugin's cleanups if no earlier stop won. The engine fails waiting calls and invokes `Sandbox.OnStop` once. `Sandbox.OnError`, when supplied to `Load`, receives uncaught callbacks outside waiting calls on the engine goroutine. `callbackError` keeps nested JS throws on their JS catch path; `queueMicrotask` forwards its implementation promise’s rejected callback, and `reportError` uses the same plugin handler.

  A slice cut in a promise job whose owner's call settled reports `ErrBudget` once. Ordinary callback failures leave the plugin running for the host’s breaker to decide; entry, returned-call and view-boundary failures retain their existing routing.

[Issues](https://github.com/nsgo-dev/nsgo-tsx/issues) track remaining sandbox gaps.
