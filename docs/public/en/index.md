---
title: Introduction
description: Write cross-platform native NSGo apps in TSX with Tailwind classes, compiled ahead with no Node.
order: 1
---

NSGo TSX is a Go module beside [NSGo](https://github.com/nsgo-dev/nsgo) that lets you build native apps in TSX and style them with Tailwind classes. The `nsgo` TSX plugin compiles your TSX ahead of time, so you do not need Node and release builds ship no compiler.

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
      <Text class="text-lg font-bold">
        Pressed {count()} {count() === 1 ? "time" : "times"}
      </Text>
    </View>
  );
}

mount(App);
```

Beyond standalone apps, a Go host can verify and run downloadable [signed packages](packages.md) inside a [sandbox](sandbox.md) and ship pure-TSX [OTA updates](ota.md).

## Supported platforms

NSGo TSX supports the same Go version and targets as NSGo, except mini programs and mini games (which run Go apps only):

| Platform | Runtime |
| --- | --- |
| iOS, tvOS, watchOS | Native embedded JS runtime (moejs) |
| Android, HarmonyOS | Native embedded JS runtime (moejs) |
| macOS, Windows, Linux, Terminal | Native embedded JS runtime (moejs) |
| Web | Browser JavaScript engine via WebAssembly |
| Mini programs and mini games | Not supported |

## Reading path

Each guide builds on the ones before it:

1. [Getting started](getting-started.md) — install prerequisites, scaffold your first app, edit it and run its test.
2. [Writing TSX](basics.md) — learn signals, Tailwind styling, `<If>` / `<Each>`, lists, context, async resources and asset imports.
3. [The TSX plugin](plugin.md) — configure themes, Tailwind extensions, status bar, hot reload and `nsgo tsx` commands.
4. [Components and modules](components.md) — use built-in modules, `nsgo/ui` controls, navigation stacks and platform features.
5. [Go from TSX](go-interop.md) — expose Go components, sync/async functions and classes to TSX.
6. [Localization](localization.md) — ship an app's text in `locales/` files and show it with `t`.
7. [Testing](testing.md) — write headless `*.test.tsx` tests, control the manual clock and mock pickers.
8. [Signed packages](packages.md) — build, sign, verify and run downloadable plugin views and function plugins.
9. [Sandbox and limits](sandbox.md) — restrict capabilities, quotas, time budgets, focus and web iframes.
10. [OTA updates](ota.md) — ship pure-TSX updates with trial launches and automatic rollback.

## What lives in NSGo's guides

TSX apps share layout rules, Tailwind classes, themes, packaging and store publishing with Go apps. See [NSGo's guides](https://nsgo.dev/docs/) for shared concepts, and use these pages for everything specific to TSX.
