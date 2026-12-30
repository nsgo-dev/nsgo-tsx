---
title: 沙盒与限额
description: 权限收窄、资源配额、调用预算、宿主控制、视图隔离与 Web iframe 隔离。
group: 签名包与 OTA
order: 45
---

所有沙盒规则与配额均在 Go 侧强制执行，绝不依赖 JavaScript。宿主 Go 代码及其 Go 组件属于受信任的原生代码；只有 TSX 包运行在沙盒中。

## 配置 `tsx.Sandbox`

在构造 `tsx.View` 或调用 `tsx.Load` 时传入 `tsx.Sandbox`，收窄包的访问范围：

| 字段 | 作用 |
| --- | --- |
| `Grant` | 将包声明的权限收窄为宿主同时允许的子集 |
| `Limits` | 覆盖 `tsx.DefaultLimits` 的超时预算与资源配额 |
| `Modules` | 在默认沙盒安全模块之外额外放行导入（如 `"myapp"`、`"nsgo/base.Terminal"`、`"nsgo.setColorScheme"`、`"native:MapView"`、`"*"`） |
| `Host` | 通过包的 `host` 模块暴露的 `*core.Host` 通道 |
| `Storage` | 隔离的 `Storage` 与 `Secrets` 分区名（默认使用包的应用 ID） |
| `DisableStorage` | 拒绝所有 `Storage` 读写并抛出 `tsx: Storage is disabled for this sandbox`，同时保留已有数据 |

## 资源配额与调用预算

`Sandbox.Limits` 为 nil 时采用 `tsx.DefaultLimits`。任意数值限额设为 `0` 即关闭该项限制（禁用存储请使用 `DisableStorage`，而非 `Storage: 0`）：

| 字段 | 插件 `limits` 键 | 默认值 | 作用范围 |
| --- | --- | --- | --- |
| `Load` | `load` | `10s` | 入口模块加载执行预算 |
| `Call` | `call` | `2s` | 原生单次 JS 时间片预算（含定时器、Promise、正则与宿主读取的访问器） |
| `CallTotal` | `call-total` | `0` | 单次插件调用或视图事件的墙钟截止时间（含等待时间） |
| `Harden` | — | `true` | 移除 `eval`、禁止 `Function` 构造器并冻结内置对象 |
| `Nodes` | `nodes` | `200,000` | 最大存活元素数；超限以 `ERR_NSH_QUOTA_EXCEEDED` 终止 VM |
| `Timers` | `timers` | `10,000` | 最大待执行定时器与动画帧数 |
| `Requests` | `requests` | `32` | 最大并发 `fetch` 请求数 |
| `Sounds` | `sounds` | `256` | 最大加载中或打开的 `nsgo/audio` 音频数 |
| `Body` | `body` | `64 MiB` | 单次请求或响应体最大字节数 |
| `Storage` | `storage` | `1 MiB` | 包专属存储分区最大字节数 |
| `Memory` | `memory` | `64 MiB` | 原生 JS 运行时基线之上的存活内存上限 |

### 原生引擎安全限制

仅针对原生目标（Web 端沿用浏览器自身限制）：

- **调用栈与 JSON 深度。** JS 及嵌套原生调用上限为 **4,096** 层；`JSON.stringify` / `JSON.parse` 上限为 **10,000** 层。超限均抛出可捕获的 `RangeError`。
- **内存配额。** 超过 `Limits.Memory` 时会统计可达内存，超出即以 `ERR_NSH_QUOTA_EXCEEDED`（`resource: "memory"`）终止 VM。高分配内置方法会提前按剩余预算校验大小。宿主无法容纳的过大值，或 `length` 远超实际元素数的数组，则以 `RangeError` 失败。
- **按调用隔离预算。** 每条 Promise 回调归属于注册它的 `Plugin.Call`。当 `Limits.Call` 截断时间片时，仅该调用返回 `tsx.ErrBudget`，其他独立调用继续运行。
- **墙钟截止时间。** `Limits.CallTotal` 约束整个调用或视图事件（包含等待与后续定时器）。使用 `Plugin.CallWithBudget` 并在 `Scope.Post` 中调用 `budget.Extend(duration)`，可为单次等待中的调用延长时间。

## 停止、观测与计时

宿主可随时中断失控的包、捕获后台错误并统计执行耗时：

- **停止函数插件。** 可在任意 goroutine 调用 `Plugin.Interrupt` 终止执行、清理定时器并让当前及后续调用失败。`Plugin.Stopped()` 与 `Plugin.Err()` 均并发安全（正常关闭返回 `tsx.ErrPluginClosed`）。
- **停止视图。** 通过 `Sandbox.OnViewRuntime` 在入口执行前获取 `*tsx.ViewRuntime`。在任意 goroutine 调用 `ViewRuntime.Interrupt` 会停止后续工作并保留最后一帧画面（正常销毁返回 `tsx.ErrViewClosed`）。
- **观测停止与错误。** `Sandbox.OnStop` 在引擎 goroutine 上报告一次终止原因。`Sandbox.OnError`（函数插件）接收 `Plugin.Call` 之外未捕获的定时器、微任务与 `reportError` 错误，且不会自动停掉插件，由宿主决定是否中断。
- **统计 CPU 耗时。** `Plugin.JSTime` 与 `ViewRuntime.JSTime` 统计累计原生 JS 耗时；`ViewRuntime.EngineTime` 还包含同步 Go 调用及该视图的响应式、挂载与布局耗时。二者均并发安全（Web 端不可用，`Interrupt` 在宿主夺回控制权后丢弃后续 NSGo 回调）。

## 视图与焦点隔离

沙盒中的 `tsx.View` 渲染在独立裁剪容器内：

- 视图填满父容器分配的空间并裁剪所有溢出内容（含菜单、浮层与 Toast）。放入滚动容器时，请外包一层视图以按内容撑开高度。
- 键盘快捷键、返回键处理器与导航栈仅在键盘焦点位于该视图内时生效。
- 编程式焦点变更（`focus()`、`autoFocus`、`Keyboard.dismiss`、`setAccessibilityFocus`）以及弹窗、警告框、右键菜单和无障碍播报，仅在焦点已在视图内或响应视图内用户点击时生效。按返回键始终会关闭包打开的弹窗。

## Web 隔离

在 Web 端，`tsx.View`、`tsx.Load` 以及带有 `Capabilities`、`Grant` 或 `DisableStorage` 的 `tsx.Sandboxed` 运行在独立不透明源的 `<iframe sandbox="allow-scripts">` 中，启用 `Content-Security-Policy: connect-src 'none'`，并通过私有 `MessagePort` 与 Go 通信。包代码无法访问主页面的 `XMLHttpRequest`、`WebSocket`、剪贴板、`localStorage`、Cookie、信任库或 `window`。

- 在没有 DOM iframe 的 JS 宿主环境中，沙盒执行会返回 `tsx.ErrUnisolated`。
- 仅在明确运行受信任包时才设置 `Sandbox.WebUnisolated: true` 使其运行在页面同源中；该选项不会恢复被禁用的 NSGo `Storage`，也不会保护主页面存储。
