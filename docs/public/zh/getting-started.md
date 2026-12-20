---
title: 快速开始
description: 从模板创建第一个 TSX 应用、修改界面并运行测试，或在已有 NSGo 应用中启用 TSX。
group: 快速开始
order: 10
---

三条命令即可创建并运行一个 TSX 应用。只需安装 Go（Apple 平台另需 Xcode），不需要 Node 或 npm。先按 [NSGo 快速开始指南](https://nsgo.dev/zh/docs/getting-started/)安装 `nsgo` CLI（v0.6.0 及以上）。

## 创建第一个应用

`nsgo init` 会生成项目并在 `go.mod` 中同时固定 `nsgo` 与 TSX 插件工具：

```sh
nsgo init -template github.com/nsgo-dev/nsgo-tsx#tsx myapp
cd myapp
go tool nsgo dev
```

窗口会打开一个计数器按钮。保持 `go tool nsgo dev` 运行，直接编辑并保存 `App.tsx`，界面会就地热重载，无需重新编译 Go。

### 选择模板

| 模板 | 适用场景 |
| --- | --- |
| `#tsx` | 带热重载和 `*.test.tsx` 测试的精简起步应用 |
| `#mixed` | 在 TSX 中混合使用 Go 组件、函数与类 |
| `#notes` | 带导航栈和本地 `Storage` 存储的离线笔记应用 |
| `#server-todolist` | 自带 gin、GORM 与 Postgres 后端的待办应用（`-services=false` 改用 SQLite） |
| `#plugin` | 声明了 `capabilities` 与 `limits: default` 的独立签名 TSX 插件包 |

完整示例见 [`examples/tasks`](../../../examples/tasks)、[`examples/gallery`](../../../examples/gallery) 与 [`examples/plugins`](../../../examples/plugins)。

## 修改界面并运行测试

打开 `App.tsx`，在按钮旁边添加一个重置按钮：

```tsx
<View
  role="button"
  accessibilityLabel="Reset"
  onPress={() => count.set(0)}
  class="self-start rounded-lg bg-zinc-200 px-4 py-2 active:opacity-80"
>
  <Text>Reset</Text>
</View>
```

保存文件即可看到窗口实时更新。接着在 `myapp` 目录中执行类型检查与测试：

```sh
go tool nsgo check
go tool nsgo test
```

- `go tool nsgo check` 生成 `.nsgo/types` 并对 TSX 做类型检查。
- `go tool nsgo test` 无头运行 Go 测试和 `*.test.tsx` 测试套件。
- `go tool nsgo build` 提前编译 TSX，产出不含编译器的发布包。

直接运行 `go run` 或 `go test` 也可以工作，它们会在应用启动时即时编译嵌入的 TSX。

## 在已有 NSGo 应用中启用 TSX

1. 将 TSX 插件工具添加到 `go.mod`：

```sh
go get -tool github.com/nsgo-dev/nsgo-tsx/cmd/nsgo-tsx
```

2. 在 `nsgo.yaml` 中启用插件：

```yaml
plugins:
  github.com/nsgo-dev/nsgo-tsx/cmd/nsgo-tsx:
```

3. 嵌入 TSX 源文件并将入口传给 `compiler.App`：

```go
package main

import (
	"embed"

	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo-tsx/pkg/compiler"
)

//go:embed *.tsx nsgo.yaml
var src embed.FS

var Root = compiler.App(src, "App.tsx")

func main() { nsgo.Run(Root) }
```

## 配置编辑器补全

在 `nsgo.yaml` 同级目录下添加 `tsconfig.json`：

```json
{
  "extends": "./.nsgo/tsconfig.json"
}
```

运行 `go tool nsgo dev` 或 `go tool nsgo check` 后，插件会在 `.nsgo/types` 中生成内置模块、主题令牌、静态资源以及已注册 Go API 的 TypeScript 类型声明。

打包器也会解析 `tsconfig.json` 中的 `compilerOptions.paths` 路径别名（若直接用 `go run` 在启动时编译，需将 `tsconfig.json` 一并写入 `//go:embed`）。由于 TypeScript 会整体替换 `extends` 继承的 `paths`，添加自定义别名时请保留 `.nsgo/types` 映射：

```json
{
  "extends": "./.nsgo/tsconfig.json",
  "compilerOptions": {
    "paths": {
      "@app/*": ["./src/*"],
      "nsgo": ["./.nsgo/types/nsgo/index.d.ts"],
      "nsgo/*": ["./.nsgo/types/nsgo/*.d.ts"],
      "*": ["./.nsgo/types/*.d.ts"]
    }
  }
}
```
