package ota_test

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/nsgo-dev/nsgo-tsx/pkg/bundler"
	"github.com/nsgo-dev/nsgo-tsx/pkg/nsgopkg"
	"github.com/nsgo-dev/nsgo-tsx/pkg/ota"
	"github.com/nsgo-dev/nsgo-tsx/pkg/tsx"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

const (
	host = "com.example.app"
	// says logs a word as the extension is activated.
	says = `export default async (host) => { await host.log(%q); };`
)

// extension signs an extension of com.example.app.
func extension(t *testing.T, k testKeys, id string, build uint64, source string, change ...func(*nsgopkg.Contents)) []byte {
	t.Helper()
	code, err := bundler.Compile(fstest.MapFS{"App.tsx": {Data: []byte(source)}}, "App.tsx")
	if err != nil {
		t.Fatal(err)
	}
	c := nsgopkg.Contents{App: nsgopkg.App{ID: id, Name: "Demo", Version: fmt.Sprintf("1.0.%d", build), Build: build}, Source: code,
		Extension: &nsgopkg.Extension{Host: host, API: "1.0"}}
	for _, f := range change {
		f(&c)
	}
	data, err := nsgopkg.Build(c, k.release, k.cert)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func extensionsConfig(k testKeys, dir string) ota.ExtensionsConfig {
	return ota.ExtensionsConfig{Dir: dir, AppID: host, API: "1.0", Roots: []ed25519.PublicKey{k.rootPub}}
}

func openExtensions(t *testing.T, c ota.ExtensionsConfig) *ota.Extensions {
	t.Helper()
	x, err := ota.OpenExtensions(c)
	if err != nil {
		t.Fatal(err)
	}
	return x
}

// extensionDir is where a test keeps extensions: on the web, which has no files, a name in localStorage no other test uses.
func extensionDir(t *testing.T) string {
	if runtime.GOOS == "js" {
		return fmt.Sprintf("%s-%d", t.Name(), extensionDirs.Add(1))
	}
	return t.TempDir()
}

var extensionDirs atomic.Int64

// feedClient reaches srv in this process on the web too, where a client without a dialer of its own asks the browser.
func feedClient(srv *httptest.Server) *http.Client {
	transport := srv.Client().Transport.(*http.Transport).Clone()
	transport.DialContext = (&net.Dialer{}).DialContext
	return &http.Client{Transport: transport}
}

// hostApp is an app running extensions: what they logged and what failed.
type hostApp struct {
	*nsgotest.App
	// unloaded is what they had logged when their runtimes ended.
	log, failed, unloaded []string
}

// startHost starts an app that activates x's extensions, and with wait, waits until all were.
func startHost(t *testing.T, x *ota.Extensions, wait bool, o ota.ActivateOptions, views ...func() core.Node) *hostApp {
	t.Helper()
	h := &hostApp{}
	o.Methods = map[string]func(*tsx.ExtensionCall){"log": func(c *tsx.ExtensionCall) {
		word := fmt.Sprint(c.Arg(0))
		h.log = append(h.log, word)
		c.OnUnload(func() { h.unloaded = append(h.unloaded, word) })
		c.Resolve(nil)
	}}
	o.OnError = func(id string, err error) { h.failed = append(h.failed, id+": "+err.Error()) }
	h.App = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		open := core.NewSignal(cx, true)
		return core.View{Children: []core.Node{
			core.View{TestID: "close", OnPress: func(core.PressEvent) { open.Set(false) }, Children: []core.Node{core.Text{Content: "Close"}}},
			core.Show{When: open.Get, Then: func(cx *core.Scope) core.Node {
				state := core.NewSignal(cx, "activating")
				o.OnDone = func() { state.Set("done") }
				if err := x.Activate(cx, o); err != nil {
					t.Error(err)
				}
				children := []core.Node{core.Text{TestID: "state", ContentFunc: state.Get}}
				for _, v := range views {
					children = append(children, v())
				}
				return core.View{Children: children}
			}},
		}}
	})
	if wait {
		h.WaitUntil(10*time.Second, func() bool { return h.Find("id:state").Text == "done" })
	}
	return h
}

// Close ends the scope the extensions are active in.
func (h *hostApp) Close() {
	h.Press("id:close")
	h.WaitForGone("id:state", 10*time.Second)
}

