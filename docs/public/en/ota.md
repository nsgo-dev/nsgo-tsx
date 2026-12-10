---
title: OTA updates
description: Ship pure-TSX over-the-air updates with signed manifests, trial launches and automatic rollback.
group: Packages and OTA
order: 50
---

Releases that change only an app's TSX can ship as signed `.nsgopkg` packages referenced by a signed OTA manifest (`nsgopkg.Manifest`), across iOS, Android, desktop and web, without native binary updates.

## Publish a package and sign a manifest

1. Build and sign the `.nsgopkg` with `nsgo tsx publish`.
2. Generate and sign the OTA manifest with `nsgo tsx manifest` (using `NSGO_ROOT_KEY`, or `NSGO_RELEASE_KEY` together with `-cert`).
3. Verify the manifest with `nsgo tsx verify-manifest`:

```sh
NSGO_RELEASE_KEY=<release secret> nsgo tsx publish -cert release.cert .
NSGO_RELEASE_KEY=<release secret> nsgo tsx manifest -cert release.cert \
  -url https://updates.example.com/App-1.0.2.nsgopkg \
  -channel stable -out ota-manifest.json dist/App-1.0.2.nsgopkg
nsgo tsx verify-manifest -root <root public> ota-manifest.json
```

Host both the `.nsgopkg` file and `ota-manifest.json` over HTTPS.

## Enable OTA in your host app

Wrap `compiler.App` with `ota.AppWithConfig` (or open a client with `ota.Open` and pass it to `ota.App`):

```go
package main

import (
	"crypto/ed25519"
	"embed"

	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo-tsx/pkg/compiler"
	"github.com/nsgo-dev/nsgo-tsx/pkg/ota"
	"github.com/nsgo-dev/nsgo-tsx/pkg/tsx"
)

//go:embed *.tsx nsgo.yaml
var src embed.FS

func main() {
	nsgo.Run(ota.AppWithConfig(compiler.App(src, "App.tsx"), ota.Config{
		AppID:        "com.example.app",
		BuiltinBuild: 1,
		Roots:        []ed25519.PublicKey{rootKey},
		ManifestURL:  "https://updates.example.com/ota-manifest.json",
		Channel:      "stable",
	}, ota.AppOptions{
		CheckOnStart: true,
		Sandbox:      tsx.Sandbox{Grant: &hostCaps},
	}))
}
```

### Configuration options

| `ota.Config` field | Purpose |
| --- | --- |
| `AppID` | Expected `nsgopkg.App.ID` of manifests and packages |
| `BuiltinBuild` | Build number of the embedded bundle; packages with `Build <= BuiltinBuild` are skipped and retired |
| `Roots` | Trusted Ed25519 root public keys |
| `ManifestURL` | HTTPS URL of the signed OTA manifest JSON |
| `RevocationsURL` | Optional HTTPS URL of a signed revocation list |
| `Channel` | Required manifest channel when non-empty |
| `RequireFreshRevocations` | Forwards to `nsgopkg.Trust.RequireFreshRevocations` |
| `MaxManifestSize`, `MaxPackageSize` | Download size limits (defaults: `1 MiB` and `64 MiB`) |

| `ota.AppOptions` field | Purpose |
| --- | --- |
| `Sandbox` | Sandbox applied to OTA packages; `Grant` caps maximum capabilities (defaults to empty capabilities when unset) |
| `CheckOnStart` | Runs `CheckAndInstall` in the background on startup |
| `ManualHealthConfirm` | Disables automatic first-frame confirmation so the host calls `Client.ConfirmHealthy` explicitly |
| `OnLaunch`, `OnUpdateInstalled`, `OnCheckError`, `OnTrialFailed`, `OnOpenError` | Lifecycle hooks run on the engine goroutine |

## Trial launch and automatic rollback

OTA updates never hot-replace a running process:

1. **Download and stage.** `CheckAndInstall` verifies the manifest and `.nsgopkg` against `nsgopkg.Trust` (signature, certificate, revocations, minimum runtime, channel, app ID and monotonic build number) and writes the package atomically into the `pending` slot.
2. **Trial on next start.** On the next launch, `Prepare` moves `pending` to `trial` and runs the new package in `tsx.View` under `core.Catch`.
3. **Health confirmation.** Once the first frame mounts (or the host calls `Client.ConfirmHealthy` when `ManualHealthConfirm` is true), the trial becomes `current` and `Trust.Accept` raises the minimum accepted build floor.
4. **Automatic rollback.** If a trial throws on load or crashes before confirmation, the client rolls back to the previous `current` package or the built-in bundle and records the bad package's SHA-256 so future checks skip it.
5. **Native upgrades.** Shipping a new native binary whose `BuiltinBuild` is at or above the stored OTA build automatically retires the older OTA slot.
