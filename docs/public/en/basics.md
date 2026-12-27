---
title: Writing TSX
description: Reactive signals, Tailwind styling, control flow, lists, keyboard focus, context, async resources and asset imports.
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
- Use `linkedSignal(() => ...)` for writable derived state whose local `set`/`update` holds until any signal read by its function changes.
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
- Call `Scrollbar.setDefaultTheme()` from `nsgo/ui` at the top of `App.tsx` to draw NSGo's overlay scroll bars, which show while a view scrolls, in place of the platform's.

### Gradient text

`backgroundClip: "text"` draws the background color and gradients only inside the glyphs of the `Text` it is set on. With a transparent text color, the gradient becomes the text's color:

```tsx
<Text style={{ color: "transparent", backgroundImage: "linear-gradient(90deg, #54aeff, #8250df)", backgroundClip: "text" }}>
  Gradient
</Text>
<Text class="bg-clip-text text-transparent bg-linear-to-r from-sky-500 to-purple-600">Gradient</Text>
```

Set it on the `Text` itself: on a `View` around it, neither the background nor the gradient draws. HarmonyOS draws no gradients and keeps the box.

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

## Take keys on the focused view

A view with `focusable` is a Tab stop, and `onKeyDown` hears the keys that go down while it has the keyboard focus. Returning `true` consumes the key, so the keymap, Return and Space do not take it:

```tsx
import { signal, Text, View } from "nsgo";

function ShortcutRecorder() {
  const keys = signal("none");
  return (
    <View
      focusable
      class="p-4"
      onKeyDown={(e) => {
        if (e.key === "Tab") return false;
        keys.set((e.modifiers.platform ? "Mod+" : "") + e.key);
        return true;
      }}
      onKeyUp={(e) => keys.set("released " + e.key)}
    >
      <Text>Last key: {keys()}</Text>
    </View>
  );
}
```

- `e.key` is the key in the web's `KeyboardEvent.key` spelling ("k", " ", "Enter", "ArrowLeft", "F5"), a modifier pressed alone included ("Shift", "Control", "Alt", "Meta"); `e.code` is the physical position as `KeyboardEvent.code` gives it ("KeyW", "ArrowLeft"), empty where the platform does not report it; `e.modifiers` holds the keys held, and `e.repeat` marks a held key's auto-repeat.
- A letter is uppercased while Shift is held, as the web does; a digit or a sign keeps the character the key types unshifted, so Shift+1 reports `"1"` where the web reports `"!"`. On the web, a key NSGo has no name for comes in lowercase (`"printscreen"`).
- `onKeyUp` hears a key coming up at the view that heard it go down, whether or not `onKeyDown` consumed it.
- `modifiers.platform` is Command on Apple platforms and the Windows or Super key elsewhere, which the example shows as `Mod+`.
- Tab stays unhandled here: consumed, it would keep the focus in the view that records the shortcut.
- macOS, Windows, Linux, the web and tvOS report it. iPhone, iPad and Android do not, and there a field's `onKeyPress` hears the characters typed.

## Share state and load async data

- **Context.** Create a typed context with `const Theme = context("light")`, provide it with `<Theme.Provider value="dark">...</Theme.Provider>` and read it anywhere below by calling `Theme()`.
- **Async resources.** Use `computed(async (info) => ...)` (re-running whenever signals read before the first `await` change) or `resource(source, fetcher)` to load async data into reactive state (`data()`, `data.loading()`, `data.state()`, `data.error()`, `data.refetch()`, `data.mutate()`).
- **Loading boundaries.** Wrap a subtree in `<Loading fallback={...}>` to show `fallback` while resources created under it without `initialValue` finish their first load, then keep children shown across subsequent refreshes.
- **Error boundaries.** Wrap a subtree in `<ErrorBoundary fallback={(err, reset) => ...}>` to catch render errors and offer recovery.

## Import images, fonts and JSON

Import static files by relative path or a `tsconfig.json` `paths` alias — the bundler embeds them automatically:

```tsx
import logo from "./assets/logo.png";
import displayFont from "./assets/Inter.woff2";
import config from "./config.json";
```

- **Images** resolve to an `ImageAsset` (`{ url, size }`) with point dimensions read at build time. Density variants beside the file (such as `logo@2x.png`) are bundled automatically.
- **Fonts** resolve to their font family name and register before the app mounts (WOFF2 collections are not supported).
- **JSON** files import as parsed objects.

## Register a font while the app runs

A font the app downloads or makes is registered with `registerFont(source)`, which resolves with `{ family }`, an object whose `family` is the family name. `source` is TrueType, OpenType, WOFF or WOFF2 data as a `Uint8Array`, or the URL of a file: `asset:/...` or a network URL, read as `fetch` reads it, so the `network` capability applies. Text that names the family is laid out with it from then on, and text already shown is laid out again. It rejects with an `Error` when the URL does not load or the data is not a font, and with `code` `"ERR_ACCESS_DENIED"` when the `network` capability does not grant the URL.

```tsx
import { mount, registerFont, signal, Text } from "nsgo";

function App() {
	const family = signal("");
	registerFont("https://fonts.example.com/Brand.woff2").then((font) => family.set(font.family));
	return <Text style={{ fontFamily: family() }}>Branded</Text>;
}
mount(App);
```
