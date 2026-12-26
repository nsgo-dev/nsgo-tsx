---
title: The TSX plugin
description: "Configure the nsgo TSX plugin: themes, Tailwind, status bar, sandbox preview and signing commands."
group: Get started
order: 18
---

The `nsgo` CLI builds, reloads, type-checks and tests TSX through the plugin at `github.com/nsgo-dev/nsgo-tsx/cmd/nsgo-tsx` ([NSGo plugins](https://nsgo.dev/docs/building/)). Add it to `go.mod` with `go get -tool` and enable it in `nsgo.yaml`.

## Configure `nsgo.yaml`

Place plugin settings under its module path in `nsgo.yaml`. Builds validate every option:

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
| `limits` | Sandbox resource limits applied under `nsgo dev` (`default`, or `key=value` pairs such as `nodes=1000,call=500ms`) |
| `capabilities` | Capabilities declared for signed packages and enforced in `nsgo dev` when `limits` is set ([Signed packages](packages.md#declare-capabilities)) |
| `extensions` | The extension API the app offers, the roots it trusts, and the extensions it ships ([Extensions](packages.md#extend-an-app-with-extension-packages)) |
| `dev_extensions` | Directories of extensions `nsgo dev` runs beside the app |
| `extension` | Makes the package an extension of another app: its `host`, `api`, `entry` and `feed` |

## Preview under sandbox limits

Setting `limits` and `capabilities` runs `go tool nsgo dev` under the same sandbox that `tsx.View` applies to a signed package. To enable default limits for a single run without editing `nsgo.yaml`:

```sh
go tool nsgo dev -plugin tsx.limits=default
```

## Hot reload and production builds

- **`go tool nsgo dev`** watches `.tsx`, `.ts`, `.jsx`, `.js`, `.mjs` and `.json` files and reloads changed bundles in place without rebuilding Go. Unchanged modules and top-level `signal()`, `context()` and `createNavStack()` instances keep their state while their initializers stay the same.
- **`go tool nsgo build`** compiles every `compiler.App` entry ahead of time under the `nsgo_bundled` build tag, keeping the compiler out of release binaries.
- **Web builds** split dynamic `import()` calls into on-demand chunk files and serve scripts as separate files so Content-Security-Policy does not need `'unsafe-eval'`.
- **Mini programs and mini games** reject builds of apps linking `tsx`.

## Extension commands (`nsgo tsx`)

In any module whose `go.mod` pins the TSX plugin, `go tool nsgo tsx <command>` manages keys, certificates, signed packages and OTA manifests:

| Command | Purpose |
| --- | --- |
| `nsgo tsx keygen` | Print a new Ed25519 key pair (writes no files) |
| `nsgo tsx certify` | Certify a release key for app IDs using `NSGO_ROOT_KEY` |
| `nsgo tsx publish` | Compile and sign a `.nsgopkg` package using `NSGO_RELEASE_KEY` |
| `nsgo tsx verify` | Verify a `.nsgopkg` against a root key and optional revocation list |
| `nsgo tsx manifest` | Sign an OTA manifest for a published `.nsgopkg` |
| `nsgo tsx verify-manifest` | Verify a signed OTA manifest |
| `nsgo tsx revoke` | Sign a root's cumulative revocation list |

See [Signed packages](packages.md) and [OTA updates](ota.md) for end-to-end workflows.
