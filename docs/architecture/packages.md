# Signed packages

How an app delivers TSX it downloads: the package format, keys, certificates, revocation and the trust store, the plugin's commands that sign them, and what the stores allow.

`pkg` ports `nsh-package` on `crypto/ed25519` and `crypto/sha256` alone, so the TSX plugin links it; its package documentation holds the format, the trust model and how the format evolves. It is for code an app downloads: its own screens delivered anew, or plugins. Where packages come from, an update server or a store, is the app's; `examples/plugins` asks the user to grant a package's capabilities and installs it whole.

- **Keys.** An offline root certifies release keys for app IDs (`*`, `com.example.*` or an ID) and a time; packages carry their release key's certificate, so release keys rotate without app updates. Signatures are over a context per kind, a zero byte and the message's SHA-256.
- **Packages** (`.nsgopkg`): a JSON header (the app's ID, name, version and build, the minimum runtime, the signing time, the certificate, the capabilities, a file table with SHA-256s, `critical`), the files, and the release key's signature of all before it.

  A package holds the bundle `bundler.Compile` writes, whose assets and source map are inline, so nothing is extracted, and at most one file of kind `extra` after it: metadata of the app's own (`Contents.Extra`), signed and hashed as the bundle is and returned as `Info.Extra` without NSGo parsing it, so a host reads what a plugin declares before running any of its code (#761). Fields and file kinds a runtime does not know are left unused and listed in `Info.Ignored`, and one `critical` names makes it refuse the package.
- **Capabilities** are the TSX plugin's `capabilities` setting in `nsgo.yaml`'s `plugins`, NSH's keys in snake case (`network` with `hosts` and `http` rules, `fs` with `read` directory roots, `webview` with `hosts`, `input` and `media`, `open_url`, `clipboard`, `picker`, `speech`, `text_to_speech`, `status_bar`, `notifications`, `biometrics`, `sign_in_with_apple`, `purchases`, `secrets`, `audio`, `gamepad`, `auth_session`, `permissions` listing allowed permission keys, `host`), read strictly by the plugin and leniently by runtimes (`ParseCapabilities`): an unknown capability is not granted and an unknown key inside one drops it, so what a runtime does not know never widens access.

  The signer names `capabilities` in `critical`, so a runtime that does not know them refuses the package rather than granting all. A package without them is granted none.
- **Runtime versions.** `pkg.RuntimeVersion` is the NSGo release it ships in, 0.2.0. A package names the oldest runtime it runs on, by default the signing tool's.

  A package runs on every later runtime, so once TSX ships nothing its modules expose is removed or renamed, as NSH's `compatibility.md` rules.
- **Verifying.** `Trust.Verify` checks the certificate against the trusted roots, the release key and the package against the trusted roots' revocation lists, the signature, the certificate covering the app and the signing time, never the current time, so a package outlives its certificate, the minimum runtime, the file table tiling the data and each hash, and the build against the highest accepted.

  `Accept` raises that floor once the host saw the package run, checking the revocations again. A Trust holds each trusted root's newest revocation list, by the root's key ID, and refuses what any of them revokes; a root's lists are cumulative and replace only its own older ones, by a sequence of its own, so during a rotation neither root's list undoes the other's.

  A list signed with `notAfter` expires: `Verify` then names its root in `Package.ExpiredRevocations`, or refuses every package with `ErrExpired` once the host calls `RequireFreshRevocations`, until a newer list comes, which then also refuses while it holds no list of a trusted root, as a feed that never arrived looks the same as one never published; lists without it never expire.

  `OpenTrust(dir)` keeps the lists and builds in `trust.json`, reading a state that held one list for all roots as the list of the root that signed it, written whole and renamed, and on the web in the page's `localStorage` under a key of `dir`'s. When that write fails, `Accept` and `UpdateRevocations` put back the build or list they replaced, so the Trust keeps what is stored and the same call can be retried.
- **Running.** `tsx.View{Package: p}` runs a verified package where it is placed in a Go tree, in its [sandbox](sandbox.md), so a host shows plugins beside its own views; a package that throws as it loads, or stops, panics into the nearest `core.Catch`.

  `View.Export` (`ViewOptions` to `Sandboxed`) runs the whole bundle, then replaces the root its entry mounted with the named export called as a component, under an owner of its own and in the same runtime, so the same capabilities, Grant and limits hold it; its props are the host's `Props` copied through JSON, so the bundle never holds a Go value of the host's or shares them with another view. Verifying hashes the whole package, so hosts call it off the engine's goroutine. `examples/plugins` does all of this, with tests on every target, the web included.
- **Tooling.** The TSX plugin's commands, `nsgo tsx keygen`, `certify`, `publish`, `verify`, `manifest`, `verify-manifest` and `revoke` ([commands](#commands)).

  Its keys share their text form with update keys (`updater/updatekey`), so a key either prints reads in both, but each signs only its own: `nsgo keygen` prints update keys, `nsgo tsx keygen` packages'.

Applications can sign their own JSON documents with `pkg.SignDocument` and verify them with `Signed.Open`, the envelope certificates and revocation lists use (`keys.go`): the body's exact JSON bytes in base64, so no canonical form is needed, the signer's key ID, which only picks the key, and an Ed25519 signature over the context, a zero byte and the body's SHA-256. An app's contexts start with `app:` and hold no zero byte, which none of NSGo's three does, so neither passes for the other.

`Open` decodes strictly and trusts exactly the keys it is given; a key of the wrong length verifies nothing rather than panicking in `ed25519.Verify`. Unlike packages and revocation lists, a document carries no build or sequence a `Trust` keeps, so refusing an older one is the app's, from its body.

## OTA updates

Pure-TSX over-the-air updates build on signed packages and `pkg.SignDocument` without native binary changes or platform-specific updaters (`pkg/manifest.go`, `ota/`):

- **Signed manifests** (`pkg.Manifest`, context `app:nsgo-ota-v1`): describe the available `.nsgopkg` (`appId`, `version`, `build`, `minRuntime`, `url`, `sha256`, optional `size`, `channel`, `notes`, `expiresAt`, `revocationsUrl`). Signed either directly by a root key (`pkg.SignManifest` / `NSGO_ROOT_KEY`) or by a certified release key carrying its `pkg.Certificate` (`pkg.SignManifestWithCert` / `NSGO_RELEASE_KEY` with `-cert`), and verified by `pkg.OpenManifest` or `Trust.VerifyManifest` (which also enforces release-key revocations).
- **Client state machine & atomic storage** (`ota.Client`): `CheckAndInstall` fetches and verifies the manifest, checks channel, app ID, bad-package history and monotonic build floor (`max(BuiltinBuild, accepted, current, pending)`), downloads the `.nsgopkg`, checks its SHA-256 and `pkg.Trust.Verify`, and writes the package and `state.json` atomically into the app's data directory (or `localStorage` on the web) as `pending` without hot-replacing the running process.
- **Trial, promotion and rollback**: on the next start, `Prepare` promotes `pending` to `trial` and persists that state before running any code. Once healthy (after the first mounted frame by default, or via explicit `ConfirmHealthy`), `ConfirmHealthy` calls `Trust.Accept` to raise the minimum accepted build and promotes `trial` to `current`. If the trial throws during mount (`core.Catch` calls `RejectTrial`) or crashes before confirmation (the next `Prepare` sees a leftover `trial`), the package is discarded, its SHA-256 is recorded in `badHashes` so it is not fetched or launched again, and execution rolls back to the previous `current` package or the built-in bundle. Updating the native app to a `BuiltinBuild` at or above the stored OTA build automatically retires the older OTA slot.
- **Host integration & security boundary** (`ota.App`, `ota.AppWithConfig`): wraps `compiler.App(src, "App.tsx")` and runs OTA packages inside `tsx.View` under `core.Catch`, pinning `Sandbox.Capabilities` to the package's declared capabilities and defaulting `Sandbox.Grant` to empty `pkg.Capabilities{}` when unset so an OTA package can never exceed what the host explicitly grants.

## Commands

The TSX plugin's commands, run as `nsgo tsx <command>` (`cmd/nsgo-tsx/sign.go`), drive `pkg`; NSGo's tool names `nsgo tsx` for the `certify`, `verify` and `revoke` it once ran. Keys are base64 text, never files: `nsgo tsx keygen` prints a pair, a 32-byte Ed25519 public key and the seed of its secret one, and writes nothing.

Public keys are given as text, in flags and apps' code; secret keys only in the environment, `NSGO_ROOT_KEY` for a root's and `NSGO_RELEASE_KEY` for a release key's, as `NSGO_UPDATES_KEY` gives NSGo's updates', so none sits in a file beside the project, in shell history or in a process list.

`certify` has the root certify the release key `-key` for `-apps` and `-days`, writing `-out`, `release.cert` by default, as JSON. `publish` compiles the app's TSX entry, the one its main package runs or `-entry`, else `App.tsx`, and signs it as the app of `nsgo.yaml`, its build `build_number` else Android's code of its version (`project.Config.VersionCode`), with the plugin's `capabilities` setting there (`capabilities.go`, read strictly and in snake case, as every hook reads it), into `build.output`'s `<name>-<version>.nsgopkg`; given a package instead, it signs that again, to `-out`.

It refuses to sign what devices would refuse. `verify` checks a package against the public keys `-root` lists and the revocation list files `-revocations` lists, or without roots against itself alone, and prints what it holds, its capabilities included, warning of a root whose list expired; `manifest` inspects a signed `.nsgopkg` and signs an OTA manifest (`-url`, optional `-cert` for `NSGO_RELEASE_KEY` else `NSGO_ROOT_KEY`, `-channel`, `-notes`, `-days`, `-revocations-url`, `-out`, `ota-manifest.json` by default), and `verify-manifest` checks a signed manifest against `-root` and optional `-revocations`; `revoke` has a root sign list `-sequence` of release key IDs and packages, by SHA-256 or file, a root's lists counting up on their own and each holding all the root revokes, which expires in `-days` when given and otherwise never. NSGo's `nsgo publish` keeps the store uploads.

## Store policies

- Apple's guideline 2.5.2 forbids downloaded code that changes an app's features, while its developer agreement allows interpreted code that keeps the app's purpose.
- Apple's guideline 4.7 allows JavaScript mini apps under its rules: an index of them, and no native API exposed to them without Apple's permission.
- Google Play forbids downloaded executable code, except code run in a virtual machine or interpreter with indirect access to Android's APIs.
- Updating an app's own screens fits both stores. A store of third-party modules owes 4.7's rules, and capabilities keep its modules from what the host did not grant.
