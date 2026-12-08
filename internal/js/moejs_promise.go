//go:build !js

package js

import (
	"weak"

	"github.com/MoeForge/moejs/engine"
)

type trackedReaction struct {
	ctx         any
	onFulfilled *engine.Object
	onRejected  *engine.Object
	derived     *engine.Object
	resolve     *engine.Object
	reject      *engine.Object
}

type trackedJob struct {
	reaction *trackedReaction
	arg      engine.Value
	rejected bool
}

type pendingPromise struct {
	reactions []*trackedReaction
	observed  bool
}

// installPromiseTracking wraps globalThis.Promise and Promise.prototype.then so
// that every promise reaction captures the AsyncContextTracker context at
// registration time and runs in a Go-managed job queue that survives budget
// cuts of unrelated calls. Because Promise.prototype.constructor is replaced
// with the wrapper constructor, await on any Promise also routes through
// Promise.prototype.then per ECMA-262 PromiseResolve.
func (r *Runtime) installPromiseTracking() {
	realm := r.realm
	r.pending = map[weak.Pointer[engine.Object]]*pendingPromise{}

	promiseKey := realm.KeyFromGoString("Promise")
	protoKey := realm.KeyFromGoString("prototype")
	ctorKey := realm.KeyFromGoString("constructor")
	thenKey := realm.KeyFromGoString("then")
	nameKey := realm.KeyFromGoString("name")
	lengthKey := realm.KeyFromGoString("length")

	r.ctorKey = ctorKey
	if sym, err := realm.Global.GetProp(realm, realm.KeyFromGoString("Symbol")); err == nil && sym.IsObject() {
		if sp, err := sym.AsObject().GetProp(realm, realm.KeyFromGoString("species")); err == nil {
			if k, err := realm.ToPropertyKey(sp); err == nil {
				r.speciesKey = k
			}
		}
	}

	origVal, err := realm.Global.GetProp(realm, promiseKey)
	if err != nil || !origVal.IsObject() {
		return
	}
	origCtor := origVal.AsObject()
	protoVal, err := origCtor.GetProp(realm, protoKey)
	if err != nil || !protoVal.IsObject() {
		return
	}
	proto := protoVal.AsObject()
	thenVal, err := proto.GetProp(realm, thenKey)
	if err != nil || !thenVal.IsObject() {
		return
	}
	origThen := thenVal.AsObject()

	r.origPromiseCtor = origCtor
	r.promiseProto = proto
	r.origPromiseThen = origThen

	requireNew := func(_ *engine.Realm, _ engine.Value, _ []engine.Value) (engine.Value, error) {
		return engine.Undefined(), realm.TypeError("Constructor Promise requires 'new'")
	}
	ctor := realm.NewNativeConstructor(engine.FromGoString("Promise"), 1, requireNew, r.constructPromise)
	r.promiseCtor = ctor

	for _, key := range origCtor.OwnPropertyKeys() {
		if key == nameKey || key == lengthKey || key == protoKey {
			continue
		}
		if desc, ok := origCtor.GetOwnProperty(key); ok {
			_, _ = ctor.DefineOwnProperty(realm, key, desc)
		}
	}

	var protoDesc engine.PropertyDescriptor
	protoDesc.SetValue(engine.ObjectValue(proto))
	protoDesc.SetWritable(false)
	protoDesc.SetEnumerable(false)
	protoDesc.SetConfigurable(false)
	_, _ = ctor.DefineOwnProperty(realm, protoKey, protoDesc)

	var ctorDesc engine.PropertyDescriptor
	ctorDesc.SetValue(engine.ObjectValue(ctor))
	ctorDesc.SetWritable(true)
	ctorDesc.SetEnumerable(false)
	ctorDesc.SetConfigurable(true)
	_, _ = proto.DefineOwnProperty(realm, ctorKey, ctorDesc)

	trackedThen := realm.NewHostFunction(engine.FromGoString("then"), 2, r.promiseThen)
	var thenDesc engine.PropertyDescriptor
	thenDesc.SetValue(engine.ObjectValue(trackedThen))
	thenDesc.SetWritable(true)
	thenDesc.SetEnumerable(false)
	thenDesc.SetConfigurable(true)
	_, _ = proto.DefineOwnProperty(realm, thenKey, thenDesc)

	var globalDesc engine.PropertyDescriptor
	globalDesc.SetValue(engine.ObjectValue(ctor))
	globalDesc.SetWritable(true)
	globalDesc.SetEnumerable(false)
	globalDesc.SetConfigurable(true)
	_, _ = realm.Global.DefineOwnProperty(realm, promiseKey, globalDesc)
}

