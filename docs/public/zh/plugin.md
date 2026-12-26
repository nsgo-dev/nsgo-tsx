---
title: TSX 插件
description: 配置 nsgo 的 TSX 插件：主题、Tailwind、状态栏、沙盒预览与签名命令。
group: 快速开始
order: 18
---

`nsgo` CLI 通过 `github.com/nsgo-dev/nsgo-tsx/cmd/nsgo-tsx` 插件构建、热重载、类型检查并测试 TSX（参见 [NSGo 插件机制](https://nsgo.dev/zh/docs/building/)）。用 `go get -tool` 将其加入 `go.mod` 后，在 `nsgo.yaml` 中启用即可。

## 配置 `nsgo.yaml`

在 `nsgo.yaml` 的插件模块路径下填写配置，构建时会校验所有选项：

```yaml
plugins:
  github.com/nsgo-dev/nsgo-tsx/cmd/nsgo-tsx:
    theme: theme.json
    tailwind:
      colors:
        brand:
          500: "#7c3aed"
    status_bar:
      foreground: light
    limits: default
    capabilities:
      network:
        hosts: [api.example.com]
```

| 配置项 | 用途 |
| --- | --- |
| `theme` | 主题文件路径，相对于 `nsgo.yaml` |
| `tailwind` | 扩展 TSX 中可用的 Tailwind 主题配置 |
| `status_bar` | iOS 与 Android 默认状态栏（`foreground`：`auto`、`light` 或 `dark`；`hidden`；`immersive`） |
| `limits` | `nsgo dev` 下的沙盒资源限额（`default`，或逗号分隔的 `key=value`，如 `nodes=1000,call=500ms`） |
| `capabilities` | 签名包声明的权限；配置 `limits` 后也会在 `nsgo dev` 中生效（见[签名包](packages.md#声明权限)） |
| `extensions` | 应用提供的扩展 API、信任的根密钥以及随应用发布的扩展（见[扩展](packages.md#用扩展包扩展应用)） |
| `dev_extensions` | `nsgo dev` 随应用一起运行的扩展目录 |
| `extension` | 声明该包是另一个应用的扩展：`host`、`api`、`entry` 与 `feed` |

## 在沙盒限额下预览

配置 `limits` 和 `capabilities` 后，`go tool nsgo dev` 会以 `tsx.View` 运行签名包时的同等沙盒约束预览应用。若只想单次启用默认限额而不改 `nsgo.yaml`：

```sh
go tool nsgo dev -plugin tsx.limits=default
```

## 热重载与提前编译

- **`go tool nsgo dev`** 监听 `.tsx`、`.ts`、`.jsx`、`.js`、`.mjs` 与 `.json` 文件，保存后就地重载变更的包而无需重编 Go。未改动模块的状态以及初始化表达式不变的顶层 `signal()`、`context()`、`createNavStack()` 会保持原值。
- **`go tool nsgo build`** 在 `nsgo_bundled` 构建标签下提前编译所有 `compiler.App` 入口，使发布产物不含编译器。
- **Web 构建**会将动态 `import()` 自动拆分为按需加载的 chunk 文件，并以独立脚本提供服务，无需在 Content-Security-Policy 中开启 `'unsafe-eval'`。
- **小程序与小游戏**会拒绝构建链接了 `tsx` 的应用。

## 扩展命令（`nsgo tsx`）

在 `go.mod` 固定了 TSX 插件的模块中，`go tool nsgo tsx <command>` 提供密钥、证书、签名包与 OTA 清单管理命令：

| 命令 | 用途 |
| --- | --- |
| `nsgo tsx keygen` | 打印一对新的 Ed25519 密钥（不写入文件） |
| `nsgo tsx certify` | 使用 `NSGO_ROOT_KEY` 为指定应用 ID 签发发布密钥证书 |
| `nsgo tsx publish` | 使用 `NSGO_RELEASE_KEY` 编译并签名 `.nsgopkg` 包 |
| `nsgo tsx verify` | 使用根公钥与可选撤销列表校验 `.nsgopkg` |
| `nsgo tsx manifest` | 为已发布的 `.nsgopkg` 签发 OTA 清单 |
| `nsgo tsx verify-manifest` | 校验已签名的 OTA 清单 |
| `nsgo tsx revoke` | 签发根密钥的累计撤销列表 |

完整流程见[签名包](packages.md)与 [OTA 增量更新](ota.md)。
