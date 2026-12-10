<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="../../.github/banner/zh-dark.webp">
    <img src="../../.github/banner/zh-light.webp" alt="NSGo TSX：用 TSX 编写 NSGo 应用，原生视图，无需 Node" width="100%">
  </picture>
</p>

<p align="center">
  <a href="../../README.md">English</a> |
  <strong>简体中文</strong>
</p>

<p align="center">
  <a href="https://github.com/nsgo-dev/nsgo-tsx/releases/latest"><img alt="版本" src="https://img.shields.io/github/v/release/nsgo-dev/nsgo-tsx"></a>
  <a href="https://pkg.go.dev/github.com/nsgo-dev/nsgo-tsx"><img alt="Go 文档" src="https://pkg.go.dev/badge/github.com/nsgo-dev/nsgo-tsx.svg"></a>
  <a href="../../LICENSE"><img alt="许可证" src="https://img.shields.io/badge/license-Apache--2.0-blue"></a>
</p>

<p align="center">
  <a href="https://github.com/oneo-me"><img alt="GitHub" src="https://img.shields.io/badge/GitHub-oneo--me-181717?logo=github&logoColor=white"></a>
  <a href="https://oneo.me"><img alt="博客" src="https://img.shields.io/badge/%E5%8D%9A%E5%AE%A2-oneo.me-0969da"></a>
  <a href="https://x.com/oneo666"><img alt="X" src="https://img.shields.io/badge/X-%40oneo666-000000?logo=x&logoColor=white"></a>
  <a href="https://github.com/sponsors/oneo-me"><img alt="GitHub 赞助" src="https://img.shields.io/badge/GitHub%20%E8%B5%9E%E5%8A%A9-ea4aaa?logo=githubsponsors&logoColor=white"></a>
  <a href="https://t.me/nsgo_dev"><img alt="Telegram" src="https://img.shields.io/badge/Telegram-%40nsgo__dev-26a5e4?logo=telegram&logoColor=white"></a>
</p>

<p align="center">
  用 TSX 编写 <a href="https://github.com/nsgo-dev/nsgo">NSGo</a> 应用：用 Tailwind 类名设置样式，由各平台的原生视图绘制，提前编译，不需要 Node。<br>
  应用还能校验并运行下载的签名 TSX 包和 OTA 更新，包在沙盒中运行，只能使用它声明的权限。
</p>

## 安装

NSGo TSX 是 NSGo 旁边的一个 Go 模块，支持的 Go 版本和目标平台与 NSGo 相同：iOS、tvOS、watchOS、Android、HarmonyOS、macOS、Windows、Linux、终端和网页（NSGo 的小程序只接受 Go 应用）。[安装 `nsgo`](https://github.com/nsgo-dev/nsgo/blob/main/docs/public/zh/getting-started.md#安装-nsgo)（v0.5.0 之后的版本或 nightly）后，从模板创建应用，模板会在 `go.mod` 里把 `nsgo` 和本模块的插件钉为工具：

```sh
nsgo init -template github.com/nsgo-dev/nsgo-tsx#tsx myapp
```

| 模板 | 创建内容 |
| --- | --- |
| `#tsx` | 带热重载和测试的基础 TSX 应用 |
| `#mixed` | TSX 导入应用自身 Go 组件、函数和类的混合应用 |
| `#notes` | 基于导航栈的离线笔记应用，笔记保存在设备上 |
| `#server-todolist` | 自带 gin、GORM 和 Postgres 服务端的 TSX 待办应用（`-services=false` 在进程内使用 SQLite） |
| `#plugin` | 声明 `capabilities` 与 `limits: default` 的签名 TSX 插件包 |

已有的 NSGo 应用添加插件工具，并在 `nsgo.yaml` 中启用：

```sh
go get -tool github.com/nsgo-dev/nsgo-tsx/cmd/nsgo-tsx
```

```yaml
plugins:
  github.com/nsgo-dev/nsgo-tsx/cmd/nsgo-tsx:
```

## 用法

应用是一个 Go 包，嵌入自己的 TSX 并运行入口：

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
      <Text class="text-lg font-bold">Pressed {count()} times</Text>
    </View>
  );
}

mount(App);
```

`go tool nsgo dev` 运行它，保存 TSX 文件后就地重新加载；`go tool nsgo check` 做类型检查，`go tool nsgo test` 运行 `*.test.tsx` 文件。[`examples/`](../../examples) 里有一个任务应用、用 TSX 写的 NSGo 组件库，以及一个安装签名包的应用。

## 文档

- [文档](../../docs/public/zh/index.md)：快速开始、插件配置、组件、在 TSX 中使用 Go、测试、签名包、沙盒与 OTA 更新（[English](../../docs/public/en/index.md)）。
- TSX 与 Go 应用共通的内容（布局、样式、构建和发布）见 [NSGo 的指南](https://github.com/nsgo-dev/nsgo/tree/main/docs/public/zh)。
- TSX 的工作原理见 [ARCHITECTURE.md](../../ARCHITECTURE.md)。

## 开发

需要 Go；Apple 平台还需要 Xcode。在存储库根目录运行：

```sh
go tool nsgo check
go tool nsgo test
go tool nsgo test -target web ./pkg/tsx   # 还有 ./internal/js 和 ./pkg/nsgopkg，每次一个目录
```

示例的 TSX 要在示例自己的目录里检查和测试（`cd examples/tasks && go tool nsgo test`）。改代码前先读 [ARCHITECTURE.md](../../ARCHITECTURE.md)，协作方式见 [AGENTS.md](../../AGENTS.md)。问题和建议请提到 [issues](https://github.com/nsgo-dev/nsgo-tsx/issues)。

## 许可证

采用 [Apache License 2.0](../../LICENSE) 许可。NSGo TSX 移植自 NSH 的 TSX 运行时，移植应有的署名记录在 [NOTICE](../../NOTICE) 中。

除非你明确声明，否则你有意提交并被纳入 NSGo TSX 的任何贡献（按 Apache-2.0 许可证的定义），都按 Apache-2.0 许可，不附加任何其他条款或条件。
