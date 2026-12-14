---
title: Testing
description: Run *.test.tsx suites with nsgo test, control the manual clock, mock the camera and script apps from stdin.
group: Building apps
order: 30
---

Once `nsgo.yaml` enables the [TSX plugin](plugin.md), `go tool nsgo test` runs `*.test.tsx` files alongside Go tests. Always run it from the app directory containing `nsgo.yaml`.

## Write a TSX test

Import `expect`, `open` and `test` from `nsgo/test`:

```tsx
import { expect, open, test } from "nsgo/test";

test("counts presses", async () => {
  const app = await open("App.tsx");
  const before = app.value("id:presses");
  await app.press("role:button[Press me]");
  expect(app.value("id:presses")).not.toBe(before);
});
```

- Target elements by `testID` (`id:presses`), accessibility role and label (`role:button[Press me]`), or visible text.
- A test file runs in a TSX runtime with NSGo's modules (`nsgo`, `nsgo/base`, `nsgo/ui`), registered Go modules, imported assets and the web APIs (`new URL(...)`, `URLSearchParams`, `TextEncoder`), so it can import and test the app's own modules directly alongside `open(...)`. Its `fetch` answers `data:` and registered `asset:` URLs locally and rejects network requests with a `TypeError`.
- `toMatchObject` matches the expected object's keys deep, an array item by item, all of them, and a key the value holds as `undefined` counts; a `Date`, a `Map`, a `Set` and an `Error` match one of their own class. `rejects` and `resolves` check a promise's value the same way. `toEqual` needs every key.
- Without a manual clock, `waitFor` and `waitUntil` advance time frame by frame, matching device behavior.

## Control time with a manual clock

Pass `clock: {}` to `open` to control timers and `Date.now()` deterministically through `app.clock`:

```tsx
const app = await open("App.tsx", {
  clock: { time: Date.parse("2026-01-01T00:00:00Z") },
});

app.clock.runFor(500);          // step 500 ms one frame at a time
app.clock.fastForward(60_000);  // jump ahead 60 seconds
app.clock.setSystemTime(Date.parse("2026-01-02T00:00:00Z"));
```

- `runFor(ms)` steps frame by frame, like `app.wait(ms)` and Go's `Advance`.
- `fastForward(ms)` jumps directly ahead, like Go's `FastForward`.
- `clock: { time }` and `setSystemTime(time)` accept a `Date` or Unix milliseconds and update `Date.now()` / `new Date()` without firing timers.

## Mock the camera and pickers

Pass `camera: true` to `open` so `Picker.canTakePhoto()` resolves to `true`, and handle picks with `app.onPick`:

```tsx
const app = await open("App.tsx", { camera: true });

app.onPick(() => ({
  path: "/tmp/photo.jpg",
  name: "photo.jpg",
  mime: "image/jpeg",
}));
```

- `Picker.takePhoto()` records an entry in `app.picks()` with `camera: true` and calls `app.onPick`.
- Return a `PickFile` or `PickFile[]` to resolve, `null` or `[]` to cancel, or throw an error to reject.
- Without `camera: true`, `Picker.canTakePhoto()` resolves to `false` and `Picker.takePhoto()` rejects.

## Script an app from standard input

Drive an app without creating a test file by piping test steps (with `app` pre-bound) to `nsgo test`:

```sh
go tool nsgo test App.tsx < steps.ts
```

See [NSGo's testing guide](https://nsgo.dev/docs/testing/) for running tests on native targets and simulators, or writing Go tests with `nsgotest`.