// states describes x's extensions, as "id build state".
func states(x *ota.Extensions) []string {
	var out []string
	for _, e := range x.List() {
		out = append(out, fmt.Sprintf("%s %d %s", strings.TrimPrefix(e.ID, "com.example."), e.Build, e.State))
	}
	return out
}

func mustInstall(t *testing.T, x *ota.Extensions, data []byte) {
	t.Helper()
	if res, err := x.Install(data); err != nil || res.Status != ota.StatusInstalled {
		t.Fatalf("install: %+v, %v", res, err)
	}
}

func TestExtensionsActivateInOrderAndApart(t *testing.T) {
	k := newTestKeys(t)
	x := openExtensions(t, extensionsConfig(k, extensionDir(t)))
	mustInstall(t, x, extension(t, k, "com.example.c", 1, fmt.Sprintf(says, "c")))
	mustInstall(t, x, extension(t, k, "com.example.b", 1, `export default () => { throw new Error("broken"); };`))
	mustInstall(t, x, extension(t, k, "com.example.a", 1, fmt.Sprintf(says, "a")))
	if got := states(x); !slices.Equal(got, []string{"a 1 installed", "b 1 installed", "c 1 installed"}) {
		t.Fatalf("installed %q", got)
	}
	h := startHost(t, x, true, ota.ActivateOptions{})
	if !slices.Equal(h.log, []string{"a", "c"}) || len(h.failed) != 1 || !strings.Contains(h.failed[0], "com.example.b: ") || !strings.Contains(h.failed[0], "broken") {
		t.Errorf("logged %q, failed %q", h.log, h.failed)
	}
	if got := states(x); !slices.Equal(got, []string{"a 1 running", "b 0 failed", "c 1 running"}) {
		t.Errorf("states %q", got)
	}
	if e := x.List()[1]; e.Err == nil || !strings.Contains(e.Err.Error(), "broken") {
		t.Errorf("why b failed: %v", e.Err)
	}
}

// An extension's runtime ends as it fails to activate or is removed, not only as the app closes.
func TestExtensionsUnload(t *testing.T) {
	k := newTestKeys(t)
	x := openExtensions(t, extensionsConfig(k, extensionDir(t)))
	mustInstall(t, x, extension(t, k, "com.example.a", 1, fmt.Sprintf(says, "a")))
	mustInstall(t, x, extension(t, k, "com.example.b", 1, `export default async (host) => { await host.log("b"); throw new Error("broken"); };`))
	mustInstall(t, x, extension(t, k, "com.example.c", 1, fmt.Sprintf(says, "c")))
	h := startHost(t, x, true, ota.ActivateOptions{})
	if !slices.Equal(h.unloaded, []string{"b"}) {
		t.Fatalf("unloaded %q once activated, want the failed one", h.unloaded)
	}
	if err := x.Remove("com.example.a"); err != nil {
		t.Fatal(err)
	}
	h.WaitUntil(5*time.Second, func() bool { return slices.Equal(h.unloaded, []string{"b", "a"}) })
	h.Close()
	h.WaitUntil(5*time.Second, func() bool { return slices.Equal(h.unloaded, []string{"b", "a", "c"}) })
}

