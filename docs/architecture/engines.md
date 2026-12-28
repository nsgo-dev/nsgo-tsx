# Engines and NSH

TSX began as a Go port of NSH's TypeScript runtime, part by part; it now grows its own way, so nothing checks it against NSH's apps.

## The ports

| NSH | NSGo | Part |
| --- | --- | --- |
| `nsh-bundler`: Oxc, `jsx.rs`, rolldown, `hot.rs`, `split.rs` | `pkg/bundler`: esbuild, `jsx.go`, `hot.go`, `split.go` | TSX to one script; asset imports; hot and split bundles |
| `nsh-js` `reactive.rs`, `resource.rs` | `pkg/tsx`: `reactive.go`, `services.go` | `signal`, `computed`, `effect`, `batch`, `untracked`, `cleanup`, `resource` |
| `nsh-js` `dom.rs`, `list.rs` | `pkg/tsx`: `dom.go`, `components.go`, `face.go`, `elements.go` | `nsgo:rt`, what compiled JSX calls; the primitives |
| `nsh-js` `protocol.rs`, `nsh-core` `style.rs` | `pkg/tsx`: `protocol.go`, `hostprops.go`, `stylekeys.go`, `css.go` | Props and style objects decoded into `core`'s values |
| `nsh-js` `components.rs`, `navigation.rs` | `pkg/tsx`: `goface.go`, `base.go`, `dialog.go`, `navigation.go`, `toasts.go` | Go components in TSX: `nsgo/base`, an app's own |
| `nsh-js` `classes.rs`, `nsh-core` `call.rs` | `pkg/tsx/classes.go` | Go classes and functions in TSX, async ones as promises |
| `nsh-js` `hot.rs`, `chunks.rs` | `pkg/bundler/hot.go`, `split.go` (their runtimes), `pkg/tsx/components.go` | Hot updates; chunks loaded on demand |
| `nsh-js` `animated.rs`, `touch.rs`, `canvas.rs` | `pkg/tsx`: `animated.go`, `touch.go`, `canvas.go` | Animation, gestures and the responder, Canvas 2D |
| `nsh-js` `i18n.rs`, `nsh-core` `i18n.rs`, `nsh-i18n` | `pkg/tsx`: `translations.go`, `i18n.go`; `pkg/compiler/app.go` | An app's text: `t`, `setLocale`, the languages and the fallbacks; `locales/` files |
| `nsh-js` `env.rs`, `platform_modules.rs`, `desktop.rs`, `host_channel.rs`, `nsh-base`'s `title_bar.rs`, `nsh-core`'s `desktop_files.rs` | `pkg/tsx`: `env.go`, `platform.go`, `desktop.go`, `services.go`, `host.go`, `filedialog.go` | The environment, services, `nsgo/mobile`, `nsgo/desktop`, `TitleBar`, `host` |
| `nsh-js` `web/` | `pkg/websrc/web.js`, `pkg/tsx`: `web.go`, `intl.js`, `intl.go` | Web APIs and `Intl` |
| `nsh-js` `sandbox.rs`, `nsh-core` `access.rs` | `pkg/tsx/sandbox.go`, NSGo's `core/access.go` | Time budgets, stack depth, hardening, quotas; capabilities |
| `nsh-js` `declarations.rs` | `pkg/tsx/declarations.go`, `pkg/types/*.d.ts` | `.nsgo/types` |
| `nsh-testing`'s `nsh/test` | `pkg/tsxtest` | `*.test.tsx` as Go tests |
| `nsh-core`'s `Op` | `core.Element` | Elements built one change at a time |
| `nsh-package` | `pkg/nsgopkg` | Signed packages, certificates, revocation lists and the trust store |
| `nsh-platform-web`'s `src/browser/`, `web/browser/` | `internal/js` | The page's engine on the web |

Read the NSH file before changing its port, and keep the port's names and order where Go allows, so NSH's next change maps onto it.

## The engines

