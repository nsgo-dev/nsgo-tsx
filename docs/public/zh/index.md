---
title: 简介
description: 用 TSX 和 Tailwind 类名编写 NSGo 应用，提前编译，不需要 Node。
order: 1
---

NSGo TSX 是 [NSGo](https://github.com/nsgo-dev/nsgo) 旁边的一个 Go 模块，让你用 TSX 编写 NSGo 应用：用 Tailwind 类名设置样式，由各平台的原生视图绘制。TSX 由 `nsgo` 工具的 TSX 插件提前编译，不需要 Node，发布的包里也不带编译器。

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

除了独立应用外，NSGo TSX 还支持在 Go 宿主中校验并在[沙盒](sandbox.md)里运行下载的[签名包](packages.md)，以及发布纯 TSX 的 [OTA 增量更新](ota.md)。

## 支持的平台

NSGo TSX 支持与 NSGo 相同的 Go 版本和目标平台，唯独小程序和小游戏只接受 Go 应用：

| 平台 | 运行时 |
| --- | --- |
| iOS、tvOS、watchOS | moejs（内嵌 Go JS 引擎） |
| Android、HarmonyOS | moejs |
| macOS、Windows、Linux、终端 | moejs |
| Web | 通过 WebAssembly 运行在浏览器 JS 引擎上 |
| 小程序与小游戏 | 不支持（构建时拒绝；运行时返回 `tsx.ErrUnsupported`） |

## 与 NSGo 指南的分工

TSX 应用与 Go 应用共用布局、样式、主题、打包与发布流程。这些共通内容请查阅 [NSGo 指南](https://nsgo.dev/zh/docs/)；本组文档专注于 TSX 专有的工具链插件、模块、Go 互操作、测试、签名包与 OTA 更新。

## 下一步

- [快速开始](getting-started.md)：从模板创建 TSX 应用，或在已有 NSGo 应用中启用 TSX 插件。
- [组件与模块](components.md)：了解内置模块、UI 控件与平台功能。
- [在 TSX 中使用 Go](go-interop.md)：注册 Go 组件、函数与类供 TSX 导入。
- [签名包](packages.md)：构建、签名并运行沙盒化的 TSX 插件与页面。
