# TSX 应用

用 TSX 和 Tailwind 类名编写应用，提前编译，不需要 Node。

## TSX 应用

TSX 应用是一个嵌入自身源码并运行入口的 Go 包：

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
      <Text class="text-lg font-bold">Pressed {count()} {count() === 1 ? "time" : "times"}</Text>
    </View>
  );
}

mount(App);
```

`nsgo init -template github.com/nsgo-dev/nsgo-tsx#tsx` 会写出这样一个应用（`#mixed` 带有 Go 组件、函数和类，`#notes` 用导航栈编辑保存在设备上的笔记，`#server-todolist` 带有 gin、GORM 和 Postgres 服务端，`#plugin` 创建一个可直接测试并签名打包为 `.nsgopkg` 的动态 TSX 插件包），[`examples/tasks`](../../examples/tasks) 也是一个例子。启用 TSX 插件后，`nsgo dev` 和 `nsgo build` 会提前编译 TSX，所以发布的包里不带编译器；`go run` 和 `go test` 则在应用启动时编译。两种方式都不需要 Node。

## TSX 插件

`nsgo` 工具通过 TSX 插件构建、运行、检查和测试应用的 TSX。插件是一个 Go 工具，应用的模块像钉住 `nsgo` 一样钉住它（[插件](https://github.com/nsgo-dev/nsgo/blob/main/docs/public/zh/building.md#插件)）。模板已经启用了它；其他应用把它加入 `go.mod`：

```sh
go get -tool github.com/nsgo-dev/nsgo-tsx/cmd/nsgo-tsx
```

并在 `nsgo.yaml` 中启用：

```yaml
plugins:
  github.com/nsgo-dev/nsgo-tsx/cmd/nsgo-tsx:
```

启用后，`nsgo build` 和 `nsgo dev` 提前编译应用的 TSX，`nsgo dev` 保存 TSX 时不构建 Go 就重新加载，`nsgo check` 对它做类型检查，`nsgo test` 运行它的 `*.test.tsx` 文件。它的 `limits` 设置让应用在 `nsgo dev` 下像 `tsx.View` 运行包那样运行：使用默认限制（`limits: default`）或给定的限制（`limits: nodes=1000,call=500ms`），并受它的 `capabilities` 设置约束（[签名包](#签名包)）；`nsgo dev -plugin tsx.limits=default` 只为一次运行设置它。小程序和小游戏拒绝链接了 `tsx` 的应用。

它的 `theme` 设置指定应用的主题文件（相对 `nsgo.yaml`），`tailwind` 为它的类名扩展 Tailwind 主题，`status_bar` 设置它在 iOS 和 Android 上的默认状态栏（`foreground`：`auto`、`light` 或 `dark`，`hidden`，`immersive`）；构建时会检查它们：

```yaml
plugins:
  github.com/nsgo-dev/nsgo-tsx/cmd/nsgo-tsx:
    theme: theme.json
    tailwind:
      colors: { brand: { 500: "#7c3aed" } }
    status_bar:
      foreground: light
```

## 组件与模块

TSX 从 `nsgo` 导入基本元素，从 `nsgo/base` 导入 `base` 的组件，从 `nsgo/gamepad` 读取游戏手柄（签名包需声明 `gamepad` 权限），从 `nsgo/audio` 加载音效（需声明 `audio` 权限），从 `nsgo/updater` 检查与管理应用更新（`checkForUpdate`、`checkInBackground`、`checkDaily`、`capability`、`status`、`setAutomaticChecks`、`setAutomaticDownloads` 与 `setChannel`，沙箱默认不可导入，需通过 `Sandbox.Modules` 放行）；应用导入 `github.com/nsgo-dev/nsgo-tsx/pkg/ui` 后，还能从 `nsgo/ui` 导入 `ui` 的组件；[`examples/gallery`](../../examples/gallery) 展示了这些组件。

要使用 Mermaid 图表，在 Go 宿主中副作用导入 `github.com/nsgo-dev/nsgo-diagram/tsx`，它会把 `Diagram` 加到模块 `nsgo-diagram`；[NSGo Diagram](https://github.com/nsgo-dev/nsgo-diagram) 说明了如何在 TextView 的 `plugins` 中使用它。

要排版公式，在 Go 宿主中副作用导入 `github.com/nsgo-dev/nsgo-formula/tsx`，它会把 `Formula` 加到模块 `nsgo-formula`；[NSGo Formula](https://github.com/nsgo-dev/nsgo-formula) 说明了如何在 TextView 的 `plugins` 中使用它。

## 在 TSX 中使用 Go

注册 Go 代码供 TSX 导入：

```go
tsx.Register("app/native", map[string]core.Node{"Badge": Badge{}})
tsx.RegisterFunctions("app/native", map[string]any{
	"greet": func(name string) string { return "Hello, " + name },
})
```

之后 `import { Badge, greet } from "app/native"` 就会把 `Badge` 的字段当作属性，并能调用 `greet`。接收 `context.Context` 的函数会变成 promise，`tsx.RegisterClass` 则把 Go 类型变成 TSX 可以用 `new` 创建的类。

包的类型按原名声明；在 `tsx.Register` 的选项中加上 `tsx.TypePrefix("Chip")`，所注册组件所在包的类型就会带上这个前缀声明，`chips.Size` 变成 `ChipSize`。

以 `undefined` 转发的可选属性使用它的默认值。注册的 Go 组件若有默认值不是其类型零值的 getter，加上 `tsx.Default("Max", float64(100))` 这样的选项；响应式属性返回 undefined 时同样使用这个默认值，而且不会替换组件。

有 Go 默认值的数据字段也可以省略：`Flow` 节点的 `width` 和 `height` 缺省时按 JSX 内容测量，边的 `width` 缺省时使用默认线宽，配额行的 `pace` 缺省时不显示进度标记。

注册 Go 组件和类时，会在运行时通过反射查找它们导出的字段和方法。这种查找让 Go 链接器无法删除没有被调用的导出方法，而且影响整个应用，不只是 TSX 注册的部分，因此链接 `tsx` 会让去除调试信息的桌面二进制增加约 20 MB，应用链接的包越多，增加得越多。

## 签名包

应用可以运行它下载的 TSX，例如重新下发的自身页面或插件，前提是先验证包。无需手写宿主 Go 代码，可直接从 `#plugin` 模板创建独立的动态插件包：

```sh
nsgo init -template github.com/nsgo-dev/nsgo-tsx#plugin myplugin
cd myplugin
go tool nsgo check
go tool nsgo test
```

模板在 `nsgo.yaml` 中预设了 `limits: default` 和 `capabilities`，让 `go tool nsgo dev` 在与宿主一致的沙盒和权限约束下预览插件，而 `go tool nsgo tsx publish` 只将 `App.tsx` 打包并签名为 `.nsgopkg`。在包的 `nsgo.yaml` 里 TSX 插件的 `capabilities` 设置中声明它的代码可以访问什么，其余一律拒绝：

```yaml
plugins:
  github.com/nsgo-dev/nsgo-tsx/cmd/nsgo-tsx:
    capabilities:
      network:
        hosts: [api.example.com, "*.cdn.example.com"]
      fs:
        read: ["/path/to/media"] # 图片、视频、音频和菜单图标可读取的本地目录根路径
      open_url: true # 或 { schemes: [https] }
      host: [search, "player.*"] # 它可以调用的应用处理函数
      permissions: [camera, microphone] # 允许查询、请求、打开设置或引导授予的系统权限键
      # webview: { hosts: [...], input: true, media: [microphone, camera] }、clipboard、picker、speech、text_to_speech、status_bar、notifications、biometrics、sign_in_with_apple、purchases、secrets、audio、gamepad、auth_session
```

根密钥离线保存，用它为发布密钥签发证书，然后用 TSX 插件的命令在该目录中签名应用；在 `go.mod` 声明了该插件的模块中，`nsgo tsx` 运行这些命令。`nsgo tsx keygen` 打印一对密钥，不写任何文件；根密钥和每个发布密钥各运行一次。公钥写在参数和应用代码里；私钥不要放进仓库，只通过 `NSGO_ROOT_KEY` 和 `NSGO_RELEASE_KEY` 交给插件：

```sh
nsgo tsx keygen # 根密钥一次，发布密钥一次
NSGO_ROOT_KEY=<根私钥> nsgo tsx certify -key <发布公钥> -apps 'com.example.*'
NSGO_RELEASE_KEY=<发布私钥> nsgo tsx publish -cert release.cert plugin
nsgo tsx verify -root <根公钥> plugin/dist/Plugin-1.0.0.nsgopkg
```

应用信任写在代码里的根公钥，在引擎协程之外验证包，再用 `tsx.View` 在沙箱中把它显示在自己的视图旁。包只能通过视图给它的 host 通道访问应用，并拥有应用存储和机密中属于自己的一部分：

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

`Sandbox.Grant` 让它得到比声明更少的权限，`Sandbox.Limits` 设置其他时间预算和配额，`Sandbox.Modules` 给它 NSGo 自带之外的 Go 函数和组件。它的快捷键、返回处理器和导航栈只在键盘焦点位于它的视图内时生效；它自己移动焦点（`focus()`、`autoFocus`、`Keyboard.dismiss`、`setAccessibilityFocus`）也只在焦点已在其中、或响应用户在其中的按压时才生效。它显示在自己的视图中，这个视图占满且不超出父视图给它的空间，并裁剪它的内容，菜单、弹出框和提示也在其中；放在滚动视图中时，用一个视图包住它，它才会按内容的高度显示。它的对话框、警告框、上下文菜单和读屏播报也只按同样的规则显示；即使它不移除自己的对话框，返回也会关闭它。`View.Export` 指定包的入口模块导出的一个组件，显示它而不是入口挂载的根，此时入口的 `mount` 既不渲染也不运行它的组件，并把 `View.Props` 作为它的 props；`View.Props` 是可以 JSON 编码的 map，每个视图各得一份副本。这样一个包能提供多个视图，各有自己的状态，权限和限额都相同；导出不存在时以 `tsx.ErrNoViewExport` panic，导出的不是函数时以 `tsx.ErrViewExportNotComponent` panic。入口导出函数的包是函数型插件：`tsx.Load(cx, p, tsx.Sandbox{})` 在调用方的 goroutine 上同步运行它而不显示，要求 `cx` 属于一个视图树，否则返回 `tsx.ErrNoTree`；入口模块加载时抛出错误则返回这个错误，`Plugin.Call` 调用这些函数。`nsgo dev -plugin tsx.limits=default` 像这样的视图一样运行应用（[TSX 插件](#tsx-插件)），`nsgo tsx revoke` 签署吊销发布密钥和包的列表，供 `Trust.UpdateRevocations` 使用。[`examples/plugins`](../../examples/plugins) 会请用户授予包声明的权限，再安装并运行它。`Limits.Memory`（默认 64 MiB）在原生平台上限制包的 JavaScript 在运行时启动时已占用的内存之外所保留的内存，对象、闭包、字符串、数组和缓冲区一视同仁。插件 `limits` 中的 `memory=<bytes>` 可调整预算，`memory=0` 关闭限制。超出预算时，引擎会从包的全局对象和宿主持有的值出发测量仍可达的内存，保留过多的包会以 `ERR_NSH_QUOTA_EXCEEDED`、资源 `memory` 停止。事先知道分配大小的内置函数（如 `new ArrayBuffer`、类型化数组或 `repeat`）则改为抛出可捕获的 `RangeError`，内置函数分配的内存在其返回后才计入。浏览器使用自己的堆。自己用 `nsgopkg.Build` 签名包的应用，或用 `nsgo tsx publish -extra <文件>` 放入该文件内容的应用，可以把自己的元数据放进 `nsgopkg.Contents.Extra`，例如插件要加到菜单里的项：它和包一起签名，`Verify` 原样以 `p.Extra` 返回，由应用自己解析，因此应用无需运行包的代码就能读到它。

将 `Sandbox.DisableStorage` 设为 `true` 可禁止通过 `nsgo` 的 `Storage` 读取或写入数据。每个方法都会抛出消息为 `tsx: Storage is disabled for this sandbox` 的 `Error`，已有数据保持不变。`Limits.Storage` 为零仍表示不限制存储字节数。

应用可以用 `nsgopkg.SignDocument` 为自己的 JSON 文档（例如插件目录）签名，再用 `Signed.Open` 验证，密钥使用 `nsgo tsx keygen` 生成的即可。每种文档使用一个带版本的独立 `app:` 上下文，例如 `app:catalog-v1`：一种文档不会被当作另一种文档，也不会被当作包、证书或吊销列表。`Open` 只信任传给它的公钥，不使用证书和吊销列表，并拒绝解码目标类型中没有的字段。信封中没有时间和序号，旧文档与新文档同样能通过验证：请在正文中放入版本或过期时间并加以检查。
在原生平台上，嵌套超过 10,000 层的数据会让 `JSON.stringify` 和 `JSON.parse` 抛出可捕获的 `RangeError`；沿数组向下遍历的内置函数 `Array.prototype.join`、`toString`、`toLocaleString` 和 `flat`，以及数组的 `String()`，超过调用深度时也会抛出 `RangeError`，否则更深的数据会让调用卡住或让应用退出。Web 使用浏览器自己的内置函数。

在原生平台上，JavaScript 调用最多嵌套 4,096 层，更深的递归会抛出可捕获的 `RangeError`。Web 使用浏览器的栈限制。

原生函数之间的相互调用与 JS 调用一样计入这一深度：作为内置函数的 getter、`toString` 或 `valueOf`，`exec` 被换成自身其他方法的正则表达式，嵌套的 `Reflect.apply`，以及绑定函数或代理的链，超过深度时抛出可捕获的 `RangeError`，而不会让应用退出；嵌套更深的插件值在转换为 Go 值时以 `RangeError` 让该调用失败。

在原生平台上，`Limits.Call` 限制每一段 JavaScript 的连续执行时间，包括定时器回调和 `await` 后恢复的执行。每个 Promise 回调都在注册它的那次 `Plugin.Call` 的归属与预算下运行：若某段执行被中断，只有拥有该回调的调用会返回一次 `tsx.ErrBudget`，停止其剩余定时器、丢弃其队列中剩余的 Promise 回调并忽略迟到的宿主应答；队列中其他独立调用注册的 Promise 回调会继续正常执行，负责排空队列的外层调用也保留自身结果。正则表达式随运行它的时间片一起停止。

`Limits.CallTotal` 为每次插件调用和沙盒视图事件设置截止时间，等待时间也计入。即使调用已完成，它启动的定时器、interval、动画帧、Promise 后续回调和宿主应答仍受这个截止时间限制。到期后，待执行的工作被丢弃，仍在等待结果的调用以 `tsx.ErrBudget` 失败。入口模块启动的工作受 `Limits.Load` 限制。当 `Load` 为零时，改用 `CallTotal`。宿主主动送达的事件从送达时起受 `CallTotal` 限制。用 `Plugin.CallWithBudget` 获取等待中的调用预算句柄。宿主可通过 `Scope.Post` 在截止前调用 `budget.Extend(duration)`，仅延长这次调用的预算。

`Plugin.Interrupt` 可从任意 goroutine 停止插件的运行时，丢弃待处理的定时器，让进行中和之后的调用失败。`Plugin.Stopped()` 和 `Plugin.Err()` 也可以从任意 goroutine 读取。运行期间 `Err()` 返回 nil，停止后返回第一个停止原因。正常关闭插件或释放其所属作用域时，会先运行插件的清理函数，再以 `tsx.ErrPluginClosed` 停止。调用 `tsx.Load` 时设置 `Sandbox.OnStop`，可在仍在等待的调用失败后，在引擎 goroutine 上收到一次停止原因。

加载函数插件时，可设置 `Sandbox.OnError` 接收仍在等待结果的 `Plugin.Call` 之外，定时器、动画帧、`queueMicrotask` 和 `reportError` 的未处理错误。各插件的处理函数在引擎 goroutine 上运行，宿主可据此归属错误，并在熔断时调用 `Plugin.Interrupt`。原生执行段超出预算时也会报告 `tsx.ErrBudget`，包括所属调用已经完成的 Promise 任务。普通回调错误不会停止插件。加载和调用结果的错误仍返回各自的调用方，视图仍使用 `core.Catch`；不设置处理函数时，保留现有的边界和应用错误报告行为。

设置 `Sandbox.OnViewRuntime` 后，每个视图都会在入口模块运行前，在引擎 goroutine 上提供一个 `*tsx.ViewRuntime`。可以从任意 goroutine 调用 `Interrupt` 停止视图的工作，保留最后渲染的内容。`Stopped` 和 `Err` 报告停止状态，正常释放时返回 `tsx.ErrViewClosed`。`Sandbox.OnStop` 也会为视图报告一次停止原因。

`Plugin.JSTime` 和 `ViewRuntime.JSTime` 报告原生运行时执行 JavaScript 的累计时长，包括当前正在执行的入口。两次执行之间的等待时间和注册的同步 Go 函数耗时不计入。`ViewRuntime.EngineTime` 还计入同步 Go 调用以及视图所属的响应式计算、挂载、提交和布局工作，包括当前尚未完成的工作；两次引擎执行之间的等待、宿主或其他视图的工作、共享提交管理工作和原生绘制不计入。两个计数器均可从任意 goroutine 读取。浏览器在 NSGo 之外执行的 JavaScript 无法测量或打断，因此两个计数器均返回不可用，`Interrupt` 在宿主重新取得控制后停止后续 NSGo 回调。

在 Web 上，`tsx.View`、`tsx.Load` 以及设置了权限、`Grant` 或 `DisableStorage` 的 `tsx.Sandboxed` 会在带严格 `Content-Security-Policy`（`connect-src 'none'`）的不透明源 `<iframe sandbox="allow-scripts">` 中运行包代码，并通过私有 `MessagePort` 异步桥接访问 Go 运行时的能力接口。包代码无法访问页面的 `XMLHttpRequest`、`WebSocket`、剪贴板、`localStorage`、Cookie、信任库或宿主窗口，其权限约束与 moejs 上一致（但浏览器引擎仍无法打断正在同步执行的 JS 片段）。在没有 DOM iframe 的 JS 宿主上，仍会以 `tsx.ErrUnisolated` 拒绝。仅在你希望让受信任的包直接运行在页面同源上下文中时才设置 `Sandbox.WebUnisolated`；该选项不会恢复被禁用的 NSGo `Storage`，也不会保护页面自身的存储。

## OTA 增量更新

只变更应用 TSX 的发布版本可以作为已签名的 `.nsgopkg` 包，通过签名 OTA 清单（`nsgopkg.Manifest`）下发到 iOS、Android、桌面端和 Web 上已安装的应用。使用 `nsgo tsx manifest`（通过 `NSGO_ROOT_KEY` 直接签名，或通过 `NSGO_RELEASE_KEY` 与 `-cert` 签名）为已发布的包生成清单，并用 `nsgo tsx verify-manifest` 校验：

```sh
NSGO_RELEASE_KEY=<发布私钥> nsgo tsx publish -cert release.cert .
NSGO_RELEASE_KEY=<发布私钥> nsgo tsx manifest -cert release.cert \
  -url https://updates.example.com/App-1.0.2.nsgopkg \
  -channel stable -out ota-manifest.json dist/App-1.0.2.nsgopkg
nsgo tsx verify-manifest -root <根公钥> ota-manifest.json
```

用 `ota.AppWithConfig`（或先 `ota.Open` 再传给 `ota.App`）包装 `compiler.App` 即可接入 OTA 更新：

```go
func main() {
	nsgo.Run(ota.AppWithConfig(compiler.App(src, "App.tsx"), ota.Config{
		AppID:        "com.example.app",
		BuiltinBuild: 1,
		Roots:        []ed25519.PublicKey{rootKey},
		ManifestURL:  "https://updates.example.com/ota-manifest.json",
		Channel:      "stable",
	}, ota.AppOptions{
		CheckOnStart: true,
		Sandbox:      tsx.Sandbox{Grant: &hostCaps},
	}))
}
```

下载后的包会经过 `nsgopkg.Trust` 校验（签名、证书、吊销列表、最低运行时版本与单调递增 build）并原子写入应用数据目录，不会热替换当前进程。下次启动时新包先进入 trial 试用模式；首帧挂载健康后（或设置 `ManualHealthConfirm` 后由宿主调用 `Client.ConfirmHealthy`）晋升为 `current` 并调用 `Trust.Accept` 提高最低接受 build 水位。若 trial 在确认健康前加载抛错或进程崩溃，客户端会自动回退到上一个 `current` 包或内置 bundle，并记录该坏包的 SHA-256 避免重复拉起。`Sandbox.Grant` 限制 OTA 包的最高权限（未设置时默认为空权限），确保 OTA 包的能力绝不超过宿主应用所授予的范围。

## 编辑器与测试

继承 `.nsgo/tsconfig.json` 的 `tsconfig.json` 为编辑器提供 TSX 的类型，这些类型由 TSX 插件在 `nsgo dev` 和 `nsgo check` 中写出。应用旁边用 `nsgo/test` 编写的 `*.test.tsx` 文件会随 Go 测试一起运行（[测试](#测试)）。

## 测试

TSX 应用启用 [TSX 插件](#tsx-插件)后，其中用 `nsgo/test` 编写的 `*.test.tsx` 文件会随 Go 测试一起运行。在应用目录下运行 `go tool nsgo test`，那里的 `nsgo.yaml` 启用了插件。

`open("App.tsx", { clock: {} })` 让应用运行在手动时钟上，由 `app.clock` 推进：`app.clock.runFor(ms)` 和 `app.wait(ms)` 一样逐帧推进，如同 `Advance`；`app.clock.fastForward(ms)` 一次跳到前面，如同 `FastForward`。`clock: { time }` 让 `Date.now()` 和 `new Date()` 从 `time`（一个 `Date` 或自 1970 年起的毫秒数）开始，之后用 `app.clock.setSystemTime(time)` 修改；两者都不移动计时器。不传 `clock` 时，无头应用的时间还会在 `waitFor` 和 `waitUntil` 等待期间逐帧流逝，和在设备上一样。

`open("App.tsx", { camera: true })` 为测试环境提供相机，使 `Picker.canTakePhoto()` 返回 `true`，并让 `Picker.takePhoto` 记录到 `app.picks()`（带有 `camera: true`）并由 `app.onPick` 回答：返回单个 `PickFile` 或 `PickFile[]` 作为拍下的照片，返回 `null` 或 `[]` 表示取消，抛出错误则让 `Picker.takePhoto` 拒绝。不传 `camera: true` 时，`Picker.canTakePhoto()` 为 `false`，`Picker.takePhoto()` 会拒绝。

不写测试文件也能驱动 TSX 应用：传入它的入口，并从标准输入提供步骤，写法与 `*.test.tsx` 测试的函数体相同，`app` 即该应用：

```sh
go tool nsgo test App.tsx < steps.ts
```

在平台上运行、时间和用 `nsgotest` 写的 Go 测试见 NSGo 的[测试指南](https://github.com/nsgo-dev/nsgo/blob/main/docs/public/zh/testing.md)。

## 平台功能

NSGo 指南里为 Go 应用描述的功能，TSX 应用以同名的小驼峰属性和模块使用，例如 `HitTestAlpha` 写作 `hitTestAlpha`。TSX 不同的地方：

- **终端。** 通过副作用导入 `github.com/nsgo-dev/nsgo-tsx/pkg/nsgopkg/terminal`，把 `<Terminal>` 注册到 `nsgo/base`。属性有 `cursorBlink`、`minimumContrast`、`paddingColor`（`background`、`extend` 或 `extend-always`）、`mouseReporting`（默认 true）、`mouseScrollPrecision` 和 `mouseScrollDiscrete`；外观属性变化时会话继续运行。
- **终端动作。** 响应式的 `keybinds` 和 `rightClickAction` 属性更新视图并保留会话。动作使用 Ghostty 的名称，例如 `increase_font_size`；右键策略为 `context-menu`、`paste`、`copy`、`copy-or-paste` 和 `ignore`。`menuClass`、`menuStyle`、`menuItemClass` 和 `menuItemStyle` 设置菜单样式；样式函数、`MenuItemLeading` 和 `ui/terminal` 仅限 Go。
- **网页。** 从 `nsgo/web` 导入 `Head`，写 `<Head title={title()} description="你保存的笔记" />`，它会更新运行中的文档。需要静态 HTML 预览时，在站点部署中预渲染各个 URL。
- **Web view。** `injectedJavaScriptBeforeContentLoaded` 变化时，同一个 web view 带着新脚本重新加载来源；`injectedJavaScript` 变化时，会像 `userAgent`、`userAgentSuffix` 或 `mobile` 变化时一样换成新的 web view。在 HarmonyOS 上，任一注入脚本变化都会换成新的 web view。
- **音效。** `nsgo/audio` 提供 `supported()` 和 `loadSound(uri)`，签名包需声明 `audio` 权限。音效的 `play({ volume, rate, pan, loop, muted })` 返回播放句柄，有 `setVolume`、`setRate`、`setPan`、`stop` 和响应式的 `ended`。加载被拒绝时以 `Error` 拒绝，`reason` 是音频错误名，`code` 为 `ERR_ACCESS_DENIED`、`ERR_NSH_QUOTA_EXCEEDED` 或 `ERR_FEATURE_UNAVAILABLE_ON_PLATFORM`。
- **释放音效。** 音效只有调用 `close()` 或所在视图移除时才会释放；在沙盒中，每次加载都计入 `Limits.Sounds`（默认 256），直到加载失败或音效关闭。
- **传感器。** `Sensors` 对应 Go 的运动和活动接口，时间单位为毫秒。
- **系统权限。** `nsgo` 的 `Permissions` 导出 `status(permission)`、`request(permission)` 和 `openSettings(permission)`，`nsgo/desktop` 的 `guide(permission, options?)` 返回封装 `desktop.GuidePermission` 的 `{ result, stop() }`。沙盒包需在 `capabilities.permissions` 中声明允许访问的权限键（传感器与通知的 `status`/`request` 仍遵循对应传感器或通知能力）；未授权的权限键会返回 `"unavailable"` 或 `false`。
- **画布。** `ctx.imageSmoothingEnabled = false` 让像素画不做平滑，`drawTintedImage(image, tint, ...args)` 的坐标形式与 `drawImage` 相同。
- **调试。** 在 NSGo 的 DevTools 里，TSX 应用的状态、计算和写入通过打包产物的 source map 以 TSX 代码行命名，在 Apple 平台上，控制台输出和 Go 日志一样写入统一日志。
