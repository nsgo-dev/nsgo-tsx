---
title: Testing
description: Run *.test.tsx suites with nsgo test, control the manual clock, mock the camera and script apps from stdin.
group: Building apps
order: 30
---

Once an app enables the [TSX plugin](plugin.md) in `nsgo.yaml`, `go tool nsgo test` runs its `*.test.tsx` files alongside its Go tests. Run `go tool nsgo test` from the app's directory so the tool finds `nsgo.yaml`.

## Write a TSX test

Import `open` and test helpers from `nsgo/test`:

```tsx
import { open, test } from "nsgo/test";

test("increments counter on press", async () => {
  const app = await open("App.tsx");
  await app.press("Pressed 0 times");
  await app.waitFor("Pressed 1 time");
});
```

Without a manual clock, a headless app advances time a frame at a time while `waitFor` and `waitUntil` wait, matching device behavior.

## Manual clock and system time

Pass `clock: {}` to `open` to run the app on a manual clock controlled through `app.clock`:

```tsx
const app = await open("App.tsx", {
  clock: { time: Date.parse("2026-01-01T00:00:00Z") },
});

app.clock.runFor(500);          // advance 500 ms one frame at a time (like app.wait(500))
app.clock.fastForward(60_000);  // jump ahead 60 seconds
app.clock.setSystemTime(Date.parse("2026-01-02T00:00:00Z"));
```

- `app.clock.runFor(ms)` steps frame by frame, like `nsgotest`'s `Advance`.
- `app.clock.fastForward(ms)` jumps directly ahead, like `FastForward`.
- `clock: { time }` (a `Date` or Unix timestamp in milliseconds) sets the initial value read by `Date.now()` and `new Date()`, and `app.clock.setSystemTime(time)` updates it later; neither fires timers.

## Mock the camera and pickers

Pass `camera: true` to `open` so `Picker.canTakePhoto()` resolves to `true`:

```tsx
const app = await open("App.tsx", { camera: true });

app.onPick(() => ({ path: "/tmp/photo.jpg", name: "photo.jpg", mime: "image/jpeg" }));
```

- `Picker.takePhoto()` records an entry in `app.picks()` with `camera: true` and invokes `app.onPick`.
- Return a `PickFile` or `PickFile[]` to resolve the photo, `null` or `[]` to cancel, or throw an error to reject `Picker.takePhoto()`.
- Without `camera: true`, `Picker.canTakePhoto()` resolves to `false` and `Picker.takePhoto()` rejects.

## Script an app from standard input

You can drive a TSX app without creating a test file by passing its entry and piping the body of a test (with `app` bound to the opened app) on standard input:

```sh
go tool nsgo test App.tsx < steps.ts
```

## More testing topics

See [NSGo's testing guide](https://nsgo.dev/docs/testing/) for running tests on native platforms and simulators, controlling time in Go, and writing Go tests with `nsgotest`.
