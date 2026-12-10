---
title: 组件与模块
description: TSX 中的内置模块、UI 控件、富文本内容、地址路由与平台功能。
group: 编写应用
order: 20
---

TSX 应用以 ES 模块形式导入 NSGo 的基础元素、组件与平台服务。NSGo 指南里为 Go 应用描述的功能，在 TSX 中以同名的小驼峰属性和模块名使用（例如 `HitTestAlpha` 写作 `hitTestAlpha`）。[`examples/gallery`](../../../examples/gallery) 展示了完整的组件集。

## 内置模块

| 模块 | 内容 | 需在 Go 中副作用导入（如需） |
| --- | --- | --- |
| `nsgo` | 响应式原语（`signal`、`memo`、`effect`、`mount`、`context`、`ErrorBoundary`）、宿主元素（`View`、`Text`、`Image`、`ScrollView`、`List`、`Canvas`、`WebView`、`Video`、`Dialog`、`Overlay`）、动画、手势、`Storage`、`Permissions`、`Keyboard`、`UrlScheme`、`host` | 内置 |
| `nsgo/base` | 无样式 `base` 组件、`NavStack`、`NavPage`、`createNavStack`、`AlertDialog`、`ToastManager`、`ToastStack` | 内置（下方带会话的组件按需导入） |
| `nsgo/base/plot` | 声明式图表与标记 | 内置 |
| `nsgo/ui` | 带样式的 NSGo UI 控件（`Button`、`Input`、`Field`、`Tree`、`Toasts` 等） | `_ "github.com/nsgo-dev/nsgo-tsx/pkg/ui"` |
| `nsgo/ui/chat` | 对话记录、轮次、输入栏与 `ConversationState` | `_ "github.com/nsgo-dev/nsgo-tsx/pkg/ui/chat"` |
| `nsgo/mobile` | 移动端专用 API 与组件（`BackHandler` 等） | 内置 |
| `nsgo/desktop` | 桌面端专用 API 与组件（`guide`、菜单、窗口等） | 内置 |
| `nsgo/web` | 网页文档 `<Head>` 组件 | 内置 |
| `nsgo/gamepad` | 游戏手柄（`pads`、`state`、`supported`、`Button`、`Axis`）；签名包需声明 `gamepad` 权限 | 内置 |
| `nsgo/audio` | 音效播放（`supported`、`loadSound`）；签名包需声明 `audio` 权限 | 内置 |
| `nsgo/updater` | 应用更新（`checkForUpdate`、`checkInBackground`、`checkDaily`、`capability`、`status`、`setAutomaticChecks`、`setAutomaticDownloads`、`setChannel`）；沙盒默认不可导入，需在 `Sandbox.Modules` 中放行 | 内置 |
| `nsgo/test` | 无头应用测试（`open`、断言、手动时钟、选择器模拟） | 由 TSX 插件在 `nsgo test` 中提供 |

`nsgo/mobile` 和 `nsgo/desktop` 在所有平台上都可以导入；在不适用的平台上，它们的调用不执行任何操作，组件也不渲染任何内容。

## 按需注册的会话与富文本组件

自带独立会话的较重组件位于单独的 Go 包中，应用只需按需副作用导入：

| Go 导入 | 注册内容 |
| --- | --- |
| `_ "github.com/nsgo-dev/nsgo-tsx/pkg/textview"` | `nsgo/base` 中的 `<TextView>`（配合 `pkg/ui` 提供带样式版本） |
| `_ "github.com/nsgo-dev/nsgo-tsx/pkg/editor"` | `nsgo/base` 中的 `<Editor>` |
| `_ "github.com/nsgo-dev/nsgo-tsx/pkg/diff"` | `nsgo/base` 中的 `<DiffView>`（配合 `pkg/ui` 提供带样式版本） |
| `_ "github.com/nsgo-dev/nsgo-tsx/pkg/richeditor"` | `nsgo/base` 中的 `<RichEditor>`、会话、命令与扩展 |
| `_ "github.com/nsgo-dev/nsgo-tsx/pkg/ui/richeditor"` | `nsgo/ui` 中带样式的 `<RichEditor>` |
| `_ "github.com/nsgo-dev/nsgo-tsx/pkg/terminal"` | `nsgo/base` 中的 `<Terminal>` |

