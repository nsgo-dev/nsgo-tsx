//go:build !js

package tsx_test

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-tsx/pkg/nsgopkg"
	"github.com/nsgo-dev/nsgo-tsx/pkg/tsx"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// spin runs far past the budgets below, yet ends, so a read that no budget holds fails a test rather than hanging it.
const spin = `const spin = () => { let n = 0; for (let i = 0; i < 1e9; i++) n += i; return n; };
`

var exportLimits = tsx.Limits{Load: time.Second, Call: 100 * time.Millisecond, CallTotal: 5 * time.Second}

// prompt fails the test when fn takes far longer than the budget of a call or two.
func prompt(t *testing.T, what string, fn func()) {
	t.Helper()
	start := time.Now()
	fn()
	if took := time.Since(start); took > 1500*time.Millisecond {
		t.Errorf("%s took %v under a call budget of %v", what, took, exportLimits.Call)
	}
}

// loadExports loads source within limits, giving what its OnError got.
func loadExports(t *testing.T, source string, limits tsx.Limits) (*nsgotest.App, *tsx.Plugin, *[]error) {
	t.Helper()
	p := verified(t, source, nsgopkg.Capabilities{})
	var plugin *tsx.Plugin
	reported := &[]error{}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		var err error
		plugin, err = tsx.Load(cx, p, tsx.Sandbox{Limits: &limits, OnError: func(err error) { *reported = append(*reported, err) }})
		if err != nil {
			t.Fatal(err)
		}
		return core.View{}
	})
	return app, plugin, reported
}

// slowExports are entries whose export bad runs code as it is read.
var slowExports = map[string]string{
	"accessor":           `Object.defineProperty(module.exports, "bad", { get() { spin(); return () => 1; }, enumerable: true });`,
	"inherited accessor": `module.exports = Object.create({ get bad() { spin(); return () => 1; } }); module.exports.good = () => "good";`,
	"proxy":              `module.exports = new Proxy({ good: () => "good", bad: () => 1 }, { get(o, k) { if (k === "bad") spin(); return o[k]; } });`,
	"proxy descriptors":  `module.exports = new Proxy({ good: () => "good", bad: () => 1 }, { getOwnPropertyDescriptor(o, k) { spin(); return Object.getOwnPropertyDescriptor(o, k); }, get(o, k) { if (k === "bad") spin(); return o[k]; } });`,
	"proxy keys":         `module.exports = new Proxy({ good: () => "good", bad: () => 1 }, { ownKeys(o) { spin(); return Reflect.ownKeys(o); }, get(o, k) { if (k === "bad") spin(); return o[k]; } });`,
}

func TestPluginReadsExportsWithinItsBudget(t *testing.T) {
	for name, source := range slowExports {
		t.Run(name, func(t *testing.T) {
			app, plugin, reported := loadExports(t, spin+`module.exports.good = () => "good";`+source, exportLimits)
			prompt(t, "Exports", func() { plugin.Exports() })
			if name != "inherited accessor" && (len(*reported) != 1 || !errors.Is((*reported)[0], tsx.ErrBudget)) {
				t.Errorf("Exports reported %v, want ErrBudget", *reported)
			}
			prompt(t, "Call", func() {
				if _, err := callPlugin(t, app, plugin, "bad"); !errors.Is(err, tsx.ErrBudget) {
					t.Errorf("bad = %v, want ErrBudget", err)
				}
			})
			prompt(t, "CallWithBudget", func() {
				var got error
				if budget := plugin.CallWithBudget("bad", nil, func(_ any, err error) { got = err }); budget != nil {
					t.Error("a call that failed gave a budget to extend")
				}
				if !errors.Is(got, tsx.ErrBudget) {
					t.Errorf("bad = %v, want ErrBudget", got)
				}
			})
			if got, err := callPlugin(t, app, plugin, "good"); err != nil || got != "good" {
				t.Errorf("good = %v, %v", got, err)
			}
		})
	}
}

