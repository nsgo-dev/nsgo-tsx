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

// TestDeferredBorderColorLeavesLiteralBorderColorsUnset checks that a deferred
// borderColor (currentColor or color-mix of it) leaves the literal BorderColor
// and BorderColors fields zero, while literal transparent still sets
// core.Transparent.
func TestDeferredBorderColorLeavesLiteralBorderColorsUnset(t *testing.T) {
	nsgotest.Start(t, func(cx *core.Scope) core.Node {
		r := newRuntime(cx)
		o := r.vm.NewObject()
		_ = o.Set("borderColor", "currentColor")
		s := r.style(o)
		if s.BorderColor != 0 || s.BorderColors != (core.EdgeColors{}) {
			t.Fatalf("deferred borderColor left literal colors set: BorderColor=%#x BorderColors=%+v", s.BorderColor, s.BorderColors)
		}
		if s.DeferredColors == nil || !s.DeferredColors.BorderColor.IsCurrentColor() ||
			!s.DeferredColors.BorderColors.Top.IsCurrentColor() ||
			!s.DeferredColors.BorderColors.Right.IsCurrentColor() ||
			!s.DeferredColors.BorderColors.Bottom.IsCurrentColor() ||
			!s.DeferredColors.BorderColors.Left.IsCurrentColor() {
			t.Fatalf("deferred borderColor missing DeferredColors: %+v", s.DeferredColors)
		}

		tr := r.vm.NewObject()
		_ = tr.Set("borderColor", "transparent")
		ts := r.style(tr)
		if ts.BorderColor != core.Transparent || ts.BorderColors != core.AllColors(core.Transparent) {
			t.Fatalf("transparent borderColor = (%#x, %+v), want Transparent", ts.BorderColor, ts.BorderColors)
		}
		if ts.DeferredColors != nil {
			t.Fatalf("transparent borderColor allocated DeferredColors: %+v", ts.DeferredColors)
		}
		return core.View{}
	})
}
