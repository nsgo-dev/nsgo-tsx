---
title: 签名包
description: 构建、签名、校验并运行可下载的 TSX 包、插件视图、函数型插件与扩展。
group: 签名包与 OTA
order: 40
---

Go 宿主应用可以在[沙盒](sandbox.md)中校验并运行下载的 TSX 代码——例如独立交付的界面或第三方插件。完整示例见 [`examples/plugins`](../../../examples/plugins)，它演示了向用户申请权限、安装并运行签名包的完整流程。

## 创建独立插件包

使用 `#plugin` 模板即可在不编写 Go 宿主代码的情况下创建插件包：

```sh
nsgo init -template github.com/nsgo-dev/nsgo-tsx#plugin myplugin
cd myplugin
go tool nsgo dev
```

模板已在 `nsgo.yaml` 中预设 `limits: default` 与 `capabilities`，因此 `go tool nsgo dev` 会按宿主同等的沙盒条件预览插件，而 `go tool nsgo tsx publish` 会将 `App.tsx` 编译并签名为 `.nsgopkg`。

## 声明权限

在 `nsgo.yaml` 的 `capabilities` 下声明插件所需的一切能力，未声明的能力都会被拒绝：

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

| 权限键 | 允许访问 |
| --- | --- |
| `network` | 匹配 `hosts` 的 HTTP(S) `fetch` 及媒体/图片加载 |
| `fs` | `read` 下的本地目录根路径，用于图片、视频、音频与菜单图标 |
| `open_url` | 打开外部链接（`true` 或 `{ schemes: [...] }`） |
| `host` | 可通过 `host.call` / `host.post` 调用的宿主处理器名称 |
| `permissions` | `Permissions` 与桌面 `guide` 可访问的系统权限键 |
| `webview` | `<WebView>` 地址来源（`{ hosts: [...], input: true, media: [microphone, camera] }`） |
| `clipboard`、`picker`、`speech`、`text_to_speech` | 剪贴板、选择器、语音识别与语音合成 |
| `status_bar`、`notifications`、`biometrics`、`auth_session` | 状态栏、通知、生物识别与认证会话 |
| `media_session` | 写入 `MediaSession`（系统媒体控件） |
| `sign_in_with_apple`、`purchases`、`secrets` | Apple 登录、应用内购买与隔离密钥存储 |
| `audio`、`gamepad` | `nsgo/audio` 音效与 `nsgo/gamepad` 游戏手柄 |

## 签名与校验包

将根密钥离线保管，并用它签发发布密钥证书，以便轮换发布密钥时无需更新宿主应用。公钥写在命令行参数与代码中；私钥严禁进入 Git，只通过环境变量 `NSGO_ROOT_KEY` 与 `NSGO_RELEASE_KEY` 传入：

```sh
nsgo tsx keygen # 运行两次：分别生成根密钥和发布密钥
NSGO_ROOT_KEY=<root secret> nsgo tsx certify -key <release public> -apps 'com.example.*'
NSGO_RELEASE_KEY=<release secret> nsgo tsx publish -cert release.cert myplugin
nsgo tsx verify -root <root public> myplugin/dist/MyPlugin-1.0.0.nsgopkg
```

- **自定义元数据。** 在 `nsgo tsx publish` 中传入 `-extra <file>`（或设置 `nsgopkg.Contents.Extra`）可将自定义元数据随包一同签名。`Trust.Verify` 会原样返回 `p.Extra`，便于宿主在执行代码前读取菜单项等信息。
- **撤销列表。** 使用 `nsgo tsx revoke` 签发累计的发布密钥 ID 与包哈希撤销列表，供 `Trust.UpdateRevocations` 加载。

## 校验并渲染插件视图

在宿主应用中内置根公钥，在非引擎 goroutine 中调用 `nsgopkg.Trust` 校验下载字节，并在 `core.Catch` 中通过 `tsx.View` 渲染：

```go
trust, err := nsgopkg.OpenTrust(filepath.Join(cx.DataDir(), "trust"))
trust.AddRoot(root)

p, err := trust.Verify(data) // 拒绝篡改、已撤销或版本号回退的包

channel := core.NewHost()
channel.Handle("search", func(c *core.HostCall) { c.Resolve(results(c.Data)) })

view := tsx.View{Package: p, Sandbox: tsx.Sandbox{Host: channel}}
core.Catch{Try: view.Render, Fallback: failed}
trust.Accept(p) // 校验并运行后，更旧的构建号将被拒绝
```

### 从同一个包渲染多个视图

设置 `View.Export` 指定入口模块导出的组件名，并通过 `View.Props` 传入可 JSON 编码的初始属性（每个视图独立拷贝）：

- 设置 `View.Export` 后，入口模块的 `mount` 既不渲染也不执行其组件。
- 每个视图在相同权限与限额下拥有各自独立的状态。
- 导出名不存在时 panic `tsx.ErrNoViewExport`，导出值不是函数时 panic `tsx.ErrViewExportNotComponent`。

## 运行无界面函数插件

在引擎 goroutine 上，用视图作用域 `cx` 加载一次已验证的包。调用 `Plugin.Call` 时，传入可编码为 JSON 的参数和回调 `done func(result any, err error)`。

```go
plugin, err := tsx.Load(cx, p, tsx.Sandbox{Host: channel})
if err != nil {
	return err
}
plugin.Call("transform", []any{input}, done)
```

`tsx.Load` 同步执行入口模块并返回其抛出的错误。若 `cx` 不属于视图树，则返回 `tsx.ErrNoTree`。`Call` 会在引擎 goroutine 上将结果或错误交给 `done`。若函数返回 Promise，`Call` 会等它完成后再调用 `done`。

