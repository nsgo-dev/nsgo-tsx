---
title: Signed packages
description: Build, sign, verify and run downloadable TSX packages, plugin views, function plugins and extensions.
group: Packages and OTA
order: 40
---

A Go host app can verify and run downloaded TSX — such as independently delivered screens or third-party plugins — inside a [sandbox](sandbox.md). See [`examples/plugins`](../../../examples/plugins) for a complete host that prompts for capabilities, installs packages and runs them.

## Create a standalone plugin package

Scaffold a plugin package without writing Go host code using `#plugin`:

```sh
nsgo init -template github.com/nsgo-dev/nsgo-tsx#plugin myplugin
cd myplugin
go tool nsgo dev
```

The template sets `limits: default` and `capabilities` in `nsgo.yaml`, so `go tool nsgo dev` previews the plugin under the same sandbox a host enforces, while `go tool nsgo tsx publish` compiles `App.tsx` into a signed `.nsgopkg`.

## Declare capabilities

List everything the package may access under `capabilities` in `nsgo.yaml`. Everything else is refused:

```yaml
plugins:
  github.com/nsgo-dev/nsgo-tsx/cmd/nsgo-tsx:
    capabilities:
      network:
        hosts: [api.example.com, "*.cdn.example.com"]
      fs:
        read: ["/path/to/media"]
      open_url: true # or { schemes: [https] }
      host: [search, "player.*"]
      permissions: [camera, microphone]
```

| Key | Grants access to |
| --- | --- |
| `network` | HTTP(S) `fetch` and media/image loads for matching `hosts` |
| `fs` | Local directory roots under `read` for images, videos, audio and menu icons |
| `open_url` | Opening external URLs (`true` or `{ schemes: [...] }`) |
| `host` | Named host handlers reachable through `host.call` / `host.post` |
| `permissions` | System permission keys for `Permissions` and desktop `guide` |
| `webview` | `<WebView>` sources (`{ hosts: [...], input: true, media: [microphone, camera] }`) |
| `clipboard`, `picker`, `speech`, `text_to_speech` | Clipboard, pickers, speech recognition and text-to-speech |
| `status_bar`, `notifications`, `biometrics`, `auth_session` | Status bar, notifications, biometrics and auth sessions |
| `media_session` | Writing `MediaSession`, the system's media controls |
| `sign_in_with_apple`, `purchases`, `secrets` | Sign in with Apple, in-app purchases and partitioned secrets |
| `audio`, `gamepad` | `nsgo/audio` sounds and `nsgo/gamepad` controllers |

## Sign and verify a package

Keep a root key offline and certify release keys with it so you can rotate release keys without updating the host app. Public keys go in flags and code; secret keys stay out of Git and pass via `NSGO_ROOT_KEY` and `NSGO_RELEASE_KEY`:

```sh
nsgo tsx keygen # run once for the root key, once for the release key
NSGO_ROOT_KEY=<root secret> nsgo tsx certify -key <release public> -apps 'com.example.*'
NSGO_RELEASE_KEY=<release secret> nsgo tsx publish -cert release.cert myplugin
nsgo tsx verify -root <root public> myplugin/dist/MyPlugin-1.0.0.nsgopkg
```

- **Custom metadata.** Pass `-extra <file>` to `nsgo tsx publish` (or set `nsgopkg.Contents.Extra`) to sign arbitrary metadata alongside the bundle. `Trust.Verify` returns it unchanged as `p.Extra` so the host can inspect metadata (such as menu items) before executing code.
- **Revocations.** Run `nsgo tsx revoke` to sign a cumulative revocation list of release key IDs and package hashes for `Trust.UpdateRevocations`.

## Verify and render a package view

Embed the root public key in your host app, verify downloaded bytes off the engine goroutine with `nsgopkg.Trust`, and render the package in `tsx.View` inside `core.Catch`:

```go
trust, err := nsgopkg.OpenTrust(filepath.Join(cx.DataDir(), "trust"))
trust.AddRoot(root)

p, err := trust.Verify(data) // refuses tampered, revoked and older builds

channel := core.NewHost()
channel.Handle("search", func(c *core.HostCall) { c.Resolve(results(c.Data)) })

view := tsx.View{Package: p, Sandbox: tsx.Sandbox{Host: channel}}
core.Catch{Try: view.Render, Fallback: failed}
trust.Accept(p) // once verified and running, older builds are refused
```

### Render multiple views from one package

Set `View.Export` to a component exported by the entry module and pass JSON-encodable `View.Props` (copied per view):

- The entry's `mount` call neither renders nor runs when `View.Export` is set.
- Each view runs with its own state under the same capabilities and limits.
- A missing export panics with `tsx.ErrNoViewExport`; a non-function export panics with `tsx.ErrViewExportNotComponent`.

## Run a headless function plugin

On the engine goroutine, load the verified package once under a view's scope `cx`. Pass JSON arguments and a `done func(result any, err error)` callback to `Plugin.Call`.

```go
plugin, err := tsx.Load(cx, p, tsx.Sandbox{Host: channel})
if err != nil {
	return err
}
plugin.Call("transform", []any{input}, done)
```

