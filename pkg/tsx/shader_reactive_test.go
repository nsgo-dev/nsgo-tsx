//go:build !js

package tsx

import (
	"errors"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// shadersAvailable answers a signal: what the build compiles, and false
// for good once a shader of the runtime finds the platform cannot draw.
func TestShadersAvailableTurnsOffForGood(t *testing.T) {
	nsgotest.Start(t, func(cx *core.Scope) core.Node {
		r := newRuntime(cx)
		runs := 0
		r.vm.Set("ran", func() { runs++ })
		if _, err := r.vm.RunString(`
			const nsgo = require("nsgo");
			const ok = nsgo.computed(() => { ran(); return nsgo.shadersAvailable() });
		`); err != nil {
			t.Fatal(err)
		}
		read := func() bool {
			t.Helper()
			v, err := r.vm.RunString("ok()")
			if err != nil {
				t.Fatal(err)
			}
			return v.ToBoolean()
		}
		if got, want := read(), compilesShaders(); got != want || runs != 1 {
			t.Fatalf("shadersAvailable() is %v after %d runs, want %v after 1", got, runs, want)
		}
		// An error that is not the platform's leaves the answer as it was.
		r.shaderError(errors.New("no such uniform"))
		if got := read(); got != compilesShaders() || runs != 1 {
			t.Fatalf("an unrelated error changed shadersAvailable() to %v in %d runs", got, runs)
		}
		r.shaderError(core.Unavailable("no GPU"))
		if got := read(); got || runs != 2 {
			t.Fatalf("a shader that cannot open the GPU left shadersAvailable() %v, %d runs", got, runs)
		}
		// For good: a later read keeps it false and re-runs nothing.
		if got := read(); got || runs != 2 {
			t.Fatalf("shadersAvailable() is %v in %d runs after the GPU went away", got, runs)
		}
		return core.View{}
	})
}

// Every shader element hands its program's errors to the runtime, so one
// that cannot run turns shadersAvailable() off.
func TestShaderFacesHearTheirErrors(t *testing.T) {
	nsgotest.Start(t, func(cx *core.Scope) core.Node {
		for name, onError := range map[string]func(core.Node) func(error){
			"Shader":           func(n core.Node) func(error) { return n.(core.Shader).OnError },
			"ShaderEffect":     func(n core.Node) func(error) { return n.(core.ShaderEffect).OnError },
			"ShaderTransition": func(n core.Node) func(error) { return n.(core.ShaderTransition).OnError },
			"ScreenEffect":     func(n core.Node) func(error) { return n.(core.ScreenEffect).OnError },
			"ScreenTransition": func(n core.Node) func(error) { return n.(core.ScreenTransition).OnError },
		} {
			t.Run(name, func(t *testing.T) {
				r := newRuntime(cx.Child())
				n := r.newFaceNode(name, hostFaces[strings.ToLower(name)], nil)
				n.signal("source").Set(r.vm.ToValue("fn shade(uv: vec2f) -> vec4f { return vec4f(uv, 0, 1); }"))
				err := onError(n.face(n.props))
				if err == nil {
					t.Fatalf("%s hands the runtime no shader error", name)
				}
				err(core.Unavailable("no GPU"))
				if av := r.vm.ToObject(r.require("nsgo")).Get("shadersAvailable"); r.call(av).ToBoolean() {
					t.Errorf("%s: a shader that cannot open the GPU left shadersAvailable() true", name)
				}
			})
		}
		return core.View{}
	})
}
