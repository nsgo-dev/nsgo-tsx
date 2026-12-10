---
title: Go from TSX
description: Register Go components, sync or async functions and classes for TSX to import with generated types.
group: Building apps
order: 25
---

A TSX app can import Go components, functions and classes registered before `nsgo.Run` starts. Registration panics once an app has started, and the `nsgo` / `nsgo/...` module names are reserved for NSGo.

## Register Go components

Expose Go `core.Node` structs under a module name with `tsx.Register`, then import them in TSX:

```go
func init() {
	tsx.Register("app/native", map[string]core.Node{
		"Badge": Badge{},
	})
}
```

```tsx
import { Badge } from "app/native";

<Badge text="New" count={3} />;
```

Exported struct fields map to JSX props automatically:

| Go field | TSX prop |
| --- | --- |
| Exported field (`Title`) | Lower camel case (`title`) |
| `X` paired with `XFunc func() T` | Reactive prop `x` that updates without remounting |
| `core.Node` | Slot prop |
| `Children []core.Node` | JSX children |
| `Class`, `Style` (`XClass`, `XStyle`) | Tailwind class string and style object |
| `Ref` (`*core.Ref` or component ref) | `ref` prop with async methods |
| `Label`, `Hint` | `accessibilityLabel`, `accessibilityHint` |
| `NoX bool` | Negated boolean prop `x` (`true` unless set) |
| `func(...)` (no return value) | Event handler receiving a single payload object |
| `func(...) core.Node` | Render prop |

### Customize prop mapping

Pass options to `tsx.Register` when Go types need explicit defaults, event field names or type prefixes:

| Option | Purpose |
| --- | --- |
| `tsx.Default("Max", float64(100))` | Fallback value when a prop or reactive getter returns `undefined` |
| `tsx.Event("OnOpenChange", "open", "reason")` | Names fields of a multi-argument event payload object (required for 2+ args) |
| `tsx.TypePrefix("Chip")` | Prefixes generated TypeScript types from that package (`chips.Size` -> `ChipSize`) |
| `tsx.Rename`, `tsx.Omit`, `tsx.Preset`, `tsx.Flag` | Rename, hide, preset or flag-encode specific fields |
| `tsx.Enum`, `tsx.Union`, `tsx.Fields`, `tsx.Shape` | Customize enum, union and nested data object encodings |

## Register Go functions and statics

Use `tsx.RegisterFunctions` to expose Go functions to TSX, and `tsx.RegisterStatics` to attach static functions onto a registered component:

```go
tsx.RegisterFunctions("app/native", map[string]any{
	"greet": func(name string) string { return "Hello, " + name },
	"fetchItem": func(ctx context.Context, id string) (Item, error) {
		return loadItem(ctx, id)
	},
})
```

```tsx
import { fetchItem, greet } from "app/native";

const message = greet("World");
const item = await fetchItem("42");
```

- A leading `context.Context` makes the function asynchronous: it runs on its own goroutine, returns a `Promise` and cancels when the app exits.
- Functions without a leading `context.Context` run synchronously during the JS call.
- A leading `*core.Scope` receives the bundle's scope automatically.
- A non-nil trailing `error` (or a panic) throws synchronously or rejects the returned promise with an `Error`.

## Register Go classes

Use `tsx.RegisterClass[T]` to expose a Go struct pointer `*T` as a class constructed with `new`:

```go
tsx.RegisterClass[Counter]("app/native", "Counter", tsx.Class[Counter]{
	New:     NewCounter,
	Getters: []string{"Value"},
	Statics: map[string]any{"zero": ZeroCounter},
})
```

```tsx
import { Counter } from "app/native";

const counter = new Counter();
console.log(counter.value);
counter.dispose();
```

- Exported methods on `*T` become lower camel case instance methods.
- Methods listed in `Getters` become properties, paired with `SetX` as the setter when present.
- Call `dispose()` (or use `using` via `[Symbol.dispose]`) to release the instance and call `Close()` if `T` implements it; calling methods on a disposed instance throws.

## Generated types and binary size

- **Autocomplete types.** `go tool nsgo dev` and `go tool nsgo check` inspect registered modules and emit TypeScript declarations into `.nsgo/types`, including `Promise<T>` for async functions and classes.
- **Binary size.** Reflection-based field and method lookup prevents the Go linker from stripping unused exported methods across the binary, adding about 20 MB to a stripped desktop build (more as the app links additional packages).
