package ota_test

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/nsgo-dev/nsgo-tsx/pkg/bundler"
	"github.com/nsgo-dev/nsgo-tsx/pkg/compiler"
	"github.com/nsgo-dev/nsgo-tsx/pkg/nsgopkg"
	"github.com/nsgo-dev/nsgo-tsx/pkg/ota"
	"github.com/nsgo-dev/nsgo-tsx/pkg/tsx"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

type testKeys struct {
	root       ed25519.PrivateKey
	rootPub    ed25519.PublicKey
	release    ed25519.PrivateKey
	releasePub ed25519.PublicKey
	cert       *nsgopkg.Certificate
}

func newTestKeys(t *testing.T, apps ...string) testKeys {
	t.Helper()
	root, err := nsgopkg.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	release, err := nsgopkg.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	rootPub := root.Public().(ed25519.PublicKey)
	releasePub := release.Public().(ed25519.PublicKey)
	if len(apps) == 0 {
		apps = []string{"com.example.*"}
	}
	cert, err := nsgopkg.Certify(root, releasePub, apps, time.Now().Add(-time.Hour), time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	return testKeys{
		root:       root,
		rootPub:    rootPub,
		release:    release,
		releasePub: releasePub,
		cert:       cert,
	}
}

func buildTestPackage(t *testing.T, k testKeys, appID, version string, build uint64, tsxSource string, caps nsgopkg.Capabilities) ([]byte, string) {
	t.Helper()
	code, err := bundler.Compile(fstest.MapFS{"App.tsx": {Data: []byte(tsxSource)}}, "App.tsx")
	if err != nil {
		t.Fatal(err)
	}
	data, err := nsgopkg.Build(nsgopkg.Contents{
		App:          nsgopkg.App{ID: appID, Name: "Demo", Version: version, Build: build},
		Source:       code,
		Capabilities: caps,
	}, k.release, k.cert)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	return data, hex.EncodeToString(sum[:])
}

func signedManifestJSON(t *testing.T, k testKeys, useCert bool, m nsgopkg.Manifest) []byte {
	t.Helper()
	var (
		s   nsgopkg.Signed
		err error
	)
	if useCert {
		s, err = nsgopkg.SignManifestWithCert(k.release, k.cert, m)
	} else {
		s, err = nsgopkg.SignManifest(k.root, m)
	}
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

type mockFeed struct {
	mu          sync.RWMutex
	manifest    []byte
	packages    map[string][]byte
	revocations []byte
	pkgHits     atomic.Int32
}

func newMockFeed(t *testing.T) (*mockFeed, *httptest.Server) {
	t.Helper()
	f := &mockFeed{packages: map[string][]byte{}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.RLock()
		defer f.mu.RUnlock()
		switch r.URL.Path {
		case "/manifest.json":
			if f.manifest == nil {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(f.manifest)
		case "/revocations.json":
			if f.revocations == nil {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(f.revocations)
		default:
			if data, ok := f.packages[r.URL.Path]; ok {
				f.pkgHits.Add(1)
				_, _ = w.Write(data)
				return
			}
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return f, srv
}

func TestDownloadVerifyTrialPromoteAndAntiDowngrade(t *testing.T) {
	k := newTestKeys(t)
	feed, srv := newMockFeed(t)
	dir := t.TempDir()

	pkgV2, hashV2 := buildTestPackage(t, k, "com.example.app", "1.0.2", 2, `import { mount, Text } from "nsgo"; mount(() => <Text testID="v">v2</Text>);`, nsgopkg.Capabilities{})
	pkgV3, hashV3 := buildTestPackage(t, k, "com.example.app", "1.0.3", 3, `import { mount, Text } from "nsgo"; mount(() => <Text testID="v">v3</Text>);`, nsgopkg.Capabilities{})

	feed.mu.Lock()
	feed.packages["/v2.nsgopkg"] = pkgV2
	feed.packages["/v3.nsgopkg"] = pkgV3
	feed.manifest = signedManifestJSON(t, k, false, nsgopkg.Manifest{
		AppID:   "com.example.app",
		Version: "1.0.2",
		Build:   2,
		URL:     srv.URL + "/v2.nsgopkg",
		SHA256:  hashV2,
		Size:    uint64(len(pkgV2)),
		Channel: "stable",
	})
	feed.mu.Unlock()

	cfg := ota.Config{
		Dir:          dir,
		AppID:        "com.example.app",
		BuiltinBuild: 1,
		Roots:        []ed25519.PublicKey{k.rootPub},
		ManifestURL:  srv.URL + "/manifest.json",
		Channel:      "stable",
		HTTPClient:   srv.Client(),
	}

	// Launch 1: starts on built-in, downloads & stages build 2 for next launch (no hot replace).
	c1, err := ota.Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	l1, err := c1.Prepare()
	if err != nil || l1.Mode != ota.ModeBuiltin || l1.Package != nil {
		t.Fatalf("launch 1: got %+v, err=%v", l1, err)
	}
	res, err := c1.CheckAndInstall(context.Background())
	if err != nil || res.Status != ota.StatusInstalled || res.Package.App.Build != 2 {
		t.Fatalf("install v2: res=%+v, err=%v", res, err)
	}
	// Still running built-in on launch 1 even after staging.
	if l1Again, err := c1.Prepare(); err != nil || l1Again.Mode != ota.ModeBuiltin {
		t.Fatalf("prepare should remain builtin in same process: %+v, %v", l1Again, err)
	}
	// Re-checking same manifest reports up-to-date without re-downloading.
	hitsBefore := feed.pkgHits.Load()
	res2, err := c1.CheckAndInstall(context.Background())
	if err != nil || res2.Status != ota.StatusUpToDate || feed.pkgHits.Load() != hitsBefore {
		t.Fatalf("re-check same staged: res=%+v, err=%v, hits=%d", res2, err, feed.pkgHits.Load())
	}

	// Launch 2: enters trial for build 2, then confirms health -> becomes current & Trust.Accept raises floor to 2.
	c2, err := ota.Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	l2, err := c2.Prepare()
	if err != nil || l2.Mode != ota.ModeTrial || l2.Package == nil || l2.Package.App.Build != 2 {
		t.Fatalf("launch 2: got %+v, err=%v", l2, err)
	}
	if _, ok := c2.Trust().AcceptedBuild("com.example.app"); ok {
		t.Fatal("Trust.Accept must not be called before ConfirmHealthy")
	}
	if err := c2.ConfirmHealthy(); err != nil {
		t.Fatal(err)
	}
	if accepted, ok := c2.Trust().AcceptedBuild("com.example.app"); !ok || accepted != 2 {
		t.Fatalf("accepted build = %d (%v), want 2", accepted, ok)
	}

	// Launch 3: runs build 2 as ModeCurrent.
	c3, err := ota.Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	l3, err := c3.Prepare()
	if err != nil || l3.Mode != ota.ModeCurrent || l3.Package.App.Build != 2 {
		t.Fatalf("launch 3: got %+v, err=%v", l3, err)
	}

	// Stage and promote build 3 (signed via release cert manifest).
	feed.mu.Lock()
	feed.manifest = signedManifestJSON(t, k, true, nsgopkg.Manifest{
		AppID:   "com.example.app",
		Version: "1.0.3",
		Build:   3,
		URL:     srv.URL + "/v3.nsgopkg",
		SHA256:  hashV3,
		Size:    uint64(len(pkgV3)),
		Channel: "stable",
	})
	feed.mu.Unlock()
	if res, err := c3.CheckAndInstall(context.Background()); err != nil || res.Status != ota.StatusInstalled {
		t.Fatalf("install v3: res=%+v, err=%v", res, err)
	}
	c4, err := ota.Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if l4, err := c4.Prepare(); err != nil || l4.Mode != ota.ModeTrial || l4.Package.App.Build != 3 {
		t.Fatalf("launch 4: %+v, %v", l4, err)
	}
	if err := c4.ConfirmHealthy(); err != nil {
		t.Fatal(err)
	}

	// Downgrade attempt back to build 2 is refused with ErrDowngrade / nsgopkg.ErrRollback.
	feed.mu.Lock()
	feed.manifest = signedManifestJSON(t, k, false, nsgopkg.Manifest{
		AppID:   "com.example.app",
		Version: "1.0.2",
		Build:   2,
		URL:     srv.URL + "/v2.nsgopkg",
		SHA256:  hashV2,
		Size:    uint64(len(pkgV2)),
		Channel: "stable",
	})
	feed.mu.Unlock()
	if _, err := c4.CheckAndInstall(context.Background()); !errors.Is(err, ota.ErrDowngrade) || !errors.Is(err, nsgopkg.ErrRollback) {
		t.Fatalf("downgrade check: got %v, want ErrDowngrade/ErrRollback", err)
	}
	if _, err := c4.InstallPackage(pkgV2); !errors.Is(err, nsgopkg.ErrRollback) {
		t.Fatalf("downgrade InstallPackage: got %v, want ErrRollback", err)
	}

	// Native binary update (BuiltinBuild >= 3) discards older OTA and runs built-in.
	cfgNewBinary := cfg
	cfgNewBinary.BuiltinBuild = 3
	c5, err := ota.Open(cfgNewBinary)
	if err != nil {
		t.Fatal(err)
	}
	if l5, err := c5.Prepare(); err != nil || l5.Mode != ota.ModeBuiltin {
		t.Fatalf("launch with newer native binary: got %+v, err=%v", l5, err)
	}
}

func TestCrashRollbackAndBadPackageSkip(t *testing.T) {
	k := newTestKeys(t)
	feed, srv := newMockFeed(t)
	dir := t.TempDir()

	pkgV2, hashV2 := buildTestPackage(t, k, "com.example.app", "1.0.2", 2, `import { mount, Text } from "nsgo"; mount(() => <Text>v2</Text>);`, nsgopkg.Capabilities{})
	pkgV3Bad, hashV3Bad := buildTestPackage(t, k, "com.example.app", "1.0.3", 3, `import { mount, Text } from "nsgo"; mount(() => <Text>v3-crash</Text>);`, nsgopkg.Capabilities{})

	cfg := ota.Config{
		Dir:          dir,
		AppID:        "com.example.app",
		BuiltinBuild: 1,
		Roots:        []ed25519.PublicKey{k.rootPub},
		ManifestURL:  srv.URL + "/manifest.json",
		HTTPClient:   srv.Client(),
	}

	// Install and confirm build 2 as current.
	c, err := ota.Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.InstallPackage(pkgV2); err != nil {
		t.Fatal(err)
	}
	c2, err := ota.Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if l, err := c2.Prepare(); err != nil || l.Mode != ota.ModeTrial || l.Package.SHA256 != hashV2 {
		t.Fatalf("prepare v2: %+v, %v", l, err)
	}
	if err := c2.ConfirmHealthy(); err != nil {
		t.Fatal(err)
	}

	// Stage build 3 via feed.
	feed.mu.Lock()
	feed.packages["/v3.nsgopkg"] = pkgV3Bad
	feed.manifest = signedManifestJSON(t, k, false, nsgopkg.Manifest{
		AppID:   "com.example.app",
		Version: "1.0.3",
		Build:   3,
		URL:     srv.URL + "/v3.nsgopkg",
		SHA256:  hashV3Bad,
		Size:    uint64(len(pkgV3Bad)),
	})
	feed.mu.Unlock()

	if res, err := c2.CheckAndInstall(context.Background()); err != nil || res.Status != ota.StatusInstalled {
		t.Fatalf("stage v3: %+v, %v", res, err)
	}

	// Launch 3: Prepare enters trial for v3, then process "crashes" (never calls ConfirmHealthy).
	c3, err := ota.Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	l3, err := c3.Prepare()
	if err != nil || l3.Mode != ota.ModeTrial || l3.Package.App.Build != 3 {
		t.Fatalf("launch 3 trial: %+v, %v", l3, err)
	}

	// Launch 4 (after crash): Prepare detects leftover trial, marks hashV3Bad as bad, and rolls back to current (build 2)!
	c4, err := ota.Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	l4, err := c4.Prepare()
	if err != nil {
		t.Fatal(err)
	}
	if l4.Mode != ota.ModeCurrent || l4.Package == nil || l4.Package.App.Build != 2 || l4.RolledBack != hashV3Bad {
		t.Fatalf("launch 4 rollback: got %+v, want ModeCurrent build 2 rolledBack=%s", l4, hashV3Bad)
	}
	if !c4.IsBad(hashV3Bad) {
		t.Fatal("expected crashed trial hash to be marked bad")
	}

	// Checking the same manifest again skips the bad package without downloading.
	hitsBefore := feed.pkgHits.Load()
	res, err := c4.CheckAndInstall(context.Background())
	if err != nil || res.Status != ota.StatusSkippedBad || feed.pkgHits.Load() != hitsBefore {
		t.Fatalf("re-check bad package: res=%+v, err=%v, hits=%d", res, err, feed.pkgHits.Load())
	}
}

func TestVerificationRejections(t *testing.T) {
	k := newTestKeys(t)
	other := newTestKeys(t)
	feed, srv := newMockFeed(t)
	dir := t.TempDir()

	pkgV2, hashV2 := buildTestPackage(t, k, "com.example.app", "1.0.2", 2, `import { mount, Text } from "nsgo"; mount(() => <Text>v2</Text>);`, nsgopkg.Capabilities{})

	cfg := ota.Config{
		Dir:            dir,
		AppID:          "com.example.app",
		BuiltinBuild:   1,
		Roots:          []ed25519.PublicKey{k.rootPub},
		ManifestURL:    srv.URL + "/manifest.json",
		RevocationsURL: srv.URL + "/revocations.json",
		Channel:        "stable",
		HTTPClient:     srv.Client(),
	}
	c, err := ota.Open(cfg)
	if err != nil {
		t.Fatal(err)
	}

	// Empty revocations list (sequence 1) so RevocationsURL succeeds initially.
	rev1, _ := nsgopkg.Revoke(k.root, 1, time.Time{}, nil, nil)
	rev1Bytes, _ := json.Marshal(rev1)
	feed.mu.Lock()
	feed.revocations = rev1Bytes
	feed.mu.Unlock()

	// 1. Untrusted manifest signer.
	feed.mu.Lock()
	feed.manifest = signedManifestJSON(t, other, false, nsgopkg.Manifest{
		AppID: "com.example.app", Version: "1.0.2", Build: 2, URL: srv.URL + "/v2.nsgopkg", SHA256: hashV2, Channel: "stable",
	})
	feed.mu.Unlock()
	if _, err := c.CheckAndInstall(context.Background()); !errors.Is(err, nsgopkg.ErrUntrusted) {
		t.Fatalf("untrusted manifest: got %v, want ErrUntrusted", err)
	}

	// 2. Wrong channel.
	feed.mu.Lock()
	feed.manifest = signedManifestJSON(t, k, false, nsgopkg.Manifest{
		AppID: "com.example.app", Version: "1.0.2", Build: 2, URL: srv.URL + "/v2.nsgopkg", SHA256: hashV2, Channel: "beta",
	})
	feed.mu.Unlock()
	if _, err := c.CheckAndInstall(context.Background()); !errors.Is(err, ota.ErrChannelMismatch) {
		t.Fatalf("wrong channel: got %v, want ErrChannelMismatch", err)
	}

	// 3. Wrong app ID.
	feed.mu.Lock()
	feed.manifest = signedManifestJSON(t, k, false, nsgopkg.Manifest{
		AppID: "com.example.other", Version: "1.0.2", Build: 2, URL: srv.URL + "/v2.nsgopkg", SHA256: hashV2, Channel: "stable",
	})
	feed.mu.Unlock()
	if _, err := c.CheckAndInstall(context.Background()); !errors.Is(err, ota.ErrAppMismatch) {
		t.Fatalf("wrong app id: got %v, want ErrAppMismatch", err)
	}

	// 4. SHA-256 mismatch between manifest and downloaded bytes.
	tampered := append([]byte(nil), pkgV2...)
	tampered[len(tampered)-1] ^= 0xff
	feed.mu.Lock()
	feed.packages["/v2.nsgopkg"] = tampered
	feed.manifest = signedManifestJSON(t, k, false, nsgopkg.Manifest{
		AppID: "com.example.app", Version: "1.0.2", Build: 2, URL: srv.URL + "/v2.nsgopkg", SHA256: hashV2, Channel: "stable",
	})
	feed.mu.Unlock()
	if _, err := c.CheckAndInstall(context.Background()); !errors.Is(err, nsgopkg.ErrIntegrity) {
		t.Fatalf("hash mismatch: got %v, want ErrIntegrity", err)
	}

	// 5. Revoked package rejected via revocation feed.
	rev2, _ := nsgopkg.Revoke(k.root, 2, time.Time{}, nil, []string{hashV2})
	rev2Bytes, _ := json.Marshal(rev2)
	feed.mu.Lock()
	feed.packages["/v2.nsgopkg"] = pkgV2
	feed.revocations = rev2Bytes
	feed.mu.Unlock()
	if _, err := c.CheckAndInstall(context.Background()); !errors.Is(err, nsgopkg.ErrRevoked) {
		t.Fatalf("revoked package: got %v, want ErrRevoked", err)
	}
}

func TestAppIntegrationTrialConfirmThrowRollbackAndSecurityBoundary(t *testing.T) {
	k := newTestKeys(t)
	dir := t.TempDir()

	builtinFS := fstest.MapFS{
		"App.tsx": {Data: []byte(`import { mount, Text } from "nsgo"; mount(() => <Text testID="screen">builtin-v1</Text>);`)},
	}
	builtin := compiler.App(builtinFS, "App.tsx")

	cfg := ota.Config{
		Dir:          dir,
		AppID:        "com.example.app",
		BuiltinBuild: 1,
		Roots:        []ed25519.PublicKey{k.rootPub},
	}

	// Build 2: healthy OTA package that declares host: ["secret", "public"], while host only grants ["public"].
	pkgV2, _ := buildTestPackage(t, k, "com.example.app", "1.0.2", 2, `import { host, mount, signal, Text } from "nsgo";
const msg = signal("loading");
async function run() {
  let pub = "";
  let sec = "";
  try { pub = String(await host.call("public", null)); } catch (e: any) { pub = "denied:" + (e.code || e.message); }
  try { sec = String(await host.call("secret", null)); } catch (e: any) { sec = "denied:" + (e.code || e.message); }
  msg.set("v2|" + pub + "|" + sec);
}
run();
mount(() => <Text testID="screen">{msg()}</Text>);`, nsgopkg.Capabilities{Host: []string{"public", "secret"}})

	// Stage build 2.
	cStage, err := ota.Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cStage.InstallPackage(pkgV2); err != nil {
		t.Fatal(err)
	}

	// Launch with ota.App: runs build 2 in trial, enforces Sandbox.Grant (only "public" allowed, "secret" denied!),
	// and auto-confirms health after first frame mounts.
	hostChan := core.NewHost()
	hostChan.Handle("public", func(c *core.HostCall) { c.Resolve("ok-public") })
	hostChan.Handle("secret", func(c *core.HostCall) { c.Resolve("leaked-secret") })
	hostGrant := nsgopkg.Capabilities{Host: []string{"public"}}

	cRun1, err := ota.Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	var launch1 ota.Launch
	app1 := nsgotest.Start(t, ota.App(builtin, cRun1, ota.AppOptions{
		Sandbox:  tsx.Sandbox{Host: hostChan, Grant: &hostGrant},
		OnLaunch: func(l ota.Launch) { launch1 = l },
	}))
	app1.Advance(50 * time.Millisecond)

	if launch1.Mode != ota.ModeTrial {
		t.Fatalf("launch1.Mode = %v, want ModeTrial", launch1.Mode)
	}
	gotScreen := app1.Find("id:screen").Text
	if gotScreen != "v2|ok-public|denied:ERR_ACCESS_DENIED" {
		t.Fatalf("security boundary failed: screen = %q, want v2|ok-public|denied:ERR_ACCESS_DENIED", gotScreen)
	}
	// Auto health confirmation promoted build 2 to current and called Trust.Accept.
	if st := cRun1.Status(); st.Trial != nil || st.Current == nil || st.Current.Build != 2 {
		t.Fatalf("expected v2 promoted to current, got %+v", st)
	}
	if accepted, ok := cRun1.Trust().AcceptedBuild("com.example.app"); !ok || accepted != 2 {
		t.Fatalf("expected Trust.AcceptedBuild=2, got %d (%v)", accepted, ok)
	}

	// Now stage build 3 which throws during load!
	pkgV3Throw, hashV3Throw := buildTestPackage(t, k, "com.example.app", "1.0.3", 3, `throw new Error("boom on startup");`, nsgopkg.Capabilities{})
	if _, err := cRun1.InstallPackage(pkgV3Throw); err != nil {
		t.Fatal(err)
	}

	// Next launch: trial v3 throws inside core.Catch, immediately rolls back to current (v2) and marks v3 bad.
	cRun2, err := ota.Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	var trialErr error
	app2 := nsgotest.Start(t, ota.App(builtin, cRun2, ota.AppOptions{
		Sandbox:       tsx.Sandbox{Host: hostChan, Grant: &hostGrant},
		OnTrialFailed: func(err error) { trialErr = err },
	}))
	app2.Advance(50 * time.Millisecond)

	if trialErr == nil {
		t.Fatal("expected OnTrialFailed to be called")
	}
	if got := app2.Find("id:screen").Text; got != "v2|ok-public|denied:ERR_ACCESS_DENIED" {
		t.Fatalf("expected immediate rollback to v2, got %q", got)
	}
	if !cRun2.IsBad(hashV3Throw) {
		t.Fatal("expected throwing trial hash to be marked bad")
	}
	if st := cRun2.Status(); st.Trial != nil || st.Current == nil || st.Current.Build != 2 {
		t.Fatalf("state after throw rollback = %+v", st)
	}

	// Next launch after throw rollback: runs v2 directly as ModeCurrent.
	cRun3, err := ota.Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	var launch3 ota.Launch
	app3 := nsgotest.Start(t, ota.App(builtin, cRun3, ota.AppOptions{
		Sandbox:  tsx.Sandbox{Host: hostChan, Grant: &hostGrant},
		OnLaunch: func(l ota.Launch) { launch3 = l },
	}))
	app3.Advance(50 * time.Millisecond)
	if launch3.Mode != ota.ModeCurrent || launch3.Package.App.Build != 2 {
		t.Fatalf("launch3 = %+v, want ModeCurrent build 2", launch3)
	}
}

func TestAppDefaultGrantDeniesAllPrivilegedCapabilities(t *testing.T) {
	k := newTestKeys(t)
	dir := t.TempDir()

	builtin := func(cx *core.Scope) core.Node { return core.Text{Content: "builtin", TestID: "screen"} }
	pkgV2, _ := buildTestPackage(t, k, "com.example.app", "1.0.2", 2, `import { host, mount, signal, Text } from "nsgo";
const msg = signal("loading");
host.call("ping", null).then((v) => msg.set("ok:" + v)).catch((e: any) => msg.set("denied:" + (e.code || e.message)));
mount(() => <Text testID="screen">{msg()}</Text>);`, nsgopkg.Capabilities{Host: []string{"ping"}})

	cfg := ota.Config{
		Dir:          dir,
		AppID:        "com.example.app",
		BuiltinBuild: 1,
		Roots:        []ed25519.PublicKey{k.rootPub},
	}
	c, err := ota.Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.InstallPackage(pkgV2); err != nil {
		t.Fatal(err)
	}

	hostChan := core.NewHost()
	hostChan.Handle("ping", func(c *core.HostCall) { c.Resolve("pong") })

	// Sandbox.Grant is nil: ota.App must default to empty Grant so even declared host capability is denied.
	c2, err := ota.Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	app := nsgotest.Start(t, ota.App(builtin, c2, ota.AppOptions{
		Sandbox: tsx.Sandbox{Host: hostChan},
	}))
	app.Advance(50 * time.Millisecond)
	if got := app.Find("id:screen").Text; got != "denied:ERR_ACCESS_DENIED" {
		t.Fatalf("default Grant should deny undelegated host capability, got %q", got)
	}
}

func TestAppWithConfigCheckOnStartAndManualHealthConfirm(t *testing.T) {
	k := newTestKeys(t)
	feed, srv := newMockFeed(t)
	dir := t.TempDir()

	builtin := func(cx *core.Scope) core.Node { return core.Text{Content: "builtin-v1", TestID: "screen"} }
	pkgV2, hashV2 := buildTestPackage(t, k, "com.example.app", "1.0.2", 2, `import { mount, Text } from "nsgo"; mount(() => <Text testID="screen">ota-v2</Text>);`, nsgopkg.Capabilities{})

	feed.mu.Lock()
	feed.packages["/v2.nsgopkg"] = pkgV2
	feed.manifest = signedManifestJSON(t, k, false, nsgopkg.Manifest{
		AppID:   "com.example.app",
		Version: "1.0.2",
		Build:   2,
		URL:     srv.URL + "/v2.nsgopkg",
		SHA256:  hashV2,
		Size:    uint64(len(pkgV2)),
	})
	feed.mu.Unlock()

	cfg := ota.Config{
		Dir:          dir,
		AppID:        "com.example.app",
		BuiltinBuild: 1,
		Roots:        []ed25519.PublicKey{k.rootPub},
		ManifestURL:  srv.URL + "/manifest.json",
		HTTPClient:   srv.Client(),
	}

	// Launch 1 with CheckOnStart: runs built-in while background check stages v2.
	installed := make(chan *ota.InstallResult, 1)
	app1 := nsgotest.Start(t, ota.AppWithConfig(builtin, cfg, ota.AppOptions{
		CheckOnStart: true,
		OnUpdateInstalled: func(r *ota.InstallResult) {
			installed <- r
		},
	}))
	if got := app1.Find("id:screen").Text; got != "builtin-v1" {
		t.Fatalf("launch 1 should show builtin-v1, got %q", got)
	}
	deadline := time.Now().Add(3 * time.Second)
	var res *ota.InstallResult
	for res == nil && time.Now().Before(deadline) {
		app1.Advance(10 * time.Millisecond)
		select {
		case res = <-installed:
		default:
			time.Sleep(5 * time.Millisecond)
		}
	}
	if res == nil || res.Status != ota.StatusInstalled || res.Package.App.Build != 2 {
		t.Fatalf("CheckOnStart did not install v2: %+v", res)
	}

	// Launch 2 with ManualHealthConfirm: trial runs v2, stays in trial until ConfirmHealthy is called.
	c2, err := ota.Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	app2 := nsgotest.Start(t, ota.App(builtin, c2, ota.AppOptions{
		ManualHealthConfirm: true,
	}))
	app2.Advance(50 * time.Millisecond)
	if got := app2.Find("id:screen").Text; got != "ota-v2" {
		t.Fatalf("launch 2 should show ota-v2, got %q", got)
	}
	if st := c2.Status(); st.Trial == nil || st.Current != nil {
		t.Fatalf("ManualHealthConfirm should keep v2 in trial until confirmed: %+v", st)
	}
	if err := c2.ConfirmHealthy(); err != nil {
		t.Fatal(err)
	}
	if st := c2.Status(); st.Trial != nil || st.Current == nil || st.Current.Build != 2 {
		t.Fatalf("after ConfirmHealthy: %+v", st)
	}
}
