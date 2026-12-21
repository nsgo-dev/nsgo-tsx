package tsx

import (
	"testing"
	"time"
	"unsafe"

	"github.com/nsgo-dev/nsgo-tsx/internal/js"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// TestNodeIsSmall guards the renderer node's size: a node holds one kind's
// props behind a pointer, not every kind's, so 1,000 rows stay small in the
// heap.
func TestNodeIsSmall(t *testing.T) {
	const max = 96
	got := unsafe.Sizeof(node{})
	t.Logf("node is %d bytes", got)
	if got > max {
		t.Errorf("node is %d bytes, want at most %d", got, max)
	}
}

// TestMeasureWithoutRefResolvesNull checks that Measure on a node with no core
// ref (such as raw text or a region) resolves to null instead of panicking.
func TestMeasureWithoutRefResolvesNull(t *testing.T) {
	done := make(chan js.Value, 1)
	nsgotest.Start(t, func(cx *core.Scope) core.Node {
		r := newRuntime(cx)
		p := r.newRaw("hi").Measure()
		if err := r.vm.Set("p", p); err != nil {
			t.Fatal(err)
		}
		if err := r.vm.Set("settled", func(call js.FunctionCall) js.Value {
			done <- call.Argument(0)
			return js.Undefined()
		}); err != nil {
			t.Fatal(err)
		}
		if _, err := r.vm.RunString("p.then(settled)"); err != nil {
			t.Fatal(err)
		}
		return core.View{}
	})
	select {
	case got := <-done:
		if got == nil || !got.StrictEquals(js.Null()) {
			t.Fatalf("Measure() result = %v, want null", got)
		}
	case <-time.After(time.Second):
		t.Fatal("Measure() promise did not settle")
	}
}

// TestUnsettingScrollHorizontalClearsAxis checks that clearing a Scroll's
// horizontal prop also clears the cached horizontal axis on the node.
func TestUnsettingScrollHorizontalClearsAxis(t *testing.T) {
	nsgotest.Start(t, func(cx *core.Scope) core.Node {
		r := newRuntime(cx)
		n := r.newElement("scroll")
		r.setProp(n, "horizontal", r.vm.ToValue(true))
		if !n.horizontal {
			t.Fatal("horizontal not set after horizontal=true")
		}
		r.setProp(n, "horizontal", js.Undefined())
		if n.horizontal {
			t.Fatal("horizontal still true after unsetting horizontal")
		}
		return core.View{}
	})
}

// TestDeferredBorderColorSetsCurrentColorOnAllSides checks that a deferred
// borderColor (currentColor or color-mix of it) stores the deferred Color on
// BorderColor and every side of BorderColors, while literal transparent still
// sets core.Transparent.
func TestDeferredBorderColorSetsCurrentColorOnAllSides(t *testing.T) {
	nsgotest.Start(t, func(cx *core.Scope) core.Node {
		r := newRuntime(cx)
		o := r.vm.NewObject()
		_ = o.Set("borderColor", "currentColor")
		s := r.style(o)
		if s.BorderColor != core.CurrentColor || s.BorderColors != core.AllColors(core.CurrentColor) {
			t.Fatalf("deferred borderColor = (%#x, %+v), want CurrentColor on all sides", s.BorderColor, s.BorderColors)
		}
		if !s.BorderColor.IsDeferred() {
			t.Fatalf("deferred borderColor %#x is not marked deferred", s.BorderColor)
		}

		tr := r.vm.NewObject()
		_ = tr.Set("borderColor", "transparent")
		ts := r.style(tr)
		if ts.BorderColor != core.Transparent || ts.BorderColors != core.AllColors(core.Transparent) {
			t.Fatalf("transparent borderColor = (%#x, %+v), want Transparent", ts.BorderColor, ts.BorderColors)
		}
		if ts.BorderColor.IsDeferred() {
			t.Fatalf("transparent borderColor %#x is marked deferred", ts.BorderColor)
		}
		return core.View{}
	})
}
