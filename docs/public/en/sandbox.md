---
title: Sandbox and limits
description: Capabilities, resource quotas, call budgets, host controls, view confinement and web iframe isolation.
group: Packages and OTA
order: 45
---

All sandbox limits and capability checks are enforced in Go, never in JavaScript. Go code — your host app and its Go components — is trusted native code; only TSX packages are sandboxed.

## Narrow capabilities, modules and storage

Configure `tsx.Sandbox` when constructing a `tsx.View` or calling `tsx.Load`:

| Field | Effect |
| --- | --- |
| `Grant` | Narrows the package's declared capabilities to only what the host also allows |
| `Limits` | Overrides `tsx.DefaultLimits` for time budgets and resource quotas |
| `Modules` | Grants imports beyond default sandbox-safe NSGo modules (e.g. `"myapp"`, `"nsgo/base.Terminal"`, `"nsgo.setColorScheme"`, `"native:MapView"`, or `"*"`) |
| `Host` | The `*core.Host` channel reachable from the package's `host` module |
| `Storage` | Partition name for the package's isolated storage and secrets (defaults to the package's app ID in `tsx.View` / `tsx.Load`) |
| `DisableStorage` | Denies all `Storage` reads and writes (every method throws `tsx: Storage is disabled for this sandbox`) while leaving existing data untouched |

## Resource quotas and call limits

`tsx.DefaultLimits` applies when `Sandbox.Limits` is nil. Setting a budget or quota to `0` disables that limit (a zero `Limits.Storage` leaves no byte quota; use `DisableStorage` to block storage):

| Field | Plugin `limits` key | Default | Scope |
| --- | --- | --- | --- |
| `Load` | `load` | `10s` | Entry module execution budget |
| `Call` | `call` | `2s` | Native JS slice budget (including timers, promise continuations and regexes) |
| `CallTotal` | `call-total` | `0` | Wall-clock deadline per plugin call or sandboxed view event, including wait time |
| `Harden` | — | `true` | Deletes `eval`, blocks `Function` constructors, freezes built-in intrinsics |
| `Nodes` | `nodes` | `200,000` | Maximum live elements; exceeding stops the VM with `ERR_NSH_QUOTA_EXCEEDED` |
| `Timers` | `timers` | `10,000` | Maximum waiting timers and animation frames |
| `Requests` | `requests` | `32` | Maximum concurrent `fetch` requests |
| `Sounds` | `sounds` | `256` | Maximum loading or open `nsgo/audio` sounds |
| `Body` | `body` | `64 MiB` | Maximum request or response body size |
| `Storage` | `storage` | `1 MiB` | Maximum bytes in the package's storage partition |
| `Memory` | `memory` | `64 MiB` | Native retained JS memory above runtime baseline |

Additional native engine safeguards (the web uses the browser's own limits):

- **Call stack depth.** JavaScript calls and nested native built-in calls (getters, `toString`/`valueOf`, regex `exec`, `Reflect.apply`, bound function or proxy chains, and Go value export) nest at most **4,096** deep; deeper recursion throws a catchable `RangeError`.
- **JSON and array depth.** `JSON.stringify` and `JSON.parse` throw a catchable `RangeError` beyond **10,000** nesting levels; array traversal built-ins (`join`, `toString`, `toLocaleString`, `flat`) throw past the call depth limit.
- **Memory quota.** When a native package exceeds `Limits.Memory`, the engine measures memory reachable from the package's globals and host-held references; exceeding the budget stops the VM with `ERR_NSH_QUOTA_EXCEEDED` (`resource: "memory"`). High-allocation built-ins (such as `ArrayBuffer`, typed arrays, `Array`, `slice`, `repeat`, `padStart`/`padEnd`) check size against the remaining budget.
- **Per-call promise ownership.** On native targets, each promise reaction runs under the `Plugin.Call` that registered it. When `Limits.Call` cuts a slice, only the owning call fails with `tsx.ErrBudget` once and drops its remaining timers and reactions, while independent calls keep running.
- **Wall-clock deadline.** `Limits.CallTotal` covers waiting time as well as timers, intervals, frames, promise continuations and host responses started by a call or view event. When `Limits.Load` is zero, the entry module uses `CallTotal`. Use `Plugin.CallWithBudget` and call `budget.Extend(duration)` inside `Scope.Post` before expiration to extend one waiting call.

## Host lifecycle controls and timing

- **Stopping a plugin.** `Plugin.Interrupt` stops a function plugin from any goroutine, drops pending timers and fails active and future calls. `Plugin.Stopped()` and `Plugin.Err()` are safe from any goroutine (`tsx.ErrPluginClosed` on normal close or scope disposal).
- **Stopping a view.** Set `Sandbox.OnViewRuntime` to receive each view's `*tsx.ViewRuntime` on the engine goroutine before the entry module runs. Call `ViewRuntime.Interrupt` from any goroutine to stop work while leaving the last rendered view mounted (`tsx.ErrViewClosed` on normal disposal).
- **Stop and error hooks.** `Sandbox.OnStop` receives the terminal reason once on the engine goroutine for both plugins and views. `Sandbox.OnError` (for function plugins) receives uncaught timer, animation-frame, `queueMicrotask` and `reportError` errors (including native `tsx.ErrBudget` cuts) outside a waiting `Plugin.Call`; ordinary callback errors leave the plugin running so the host can decide when to interrupt.
- **Execution time counters.** `Plugin.JSTime` and `ViewRuntime.JSTime` report cumulative native JS execution time (excluding waits and synchronous Go functions). `ViewRuntime.EngineTime` also includes synchronous Go calls and the view's owned reactive, mounting, commit and layout work. Both are safe to read from any goroutine. On the web, browser turns outside NSGo cannot be measured or preempted, so counters report unavailable and `Interrupt` stops future NSGo callbacks once the host regains control.

## View and focus confinement

A sandboxed `tsx.View` renders in its own clipped container:

- It fills the space its parent gives it and clips its content, including menus, popovers and toasts. Inside a scroll view, wrap it in a view if it should size to its content.
- Keyboard shortcuts, back handlers and navigation stacks take effect only while keyboard focus is inside the sandboxed view.
- Programmatic focus changes (`focus()`, `autoFocus`, `Keyboard.dismiss`, `setAccessibilityFocus`) and platform-presented dialogs, alerts, context menus and announcements only activate while focus is already inside the view or in response to a user press in it. Back closes a dialog shown by the package even if the package does not remove it.

## Web isolation

On the web, `tsx.View`, `tsx.Load` and any `tsx.Sandboxed` with `Capabilities`, `Grant` or `DisableStorage` run inside an opaque-origin `<iframe sandbox="allow-scripts">` with a strict `Content-Security-Policy` (`connect-src 'none'`) and talk to Go over a private `MessagePort` bridge. Package code cannot reach the page's `XMLHttpRequest`, `WebSocket`, clipboard, `localStorage`, cookies, trust store or `window`.

- On JS hosts without DOM iframes, sandboxed execution fails with `tsx.ErrUnisolated`.
- Set `Sandbox.WebUnisolated: true` only when intentionally running a trusted package in the page's own origin; it does not re-enable disabled NSGo `Storage` or protect the page's storage.
