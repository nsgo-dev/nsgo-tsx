# Engines and NSH

TSX began as a Go port of NSH's TypeScript runtime, part by part; from 2026-11-08 it grows its own way (decided by the user), so nothing checks it against NSH's apps. This subject maps the ports, explains the two JavaScript engines, and records where TSX departs from NSH.

## The ports

| NSH | NSGo | Part |
| --- | --- | --- |
| `nsh-bundler`: Oxc, `jsx.rs`, rolldown, `hot.rs`, `split.rs` | `bundler`: esbuild, `jsx.go`, `hot.go`, `split.go` | TSX to one script; asset imports; hot and split bundles |
| `nsh-js` `reactive.rs`, `resource.rs` | `reactive.go`, `services.go` | `signal`, `computed`, `effect`, `batch`, `untracked`, `cleanup`, `resource` |
| `nsh-js` `dom.rs`, `list.rs` | `dom.go`, `components.go`, `face.go`, `elements.go` | `nsgo:rt`, what compiled JSX calls; the primitives |
| `nsh-js` `protocol.rs`, `nsh-core` `style.rs` | `protocol.go`, `hostprops.go`, `stylekeys.go`, `css.go` | Props and style objects decoded into `core`'s values |
| `nsh-js` `components.rs`, `navigation.rs` | `goface.go`, `base.go`, `dialog.go`, `navigation.go`, `toasts.go` | Go components in TSX: `nsgo/base`, an app's own |
| `nsh-js` `classes.rs`, `nsh-core` `call.rs` | `classes.go` | Go classes and functions in TSX, async ones as promises |
| `nsh-js` `hot.rs`, `chunks.rs` | `bundler/hot.go`, `split.go` (their runtimes), `components.go` | Hot updates; chunks loaded on demand |
| `nsh-js` `animated.rs`, `touch.rs`, `canvas.rs` | `animated.go`, `touch.go`, `canvas.go` | Animation, gestures and the responder, Canvas 2D |
| `nsh-js` `env.rs`, `platform_modules.rs`, `desktop.rs`, `host_channel.rs` | `env.go`, `platform.go`, `services.go`, `host.go` | The environment, services, `nsgo/mobile`, `nsgo/desktop`, `host` |
| `nsh-js` `web/` | `websrc/web.js`, `web.go`, `intl.js`, `intl.go` | Web APIs and `Intl` |
| `nsh-js` `sandbox.rs`, `nsh-core` `access.rs` | `sandbox.go`, NSGo's `core/access.go` | Time budgets, stack depth, hardening, quotas; capabilities |
| `nsh-js` `declarations.rs` | `declarations.go`, `types/*.d.ts` | `.nsgo/types` |
| `nsh-testing`'s `nsh/test` | `tsxtest` | `*.test.tsx` as Go tests |
| `nsh-core`'s `Op` | `core.Element` | Elements built one change at a time |
| `nsh-package` | `pkg` | Signed packages, certificates, revocation lists and the trust store |
| `nsh-platform-web`'s `src/browser/`, `web/browser/` | `internal/js` | The page's engine on the web |

Read the NSH file before changing its port, and keep the port's names and order where Go allows, so NSH's next change maps onto it.

## The engines

[moejs](https://github.com/MoeForge/moejs) runs the JS on every target but the web: pure Go, so it builds everywhere. It replaced goja and NSGo's fork of it (decided by the user, 2026-12-03): on NSGo's workloads it runs JS two to seven times as fast with a fraction of the allocations, calls between Go and JS take half the time, and it holds a realm to a measured heap limit. On the web the page's own engine runs it, as NSH 0.4.0's does (decided by the user, 2026-11-08), which keeps the engine out of the WebAssembly. `internal/js` defines the runtime, value and object operations TSX uses on both engines.

The native adapter (`moejs*.go`) works on moejs's `engine` package: a call from Go into JS runs the promise jobs as the outermost one returns, and a Go panic unwinds the JS frames to the Go code that called JS, which finds the realm restored (`CallState`). It makes Go values objects whose prototype holds their type's methods and fields, as the browser adapter does. The browser adapter implements the operations through `syscall/js`.

CI runs the shared JavaScript API and TSX runtime suites on moejs and in Chromium (`go tool nsgo test -target web ./internal/js` and `go tool nsgo test -target web .`).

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
- **An async context**: moejs has no built-in async context hook and drops its own job queue on interrupt, so the moejs adapter wraps `Promise` and `Promise.prototype.then` before hardening freezes them (routing `await` through `then` as well), captures the `AsyncContextTracker` context at registration time, and drains reactions one by one from a Go-managed queue—untracked as QuickJS's run after the effect in NSH, under the owner of the call that registered each reaction, and retaining independent calls' queued reactions across a budget cut (`SetPromiseJobFilter`, `DrainPromiseJobs`).
- **Locale data**: moejs's `Intl` has eleven languages and no `Collator`, so `intl.go` gives `Intl.NumberFormat`, `PluralRules` and `Collator` CLDR's data through `golang.org/x/text`, dates in English, and patches `Number`, `Date` and `String`'s locale methods.
- **Speed**: slower than V8 and about QuickJS's, so NSH's first performance rule still holds: only the app's code is JS.

The adapters share the method sets in `runtime.go` and `value.go`. `Runtime.ToObject` boxes a value with the prototypes of that runtime's realm. Object handles preserve JavaScript identity across callbacks, property access and promise settlement.

### The page's engine

Each `js.Runtime` on the web is a realm of its own, a hidden iframe of the page's origin, removed with the app: a bundle runs in it as a script, and what the runtime installs (`require`, `nsgo:rt`, the web APIs, timers on the app's clock, `Date` reading it) is its globals, as on moejs. The iframe is no sandbox: the app has the page's authority.

