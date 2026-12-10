---
title: 测试
description: 使用 nsgo test 运行 *.test.tsx 测试套件、控制手动时钟、模拟相机以及从标准输入脚本驱动应用。
group: 编写应用
order: 30
---

应用在 `nsgo.yaml` 中启用 [TSX 插件](plugin.md)后，`go tool nsgo test` 会将 `*.test.tsx` 文件与 Go 测试一同运行。请在包含 `nsgo.yaml` 的应用目录下执行 `go tool nsgo test`。

## 编写 TSX 测试

从 `nsgo/test` 导入 `open` 与测试辅助函数：

```tsx
import { open, test } from "nsgo/test";

test("increments counter on press", async () => {
  const app = await open("App.tsx");
  await app.press("Pressed 0 times");
  await app.waitFor("Pressed 1 time");
});
```

不传手动时钟时，无头应用在 `waitFor` 和 `waitUntil` 等待期间会自动逐帧推进时间，与真机行为一致。

## 手动时钟与系统时间

向 `open` 传入 `clock: {}` 让应用运行在手动时钟上，通过 `app.clock` 控制时间：

```tsx
const app = await open("App.tsx", {
  clock: { time: Date.parse("2026-01-01T00:00:00Z") },
});

app.clock.runFor(500);          // 逐帧推进 500 ms（等同于 app.wait(500)）
app.clock.fastForward(60_000);  // 直接快进 60 秒
app.clock.setSystemTime(Date.parse("2026-01-02T00:00:00Z"));
```

- `app.clock.runFor(ms)` 逐帧推进，对应 `nsgotest` 的 `Advance`。
- `app.clock.fastForward(ms)` 直接向前跳转，对应 `FastForward`。
- `clock: { time }`（`Date` 对象或自 1970 年起的毫秒时间戳）设置 `Date.now()` 与 `new Date()` 的初始时间，`app.clock.setSystemTime(time)` 随后修改系统时间；两者都不会触发计时器。

## 模拟相机与选择器

向 `open` 传入 `camera: true` 使测试环境拥有相机，`Picker.canTakePhoto()` 将解析为 `true`：

```tsx
const app = await open("App.tsx", { camera: true });

app.onPick(() => ({ path: "/tmp/photo.jpg", name: "photo.jpg", mime: "image/jpeg" }));
```

- `Picker.takePhoto()` 会向 `app.picks()` 记录一条带 `camera: true` 的条目，并调用 `app.onPick`。
- 返回 `PickFile` 或 `PickFile[]` 作为拍下的照片，返回 `null` 或 `[]` 表示取消，抛出错误则让 `Picker.takePhoto()` 拒绝。
- 不传 `camera: true` 时，`Picker.canTakePhoto()` 解析为 `false`，`Picker.takePhoto()` 会拒绝。

## 从标准输入脚本驱动应用

无需编写测试文件，直接传入入口并通过标准输入提供测试函数体（其中 `app` 绑定为已打开的应用）即可驱动应用：

```sh
go tool nsgo test App.tsx < steps.ts
```

## 更多测试主题

在真机或模拟器上运行测试、在 Go 中控制时间以及使用 `nsgotest` 编写 Go 测试，见 NSGo 的[测试指南](https://nsgo.dev/zh/docs/testing/)。
