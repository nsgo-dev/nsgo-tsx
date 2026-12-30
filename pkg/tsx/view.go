package tsx

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/nsgo-dev/nsgo-tsx/internal/js"
	"github.com/nsgo-dev/nsgo-tsx/pkg/nsgopkg"

	"github.com/nsgo-dev/nsgo/core"
)

// View runs the app of a package a nsgopkg.Trust verified where it is placed in a Go app, sandboxed: the app's own screens delivered anew, or a plugin. The package's capabilities hold it, narrowed by Grant; it keeps a partition of the app's storage of its app ID's, and its host module reaches Host alone. A package that throws as it loads, or stops at a quota, panics, as any component does; place it under a core.Catch to show something else. Export names a component the package's entry module exports, which it shows in place of the root the entry mounts, with Props, so one package provides several views, each with state of its own; it runs within the same sandbox, capabilities and limits. On the web, it runs in an opaque-origin sandboxed iframe over an asynchronous bridge unless Sandbox.WebUnisolated is set (or panics with ErrUnisolated where no DOM iframe is available).
//
//	p, err := trust.Verify(data) // off the engine's goroutine
//	...
//	core.Catch{Try: tsx.View{Package: p}.Render, Fallback: failed}
type View struct {
	Package *nsgopkg.Package
	// Export names a component the package's entry module exports, which the view renders in place of the root the entry mounts, whose mount then neither renders nor runs its component; empty keeps that root.
	Export string
	// Props are Export's props object, as JSON encodes them.
	Props map[string]any
	// Sandbox's Capabilities are the package's and its Storage its app
	// ID when unset.
	Sandbox
}

// Render implements core.Node.
func (v View) Render(cx *core.Scope) core.Node {
	if v.Package == nil {
		panic("tsx: a View needs a package")
	}
	s, src, err := v.Sandbox.script(v.Package, v.Export)
	if err != nil {
		panic(err)
	}
	return Sandboxed(v.Package.App.ID, src, s, ViewOptions{Export: v.Export, Props: v.Props})(cx)
}

// of is s for package p.
func (s Sandbox) of(p *nsgopkg.Package) Sandbox {
	if s.Capabilities == nil {
		s.Capabilities = &p.Capabilities
	}
	if s.Storage == "" {
		s.Storage = p.App.ID
	}
	return s
}

// script is s for package p and the script it runs: p's, with what gives it the host's API when it is an extension, whose view shows its export. It refuses an extension s does not host.
func (s Sandbox) script(p *nsgopkg.Package, export string) (Sandbox, string, error) {
	s = s.of(p)
	if p.Extension == nil && s.Extension == nil {
		return s, p.Source(), nil
	}
	return s.ofExtension(p, export)
}

// ViewRuntime is a handle to one mounted sandboxed view. Sandbox.OnViewRuntime
// supplies it before the view's entry starts. The handle's methods are safe
// from any goroutine.
type ViewRuntime struct{ r *runtime }

// Interrupt stops the view for err, or ErrInterrupted when err is nil. Its
// last views remain until removed by the owner. The web stops future NSGo
// callbacks once control returns to the host.
func (v *ViewRuntime) Interrupt(err error) {
	if v != nil && v.r != nil {
		v.r.interrupt(err)
	}
}

// Stopped reports whether the view's runtime has stopped or been disposed.
func (v *ViewRuntime) Stopped() bool { return v.Err() != nil }

// Err returns the view's first stop reason, or nil while it runs. Normal
// disposal reports ErrViewClosed.
func (v *ViewRuntime) Err() error {
	if v == nil || v.r == nil {
		return nil
	}
	return v.r.stoppedErr()
}

// JSTime reports accumulated elapsed time in JavaScript execution for this
// view, including an active entry. It excludes time between entries and inside
// registered synchronous Go functions. On the web, it covers NSGo entries and
// wrapped Promise.prototype.then / queueMicrotask reactions (and isolated
// iframe JS turns reported over the bridge).
func (v *ViewRuntime) JSTime() (time.Duration, bool) {
	if v == nil {
		return 0, false
	}
	return v.r.executionTime()
}