func TestExtensionsRefuseWhatDoesNotFit(t *testing.T) {
	k, other := newTestKeys(t), newTestKeys(t)
	x := openExtensions(t, extensionsConfig(k, extensionDir(t)))
	app, _ := buildTestPackage(t, k, "com.example.x", "1.0.0", 1, `export default () => {};`, nsgopkg.Capabilities{})
	for _, c := range []struct {
		name string
		data []byte
		want error
	}{
		{"another host", extension(t, k, "com.example.x", 1, "", func(c *nsgopkg.Contents) { c.Extension.Host = "com.example.other" }), nsgopkg.ErrIncompatible},
		{"a newer API", extension(t, k, "com.example.x", 1, "", func(c *nsgopkg.Contents) { c.Extension.API = "1.1" }), nsgopkg.ErrIncompatible},
		{"wider capabilities", extension(t, k, "com.example.x", 1, "", func(c *nsgopkg.Contents) { c.Capabilities.Clipboard = true }), nsgopkg.ErrIncompatible},
		{"an app", app, nsgopkg.ErrIncompatible},
		{"another root", extension(t, other, "com.example.x", 1, ""), nsgopkg.ErrUntrusted},
	} {
		if _, err := x.Install(c.data); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", c.name, err, c.want)
		}
	}
	if got := x.List(); len(got) != 0 {
		t.Errorf("a refused package is listed: %+v", got)
	}
	// Nor does an app's own client take an extension.
	client, err := ota.Open(ota.Config{Dir: extensionDir(t), AppID: "com.example.x", Roots: []ed25519.PublicKey{k.rootPub}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.InstallPackage(extension(t, k, "com.example.x", 1, "")); !errors.Is(err, nsgopkg.ErrIncompatible) {
		t.Errorf("an app installed an extension as its update: %v", err)
	}
}

func TestExtensionTrialRollsBackAlone(t *testing.T) {
	k := newTestKeys(t)
	dir, appDir := extensionDir(t), extensionDir(t)
	// The app is on trial itself.
	appPackage, _ := buildTestPackage(t, k, host, "1.0.2", 2, `import { mount, Text } from "nsgo"; mount(() => <Text>app</Text>);`, nsgopkg.Capabilities{})
	client, err := ota.Open(ota.Config{Dir: appDir, AppID: host, BuiltinBuild: 1, Roots: []ed25519.PublicKey{k.rootPub}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.InstallPackage(appPackage); err != nil {
		t.Fatal(err)
	}
	config := extensionsConfig(k, dir)
	x := openExtensions(t, config)
	mustInstall(t, x, extension(t, k, "com.example.a", 1, fmt.Sprintf(says, "one")))
	startHost(t, x, true, ota.ActivateOptions{}).Close()

	config.App = client
	x = openExtensions(t, config)
	bad := extension(t, k, "com.example.a", 2, `export default () => { throw new Error("two is broken"); };`)
	mustInstall(t, x, bad)
	if launch, err := client.Prepare(); err != nil || launch.Mode != ota.ModeTrial {
		t.Fatalf("the app's launch: %+v, %v", launch, err)
	}
	h := startHost(t, x, false, ota.ActivateOptions{})
	time.Sleep(50 * time.Millisecond)
	h.Advance(50 * time.Millisecond)
	if len(h.log) != 0 || h.Find("id:state").Text != "activating" {
		t.Errorf("extensions started while the app's launch was on trial: %q", h.log)
	}
	if err := client.ConfirmHealthy(); err != nil {
		t.Fatal(err)
	}
	h.WaitUntil(10*time.Second, func() bool { return h.Find("id:state").Text == "done" })
	if !slices.Equal(h.log, []string{"one"}) || len(h.failed) != 1 || !strings.Contains(h.failed[0], "two is broken") {
		t.Errorf("logged %q, failed %q; want the last build after the failed one", h.log, h.failed)
	}
	if got := states(x); !slices.Equal(got, []string{"a 1 running"}) {
		t.Errorf("states %q", got)
	}
	if s := client.Status(); s.Current == nil || s.Current.Build != 2 || s.Trial != nil {
		t.Errorf("the app's own update: %+v", s)
	}
	// The failed build never runs again.
	if res, err := x.Install(bad); err != nil || res.Status != ota.StatusSkippedBad {
		t.Errorf("installing the failed build again: %+v, %v", res, err)
	}
}

// A build on trial that runs past its limits fails as one that throws does.
func TestExtensionTrialPastItsLimits(t *testing.T) {
	if runtime.GOOS == "js" {
		t.Skip("the browser runs a package's script itself, which nothing can cut")
	}
	for name, c := range map[string]struct {
		source string
		limits tsx.Limits
		want   string
	}{
		"time":   {`export default () => { for (;;) {} };`, tsx.Limits{Load: 10 * time.Second, Call: 100 * time.Millisecond}, tsx.ErrBudget.Error()},
		"memory": {`export default () => { const kept = []; for (;;) kept.push(new Array(1000).fill(kept.length)); };`, tsx.Limits{Load: 10 * time.Second, Call: 30 * time.Second, Memory: 4 << 20}, "memory"},
	} {
		t.Run(name, func(t *testing.T) {
			k := newTestKeys(t)
			x := openExtensions(t, extensionsConfig(k, extensionDir(t)))
			mustInstall(t, x, extension(t, k, "com.example.a", 1, fmt.Sprintf(says, "one")))
			mustInstall(t, x, extension(t, k, "com.example.b", 1, fmt.Sprintf(says, "b")))
			startHost(t, x, true, ota.ActivateOptions{}).Close()
			mustInstall(t, x, extension(t, k, "com.example.a", 2, c.source))
			o := ota.ActivateOptions{Sandbox: tsx.Sandbox{Limits: &c.limits}, Timeout: time.Minute}
			h := startHost(t, x, true, o)
			if len(h.failed) != 1 || !strings.HasPrefix(h.failed[0], "com.example.a: ") || !strings.Contains(h.failed[0], c.want) {
				t.Errorf("failed %q, want a's %s limit once", h.failed, name)
			}
			if !slices.Equal(h.log, []string{"one", "b"}) {
				t.Errorf("logged %q, want a's last build, then b", h.log)
			}
			if got := states(x); !slices.Equal(got, []string{"a 1 running", "b 1 running"}) {
				t.Errorf("states %q", got)
			}
			h.Close()
			// The build is not tried again.
			if h := startHost(t, x, true, ota.ActivateOptions{}); len(h.failed) != 0 || !slices.Equal(h.log, []string{"one", "b"}) {
				t.Errorf("started again: failed %q, logged %q", h.failed, h.log)
			}
		})
	}
}

// An update that arrives after its extension was removed and installed again leaves the new one alone.
func TestExtensionRemovedDuringItsUpdate(t *testing.T) {
	k := newTestKeys(t)
	feed, srv := newMockFeed(t)
	first, next := extension(t, k, "com.example.a", 1, fmt.Sprintf(says, "one")), extension(t, k, "com.example.a", 2, fmt.Sprintf(says, "two"))
	sum := sha256.Sum256(next)
	config := extensionsConfig(k, extensionDir(t))
	var x *ota.Extensions
	packages := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := x.Remove("com.example.a"); err != nil {
			t.Error(err)
		}
		if _, err := x.Install(first); err != nil {
			t.Error(err)
		}
		_, _ = w.Write(next)
	}))
	t.Cleanup(packages.Close)
	feed.mu.Lock()
	feed.manifest = signedManifestJSON(t, k, true, nsgopkg.Manifest{AppID: "com.example.a", Version: "1.0.2", Build: 2, URL: packages.URL + "/a.nsgopkg", SHA256: hex.EncodeToString(sum[:]), Size: uint64(len(next)),
		Extension: &nsgopkg.Extension{Host: host, API: "1.0"}})
	feed.mu.Unlock()
	config.HTTPClient, config.Feed = feedClient(srv), srv.URL+"/manifest.json"
	x = openExtensions(t, config)
	mustInstall(t, x, first)
	if _, err := x.Update(t.Context(), "com.example.a"); !errors.Is(err, ota.ErrNoExtension) {
		t.Errorf("the update of a removed extension: %v", err)
	}
	x = openExtensions(t, config)
	h := startHost(t, x, true, ota.ActivateOptions{})
	if got := states(x); !slices.Equal(got, []string{"a 1 running"}) || !slices.Equal(h.log, []string{"one"}) {
		t.Errorf("states %q, logged %q, failed %q", got, h.log, h.failed)
	}
}

