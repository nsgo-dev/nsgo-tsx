---
title: 签名包
description: 构建、签名、校验并运行可下载的 TSX 包、插件视图与函数型插件。
group: 签名包与 OTA
order: 40
---

应用可以先校验再运行下载的 TSX 代码（例如独立下发的页面或第三方插件），让它在[沙盒](sandbox.md)中与应用自身视图并列显示。[`examples/plugins`](../../../examples/plugins) 展示了一个完整的宿主应用：请用户授予包声明的权限，安装并运行它。

## 创建插件包脚手架

无需手写宿主 Go 代码，可直接从 `#plugin` 模板创建独立的 TSX 插件包：

```sh
nsgo init -template github.com/nsgo-dev/nsgo-tsx#plugin myplugin
cd myplugin
go tool nsgo check
go tool nsgo test
```

模板在 `nsgo.yaml` 中预设了 `limits: default` 和 `capabilities`，让 `go tool nsgo dev` 在与宿主一致的沙盒和权限约束下预览插件；`go tool nsgo tsx publish` 则将 `App.tsx` 编译并签名为 `.nsgopkg`。

## 声明权限

在 `nsgo.yaml` 中 TSX 插件的 `capabilities` 下声明包的代码可以访问的全部能力，未声明的一律拒绝：

```yaml
plugins:
  github.com/nsgo-dev/nsgo-tsx/cmd/nsgo-tsx:
    capabilities:
      network:
        hosts: [api.example.com, "*.cdn.example.com"]
      fs:
        read: ["/path/to/media"]
      open_url: true # 或 { schemes: [https] }
      host: [search, "player.*"]
      permissions: [camera, microphone]
```

支持的权限键：

| 权限键 | 允许访问 |
| --- | --- |
| `network` | 匹配 `hosts` 的 HTTP(S) `fetch` 及媒体/图片加载 |
| `fs` | `read` 指定的本地目录根路径（用于图片、视频、音频和菜单图标） |
| `open_url` | 打开外部 URL（`true` 或 `{ schemes: [...] }`） |
| `host` | 允许通过 `host` 调用的宿主处理函数名 |
| `permissions` | 允许通过 `Permissions` 和桌面端 `guide` 访问的系统权限键 |
| `webview` | `<WebView>` 来源（`{ hosts: [...], input: true, media: [microphone, camera] }`） |
| `clipboard`、`picker`、`speech`、`text_to_speech` | 剪贴板、文件/照片选择器、语音识别与文字转语音 |
| `status_bar`、`notifications`、`biometrics`、`auth_session` | 状态栏、通知、生物识别与认证会话 |
| `sign_in_with_apple`、`purchases`、`secrets` | Apple 登录、应用内购买与隔离机密存储 |
| `audio`、`gamepad` | `nsgo/audio` 音效播放与 `nsgo/gamepad` 游戏手柄 |

## 签名与校验包

根密钥应离线保存，用它为发布密钥签发证书，这样轮换发布密钥时无需更新宿主应用。`nsgo tsx keygen` 只打印 Ed25519 密钥对，不写入文件。公钥用于命令行参数和应用代码；私钥不要放进仓库，只通过环境变量 `NSGO_ROOT_KEY` 和 `NSGO_RELEASE_KEY` 传入：

```sh
nsgo tsx keygen # 根密钥一次，发布密钥一次
NSGO_ROOT_KEY=<根私钥> nsgo tsx certify -key <发布公钥> -apps 'com.example.*'
NSGO_RELEASE_KEY=<发布私钥> nsgo tsx publish -cert release.cert plugin
nsgo tsx verify -root <根公钥> plugin/dist/Plugin-1.0.0.nsgopkg
```

- **自定义元数据。** 传给 `nsgo tsx publish -extra <文件>`（或调用 `nsgopkg.Build` 时设置 `nsgopkg.Contents.Extra`）可将任意元数据与包一起签名。`Trust.Verify` 原样以 `p.Extra` 返回，宿主无需运行包代码就能读取插件元数据（如菜单项）。
- **吊销列表。** 使用 `nsgo tsx revoke` 签署根密钥的累积吊销列表（包含发布密钥 ID 和包哈希），供 `Trust.UpdateRevocations` 使用。

## 校验并渲染包视图

将根公钥嵌入宿主代码，在引擎协程之外用 `nsgopkg.Trust` 校验下载字节，再用 `tsx.View` 配合 `core.Catch` 渲染：

```go
trust, err := nsgopkg.OpenTrust(filepath.Join(cx.DataDir(), "trust"))
trust.AddRoot(root)
p, err := trust.Verify(data) // 拒绝被篡改、已吊销和更旧的构建

channel := core.NewHost()
channel.Handle("search", func(c *core.HostCall) { c.Resolve(results(c.Data)) })

view := tsx.View{Package: p, Sandbox: tsx.Sandbox{Host: channel}}
core.Catch{Try: view.Render, Fallback: failed}
trust.Accept(p) // 运行之后，更旧的构建会被拒绝
```

- **单包多视图。** 设置 `View.Export` 指定入口模块导出的组件名，并用 `View.Props` 传入可 JSON 编码的 map（每个视图各得一份副本）。此时入口的 `mount` 既不渲染也不运行，每个视图在相同权限和限额下拥有各自的状态。导出不存在时以 `tsx.ErrNoViewExport` panic，导出的不是函数时以 `tsx.ErrViewExportNotComponent` panic。

## 运行函数型插件

入口模块导出函数的包可以通过 `tsx.Load` 和 `Plugin.Call` 无界面运行：

```go
plugin, err := tsx.Load(cx, p, tsx.Sandbox{Host: channel})
if err != nil {
	return err
}
defer plugin.Close()

result, err := plugin.Call(ctx, "transform", input)
```

`tsx.Load` 在调用方 goroutine 上同步执行，要求 `cx` 属于一个视图树（否则返回 `tsx.ErrNoTree`），并直接返回入口模块加载期间抛出的错误。

## 签名自定义 JSON 文档

可使用 `nsgopkg.SignDocument` 和 `Signed.Open` 配合 `nsgo tsx keygen` 生成的密钥，为应用自己的 JSON 文档（例如插件目录）签名与验签：

- 为每种文档使用带版本的独立 `app:` 上下文（例如 `app:catalog-v1`），避免不同文档互相冒用，也不会与包、证书或吊销列表混淆。
- `Signed.Open` 只信任传入的公钥（不使用证书和吊销列表），并拒绝解码目标结构体中不存在的未知字段。
- 信封不含时间戳或序号；请在 JSON 正文中加入版本或过期时间并自行校验。
