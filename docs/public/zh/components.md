---
title: 组件与模块
description: 内置 TSX 模块、样式化 UI 控件、多页导航、可选富内容组件与平台行为差异。
group: 编写应用
order: 20
---

TSX 应用通过 ES 模块导入 NSGo 的基础原语、组件与平台服务。Go 侧的属性与方法名在 TSX 中均转为小驼峰（例如 `HitTestAlpha` 对应 `hitTestAlpha`）。完整控件演示见 [`examples/gallery`](../../../examples/gallery)。

## 使用样式化 UI 组件

在 Go 中按副作用导入 `github.com/nsgo-dev/nsgo-tsx/pkg/ui`，即可在 TSX 中从 `nsgo/ui` 导入样式化控件：

```go
import _ "github.com/nsgo-dev/nsgo-tsx/pkg/ui"
```

```tsx
import { signal, View } from "nsgo";
import { Button, Input } from "nsgo/ui";

function SignIn() {
  const email = signal("");
  return (
    <View class="gap-3 p-6">
      <Input value={email()} onChange={({ value }) => email.set(value)} placeholder="you@example.com" />
      <Button text="Continue" onPress={() => console.log(email())} />
    </View>
  );
}
```

## 多页导航

使用 `nsgo/base` 中的 `createNavStack`、`NavStack` 与 `NavPage` 实现入栈/出栈导航：

```tsx
import { Text, View } from "nsgo";
import { createNavStack, NavPage, NavStack } from "nsgo/base";
import { Button, NavHeader } from "nsgo/ui";

type Route = "home" | "details";

function App() {
  const nav = createNavStack<Route>(["home"]);

  return (
    <NavStack state={nav}>
      {(route) =>
        route === "home" ? (
          <NavPage title="Home" header={<NavHeader title="Home" />}>
            <View class="p-6">
              <Button text="Open details" onPress={() => nav.push("details")} />
            </View>
          </NavPage>
        ) : (
          <NavPage title="Details" header={<NavHeader title="Details" onBack={() => nav.pop()} />}>
            <View class="p-6">
              <Text>Detail screen</Text>
            </View>
          </NavPage>
        )
      }
    </NavStack>
  );
}
```

## 分栏、菜单与面板

```tsx
import { signal, Text } from "nsgo";
import { MenuButton, type SheetDetent } from "nsgo/base";
import { Sheet, SplitView } from "nsgo/ui";

function Mail() {
  const columns = signal<"all" | "doubleColumn" | "detailOnly">("all");
  const filters = signal(false);
  const detent = signal<SheetDetent>("medium");
  return (
    <>
      <SplitView
        visibility={columns()}
        onVisibilityChange={(e) => columns.set(e.visibility)}
        compactWidth={600}
        sidebarWidth={{ ideal: 240, max: 320 }}
        sidebar={<Folders />}
        content={<Messages onOpen={() => columns.set("detailOnly")} />}
        detail={<Message />}
      />
      <MenuButton items={[{ label: "Filter…", onSelect: () => filters.set(true) }, { type: "separator" }, { label: "Archive", onSelect: archive }]}>
        <Text>More</Text>
      </MenuButton>
      <Sheet open={filters()} onOpenChange={(e) => filters.set(e.open)} detents={[240, "medium", "large"]} detent={detent()} onDetentChange={(e) => detent.set(e.detent)} grabber>
        <Filters />
      </Sheet>
    </>
  );
}
```

- `<SplitView>` 显示两栏，设了 `content` 则显示三栏，用户可以在 `sidebarWidth` 和 `contentWidth` 的范围内调整宽度；窗口窄于 `compactWidth` 时，只显示 `visibility` 所显示的第一栏。
- `<MenuButton>` 在按钮下方打开系统菜单，菜单项的写法与 `Menu.popup` 相同。Web 上没有系统菜单，请改用 `<Menu>`。沙盒只有在 `Sandbox.Modules` 列出 `nsgo/base.MenuButton` 时才能使用它。
- 底部 `<Sheet>` 设了 `detents` 后会停在这些高度：`"medium"`、`"large"`、以点为单位的高度，或占可用空间比例的 `{ fraction }`。`nsgo/ui` 的 `<Dialog>` 在手机上以面板显示时同样支持。

