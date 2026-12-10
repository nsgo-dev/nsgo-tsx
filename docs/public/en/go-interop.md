---
title: Go from TSX
description: Register Go components, functions and classes for TSX to import with generated TypeScript types.
group: Building apps
order: 25
---

A TSX app can import Go components, functions and classes registered in its Go host before `nsgo.Run` starts. Registration panics once an app has started, and registering into `nsgo` or `nsgo/...` is reserved for NSGo and this module.

## Register Go components

Use `tsx.Register` to expose Go `core.Node` structs under a module name:

```go
func init() {
	tsx.Register("app/native", map[string]core.Node{
		"Badge": Badge{},
	})
}
```

TSX imports them like any other component:

```tsx
import { Badge } from "app/native";

<Badge text="New" count={3} />;
```

Exported struct fields map to JSX props by convention:

| Go field | TSX prop |
| --- | --- |
| Exported field (`Title`) | Lower camel case (`title`) |
| `X` beside `XFunc func() T` | Single reactive prop `x` that updates without remounting |
| `core.Node` | Slot prop |
| `Children []core.Node` | JSX children |
| `Class`, `Style` (`XClass`, `XStyle`) | Tailwind class string and style object |
| `Ref` (`*core.Ref` or component ref) | `ref` prop exposing ref methods as promises |
| `Label`, `Hint` | `accessibilityLabel`, `accessibilityHint` |
| `NoX bool` | Negated boolean prop `x` (`true` unless set) |
| `func(...)` (no results) | Event handler receiving a single payload object |
| `func(...) core.Node` | Render prop |

### Component registration options

Pass options to `tsx.Register` when a Go type needs custom naming, defaults or event shapes:

- `tsx.Default("Max", float64(100))` sets the default used when an optional prop is `undefined` or when a reactive getter returns `undefined`, without replacing the component.
- `tsx.TypePrefix("Chip")` prefixes generated TypeScript types from the registered components' package (for example, `chips.Size` becomes `ChipSize`).
- `tsx.Event("OnOpenChange", "open", "reason")` names the fields of a multi-argument event payload object (required when a Go callback takes multiple parameters).
- `tsx.Rename`, `tsx.Omit`, `tsx.Preset`, `tsx.Flag`, `tsx.Enum`, `tsx.Union`, `tsx.Fields` and `tsx.Shape` customize prop names, omitted or preset fields, enum/union encodings and data shapes.

Data fields with documented Go defaults can also be omitted in TSX: a `Flow` node's `width` and `height` measure its JSX content when absent, an edge's omitted `width` uses the default stroke, and a quota row's omitted `pace` leaves its pace mark hidden.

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
import { greet, fetchItem } from "app/native";

const message = greet("World");
const item = await fetchItem("42");
```

- Functions whose first parameter is `context.Context` run asynchronously on their own goroutine and return a `Promise` in TSX; the context cancels when the app exits.
- Functions without a leading `context.Context` run synchronously during the JS call.
- A leading `*core.Scope` receives the bundle's scope automatically.
- A non-nil trailing `error` (or a panic) throws synchronously or rejects the returned promise with an `Error`.

## Register Go classes

Use `tsx.RegisterClass[T]` to expose a Go struct pointer `*T` as a class TSX constructs with `new`:

```go
tsx.RegisterClass[Counter]("app/native", "Counter", tsx.Class[Counter]{
	New:     NewCounter,
	Getters: []string{"Value"},
	Statics: map[string]any{"zero": ZeroCounter},
})
```

- Exported methods on `*T` become lower camel case instance methods in TSX.
- Methods named in `Getters` become properties, paired with `SetX` as the setter when present.
- Call `dispose()` (or use `using` via `[Symbol.dispose]`) to release the instance and invoke `Close()` if `T` implements it; calling methods on a disposed instance throws.

## Types and binary size

- **Generated types.** `go tool nsgo dev` and `go tool nsgo check` inspect your registered modules and emit TypeScript declarations into `.nsgo/types`, including `Promise<T>` for async functions and classes.
- **Binary size.** Registering Go components and classes looks up exported fields and methods by reflection at runtime. That prevents the Go linker from eliminating unused exported methods across the binary, so linking `tsx` adds about 20 MB to a stripped desktop binary, growing with the packages the app links.