// EngineTime reports elapsed engine work owned by the view, including its
// JavaScript, synchronous Go calls and scoped reactive, mounting, commit and
// layout work. Like JSTime, it includes an active span and is safe from any
// goroutine. Waiting between entries, host and sibling work, shared commit
// bookkeeping and native drawing are excluded.
func (v *ViewRuntime) EngineTime() (time.Duration, bool) {
	if v == nil || v.r == nil || v.r.work == nil {
		return 0, false
	}
	return v.r.work.read(), true
}

// ErrViewClosed is the stop reason when a view's scope is disposed normally.
var ErrViewClosed = errors.New("tsx: the view was closed")

// Plugin is a package that gives the Go app functions rather than a view:
// what its entry module exports, which Call calls. It runs sandboxed as
// View does, under the scope that loaded it, until Close or that scope's
// end.
//
//	// search.tsx
//	export async function search(query: string) { ... }
//
//	plugin, err := tsx.Load(cx, p, tsx.Sandbox{})
//	plugin.Call("search", []any{"query"}, func(result any, err error) { ... })
type Plugin struct {
	r       *runtime
	cx      *core.Scope
	exports *js.Object
	closing bool // guards reentrant Close on the engine's goroutine
}

// ErrNoExport is the failure of a call of a name the plugin does not
// export as a function.
var ErrNoExport = errors.New("tsx: the plugin exports no such function")

// ErrNoViewExport is the failure of a View.Export name the package does not export.
var ErrNoViewExport = errors.New("tsx: the view exports no such component")

// ErrViewExportNotComponent is the failure of a View.Export the package exports as something other than a function.
var ErrViewExportNotComponent = errors.New("tsx: the view export is not a component")

// ErrNoTree is what Load reports when its scope has no view tree.
var ErrNoTree = errors.New("tsx: Load needs a scope attached to a view tree")

// Load runs package p as a plugin under cx, within s as View runs it, and returns it once its entry module ran, or a nil Plugin and what that threw, which goes to no Catch above cx and not to the app's report, or ErrUnsupported on unsupported targets (such as mini programs), ErrNoTree when cx is not attached to a view tree, or ErrUnisolated on a JS host without DOM iframe isolation unless Sandbox.WebUnisolated. It runs synchronously on the caller's goroutine. Call it on the engine's goroutine.
func Load(cx *core.Scope, p *nsgopkg.Package, s Sandbox) (plugin *Plugin, err error) {
	if targetUnsupported {
		return nil, ErrUnsupported
	}
	if cx == nil || !cx.HasTree() {
		return nil, ErrNoTree
	}
	s, src, err := s.script(p, "")
	if err != nil {
		return nil, err
	}
	s.plugin = true
	// Refused before the scope runs it, which would send the panic to a Catch rather than to the caller.
	if err := s.isolation(js.Properties().SharesPageAuthority); err != nil {
		return nil, err
	}
	inner := cx.Child()
	var r *runtime
	inner.Run(func() {
		// Recovered here, inside the scope's run: past it, core would send what the entry module threw to a Catch above cx or to the app's report, and Load would return nothing of it. Disposed before the run ends, so nothing the module set up runs after it failed.
		defer func() {
			if x := recover(); x != nil {
				inner.Dispose()
				if e, ok := x.(error); ok {
					err = e
				} else {
					err = fmt.Errorf("tsx: the plugin failed as it loaded: %v", x)
				}
			}
		}()
		// Scope cleanups run in reverse order. Let the plugin run its
		// own cleanups before recording a normal close.
		inner.Cleanup(func() {
			if plugin != nil {
				plugin.dispose()
			}
		})
		if s.needsWebIsolation() {
			r = s.startIsolated(inner, p.App.ID, src, ViewOptions{})
		} else {
			r = s.start(inner, p.App.ID, src)
		}
	})
	if err != nil {
		return nil, err
	}
	plugin = &Plugin{r: r, cx: inner, exports: r.exports}
	r.onStop = s.OnStop
	return plugin, nil
}

// exportsGlobal is where a bundle leaves its entry module's exports
// (bundler.Compile).
const exportsGlobal = "__nsgo_exports"

