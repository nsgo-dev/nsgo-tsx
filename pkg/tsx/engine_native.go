//go:build !js

package tsx

import (
	"cmp"
	"errors"

	"github.com/nsgo-dev/nsgo-tsx/internal/js"
)

// attachEngine has nothing to do on moejs, which runs promise reactions as
// the outermost call into JS returns.
func (r *runtime) attachEngine() {}

func (r *runtime) attachAsyncTiming() {}

// guardEntries holds what the runtime reads of the bundle's values outside a slice to one of its own: an accessor, a proxy's trap or a toString runs the bundle's code wherever Go reads it.
func (r *runtime) guardEntries() {
	js.SetEntryGuard(r.vm, func(run func() error) error {
		if r.depth > 0 {
			return run()
		}
		ran := false
		err, cut := r.within(r.limits.Call, func() error {
			ran = true
			return run()
		})
		if !ran {
			// The runtime stopped or its time is up: plain values still read, and none of the bundle's code runs.
			stopped := r.stoppedErr()
			r.vm.Interrupt(cmp.Or(stopped, ErrBudget))
			err = run()
			if stopped == nil {
				r.vm.ClearInterrupt()
			}
			cut = true
		}
		var interrupted *js.InterruptedError
		if errors.As(err, &interrupted) && (cut || r.interrupted.Load()) {
			// As call has it, what was cut reads as nothing.
			return nil
		}
		return err
	})
}