func (r *Runtime) constructPromise(_ *engine.Realm, args []engine.Value, newTarget *engine.Object) (engine.Value, error) {
	if len(args) == 0 || !args[0].IsObject() || !args[0].AsObject().IsCallable() {
		return engine.Undefined(), r.realm.TypeError("Promise resolver is not a function")
	}
	executor := args[0].AsObject()

	var p, origResolve, origReject *engine.Object
	if newTarget == nil || newTarget == r.promiseCtor {
		p, origResolve, origReject = r.realm.NewPromiseWithResolvers()
	} else {
		// Preserve subclass prototype when constructing via `class Sub extends Promise`.
		capture := r.realm.NewHostFunction(engine.EmptyString(), 2, func(_ *engine.Realm, _ engine.Value, a []engine.Value) (engine.Value, error) {
			if len(a) > 0 && a[0].IsObject() {
				origResolve = a[0].AsObject()
			}
			if len(a) > 1 && a[1].IsObject() {
				origReject = a[1].AsObject()
			}
			return engine.Undefined(), nil
		})
		v, err := r.realm.Construct(engine.ObjectValue(r.origPromiseCtor), []engine.Value{engine.ObjectValue(capture)}, newTarget)
		if err != nil {
			return engine.Undefined(), err
		}
		p = v.AsObject()
	}

	resolveFn := r.wrapSettler(p, origResolve)
	rejectFn := r.wrapSettler(p, origReject)

	_, err := r.realm.CallObject(executor, engine.Undefined(), []engine.Value{
		engine.ObjectValue(resolveFn),
		engine.ObjectValue(rejectFn),
	})
	if err != nil {
		if thrown, ok := r.realm.ThrownValue(err); ok {
			if _, rerr := r.realm.CallObject(rejectFn, engine.Undefined(), []engine.Value{thrown}); rerr != nil {
				return engine.Undefined(), rerr
			}
			return engine.ObjectValue(p), nil
		}
		return engine.Undefined(), err
	}
	return engine.ObjectValue(p), nil
}

// wrapSettler wraps a promise's resolve or reject function so that synchronous
// settlement immediately moves pending reactions into r.jobs before the caller
// can be interrupted.
func (r *Runtime) wrapSettler(p, orig *engine.Object) *engine.Object {
	return r.realm.NewHostFunction(engine.EmptyString(), 1, func(_ *engine.Realm, _ engine.Value, args []engine.Value) (engine.Value, error) {
		var arg engine.Value = engine.Undefined()
		if len(args) > 0 {
			arg = args[0]
		}
		_, err := r.realm.CallObject(orig, engine.Undefined(), []engine.Value{arg})
		if err != nil {
			return engine.Undefined(), err
		}
		r.afterSettle(p)
		return engine.Undefined(), nil
	})
}

func (r *Runtime) afterSettle(p *engine.Object) {
	state, res, ok := p.PromiseResult()
	if !ok {
		return
	}
	if state != engine.PromisePending {
		r.flushPending(p, res, state == engine.PromiseRejected)
		return
	}
	// Still pending (e.g., resolved with a thenable): ensure the native fallback
	// observer flushes pending reactions when the thenable eventually settles p.
	if pp := r.pending[weak.Make(p)]; pp != nil && len(pp.reactions) > 0 {
		r.ensureObserved(p, pp)
	}
}

func (r *Runtime) promiseThen(_ *engine.Realm, this engine.Value, args []engine.Value) (engine.Value, error) {
	if !this.IsObject() || this.AsObject().Class() != engine.ClassPromise {
		return r.realm.CallObject(r.origPromiseThen, this, args)
	}
	if r.tracker == nil && r.jobFilter == nil {
		return r.realm.CallObject(r.origPromiseThen, this, args)
	}

	p := this.AsObject()
	var onFulfilled, onRejected *engine.Object
	if len(args) > 0 && args[0].IsObject() && args[0].AsObject().IsCallable() {
		onFulfilled = args[0].AsObject()
	}
	if len(args) > 1 && args[1].IsObject() && args[1].AsObject().IsCallable() {
		onRejected = args[1].AsObject()
	}

	var ctx any
	if r.tracker != nil {
		ctx = r.tracker.Grab()
	}

	derived, resFn, rejFn, err := r.newDerivedPromise(p)
	if err != nil {
		return engine.Undefined(), err
	}

	re := &trackedReaction{
		ctx:         ctx,
		onFulfilled: onFulfilled,
		onRejected:  onRejected,
		derived:     derived,
		resolve:     resFn,
		reject:      rejFn,
	}

	state, result, _ := p.PromiseResult()
	if state != engine.PromisePending {
		r.jobs = append(r.jobs, trackedJob{
			reaction: re,
			arg:      result,
			rejected: state == engine.PromiseRejected,
		})
	} else {
		key := weak.Make(p)
		pp := r.pending[key]
		if pp == nil {
			if len(r.pending) >= 2*r.pendingCompacted+256 {
				r.compactPending()
			}
			pp = &pendingPromise{}
			r.pending[key] = pp
		}
		pp.reactions = append(pp.reactions, re)
		r.ensureObserved(p, pp)
	}

	if derived == nil {
		return engine.Undefined(), nil
	}
	return engine.ObjectValue(derived), nil
}

