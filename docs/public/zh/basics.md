---
title: 编写 TSX
description: 响应式信号、Tailwind 样式、条件与列表渲染、上下文、异步资源与静态资源导入。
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

## 共享状态与异步数据

- **上下文（Context）。** 用 `const Theme = context("light")` 定义带类型的上下文，通过 `<Theme.Provider value="dark">...</Theme.Provider>` 提供值，在任意下级组件中调用 `Theme()` 读取。
- **异步资源（Resource）。** 用 `resource(source, fetcher)` 加载异步数据并获得响应式状态（`data()`、`data.loading()`、`data.error()`、`data.refetch()`）。
- **错误边界（ErrorBoundary）。** 用 `<ErrorBoundary fallback={(err, reset) => ...}>` 包裹子树，捕获渲染异常并提供恢复入口。

## 导入图片、字体与 JSON

按相对路径直接导入静态文件，打包器会自动将它们内嵌：

```tsx
import logo from "./assets/logo.png";
import displayFont from "./assets/Inter.woff2";
import config from "./config.json";
```

- **图片**导出为 `ImageAsset`（`{ url, size }`），尺寸在编译期读取；同目录的高清变体（如 `logo@2x.png`）会自动一并打包。
- **字体**导出为字体族名称，并在应用挂载前自动注册（不支持 WOFF2 字体集合）。
- **JSON** 文件直接导出为解析后的对象。
