---
title: 编写 TSX
description: 响应式信号、Tailwind 样式、条件与列表渲染、键盘焦点、上下文、异步资源与静态资源导入。
group: 快速开始
order: 15
---

NSGo TSX 采用细粒度响应式模型。组件函数只执行一次来构建视图树，当信号变化时，只有读取该信号的文本或属性会局部更新。

## 用信号管理状态

用 `signal` 创建状态、`computed` 派生值、`effect` 运行副作用：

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

- 在 JSX、`computed` 或 `effect` 中调用 `count()` 读取信号；JSX 文本中写 `{count}` 或 `{count()}` 均可。
- 通过 `count.set(next)` 或 `count.update((n) => n + 1)` 更新值。
- 用 `linkedSignal(() => ...)` 创建可写派生信号，本地 `set`/`update` 会保持到其函数读取的源信号变化时再重置。
- 用 `batch(() => { ... })` 将多次更新合并为一次响应式刷新。
- 用 `untracked(() => count())` 读取信号而不建立依赖订阅。
- 用 `cleanup(() => { ... })` 在组件或 `effect` 中注册清理回调。

## 使用 Tailwind 与行内样式

在 `class` 中编写 Tailwind 工具类，在 `style` 中传入动态样式对象。结合 `safeAreaInsets()` 可自动避开手机刘海与底部指示条：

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

- 使用 `dark:`、`active:`、`hover:` 前缀响应主题与交互状态。
- 在 JSX 属性中传入函数 `() => ({ ... })` 或直接调用信号，即可保持样式响应式更新。
- 使用 `token("accent")` 读取当前应用主题中的令牌值。
- 在 `App.tsx` 顶部调用 `nsgo/ui` 的 `Scrollbar.setDefaultTheme()`，即可用 NSGo 的悬浮滚动条替换平台自带的滚动条，它只在视图滚动时显示。

### 渐变文字

`backgroundClip: "text"` 只在设置它的 `Text` 的字形内绘制背景色和渐变。文字颜色设为透明时，渐变就成为文字的颜色：

```tsx
<Text style={{ color: "transparent", backgroundImage: "linear-gradient(90deg, #54aeff, #8250df)", backgroundClip: "text" }}>
  Gradient
</Text>
<Text class="bg-clip-text text-transparent bg-linear-to-r from-sky-500 to-purple-600">Gradient</Text>
```

请设置在 `Text` 本身：设置在外层 `View` 上时，背景和渐变都不会绘制。HarmonyOS 不绘制渐变，保留整个背景框。

## 条件渲染与列表循环

使用内置全局元素 `<If>` 和 `<Each>` 做响应式分支与列表渲染，无需手动导入：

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

- `<If when={value} else={fallback}>` 在 `when` 为真时渲染子节点；函数子节点会收到 `() => NonNullable<T>` 访问器。
- `<Each of={items} key={(item) => item.id}>` 向子函数传入 `(item, index)` 两个访问器，使用时需调用 `item()` 和 `index()`。
- 长滚动列表请使用 `nsgo`（或 `nsgo/base`）提供的 `<List>`，而不是在 `<Scroll>` 中套 `<Each>`，以获得行复用性能。

## 在获得焦点的视图上接收按键

带 `focusable` 的视图是 Tab 停靠点，拥有键盘焦点时由 `onKeyDown` 收到按下的键。返回 `true` 表示消费该按键，键位映射、Return 与 Space 都不会再收到它：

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

- `e.key` 是 Web `KeyboardEvent.key` 形式的键名（"k"、" "、"Enter"、"ArrowLeft"、"F5"），单独按下修饰键也算（"Shift"、"Control"、"Alt"、"Meta"）；`e.code` 是物理位置，与 `KeyboardEvent.code` 相同（"KeyW"、"ArrowLeft"），平台不上报时为空串；`e.modifiers` 表示按住的修饰键，`e.repeat` 标记按住时的自动重复。
- 与 Web 一致，按住 Shift 时字母为大写；数字与符号沿用按键未按 Shift 时输入的字符，因此 Shift+1 上报 `"1"`，而 Web 上报 `"!"`。在 Web 上，NSGo 没有名称的键以小写形式上报（`"printscreen"`）。
- `onKeyUp` 收到在按下处听到的那次按键抬起，无论 `onKeyDown` 是否消费了它。
- `modifiers.platform` 在 Apple 平台上是 Command，其他平台上是 Windows 或 Super 键，示例中显示为 `Mod+`。
- 这里不消费 Tab：一旦消费，焦点就会留在录制快捷键的视图上。
- macOS、Windows、Linux、Web 与 tvOS 会上报该事件。iPhone、iPad 与 Android 不上报，这些平台上输入框的 `onKeyPress` 会收到输入的字符。

## 共享状态与异步数据

- **上下文（Context）。** 用 `const Theme = context("light")` 定义带类型的上下文，通过 `<Theme.Provider value="dark">...</Theme.Provider>` 提供值，在任意下级组件中调用 `Theme()` 读取。
- **异步资源（Resource）。** 用 `computed(async (info) => ...)`（在第一个 `await` 前读取的信号变化时自动重新加载）或 `resource(source, fetcher)` 加载异步数据并获得响应式状态（`data()`、`data.loading()`、`data.state()`、`data.error()`、`data.refetch()`、`data.mutate()`）。
- **加载边界（Loading）。** 用 `<Loading fallback={...}>` 包裹子树，在其中未设 `initialValue` 的资源完成首次加载前显示 `fallback`，首次显示后后续刷新保持内容可见。
- **错误边界（ErrorBoundary）。** 用 `<ErrorBoundary fallback={(err, reset) => ...}>` 包裹子树，捕获渲染异常并提供恢复入口。

## 导入图片、字体与 JSON

按相对路径或 `tsconfig.json` 的 `paths` 别名导入静态文件，打包器会自动将它们内嵌：

```tsx
import logo from "./assets/logo.png";
import displayFont from "./assets/Inter.woff2";
import config from "./config.json";
```

- **图片**导出为 `ImageAsset`（`{ url, size }`），尺寸在编译期读取；同目录的高清变体（如 `logo@2x.png`）会自动一并打包。
- **字体**导出为字体族名称，并在应用挂载前自动注册（不支持 WOFF2 字体集合）。
- **JSON** 文件直接导出为解析后的对象。

## 在应用运行时注册字体

应用下载或生成的字体可以通过 `registerFont(source)` 注册，它解析为 `{ family }`，其中 `family` 是字体族名称。`source` 可以是 TrueType、OpenType、WOFF 或 WOFF2 格式的 `Uint8Array` 数据，也可以是文件 URL：`asset:/...` 或网络 URL，读取方式与 `fetch` 相同，因此需要 `network` 能力。使用该字体族名称的文本从此按它排版，已显示的文本也会重新排版。URL 加载失败或数据不是字体时以 `Error` 拒绝；`network` 能力未授予该 URL 时，拒绝的 `code` 为 `"ERR_ACCESS_DENIED"`。

```tsx
import { mount, registerFont, signal, Text } from "nsgo";

function App() {
	const family = signal("");
	registerFont("https://fonts.example.com/Brand.woff2").then((font) => family.set(font.family));
	return <Text style={{ fontFamily: family() }}>Branded</Text>;
}
mount(App);
```