`tsx.Load` runs the entry module synchronously and returns its errors or `tsx.ErrNoTree` if `cx` has no view tree. `Call` delivers the result or error to `done` on the engine goroutine, waiting for any returned promise to settle.

Disposing `cx` closes the plugin. Use `plugin.Close()` on the engine goroutine to stop it early. Closing fails pending calls, so keep the plugin alive until `done` runs. See [the search example](https://github.com/nsgo-dev/nsgo-tsx/blob/main/examples/plugins/main.go).

## Extend an app with extension packages

An extension is a signed package that adds to an app through an API object the app gives it. It runs in a sandbox of its own and updates and rolls back separately from the app. [`examples/plugins`](../../../examples/plugins) ships one.

### Offer an extension API

Declare the API version and the root keys you trust for extensions, which are separate from your app's own update roots:

```yaml
plugins:
  github.com/nsgo-dev/nsgo-tsx/cmd/nsgo-tsx:
    extensions:
      api: "1.2" # quote it: YAML reads 1.10 as 1.1
      roots: [<root public>]
      capabilities: # the most an extension may declare
        network: { hosts: ["*.example.com"] }
      feed: https://example.com/extensions/{id}.json # optional
      packages: ["extensions/*.nsgopkg"] # shipped with the app
```

Raise the minor version when you add to the API and the major when you break it. An extension loads when the major matches and the app's minor is at least the one it was built for.

Open the installed extensions off the engine goroutine, then activate them under a view's scope:

```go
x, err := ota.OpenExtensions(ota.ExtensionsConfig{
	Dir: filepath.Join(dataDir, "extensions"),
	App: client, // the app's own ota.Client, if it has one
})

err = x.Activate(cx, ota.ActivateOptions{
	Values: map[string]any{"app": map[string]any{"name": "Notes"}},
	Methods: map[string]func(*tsx.ExtensionCall){
		"commands.add": func(c *tsx.ExtensionCall) {
			command, _ := c.Arg(0).(map[string]any)
			run, _ := command["run"].(*tsx.ExtensionFunc) // call it with run.Call
			remove := addCommand(command["title"], run)
			c.OnUnload(remove)
			c.Resolve(nil)
		},
	},
	OnError: func(id string, err error) { log.Println(id, err) },
})

panel := x.View("com.example.clock", "Panel", nil)
```

- `Activate` runs extensions one after another, by ID or in the order of `IDs`. One that throws goes to `OnError` and the others still run.
- A new build is on trial until its activation finishes. If it throws, takes longer than `Timeout` (10 seconds by default) or crashes the app, the extension returns to its last working build.
- `x.List()` gives each extension's version, build and state: `installed`, `running`, `trial`, `incompatible` or `failed`.
- `x.Check` and `x.Update` read the extension's signed manifest from your `feed`, or else from the feed its package names. An update runs the next time the extensions are activated.
- `x.Install` installs a downloaded package and `x.Remove` uninstalls one. A shipped extension the user removed does not come back.
- Call `Check`, `Update`, `Install` and `Remove` off the engine goroutine: they download, verify and write packages. `List` never waits for them.

### Write an extension

Name the host and the API version in the extension's own `nsgo.yaml`:

```yaml
name: Clock
id: com.example.clock
version: 1.0.0
build_number: 1
plugins:
  github.com/nsgo-dev/nsgo-tsx/cmd/nsgo-tsx:
    extension:
      host: com.example.notes
      api: "1.2"
      entry: clock.tsx
      feed: https://clock.example.com/ota-manifest.json # optional
```

The entry's default export receives the API object, and each component it exports is a view the app can show. Import the types the app publishes with `import type`:

```tsx
import { Text } from "nsgo";
import type { Host } from "notes-extension-api";

export default async function activate(host: Host) {
  await host.commands.add({ title: "Time", run: () => new Date().toString() });
}

export function Panel({ host }: { host: Host }) {
  return <Text>{host.app.name}</Text>;
}
```

Every API method returns a promise, and arguments and results are JSON, except that functions may be passed as arguments. Sign the extension with `nsgo tsx publish` and its manifest with `nsgo tsx manifest`, as any package; `nsgo tsx verify` prints the host and API it was built for.

To develop an extension beside the app, list its directory under the app's `dev_extensions`, or pass `-plugin 'tsx.dev_extensions=[extensions/clock]'` to `go tool nsgo dev`. It runs unsigned and in place of an installed build. It reloads on save when the app embeds its directory with `//go:embed`; otherwise it is compiled again with the app's next build.

## Sign application JSON documents

Use `nsgopkg.SignDocument` and `Signed.Open` to sign and verify custom JSON documents (such as a plugin catalog) with `nsgo tsx keygen` keys:

- Give each document kind a versioned `app:` context (such as `app:catalog-v1`) so documents cannot be replayed across types, packages or certificates.
- `Signed.Open` trusts only the public keys you pass and rejects unknown JSON fields. To use the same root-to-release-key trust model as packages, verify the certificate with `Certificate.Verify`, check its scope with `CertificateInfo.Covers`, and check revocations with `Trust.CheckKey` and `Trust.CheckDigest` (or verify a standalone list with `Revocations.Verify`).
- Include your own version or expiry field in the body — the envelope carries no timestamp or sequence number.