func TestExtensionTrialInterrupted(t *testing.T) {
	k := newTestKeys(t)
	dir := extensionDir(t)
	config := extensionsConfig(k, dir)
	x := openExtensions(t, config)
	mustInstall(t, x, extension(t, k, "com.example.a", 1, `export default (host) => { host.log("started"); return new Promise(() => {}); };`))
	h := startHost(t, x, false, ota.ActivateOptions{})
	h.WaitUntil(10*time.Second, func() bool { return len(h.log) > 0 })
	if got := states(x); !slices.Equal(got, []string{"a 1 trial"}) {
		t.Errorf("states %q", got)
	}
	// What another process finds after this one crashed now.
	crashed := openExtensions(t, config)
	h2 := startHost(t, crashed, true, ota.ActivateOptions{})
	if len(h2.failed) == 0 || !strings.Contains(h2.failed[0], ota.ErrCrashed.Error()) {
		t.Errorf("after a crash: failed %q", h2.failed)
	}
	if got := states(crashed); !slices.Equal(got, []string{"a 0 failed"}) {
		t.Errorf("states after a crash %q", got)
	}
}

func TestExtensionClosedOnTrialIsTriedAgain(t *testing.T) {
	k := newTestKeys(t)
	config := extensionsConfig(k, extensionDir(t))
	x := openExtensions(t, config)
	mustInstall(t, x, extension(t, k, "com.example.a", 1, `export default (host) => { host.log("started"); return new Promise(() => {}); };`))
	h := startHost(t, x, false, ota.ActivateOptions{})
	h.WaitUntil(10*time.Second, func() bool { return len(h.log) > 0 })
	h.Close()
	x = openExtensions(t, config)
	h = startHost(t, x, false, ota.ActivateOptions{Timeout: 100 * time.Millisecond})
	h.WaitUntil(10*time.Second, func() bool { h.Advance(50 * time.Millisecond); return h.Find("id:state").Text == "done" })
	if len(h.log) != 1 || len(h.failed) != 1 || !strings.Contains(h.failed[0], ota.ErrActivateTimeout.Error()) {
		t.Errorf("logged %q, failed %q; want another try, which times out", h.log, h.failed)
	}
}