- A release's page makes that iframe and loads into it, before the app starts, the scripts its realm runs: `websrc`'s sources (the helpers, `web.js`, the props helpers, `Date`'s patch and the sandbox's hardening), which the TSX plugin gives the site as `nsgo-runtime.<hash>.js`, and the app's bundle and chunks beside them ([tool](compiling.md#the-tool-plugin)).

  Each registers itself on the realm's `__nsgoPrograms` or `__nsgoScripts`, and the runtime calls what it finds there, so nothing is compiled from a string and a `Content-Security-Policy` needs no `'unsafe-eval'`. A build that ships none (a dev build, a test) has the runtime make its own iframe and compile the sources, which such a policy forbids, as does a package `tsx.View` runs: only the first runtime takes the page's iframe, and a sandbox's realm and package are its own.

- Primitives are copied into Go and objects are handles; Go functions are JS functions calling back through one `syscall/js` function by ID, Go values objects whose prototype holds their type's methods and fields, both let go of when JS collects them (`FinalizationRegistry`).

  Values export as moejs's adapter exports them (integers as `int64`, arrays as `[]any`), so the runtime reads them alike.
- DevTools captures call stacks where JavaScript enters Go, so the browser's stack limit leaves room for the TSX caller and its source map.
- What JS throws comes back as an `*Exception`, its stack read through the bundle's source map as on moejs; a JS error a Go function panics with is thrown in JS; any other Go panic unwinds JS and goes on in the Go code that called it, even if JS caught it.
- Promise reactions and the browser's own callbacks run once Go gives the page its turn, after the engine's commit, not as the outermost call returns. What they call of Go runs under the app's root, untracked, and a commit follows (`engine_browser.go`).

  On moejs a continuation runs under the owner of the call that registered it. The page engine runs the continuation in a separate turn under the app root. `nsgotest`'s headless runs give the page its turn as they settle on the web.
- The page's `Intl` is the browser's; `intl.go` is moejs's alone.
- The page's engine cannot be interrupted while JavaScript runs. `CallTotal` can drop NSGo's waiting work after control returns to Go. The browser supplies the stack depth, and sandbox hardening applies.
- A sandbox with `Capabilities`, `Grant` or `DisableStorage` runs on the web in an opaque-origin `<iframe sandbox="allow-scripts">` (without `allow-same-origin`) with a nonce-locked `Content-Security-Policy` (`default-src 'none'; connect-src 'none'; ...`) and neutralized browser globals, reaching the host's Go-backed capabilities, reactive tree and timers over a private `MessagePort` transferred at bootstrap (`isolated.go`, `internal/js/isolated_browser.go`, `websrc/isolated.js`).

  No untrusted package code runs in the host page's origin, so it cannot reach the page's `XMLHttpRequest`, `WebSocket`, clipboard, `localStorage`, cookies, trust store or window. JS hosts without a DOM iframe refuse such a sandbox with `ErrUnisolated`. Setting `Sandbox.WebUnisolated` still opts into running the bundle in a same-origin iframe with the page's authority (without restoring disabled NSGo `Storage`).

## Where this departs from NSH

| NSH | NSGo | Why |
| --- | --- | --- |
| QuickJS | moejs | No C and no cgo, on every target |
| The web's app as ES modules from blob URLs, with the browser's `fetch`, streams and URLs | The bundle as a script, with `web.js`'s APIs over Go's, as on moejs | esbuild already links the app into one script, which then starts as it loads; `asset:` URLs, the test network and `WithFetcher` answer the same on every target |
| Oxc, `jsx.rs`, rolldown | esbuild and a port of `jsx.rs` on moejs's parser, over CommonJS | Go libraries, no Node; esbuild links the app into one script |
| `nsh build` writes the bundle | The tool compiles ahead into the package through `-overlay`; `go run` and `go test` compile at start | Plain Go commands keep working; packages ship no compiler |
| Bytecode in packages | Source only | A package stays readable and verifiable as source; moejs compiles a bundle as it loads |
| Assets in packages, extracted to a directory per package | One bundle with its assets inline, nothing extracted | The bundler already inlines assets; a package needs no files on disk |
| Swift and Kotlin trust APIs (`NshTrust`, `openPackage`) | `pkg` and `tsx.View` in the Go app on every target | An NSGo app is Go on iOS and Android too, embedded or not ([embedding](https://github.com/nsgo-dev/nsgo/blob/main/docs/architecture/embedding.md)) |
| A heap limit | Time, quotas and `Limits.Memory`, moejs's measured limit | moejs and the host share Go's heap, so the limit counts what the realm reaches and what built-ins charge |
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
| `nsh.json` | `nsgo.yaml` | Configuration is YAML |
| `nsh check` downloads `tsc` from npm | `go run` builds it | Only Go is assumed |
| The modules `nsh`, `nsh/*`, `nsh:rt` | `nsgo`, `nsgo/*`, `nsgo:rt` | The product's name (decided by the user, 2026-10-28) |
