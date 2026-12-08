<h1 align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset=".github/banner/en-dark.webp">
    <img src=".github/banner/en-light.webp" alt="NSGo TSX: Write NSGo apps in TSX, native views, no Node" width="100%">
  </picture>
</h1>

<p align="center">
  <strong>English</strong> |
  <a href="README.zh-CN.md">简体中文</a>
</p>

<p align="center">
  <a href="https://github.com/nsgo-dev/nsgo-tsx/releases/latest"><img alt="Release" src="https://img.shields.io/github/v/release/nsgo-dev/nsgo-tsx"></a>
  <a href="https://pkg.go.dev/github.com/nsgo-dev/nsgo-tsx"><img alt="Go Reference" src="https://pkg.go.dev/badge/github.com/nsgo-dev/nsgo-tsx.svg"></a>
  <a href="LICENSE"><img alt="License" src="https://img.shields.io/badge/license-Apache--2.0-blue"></a>
</p>

<p align="center">
  <a href="https://github.com/oneo-me"><img alt="GitHub" src="https://img.shields.io/badge/GitHub-oneo--me-181717?logo=github&logoColor=white"></a>
  <a href="https://oneo.me"><img alt="Blog" src="https://img.shields.io/badge/Blog-oneo.me-0969da"></a>
  <a href="https://x.com/oneo666"><img alt="X" src="https://img.shields.io/badge/X-%40oneo666-000000?logo=x&logoColor=white"></a>
  <a href="https://t.me/nsgo_dev"><img alt="Telegram" src="https://img.shields.io/badge/Telegram-%40nsgo__dev-26a5e4?logo=telegram&logoColor=white"></a>
  <a href="https://github.com/sponsors/oneo-me"><img alt="GitHub Sponsors" src="https://img.shields.io/badge/GitHub%20Sponsors-ea4aaa?logo=githubsponsors&logoColor=white"></a>
</p>

<p align="center">
  Write <a href="https://github.com/nsgo-dev/nsgo">NSGo</a> apps in TSX, styled with Tailwind classes and drawn by each platform's native views, compiled ahead with no Node.<br>
  Apps can also verify and run signed TSX packages they download, sandboxed and held to the capabilities they declare.
</p>

## Install

NSGo TSX is a Go module beside NSGo, for the same Go version and targets: iOS, tvOS, watchOS, Android, HarmonyOS, macOS, Windows, Linux, the terminal and the web; NSGo's mini programs take Go apps alone. With [`nsgo` installed](https://github.com/nsgo-dev/nsgo/blob/main/docs/public/en/getting-started.md#install-nsgo), a release after v0.5.0 or a nightly, start an app from a template, which pins `nsgo` and this module's plugin as tools in its `go.mod`:

```sh
nsgo init -template github.com/nsgo-dev/nsgo-tsx#tsx myapp
```

`#mixed` writes an app whose TSX imports a Go component, function and class of its own, `#notes` writes an offline notes app whose list and editor share a navigation stack and whose notes stay on the device, `#server-todolist` writes a TSX to-do list backed by a gin, GORM and Postgres server (`nsgo dev` starts both, or runs the API in-process on SQLite with `-services=false`), and `#plugin` writes a dynamic TSX plugin package declaring `capabilities` and `limits: default` ready for `go tool nsgo check`, `go tool nsgo test`, and `go tool nsgo tsx publish` / `verify`. In an existing NSGo app, add the plugin and enable it in `nsgo.yaml`:

```sh
go get -tool github.com/nsgo-dev/nsgo-tsx/cmd/nsgo-tsx
```

```yaml
plugins:
  github.com/nsgo-dev/nsgo-tsx/cmd/nsgo-tsx:
```

## Usage

An app is a Go package that embeds its TSX and runs its entry:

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
      <Text class="text-lg font-bold">Pressed {count()} times</Text>
    </View>
  );
}

mount(App);
```

`go tool nsgo dev` runs it and reloads a saved TSX file in place; `go tool nsgo check` type-checks it and `go tool nsgo test` runs its `*.test.tsx` files. [`examples/`](examples) holds a tasks app, NSGo's gallery in TSX, and an app that installs signed packages.

## Documentation

- [TSX apps](docs/en/tsx.md): components, Go from TSX, signed packages, tests, in [other languages](docs) too.
- [NSGo's guides](https://github.com/nsgo-dev/nsgo/tree/main/docs/public/en) for everything TSX shares with Go apps: layout, styles, building and publishing.
- [ARCHITECTURE.md](ARCHITECTURE.md) for how TSX works.

## Development

You need Go and, for Apple's targets, Xcode. From the repository root:

```sh
go tool nsgo check
go tool nsgo test
go tool nsgo test -target web .   # also ./internal/js and ./pkg, one directory a run
```

An example's TSX is checked and tested from its own directory (`cd examples/tasks && go tool nsgo test`). Read [ARCHITECTURE.md](ARCHITECTURE.md) before changing code and [AGENTS.md](AGENTS.md) for how we work. Report bugs and propose changes in [issues](https://github.com/nsgo-dev/nsgo-tsx/issues).

## License

Licensed under the [Apache License, Version 2.0](LICENSE). NSGo TSX is a port of NSH's TSX runtime, and [NOTICE](NOTICE) records the attribution that port owes.

Unless you explicitly state otherwise, any contribution intentionally submitted for inclusion in NSGo TSX by you, as defined in the Apache-2.0 license, shall be licensed under Apache-2.0, without any additional terms or conditions.
