//go:build js

package tsx_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-tsx/pkg/nsgopkg"
	"github.com/nsgo-dev/nsgo-tsx/pkg/tsx"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// isolatedLimits give a guest that never replies away as ErrBudget.
var isolatedLimits = tsx.Limits{Load: 5 * time.Second, Call: 2 * time.Second}

// loadIsolated loads source in an iframe of its own.
func loadIsolated(t *testing.T, source string) (*nsgotest.App, *tsx.Plugin) {
	t.Helper()
	p := verified(t, source, nsgopkg.Capabilities{})
	var plugin *tsx.Plugin
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		var err error
		if plugin, err = tsx.Load(cx, p, tsx.Sandbox{Limits: &isolatedLimits}); err != nil {
			t.Fatal(err)
		}
		return core.View{}
	})
	return app, plugin
}

// TestWebIsolatedPluginListsTheExportsItCanRead leaves out exports that throw as they are listed, and calls the others.
func TestWebIsolatedPluginListsTheExportsItCanRead(t *testing.T) {
	for name, test := range map[string]struct {
		source string
		want   []string
	}{
		"accessor": {`module.exports.good = () => "good";
Object.defineProperty(module.exports, "broken", { get() { throw new Error("no"); }, enumerable: true });
module.exports.fine = () => "fine";`, []string{"good", "fine"}},
		"proxy": {`module.exports = new Proxy({ good: () => "good", broken: () => 1 }, { get(o, k) { if (k === "broken") throw new Error("no"); return o[k]; } });`, []string{"good"}},
		"keys":  {`module.exports = new Proxy({}, { ownKeys() { throw new Error("no"); } });`, nil},
	} {
		t.Run(name, func(t *testing.T) {
			app, plugin := loadIsolated(t, test.source)
			if got := plugin.Exports(); !slices.Equal(got, test.want) {
				t.Errorf("exports = %v, want %v", got, test.want)
			}
			if len(test.want) == 0 {
				return
			}
			if got, err := callPlugin(t, app, plugin, "good"); err != nil || got != "good" {
				t.Errorf("good = %v, %v", got, err)
			}
			if _, err := callPlugin(t, app, plugin, "broken"); !errors.Is(err, tsx.ErrNoExport) {
				t.Errorf("broken = %v, want ErrNoExport", err)
			}
		})
	}
}

// TestWebIsolatedPluginCallsFailWithWhatIsThrown fails a call with what looking up its export, or reading what it returned, threw.
func TestWebIsolatedPluginCallsFailWithWhatIsThrown(t *testing.T) {
	app, plugin := loadIsolated(t, `let armed = false;
module.exports.arm = () => { armed = true; return "armed"; };
Object.defineProperty(module.exports, "lookup", { get() { if (armed) throw new Error("lookup failed"); return () => 1; }, enumerable: true });
module.exports.then = () => ({ get then() { throw new Error("then failed"); } });
module.exports.thenable = () => ({ then() { throw new Error("thenable failed"); } });
module.exports.hostile = () => { throw { get message() { throw new Error("no"); } }; };`)
	if got, err := callPlugin(t, app, plugin, "arm"); err != nil || got != "armed" {
		t.Fatalf("arm = %v, %v", got, err)
	}
	for name, want := range map[string]string{
		"lookup": "lookup failed", "then": "then failed", "thenable": "thenable failed", "hostile": "cannot be read",
	} {
		if got, err := callPlugin(t, app, plugin, name); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s = %v, %v, want %q", name, got, err, want)
		}
	}
	if got, err := callPlugin(t, app, plugin, "arm"); err != nil || got != "armed" {
		t.Errorf("arm again = %v, %v", got, err)
	}
}

// TestWebIsolatedViewFailsWithWhatItsExportThrows gives a view's boundary what reading its export threw.
func TestWebIsolatedViewFailsWithWhatItsExportThrows(t *testing.T) {
	p := verified(t, `Object.defineProperty(module.exports, "Panel", { get() { throw new Error("no panel"); }, enumerable: true });`, nsgopkg.Capabilities{})
	var failed error
	nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return core.Catch{
			Try: tsx.View{Package: p, Export: "Panel", Sandbox: tsx.Sandbox{Limits: &isolatedLimits}}.Render,
			Fallback: func(_ *core.Scope, err error, _ func()) core.Node {
				failed = err
				return core.View{}
			},
		}
	})
	if failed == nil || !strings.Contains(failed.Error(), "no panel") {
		t.Errorf("the view failed with %v, want what its export threw", failed)
	}
}
