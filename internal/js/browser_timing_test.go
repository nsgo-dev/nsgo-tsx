//go:build js

package js_test

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-tsx/internal/js"
	"github.com/nsgo-dev/nsgo-tsx/pkg/websrc"
)

func TestSetPromiseReactionHooks(t *testing.T) {
	r := js.New()
	defer r.Close()

	var enters, leaves, maxDepth, depth int
	js.SetPromiseReactionHooks(r, func() {
		enters++
		depth++
		if depth > maxDepth {
			maxDepth = depth
		}
	}, func() {
		leaves++
		depth--
	})

	harden := js.MustCompile(websrc.Harden.Name, websrc.Harden.Source, true)
	v, err := r.RunProgram(harden)
	if err != nil {
		t.Fatalf("compile harden: %v", err)
	}
	fn, _ := js.AssertFunction(v)
	if _, err := fn(js.Undefined(), r.GlobalObject()); err != nil {
		t.Fatalf("run harden: %v", err)
	}

	done := make(chan struct{}, 1)
	if err := r.Set("signalDone", func() {
		select {
		case done <- struct{}{}:
		default:
		}
	}); err != nil {
		t.Fatal(err)
	}

	_, err = r.RunString(`
		Promise.resolve(1)
			.then(v => v + 1)
			.then(() => { throw new Error("boom"); })
			.catch(() => "recovered")
			.finally(() => {})
			.then(() => signalDone());
	`)
	if err != nil {
		t.Fatalf("RunString: %v", err)
	}

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for promise chain")
	}
	// Let the final reaction's finally block run.
	time.Sleep(5 * time.Millisecond)

	if enters < 4 || enters != leaves || depth != 0 {
		t.Fatalf("enters=%d leaves=%d depth=%d maxDepth=%d", enters, leaves, depth, maxDepth)
	}
}
