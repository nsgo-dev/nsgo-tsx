# Signed packages

How an app delivers TSX it downloads: the package format, keys, certificates, revocation and the trust store, the plugin's commands that sign them, OTA updates, extensions of an app, and what the stores allow.

`pkg/nsgopkg` ports `nsh-package` on `crypto/ed25519` and `crypto/sha256` alone, so the TSX plugin links it; its package documentation holds the format, the trust model and how the format evolves. It is for code an app downloads: its own screens delivered anew, or plugins. Where packages come from, an update server or a store, is the app's; `examples/plugins` asks the user to grant a package's capabilities and installs it whole.

- **Keys.** An offline root certifies release keys for app IDs (`*`, `com.example.*` or an ID) and a time; packages carry their release key's certificate, so release keys rotate without app updates. Signatures are over a context per kind, a zero byte and the message's SHA-256.
- **Packages** (`.nsgopkg`): a JSON header (the app's ID, name, version and build, the minimum runtime, the signing time, the certificate, the capabilities, a file table with SHA-256s, `critical`), the files, and the release key's signature of all before it.

  A package holds the bundle `bundler.Compile` writes, whose assets and source map are inline, so nothing is extracted, and at most one file of kind `extra` after it: metadata of the app's own (`Contents.Extra`), signed and hashed as the bundle is and returned as `Info.Extra` without NSGo parsing it, so a host reads what a plugin declares before running any of its code (#761). Fields and file kinds a runtime does not know are left unused and listed in `Info.Ignored`, and one `critical` names makes it refuse the package.
- **Capabilities** are configured under the TSX plugin's `capabilities` key in `nsgo.yaml` in snake case (`ParseCapabilities`), read strictly by the plugin and leniently by runtimes.

  An unknown capability is not granted and an unknown key inside one drops it, so older runtimes never widen access. The signer names `capabilities` in `critical`, so a runtime that does not understand them refuses the package; a package without capabilities is granted none.
- **Runtime versions.** `nsgopkg.RuntimeVersion` is the NSGo release it ships in, 0.2.0. A package names the oldest runtime it runs on, by default the signing tool's.

  A package runs on every later runtime, so once TSX ships nothing its modules expose is removed or renamed, as NSH's `compatibility.md` rules.
- **Verifying.** `Trust.Verify` checks the certificate chain, root revocation lists, signature, app ID, signing time (never current time, so packages outlive certificates), minimum runtime, file hashes and build floor.

  `Accept` raises that floor once the host saw the package run, checking the revocations again. A Trust holds each trusted root's newest revocation list, by the root's key ID, and refuses what any of them revokes; a root's lists are cumulative and replace only its own older ones, by a sequence of its own, so during a rotation neither root's list undoes the other's.

  A list signed with `notAfter` expires: `Verify` then names its root in `Package.ExpiredRevocations`, or refuses every package with `ErrExpired` once the host calls `RequireFreshRevocations`, until a newer list comes, which then also refuses while it holds no list of a trusted root, as a feed that never arrived looks the same as one never published; lists without it never expire.

  `OpenTrust(dir)` keeps the lists and builds in `trust.json`, reading a state that held one list for all roots as the list of the root that signed it, written whole and renamed, and on the web in the page's `localStorage` under a key of `dir`'s. When that write fails, `Accept` and `UpdateRevocations` put back the build or list they replaced, so the Trust keeps what is stored and the same call can be retried.
- **Running.** `tsx.View{Package: p}` runs a verified package where it is placed in a Go tree, in its [sandbox](sandbox.md), so a host shows plugins beside its own views; a package that throws as it loads, or stops, panics into the nearest `core.Catch`.

  `View.Export` (`ViewOptions` to `Sandboxed`) runs the whole bundle, then replaces the root its entry mounted with the named export called as a component, under an owner of its own and in the same runtime, so the same capabilities, Grant and limits hold it; its props are the host's `Props` copied through JSON, so the bundle never holds a Go value of the host's or shares them with another view. Verifying hashes the whole package, so hosts call it off the engine's goroutine. `examples/plugins` does all of this, with tests on every target, the web included.
- **Tooling.** The TSX plugin's commands, `nsgo tsx keygen`, `certify`, `publish`, `verify`, `manifest`, `verify-manifest` and `revoke` ([commands](#commands)).

  Its keys share their text form with Ed25519 update keys (`updater/updatekey`), so a key either prints reads in both, but each signs only its own: `nsgo keygen` prints update keys, `nsgo tsx keygen` packages'.

Applications can sign their own JSON documents with `nsgopkg.SignDocument` and verify them with `Signed.Open`, the envelope certificates and revocation lists use (`keys.go`): the body's exact JSON bytes in base64, so no canonical form is needed, the signer's key ID, which only picks the key, and an Ed25519 signature over the context, a zero byte and the body's SHA-256. An app's contexts start with `app:` and hold no zero byte, which none of NSGo's three does, so neither passes for the other.

`Open` decodes strictly and trusts exactly the keys it is given; a key of the wrong length verifies nothing rather than panicking in `ed25519.Verify`.

Apps that sign their own documents with certified release keys run the certificate, scope and revocation checks `Trust.Verify` runs, which the package exports for them. Unlike packages and revocation lists, a document carries no build or sequence a `Trust` keeps, so refusing an older one is the app's, from its body.

## OTA updates

Pure-TSX over-the-air updates build on signed packages and `nsgopkg.SignDocument` without native binary changes or platform-specific updaters (`pkg/nsgopkg/manifest.go`, `pkg/ota/`):

- **Signed manifests** (`nsgopkg.Manifest`, context `app:nsgo-ota-v1`): describe the available `.nsgopkg` and are signed by a root key (`nsgopkg.SignManifest`) or certified release key (`nsgopkg.SignManifestWithCert`).

  `nsgopkg.OpenManifest` and `Trust.VerifyManifest` verify signatures, expiry and release-key revocations.
- **Staging** (`ota.Client.CheckAndInstall`): verifies the manifest, enforces channel, app ID, bad-hash history and monotonic build floor, downloads and verifies the `.nsgopkg`, and atomically stages it as `pending` without hot-replacing the running process.
- **Trial and rollback**: on next start, `Prepare` promotes `pending` to `trial` before running code; `ConfirmHealthy` calls `Trust.Accept` and promotes `trial` to `current`.

  A mount error (`core.Catch` calling `RejectTrial`) or pre-confirmation crash discards the trial, records its SHA-256 in `badHashes`, and rolls back to `current` or the built-in bundle. A native upgrade with `BuiltinBuild` at or above the stored OTA build retires the older OTA slot.
- **Host integration** (`ota.App`, `ota.AppWithConfig`): wraps `compiler.App` and runs OTA packages in `tsx.View` under `core.Catch`, pinning `Sandbox.Capabilities` to the package's declaration and defaulting `Sandbox.Grant` to empty so OTA code cannot exceed host grants.

## Extension packages

An extension is a package that adds to an app instead of being one. The app offers it an API object and it never imports the app's TSX, so each ships on its own schedule (`nsgopkg.Extension`, `tsx.ExtensionHost`, `ota.Extensions`).

- **Kind.** The header's `extension` names the host app's ID, the `MAJOR.MINOR` of the API it was built for and, optionally, its own feed, and stands in `critical`, so a runtime older than extensions refuses the package rather than running it as an app. `tsx.View`, `tsx.Load` and an app's own `ota.Client` refuse it too, unless they are given the host it names.
- **Fit.** `nsgopkg.ExtensionHost.Check` wants the same host and major, no newer minor, and capabilities within the host's grant; `Capabilities.Missing` errs towards refusing where it cannot tell that a narrower rule lies within a wider one. The signed manifest carries the same field, so an update that does not fit is refused before its download.
- **A runtime of its own.** Each extension runs in the sandbox every package runs in, not in the host's runtime. In the host's, an extension could reach the app's signals and prototypes, its loops and memory would be the app's, a crash could not be told from the app's, and the web would need the page's own realm. What that costs is a synchronous API: methods return promises.

  `extension.js` builds the API object inside the sandbox. Values are copied as JSON and frozen, each method calls the host over the sandbox's host channel, and a function among the arguments stays in the extension under a number the host calls it by, so nothing of either realm crosses, and the web's isolated frame carries it unchanged. The channel is the extension's alone: it needs no `host` capability, and nothing else is reachable over it.
- **Views.** An extension's views are the components its entry exports, which the app places (`ota.Extensions.View`) and which get the API object as their `host` prop. As every `tsx.View`, each has a runtime and state of its own; what views share goes through the API or the extension's `Storage`.
- **Activation.** `ota.Extensions.Activate` calls each entry's default export in a fixed order, one after another, each under a scope of its own, so one that throws, rejects or does not settle in time is reported and the next goes on. `ExtensionCall.OnUnload` undoes what a method added to the app.
- **Trial and rollback.** Every extension has an `ota.Client` of its own, thus its own `pending`, `trial`, `current` and bad hashes, over one `Trust` whose build floors are by ID and whose roots are the extensions', apart from the app's own updates'. A build is marked as on trial just before it is activated and no two are at once, so a trial left over by a crash names the extension that crashed.

  Packages are verified, read and written off the engine's goroutine, a trial's outcome included. `Extensions.ops` puts installs, updates and removals in order and is held over that work; `Extensions.mu`, which the engine's goroutine takes too, guards the maps alone, and `Client.Status` reads a snapshot. A client whose extension was removed stages nothing more, as another may keep that extension by then.

  With `ExtensionsConfig.App`, extensions wait until the app's own launch is confirmed, so none can fail it. An app update that changes the API's major leaves the extensions it no longer fits installed and unloaded, their trial untouched, for their own updates to replace.
- **Delivery.** Updates come from the app's feed, by ID, or else the feed the extension's package names. An app ships packages through `extensions.packages`; the build verifies each as the app will, and the app installs it through the same checks as a download. One the user removed stays removed.
- **Development.** `nsgo dev` compiles the extensions `dev_extensions` names into the build, unsigned, under the `nsgodev` tag, runs them without a trial in place of installed ones, and reloads one when its sources change. It watches the files the app's packages embed, so an extension outside them is compiled again only with the app.

## Commands

The TSX plugin's commands (`nsgo tsx <command>`, `cmd/nsgo-tsx/sign.go`) drive `pkg/nsgopkg`; NSGo's `nsgo publish` keeps store uploads. Public keys are base64 text in flags and app code; secret keys are read only from environment variables (`NSGO_ROOT_KEY`, `NSGO_RELEASE_KEY`), never files.

| Command | Role |
| --- | --- |
| `keygen` | Print an Ed25519 key pair (base64 public key and secret seed); writes nothing |
| `certify` | Certify a release key for app IDs and lifetime using `NSGO_ROOT_KEY` |
| `publish` | Compile the app's or extension's TSX entry (or re-sign an existing package) with `nsgo.yaml` metadata and strict `capabilities` into `.nsgopkg` |
| `verify` | Verify a `.nsgopkg` against `-root` and `-revocations` (or self-check without roots) and print its metadata and capabilities |
| `manifest` | Inspect a signed `.nsgopkg` and sign an OTA manifest with `NSGO_ROOT_KEY` or `NSGO_RELEASE_KEY` + `-cert` |
| `verify-manifest` | Verify a signed OTA manifest against `-root` and optional `-revocations` |
| `revoke` | Sign a root's cumulative revocation list (`-sequence`, optional `-days` expiry) of release key IDs and package hashes |

`publish` refuses to sign what devices would refuse. Each root's revocation lists count up independently and hold everything that root revokes.

## Store policies

- Apple's guideline 2.5.2 forbids downloaded code that changes an app's features, while its developer agreement allows interpreted code that keeps the app's purpose.
- Apple's guideline 4.7 allows JavaScript mini apps under its rules: an index of them, and no native API exposed to them without Apple's permission.
- Google Play forbids downloaded executable code, except code run in a virtual machine or interpreter with indirect access to Android's APIs.
- Updating an app's own screens fits both stores. A store of third-party modules owes 4.7's rules, and capabilities keep its modules from what the host did not grant.
