//go:build js

package tsx

import "github.com/nsgo-dev/nsgo-tsx/internal/js"

// attachEngine runs what the page's engine calls of Go outside a call
// from Go, as a promise's reactions and the browser's events do, under
// the app's root, untracked, and commits it after; the realm goes with
// the app.
func (r *runtime) attachEngine() {
	js.SetEntry(r.vm, func(run func()) {
		if r.stoppedErr() != nil || r.cx.Disposed() {
			return
		}
		r.cx.Run(run)
		if !r.committing {
			r.committing = true
			r.cx.Post(func() { r.committing = false })
		}
	})
	r.cx.Cleanup(r.vm.Close)
}

// guardEntries has nothing to do on the page's engine, which nothing interrupts.
func (r *runtime) guardEntries() {}

// attachAsyncTiming instruments Promise.prototype.then in the browser realm so
// promise reactions and queueMicrotask callbacks are attributed to this
// runtime's JSTime and EngineTime.
func (r *runtime) attachAsyncTiming() {
	type turnState struct {
		end     func()
		clocked bool
	}
	var stack []turnState
	js.SetPromiseReactionHooks(r.vm, func() {
		if r.stoppedErr() != nil || r.cx.Disposed() {
			stack = append(stack, turnState{})
			return
		}
		var st turnState
		st.end = r.cx.BeginWork()
		if r.clock != nil {
			st.clocked = r.clock.enter()
		}
		stack = append(stack, st)
	}, func() {
		if len(stack) == 0 {
			return
		}
		st := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if st.clocked && r.clock != nil {
			r.clock.leave()
		}
		if st.end != nil {
			st.end()
		}
	})
}