func TestPluginListsTheExportsItCanRead(t *testing.T) {
	_, plugin, reported := loadExports(t, `module.exports.good = () => "good";
Object.defineProperty(module.exports, "broken", { get() { throw new Error("no"); }, enumerable: true });
module.exports.fine = () => "fine";`, exportLimits)
	if got := plugin.Exports(); !slices.Equal(got, []string{"good", "fine"}) || len(*reported) != 0 {
		t.Fatalf("exports = %v, reported %v", got, *reported)
	}
}

func TestViewReadsItsExportWithinItsBudget(t *testing.T) {
	for name, source := range slowExports {
		t.Run(name, func(t *testing.T) {
			p := verified(t, spin+source, nsgopkg.Capabilities{})
			var failed error
			prompt(t, "the view", func() {
				nsgotest.Start(t, func(cx *core.Scope) core.Node {
					return core.Catch{
						Try: tsx.View{Package: p, Export: "bad", Sandbox: tsx.Sandbox{Limits: &exportLimits}}.Render,
						Fallback: func(_ *core.Scope, err error, _ func()) core.Node {
							failed = err
							return core.View{}
						},
					}
				})
			})
			if !errors.Is(failed, tsx.ErrBudget) {
				t.Errorf("the view failed with %v, want ErrBudget", failed)
			}
		})
	}
}

func TestPluginInterruptEndsReadingAnExport(t *testing.T) {
	stop := errors.New("stopped by the host")
	for name, read := range map[string]func(*tsx.Plugin) error{
		"Call": func(p *tsx.Plugin) (got error) {
			p.Call("bad", nil, func(_ any, err error) { got = err })
			return got
		},
		"Exports": func(p *tsx.Plugin) error { p.Exports(); return p.Err() },
	} {
		t.Run(name, func(t *testing.T) {
			_, plugin, _ := loadExports(t, spin+slowExports["accessor"], tsx.Limits{})
			timer := time.AfterFunc(50*time.Millisecond, func() { plugin.Interrupt(stop) })
			defer timer.Stop()
			prompt(t, name, func() {
				defer func() {
					if x := recover(); x != nil {
						t.Errorf("it panicked with %v", x)
					}
				}()
				if err := read(plugin); !errors.Is(err, stop) {
					t.Errorf("got %v, want the host's reason", err)
				}
			})
			if plugin.Exports() != nil {
				t.Error("a stopped plugin lists exports")
			}
		})
	}
}

// TestPluginReadsResultsWithinItsBudget holds what a call returns, rejects with or throws to the call's budget as Go reads it.
func TestPluginReadsResultsWithinItsBudget(t *testing.T) {
	app, plugin, _ := loadExports(t, spin+`
const slow = (name: string) => Object.defineProperty({ message: "m" }, name, { get() { spin(); return "x"; }, enumerable: true });
const tree = (depth: number): any => depth && { get a() { return tree(depth - 1); }, get b() { return tree(depth - 1); } };
export const result = () => slow("value");
export const wide = () => tree(24);
export const resolved = async () => slow("value");
export const message = () => { throw slow("message"); };
export const code = () => { throw slow("code"); };
export const text = () => { throw { toString() { spin(); return "x"; } }; };
export const rejected = async () => { throw slow("message"); };
export const then = () => Object.defineProperty(Promise.resolve(1), "then", { get() { spin(); } });
export const throws = () => ({ get value() { throw new Error("unreadable"); } });
export const throwsLater = async () => ({ get value() { throw new Error("unreadable"); } });
export const ping = () => "alive";`, exportLimits)
	for _, name := range []string{"result", "wide", "resolved", "message", "code", "text", "rejected", "then"} {
		prompt(t, name, func() {
			if _, err := callPlugin(t, app, plugin, name); !errors.Is(err, tsx.ErrBudget) {
				t.Errorf("%s = %v, want ErrBudget", name, err)
			}
		})
	}
	for _, name := range []string{"throws", "throwsLater"} {
		if _, err := callPlugin(t, app, plugin, name); err == nil || err.Error() != "unreadable" {
			t.Errorf("%s = %v, want what the accessor threw", name, err)
		}
	}
	if got, err := callPlugin(t, app, plugin, "ping"); err != nil || got != "alive" {
		t.Errorf("ping = %v, %v", got, err)
	}
}

