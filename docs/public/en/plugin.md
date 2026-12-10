---
title: The TSX plugin
description: Configure the nsgo TSX plugin: themes, Tailwind, status bar, sandbox preview and signing commands.
group: Get started
order: 15
---

The `nsgo` tool builds, reloads, type-checks and tests TSX through the plugin at `github.com/nsgo-dev/nsgo-tsx/cmd/nsgo-tsx` ([NSGo plugins](https://nsgo.dev/docs/building/)). Enable it under `plugins` in `nsgo.yaml` after adding it to `go.mod` with `go get -tool`.

## Configuration

Configure the plugin under its module path in `nsgo.yaml`. Builds validate every setting:

```yaml
plugins:
  github.com/nsgo-dev/nsgo-tsx/cmd/nsgo-tsx:
    theme: theme.json
    tailwind:
      colors:
        brand:
          500: "#7c3aed"
    status_bar:
      foreground: light
    limits: default
    capabilities:
      network:
        hosts: [api.example.com]
```

| Setting | Purpose |
| --- | --- |
| `theme` | Path to the app's theme file, relative to `nsgo.yaml` |
| `tailwind` | Extends Tailwind's theme for class names in TSX |
| `status_bar` | Default iOS and Android status bar (`foreground`: `auto`, `light` or `dark`; `hidden`; `immersive`) |
| `limits` | Sandbox resource limits applied under `nsgo dev` (`default`, or comma-separated `key=value` pairs such as `nodes=1000,call=500ms`) |
| `capabilities` | Capabilities declared for signed packages and enforced during `nsgo dev` when `limits` is set ([Signed packages](packages.md#declare-capabilities)) |

## Preview under sandbox limits

Setting `limits` and `capabilities` lets `go tool nsgo dev` run your app under the same sandbox constraints that `tsx.View` enforces on a signed package. To enable default limits for a single run without editing `nsgo.yaml`:

```sh
go tool nsgo dev -plugin tsx.limits=default
```

## Hot reload and ahead-of-time builds

- **`go tool nsgo dev`** watches `.tsx`, `.ts`, `.jsx`, `.js`, `.mjs` and `.json` files. Editing them recompiles only the TSX bundle and reloads the running app in place without rebuilding Go. Component state outside changed modules is preserved, and top-level `signal()`, `context()` and `createNavStack()` instances keep their state while their initializers are unchanged.
- **`go tool nsgo build`** compiles every `compiler.App` entry ahead of time under the `nsgo_bundled` build tag, omitting the esbuild compiler from the output binary.
- **Web releases** automatically split dynamic `import()` calls into separate chunk scripts loaded on demand, and serve scripts as files so a Content-Security-Policy does not require `'unsafe-eval'`.
- **Mini programs and mini games** refuse builds of apps linking `tsx`.

## Assets and fonts

TSX modules can import static images and fonts directly by relative path:

- **Images** import as an `ImageAsset` (`{ url, size }`) with point dimensions read at compile time. Density variants beside an image (such as `logo@2x.png`) are bundled automatically for the display's pixel ratio.
- **Fonts** import as their font family name and register before the app mounts. WOFF and WOFF2 files are unpacked at compile time (WOFF2 collections are refused).
- **JSON** files can be imported directly.

## Extension commands (`nsgo tsx`)

In a module whose `go.mod` declares the TSX plugin, `go tool nsgo tsx <command>` provides commands for keys, certificates, signed packages and OTA manifests:

| Command | Purpose |
| --- | --- |
| `nsgo tsx keygen` | Print a new Ed25519 key pair (writes no file) |
| `nsgo tsx certify` | Certify a release key for app IDs using `NSGO_ROOT_KEY` |
| `nsgo tsx publish` | Compile and sign a `.nsgopkg` package using `NSGO_RELEASE_KEY` |
| `nsgo tsx verify` | Verify a `.nsgopkg` against a root key and optional revocation list |
| `nsgo tsx manifest` | Sign an OTA manifest for a published `.nsgopkg` |
| `nsgo tsx verify-manifest` | Verify a signed OTA manifest |
| `nsgo tsx revoke` | Sign a root's cumulative revocation list |

See [Signed packages](packages.md) and [OTA updates](ota.md) for full workflows.
