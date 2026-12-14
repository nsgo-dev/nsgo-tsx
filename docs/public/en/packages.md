---
title: Signed packages
description: Build, sign, verify and run downloadable TSX packages, plugin views and function plugins.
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

## Sign application JSON documents

Use `nsgopkg.SignDocument` and `Signed.Open` to sign and verify custom JSON documents (such as a plugin catalog) with `nsgo tsx keygen` keys:

- Give each document kind a versioned `app:` context (such as `app:catalog-v1`) so documents cannot be replayed across types, packages or certificates.
- `Signed.Open` trusts only the public keys you pass and rejects unknown JSON fields. To use the same root-to-release-key trust model as packages, verify the certificate with `Certificate.Verify`, check its scope with `CertificateInfo.Covers`, and check revocations with `Trust.CheckKey` and `Trust.CheckDigest` (or verify a standalone list with `Revocations.Verify`).
- Include your own version or expiry field in the body — the envelope carries no timestamp or sequence number.