## 内置模块

| 模块 | 提供内容 | Go 副作用导入 |
| --- | --- | --- |
| `nsgo` | 响应式（`signal`、`computed`、`effect`、`batch`、`untracked`、`cleanup`、`resource`、`context`、`ErrorBoundary`、`mount`）、原语（`View`、`Text`、`Image`、`Scroll`、`List`、`Canvas`、`WebView`、`Video`、`Overlay`、`Shader`）、动画、手势、`Storage`、`Secrets`、`Permissions`、`Keyboard`、`Clipboard`、`Picker`、`UrlScheme`、`MediaSession`、`shadersAvailable`、`host` | 内置 |
| `nsgo/base` | 无样式控件（`Input`、`Dialog`、`List`）、`TitleBar`、`createNavStack`、`NavStack`、`NavPage`、`AlertDialog`、`ToastManager`、`ToastStack` | 内置（下述会话型组件需按需导入） |
| `nsgo/base/plot` | 声明式图表与标记 | 内置 |
| `nsgo/ui` | 样式化 UI 控件（`Button`、`Input`、`Field`、`Tree`、`Toasts`、`NavHeader` 等） | `_ "github.com/nsgo-dev/nsgo-tsx/pkg/ui"` |
| `nsgo/ui/chat` | 聊天记录、对话轮次、输入框与 `ConversationState` | `_ "github.com/nsgo-dev/nsgo-tsx/pkg/ui/chat"` |
| `nsgo/mobile` | 移动端 API 与组件（`BackHandler` 等） | 内置 |
| `nsgo/desktop` | 桌面端 API（`Window`、`currentWindow`、`Menu`、`Tray`、`Application`、`titleBar`、`displays`、`guide`、`FileDialog`、`openPath`、`revealPath` 等） | 内置 |
| `nsgo/web` | Web 文档 `<Head>` 组件 | 内置 |
| `nsgo/gamepad` | 游戏手柄（`supported`、`pads`、`state`、`Button`、`Axis`）；沙盒中需 `gamepad` 权限 | 内置 |
| `nsgo/audio` | 音效播放（`supported`、`loadSound`）；沙盒中需 `audio` 权限 | 内置 |
| `nsgo/updater` | 应用更新（`checkForUpdate`、`checkInBackground`、`checkDaily`、`status` 等）；沙盒中默认隐藏，需在 `Sandbox.Modules` 中显式放行 | 内置 |
| `nsgo/i18n` | 应用文案，来自其 `locales/` 文件（`t`、`setLocale`、`language`、`availableLocales`、`addTranslations`）；见[本地化](localization.md) | 内置 |
| `nsgo/test` | 无头测试（`open`、`test`、`expect`、手动时钟、选择器模拟） | 在 `nsgo test` 中自动启用 |

