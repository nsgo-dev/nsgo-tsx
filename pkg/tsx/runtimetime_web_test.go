//go:build js

package tsx_test

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-tsx/pkg/nsgopkg"
	"github.com/nsgo-dev/nsgo-tsx/pkg/tsx"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

var webReentryProbe struct {
	run func(cb func())
}

func init() {
	tsx.RegisterFunctions("app/web-reentry", map[string]any{
		"bounce": func(cb func()) {
			if webReentryProbe.run != nil {
				webReentryProbe.run(cb)
			}
		},
	})
}

const spinJS = `function spin() { let s = 0; for (let i = 0; i < 4000000; i++) s = (s + Math.imul(i, 3)) | 0; return s; }`

func TestWebViewJSTimeAndEngineTimeModes(t *testing.T) {
	for _, tc := range []struct {
		name       string
		unisolated bool
	}{
		{"isolated", false},
		{"unisolated", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := verified(t, `import { mount, signal, Text } from "nsgo";
`+spinJS+`
const status = signal("idle");
mount(() => <>
	<Text testID="sync" onPress={() => { status.set("sync:" + spin()); }}>{status()}</Text>
	<Text testID="promise" onPress={() => {
		Promise.resolve().then(() => {
			status.set("promise:" + spin());
		});
	}}>promise</Text>
	<Text testID="microtask" onPress={() => {
		queueMicrotask(() => {
			status.set("microtask:" + spin());
		});
	}}>microtask</Text>
</>);`, nsgopkg.Capabilities{})

			var view *tsx.ViewRuntime
			app := nsgotest.Start(t, tsx.View{
				Package: p,
				Sandbox: tsx.Sandbox{
					WebUnisolated: tc.unisolated,
					OnViewRuntime: func(v *tsx.ViewRuntime) { view = v },
				},
			}.Render)
			if view == nil {
				t.Fatal("OnViewRuntime was not called")
			}

			js0, jsOK := view.JSTime()
			eng0, engOK := view.EngineTime()
			if !jsOK || !engOK {
				t.Fatalf("initial availability: jsOK=%v engOK=%v", jsOK, engOK)
			}
			if eng0 < js0 {
				t.Fatalf("initial EngineTime (%v) < JSTime (%v)", eng0, js0)
			}

			// Idle waiting must not charge JSTime or EngineTime.
			time.Sleep(15 * time.Millisecond)
			jsIdle, _ := view.JSTime()
			engIdle, _ := view.EngineTime()
			if jsIdle != js0 || engIdle != eng0 {
				t.Fatalf("idle wait changed times: js %v->%v, eng %v->%v", js0, jsIdle, eng0, engIdle)
			}

			// Synchronous JS event handler.
			app.Press("id:sync")
			js1, _ := view.JSTime()
			eng1, _ := view.EngineTime()
			if js1 <= js0 {
				t.Fatalf("sync JS did not advance JSTime: %v -> %v", js0, js1)
			}
			if eng1 <= eng0 || eng1-eng0 < js1-js0 {
				t.Fatalf("sync JS EngineTime delta (%v) < JSTime delta (%v)", eng1-eng0, js1-js0)
			}

			// Promise.prototype.then reaction.
			app.Press("id:promise")
			app.WaitUntil(2*time.Second, func() bool {
				return app.Find("id:sync").Text != "sync:0" && app.Find("id:sync").Text[:8] == "promise:"
			})
			app.Settle()
			js2, _ := view.JSTime()
			eng2, _ := view.EngineTime()
			if js2 <= js1 {
				t.Fatalf("promise reaction did not advance JSTime: %v -> %v", js1, js2)
			}
			if eng2 <= eng1 {
				t.Fatalf("promise reaction did not advance EngineTime: %v -> %v", eng1, eng2)
			}

			// queueMicrotask callback.
			app.Press("id:microtask")
			app.WaitUntil(2*time.Second, func() bool {
				txt := app.Find("id:sync").Text
				return len(txt) >= 10 && txt[:10] == "microtask:"
			})
			app.Settle()
			js3, _ := view.JSTime()
			eng3, _ := view.EngineTime()
			if js3 <= js2 {
				t.Fatalf("queueMicrotask did not advance JSTime: %v -> %v", js2, js3)
			}
			if eng3 <= eng2 {
				t.Fatalf("queueMicrotask did not advance EngineTime: %v -> %v", eng2, eng3)
			}
		})
	}
}

