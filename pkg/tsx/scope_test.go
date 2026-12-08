package tsx_test

import (
	"fmt"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/nsgo-tsx/pkg/compiler"
	"github.com/nsgo-dev/nsgo-tsx/pkg/tsx"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

var (
	bundleKey     = core.NewKey("tsx_test.bundle", "none")
	scopedCount   *core.Signal[int]
	scopedHosted  *core.Signal[int]
	scopedRenders []func() core.Node
)

func init() {
	tsx.RegisterFunctions("app/scoped", map[string]any{
		// provided reads what the bundle's scope provides and a signal, which keeps tracking.
		"provided": func(cx *core.Scope) string {
			return fmt.Sprint(bundleKey.Use(cx), " ", scopedCount.Get())
		},
		// host has the app render a JS render function outside the bundle's scope, as a host's plugin.
		"host": func(render func() core.Node) {
			scopedRenders = append(scopedRenders, render)
			scopedHosted.Set(len(scopedRenders))
		},
	})
}

// A registered function's leading scope looks up what the bundle's scope provides both at top level and while a host renders the bundle's JS under its own owner, and what it reads still renders again as it changes.
func TestRegisteredFunctionsRunUnderTheBundlesScope(t *testing.T) {
	bundle := compiler.App(fstest.MapFS{"App.tsx": {Data: []byte(`import { mount, Text } from "nsgo";
import { host, provided } from "app/scoped";
const top = provided();
host(() => <Text testID="hosted">{provided()}</Text>);
mount(() => <Text testID="top">{top}</Text>);`)}}, "App.tsx")
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		scopedCount = core.NewSignal(cx, 0)
		scopedHosted, scopedRenders = core.NewSignal(cx, 0), nil
		inner := cx.Child()
		var mounted core.Node
		inner.Run(func() {
			bundleKey.Provide(inner, "bundle")
			mounted = bundle(inner)
		})
		return core.View{Children: []core.Node{
			mounted,
			core.Dynamic(func(cx *core.Scope) core.Node {
				var nodes core.Group
				for _, render := range scopedRenders[:scopedHosted.Get()] {
					nodes = append(nodes, render())
				}
				return nodes
			}),
		}}
	})
	if got := app.Find("id:top").Text; got != "bundle 0" {
		t.Errorf("at top level the function read %q, want the bundle's", got)
	}
	if got := app.Find("id:hosted").Text; got != "bundle 0" {
		t.Errorf("during the host's render the function read %q, want the bundle's", got)
	}
	app.Post(func() { scopedCount.Set(1) })
	app.Settle()
	if got := app.Find("id:hosted").Text; got != "bundle 1" {
		t.Errorf("after the signal changed the host shows %q, want it read again", got)
	}
}
