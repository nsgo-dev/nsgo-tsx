---
title: Introduction
description: Write NSGo apps in TSX and Tailwind classes, compiled ahead with no Node.
order: 1
---

NSGo TSX is a Go module beside [NSGo](https://github.com/nsgo-dev/nsgo) that lets you write NSGo apps in TSX, styled with Tailwind classes and drawn by each platform's native views. The TSX is compiled ahead of time by the `nsgo` tool's TSX plugin, so no Node is needed and release packages ship no compiler.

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

Beyond standalone apps, NSGo TSX lets a Go host verify and run downloadable [signed packages](packages.md) in a [sandbox](sandbox.md) and ship pure-TSX [OTA updates](ota.md).

## Where it runs

NSGo TSX targets the same Go version and platforms as NSGo, except mini programs and mini games, which run Go apps alone:

| Platform | Runtime |
| --- | --- |
| iOS, tvOS, watchOS | moejs (embedded Go JS engine) |
| Android, HarmonyOS | moejs |
| macOS, Windows, Linux, Terminal | moejs |
| Web | The browser's JavaScript engine via WebAssembly |
| Mini programs and mini games | Not supported (refused at build time; returns `tsx.ErrUnsupported`) |

## What lives in NSGo's guides

TSX apps share layout, styling, themes, packaging and publishing with Go apps. Refer to [NSGo's guides](https://nsgo.dev/docs/) for everything shared across both languages, and use these pages for TSX-specific tooling, modules, Go interop, testing, signed packages and OTA updates.

## Next steps

- [Getting started](getting-started.md): scaffold a TSX app from a template or enable the TSX plugin in an existing NSGo app.
- [Components and modules](components.md): explore built-in modules, UI controls and platform features.
- [Go from TSX](go-interop.md): register Go components, functions and classes for TSX to import.
- [Signed packages](packages.md): build, sign and run sandboxed TSX plugins and screens.