要使用 Mermaid 图表和排版公式，在 Go 宿主中副作用导入 `github.com/nsgo-dev/nsgo-rich/tsx`，它会把 `Diagram` 和 `Formula` 都注册到 `nsgo-rich` 模块（也可只导入 `github.com/nsgo-dev/nsgo-rich/diagram/tsx` 注册 `Diagram`，或 `github.com/nsgo-dev/nsgo-rich/formula/tsx` 注册 `Formula`）。在 `TextView` 的 `plugins` 和 `Sandbox.Modules` 中的用法见 [NSGo Rich](https://github.com/nsgo-dev/nsgo-rich)。

## 应用地址

`nsgo` 导出的 `UrlScheme` 用于读取与更新当前应用地址：

- `UrlScheme.url()` 读取当前跟踪的应用地址。
- `UrlScheme.setUrl(url, { history: "push" })` 推入一条新的地址记录；省略选项时替换当前记录。
- `UrlScheme.on("change", fn)` 监听浏览器后退、前进和 hash 变化，并返回取消订阅函数。

路由、同源校验与深链接托管见 NSGo 指南的[应用地址](https://nsgo.dev/zh/docs/addresses/)。

## 平台功能

TSX 与 Go API 存在差异之处：

- **终端。** 副作用导入 `github.com/nsgo-dev/nsgo-tsx/pkg/terminal` 将 `<Terminal>` 注册到 `nsgo/base`。外观属性（`cursorBlink`、`minimumContrast`、`paddingColor` 取 `background`/`extend`/`extend-always`、`mouseReporting` 默认 `true`、`mouseScrollPrecision`、`mouseScrollDiscrete`）变化时会话继续运行。
- **终端动作。** 响应式的 `keybinds`（使用 Ghostty 动作名，如 `increase_font_size`）和 `rightClickAction`（`context-menu`、`paste`、`copy`、`copy-or-paste`、`ignore`）在保留会话的前提下更新视图。`menuClass`、`menuStyle`、`menuItemClass` 和 `menuItemStyle` 控制菜单样式；样式函数、`MenuItemLeading` 和 `ui/terminal` 仅限 Go。
- **网页。** 从 `nsgo/web` 导入 `Head`，写 `<Head title={title()} description="你保存的笔记" />` 更新运行中的文档。需要静态 HTML 预览时，在站点部署阶段预渲染各个 URL。
- **Web view。** `injectedJavaScriptBeforeContentLoaded` 变化时，同一个 web view 会带着新脚本重新加载来源；`injectedJavaScript`、`userAgent`、`userAgentSuffix` 或 `mobile` 变化时会创建新的 web view。在 HarmonyOS 上，任一注入脚本变化都会创建新的 web view。
- **音效。** `nsgo/audio` 提供 `supported()` 和 `loadSound(uri)`（签名包需声明 `audio` 权限）。`sound.play({ volume, rate, pan, loop, muted })` 返回播放句柄，支持 `setVolume`、`setRate`、`setPan`、`stop` 和响应式的 `ended`。加载被拒时以 `Error` 拒绝，附带 `reason` 和 `code`（`ERR_ACCESS_DENIED`、`ERR_NSH_QUOTA_EXCEEDED` 或 `ERR_FEATURE_UNAVAILABLE_ON_PLATFORM`）。音效在调用 `close()` 或所在视图移除时释放；在沙盒中，每次加载计入 `Limits.Sounds`（默认 256）直到失败或关闭。
- **传感器。** `Sensors` 对应 Go 的运动和活动方法，时间单位为毫秒。
- **系统权限。** `nsgo` 的 `Permissions` 导出 `status(permission)`、`request(permission)` 和 `openSettings(permission)`；`nsgo/desktop` 的 `guide(permission, options?)` 返回封装 `desktop.GuidePermission` 的 `{ result, stop() }`。沙盒包必须在 `capabilities.permissions` 中声明要访问的权限键（传感器和通知的 `status`/`request` 仍遵循对应传感器或通知能力）；未授权的权限键返回 `"unavailable"` 或 `false`。
- **画布。** `ctx.imageSmoothingEnabled = false` 让像素画不做平滑，`drawTintedImage(image, tint, ...args)` 支持与 `drawImage` 相同的坐标重载。
- **调试。** 通过打包产物的 source map，NSGo DevTools 会以 `.tsx` 代码行命名 TSX 的状态、计算和写入。在 Apple 平台上，`console` 输出与 Go 日志一起写入系统统一日志。