[moejs](https://github.com/MoeForge/moejs) runs the JS on every target but the web: pure Go, so it builds everywhere. It replaced goja for faster JS execution, fewer allocations, cheaper Go/JS calls and a measured heap limit per realm. On the web the page's own engine runs it, keeping the engine out of WebAssembly. `internal/js` defines the runtime, value and object operations TSX uses on both engines.

The native adapter (`moejs*.go`) works on moejs's `engine` package: a call from Go into JS runs the promise jobs as the outermost one returns, and a Go panic unwinds the JS frames to the Go code that called JS, which finds the realm restored (`CallState`). It makes Go values objects whose prototype holds their type's methods and fields, as the browser adapter does. The browser adapter implements the operations through `syscall/js`.

CI runs the JavaScript API and TSX runtime suites on moejs and in Chromium (`go tool nsgo test -target web ./internal/js` and `go tool nsgo test -target web ./pkg/tsx`).

The alternatives to moejs fail a [principle](../../AGENTS.md#principles) or a target:

| Engine | Verdict |
| --- | --- |
| QuickJS through cgo, NSH's | cgo and C on every target |
| `modernc.org/quickjs` (QuickJS translated to Go) | Linux only |
| QuickJS in WebAssembly on wazero | iOS forbids generated code, so wazero interprets an interpreter there |
| The system's (JavaScriptCore) | A bridge per platform; Android's runs only out of process |
| goja, the engine before moejs | Slower, no heap limit, and a fork for native recursion depth and allocation metering |

The runtime reads engine differences from `internal/js.Properties`: interrupting a running slice and tracking promise reaction owners (`TracksReactions`) on moejs, and promise reactions on a later page turn, built-in `Intl` and access to the containing page's APIs on the browser engine.

What moejs lacks, and the answer:

- **ES modules and `import()` of a bundle's own modules**: esbuild links the app into one script and lowers `import()`; imports of NSGo's modules become `require` of the modules the runtime makes.
- **Bytecode in packages**: bundles carry source, compiled as they load.
- **An async context**: moejs has no built-in async context hook and drops its own job queue on interrupt. The adapter wraps `Promise` and `Promise.prototype.then` before hardening freezes them to capture `AsyncContextTracker` at registration time.

  Reactions drain one by one from a Go-managed queue under the registering call's owner, untracked, so a budget cut fails only that call while independent calls' queued reactions continue (`SetPromiseJobFilter`, `DrainPromiseJobs`).
- **Locale data**: moejs's `Intl` has eleven languages and no `Collator`, so `intl.go` gives `Intl.NumberFormat`, `PluralRules` and `Collator` CLDR's data through `golang.org/x/text`, dates in English, and patches `Number`, `Date` and `String`'s locale methods.
- **Speed**: slower than V8 and about QuickJS's, so NSH's first performance rule still holds: only the app's code is JS.

The adapters share the method sets in `runtime.go` and `value.go`. `Runtime.ToObject` boxes a value with the prototypes of that runtime's realm. Object handles preserve JavaScript identity across callbacks, property access and promise settlement.

### The page's engine

Each `js.Runtime` on the web is a realm of its own, a hidden iframe of the page's origin, removed with the app: a bundle runs in it as a script, and what the runtime installs (`require`, `nsgo:rt`, the web APIs, timers on the app's clock, `Date` reading it) is its globals, as on moejs. The iframe is no sandbox: the app has the page's authority.

- A release's page loads the realm scripts before start: `websrc`'s runtime helpers (`nsgo-runtime.<hash>.js`) plus the app's bundle and chunks ([tool](compiling.md#the-tool-plugin)).

  Each registers itself on the realm's `__nsgoPrograms` or `__nsgoScripts`, so nothing compiles from strings and CSP needs no `'unsafe-eval'`. Dev, test and `tsx.View` builds create their own iframe and compile sources dynamically.

- Primitives are copied into Go and objects are handles; Go functions are JS functions calling back through one `syscall/js` function by ID, Go values objects whose prototype holds their type's methods and fields, both let go of when JS collects them (`FinalizationRegistry`).

  Values export as moejs's adapter exports them.
- DevTools captures call stacks where JavaScript enters Go, so the browser's stack limit leaves room for the TSX caller and its source map.
- What JS throws comes back as an `*Exception`, its stack read through the bundle's source map as on moejs; a JS error a Go function panics with is thrown in JS; any other Go panic unwinds JS and goes on in the Go code that called it, even if JS caught it.
- Promise reactions and the browser's own callbacks run once Go gives the page its turn, after the engine's commit, not as the outermost call returns. What they call of Go runs under the app's root, untracked, and a commit follows (`engine_browser.go`).

  On moejs a continuation runs under the owner of the call that registered it. The page engine runs the continuation in a separate turn under the app root. `nsgotest`'s headless runs give the page its turn as they settle on the web.
- The page's `Intl` is the browser's; `intl.go` is moejs's alone.
- The page's engine cannot be interrupted while JavaScript runs. `CallTotal` can drop NSGo's waiting work after control returns to Go. The browser supplies the stack depth, and sandbox hardening applies.
- A sandbox with `Capabilities`, `Grant` or `DisableStorage` runs on the web in an opaque-origin `<iframe sandbox="allow-scripts">` with strict CSP (`default-src 'none'; connect-src 'none'`) and neutralized globals.

  It reaches Go-backed capabilities, the reactive tree and timers over a private `MessagePort` (`pkg/tsx/isolated.go`, `internal/js/isolated_browser.go`, `pkg/websrc/isolated.js`), keeping untrusted code off the host origin's APIs and storage. Hosts without a DOM iframe return `ErrUnisolated`; `Sandbox.WebUnisolated` opts back into a same-origin iframe.

## Where this departs from NSH

| NSH | NSGo | Why |
| --- | --- | --- |
| QuickJS | moejs | No C and no cgo, on every target |
| `onKeyDown` and `onKeyUp` return nothing; `captureKeys` consumes a key and the event bubbles to the listening ancestors | `onKeyDown` returns `true` to consume the key, and only the focused view hears it | NSGo's `View.OnKeyDown` hears the focused view alone and consumes by its result |
| The web's app as ES modules from blob URLs, with the browser's `fetch`, streams and URLs | The bundle as a script, with `web.js`'s APIs over Go's, as on moejs | esbuild already links the app into one script, which then starts as it loads; `asset:` URLs, the test network and `WithFetcher` answer the same on every target |
| Oxc, `jsx.rs`, rolldown | esbuild and a port of `jsx.rs` on moejs's parser, over CommonJS | Go libraries, no Node; esbuild links the app into one script |
| `nsh build` writes the bundle | The tool compiles ahead into the package through `-overlay`; `go run` and `go test` compile at start | Plain Go commands keep working; packages ship no compiler |
| Bytecode in packages | Source only | A package stays readable and verifiable as source; moejs compiles a bundle as it loads |
| Assets in packages, extracted to a directory per package | One bundle with its assets inline, nothing extracted | The bundler already inlines assets; a package needs no files on disk |
| Swift and Kotlin trust APIs (`NshTrust`, `openPackage`) | `pkg/nsgopkg` and `tsx.View` in the Go app on every target | An NSGo app is Go on iOS and Android too, embedded or not ([embedding](https://github.com/nsgo-dev/nsgo/blob/main/docs/architecture/embedding.md)) |
| A heap limit | Time, quotas and `Limits.Memory`, moejs's measured limit | moejs and the host share Go's heap, so the limit counts what the realm reaches and what built-ins charge |
| `toMatchObject` reads an expected plain object's keys off a value of any class, an array, a `Date`, a `Map`, a `Set` and a typed array among them | An expected plain object matches a plain object or an `Error` only | A `Date` holds no key of its own; a key read off a `Map` or a typed array hides a class mix-up a test should see |
| The clipboard, the picker and speech checked in the core too | In the runtime's modules only | A Go component's copy, paste, pickers and microphone act on the user's own input |
| Every module of the runtime | What NSGo registers `SandboxSafe` into `SandboxModules`, the rest as `Sandbox.Modules` names it | Registered Go functions and components such as `Terminal` reach past the capabilities, and a new one stays out until decided |
| A plugin's storage as the host decides | A partition of the app's under its app ID | Each app shares its store, quota and backend with its partitions, including on the web |
| Top-level navigations refused on every platform | Initial sources, `Ref.Load`, `HTML` (`srcdoc`), `data:text/html` navigations and iframe `sandbox` restrictions are enforced on the web; subsequent navigations inside a cross-origin `http(s)` iframe remain unobservable | The browser's same-origin policy hides what a cross-origin `<iframe>` navigates to after loading |
| Capabilities, storage partitions and the trust store held on every platform | On the web, sandboxed packages run in an opaque-origin `<iframe sandbox="allow-scripts">` with strict CSP over a private `MessagePort` bridge (or with the page's authority under `Sandbox.WebUnisolated`) | The opaque origin and `connect-src 'none'` CSP keep package code off the page's own APIs and storage while Go enforces capabilities; the browser engine still cannot interrupt a running synchronous JS slice |
| Nodes released when collected | Released with their owner | Go's collector cannot tell the tree's handler closures from the app's references |
| Rust components' JS face generated from specs | Go components read by reflection as they are made, declarations from their types | One registration call, no generator step; making a component is not a hot path |
| `#[class]`, `#[getter]`, `async fn`, `Callback<A, R>` | `RegisterClass` with getters by name, a leading `context.Context`, plain Go funcs | Go has no attributes or `async`; a context is how Go code that waits says so |
| Shared chunks of modules several chunks import | Each chunk holds the modules it imports beyond the entry's, defined once by key | esbuild splits only ES modules, and the bundle is one script; a module two chunks import costs bytes, not a second instance |
| Development bundles of one chunk per module, patched | The whole hot bundle again, its unchanged modules not run | A bundle compiles in milliseconds; only the modules' code is compared |
| Web APIs in Rust | Thin JS classes over Go natives (`web.js`) | Little code; only `fetch`, encoding and URLs need the system |
| `Intl` for every CLDR locale | Numbers, plurals and collation by CLDR; dates in English | `golang.org/x/text` has no date formats |
| rust-i18n finds a key by dropping the locale's last subtag (`zh-Hant-TW`, `zh-Hant`, `zh`) | `i18n.Parent`'s CLDR parents, then English (`zh-CN` asks `zh-Hans`, `en-AU` asks `en-001`) | CLDR knows the parents a tag really has, and NSGo already falls back by them |
| `nsh-i18n` reads an app's `locales/` when it builds and ships the text in its package | `compiler.App` reads them from the app's own files when it starts, the folder embedded with its sources | A Go app ships its files itself, and the tool compiles only its bundles |
| `nsh/i18n` and the shown language read through `nsh`'s `locale()` | `nsgo/i18n` also has `language()`, and NSGo's `i18n.Catalog.Match` picks the shown language from the app's one locale | An app's locale and its text's language differ (`zh-CN` shows `zh-Hans`), as NSGo's own text already has it; NSGo has no list of the user's preferred languages to pick from |
| A `TitleBar` that measures where it is in the window again when a container around it moves it without changing its frame in that container, and animates its insets as the controls come into a full-screen bar | It measures from its `OnLayout`, when its own frame changes, and sets the insets at once | NSGo reports a view's layout when its frame in its parent changes, and the bar's own width changes whenever a pane beside it does; a delay to the insets would need a transition on padding |
| `Tray.set` replacing one icon's options, with title runs, colors and a placement | `Tray.set` making the app's icon once over `desktop.NewTray` and following its title, tooltip, drawing, menu and click; `title` is a plain string beside the icon, which only macOS shows | `desktop.Tray` takes a string title, and a view that draws the icon |
| `openPath` takes what `fs.read` grants or the user picked | A pick grants nothing and capabilities open nothing; open filters merge, 100 picks at most | TSX has no `fs`; NSGo grants no `open`, one type group |
| `Application.on` with a payload for each event it reports | `on("reopen")` alone | The rest of the app's events are not in `nsgo/desktop` yet |
| `nsh.json` | `nsgo.yaml` | Configuration is YAML |
| `nsh check` downloads `tsc` from npm | `go run` builds it | Only Go is assumed |
| `MediaSession` | [Differs](runtime.md#mediasession) | Now Playing |
| The modules `nsh`, `nsh/*`, `nsh:rt` | `nsgo`, `nsgo/*`, `nsgo:rt` | The product's name |