func TestWebUnisolatedGoPauseAndJSReentry(t *testing.T) {
	p := verified(t, `import { mount, Text } from "nsgo";
import { bounce } from "app/web-reentry";
`+spinJS+`
mount(() => <Text testID="go" onPress={() => bounce(() => { spin(); })}>go</Text>);`, nsgopkg.Capabilities{})

	var view *tsx.ViewRuntime
	var beforeCB, afterCB engineSpan
	var nestedBefore, nestedAfter time.Duration
	webReentryProbe.run = func(cb func()) {
		beforeCB = sampleEngineSpans(view)[0]
		nestedBefore, _ = view.JSTime()
		cb()
		nestedAfter, _ = view.JSTime()
		afterCB = sampleEngineSpans(view)[0]
	}
	t.Cleanup(func() { webReentryProbe.run = nil })

	app := nsgotest.Start(t, tsx.View{
		Package: p,
		Sandbox: tsx.Sandbox{
			WebUnisolated: true,
			Modules:       []string{"app/web-reentry"},
			OnViewRuntime: func(v *tsx.ViewRuntime) { view = v },
		},
	}.Render)

	app.Press("id:go")
	checkEngineSpan(t, beforeCB, true)
	checkEngineSpan(t, afterCB, true)
	if nestedAfter <= nestedBefore {
		t.Fatalf("nested JS reentry did not advance JSTime: %v -> %v", nestedBefore, nestedAfter)
	}
}

func TestWebMultiViewTimeIsolation(t *testing.T) {
	for _, tc := range []struct {
		name       string
		unisolated bool
	}{
		{"isolated", false},
		{"unisolated", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := verified(t, `import { mount, Text, host } from "nsgo";
`+spinJS+`
host.on("run", () => {
	spin();
	Promise.resolve().then(() => {
		spin();
		queueMicrotask(() => {
			spin();
			host.post("done", null);
		});
	});
});
mount(() => <Text testID="first">first</Text>);`, nsgopkg.Capabilities{Host: []string{"done"}})
			q := verified(t, `import { mount } from "nsgo";
mount(() => null);`, nsgopkg.Capabilities{})

			var first, second *tsx.ViewRuntime
			var secondJSAtDone, secondEngAtDone time.Duration
			done := false
			ch := core.NewHost()
			ch.Handle("done", func(*core.HostCall) {
				secondJSAtDone, _ = second.JSTime()
				secondEngAtDone, _ = second.EngineTime()
				done = true
			})

			app := nsgotest.Start(t, func(*core.Scope) core.Node {
				return core.View{Children: []core.Node{
					tsx.View{
						Package: p,
						Sandbox: tsx.Sandbox{
							Host:          ch,
							WebUnisolated: tc.unisolated,
							OnViewRuntime: func(v *tsx.ViewRuntime) { first = v },
						},
					},
					tsx.View{
						Package: q,
						Sandbox: tsx.Sandbox{
							WebUnisolated: tc.unisolated,
							OnViewRuntime: func(v *tsx.ViewRuntime) { second = v },
						},
					},
				}}
			})

			firstJS0, _ := first.JSTime()
			firstEng0, _ := first.EngineTime()
			secondJS0, _ := second.JSTime()
			secondEng0, _ := second.EngineTime()

			app.Post(func() { _ = ch.Send("run", nil) })
			app.WaitUntil(2*time.Second, func() bool { return done })
			app.Settle()

			firstJS1, _ := first.JSTime()
			firstEng1, _ := first.EngineTime()
			secondJS1, _ := second.JSTime()

			firstJSDelta := firstJS1 - firstJS0
			firstEngDelta := firstEng1 - firstEng0
			if firstJSDelta <= 0 || firstEngDelta <= 0 {
				t.Fatalf("first view did not record work: js %v->%v, eng %v->%v", firstJS0, firstJS1, firstEng0, firstEng1)
			}
			// nsgotest enables CheckCommits, whose full verification pass walks
			// every mounted node (including untouched sibling views) without
			// suspending ObserveWork. Under Chromium's ~100µs performance.now()
			// coarsening, that brief verification visit can round up to one or
			// two ~100µs ticks on second.EngineTime while second.JSTime stays
			// strictly unchanged.
			const maxCheckCommitNoise = time.Millisecond
			secondEngDelta := secondEngAtDone - secondEng0
			if secondJSAtDone != secondJS0 || secondJS1 != secondJS0 ||
				secondEngDelta < 0 || secondEngDelta > maxCheckCommitNoise || secondEngDelta*4 >= firstEngDelta {
				t.Fatalf("second view was charged by first view: js %v->%v (done %v), eng %v->%v (first eng +%v)",
					secondJS0, secondJS1, secondJSAtDone, secondEng0, secondEngAtDone, firstEngDelta)
			}
		})
	}
}

func TestWebIsolatedPluginJSTime(t *testing.T) {
	p := verified(t, spinJS+`
export function work() { return spin(); }`, nsgopkg.Capabilities{})
	var plugin *tsx.Plugin
	var loadErr error
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		plugin, loadErr = tsx.Load(cx, p, tsx.Sandbox{})
		return core.View{}
	})
	if loadErr != nil {
		t.Fatal(loadErr)
	}
	before, ok := plugin.JSTime()
	if !ok {
		t.Fatal("isolated plugin JSTime reported unavailable")
	}
	if _, err := callPlugin(t, app, plugin, "work"); err != nil {
		t.Fatal(err)
	}
	after, ok := plugin.JSTime()
	if !ok || after <= before {
		t.Fatalf("isolated plugin JSTime = %v -> %v (ok=%v)", before, after, ok)
	}
}
