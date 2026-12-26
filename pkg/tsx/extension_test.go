package tsx_test

import (
	"crypto/ed25519"
	"errors"
	"fmt"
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

const extensionWait = 10 * time.Second

// extensionPackage compiles source, signs it as the extension com.example.clock of com.example.app and verifies it.
func extensionPackage(t *testing.T, source string) *nsgopkg.Package {
	t.Helper()
	code, err := bundler.Compile(fstest.MapFS{"App.tsx": {Data: []byte(source)}}, "App.tsx")
	if err != nil {
		t.Fatal(err)
	}
	root, _ := nsgopkg.GenerateKey()
	release, _ := nsgopkg.GenerateKey()
	cert, err := nsgopkg.Certify(root, release.Public().(ed25519.PublicKey), []string{"com.example.*"}, time.Now().Add(-time.Hour), time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	data, err := nsgopkg.Build(nsgopkg.Contents{App: nsgopkg.App{ID: "com.example.clock", Build: 1}, Source: code,
		Extension: &nsgopkg.Extension{Host: "com.example.app", API: "1.0"}}, release, cert)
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

// loadExtension loads p under h and activates it, showing what activating it gave.
func loadExtension(t *testing.T, p *nsgopkg.Package, h *tsx.ExtensionHost, loaded func(*core.Scope, *tsx.Plugin)) *nsgotest.App {
	t.Helper()
	return nsgotest.Start(t, func(cx *core.Scope) core.Node {
		state := core.NewSignal(cx, "activating")
		plugin, err := tsx.Load(cx, p, tsx.Sandbox{Extension: h})
		if err != nil {
			state.Set(err.Error())
		} else {
			if loaded != nil {
				loaded(cx, plugin)
			}
			plugin.Activate(func(err error) {
				if err != nil {
					state.Set("failed: " + err.Error())
					return
				}
				state.Set("active")
			})
		}
		return core.Text{TestID: "state", ContentFunc: state.Get}
	})
}

func TestExtensionGetsItsHostsAPI(t *testing.T) {
	p := extensionPackage(t, `export default async function activate(host) {
	if (host.apiVersion !== "1.3" || host.app.name !== "Notes") throw new Error("values " + JSON.stringify(host));
	try { host.app.name = "x"; } catch (e) {}
	if (host.app.name !== "Notes" || !Object.isFrozen(host)) throw new Error("the API can be changed");
	const sum = await host.math.add(1, 2);
	await host.commands.add({ title: "Sum " + sum, run: async (n) => ({ twice: n * 2 }), fail: () => { throw new Error("no"); } });
	let refused = "";
	try { await host.commands.refuse(); } catch (e) { refused = e.message; }
	await host.log(refused);
}`)
	var title, logged, twice, failed string
	var caller nsgopkg.App
	unloaded := false
	var run *tsx.ExtensionFunc
	h := &tsx.ExtensionHost{
		ExtensionHost: nsgopkg.ExtensionHost{App: "com.example.app", API: "1.3"},
		Values:        map[string]any{"app": map[string]any{"name": "Notes"}},
		Methods: map[string]func(*tsx.ExtensionCall){
			"math.add": func(c *tsx.ExtensionCall) { c.Resolve(c.Arg(0).(float64) + c.Arg(1).(float64)) },
			"commands.add": func(c *tsx.ExtensionCall) {
				caller = c.Extension
				command := c.Arg(0).(map[string]any)
				title, _ = command["title"].(string)
				run, _ = command["run"].(*tsx.ExtensionFunc)
				c.OnUnload(func() { unloaded = true })
				c.Resolve(nil)
				command["fail"].(*tsx.ExtensionFunc).Call(nil, func(_ any, err error) { failed = fmt.Sprint(err) })
			},
			"commands.refuse": func(c *tsx.ExtensionCall) { c.Reject(errors.New("not allowed")) },
			"log":             func(c *tsx.ExtensionCall) { logged, _ = c.Arg(0).(string); c.Resolve(nil) },
		},
	}
	var plugin *tsx.Plugin
	var exports []string
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		state := core.NewSignal(cx, "activating")
		var err error
		if plugin, err = tsx.Load(cx, p, tsx.Sandbox{Extension: h}); err != nil {
			t.Error(err)
			return nil
		}
		plugin.Activate(func(err error) {
			exports = plugin.Exports()
			state.Set(fmt.Sprint(err))
			run.Call([]any{21}, func(v any, err error) {
				twice = fmt.Sprint(v, err)
				state.Set("called")
			})
		})
		return core.View{Children: []core.Node{
			core.Text{TestID: "state", ContentFunc: state.Get},
			core.View{TestID: "close", OnPress: func(core.PressEvent) {
				plugin.Close()
				run.Call(nil, func(_ any, err error) { state.Set(fmt.Sprint(err)) })
			}, Children: []core.Node{core.Text{Content: "Close"}}},
		}}
	})
	app.WaitUntil(extensionWait, func() bool { return app.Find("id:state").Text == "called" && failed != "" })
	if title != "Sum 3" || caller.ID != "com.example.clock" || logged != "not allowed" || twice != "map[twice:42] <nil>" || !strings.Contains(failed, "no") {
		t.Errorf("title %q, caller %q, logged %q, twice %q, failed %q", title, caller.ID, logged, twice, failed)
	}
	if strings.Contains(strings.Join(exports, " "), "__nsgo") {
		t.Errorf("the exports list the runtime's own: %q", exports)
	}
	app.Press("id:close")
	app.WaitUntil(extensionWait, func() bool { return app.Find("id:state").Text == tsx.ErrPluginClosed.Error() })
	if !unloaded {
		t.Error("OnUnload did not run as the extension was unloaded")
	}
}

func TestExtensionActivationFailures(t *testing.T) {
	h := &tsx.ExtensionHost{ExtensionHost: nsgopkg.ExtensionHost{App: "com.example.app", API: "1.0"}}
	for _, c := range []struct{ name, source, want string }{
		{"throws", `export default function () { throw new Error("broken"); }`, "broken"},
		{"rejects", `export default async function () { throw new Error("rejected"); }`, "rejected"},
		{"has no default export", `export const x = 1;`, "no default export"},
	} {
		t.Run(c.name, func(t *testing.T) {
			app := loadExtension(t, extensionPackage(t, c.source), h, nil)
			app.WaitUntil(extensionWait, func() bool { return app.Find("id:state").Text != "activating" })
			if got := app.Find("id:state").Text; !strings.HasPrefix(got, "failed: ") || !strings.Contains(got, c.want) {
				t.Errorf("state %q, want a failure naming %q", got, c.want)
			}
		})
	}
}

func TestExtensionNeedsItsHost(t *testing.T) {
	p := extensionPackage(t, `export default () => {};`)
	for name, h := range map[string]*tsx.ExtensionHost{
		"no host":      nil,
		"another host": {ExtensionHost: nsgopkg.ExtensionHost{App: "com.example.other", API: "1.0"}},
		"another API":  {ExtensionHost: nsgopkg.ExtensionHost{App: "com.example.app", API: "2.0"}},
	} {
		var err error
		nsgotest.Start(t, func(cx *core.Scope) core.Node {
			_, err = tsx.Load(cx, p, tsx.Sandbox{Extension: h})
			return core.Text{Content: "host"}
		})
		if !errors.Is(err, nsgopkg.ErrIncompatible) {
			t.Errorf("%s: %v, want ErrIncompatible", name, err)
		}
		if name == "no host" {
			// Nor does it run as an app.
			err = nil
			nsgotest.Start(t, func(cx *core.Scope) core.Node {
				return core.Catch{Try: tsx.View{Package: p}.Render, Fallback: func(_ *core.Scope, e error, _ func()) core.Node { err = e; return nil }}
			})
			if !errors.Is(err, nsgopkg.ErrIncompatible) {
				t.Errorf("a view without a host: %v, want ErrIncompatible", err)
			}
		}
	}
}

func TestExtensionViewGetsTheAPI(t *testing.T) {
	p := extensionPackage(t, `import { signal, Text } from "nsgo";
export default () => {};
export function Panel({ host, title }) {
	const name = signal("");
	host.user().then((n) => name.set(n));
	return <Text testID="panel">{() => title + " " + host.apiVersion + " " + name()}</Text>;
}`)
	h := &tsx.ExtensionHost{ExtensionHost: nsgopkg.ExtensionHost{App: "com.example.app", API: "1.0"},
		Methods: map[string]func(*tsx.ExtensionCall){"user": func(c *tsx.ExtensionCall) { c.Resolve("Ed") }}}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return tsx.View{Package: p, Export: "Panel", Props: map[string]any{"title": "Hello"}, Sandbox: tsx.Sandbox{Extension: h}}
	})
	app.WaitUntil(extensionWait, func() bool { return app.Exists("id:panel") && app.Find("id:panel").Text == "Hello 1.0 Ed" })
}