func (r *Runtime) newDerivedPromise(p *engine.Object) (derived, resolve, reject *engine.Object, err error) {
	c, err := p.GetProp(r.realm, r.ctorKey)
	if err != nil {
		return nil, nil, nil, err
	}
	ctor := r.promiseCtor
	if !c.IsUndefined() {
		if !c.IsObject() {
			return nil, nil, nil, r.realm.TypeError("Promise constructor is not an object")
		}
		co := c.AsObject()
		if co != r.promiseCtor && co != r.origPromiseCtor {
			s, err := co.GetProp(r.realm, r.speciesKey)
			if err != nil {
				return nil, nil, nil, err
			}
			if !s.IsUndefined() && !s.IsNull() {
				if !engine.IsConstructor(s) {
					return nil, nil, nil, r.realm.TypeError("Promise species is not a constructor")
				}
				ctor = s.AsObject()
			}
		}
	}
	if ctor == r.promiseCtor || ctor == r.origPromiseCtor {
		d, res, rej := r.realm.NewPromiseWithResolvers()
		return d, res, rej, nil
	}
	var capRes, capRej *engine.Object
	exec := r.realm.NewHostFunction(engine.EmptyString(), 2, func(_ *engine.Realm, _ engine.Value, args []engine.Value) (engine.Value, error) {
		if capRes != nil || capRej != nil {
			return engine.Undefined(), r.realm.TypeError("Promise executor already called")
		}
		if len(args) > 0 && args[0].IsObject() {
			capRes = args[0].AsObject()
		}
		if len(args) > 1 && args[1].IsObject() {
			capRej = args[1].AsObject()
		}
		return engine.Undefined(), nil
	})
	v, err := r.realm.Construct(engine.ObjectValue(ctor), []engine.Value{engine.ObjectValue(exec)}, nil)
	if err != nil {
		return nil, nil, nil, err
	}
	if capRes == nil || !capRes.IsCallable() || capRej == nil || !capRej.IsCallable() {
		return nil, nil, nil, r.realm.TypeError("Promise resolve or reject function is not callable")
	}
	if v.IsObject() {
		return v.AsObject(), capRes, capRej, nil
	}
	return nil, capRes, capRej, nil
}

// ensureObserved attaches a one-shot native observer to p so that promises
// settled internally by moejs (such as async function results or thenable
// adoptions) still flush their pending tracked reactions into r.jobs.
func (r *Runtime) ensureObserved(p *engine.Object, pp *pendingPromise) {
	if pp.observed {
		return
	}
	pp.observed = true
	wp := weak.Make(p)
	flush := func(rejected bool) *engine.Object {
		return r.realm.NewHostFunction(engine.EmptyString(), 1, func(_ *engine.Realm, _ engine.Value, args []engine.Value) (engine.Value, error) {
			obj := wp.Value()
			if obj == nil {
				return engine.Undefined(), nil
			}
			var arg engine.Value = engine.Undefined()
			if len(args) > 0 {
				arg = args[0]
			}
			r.flushPending(obj, arg, rejected)
			return engine.Undefined(), nil
		})
	}
	_, _ = r.realm.CallObject(r.origPromiseThen, engine.ObjectValue(p), []engine.Value{
		engine.ObjectValue(flush(false)),
		engine.ObjectValue(flush(true)),
	})
}

func (r *Runtime) flushPending(p *engine.Object, val engine.Value, rejected bool) {
	key := weak.Make(p)
	pp := r.pending[key]
	if pp == nil {
		return
	}
	delete(r.pending, key)
	for _, re := range pp.reactions {
		r.jobs = append(r.jobs, trackedJob{
			reaction: re,
			arg:      val,
			rejected: rejected,
		})
	}
}

func (r *Runtime) compactPending() {
	for w := range r.pending {
		if w.Value() == nil {
			delete(r.pending, w)
		}
	}
	r.pendingCompacted = len(r.pending)
}

func (r *Runtime) dropTrackedJobs() {
	clear(r.jobs)
	if cap(r.jobs) > 1024 {
		r.jobs = nil
	} else {
		r.jobs = r.jobs[:0]
	}
}

