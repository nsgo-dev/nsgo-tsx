// Package ota implements cross-platform signed TSX over-the-air (OTA) updates.
//
// An app embeds its built-in TSX bundle (compiler.App) and wraps it with
// ota.App or ota.AppWithConfig. Updates are distributed as signed OTA manifests
// (nsgopkg.Manifest, signed via nsgopkg.SignManifest / nsgopkg.SignManifestWithCert or
// `nsgo tsx manifest`) pointing to signed .nsgopkg packages.
//
// Lifecycle:
//   - CheckAndInstall fetches and verifies the signed manifest, downloads the
//     .nsgopkg, verifies it with nsgopkg.Trust (signature, certificate, revocations,
//     minimum runtime, downgrade protection), and stages it atomically as pending.
//     The running process is never hot-replaced.
//   - On the next launch, Prepare promotes pending to trial and persists that
//     transition before running any code from the package.
//   - Once the trial proves healthy (after its first mounted frame by default, or
//     when the host calls ConfirmHealthy), the trial is promoted to current and
//     Trust.Accept raises the minimum accepted build floor.
//   - If the trial throws during load or crashes the process before health
//     confirmation, it is rolled back to the previous current package (or the
//     built-in bundle) and its SHA-256 is recorded so it is not launched again.
//   - OTA packages run inside tsx.View's sandbox, bounded by the host's
//     Sandbox.Grant (defaulting to empty capabilities when unset) so an update
//     never gains wider capabilities than the host app grants.
//
// Extensions gives an app's extension packages the same, each on its own: OpenExtensions installs and lists them, Activate calls each with the app's API object, and a build that fails rolls back alone.
package ota
