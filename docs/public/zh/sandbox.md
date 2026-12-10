---
title: 沙盒与限额
description: 权限收窄、资源配额、调用预算、宿主控制、视图隔离与 Web iframe 隔离。
group: 签名包与 OTA
order: 45
---

所有沙盒限额与权限校验都在 Go 侧强制执行，绝不依赖 JavaScript。Go 代码（宿主应用及其 Go 组件）属于受信任的原生代码，只有 TSX 包运行在沙盒中。

## 收窄权限、模块与存储

在创建 `tsx.View` 或调用 `tsx.Load` 时配置 `tsx.Sandbox`：

| 字段 | 作用 |
| --- | --- |
| `Grant` | 将包声明的权限收窄为宿主同样允许的子集 |
| `Limits` | 覆盖 `tsx.DefaultLimits` 的时间预算与资源配额 |
| `Modules` | 额外放行默认沙盒安全模块之外的导入（如 `"myapp"`、`"nsgo/base.Terminal"`、`"nsgo.setColorScheme"`、`"native:MapView"` 或 `"*"`） |
| `Host` | 包通过 `host` 模块可达的 `*core.Host` 通道 |
| `Storage` | 包的独立存储与机密分区名（`tsx.View` / `tsx.Load` 默认使用包的应用 ID） |
| `DisableStorage` | 禁止所有 `Storage` 读写（每个方法都抛出 `tsx: Storage is disabled for this sandbox`），同时保留已有数据 |

## 资源配额与调用限额

当 `Sandbox.Limits` 为 nil 时采用 `tsx.DefaultLimits`。将某项预算或配额设为 `0` 表示不限制（`Limits.Storage` 为 0 表示不限字节数；彻底禁用存储请使用 `DisableStorage`）：

| 字段 | 插件 `limits` 键 | 默认值 | 作用范围 |
| --- | --- | --- | --- |
| `Load` | `load` | `10s` | 入口模块加载预算 |
| `Call` | `call` | `2s` | 原生单段 JS 执行预算（含定时器、Promise 回调与正则） |
| `CallTotal` | `call-total` | `0` | 单次插件调用或沙盒视图事件的挂钟截止时间（含等待时间） |
| `Harden` | — | `true` | 删除 `eval`、禁用 `Function` 构造函数、冻结内置原型 |
| `Nodes` | `nodes` | `200,000` | 最大存活元素数；超出后以 `ERR_NSH_QUOTA_EXCEEDED` 停止 VM |
| `Timers` | `timers` | `10,000` | 最大等待中的定时器与动画帧数 |
| `Requests` | `requests` | `32` | 最大并发 `fetch` 请求数 |
| `Sounds` | `sounds` | `256` | 最大加载中或打开的 `nsgo/audio` 音效数 |
| `Body` | `body` | `64 MiB` | 单次请求或响应体最大字节数 |
| `Storage` | `storage` | `1 MiB` | 包存储分区最大字节数 |
| `Memory` | `memory` | `64 MiB` | 原生端超出运行时基线的 JS 保留内存上限 |

原生引擎的其他防护机制（Web 端使用浏览器自身限制）：

- **调用栈深度。** JS 调用与嵌套原生内置调用（getter、`toString`/`valueOf`、正则 `exec`、`Reflect.apply`、绑定函数或代理链、以及向 Go 导出值）最多嵌套 **4,096** 层，超出后抛出可捕获的 `RangeError`。
- **JSON 与数组深度。** `JSON.stringify` 和 `JSON.parse` 超过 **10,000** 层嵌套时抛出可捕获的 `RangeError`；数组遍历内置方法（`join`、`toString`、`toLocaleString`、`flat`）超过调用深度限制时同样抛出 `RangeError`。
- **内存配额。** 原生包超出 `Limits.Memory` 时，引擎会从包的全局对象和宿主持有的引用出发测量可达内存；仍超出则以 `ERR_NSH_QUOTA_EXCEEDED`（`resource: "memory"`）停止 VM。高分配内置函数（如 `ArrayBuffer`、类型化数组、`Array`、`slice`、`repeat`、`padStart`/`padEnd`）会对照剩余预算检查分配大小。
- **按调用归属的 Promise。** 在原生平台上，每个 Promise 回调都在注册它的那次 `Plugin.Call` 归属下执行。若 `Limits.Call` 切停某段执行，只有拥有该回调的调用返回一次 `tsx.ErrBudget` 并丢弃其剩余定时器与回调，其他独立调用继续正常运行。
- **挂钟截止时间。** `Limits.CallTotal` 包含等待时间，并约束调用或视图事件启动的定时器、interval、动画帧、Promise 回调和宿主应答。`Limits.Load` 为零时，入口模块也受 `CallTotal` 约束。使用 `Plugin.CallWithBudget` 获取预算句柄，在截止前通过 `Scope.Post` 调用 `budget.Extend(duration)` 可仅延长该次调用的期限。

