---
title: Sandbox and limits
description: Capabilities, resource quotas, call budgets, host controls, view confinement and web iframe isolation.
group: Packages and OTA
order: 45
---

Sandbox rules and quotas are enforced in Go, never in JavaScript. Host Go code and Go components are trusted native code; only TSX packages run in a sandbox.

## Configure `tsx.Sandbox`

Pass a `tsx.Sandbox` to `tsx.View` or `tsx.Load` to narrow what a package can reach:

| Field | Effect |
| --- | --- |
| `Grant` | Narrows the package's declared capabilities to what the host also allows |
| `Limits` | Overrides `tsx.DefaultLimits` for time budgets and resource quotas |
| `Modules` | Adds imports beyond sandbox-safe defaults (e.g. `"myapp"`, `"nsgo/base.Terminal"`, `"nsgo.setColorScheme"`, `"native:MapView"`, `"*"`) |
| `Host` | `*core.Host` channel exposed through the package's `host` module |
| `Storage` | Partition name for isolated `Storage` and `Secrets` (defaults to the package's app ID) |
| `DisableStorage` | Denies all `Storage` calls with `tsx: Storage is disabled for this sandbox` while preserving existing data |

## Resource quotas and call budgets

`tsx.DefaultLimits` applies when `Sandbox.Limits` is nil. Setting any numeric limit to `0` disables that limit (use `DisableStorage` to block storage rather than `Storage: 0`):

| Field | Plugin `limits` key | Default | Scope |
| --- | --- | --- | --- |
| `Load` | `load` | `10s` | Entry module execution budget |
| `Call` | `call` | `2s` | Native JS slice budget (including timers, promises, regexes and the accessors the host reads) |
| `CallTotal` | `call-total` | `0` | Wall-clock deadline per plugin call or view event, including waits |
| `Harden` | — | `true` | Removes `eval`, blocks `Function` constructors, freezes intrinsics |
| `Nodes` | `nodes` | `200,000` | Max live elements; exceeding stops the VM with `ERR_NSH_QUOTA_EXCEEDED` |
| `Timers` | `timers` | `10,000` | Max pending timers and animation frames |
| `Requests` | `requests` | `32` | Max concurrent `fetch` requests |
| `Sounds` | `sounds` | `256` | Max loading or open `nsgo/audio` sounds |
| `Body` | `body` | `64 MiB` | Max request or response body size |
| `Storage` | `storage` | `1 MiB` | Max bytes in the package's storage partition |
| `Memory` | `memory` | `64 MiB` | Native retained JS memory above runtime baseline |

### Native engine safeguards

On native targets (the web uses the browser's own limits):

- **Stack and JSON depth.** JS and nested native calls cap at **4,096** frames; `JSON.stringify` / `JSON.parse` cap at **10,000** levels. Exceeding either throws a catchable `RangeError`.
- **Memory quota.** Exceeding `Limits.Memory` measures reachable memory and stops the VM with `ERR_NSH_QUOTA_EXCEEDED` (`resource: "memory"`). High-allocation built-ins check size against the remaining budget. A value too large for the host to take, or an array whose `length` is far past the elements it has, fails with a `RangeError` instead.
- **Isolated call budgets.** Each promise reaction runs under the `Plugin.Call` that registered it. When `Limits.Call` cuts a slice, only that call fails with `tsx.ErrBudget` while independent calls keep running.
- **Wall-clock deadline.** `Limits.CallTotal` bounds a call or view event including waits and follow-up timers. Use `Plugin.CallWithBudget` and call `budget.Extend(duration)` inside `Scope.Post` to grant more time to one waiting call.

## Stop, observe and time a runtime

Hosts can interrupt runaway packages, catch background errors and measure execution time:

- **Stop a function plugin.** Call `Plugin.Interrupt` from any goroutine to halt execution, drop timers and fail active or future calls. `Plugin.Stopped()` and `Plugin.Err()` are goroutine-safe (`tsx.ErrPluginClosed` on normal close).
- **Stop a view.** Set `Sandbox.OnViewRuntime` to receive `*tsx.ViewRuntime` before the entry runs. `ViewRuntime.Interrupt` stops work from any goroutine while leaving the last rendered frame mounted (`tsx.ErrViewClosed` on normal disposal).
- **Observe stops and errors.** `Sandbox.OnStop` reports the terminal reason once on the engine goroutine. `Sandbox.OnError` (function plugins) receives uncaught timer, microtask and `reportError` errors outside `Plugin.Call`, leaving the plugin running until you interrupt it.
- **Measure CPU time.** `Plugin.JSTime` and `ViewRuntime.JSTime` report cumulative native JS time; `ViewRuntime.EngineTime` also includes synchronous Go calls and the view's reactive, mount and layout work. Both are goroutine-safe (unavailable on the web, where `Interrupt` cooperatively drops future NSGo callbacks).

## View and focus confinement

A sandboxed `tsx.View` renders inside a clipped container:

- It fills the space its parent gives it and clips its content, including menus, popovers and toasts. Wrap it in a view inside a scroll container to let it size to its content.
- Keyboard shortcuts, back handlers and navigation stacks only trigger while keyboard focus is inside the view.
- Programmatic focus changes (`focus()`, `autoFocus`, `Keyboard.dismiss`, `setAccessibilityFocus`) and dialogs, alerts, context menus or announcements only activate while focus is in the view or in response to a user press inside it. Pressing back always closes a package's dialog.

## Web isolation

On the web, `tsx.View`, `tsx.Load` and `tsx.Sandboxed` (with `Capabilities`, `Grant` or `DisableStorage`) run inside an opaque-origin `<iframe sandbox="allow-scripts">` with `Content-Security-Policy: connect-src 'none'` over a private `MessagePort` bridge. Package code cannot touch the page's `XMLHttpRequest`, `WebSocket`, clipboard, `localStorage`, cookies, trust store or `window`.

- On JS hosts without DOM iframes, sandboxed execution fails with `tsx.ErrUnisolated`.
- Set `Sandbox.WebUnisolated: true` only to opt into running a trusted package in the page's own origin; it does not re-enable disabled NSGo `Storage` or protect the page's storage.
