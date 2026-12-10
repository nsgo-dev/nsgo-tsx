---
title: Writing TSX
description: Reactive signals, Tailwind styling, control flow, lists, context, async resources and asset imports.
group: Get started
order: 15
---

NSGo TSX uses fine-grained reactivity. A component function runs once to build its view tree, and only the text or props that read a signal update when that signal changes.

## Manage state with signals

Create reactive state with `signal`, derive values with `computed` and run side effects with `effect`:

```tsx
import { computed, effect, mount, signal, Text, View } from "nsgo";

function Counter() {
  const count = signal(0);
  const doubled = computed(() => count() * 2);

  effect(() => {
    console.log("count is now", count());
  });

  return (
    <View class="gap-2 p-6" onPress={() => count.update((n) => n + 1)}>
      <Text>Count: {count()}</Text>
      <Text>Doubled: {doubled()}</Text>
    </View>
  );
}

mount(Counter);
```

- Call `count()` to read a signal inside JSX, `computed` or `effect`; pass `{count}` or `{count()}` in JSX text.
- Update with `count.set(next)` or `count.update((n) => n + 1)`.
- Group multiple updates into one reactive flush with `batch(() => { ... })`.
- Read a signal without subscribing to it using `untracked(() => count())`.
- Register teardown logic inside a component or effect with `cleanup(() => { ... })`.

## Style with Tailwind and inline styles

Use Tailwind utility classes in `class` and dynamic style objects in `style`. Combine `safeAreaInsets()` with `style` to stay clear of phone notches and home indicators:

```tsx
import { safeAreaInsets, Text, View } from "nsgo";

function Screen() {
  const insets = safeAreaInsets();
  const padding = () => ({
    paddingTop: 24 + insets().top,
    paddingBottom: 24 + insets().bottom,
  });

  return (
    <View class="flex-1 bg-white px-6 dark:bg-zinc-950" style={padding()}>
      <Text class="text-2xl font-bold text-zinc-900 dark:text-zinc-100">
        Hello
      </Text>
    </View>
  );
}
```

- Prefix classes with `dark:`, `active:` or `hover:` for theme and interaction states.
- Pass a function `() => ({ ... })` or call signals directly inside JSX props so style updates stay reactive.
- Use `token("accent")` to read values from your app theme.

## Render conditionally and loop over arrays

Use the built-in `<If>` and `<Each>` elements for reactive branching and lists. They do not need an import:

```tsx
import { signal, Text, View } from "nsgo";

interface Todo {
  id: number;
  title: string;
}

function TodoList() {
  const todos = signal<Todo[]>([
    { id: 1, title: "Write docs" },
    { id: 2, title: "Ship app" },
  ]);

  return (
    <View class="gap-2 p-6">
      <If when={todos().length === 0} else={<Text>{todos().length} items</Text>}>
        <Text class="text-zinc-500">All done.</Text>
      </If>

      <Each of={todos()} key={(item) => item.id}>
        {(item) => <Text>{item().title}</Text>}
      </Each>
    </View>
  );
}
```

- `<If when={value} else={fallback}>` renders its children while `when` is truthy; a function child receives an accessor `() => NonNullable<T>`.
- `<Each of={items} key={(item) => item.id}>` passes `(item, index)` accessors to its child function — read them as `item()` and `index()`.
- For long scrolling lists, use `<List>` from `nsgo` (or `nsgo/base`) instead of `<Each>` inside `<Scroll>` so rows are recycled.

## Share state and load async data

- **Context.** Create a typed context with `const Theme = context("light")`, provide it with `<Theme.Provider value="dark">...</Theme.Provider>` and read it anywhere below by calling `Theme()`.
- **Async resources.** Use `resource(source, fetcher)` to load async data into reactive state (`data()`, `data.loading()`, `data.error()`, `data.refetch()`).
- **Error boundaries.** Wrap a subtree in `<ErrorBoundary fallback={(err, reset) => ...}>` to catch render errors and offer recovery.

## Import images, fonts and JSON

Import static files relative to your TSX module — the bundler embeds them automatically:

```tsx
import logo from "./assets/logo.png";
import displayFont from "./assets/Inter.woff2";
import config from "./config.json";
```

- **Images** resolve to an `ImageAsset` (`{ url, size }`) with point dimensions read at build time. Density variants beside the file (such as `logo@2x.png`) are bundled automatically.
- **Fonts** resolve to their font family name and register before the app mounts (WOFF2 collections are not supported).
- **JSON** files import as parsed objects.
