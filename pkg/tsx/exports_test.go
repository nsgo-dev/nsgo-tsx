package tsx_test

import (
	"crypto/ed25519"
	"slices"
	"testing"
	"testing/fstest"
	"time"

	"github.com/nsgo-dev/nsgo-tsx/pkg/bundler"
	"github.com/nsgo-dev/nsgo-tsx/pkg/nsgopkg"
	"github.com/nsgo-dev/nsgo-tsx/pkg/tsx"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// verifiedFiles is verified for a package of several files, whose entry is App.tsx.
func verifiedFiles(t *testing.T, files map[string]string) *nsgopkg.Package {
	t.Helper()
	fsys := fstest.MapFS{}
	for name, source := range files {
		fsys[name] = &fstest.MapFile{Data: []byte(source)}
	}
	code, err := bundler.Compile(fsys, "App.tsx")
	if err != nil {
		t.Fatal(err)
	}
	root, _ := nsgopkg.GenerateKey()
	release, _ := nsgopkg.GenerateKey()
	cert, err := nsgopkg.Certify(root, release.Public().(ed25519.PublicKey), []string{"com.example.*"}, time.Now().Add(-time.Hour), time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	data, err := nsgopkg.Build(nsgopkg.Contents{App: nsgopkg.App{ID: "com.example.plugin", Build: 1}, Source: code}, release, cert)
	if err != nil {
		t.Fatal(err)
	}
	trust := nsgopkg.NewTrust()
	trust.AddRoot(root.Public().(ed25519.PublicKey))
	p, err := trust.Verify(data)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// TestPluginExportsKeepTheirBindings holds functions, re-exported ones and bindings assigned later to being listed and called, and results to reading their accessors.
func TestPluginExportsKeepTheirBindings(t *testing.T) {
	p := verifiedFiles(t, map[string]string{
		"App.tsx": `export { add, add as sum } from "./math";
export * from "./text";
export const version = 3;
export let later: any = "not yet";
export function assign() { later = () => "assigned"; return true; }
export async function wait() { await null; return { get value() { return 7; } }; }
export function refuse() { const e: any = new Error("refused"); e.code = "ERR_NO"; throw e; }
export default () => "default";`,
		"math.ts": `export const add = () => 1 + 2;`,
		"text.ts": `export function shout() { return { get text() { return "HI"; }, list: [1, { deep: true }] }; }`,
	})
	limits := tsx.DefaultLimits
	limits.CallTotal = 30 * time.Second
	var plugin *tsx.Plugin
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		var err error
		if plugin, err = tsx.Load(cx, p, tsx.Sandbox{WebUnisolated: true, Limits: &limits}); err != nil {
			t.Fatal(err)
		}
		return core.View{}
	})
	names := func() []string { return slices.Sorted(slices.Values(plugin.Exports())) }
	if got, want := names(), []string{"add", "assign", "default", "refuse", "shout", "sum", "wait"}; !slices.Equal(got, want) {
		t.Fatalf("exports = %v, want %v", got, want)
	}
	for _, name := range []string{"add", "sum"} {
		if got, err := callPlugin(t, app, plugin, name); err != nil || got != int64(3) {
			t.Fatalf("%s = %v, %v", name, got, err)
		}
	}
	if got, err := callPlugin(t, app, plugin, "default"); err != nil || got != "default" {
		t.Fatalf("default = %v, %v", got, err)
	}
	got, err := callPlugin(t, app, plugin, "shout")
	if m, _ := got.(map[string]any); err != nil || m["text"] != "HI" || len(m["list"].([]any)) != 2 {
		t.Fatalf("shout = %v, %v", got, err)
	}
	got, err = callPlugin(t, app, plugin, "wait")
	if m, _ := got.(map[string]any); err != nil || m["value"] != int64(7) {
		t.Fatalf("wait = %v, %v", got, err)
	}
	if _, err := callPlugin(t, app, plugin, "refuse"); core.ErrorCode(err) != "ERR_NO" {
		t.Fatalf("refuse = %v", err)
	}
	if _, err := callPlugin(t, app, plugin, "assign"); err != nil {
		t.Fatal(err)
	}
	if got, err := callPlugin(t, app, plugin, "later"); err != nil || got != "assigned" {
		t.Fatalf("later = %v, %v", got, err)
	}
	if !slices.Contains(names(), "later") {
		t.Fatalf("exports = %v, want later among them", names())
	}
}
