//go:build nsgodev

package ota

import (
	"crypto/ed25519"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/nsgo-dev/nsgo-tsx/pkg/bundler"
	"github.com/nsgo-dev/nsgo-tsx/pkg/nsgopkg"
	"github.com/nsgo-dev/nsgo-tsx/pkg/tsx"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// TestDevServerReloadsExtensions serves an extension as nsgo dev does after a save: the running app unloads it and activates it anew.
func TestDevServerReloadsExtensions(t *testing.T) {
	compile := func(word string) string {
		code, err := bundler.Compile(fstest.MapFS{"App.tsx": {Data: fmt.Appendf(nil, `export default async (host) => { await host.log(%q); };`, word)}}, "App.tsx")
		if err != nil {
			t.Fatal(err)
		}
		data, err := json.Marshal(devPackage{App: nsgopkg.App{ID: "com.example.a", Name: "A", Version: "1.0.0", Build: 1},
			Extension: nsgopkg.Extension{Host: "com.example.app", API: "1.0"}, Source: code})
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	first, next := compile("one"), compile("two")
	send := make(chan string, 1)
	mux := http.NewServeMux()
	mux.HandleFunc("/_nsgo/events", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: hello\n\n")
		w.(http.Flusher).Flush()
		select {
		case msg := <-send:
			fmt.Fprintf(w, "data: %s\n\n", msg)
			w.(http.Flusher).Flush()
		case <-r.Context().Done():
		}
	})
	mux.HandleFunc("/_nsgo/plugin/tsx/extension:com.example.a", func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, next) })
	srv := httptest.NewServer(mux)
	defer srv.Close()
	defer srv.CloseClientConnections()
	t.Setenv("NSGO_DEV_SERVER", srv.URL)
	t.Cleanup(func() { devExtensions = nil })
	DeclareDevExtension(first)

	key, err := nsgopkg.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	x, err := OpenExtensions(ExtensionsConfig{Dir: t.TempDir(), AppID: "com.example.app", API: "1.0", Roots: publicKeys(key)})
	if err != nil {
		t.Fatal(err)
	}
	unloaded := 0
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		log := core.NewSignal(cx, "")
		if err := x.Activate(cx, ActivateOptions{Methods: map[string]func(*tsx.ExtensionCall){"log": func(c *tsx.ExtensionCall) {
			log.Set(strings.TrimSpace(log.GetUntracked() + " " + c.Arg(0).(string)))
			c.OnUnload(func() { unloaded++ })
			c.Resolve(nil)
		}}}); err != nil {
			t.Error(err)
		}
		return core.Text{TestID: "log", ContentFunc: log.Get}
	})
	app.WaitUntil(5*time.Second, func() bool { return app.Find("id:log").Text == "one" })
	send <- "tsx extension:com.example.a"
	app.WaitUntil(5*time.Second, func() bool { return app.Find("id:log").Text == "one two" })
	if unloaded != 1 {
		t.Errorf("the build before was unloaded %d times, want 1", unloaded)
	}
	app.WaitUntil(5*time.Second, func() bool { l := x.List(); return len(l) == 1 && l[0].State == ExtensionRunning })
}

func publicKeys(key ed25519.PrivateKey) []ed25519.PublicKey {
	return []ed25519.PublicKey{key.Public().(ed25519.PublicKey)}
}
