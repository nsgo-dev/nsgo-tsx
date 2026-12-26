package ota

import (
	"crypto/ed25519"
	"runtime"
	"testing"
	"testing/fstest"
	"time"

	"github.com/nsgo-dev/nsgo-tsx/pkg/bundler"
	"github.com/nsgo-dev/nsgo-tsx/pkg/nsgopkg"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// What the engine's goroutine calls waits neither for a package being installed, updated or removed nor for a client that verifies or writes one.
func TestEngineDoesNotWaitForPackages(t *testing.T) {
	key, err := nsgopkg.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	const id = "com.example.a"
	code, err := bundler.Compile(fstest.MapFS{"App.tsx": {Data: []byte("export default () => {};")}}, "App.tsx")
	if err != nil {
		t.Fatal(err)
	}
	release, err := nsgopkg.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	cert, err := nsgopkg.Certify(key, release.Public().(ed25519.PublicKey), []string{id}, time.Now().Add(-time.Hour), time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	data, err := nsgopkg.Build(nsgopkg.Contents{App: nsgopkg.App{ID: id, Name: "A", Version: "1.0.0", Build: 1},
		Extension: &nsgopkg.Extension{Host: "com.example.app", API: "1.0"}, Source: code}, release, cert)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.Name() // on the web, which has no files, a name in localStorage
	if runtime.GOOS != "js" {
		dir = t.TempDir()
	}
	x, err := OpenExtensions(ExtensionsConfig{Dir: dir, AppID: "com.example.app", API: "1.0", Roots: []ed25519.PublicKey{key.Public().(ed25519.PublicKey)}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := x.Install(data); err != nil {
		t.Fatal(err)
	}
	e, err := x.lookup(id)
	if err != nil {
		t.Fatal(err)
	}
	x.ops.Lock()
	e.client.mu.Lock()
	locked := true
	unlock := func() {
		if locked {
			locked = false
			e.client.mu.Unlock()
			x.ops.Unlock()
		}
	}
	// Before the app closes, which puts an undecided trial back.
	late := time.AfterFunc(10*time.Second, func() { panic("the engine's goroutine waits for a package") })
	defer late.Stop()
	defer unlock()
	var listed []Extension
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		if err := x.Activate(cx, ActivateOptions{}); err != nil {
			t.Error(err)
		}
		listed = x.List()
		return core.View{Children: []core.Node{x.View(id, "Panel", nil), core.Text{TestID: "shown", Content: "shown"}}}
	})
	app.WaitFor("id:shown", 5*time.Second)
	if len(listed) != 1 || listed[0].Build != 1 || listed[0].Pending == nil {
		t.Errorf("listed %+v", listed)
	}
	unlock()
	app.WaitUntil(5*time.Second, func() bool { return x.List()[0].State == ExtensionRunning })
}