// Exports are the names of the functions the plugin exports. Reading them may run the plugin's code, which Limits.Call holds as a call: past it they are those read by then, and Sandbox.OnError gets ErrBudget. On native targets a stopped plugin has none. Call it on the engine's goroutine.
func (p *Plugin) Exports() []string {
	return slices.DeleteFunc(p.exportNames(), func(name string) bool { return name == activateExport })
}

func (p *Plugin) exportNames() []string {
	if p.r != nil && p.r.isolated != nil {
		return slices.Clone(p.r.isolated.exportNames())
	}
	if p.exports == nil {
		return nil
	}
	r := p.r
	var out []string
	err := r.reading(func() {
		for _, k := range p.exports.Keys() {
			var v js.Value
			if err := attempt(func() { v = p.exports.Get(k) }); err != nil {
				if _, cut := err.(*js.InterruptedError); cut {
					panic(err)
				}
				continue // an accessor that throws gives no function
			}
			if isFunction(v) {
				out = append(out, k)
			}
		}
	})
	if err != nil && r.stoppedErr() == nil && r.onError != nil && r.depth == 0 {
		r.onError(r.failure(err))
	}
	return out
}

// Call calls the plugin's export name with JSON arguments and passes its result to done on the engine's goroutine, awaiting a returned promise. The error is what the export threw or rejected with (a *core.Error when it carries a code), ErrNoExport, ErrBudget for a cut slice or expired total budget, or why the plugin stopped or closed. Call it on the engine's goroutine.
func (p *Plugin) Call(name string, args []any, done func(result any, err error)) {
	p.startCall(name, args, done)
}

// CallWithBudget starts a call like Call and returns a handle while its total
// deadline can still be extended. It returns nil for a call that has already
// completed or has no total deadline.
func (p *Plugin) CallWithBudget(name string, args []any, done func(result any, err error)) *CallBudget {
	dl := p.startCall(name, args, done)
	if dl == nil || dl.done == nil || dl.at.IsZero() {
		return nil
	}
	return &CallBudget{r: p.r, dl: dl}
}

func (p *Plugin) startCall(name string, args []any, done func(result any, err error)) *deadline {
	r := p.r
	if r.isolated != nil {
		return r.isolated.startCall(p, name, args, done)
	}
	if err := r.stoppedErr(); err != nil || p.cx.Disposed() {
		done(nil, cmp.Or(err, ErrPluginClosed))
		return nil
	}
	if r.calls == nil {
		r.calls = map[*deadline]struct{}{}
	}
	dl := newDeadline(r.limits.CallTotal)
	dl.done = done
	r.calls[dl] = struct{}{}
	r.watch(dl)
	owner := dl
	if !r.deadlines && r.onError == nil && (!js.Properties().CanInterrupt || r.limits.Call <= 0) {
		owner = nil
	}
	p.cx.Run(func() { r.under(owner, func() { p.call(name, args, dl) }) })
	return dl
}

