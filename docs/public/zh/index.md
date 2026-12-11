---
title: 简介
description: 用 TSX 和 Tailwind 类名编写跨平台原生 NSGo 应用，提前编译，不需要 Node。
order: 1
---

NSGo TSX 是 [NSGo](https://github.com/nsgo-dev/nsgo) 旁边的一个 Go 模块，让你用 TSX 编写跨平台原生应用，并用 Tailwind 类名设置样式。`nsgo` 的 TSX 插件会提前编译 TSX，不需要 Node，发布包也不携带编译器。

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

除了独立应用，Go 宿主还能在[沙盒](sandbox.md)中校验并运行可下载的[签名包](packages.md)，以及发布纯 TSX 的 [OTA 增量更新](ota.md)。

## 支持的平台

NSGo TSX 支持与 NSGo 相同的 Go 版本和目标平台，只有小程序与小游戏仅支持 Go 应用：

| 平台 | 运行时 |
| --- | --- |
| iOS、tvOS、watchOS | 原生内置 JS 运行时（moejs） |
| Android、HarmonyOS | 原生内置 JS 运行时（moejs） |
| macOS、Windows、Linux、终端 | 原生内置 JS 运行时（moejs） |
| Web | 通过 WebAssembly 使用浏览器 JavaScript 引擎 |
| 小程序与小游戏 | 不支持 |

## 阅读路径

按顺序阅读以下指南，每一步都只依赖前面的内容：

1. [快速开始](getting-started.md) — 准备环境、创建第一个应用、修改交互并运行测试。
2. [编写 TSX](basics.md) — 掌握信号状态、Tailwind 样式、`<If>` / `<Each>`、列表、上下文、异步资源与静态资源导入。
3. [TSX 插件](plugin.md) — 配置主题、Tailwind 扩展、状态栏、热重载与 `nsgo tsx` 命令。
4. [组件与模块](components.md) — 使用内置模块、`nsgo/ui` 控件、导航栈与平台特性。
5. [在 TSX 中使用 Go](go-interop.md) — 向 TSX 暴露 Go 组件、同步/异步函数与类。
6. [本地化](localization.md) — 用 `locales/` 文件保存应用文案，并通过 `t` 显示。
7. [测试](testing.md) — 编写无头 `*.test.tsx` 测试、控制手动时钟与模拟选择器。
8. [签名包](packages.md) — 构建、签名、校验并运行插件视图与函数型插件。
9. [沙盒与限额](sandbox.md) — 限制权限、配额、超时预算、焦点与 Web iframe 隔离。
10. [OTA 增量更新](ota.md) — 通过试用启动与自动回滚发布纯 TSX 更新。

## 哪些内容在 NSGo 主指南中

TSX 应用与 Go 应用共用布局规则、Tailwind 类名、主题、打包与上架流程。共用内容请参考 [NSGo 的指南](https://nsgo.dev/zh/docs/)，本系列文档专注介绍 TSX 专属能力。
