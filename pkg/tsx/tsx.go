// Package tsx runs TSX apps: bundles of what nsgo-tsx/pkg/bundler emits, on the
// moejs JavaScript engine, or the page's own on the web (internal/js),
// rendered by core as Go apps are. It is a port
// of NSH's nsh-js: reactive.go of reactive.rs, dom.go of dom.rs,
// protocol.go of protocol.rs and modules.go of modules.rs, so a change
// there ports here (docs/architecture/tsx.md).
//
// A bundle is a script: imports of NSGo's modules (nsgo, nsgo/base,
// nsgo:rt) are calls of require.
package tsx

import (
	"cmp"
	"fmt"
	"log"
	"reflect"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/nsgo-dev/nsgo-tsx/internal/js"

	"github.com/nsgo-dev/nsgo/core"
)

// App returns the app of a bundle, for nsgo.Run and nsgotest.Start: it
// runs the bundle, and what the bundle mounts is the app. name names the
// bundle in stacks.
func App(name, src string) func(cx *core.Scope) core.Node {
	return func(cx *core.Scope) core.Node {
		r := newRuntime(cx)
		if _, err := r.vm.RunScript(name, src); err != nil {
			panic(err)
		}
		return r.root.elem
	}
}

// SplitApp returns the app of a split bundle (bundler.CompileSplit), as
// App does: an import() of one of its chunks calls chunk, on a goroutine
// of its own, for the chunk's script by its key, and runs it.
func SplitApp(name, src string, chunk func(key string) (string, error)) func(cx *core.Scope) core.Node {
	return func(cx *core.Scope) core.Node {
		r := newRuntime(cx)
		r.chunk = chunk
		if _, err := r.vm.RunScript(name, src); err != nil {
			panic(err)
		}
		return r.root.elem
	}
}

// Hot returns the app of a hot bundle (bundler.CompileHot), as App
// does, and what runs a newer one in the same VM: the modules whose code
// changed run again and their components' instances render again, while
// the rest of the app keeps its state. update runs on the engine
// goroutine, as from Scope.Post.
func Hot(name, src string) (app func(cx *core.Scope) core.Node, update func(src string)) {
	var r *runtime
	app = func(cx *core.Scope) core.Node {
		r = newRuntime(cx)
		if _, err := r.vm.RunScript(name, src); err != nil {
			panic(err)
		}
		return r.root.elem
	}
	update = func(src string) {
		if r == nil {
			return
		}
		r.cx.Run(func() {
			if err, _ := r.within(r.limits.Load, func() error {
				_, err := r.vm.RunScript(name, src)
				return err
			}); err != nil {
				panic(err)
			}
		})
	}
	return app, update
}

// runtime is one VM and what NSH keeps per context: the module table,
// the graph's scope and the renderer's root.
type runtime struct {
	vm      *js.Runtime
	cx      *core.Scope
	root    *node
	modules map[string]*js.Object
	// warned holds the warnings given, each given once.
	warned map[string]bool
	timers timers
	anim   animClasses
	// assets are the data: URLs of the asset: URLs a bundle ships.
	assets map[string]string
	// blobs are the blob: URLs URL.createObjectURL made, until revoked.
	blobs   map[string]blobEntry
	blobSeq int
	// canvasClasses are Path2D and CanvasGradient.
	canvasClasses canvasClasses
	// platforms are the platform objects (ios={{…}}) that apply here.
	platforms []string
	// web is what web.js gives back; base is the URL relative URLs
	// resolve against.
	web  *js.Object
	base string
	// limits are the sandbox's; depth counts the calls into JS under way,
	// the outermost of which has the time budget.
	limits Limits
	depth  int
	clock  *executionClock
	work   *executionClock
	// stopMu guards sandbox.stopped; calls are the pending Plugin.Call callbacks on the engine's goroutine.
	stopMu sync.Mutex
	calls  map[*deadline]struct{}
	// onStop belongs to the engine's goroutine.
	onStop func(error)
	// onError belongs to a plugin host; views keep their core boundary.
	onError func(error)
	// interrupted says the host stopped the runtime (interrupt), and hears so through the calls that fail: the JS it cut ends without a panic into the app's Catch.
	interrupted atomic.Bool
	// deadlines enables CallTotal. current owns the JS work running now, and sliceDeadline is the earliest total deadline in the current slice.
	deadlines     bool
	watches       map[*deadline]struct{}
	current       *deadline
	slice         *time.Timer
	sliceEnd      time.Time
	sliceDeadline *deadline
	continuations continuations
	// window is Window and currentWindow(), the window the app's view fills.
	window js.Value
	// sandbox is a sandboxed runtime's state (Sandbox), nil for the
	// app's own code.
	sandbox *sandboxed
	// origin is when performance.now() and frames' times count from.
	origin time.Time
	// classes are the Go classes made in this VM; posting counts the
	// async calls converting their arguments.
	classes   vmClasses
	posting   int
	nodeProto *js.Object
	// chunk loads a split bundle's chunks (SplitApp).
	chunk func(key string) (string, error)
	// text is the app's translations and matched language catalog, which t,
	// language and availableLocales read and addTranslations replaces.
	text *core.Signal[translationState]
	// committing is set while a commit is asked for after the page's
	// engine called Go (engine_browser.go).
	committing bool
	// exportView says a view renders one of the entry module's exports, so mount attaches nothing and runs nothing of what it is given.
	exportView bool
	// exports are the entry module's, which a plugin's calls and a view of one of them read.
	exports *js.Object
	// retainPromiseJobs keeps a native plugin's unstarted work across a budget cut.
	retainPromiseJobs bool
	// shadersOK is what shadersAvailable() reads, made on its first read.
	shadersOK *core.Signal[bool]
	// isolated holds the opaque-origin iframe bridge when a sandboxed package
	// runs isolated on the web (GOOS=js).
	isolated *isolatedBridge
	// noNetwork says fetch answers data: and asset: URLs locally and fails
	// network requests (NewTestRuntime).
	noNetwork bool
	// toStringTag is the realm's Symbol.toStringTag, captured before user code
	// runs to detect async functions without invoking them.
	toStringTag *js.Symbol
}