func TestIncompatibleExtensionsStayInstalled(t *testing.T) {
	k := newTestKeys(t)
	config := extensionsConfig(k, extensionDir(t))
	x := openExtensions(t, config)
	mustInstall(t, x, extension(t, k, "com.example.a", 1, fmt.Sprintf(says, "one")))
	startHost(t, x, true, ota.ActivateOptions{}).Close()
	config.API = "2.0"
	x = openExtensions(t, config)
	h := startHost(t, x, true, ota.ActivateOptions{})
	if got := states(x); !slices.Equal(got, []string{"a 1 incompatible"}) || len(h.log) != 0 || len(h.failed) != 1 {
		t.Errorf("with another API: states %q, logged %q, failed %q", got, h.log, h.failed)
	}
	h.Close()
	config.API = "1.4"
	x = openExtensions(t, config)
	h = startHost(t, x, true, ota.ActivateOptions{})
	if got := states(x); !slices.Equal(got, []string{"a 1 running"}) || !slices.Equal(h.log, []string{"one"}) {
		t.Errorf("with its API again: states %q, logged %q", got, h.log)
	}
}

func TestExtensionUpdatesFromFeeds(t *testing.T) {
	k := newTestKeys(t)
	feed, srv := newMockFeed(t)
	next := extension(t, k, "com.example.a", 2, fmt.Sprintf(says, "two"))
	sum := sha256.Sum256(next)
	m := nsgopkg.Manifest{AppID: "com.example.a", Version: "1.0.2", Build: 2, URL: srv.URL + "/a.nsgopkg", SHA256: hex.EncodeToString(sum[:]), Size: uint64(len(next)),
		Extension: &nsgopkg.Extension{Host: host, API: "1.0"}}
	feed.mu.Lock()
	feed.packages["/a.nsgopkg"] = next
	feed.packages["/feeds/com.example.a.json"] = signedManifestJSON(t, k, true, m)
	feed.manifest = signedManifestJSON(t, k, true, m)
	feed.mu.Unlock()
	for name, change := range map[string]func(*ota.ExtensionsConfig, *nsgopkg.Contents){
		"the app's": func(c *ota.ExtensionsConfig, _ *nsgopkg.Contents) { c.Feed = srv.URL + "/feeds/{id}.json" },
		"its own":   func(_ *ota.ExtensionsConfig, c *nsgopkg.Contents) { c.Extension.Feed = srv.URL + "/manifest.json" },
	} {
		t.Run(name, func(t *testing.T) {
			config := extensionsConfig(k, extensionDir(t))
			config.HTTPClient = feedClient(srv)
			first := extension(t, k, "com.example.a", 1, fmt.Sprintf(says, "one"), func(c *nsgopkg.Contents) { change(&config, c) })
			mustInstall(t, openExtensions(t, config), first)
			// The feed is known after the app started again.
			x := openExtensions(t, config)
			startHost(t, x, true, ota.ActivateOptions{}).Close()
			if m, err := x.Check(t.Context(), "com.example.a"); err != nil || m.Build != 2 {
				t.Fatalf("check: %+v, %v", m, err)
			}
			if res, err := x.Update(t.Context(), "com.example.a"); err != nil || res.Status != ota.StatusInstalled {
				t.Fatalf("update: %+v, %v", res, err)
			}
			if e := x.List()[0]; e.Build != 1 || e.Pending == nil || e.Pending.Build != 2 {
				t.Errorf("after the download: %+v", e)
			}
			h := startHost(t, x, true, ota.ActivateOptions{})
			if got := states(x); !slices.Equal(got, []string{"a 2 running"}) || !slices.Equal(h.log, []string{"two"}) {
				t.Errorf("states %q, logged %q", got, h.log)
			}
		})
	}
	if _, err := openExtensions(t, extensionsConfig(k, extensionDir(t))).Update(t.Context(), "com.example.a"); !errors.Is(err, ota.ErrNoExtension) {
		t.Errorf("updating one that is not installed: %v", err)
	}
	// One for an API the app does not offer is refused before its download.
	m.Extension = &nsgopkg.Extension{Host: host, API: "2.0"}
	feed.mu.Lock()
	feed.packages["/feeds/com.example.a.json"] = signedManifestJSON(t, k, true, m)
	feed.mu.Unlock()
	config := extensionsConfig(k, extensionDir(t))
	config.HTTPClient, config.Feed = feedClient(srv), srv.URL+"/feeds/{id}.json"
	x := openExtensions(t, config)
	mustInstall(t, x, extension(t, k, "com.example.a", 1, fmt.Sprintf(says, "one")))
	hits := feed.pkgHits.Load()
	if _, err := x.Update(t.Context(), "com.example.a"); !errors.Is(err, nsgopkg.ErrIncompatible) || feed.pkgHits.Load()-hits != 1 {
		t.Errorf("an update for another API: %v, after %d requests, want the manifest's alone", err, feed.pkgHits.Load()-hits)
	}
}