func (p *Plugin) call(name string, args []any, dl *deadline) {
	r := p.r
	defer func() {
		if x := recover(); x != nil {
			var callErr error
			if ex, ok := x.(*js.Exception); ok {
				callErr = r.rejection(ex.Value())
			} else if e, ok := x.(error); ok {
				callErr = e
			} else {
				callErr = fmt.Errorf("%v", x)
			}
			if r.depth == 0 && errors.Is(callErr, ErrBudget) && r.stoppedErr() == nil {
				r.expire(dl)
			} else {
				r.finish(dl, nil, callErr)
			}
		}
	}()
	var v js.Value
	exported := false
	// settled handles what reading returned, reporting whether the call is over.
	settled := func(err error) bool {
		if err := r.stoppedErr(); err != nil {
			panic(err)
		}
		if err != nil && !dl.expired {
			panic(r.failure(err))
		}
		return dl.expired
	}
	if settled(r.reading(func() {
		if p.exports == nil {
			return
		}
		var fn js.Callable
		if fn, exported = js.AssertFunction(p.exports.Get(name)); !exported {
			return
		}
		in := make([]js.Value, len(args))
		for i, a := range args {
			in[i] = r.vm.ToValue(a)
		}
		var err error
		if v, err = fn(js.Undefined(), in...); err != nil {
			panic(err)
		}
	})) {
		return
	}
	if !exported {
		r.finish(dl, nil, fmt.Errorf("%w: %q", ErrNoExport, name))
		return
	}
	o, ok := v.(*js.Object)
	if !ok {
		r.finish(dl, exportJSON(v), nil)
		return
	}
	var result any
	promised := false
	if settled(r.reading(func() {
		result = o.Export()
		if _, promised = result.(*js.Promise); !promised {
			return
		}
		then, ok := js.AssertFunction(o.Get("then"))
		if !ok {
			panic(r.vm.NewTypeError("nsgo: a promise's then is not a function"))
		}
		onResolve := r.function(func(call js.FunctionCall) js.Value {
			var value any
			err := r.reading(func() { value = exportJSON(arg(call, 0)) })
			if ex, ok := err.(*js.Exception); ok {
				err = r.rejection(ex.Value())
			}
			r.finish(dl, value, err)
			return js.Undefined()
		})
		onReject := r.function(func(call js.FunctionCall) js.Value {
			r.finish(dl, nil, r.rejection(arg(call, 0)))
			return js.Undefined()
		})
		if _, err := then(o, onResolve, onReject); err != nil {
			panic(err)
		}
	})) || promised {
		return
	}
	r.finish(dl, result, nil)
}

// Interrupt stops the plugin for err, ErrInterrupted when nil, from any goroutine: the JS running is cut and none runs after, its waiting timers and promise continuations are dropped, and the calls under way and every Call after fail with err.
func (p *Plugin) Interrupt(err error) {
	if p == nil || p.r == nil {
		return
	}
	p.r.interrupt(err)
}

// Stopped reports whether the plugin has stopped. It is safe to call from
// any goroutine.
func (p *Plugin) Stopped() bool { return p.Err() != nil }

// Err returns the plugin's first stop reason, or nil while it runs.
// Closing the plugin or disposing its owner normally gives ErrPluginClosed.
// Err is safe to call from any goroutine.
func (p *Plugin) Err() error {
	if p == nil || p.r == nil {
		return nil
	}
	return p.r.stoppedErr()
}

// JSTime reports the same JavaScript execution time as ViewRuntime.JSTime.
// It is safe to call from any goroutine.
func (p *Plugin) JSTime() (time.Duration, bool) {
	if p == nil {
		return 0, false
	}
	return p.r.executionTime()
}

// Close runs the plugin's cleanups and fails waiting calls with its stop
// reason. Call it on the engine's goroutine.
func (p *Plugin) Close() {
	if p == nil || p.r == nil || p.closing {
		return
	}
	p.closing = true
	defer func() { p.closing = false }()
	p.cx.Dispose()
	// Posted stop work dies with the plugin's scope.
	p.r.finishStop(p.Err())
}

func (p *Plugin) dispose() {
	if p.r.isolated != nil && p.r.stoppedErr() == nil {
		p.r.isolated.dispose()
	}
	p.r.markStopped(ErrPluginClosed)
	p.r.stopTimers()
	if p.r.isolated != nil {
		p.r.isolated.close()
	}
	if p.closing {
		return
	}
	// The owner disposed the plugin. An explicit Close completes this
	// work after Dispose returns.
	p.closing = true
	defer func() { p.closing = false }()
	p.r.finishStop(p.Err())
}

// ErrPluginClosed is the stop reason when a plugin closes normally.
var ErrPluginClosed = errors.New("tsx: the plugin was closed")

// rejection is what JS threw as a Go error: its message, with its code, or what reading them failed with.
func (r *runtime) rejection(v js.Value) error {
	o, ok := v.(*js.Object)
	if !ok {
		return fmt.Errorf("%v", exportJSON(v))
	}
	var out error
	if err := r.reading(func() {
		msg := o.Get("message")
		if !defined(msg) {
			out = errors.New(o.String())
		} else if code := o.Get("code"); defined(code) {
			out = &core.Error{Code: code.String(), Message: msg.String()}
		} else {
			out = errors.New(msg.String())
		}
	}); err != nil {
		return r.failure(err)
	}
	return out
}