## 宿主生命周期控制与耗时统计

- **停止函数插件。** `Plugin.Interrupt` 可从任意 goroutine 停止插件运行时，丢弃待处理定时器并让当前及后续调用失败。`Plugin.Stopped()` 与 `Plugin.Err()` 可从任意 goroutine 读取（正常关闭或作用域释放返回 `tsx.ErrPluginClosed`）。
- **停止视图。** 设置 `Sandbox.OnViewRuntime` 可在入口模块运行前在引擎 goroutine 上获取 `*tsx.ViewRuntime`。从任意 goroutine 调用 `ViewRuntime.Interrupt` 可停止其工作并保留最后渲染的画面（正常释放返回 `tsx.ErrViewClosed`）。
- **停止与错误回调。** `Sandbox.OnStop` 会在引擎 goroutine 上为插件或视图报告一次停止原因。`Sandbox.OnError`（仅函数插件）接收等待中的 `Plugin.Call` 之外，定时器、动画帧、`queueMicrotask` 和 `reportError` 的未捕获错误（含原生 `tsx.ErrBudget`）；普通回调错误不会停止插件，由宿主决定是否熔断中断。
- **执行耗时统计。** `Plugin.JSTime` 与 `ViewRuntime.JSTime` 报告原生运行时累计执行 JS 的时长（不含等待与同步 Go 函数）。`ViewRuntime.EngineTime` 还计入同步 Go 调用以及视图所属的响应式计算、挂载、提交与布局工作。两者均可从任意 goroutine 读取。在 Web 上，NSGo 之外的浏览器 JS 执行无法测量或抢占，计数器返回不可用，`Interrupt` 会在宿主重获控制后停止后续 NSGo 回调。

## 视图与焦点隔离

沙盒中的 `tsx.View` 渲染在自己的裁剪容器内：

- 它填满且不超出父视图分配的空间，并裁剪所有内容（包括菜单、弹出框与提示）。放在滚动视图中时，若需按内容高度展开，请用普通视图包裹它。
- 快捷键、返回处理器与导航栈仅在键盘焦点位于沙盒视图内时生效。
- 程序化焦点操作（`focus()`、`autoFocus`、`Keyboard.dismiss`、`setAccessibilityFocus`）以及平台弹窗、警告框、上下文菜单与读屏播报，仅在焦点已位于视图内或响应用户在视图内的按压时才生效。即使包不移除自己的对话框，返回操作也会关闭它。

## Web 隔离

在 Web 上，`tsx.View`、`tsx.Load` 以及设置了 `Capabilities`、`Grant` 或 `DisableStorage` 的 `tsx.Sandboxed` 会运行在带严格 `Content-Security-Policy`（`connect-src 'none'`）的不透明源 `<iframe sandbox="allow-scripts">` 中，并通过私有 `MessagePort` 与 Go 通信。包代码无法访问页面的 `XMLHttpRequest`、`WebSocket`、剪贴板、`localStorage`、Cookie、信任库或宿主 `window`。

- 在没有 DOM iframe 的 JS 宿主上，沙盒执行会以 `tsx.ErrUnisolated` 拒绝。
- 仅在有意让受信任的包直接运行在页面同源上下文中时才设置 `Sandbox.WebUnisolated: true`；它不会恢复被禁用的 NSGo `Storage`，也不会保护页面自身的存储。
