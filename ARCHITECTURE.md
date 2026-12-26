# NSGo TSX architecture

NSGo TSX runs apps written in TSX on [NSGo](https://github.com/nsgo-dev/nsgo): they import `nsgo`, `nsgo/base`, `nsgo/ui`, `nsgo/mobile`, `nsgo/desktop` and `nsgo/test`, have NSH's props, events, style keys, Tailwind classes and behavior, and become NSGo's elements, which NSGo's engine lays out and its backends show. Each part began as a Go port of its counterpart in [Native Shell (NSH)](https://github.com/longbridge/nsh); TSX grows its own way, so nothing checks it against NSH's apps ([engines and NSH](docs/architecture/engines.md)).

An app embeds its sources and names its entry; the `nsgo` tool compiles it ahead for builds through this module's plugin, and `go run` and `go test` compile it as it starts:

```go
//go:embed *.tsx *.ts
var src embed.FS

func main() { nsgo.Run(compiler.App(src, "App.tsx")) }
```

## Code map

| Package | NSH counterpart | Responsibility |
| --- | --- | --- |
| `pkg/tsx` | `nsh-js` | The runtime: the reactive graph's bindings, NSGo's modules (`nsgo`, `nsgo/base`, …), Go components, classes and functions, the sandbox and `View`, `Load` and `Plugin` for packages ([runtime](docs/architecture/runtime.md), [sandbox](docs/architecture/sandbox.md)) |
| `pkg/textview`, `pkg/editor`, `pkg/diff`, `pkg/richeditor`, `pkg/terminal`, `pkg/ui`, `pkg/ui/chat`, `pkg/ui/richeditor` | `nsh-js`'s components | Register NSGo's `base` components with sessions of their own, and `ui`'s as `nsgo/ui` and `nsgo/ui/chat`; an app imports each for its effect |
| `internal/js` | `nsh-platform-web`'s `browser` | The shared JavaScript API, with adapters for moejs and the page's engine over `syscall/js` ([engines](docs/architecture/engines.md#the-engines)) |
| `pkg/websrc` | | The scripts a TSX app's realm runs on the web, which a release's page ships as files of its own |
| `pkg/bundler` | `nsh-bundler` | TSX to one script with esbuild and a port of NSH's JSX compiler; hot and split bundles ([compiling](docs/architecture/compiling.md)) |
| `pkg/compiler` | | `compiler.App`: runs an app's bundle compiled ahead, loading a split one's chunks on the web, or compiles it as it starts |
| `pkg/tsxtest` | `nsh-testing`'s `nsh/test` | Runs `*.test.tsx` files as Go tests on `nsgotest` |
| `pkg/nsgopkg` | `nsh-package` | Signed packages and OTA manifests: keys, certificates, revocation lists and the `Trust` that verifies them for `tsx.View` and `ota` ([signed packages](docs/architecture/packages.md)) |
| `pkg/ota` | `updater.md` | Cross-platform signed TSX OTA updates: manifest/package download and verification, atomic staging, next-start trial, health confirmation, crash/error rollback, `ota.App` host integration, and `ota.Extensions`, which does the same for each extension of an app ([signed packages](docs/architecture/packages.md#ota-updates)) |
| `pkg/types` | `declarations.rs` | The TypeScript declarations of NSGo's modules, which `.nsgo/types` holds for editors and the checker |
| `cmd/nsgo-tsx` | `nsh-cli`'s TSX steps | The `nsgo` tool's TSX plugin and the extension `nsgo tsx`, which signs packages ([tool plugin](docs/architecture/compiling.md#the-tool-plugin)) |
| `template/tsx`, `template/mixed`, `template/notes`, `template/server-todolist`, `template/plugin` | `ts`, `mixed`, —, —, — | The apps and dynamic plugin packages `nsgo init -template github.com/nsgo-dev/nsgo-tsx#<name>` writes ([templates](docs/architecture/compiling.md#templates)) |
| `examples/tasks` | — | An app written in TSX and styled with Tailwind classes: modules, signals, lists, timers, a Go class and an async Go function, with Go and TSX tests |
| `examples/gallery` | — | NSGo's gallery of components in TSX, its apps among them, on `nsgo/ui`, `nsgo/ui/chat` and `nsgo/base`, with tests in its wide and phone layouts |
| `examples/plugins` | — | A Go app installing signed TSX packages once the user grants their capabilities, running one in `tsx.View`, calling another's functions and offering an extension its API |
| `internal/woff`, `internal/devclient`, `internal/prefixtest`, `internal/templatetest` | — | Web fonts for the page, the running app's end of `nsgo dev`, a component package for type-prefix tests, and the templates' test |

## Boundaries

- This module builds on NSGo's public API alone and pins an NSGo version in `go.mod`; NSGo knows nothing of TSX.
- When NSGo changes `core`'s element API, `base`, `ui` or the plugin contract, this module moves its pin and catches up, as games do (nsgo-dev/nsgo#3158).
- What TSX needs of NSGo that its public API lacks is added to NSGo, never reached around: no copies of NSGo's internals, no `go:linkname`.
- `core.Element` is the part of NSGo's `core` only TSX uses: elements built one change at a time, and region elements that mount Go nodes, so Go components take TSX children and TSX shows Go components.
- Go code, an app's and its components', is trusted native code; only TSX is signed, sandboxed and held to capabilities.
- Registration configures the process before apps start: `tsx.Register` and its kin panic once an app has started, and into NSGo's own modules (`nsgo`, `nsgo/...`) from outside this module and NSGo's.
- The plugin compiles an app's bundles ahead into its package, so packages ship no compiler and the `nsgo` tool links none of TSX.
- Mini programs and mini games run Go apps alone: the plugin refuses their builds of an app linking `tsx`, and `tsx` built for them returns `tsx.ErrUnsupported`.

## Core flows

**Build.** The plugin finds an app's `compiler.App` calls, compiles each entry with `bundler` and adds the bundle to the package under the `nsgo_bundled` tag, which leaves the compiler out ([compiling](docs/architecture/compiling.md)).

**Run.** `compiler.App` runs the bundle in a realm, moejs on native targets and the page's engine on the web; compiled JSX calls `nsgo:rt`, which makes `core` elements and binds signals to their props ([runtime](docs/architecture/runtime.md)).

**Deliver.** An app verifies a downloaded package against a root key with `nsgopkg.Trust` and shows it in `tsx.View`, sandboxed and held to the capabilities it declares and the host grants ([signed packages](docs/architecture/packages.md), [sandbox](docs/architecture/sandbox.md)).

## Verification

The runtime's tests run headless on `nsgotest`, on moejs and, with `-target web`, in Chromium; `tsxtest` runs the examples' `*.test.tsx` beside their Go tests. CI vets every target TSX runs on and tests the host and the web. Apple's, Android's and the desktops' native input, which NSGo's own CI drives, is not covered here.

## Subjects

| Document | When to read |
| --- | --- |
| [Engines and NSH](docs/architecture/engines.md) | The JavaScript engines, the ports of NSH, or a departure from it |
| [The runtime](docs/architecture/runtime.md) | Elements, Go components, classes or the modules TSX imports |
| [Compiling and the tool plugin](docs/architecture/compiling.md) | The bundler, hot reload, types, the plugin or the templates |
| [Sandbox](docs/architecture/sandbox.md) | Limits, capabilities and isolation of untrusted code |
| [Signed packages](docs/architecture/packages.md) | The package format, keys, trust or the signing commands |
