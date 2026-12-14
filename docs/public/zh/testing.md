---
title: 测试
description: 使用 nsgo test 运行 *.test.tsx 测试套件、控制手动时钟、模拟相机以及从标准输入脚本驱动应用。
group: 编写应用
order: 30
---

在 `nsgo.yaml` 启用 [TSX 插件](plugin.md)后，`go tool nsgo test` 会将 `*.test.tsx` 与 Go 测试一并运行。请始终在包含 `nsgo.yaml` 的应用目录中执行该命令。

## 编写 TSX 测试

从 `nsgo/test` 导入 `expect`、`open` 与 `test`：

```tsx
import { expect, open, test } from "nsgo/test";

test("counts presses", async () => {
  const app = await open("App.tsx");
  const before = app.value("id:presses");
  await app.press("role:button[Press me]");
  expect(app.value("id:presses")).not.toBe(before);
});
```

- 可通过 `testID`（`id:presses`）、无障碍角色与标签（`role:button[Press me]`）或可见文本定位元素。
- 测试文件运行在完整的 TSX 运行时中，拥有 NSGo 模块（`nsgo`、`nsgo/base`、`nsgo/ui`）、已注册的 Go 模块、导入的资源以及与应用相同的 Web API（`new URL(...)`、`URLSearchParams`、`TextEncoder`），因此可以直接导入并测试应用自身的模块，并可与 `open(...)` 配合使用。其 `fetch` 会在本地响应 `data:` 与已注册的 `asset:` URL，对其余网络请求以 `TypeError` 拒绝。
- `toMatchObject` 深层比对期望对象的键，数组逐个元素且全部比对，值上存在但为 `undefined` 的键也算匹配；`Date`、`Map`、`Set` 与 `Error` 只与同类匹配。`rejects` 与 `resolves` 以同样方式检查 promise 的值。`toEqual` 要求全部键都一致。
- 未开启手动时钟时，`waitFor` 与 `waitUntil` 会逐帧推进时间，与真机行为一致。

## 使用手动时钟控制时间

向 `open` 传入 `clock: {}`，即可通过 `app.clock` 确定性地控制定时器与 `Date.now()`：

```tsx
const app = await open("App.tsx", {
  clock: { time: Date.parse("2026-01-01T00:00:00Z") },
});

app.clock.runFor(500);          // 逐帧推进 500 毫秒
app.clock.fastForward(60_000);  // 直接快进 60 秒
app.clock.setSystemTime(Date.parse("2026-01-02T00:00:00Z"));
```

- `runFor(ms)` 逐帧推进，等价于 `app.wait(ms)` 及 Go 中的 `Advance`。
- `fastForward(ms)` 直接快进，等价于 Go 中的 `FastForward`。
- `clock: { time }` 与 `setSystemTime(time)` 接受 `Date` 或 Unix 毫秒时间戳，仅修改 `Date.now()` / `new Date()`，不触发定时器。

## 模拟相机与选择器

向 `open` 传入 `camera: true` 让 `Picker.canTakePhoto()` 返回 `true`，并用 `app.onPick` 拦截选择结果：

```tsx
const app = await open("App.tsx", { camera: true });

app.onPick(() => ({
  path: "/tmp/photo.jpg",
  name: "photo.jpg",
  mime: "image/jpeg",
}));
```

- `Picker.takePhoto()` 会在 `app.picks()` 中记录一条带 `camera: true` 的调用，并回调 `app.onPick`。
- 返回 `PickFile` 或 `PickFile[]` 表示选择成功，返回 `null` 或 `[]` 表示取消，抛出异常则使 `Picker.takePhoto()` 拒绝。
- 未设置 `camera: true` 时，`Picker.canTakePhoto()` 返回 `false`，`Picker.takePhoto()` 会直接拒绝。

## 从标准输入脚本驱动应用

无需新建测试文件，直接将测试步骤（上下文已预绑定 `app`）通过标准输入管道传给 `nsgo test`：

```sh
go tool nsgo test App.tsx < steps.ts
```

在原生目标和模拟器上运行测试，或使用 `nsgotest` 编写 Go 测试，请参阅 [NSGo 测试指南](https://nsgo.dev/zh/docs/testing/)。
