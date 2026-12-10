---
title: 快速开始
description: 从模板创建 TSX 应用，或将 TSX 插件添加到已有的 NSGo 应用。
group: 快速开始
order: 10
---

## 环境要求

需要 Go；构建 Apple 平台时还需要 Xcode。不需要安装 Node 或 npm。请按 [NSGo 快速开始指南](https://nsgo.dev/zh/docs/getting-started/)安装 `nsgo` CLI（v0.5.0 之后的版本或 nightly）。

## 从模板创建

`nsgo init` 会创建一个开箱即用的项目，并在 `go.mod` 中把 `nsgo` 和 TSX 插件钉为 Go 工具：

```sh
nsgo init -template github.com/nsgo-dev/nsgo-tsx#tsx myapp
cd myapp
go tool nsgo dev
```

可用模板：

| 模板 | 创建内容 |
| --- | --- |
| `#tsx` | 带热重载和 `*.test.tsx` 测试的基础 TSX 应用 |
| `#mixed` | TSX 导入应用自身 Go 组件、函数和类的混合应用 |
| `#notes` | 基于导航栈的离线笔记应用，笔记保存在设备上 |
| `#server-todolist` | 自带 gin、GORM 和 Postgres 服务端的 TSX 待办应用（`-services=false` 在进程内使用 SQLite） |
| `#plugin` | 声明 `capabilities` 与 `limits: default` 的独立签名 TSX 插件包 |

仓库中的 [`examples/tasks`](../../../examples/tasks)、[`examples/gallery`](../../../examples/gallery) 和 [`examples/plugins`](../../../examples/plugins) 提供了完整的应用与插件宿主示例。

## 添加到已有的 NSGo 应用

1. 将 TSX 插件工具添加到 `go.mod`：

```sh
go get -tool github.com/nsgo-dev/nsgo-tsx/cmd/nsgo-tsx
```

2. 在 `nsgo.yaml` 中启用插件：

```yaml
plugins:
  github.com/nsgo-dev/nsgo-tsx/cmd/nsgo-tsx:
```

3. 嵌入 TSX 源码并把入口传给 `compiler.App`：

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

## 开发、检查与测试

在启用了 TSX 插件的 `nsgo.yaml` 所在目录运行命令：

```sh
go tool nsgo dev    # 运行应用，保存 TSX 文件后无需重编 Go 即就地热重载
go tool nsgo check  # 生成 .nsgo/types 并对 TSX 做类型检查
go tool nsgo test   # 运行 Go 测试与 *.test.tsx 测试套件
go tool nsgo build  # 提前编译 TSX 并构建发布包
```

启用 TSX 插件后，`nsgo dev` 和 `nsgo build` 会提前编译 TSX，发布的包里不带编译器；直接运行 `go run` 和 `go test` 则在应用启动时编译嵌入的源码。

## 编辑器支持

添加继承 `.nsgo/tsconfig.json` 的 `tsconfig.json`：

```json
{
  "extends": "./.nsgo/tsconfig.json"
}
```

`go tool nsgo dev` 和 `go tool nsgo check` 会把 NSGo 内置模块、主题 token、资源导入以及应用注册的 Go 组件、函数和类的 TypeScript 声明写入 `.nsgo/types`。