`nsgo/mobile` 与 `nsgo/desktop` 可在所有平台安全导入；在不适用的平台上，调用为空操作，组件不渲染任何内容；[文件对话框与本地路径](#打开与保存文件)除外，它们会被拒绝。

## 可选会话型与富内容组件

自带会话状态的重量级组件放在独立 Go 包中，避免未使用的应用引入多余体积：

| Go 副作用导入 | 注册内容 |
| --- | --- |
| `_ "github.com/nsgo-dev/nsgo-tsx/pkg/textview"` | 在 `nsgo/base` 注册 `<TextView>`（同时导入 `pkg/ui` 时附带样式版） |
| `_ "github.com/nsgo-dev/nsgo-tsx/pkg/editor"` | 在 `nsgo/base` 注册 `<Editor>` |
| `_ "github.com/nsgo-dev/nsgo-tsx/pkg/diff"` | 在 `nsgo/base` 注册 `<DiffView>`（同时导入 `pkg/ui` 时附带样式版） |
| `_ "github.com/nsgo-dev/nsgo-tsx/pkg/richeditor"` | 在 `nsgo/base` 注册 `<RichEditor>`、会话、命令与扩展 |
| `_ "github.com/nsgo-dev/nsgo-tsx/pkg/ui/richeditor"` | 在 `nsgo/ui` 注册样式化 `<RichEditor>` |
| `_ "github.com/nsgo-dev/nsgo-tsx/pkg/terminal"` | 在 `nsgo/base` 注册 `<Terminal>` |

如需渲染 Mermaid 图表与数学公式，在 Go 宿主中按副作用导入 `github.com/nsgo-dev/nsgo-rich/tsx`，即可向 `nsgo-rich` 模块注册 `Diagram` 与 `Formula`（也可单独导入 `.../diagram/tsx` 或 `.../formula/tsx`）。详见 [NSGo Rich](https://github.com/nsgo-dev/nsgo-rich)。

## 从菜单栏运行并自绘标题栏

桌面端应用可以添加托盘图标、响应应用自身的事件，并绘制自己的标题栏：

```tsx
import { Application, Tray } from "nsgo/desktop";
import { TitleBar } from "nsgo/base";
import icon from "./icon.png";

Tray.set({
  icon,
  tooltip: "Nine",
  menu: [{ label: "Open", onSelect: open }, { label: "Quit", role: "quit" }],
  onClick: open,
});
Application.on("reopen", open);

function Bar() {
  return (
    <TitleBar class="h-11 gap-2 bg-white dark:bg-zinc-950">
      <Text class="font-semibold">Nine</Text>
    </TitleBar>
  );
}
```

- `Tray.set(options)` 添加图标，之后的调用会跟随新选项，`Tray.set(null)` 将其移除；`icon` 是导入的图片或内联 SVG 文档。
- `Application.on("reopen", listener)` 在应用运行中再次被打开时调用监听器，并返回停止监听的函数；`Application.quit()` 结束应用。
- `displays()` 以响应式方式返回各显示器信息，`currentWindow()` 是应用自身的窗口，也是 `Window` 作用的窗口；在另一个窗口的视图中调用时也是如此。
- `<TitleBar>` 读取它所在窗口的标题栏区域，因此第二个窗口中的标题栏会避开该窗口的窗口控件。

## 打开与保存文件

桌面端应用用系统对话框取得路径，再交给默认应用或文件管理器：

```tsx
import { FileDialog, revealPath } from "nsgo/desktop";
import { exportReport } from "app/native"; // 应用注册的 Go 函数

async function save() {
  const path = await FileDialog.saveFile({
    fileName: "Report.md",
    filters: [{ name: "Markdown", extensions: ["md"] }],
  });
  if (!path) return;
  await exportReport(path);
  await revealPath(path);
}
```

- `FileDialog.openFile`、`openFolder` 与 `saveFile` 以绝对路径兑现，用户取消时为 `null`；`openFiles` 与 `openFolders` 最多返回 100 个路径，取消时为 `[]`。
- 它们都接受 `title`、`buttonLabel` 与 `directory`（起始文件夹的绝对路径）；`openFile`、`openFiles` 与 `saveFile` 还接受 `filters`，`saveFile` 另接受 `fileName`。打开对话框只有一组文件类型，因此多个过滤器的扩展名会合并提供。
- 对话框不读写任何内容，TSX 也没有文件系统模块：读写该路径由 [Go 函数](go-interop.md#注册-go-函数与静态方法)完成。
- `openPath(path)` 用默认应用打开文件或文件夹，对程序或脚本即是运行它；`revealPath(path)` 在文件管理器中显示它。
- 它们仅适用于 macOS、Windows 与 Linux：其他平台上以 `ERR_FEATURE_UNAVAILABLE_ON_PLATFORM` 拒绝。
- 沙盒需在 `Sandbox.Modules` 中放行 `nsgo/desktop`。`openPath` 与 `revealPath` 可能运行程序，因此放行其他导出不会带出它们：需放行整个模块、`"*"` 或逐个列出。声明了权限时，对话框需要 `picker`，`openPath` 与 `revealPath` 以 `ERR_ACCESS_DENIED` 拒绝。

## 从系统控制播放

`nsgo` 中的 `MediaSession` 把应用正在播放的内容显示在系统媒体控件中（锁屏与控制中心、Android 媒体控件、Windows 与 Linux 的媒体组件、浏览器），并接收其播放、暂停与停止操作，形态与 `navigator.mediaSession` 一致：

```tsx
import { MediaSession } from "nsgo";

MediaSession.metadata = { title: "第 12 集", artist: "Ada", album: "Field Notes" };
MediaSession.playbackState = "playing";
MediaSession.setActionHandler("play", () => {
  player.play(); // 应用自己的播放器
  MediaSession.playbackState = "playing";
});
MediaSession.setActionHandler("pause", () => {
  player.pause();
  MediaSession.playbackState = "paused";
});
```

- `metadata` 是 `{ title, artist?, album? }` 或 `null`；`playbackState` 是 `"playing"`、`"paused"` 或 `"none"`。曲目或状态变化时重新赋值。
- `setActionHandler("play" | "pause" | "stop", handler)` 替换该操作的处理函数；`null` 移除处理函数和对应按钮。耳机的播放/暂停键按 `playbackState` 调用相应的处理函数。
- 有 `metadata` 或 `playbackState` 后控件才出现；`metadata = null` 且 `playbackState = "none"` 时移除。`"none"` 状态下的 `metadata` 显示为已暂停。
- 包写入时需要 `media_session` 权限。沙盒还需在 `Sandbox.Modules` 中列出 `nsgo.MediaSession`，因为媒体控件属于整个应用。Web 上在 iframe 中隔离运行的包没有 `MediaSession`。
- Android 仅在应用可以发送通知时显示媒体通知，且仅在启用 `nsgo.yaml` 的 `android.media_playback` 后才能在后台持续播放。通知中没有停止按钮。耳机按键等媒体按键只会发给播放过声音的应用。
- 系统没有媒体控件时，写入的值只能读回。

## 监听应用地址

`nsgo` 中的 `UrlScheme` 用于读取与更新当前应用地址：

- `UrlScheme.url()` 返回当前跟踪的应用地址。
- `UrlScheme.setUrl(url, { history: "push" })` 推入一条历史记录；省略选项则替换当前记录。
- `UrlScheme.on("change", fn)` 监听浏览器前进、后退与 hash 变化，并返回取消订阅函数。

路由与深链配置见 NSGo 指南的[应用地址](https://nsgo.dev/zh/docs/addresses/)。

## 平台专属行为

| 功能 | TSX 行为说明 |
| --- | --- |
| 终端（Terminal） | 外观属性、`keybinds`（Ghostty 动作名）与 `rightClickAction` 会实时生效且不重启会话；`menuClass` / `menuStyle` 可定制菜单样式。样式函数、`MenuItemLeading` 与 `ui/terminal` 仅限 Go。 |
| Web `<Head>` | 从 `nsgo/web` 导入 `<Head title={title()} description="..." />` 动态更新文档元数据；静态 HTML 预览需在部署时预渲染各 URL。 |
| `<WebView>` 脚本 | 修改 `injectedJavaScriptBeforeContentLoaded` 会在原视图内重新加载；修改 `injectedJavaScript`、`userAgent`、`userAgentSuffix` 或 `mobile` 会重建视图（HarmonyOS 下修改任一脚本都会重建）。 |
| 音频（`nsgo/audio`） | `sound.play({ volume, rate, pan, loop, muted })` 返回带控制方法、`stop` 和响应式 `ended` 的播放句柄。音频在 `close()` 或视图卸载时释放；沙盒中活跃加载数计入 `Limits.Sounds`（默认 256）。 |
| 托盘（`nsgo/desktop`） | 自绘图标会随选项实时更新，`title` 仅在 macOS 上显示在图标旁。Linux 需要 StatusNotifier 宿主（GNOME 需安装 AppIndicator 扩展）。 |
| 媒体控件 | [`MediaSession`](#从系统控制播放) 是系统的媒体控件，本身不播放音频。 |
| 传感器（Sensors） | 镜像 Go 的运动与活动接口，时间间隔单位为毫秒。 |
| 权限（Permissions） | `Permissions`（`status`、`request`、`openSettings`）及 `nsgo/desktop` 的 `guide` 在沙盒中需声明对应的 `capabilities.permissions`；未授权键返回 `"unavailable"` 或 `false`。 |
| 画布（Canvas） | `ctx.imageSmoothingEnabled = false` 可关闭像素平滑；`drawTintedImage(image, tint, ...args)` 接受与 `drawImage` 相同的坐标参数。 |
| 调试 | Source map 会在 NSGo DevTools 中标出 `.tsx` 源码行号；Apple 平台上 `console` 输出会随 Go 日志写入系统统一日志。 |
