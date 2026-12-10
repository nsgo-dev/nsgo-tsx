---
title: TSX 插件
description: 配置 nsgo 的 TSX 插件：主题、Tailwind、状态栏、沙盒预览与签名命令。
group: 快速开始
order: 15
---

`nsgo` 工具通过插件 `github.com/nsgo-dev/nsgo-tsx/cmd/nsgo-tsx` 构建、重载、类型检查和测试 TSX（参见 [NSGo 构建与插件](https://nsgo.dev/zh/docs/building/)）。用 `go get -tool` 将它加入 `go.mod` 后，在 `nsgo.yaml` 的 `plugins` 下启用。

## 配置项

在 `nsgo.yaml` 中该插件路径下配置选项，构建时会校验所有字段：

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

| 配置项 | 作用 |
| --- | --- |
| `theme` | 应用的主题文件路径（相对 `nsgo.yaml`） |
| `tailwind` | 为 TSX 类名扩展 Tailwind 主题 |
| `status_bar` | iOS 和 Android 上的默认状态栏（`foreground`：`auto`、`light` 或 `dark`；`hidden`；`immersive`） |
| `limits` | 在 `nsgo dev` 下启用的沙盒资源限额（`default`，或逗号分隔的 `key=value`，例如 `nodes=1000,call=500ms`） |
| `capabilities` | 签名包声明的权限，在配置了 `limits` 时也会在 `nsgo dev` 中生效（[签名包](packages.md#声明权限)） |

## 在沙盒限额下预览

配置 `limits` 和 `capabilities` 后，`go tool nsgo dev` 会以与 `tsx.View` 运行签名包相同的沙盒约束运行应用。如只需单次运行开启默认限额而不想修改 `nsgo.yaml`：

```sh
go tool nsgo dev -plugin tsx.limits=default
```

## 热重载与提前编译

- **`go tool nsgo dev`** 监听 `.tsx`、`.ts`、`.jsx`、`.js`、`.mjs` 和 `.json` 文件。仅改动这些文件时，插件只重新编译 TSX 并在运行中的实例里就地重载，无需重新构建 Go。未改动模块的组件状态会保留，初始化代码未变的顶层 `signal()`、`context()` 和 `createNavStack()` 也会保留当前状态。
- **`go tool nsgo build`** 在 `nsgo_bundled` 构建标签下提前编译所有 `compiler.App` 入口，输出二进制不包含 esbuild 编译器。
- **Web 发布包** 会自动把动态 `import()` 拆分为按需加载的独立 chunk 脚本，并以独立脚本文件提供，使 Content-Security-Policy 无需 `'unsafe-eval'`。
- **小程序和小游戏** 会拒绝构建链接了 `tsx` 的应用。

## 资源与字体导入

TSX 模块可以直接按相对路径导入静态图片、字体和 JSON：

- **图片** 导入为 `ImageAsset`（`{ url, size }`），编译时读取逻辑尺寸；同目录的倍率变体（如 `logo@2x.png`）会自动打包并按屏幕像素比选择。
- **字体** 导入为字体族名称，并在应用挂载前自动注册。WOFF 与 WOFF2 文件会在编译期解包（不支持 WOFF2 集合）。
- **JSON** 文件可直接导入。

## 扩展命令（`nsgo tsx`）

在 `go.mod` 声明了 TSX 插件的模块中，`go tool nsgo tsx <命令>` 提供密钥、证书、签名包和 OTA 清单管理命令：

| 命令 | 作用 |
| --- | --- |
| `nsgo tsx keygen` | 打印一对新的 Ed25519 密钥（不写文件） |
| `nsgo tsx certify` | 使用 `NSGO_ROOT_KEY` 为发布密钥签发证书 |
| `nsgo tsx publish` | 使用 `NSGO_RELEASE_KEY` 编译并签名 `.nsgopkg` 包 |
| `nsgo tsx verify` | 用根公钥与可选吊销列表校验 `.nsgopkg` |
| `nsgo tsx manifest` | 为已发布的 `.nsgopkg` 签署 OTA 清单 |
| `nsgo tsx verify-manifest` | 校验已签名的 OTA 清单 |
| `nsgo tsx revoke` | 签署根密钥的累积吊销列表 |

完整流程见[签名包](packages.md)和 [OTA 增量更新](ota.md)。
