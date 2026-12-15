//go:build js

package js

import (
	sjs "syscall/js"
	"testing"
	"time"
)

func TestCloseRemovesFrameImmediatelyWithoutDrawableCanvas(t *testing.T) {
	r := New()
	if !r.frame.Get("isConnected").Bool() {
		t.Fatal("realm frame is not connected before Close")
	}
	r.Close()
	if r.frame.Get("isConnected").Bool() {
		t.Fatal("realm frame remained connected after Close without a drawable canvas")
	}
}

func TestCloseDefersFrameRemovalWhileDrawableCanvasMounted(t *testing.T) {
	doc := sjs.Global().Get("document")
	body := doc.Get("body")
	if !doc.Truthy() || !body.Truthy() {
		t.Skip("no DOM body")
	}

	r := New()
	stage := doc.Call("createElement", "canvas")
	stage.Call("setAttribute", "content", "drawable")
	body.Call("appendChild", stage)
	t.Cleanup(func() {
		if stage.Get("isConnected").Bool() {
			stage.Call("remove")
		}
		if r.frame.Get("isConnected").Bool() {
			r.frame.Call("remove")
		}
	})

	r.Close()
	if !r.frame.Get("isConnected").Bool() {
		t.Fatal("realm frame was removed synchronously while a drawable canvas was mounted")
	}

	stage.Call("remove")
	deadline := time.Now().Add(2 * time.Second)
	for r.frame.Get("isConnected").Bool() {
		if time.Now().After(deadline) {
			t.Fatal("realm frame was not removed after drawable canvas disconnected")
		}
		time.Sleep(10 * time.Millisecond)
	}
}