func TestExtensionReadsItsActivationWithinItsBudget(t *testing.T) {
	p := extensionPackage(t, spin+`export default () => Object.defineProperty({}, "then", { get() { spin(); } });`)
	h := &tsx.ExtensionHost{ExtensionHost: nsgopkg.ExtensionHost{App: "com.example.app", API: "1.0"}}
	nsgotest.Start(t, func(cx *core.Scope) core.Node {
		plugin, err := tsx.Load(cx, p, tsx.Sandbox{Extension: h, Limits: &exportLimits})
		if err != nil {
			t.Fatal(err)
		}
		prompt(t, "Activate", func() {
			plugin.Activate(func(err error) {
				if !errors.Is(err, tsx.ErrBudget) {
					t.Errorf("activated with %v, want ErrBudget", err)
				}
			})
		})
		return core.View{}
	})
}

// TestPluginErrorsReadWithinItsBudget holds telling of what a plugin threw, as it loads and in a callback, to its budget.
func TestPluginErrorsReadWithinItsBudget(t *testing.T) {
	p := verified(t, spin+`throw { toString() { spin(); return "x"; } };`, nsgopkg.Capabilities{})
	nsgotest.Start(t, func(cx *core.Scope) core.Node {
		prompt(t, "Load", func() {
			_, err := tsx.Load(cx, p, tsx.Sandbox{Limits: &exportLimits})
			if err == nil || err.Error() == "" {
				t.Errorf("Load = %v, want its failure", err)
			}
		})
		return core.View{}
	})
	app, _, reported := loadExports(t, spin+`setTimeout(() => reportError({ get message() { spin(); return "x"; } }), 1);`, exportLimits)
	prompt(t, "reportError", func() { app.Advance(10 * time.Millisecond) })
	if len(*reported) != 1 || !errors.Is((*reported)[0], tsx.ErrBudget) {
		t.Errorf("reported %v, want ErrBudget", *reported)
	}
}

// TestSandboxedViewReadsPropsWithinItsBudget holds decoding a value a binding gives after an event to a slice's budget.
func TestSandboxedViewReadsPropsWithinItsBudget(t *testing.T) {
	for name, prop := range map[string]string{
		"style":  `style={on() ? { get opacity() { spin(); return 1; } } : {}}`,
		"spread": `{...followed}`,
		"label":  `accessibilityLabel={on() ? { toString() { spin(); return "x"; } } : "x"}`,
	} {
		t.Run(name, func(t *testing.T) {
			p := verified(t, `import { mount, signal, View } from "nsgo";
`+spin+`const on = signal(false);
const followed = { get testID() { if (on()) spin(); return "x"; } };
mount(() => <View><View testID="press" style={{ height: 20 }} onPress={() => on.set(true)} /><View `+prop+` /></View>);`, nsgopkg.Capabilities{})
			var failed error
			app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
				return core.Catch{
					Try: tsx.View{Package: p, Sandbox: tsx.Sandbox{Limits: &tsx.Limits{Load: time.Second, Call: 100 * time.Millisecond}}}.Render,
					Fallback: func(_ *core.Scope, err error, _ func()) core.Node {
						failed = err
						return core.View{}
					},
				}
			}, nsgotest.Errors(func(err error) { failed = err }))
			prompt(t, "the press", func() { app.Press("id:press") })
			if !errors.Is(failed, tsx.ErrBudget) {
				t.Errorf("failed with %v, want ErrBudget", failed)
			}
		})
	}
}