// continuations restores the owner of a promise reaction and runs it untracked, even if a different call settled the promise.
type continuations struct {
	r      *runtime
	resume []continuation
}

type continuation struct {
	tracking func()
	owner    *deadline
}

func (c *continuations) Grab() any { return c.r.current }

func (c *continuations) Resumed(ctx any) {
	r := c.r
	c.resume = append(c.resume, continuation{tracking: r.cx.PauseTracking(), owner: r.current})
	dl, _ := ctx.(*deadline)
	r.current = dl
	if dl != nil && r.depth > 0 {
		r.adopt(dl)
	}
}

func (c *continuations) Exited() {
	n := len(c.resume) - 1
	prev := c.resume[n]
	c.resume[n] = continuation{}
	c.resume = c.resume[:n]
	c.r.current = prev.owner
	prev.tracking()
}

// TestRuntime is a TSX runtime prepared for a test file (pkg/tsxtest): it has
// NSGo's modules (nsgo, nsgo/base, nsgo/ui, nsgo:rt, and any registered Go
// modules), timers, animated, canvas, and the web APIs, with fetch answering
// data: and asset: URLs locally and failing network requests.
type TestRuntime struct{ r *runtime }

// NewTestRuntime builds a TSX runtime on cx for a test file's realm.
func NewTestRuntime(cx *core.Scope) *TestRuntime {
	return &TestRuntime{r: newRuntimeWith(cx, true)}
}

// VM returns the runtime's JavaScript VM.
func (t *TestRuntime) VM() *js.Runtime { return t.r.vm }

// SetModule registers a prebuilt module (such as "nsgo/test") so require(name)
// returns mod.
func (t *TestRuntime) SetModule(name string, mod *js.Object) { t.r.modules[name] = mod }

func newRuntime(cx *core.Scope) *runtime {
	return newRuntimeWith(cx, false)
}

func newRuntimeWith(cx *core.Scope, noNetwork bool) *runtime {
	if targetUnsupported {
		panic(ErrUnsupported)
	}
	started.Store(true)
	r := &runtime{vm: js.New(), cx: cx, modules: map[string]*js.Object{}, warned: map[string]bool{}, origin: cx.Now(), noNetwork: noNetwork}
	r.text = core.NewSignalFunc(cx, newTranslationState(catalogsKey.Use(cx)), nil)
	if sym, ok := r.vm.Get("Symbol").(*js.Object); ok {
		r.toStringTag, _ = sym.Get("toStringTag").(*js.Symbol)
	}
	r.root = &node{r: r, kind: kindRegion, elem: core.NewElement(cx, nil)}
	r.vm.SetFieldNameMapper(js.UncapFieldNameMapper())
	// Date reads the app's clock, a test's manual one included.
	r.vm.SetTimeSource(cx.WallTime)
	if !js.Properties().ReactionsAfterCommit {
		// moejs runs reactions as the outermost JS call returns. Pause
		// tracking so their reads do not subscribe the outer effect.
		r.continuations.r = r
		r.vm.SetAsyncContextTracker(&r.continuations)
	}
	r.attachEngine()
	r.vm.Set("require", r.function(func(call js.FunctionCall) js.Value { return r.require(arg(call, 0).String()) }))
	r.installGlobals()
	r.installTimers()
	r.installAnimated()
	r.installCanvas()
	r.base = "asset:/"
	r.installWeb()
	if core.RegisterScriptSite(scriptPackage, scripts.site) {
		js.TrackCallers(r.vm)
		scripts.add(r)
		cx.Cleanup(func() { scripts.remove(r) })
	}
	return r
}

// scripts are the runtimes DevTools and traces ask which TSX line runs now (core.RegisterScriptSite).
var scripts devScripts

// scriptPackage is tsx's import path: its Go, and its packages', runs TSX, whose line DevTools name rather than the Go's.
var scriptPackage = reflect.TypeFor[runtime]().PkgPath()

type devScripts struct {
	mu   sync.Mutex
	runs []*runtime
}

