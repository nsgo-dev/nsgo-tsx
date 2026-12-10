---
title: Getting started
description: Create a TSX app from a template or add the TSX plugin to an existing NSGo app.
group: Get started
order: 10
---

## Prerequisites

You need Go and, for Apple targets, Xcode. No Node or npm installation is required. Install the `nsgo` CLI (after v0.5.0 or nightly) as described in [NSGo's getting started guide](https://nsgo.dev/docs/getting-started/).

## Start from a template

`nsgo init` scaffolds a ready-to-run project that pins both `nsgo` and the TSX plugin as Go tools in `go.mod`:

```sh
nsgo init -template github.com/nsgo-dev/nsgo-tsx#tsx myapp
cd myapp
go tool nsgo dev
```

Available templates:

| Template | What it creates |
| --- | --- |
| `#tsx` | A starter TSX app with hot reload and `*.test.tsx` tests |
| `#mixed` | An app whose TSX imports a Go component, function and class |
| `#notes` | An offline notes app on a navigation stack, stored on device |
| `#server-todolist` | A TSX to-do app with a gin, GORM and Postgres server (`-services=false` runs SQLite in-process) |
| `#plugin` | A standalone signed TSX plugin package declaring `capabilities` and `limits: default` |

[`examples/tasks`](../../../examples/tasks), [`examples/gallery`](../../../examples/gallery) and [`examples/plugins`](../../../examples/plugins) in the repository show complete apps and plugin hosts.

## Add TSX to an existing NSGo app

1. Add the TSX plugin tool to `go.mod`:

```sh
go get -tool github.com/nsgo-dev/nsgo-tsx/cmd/nsgo-tsx
```

2. Enable it in `nsgo.yaml`:

```yaml
plugins:
  github.com/nsgo-dev/nsgo-tsx/cmd/nsgo-tsx:
```

3. Embed your TSX sources and pass the entry to `compiler.App`:

```go
package main

import (
	"embed"

	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo-tsx/pkg/compiler"
)

//go:embed *.tsx nsgo.yaml
var src embed.FS

var Root = compiler.App(src, "App.tsx")

func main() { nsgo.Run(Root) }
```

## Develop, check and test

Run all commands from the app directory where `nsgo.yaml` enables the TSX plugin:

```sh
go tool nsgo dev    # run the app and hot-reload saved TSX files without rebuilding Go
go tool nsgo check  # generate .nsgo/types and type-check TSX
go tool nsgo test   # run Go tests and *.test.tsx suites
go tool nsgo build  # compile TSX ahead of time into a release package
```

With the TSX plugin enabled, `nsgo dev` and `nsgo build` compile TSX ahead of time so release packages ship no compiler. Plain `go run` and `go test` compile the embedded sources as the app starts.

## Editor support

Add a `tsconfig.json` extending `.nsgo/tsconfig.json`:

```json
{
  "extends": "./.nsgo/tsconfig.json"
}
```

`go tool nsgo dev` and `go tool nsgo check` write the TypeScript declarations for NSGo's built-in modules, your theme tokens, asset imports and any Go components, functions or classes your app registers into `.nsgo/types`.