func TestShippedExtensions(t *testing.T) {
	k := newTestKeys(t)
	config := extensionsConfig(k, extensionDir(t))
	data := extension(t, k, "com.example.a", 1, fmt.Sprintf(says, "one"))
	config.Packages = [][]byte{data, extension(t, k, "com.example.b", 1, "", func(c *nsgopkg.Contents) { c.Extension.API = "3.0" })}
	x := openExtensions(t, config)
	h := startHost(t, x, true, ota.ActivateOptions{})
	if got := states(x); !slices.Equal(got, []string{"a 1 running", "b 0 incompatible"}) || !slices.Equal(h.log, []string{"one"}) {
		t.Fatalf("states %q, logged %q", got, h.log)
	}
	if err := x.Remove("com.example.a"); err != nil {
		t.Fatal(err)
	}
	if err := x.Remove("com.example.a"); !errors.Is(err, ota.ErrNoExtension) {
		t.Errorf("removing it again: %v", err)
	}
	h.Close()
	// The app starts with it no more, until it is installed again, at the build it had.
	x = openExtensions(t, config)
	if got := states(x); !slices.Equal(got, []string{"b 0 incompatible"}) {
		t.Errorf("a removed extension came back: %q", got)
	}
	mustInstall(t, x, data)
	h = startHost(t, openExtensions(t, config), true, ota.ActivateOptions{})
	if !slices.Equal(h.log, []string{"one"}) {
		t.Errorf("installed again, it logged %q", h.log)
	}
}

func TestExtensionViews(t *testing.T) {
	k := newTestKeys(t)
	x := openExtensions(t, extensionsConfig(k, extensionDir(t)))
	mustInstall(t, x, extension(t, k, "com.example.a", 1, `import { Text } from "nsgo";
export default () => {};
export const Panel = ({ host, name }) => <Text testID="panel">{name + " " + host.apiVersion}</Text>;
export const Broken = () => { throw new Error("no panel"); };`))
	h := startHost(t, x, true, ota.ActivateOptions{},
		func() core.Node { return x.View("com.example.a", "Panel", map[string]any{"name": "Ed"}) },
		func() core.Node { return x.View("com.example.a", "Broken", nil) },
		func() core.Node { return x.View("com.example.none", "Panel", nil) })
	h.WaitUntil(10*time.Second, func() bool {
		return h.Exists("id:panel") && h.Find("id:panel").Text == "Ed 1.0" && len(h.failed) > 0
	})
	if !strings.Contains(h.failed[0], "no panel") {
		t.Errorf("failed %q", h.failed)
	}
	if err := x.Remove("com.example.a"); err != nil {
		t.Fatal(err)
	}
	h.WaitForGone("id:panel", 10*time.Second)
}

func TestActivateOnce(t *testing.T) {
	k := newTestKeys(t)
	x := openExtensions(t, extensionsConfig(k, extensionDir(t)))
	startHost(t, x, true, ota.ActivateOptions{}, func() core.Node {
		return core.Dynamic(func(cx *core.Scope) core.Node {
			if err := x.Activate(cx, ota.ActivateOptions{}); !errors.Is(err, ota.ErrActive) {
				t.Errorf("activated twice: %v", err)
			}
			return nil
		})
	})
}