func (d *devScripts) add(r *runtime) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.runs = append(d.runs, r)
}

func (d *devScripts) remove(r *runtime) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.runs = slices.DeleteFunc(d.runs, func(x *runtime) bool { return x == r })
}

// site is the line the runtime running JS now is at; a runtime that runs none has no stack.
func (d *devScripts) site() (string, int, bool) {
	d.mu.Lock()
	runs := slices.Clone(d.runs)
	d.mu.Unlock()
	for _, r := range runs {
		if file, line, ok := js.Caller(r.vm); ok {
			return file, line, true
		}
	}
	return "", 0, false
}

// require returns a module's exports, made on first use.
func (r *runtime) require(name string) js.Value {
	if m, ok := r.modules[name]; ok {
		return m
	}
	builtin, ok := moduleTable[name]
	more, has := registeredExports(name)
	if !ok && !has {
		panic(r.vm.NewTypeError("nsgo: no module %q", name))
	}
	if r.sandbox != nil && !r.sandbox.importsModule(name) {
		panic(r.vm.NewTypeError("nsgo: module %q is not given to this sandbox (Sandbox.Modules)", name))
	}
	m := r.vm.NewObject()
	for _, e := range builtin {
		if !r.withholds(name, e.name) {
			_ = m.Set(e.name, e.make(r))
		}
	}
	for _, e := range more {
		if r.imports(name, e.name) {
			_ = m.Set(e.name, e.make(r))
		}
	}
	r.addStatics(name, m)
	r.modules[name] = m
	return m
}

// warn logs a warning once.
func (r *runtime) warn(format string, args ...any) {
	s := fmt.Sprintf(format, args...)
	if !r.warned[s] {
		r.warned[s] = true
		log.Print("nsgo: " + s)
	}
}

// call calls fn, panicking with what it throws: back into JS when JS
// called the Go code calling it, else to core, which reports it or
// shows the nearest boundary.
func (r *runtime) call(fn js.Value, args ...js.Value) js.Value {
	if r.isolated != nil {
		if fnID, ok := r.isolated.guestFnID(fn); ok {
			return r.isolated.callGuest(fnID, args)
		}
	}
	f, ok := js.AssertFunction(fn)
	if !ok {
		panic(r.vm.NewTypeError("nsgo: %s is not a function", fn))
	}
	v, err, cut := r.invoke(f, js.Undefined(), args...)
	if err != nil {
		if r.interrupted.Load() || cut {
			return js.Undefined()
		}
		r.callbackError(err)
		return js.Undefined()
	}
	if v == nil {
		return js.Undefined()
	}
	return v
}

// callbackError reports an uncaught plugin callback outside a waiting call. Nested callbacks still throw back into JavaScript, and views and hosts without a handler keep core's boundary/report path.
func (r *runtime) callbackError(err error) {
	err = r.failure(err)
	if r.onError != nil && r.depth == 0 && (r.current == nil || r.current.done == nil) {
		r.onError(err)
		return
	}
	panic(err)
}

// invoke runs a function in a JS slice, reporting errors and whether an expired deadline already dealt with the error.
func (r *runtime) invoke(fn js.Callable, this js.Value, args ...js.Value) (v js.Value, err error, cut bool) {
	err, cut = r.within(r.limits.Call, func() error {
		v, err = fn(this, args...)
		return err
	})
	return
}

// reading runs fn, Go code that reads the bundle's values and so may run its accessors, traps and conversions, in one JS slice, and returns what it threw or was cut for, or why it did not run. In a slice already under way, an interruption goes on through it.
func (r *runtime) reading(fn func()) error {
	ran := false
	read, _ := js.AssertFunction(r.function(func(js.FunctionCall) js.Value {
		ran = true
		fn()
		return js.Undefined()
	}))
	_, err, _ := r.invoke(read, js.Undefined())
	if err != nil {
		if _, ok := err.(*js.InterruptedError); ok && r.depth > 0 {
			panic(err)
		}
		return err
	}
	if !ran {
		return cmp.Or(r.stoppedErr(), ErrBudget)
	}
	return nil
}

// decoding runs fn, which decodes a value the bundle gave, in a slice of a sandbox's when none is under way.
func (r *runtime) decoding(fn func()) {
	if r.sandbox == nil || r.depth > 0 || !js.Properties().CanInterrupt {
		fn()
		return
	}
	r.inJS(fn)
}

// attempt runs fn and returns the exception or interruption it panics with.
func attempt(fn func()) (err error) {
	defer func() {
		switch x := recover().(type) {
		case nil:
		case *js.Exception:
			err = x
		case *js.InterruptedError:
			err = x
		default:
			panic(x)
		}
	}()
	fn()
	return nil
}

// function makes a JS function of fn.
func (r *runtime) function(fn func(call js.FunctionCall) js.Value) *js.Object {
	return r.vm.ToValue(fn).(*js.Object)
}

func isFunction(v js.Value) bool {
	_, ok := js.AssertFunction(v)
	return ok
}

// arg returns argument i, undefined when missing.
func arg(call js.FunctionCall, i int) js.Value { return call.Argument(i) }
