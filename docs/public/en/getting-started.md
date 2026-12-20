---
title: Getting started
description: Create your first TSX app from a template, make a change, run tests or add TSX to an existing NSGo app.
group: Get started
order: 10
---

Create and run a TSX app in three commands. You need Go and, for Apple targets, Xcode — no Node or npm is required. Install the `nsgo` CLI (v0.6.0 or later) from [NSGo's getting started guide](https://nsgo.dev/docs/getting-started/).

## Create your first app

`nsgo init` scaffolds a project that pins both `nsgo` and the TSX plugin as Go tools in `go.mod`:

```sh
nsgo init -template github.com/nsgo-dev/nsgo-tsx#tsx myapp
cd myapp
go tool nsgo dev
```

Your app opens with a counter button. Leave `go tool nsgo dev` running as you edit `App.tsx` — saving reloads the TSX in place without rebuilding Go.

### Choose a template

| Template | Best for |
| --- | --- |
| `#tsx` | A minimal starter app with hot reload and a `*.test.tsx` test |
| `#mixed` | Mixing TSX with Go components, functions and classes |
| `#notes` | An offline notes app with a navigation stack and `Storage` |
| `#server-todolist` | A TSX to-do app with a gin, GORM and Postgres backend (`-services=false` uses SQLite) |
| `#plugin` | A standalone signed TSX plugin package with `capabilities` and `limits: default` |

For larger examples, browse [`examples/tasks`](../../../examples/tasks), [`examples/gallery`](../../../examples/gallery) and [`examples/plugins`](../../../examples/plugins).

## Edit and test your app

Open `App.tsx` and add a reset action next to the press button:

```tsx
<View
  role="button"
  accessibilityLabel="Reset"
  onPress={() => count.set(0)}
  class="self-start rounded-lg bg-zinc-200 px-4 py-2 active:opacity-80"
>
  <Text>Reset</Text>
</View>
```

Save the file and watch the running window update immediately. Then type-check and run the app's test suite from the `myapp` directory:

```sh
go tool nsgo check
go tool nsgo test
```

- `go tool nsgo check` generates `.nsgo/types` and type-checks your TSX.
- `go tool nsgo test` runs both Go tests and `*.test.tsx` files headlessly.
- `go tool nsgo build` compiles TSX ahead of time into a release build with no compiler bundled.

Plain `go run` and `go test` also work; they compile the embedded TSX when the app starts.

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

3. Embed your TSX files and pass the entry to `compiler.App`:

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

## Set up editor autocomplete

Create a `tsconfig.json` next to `nsgo.yaml`:

```json
{
  "extends": "./.nsgo/tsconfig.json"
}
```

Running `go tool nsgo dev` or `go tool nsgo check` writes TypeScript declarations for built-in modules, theme tokens, static assets and your registered Go APIs into `.nsgo/types`.

The bundler also resolves `compilerOptions.paths` aliases from `tsconfig.json` (include `tsconfig.json` in `//go:embed` if you compile at start via plain `go run`). Because TypeScript replaces `paths` from `extends`, keep the `.nsgo/types` entries when adding your own aliases:

```json
{
  "extends": "./.nsgo/tsconfig.json",
  "compilerOptions": {
    "paths": {
      "@app/*": ["./src/*"],
      "nsgo": ["./.nsgo/types/nsgo/index.d.ts"],
      "nsgo/*": ["./.nsgo/types/nsgo/*.d.ts"],
      "*": ["./.nsgo/types/*.d.ts"]
    }
  }
}
```