func (r *Runtime) drainTrackedJobs(callErr error) error {
	if r.draining {
		return callErr
	}
	r.draining = true
	defer func() { r.draining = false }()
	for len(r.jobs) > 0 {
		if ierr := r.realm.CheckInterrupt(); ierr != nil {
			if r.jobFilter == nil {
				r.dropTrackedJobs()
			}
			return r.wrapInterrupted(ierr, callErr)
		}
		jb := r.jobs[0]
		r.jobs[0] = trackedJob{}
		r.jobs = r.jobs[1:]
		if len(r.jobs) == 0 {
			r.jobs = r.jobs[:0]
		}
		if r.jobFilter != nil && !r.jobFilter(jb.reaction.ctx) {
			continue
		}
		jerr, interrupted := r.runTrackedJobWithContext(jb)
		if interrupted {
			if r.jobFilter == nil {
				r.dropTrackedJobs()
			}
			return r.wrapInterrupted(jerr, callErr)
		}
		if jerr != nil && callErr == nil {
			callErr = jerr
		}
	}
	if cap(r.jobs) > 1024 {
		r.jobs = nil
	}
	return callErr
}

func (r *Runtime) runTrackedJobWithContext(jb trackedJob) (err error, interrupted bool) {
	t := r.tracker
	if t != nil {
		t.Resumed(jb.reaction.ctx)
		// Leave Resumed on the stack when interrupted so the host's slice
		// handler observes the interrupted reaction's owner; unwind normally on
		// completion or Go panic.
		exited := false
		defer func() {
			if !exited && !interrupted {
				t.Exited()
			}
		}()
		err = r.runTrackedJob(jb)
		if _, ok := err.(*engine.InterruptedError); ok {
			interrupted = true
			return err, true
		}
		exited = true
		t.Exited()
		return err, false
	}
	err = r.runTrackedJob(jb)
	_, interrupted = err.(*engine.InterruptedError)
	return err, interrupted
}

func (r *Runtime) runTrackedJob(jb trackedJob) error {
	re := jb.reaction
	var handler *engine.Object
	if jb.rejected {
		handler = re.onRejected
	} else {
		handler = re.onFulfilled
	}
	re.onFulfilled, re.onRejected = nil, nil

	v := jb.arg
	rejected := jb.rejected

	if handler != nil {
		res, err := r.callTracked(handler, engine.Undefined(), []engine.Value{v})
		if err == nil {
			v, rejected = res, false
		} else if thrown, ok := r.realm.ThrownValue(err); ok {
			v, rejected = thrown, true
		} else {
			return err
		}
	}

	if re.derived == nil {
		return nil
	}
	settleFn := re.resolve
	if rejected {
		settleFn = re.reject
	}
	if settleFn == nil {
		return nil
	}
	if _, err := r.callTracked(settleFn, engine.Undefined(), []engine.Value{v}); err != nil {
		return err
	}
	r.afterSettle(re.derived)
	return nil
}

// callTracked invokes fn inside a moejs HoldJobs/ReleaseJobs frame so any
// engine-internal microtasks it queues (such as async function resumptions or
// await reactions) drain under the current tracked job's owner.
func (r *Runtime) callTracked(fn *engine.Object, this engine.Value, args []engine.Value) (res engine.Value, err error) {
	realm := r.realm
	saved := realm.CallState()
	realm.HoldJobs()
	r.depth++
	done := false
	defer func() {
		r.depth--
		if !done {
			realm.RestoreCallState(saved)
			realm.DropJobs(errPanicked)
		}
	}()
	res, err = realm.CallObject(fn, this, args)
	err = realm.ReleaseJobs(err)
	done = true
	return res, err
}

func (r *Runtime) wrapInterrupted(err, callErr error) error {
	if ie, ok := err.(*engine.InterruptedError); ok {
		return &InterruptedError{err: ie, callErr: r.wrapError(callErr)}
	}
	return err
}

func (r *Runtime) promiseLiveRoots(add func(engine.Value)) {
	for _, jb := range r.jobs {
		add(jb.arg)
		addReactionRoots(jb.reaction, add)
	}
	r.compactPending()
	for w, pp := range r.pending {
		if obj := w.Value(); obj != nil {
			add(engine.ObjectValue(obj))
			for _, re := range pp.reactions {
				addReactionRoots(re, add)
			}
		}
	}
}

func addReactionRoots(re *trackedReaction, add func(engine.Value)) {
	if re == nil {
		return
	}
	for _, o := range []*engine.Object{re.onFulfilled, re.onRejected, re.derived, re.resolve, re.reject} {
		if o != nil {
			add(engine.ObjectValue(o))
		}
	}
}