释放 `cx` 会关闭插件。若要提前停用，可在引擎 goroutine 上调用 `plugin.Close()`。关闭插件会使等待中的调用失败，因此要让插件存活到 `done` 执行。参见[搜索示例](https://github.com/nsgo-dev/nsgo-tsx/blob/main/examples/plugins/main.go)。

## 用扩展包扩展应用

扩展是一种签名包，通过应用提供的 API 对象为应用增加功能。它在独立的沙盒中运行，更新与回滚都和应用互不影响。[`examples/plugins`](../../../examples/plugins) 内置了一个扩展。

### 提供扩展 API

声明 API 版本，以及信任哪些根密钥签发的扩展。这些根密钥与应用自身更新所用的根密钥相互独立：

```yaml
plugins:
  github.com/nsgo-dev/nsgo-tsx/cmd/nsgo-tsx:
    extensions:
      api: "1.2" # 必须加引号：YAML 会把 1.10 读成 1.1
      roots: [<root public>]
      capabilities: # 扩展最多可以声明的权限
        network: { hosts: ["*.example.com"] }
      feed: https://example.com/extensions/{id}.json # 可选
      packages: ["extensions/*.nsgopkg"] # 随应用发布
```

为 API 增加内容时提升次版本号，破坏兼容时提升主版本号。主版本号相同，且应用的次版本号不低于扩展构建时所用的版本，扩展才会加载。

在非引擎 goroutine 中打开已安装的扩展，再在视图作用域下激活：

```go
x, err := ota.OpenExtensions(ota.ExtensionsConfig{
	Dir: filepath.Join(dataDir, "extensions"),
	App: client, // 应用自身的 ota.Client（如果有）
})

err = x.Activate(cx, ota.ActivateOptions{
	Values: map[string]any{"app": map[string]any{"name": "Notes"}},
	Methods: map[string]func(*tsx.ExtensionCall){
		"commands.add": func(c *tsx.ExtensionCall) {
			command, _ := c.Arg(0).(map[string]any)
			run, _ := command["run"].(*tsx.ExtensionFunc) // 用 run.Call 调用
			remove := addCommand(command["title"], run)
			c.OnUnload(remove)
			c.Resolve(nil)
		},
	},
	OnError: func(id string, err error) { log.Println(id, err) },
})

panel := x.View("com.example.clock", "Panel", nil)
```

- `Activate` 逐个激活扩展，默认按 ID 排序，也可用 `IDs` 指定顺序。某个扩展抛错时会交给 `OnError`，其余扩展照常运行。
- 新构建在激活完成前处于试用状态。如果它抛错、超过 `Timeout`（默认 10 秒）仍未完成，或导致应用崩溃，扩展会回到上一个可用的构建。
- `x.List()` 返回每个扩展的版本、构建号与状态：`installed`、`running`、`trial`、`incompatible` 或 `failed`。
- `x.Check` 与 `x.Update` 从应用的 `feed` 读取扩展的签名清单；未配置时使用扩展包自带的地址。更新会在下次激活扩展时生效。
- `x.Install` 安装下载的包，`x.Remove` 卸载扩展。用户移除的内置扩展不会自动恢复。
- 请在非引擎 goroutine 中调用 `Check`、`Update`、`Install` 和 `Remove`：它们会下载、验证并写入包。`List` 从不等待它们。

### 编写扩展

在扩展自己的 `nsgo.yaml` 中写明宿主与 API 版本：

```yaml
name: Clock
id: com.example.clock
version: 1.0.0
build_number: 1
plugins:
  github.com/nsgo-dev/nsgo-tsx/cmd/nsgo-tsx:
    extension:
      host: com.example.notes
      api: "1.2"
      entry: clock.tsx
      feed: https://clock.example.com/ota-manifest.json # 可选
```

入口的默认导出会收到 API 对象，入口导出的每个组件都是应用可以展示的视图。用 `import type` 引入应用发布的类型：

```tsx
import { Text } from "nsgo";
import type { Host } from "notes-extension-api";

export default async function activate(host: Host) {
  await host.commands.add({ title: "Time", run: () => new Date().toString() });
}

export function Panel({ host }: { host: Host }) {
  return <Text>{host.app.name}</Text>;
}
```

每个 API 方法都返回 Promise；参数与返回值为 JSON，但参数中可以包含函数。与其他包一样，用 `nsgo tsx publish` 签名扩展，用 `nsgo tsx manifest` 签发清单；`nsgo tsx verify` 会打印扩展对应的宿主与 API 版本。

要在开发应用的同时开发扩展，把扩展目录写进应用的 `dev_extensions`，或在运行 `go tool nsgo dev` 时传入 `-plugin 'tsx.dev_extensions=[extensions/clock]'`。扩展无需签名即可运行，并会替代已安装的构建。应用用 `//go:embed` 嵌入了扩展目录时，保存后会自动重载；否则要等应用下次构建时才会重新编译。

## 签发自定义应用 JSON 文档

使用 `nsgopkg.SignDocument` 与 `Signed.Open`，配合 `nsgo tsx keygen` 生成的密钥签发并校验自定义 JSON 文档（如插件目录）：

- 为每种文档类型分配带版本的 `app:` 上下文（如 `app:catalog-v1`），防止不同类型文档、签名包或证书互相冒充。
- `Signed.Open` 仅信任传入的公钥并拒绝目标结构体中未定义的未知 JSON 字段。如需沿用签名包的根密钥→发布密钥信任模型，可用 `Certificate.Verify` 校验发布证书、用 `CertificateInfo.Covers` 校验作用域，并用 `Trust.CheckKey` 与 `Trust.CheckDigest` 检查撤销状态（也可通过 `Revocations.Verify` 独立校验撤销列表）。
- 签名信封不含时间戳或序列号，请在 JSON 正文中自行携带版本号或过期时间并校验。
