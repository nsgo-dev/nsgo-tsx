---
title: Signed packages
description: Build, sign, verify and run downloadable TSX packages, plugin views and function plugins.
group: Packages and OTA
order: 40
---

An app can verify and run TSX code it downloads — such as screens delivered independently or third-party plugins — inside a [sandbox](sandbox.md) beside its own views. [`examples/plugins`](../../../examples/plugins) shows a complete host app that asks the user to grant a package's capabilities, installs it and runs it.

## Scaffold a plugin package

To start a standalone TSX plugin package without writing host Go code, scaffold it from `#plugin`:

```sh
nsgo init -template github.com/nsgo-dev/nsgo-tsx#plugin myplugin
cd myplugin
go tool nsgo check
go tool nsgo test
```

The template configures `limits: default` and `capabilities` in `nsgo.yaml` so `go tool nsgo dev` previews the plugin under the same sandbox and capabilities a host grants, while `go tool nsgo tsx publish` compiles `App.tsx` into a signed `.nsgopkg`.

## Declare capabilities

Declare everything a package's code may access under the TSX plugin's `capabilities` key in `nsgo.yaml`. Anything not declared is refused:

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

Supported capabilities:

| Key | Grants access to |
| --- | --- |
| `network` | HTTP(S) `fetch` and media/image loads for matching `hosts` |
| `fs` | Local directory roots under `read` for images, videos, audio and menu icons |
| `open_url` | Opening external URLs (`true` or `{ schemes: [...] }`) |
| `host` | Named host handlers the package may call through `host` |
| `permissions` | System permission keys for `Permissions` and desktop `guide` |
| `webview` | `<WebView>` sources (`{ hosts: [...], input: true, media: [microphone, camera] }`) |
| `clipboard`, `picker`, `speech`, `text_to_speech` | Clipboard, file/photo pickers, speech recognition and text-to-speech |
| `status_bar`, `notifications`, `biometrics`, `auth_session` | Status bar control, notifications, biometrics and auth sessions |
| `sign_in_with_apple`, `purchases`, `secrets` | Sign in with Apple, in-app purchases and partitioned secrets |
| `audio`, `gamepad` | `nsgo/audio` sound playback and `nsgo/gamepad` controllers |

## Sign and verify packages

Keep a root key offline and certify release keys with it, so release keys can rotate without updating the host app. `nsgo tsx keygen` prints an Ed25519 key pair without writing files. Public keys go in CLI flags and app code; secret keys stay out of repositories and reach the tool only through `NSGO_ROOT_KEY` and `NSGO_RELEASE_KEY`:

```sh
nsgo tsx keygen # once for the root, once for the release key
NSGO_ROOT_KEY=<root secret> nsgo tsx certify -key <release public> -apps 'com.example.*'
NSGO_RELEASE_KEY=<release secret> nsgo tsx publish -cert release.cert plugin
nsgo tsx verify -root <root public> plugin/dist/Plugin-1.0.0.nsgopkg
```

- **Custom metadata.** Pass `-extra <file>` to `nsgo tsx publish` (or set `nsgopkg.Contents.Extra` when calling `nsgopkg.Build`) to sign arbitrary metadata alongside the bundle. `Trust.Verify` returns the bytes unchanged as `p.Extra`, so the host can inspect plugin metadata (such as menu entries) before running any code.
- **Revocations.** Run `nsgo tsx revoke` to sign a root's cumulative revocation list of release key IDs and package hashes for `Trust.UpdateRevocations`.

## Verify and render a package view

Embed the root public key in your host app, verify downloaded bytes off the engine goroutine with `nsgopkg.Trust`, and render the package in `tsx.View` under `core.Catch`:

```go
trust, err := nsgopkg.OpenTrust(filepath.Join(cx.DataDir(), "trust"))
trust.AddRoot(root)
p, err := trust.Verify(data) // refuses tampered, revoked and older builds

channel := core.NewHost()
channel.Handle("search", func(c *core.HostCall) { c.Resolve(results(c.Data)) })

view := tsx.View{Package: p, Sandbox: tsx.Sandbox{Host: channel}}
core.Catch{Try: view.Render, Fallback: failed}
trust.Accept(p) // once it ran, older builds are refused
```

- **Multiple views from one package.** Set `View.Export` to the name of a component exported by the package's entry module, and pass `View.Props` (a JSON-encodable map copied per view). The entry's `mount` call neither renders nor runs its component; each view gets its own state under the same capabilities and limits. A missing export panics with `tsx.ErrNoViewExport`, and a non-function export panics with `tsx.ErrViewExportNotComponent`.

## Run a function plugin

A package whose entry module exports functions can run headlessly with `tsx.Load` and `Plugin.Call`:

```go
plugin, err := tsx.Load(cx, p, tsx.Sandbox{Host: channel})
if err != nil {
	return err
}
defer plugin.Close()

result, err := plugin.Call(ctx, "transform", input)
```

`tsx.Load` runs synchronously on the caller's goroutine under a `cx` belonging to a view tree (returning `tsx.ErrNoTree` otherwise) and returns any error thrown while loading the entry module.

## Sign application JSON documents

Use `nsgopkg.SignDocument` and `Signed.Open` to sign and verify your own JSON documents (such as a plugin catalog) with keys from `nsgo tsx keygen`:

- Give each document type a versioned `app:` context such as `app:catalog-v1` so one document never passes for another, nor for a package, certificate or revocation list.
- `Signed.Open` trusts only the public keys passed to it (with no certificate or revocation list) and rejects unknown fields in the decoded struct.
- The envelope carries no timestamp or sequence number; include a version or expiry field in the JSON body and validate it yourself.
