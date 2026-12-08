//go:build !js

package js

import (
	"math"
	"strings"
	"unsafe"

	"github.com/MoeForge/moejs/engine"
)

const (
	jsValueSize        = int64(unsafe.Sizeof(engine.Value{}))
	jsStringHeaderSize = int64(unsafe.Sizeof(engine.String{}))
	maxSafeInt64       = (1 << 53) - 1
	memCheckStride     = 1024
)

type memBuiltins struct {
	installed bool

	// Original constructors and methods.
	origArrayBufferCtor     *engine.Object
	wrappedArrayBufferCtor  *engine.Object
	origArrayBufferSlice    *engine.Object
	origArrayBufferTransfer *engine.Object
	origArrayBufferTransFix *engine.Object
	origArrayBufferResize   *engine.Object

	origTypedArrayFrom   *engine.Object
	origTypedArraySlice  *engine.Object
	origTypedArrayToRev  *engine.Object
	origTypedArrayToSort *engine.Object
	origTypedArrayWith   *engine.Object
	origTypedArrayJoin   *engine.Object
	origTypedArrayToLoc  *engine.Object
	typedArrayLenGetter  *engine.Object

	origArrayCtor      *engine.Object
	wrappedArrayCtor   *engine.Object
	origArrayFrom      *engine.Object
	origArrayFlat      *engine.Object
	origArrayFlatMap   *engine.Object
	origArrayConcat    *engine.Object
	origArrayJoin      *engine.Object
	origArrayToLocale  *engine.Object
	origArraySlice     *engine.Object
	origArraySplice    *engine.Object
	origArrayToSpliced *engine.Object
	origArrayToRev     *engine.Object
	origArrayToSort    *engine.Object
	origArrayWith      *engine.Object
	origArrayFill      *engine.Object

	origStringRepeat   *engine.Object
	origStringPadStart *engine.Object
	origStringPadEnd   *engine.Object
	origStringSplit    *engine.Object
	origStringRaw      *engine.Object

	// Cached property keys.
	iteratorKey   engine.PropertyKey
	spreadableKey engine.PropertyKey
	nextKey       engine.PropertyKey
	doneKey       engine.PropertyKey
	valueKey      engine.PropertyKey
	returnKey     engine.PropertyKey
	rawKey        engine.PropertyKey
	toLocaleKey   engine.PropertyKey
	maxByteLenKey engine.PropertyKey

	// Active join/toLocaleString objects for cycle detection.
	joinStack []*engine.Object
}

// installMemoryBuiltins wraps high-allocation built-ins on r before hardening
// freezes the realm's intrinsics. It runs only when SetMemoryLimit is enabled
// with a positive limit, leaving ordinary runtimes untouched.
func (r *Runtime) installMemoryBuiltins() {
	if r.memBuiltins.installed {
		return
	}
	r.memBuiltins.installed = true

	realm := r.realm
	mb := &r.memBuiltins

	// Cache well-known symbol and string keys.
	if symObj, err := realm.Global.GetProp(realm, realm.KeyFromGoString("Symbol")); err == nil && symObj.IsObject() {
		so := symObj.AsObject()
		if v, err := so.GetProp(realm, realm.KeyFromGoString("iterator")); err == nil && v.IsSymbol() {
			mb.iteratorKey = engine.SymbolKey(v.AsSymbol())
		}
		if v, err := so.GetProp(realm, realm.KeyFromGoString("isConcatSpreadable")); err == nil && v.IsSymbol() {
			mb.spreadableKey = engine.SymbolKey(v.AsSymbol())
		}
	}
	mb.nextKey = realm.KeyFromGoString("next")
	mb.doneKey = realm.KeyFromGoString("done")
	mb.valueKey = realm.KeyFromGoString("value")
	mb.returnKey = realm.KeyFromGoString("return")
	mb.rawKey = realm.KeyFromGoString("raw")
	mb.toLocaleKey = realm.KeyFromGoString("toLocaleString")
	mb.maxByteLenKey = realm.KeyFromGoString("maxByteLength")

	r.installArrayBufferGuards()
	r.installTypedArrayGuards()
	r.installArrayGuards()
	r.installStringGuards()
}

// mulInt64 returns a*b, saturating at math.MaxInt64 on overflow.
func mulInt64(a, b int64) int64 {
	if a <= 0 || b <= 0 {
		return 0
	}
	if a > math.MaxInt64/b {
		return math.MaxInt64
	}
	return a * b
}

// addInt64 returns a+b, saturating at math.MaxInt64 on overflow.
func addInt64(a, b int64) int64 {
	if a <= 0 {
		return b
	}
	if b <= 0 {
		return a
	}
	if a > math.MaxInt64-b {
		return math.MaxInt64
	}
	return a + b
}

func stringByteSize(s *engine.String) int64 {
	if s == nil {
		return 0
	}
	n := int64(s.Len())
	if !s.IsASCII() {
		return mulInt64(n, 2)
	}
	return n
}

// checkMemoryNeed verifies that need bytes fit within the realm's memory limit.
// If not, it interrupts the realm with an uncatchable *engine.MemoryLimitError
// so the sandbox stops immediately with ERR_NSH_QUOTA_EXCEEDED.
func (r *Runtime) checkMemoryNeed(need int64) error {
	if err := r.realm.CheckInterrupt(); err != nil {
		return err
	}
	limit := r.realm.MemoryLimit()
	if limit <= 0 || need <= 0 {
		return nil
	}
	st := r.realm.Stats()
	live := st.LiveBytes
	if live == 0 {
		live = r.memBaseLive
	}
	if need > r.memUserLimit {
		return r.memoryLimitExceeded(limit, live, addInt64(st.RequestAllocatedBytes, need))
	}
	if addInt64(addInt64(live, st.RequestAllocatedBytes), need) <= limit {
		return nil
	}
	// Try rebasing first so garbage from earlier allocations does not cause a
	// false positive.
	if err := r.realm.RebaseAllocation(func(func(engine.Value)) {}); err != nil {
		if mle, ok := err.(*engine.MemoryLimitError); ok {
			r.realm.Interrupt(mle)
			return r.realm.CheckInterrupt()
		}
		return err
	}
	st = r.realm.Stats()
	live = st.LiveBytes
	if live == 0 || st.RequestAllocatedBytes > 0 {
		live = r.realm.MeasureLive(func(func(engine.Value)) {})
	}
	if addInt64(live, need) > limit {
		return r.memoryLimitExceeded(limit, live, need)
	}
	return nil
}

func (r *Runtime) memoryLimitExceeded(limit, live, allocated int64) error {
	if err := r.realm.CheckInterrupt(); err != nil {
		return err
	}
	r.realm.Interrupt(&engine.MemoryLimitError{
		Limit:     limit,
		Live:      live,
		Allocated: allocated,
	})
	return r.realm.CheckInterrupt()
}

// wrapMethod replaces obj[name] with a host function preserving the original
// property descriptor and returns the original function object.
func (r *Runtime) wrapMethod(obj *engine.Object, name string, length int, fn engine.NativeFunc) *engine.Object {
	realm := r.realm
	key := realm.KeyFromGoString(name)
	origDesc, ok := obj.GetOwnProperty(key)
	if !ok || !origDesc.HasValue() || !origDesc.Value.IsObject() {
		return nil
	}
	orig := origDesc.Value.AsObject()
	wrapped := realm.NewHostFunction(engine.FromGoString(name), length, fn)
	var d engine.PropertyDescriptor
	d.SetValue(engine.ObjectValue(wrapped))
	d.SetWritable(origDesc.Writable())
	d.SetEnumerable(origDesc.Enumerable())
	d.SetConfigurable(origDesc.Configurable())
	_, _ = obj.DefineOwnProperty(realm, key, d)
	return orig
}

// wrapConstructor replaces global[name] with a native constructor preserving
// its [[Prototype]], all own properties (including symbols and accessors),
// and updating prototype.constructor.
func (r *Runtime) wrapConstructor(name string, length int, call engine.NativeFunc, ctor engine.NativeCtor) (orig, wrapped, proto *engine.Object) {
	realm := r.realm
	key := realm.KeyFromGoString(name)
	origDesc, ok := realm.Global.GetOwnProperty(key)
	if !ok || !origDesc.HasValue() || !origDesc.Value.IsObject() {
		return nil, nil, nil
	}
	orig = origDesc.Value.AsObject()
	wrapped = realm.NewNativeConstructor(engine.FromGoString(name), length, call, ctor)

	if p, err := realm.PrototypeOf(orig); err == nil && p != nil {
		wrapped.SetPrototypeOf(realm, p)
	}

	nameKey := realm.KeyFromGoString("name")
	lenKey := realm.KeyFromGoString("length")
	protoKey := realm.KeyFromGoString("prototype")

	for _, k := range orig.OwnPropertyKeys() {
		if k == nameKey || k == lenKey {
			continue
		}
		if d, ok := orig.GetOwnProperty(k); ok {
			_, _ = wrapped.DefineOwnProperty(realm, k, d)
		}
	}

	if pv, err := orig.GetProp(realm, protoKey); err == nil && pv.IsObject() {
		proto = pv.AsObject()
		ctorKey := realm.KeyFromGoString("constructor")
		if cd, ok := proto.GetOwnProperty(ctorKey); ok && cd.Configurable() {
			var nd engine.PropertyDescriptor
			nd.SetValue(engine.ObjectValue(wrapped))
			nd.SetWritable(cd.Writable())
			nd.SetEnumerable(cd.Enumerable())
			nd.SetConfigurable(cd.Configurable())
			_, _ = proto.DefineOwnProperty(realm, ctorKey, nd)
		}
	}

	var gd engine.PropertyDescriptor
	gd.SetValue(engine.ObjectValue(wrapped))
	gd.SetWritable(origDesc.Writable())
	gd.SetEnumerable(origDesc.Enumerable())
	gd.SetConfigurable(origDesc.Configurable())
	_, _ = realm.Global.DefineOwnProperty(realm, key, gd)
	return orig, wrapped, proto
}

func delegateNewTarget(newTarget, wrapped, orig *engine.Object) *engine.Object {
	if newTarget == nil || newTarget == wrapped {
		return orig
	}
	return newTarget
}

func toIndexChecked(realm *engine.Realm, v engine.Value) (int64, error) {
	if v.IsUndefined() {
		return 0, nil
	}
	n, err := realm.ToIntegerOrInfinity(v)
	if err != nil {
		return 0, err
	}
	if n < 0 {
		return 0, realm.RangeError("Invalid length")
	}
	if math.IsInf(n, 1) || n > float64(maxSafeInt64) {
		return 0, realm.RangeError("Invalid length")
	}
	return int64(n), nil
}

// --- ArrayBuffer ------------------------------------------------------------

func (r *Runtime) installArrayBufferGuards() {
	mb := &r.memBuiltins
	orig, wrapped, proto := r.wrapConstructor("ArrayBuffer", 1, nil, r.arrayBufferCtor)
	if orig == nil {
		return
	}
	mb.origArrayBufferCtor = orig
	mb.wrappedArrayBufferCtor = wrapped

	if proto != nil {
		mb.origArrayBufferSlice = r.wrapMethod(proto, "slice", 2, r.arrayBufferSlice)
		mb.origArrayBufferTransfer = r.wrapMethod(proto, "transfer", 0, r.arrayBufferTransfer)
		mb.origArrayBufferTransFix = r.wrapMethod(proto, "transferToFixedLength", 0, r.arrayBufferTransferToFixedLength)
		mb.origArrayBufferResize = r.wrapMethod(proto, "resize", 1, r.arrayBufferResize)
	}
}

func (r *Runtime) arrayBufferCtor(realm *engine.Realm, args []engine.Value, newTarget *engine.Object) (engine.Value, error) {
	mb := &r.memBuiltins
	target := delegateNewTarget(newTarget, mb.wrappedArrayBufferCtor, mb.origArrayBufferCtor)
	if realm.MemoryLimit() <= 0 {
		return realm.Construct(engine.ObjectValue(mb.origArrayBufferCtor), args, target)
	}
	var length int64
	if len(args) > 0 {
		var err error
		length, err = toIndexChecked(realm, args[0])
		if err != nil {
			return engine.Undefined(), err
		}
	}
	if err := r.checkMemoryNeed(length); err != nil {
		return engine.Undefined(), err
	}
	callArgs := make([]engine.Value, len(args))
	copy(callArgs, args)
	if len(callArgs) > 0 {
		callArgs[0] = engine.NumberValue(float64(length))
	}
	return realm.Construct(engine.ObjectValue(mb.origArrayBufferCtor), callArgs, target)
}

func (r *Runtime) arrayBufferSlice(realm *engine.Realm, this engine.Value, args []engine.Value) (engine.Value, error) {
	mb := &r.memBuiltins
	if realm.MemoryLimit() <= 0 || !this.IsObject() {
		return realm.CallObject(mb.origArrayBufferSlice, this, args)
	}
	o := this.AsObject()
	data, ok := o.BufferData()
	if !ok || o.IsDetachedBuffer() {
		return realm.CallObject(mb.origArrayBufferSlice, this, args)
	}
	curLen := int64(len(data))
	first := int64(0)
	if len(args) > 0 && !args[0].IsUndefined() {
		rel, err := realm.ToIntegerOrInfinity(args[0])
		if err != nil {
			return engine.Undefined(), err
		}
		first = clampRelativeIndex(rel, curLen)
	}
	final := curLen
	if len(args) > 1 && !args[1].IsUndefined() {
		rel, err := realm.ToIntegerOrInfinity(args[1])
		if err != nil {
			return engine.Undefined(), err
		}
		final = clampRelativeIndex(rel, curLen)
	}
	newLen := max(final-first, 0)
	if err := r.checkMemoryNeed(newLen); err != nil {
		return engine.Undefined(), err
	}
	return realm.CallObject(mb.origArrayBufferSlice, this, []engine.Value{
		engine.NumberValue(float64(first)),
		engine.NumberValue(float64(final)),
	})
}

func (r *Runtime) arrayBufferTransferCommon(realm *engine.Realm, orig *engine.Object, this engine.Value, args []engine.Value) (engine.Value, error) {
	if realm.MemoryLimit() <= 0 || !this.IsObject() {
		return realm.CallObject(orig, this, args)
	}
	o := this.AsObject()
	data, ok := o.BufferData()
	if !ok || o.IsDetachedBuffer() {
		return realm.CallObject(orig, this, args)
	}
	newLen := int64(len(data))
	callArgs := args
	if len(args) > 0 && !args[0].IsUndefined() {
		var err error
		newLen, err = toIndexChecked(realm, args[0])
		if err != nil {
			return engine.Undefined(), err
		}
		callArgs = []engine.Value{engine.NumberValue(float64(newLen))}
	}
	if err := r.checkMemoryNeed(newLen); err != nil {
		return engine.Undefined(), err
	}
	return realm.CallObject(orig, this, callArgs)
}

func (r *Runtime) arrayBufferTransfer(realm *engine.Realm, this engine.Value, args []engine.Value) (engine.Value, error) {
	return r.arrayBufferTransferCommon(realm, r.memBuiltins.origArrayBufferTransfer, this, args)
}

func (r *Runtime) arrayBufferTransferToFixedLength(realm *engine.Realm, this engine.Value, args []engine.Value) (engine.Value, error) {
	return r.arrayBufferTransferCommon(realm, r.memBuiltins.origArrayBufferTransFix, this, args)
}

func (r *Runtime) arrayBufferResize(realm *engine.Realm, this engine.Value, args []engine.Value) (engine.Value, error) {
	mb := &r.memBuiltins
	if realm.MemoryLimit() <= 0 || !this.IsObject() {
		return realm.CallObject(mb.origArrayBufferResize, this, args)
	}
	var newLen int64
	if len(args) > 0 {
		var err error
		newLen, err = toIndexChecked(realm, args[0])
		if err != nil {
			return engine.Undefined(), err
		}
	}
	if err := r.checkMemoryNeed(newLen); err != nil {
		return engine.Undefined(), err
	}
	return realm.CallObject(mb.origArrayBufferResize, this, []engine.Value{engine.NumberValue(float64(newLen))})
}

// --- TypedArray -------------------------------------------------------------

func (r *Runtime) installTypedArrayGuards() {
	realm := r.realm
	mb := &r.memBuiltins

	u8Val, err := realm.Global.GetProp(realm, realm.KeyFromGoString("Uint8Array"))
	if err != nil || !u8Val.IsObject() {
		return
	}
	typedArrayCtor, err := realm.PrototypeOf(u8Val.AsObject())
	if err != nil || typedArrayCtor == nil {
		return
	}
	taProtoVal, err := typedArrayCtor.GetProp(realm, realm.KeyFromGoString("prototype"))
	if err != nil || !taProtoVal.IsObject() {
		return
	}
	taProto := taProtoVal.AsObject()

	if ld, ok := taProto.GetOwnProperty(realm.KeyFromGoString("length")); ok && ld.HasGet() && ld.GetterObject() != nil {
		mb.typedArrayLenGetter = ld.GetterObject()
	}

	// Wrap %TypedArray%.from and %TypedArray%.prototype allocating methods.
	mb.origTypedArrayFrom = r.wrapMethod(typedArrayCtor, "from", 1, r.typedArrayFrom)
	mb.origTypedArraySlice = r.wrapMethod(taProto, "slice", 2, r.typedArraySlice)
	mb.origTypedArrayToRev = r.wrapMethod(taProto, "toReversed", 0, r.typedArrayToReversed)
	mb.origTypedArrayToSort = r.wrapMethod(taProto, "toSorted", 1, r.typedArrayToSorted)
	mb.origTypedArrayWith = r.wrapMethod(taProto, "with", 2, r.typedArrayWith)
	mb.origTypedArrayJoin = r.wrapMethod(taProto, "join", 1, r.typedArrayJoin)
	mb.origTypedArrayToLoc = r.wrapMethod(taProto, "toLocaleString", 0, r.typedArrayToLocaleString)

	// Discover and wrap every concrete TypedArray constructor.
	bpeKey := realm.KeyFromGoString("BYTES_PER_ELEMENT")
	for _, k := range realm.Global.OwnPropertyKeys() {
		d, ok := realm.Global.GetOwnProperty(k)
		if !ok || !d.HasValue() || !d.Value.IsObject() {
			continue
		}
		o := d.Value.AsObject()
		if !o.IsCallable() {
			continue
		}
		p, err := realm.PrototypeOf(o)
		if err != nil || p != typedArrayCtor {
			continue
		}
		bpeVal, err := o.GetProp(realm, bpeKey)
		if err != nil || !bpeVal.IsNumber() {
			continue
		}
		bpe := int64(bpeVal.AsNumber())
		if bpe <= 0 {
			continue
		}
		name := k.GoString()
		r.wrapConcreteTypedArray(name, bpe)
	}
}

func (r *Runtime) wrapConcreteTypedArray(name string, bpe int64) {
	var origCtor, wrappedCtor *engine.Object
	ctor := func(realm *engine.Realm, args []engine.Value, newTarget *engine.Object) (engine.Value, error) {
		target := delegateNewTarget(newTarget, wrappedCtor, origCtor)
		if realm.MemoryLimit() <= 0 || len(args) == 0 {
			return realm.Construct(engine.ObjectValue(origCtor), args, target)
		}
		first := args[0]
		if !first.IsObject() {
			length, err := toIndexChecked(realm, first)
			if err != nil {
				return engine.Undefined(), err
			}
			if err := r.checkMemoryNeed(mulInt64(length, bpe)); err != nil {
				return engine.Undefined(), err
			}
			return realm.Construct(engine.ObjectValue(origCtor), []engine.Value{engine.NumberValue(float64(length))}, target)
		}
		obj := first.AsObject()
		// Another TypedArray: read its internal length (immune to shadowed .length).
		// Check before BufferData since BufferData also matches TypedArray views.
		if elems, isTA := obj.TypedArrayElements(); isTA {
			n := typedArrayElementsLen(elems)
			if err := r.checkMemoryNeed(mulInt64(n, bpe)); err != nil {
				return engine.Undefined(), err
			}
			return realm.Construct(engine.ObjectValue(origCtor), args, target)
		}
		// ArrayBuffer / SharedArrayBuffer view: shares existing buffer, no new buffer allocation.
		if _, isBuf := obj.BufferData(); isBuf {
			return realm.Construct(engine.ObjectValue(origCtor), args, target)
		}
		// Check @@iterator.
		usingIter, err := realm.GetMethod(first, r.memBuiltins.iteratorKey)
		if err != nil {
			return engine.Undefined(), err
		}
		if !usingIter.IsUndefined() {
			items, err := r.collectIterable(first, usingIter, bpe)
			if err != nil {
				return engine.Undefined(), err
			}
			return realm.Construct(engine.ObjectValue(origCtor), []engine.Value{engine.ObjectValue(realm.NewArrayFromSlice(items))}, target)
		}
		// Array-like: read length ONCE and copy into a new TypedArray so a getter cannot grow on a second read.
		length, err := realm.LengthOfArrayLike(obj)
		if err != nil {
			return engine.Undefined(), err
		}
		if err := r.checkMemoryNeed(mulInt64(length, bpe)); err != nil {
			return engine.Undefined(), err
		}
		taVal, err := realm.Construct(engine.ObjectValue(origCtor), []engine.Value{engine.NumberValue(float64(length))}, target)
		if err != nil {
			return engine.Undefined(), err
		}
		taObj := taVal.AsObject()
		for k := int64(0); k < length; k++ {
			if k%memCheckStride == 0 {
				if err := realm.CheckInterrupt(); err != nil {
					return engine.Undefined(), err
				}
			}
			v, err := obj.GetProp(realm, indexPropertyKey(realm, k))
			if err != nil {
				return engine.Undefined(), err
			}
			if err := taObj.SetProp(realm, indexPropertyKey(realm, k), v); err != nil {
				return engine.Undefined(), err
			}
		}
		return taVal, nil
	}
	origCtor, wrappedCtor, _ = r.wrapConstructor(name, 3, nil, ctor)
}

func typedArrayElementsLen(elems any) int64 {
	switch s := elems.(type) {
	case []int8:
		return int64(len(s))
	case []uint8:
		return int64(len(s))
	case []int16:
		return int64(len(s))
	case []uint16:
		return int64(len(s))
	case []int32:
		return int64(len(s))
	case []uint32:
		return int64(len(s))
	case []float32:
		return int64(len(s))
	case []float64:
		return int64(len(s))
	case []int64:
		return int64(len(s))
	case []uint64:
		return int64(len(s))
	}
	return 0
}

func (r *Runtime) typedArrayTrueLen(o *engine.Object) (int64, error) {
	if elems, ok := o.TypedArrayElements(); ok {
		return typedArrayElementsLen(elems), nil
	}
	if r.memBuiltins.typedArrayLenGetter != nil {
		v, err := r.realm.CallObject(r.memBuiltins.typedArrayLenGetter, engine.ObjectValue(o), nil)
		if err != nil {
			return 0, err
		}
		if v.IsNumber() {
			return int64(v.AsNumber()), nil
		}
	}
	return 0, nil
}

func (r *Runtime) typedArrayBPE(o *engine.Object) int64 {
	bpeVal, err := o.GetProp(r.realm, r.realm.KeyFromGoString("BYTES_PER_ELEMENT"))
	if err == nil && bpeVal.IsNumber() && bpeVal.AsNumber() > 0 {
		return int64(bpeVal.AsNumber())
	}
	return 8
}

func (r *Runtime) typedArrayFrom(realm *engine.Realm, this engine.Value, args []engine.Value) (engine.Value, error) {
	mb := &r.memBuiltins
	if realm.MemoryLimit() <= 0 || len(args) == 0 || !engine.IsConstructor(this) {
		return realm.CallObject(mb.origTypedArrayFrom, this, args)
	}
	bpe := r.typedArrayBPE(this.AsObject())
	source := args[0]
	mapfn := engine.Undefined()
	thisArg := engine.Undefined()
	if len(args) > 1 && !args[1].IsUndefined() {
		if !engine.IsCallable(args[1]) {
			return engine.Undefined(), realm.TypeError("TypedArray.from mapfn is not callable")
		}
		mapfn = args[1]
		if len(args) > 2 {
			thisArg = args[2]
		}
	}
	usingIter, err := realm.GetMethod(source, mb.iteratorKey)
	if err != nil {
		return engine.Undefined(), err
	}
	if !usingIter.IsUndefined() {
		items, err := r.collectIterable(source, usingIter, bpe)
		if err != nil {
			return engine.Undefined(), err
		}
		callArgs := []engine.Value{engine.ObjectValue(realm.NewArrayFromSlice(items))}
		if !mapfn.IsUndefined() {
			callArgs = append(callArgs, mapfn, thisArg)
		}
		return realm.CallObject(mb.origTypedArrayFrom, this, callArgs)
	}
	o, err := realm.ToObject(source)
	if err != nil {
		return engine.Undefined(), err
	}
	length, err := realm.LengthOfArrayLike(o)
	if err != nil {
		return engine.Undefined(), err
	}
	if err := r.checkMemoryNeed(mulInt64(length, bpe)); err != nil {
		return engine.Undefined(), err
	}
	taVal, err := realm.Construct(this, []engine.Value{engine.NumberValue(float64(length))}, nil)
	if err != nil {
		return engine.Undefined(), err
	}
	taObj := taVal.AsObject()
	for k := int64(0); k < length; k++ {
		if k%memCheckStride == 0 {
			if err := realm.CheckInterrupt(); err != nil {
				return engine.Undefined(), err
			}
		}
		v, err := o.GetProp(realm, indexPropertyKey(realm, k))
		if err != nil {
			return engine.Undefined(), err
		}
		if !mapfn.IsUndefined() {
			v, err = realm.Call(mapfn, thisArg, []engine.Value{v, engine.NumberValue(float64(k))})
			if err != nil {
				return engine.Undefined(), err
			}
		}
		if err := taObj.SetProp(realm, indexPropertyKey(realm, k), v); err != nil {
			return engine.Undefined(), err
		}
	}
	return taVal, nil
}

func (r *Runtime) typedArraySlice(realm *engine.Realm, this engine.Value, args []engine.Value) (engine.Value, error) {
	mb := &r.memBuiltins
	if realm.MemoryLimit() <= 0 || !this.IsObject() {
		return realm.CallObject(mb.origTypedArraySlice, this, args)
	}
	o := this.AsObject()
	if _, ok := o.TypedArrayElements(); !ok {
		return realm.CallObject(mb.origTypedArraySlice, this, args)
	}
	length, err := r.typedArrayTrueLen(o)
	if err != nil {
		return engine.Undefined(), err
	}
	k := int64(0)
	if len(args) > 0 && !args[0].IsUndefined() {
		rel, err := realm.ToIntegerOrInfinity(args[0])
		if err != nil {
			return engine.Undefined(), err
		}
		k = clampRelativeIndex(rel, length)
	}
	final := length
	if len(args) > 1 && !args[1].IsUndefined() {
		rel, err := realm.ToIntegerOrInfinity(args[1])
		if err != nil {
			return engine.Undefined(), err
		}
		final = clampRelativeIndex(rel, length)
	}
	count := max(final-k, 0)
	if err := r.checkMemoryNeed(mulInt64(count, r.typedArrayBPE(o))); err != nil {
		return engine.Undefined(), err
	}
	return realm.CallObject(mb.origTypedArraySlice, this, []engine.Value{
		engine.NumberValue(float64(k)),
		engine.NumberValue(float64(final)),
	})
}

func (r *Runtime) typedArrayCheckFullCopy(realm *engine.Realm, orig *engine.Object, this engine.Value, args []engine.Value) (engine.Value, error) {
	if realm.MemoryLimit() <= 0 || !this.IsObject() {
		return realm.CallObject(orig, this, args)
	}
	o := this.AsObject()
	if _, ok := o.TypedArrayElements(); !ok {
		return realm.CallObject(orig, this, args)
	}
	length, err := r.typedArrayTrueLen(o)
	if err != nil {
		return engine.Undefined(), err
	}
	if err := r.checkMemoryNeed(mulInt64(length, r.typedArrayBPE(o))); err != nil {
		return engine.Undefined(), err
	}
	return realm.CallObject(orig, this, args)
}

func (r *Runtime) typedArrayToReversed(realm *engine.Realm, this engine.Value, args []engine.Value) (engine.Value, error) {
	return r.typedArrayCheckFullCopy(realm, r.memBuiltins.origTypedArrayToRev, this, args)
}

func (r *Runtime) typedArrayToSorted(realm *engine.Realm, this engine.Value, args []engine.Value) (engine.Value, error) {
	return r.typedArrayCheckFullCopy(realm, r.memBuiltins.origTypedArrayToSort, this, args)
}

func (r *Runtime) typedArrayWith(realm *engine.Realm, this engine.Value, args []engine.Value) (engine.Value, error) {
	return r.typedArrayCheckFullCopy(realm, r.memBuiltins.origTypedArrayWith, this, args)
}

func (r *Runtime) typedArrayJoin(realm *engine.Realm, this engine.Value, args []engine.Value) (engine.Value, error) {
	mb := &r.memBuiltins
	if realm.MemoryLimit() <= 0 || !this.IsObject() {
		return realm.CallObject(mb.origTypedArrayJoin, this, args)
	}
	o := this.AsObject()
	if _, ok := o.TypedArrayElements(); !ok {
		return realm.CallObject(mb.origTypedArrayJoin, this, args)
	}
	length, err := r.typedArrayTrueLen(o)
	if err != nil {
		return engine.Undefined(), err
	}
	sep := ","
	sepBytes := int64(1)
	if len(args) > 0 && !args[0].IsUndefined() {
		s, err := realm.ToString(args[0])
		if err != nil {
			return engine.Undefined(), err
		}
		sep = s.GoString()
		sepBytes = stringByteSize(s)
	}
	if length == 0 {
		return engine.StringValue(engine.EmptyString()), nil
	}
	// Each typed array element stringifies to at least 1 byte plus separator.
	minBytes := addInt64(length, mulInt64(length-1, sepBytes))
	if err := r.checkMemoryNeed(minBytes); err != nil {
		return engine.Undefined(), err
	}
	return r.joinElements(o, length, sep, sepBytes, false)
}

func (r *Runtime) typedArrayToLocaleString(realm *engine.Realm, this engine.Value, args []engine.Value) (engine.Value, error) {
	mb := &r.memBuiltins
	if realm.MemoryLimit() <= 0 || !this.IsObject() {
		return realm.CallObject(mb.origTypedArrayToLoc, this, args)
	}
	o := this.AsObject()
	if _, ok := o.TypedArrayElements(); !ok {
		return realm.CallObject(mb.origTypedArrayToLoc, this, args)
	}
	length, err := r.typedArrayTrueLen(o)
	if err != nil {
		return engine.Undefined(), err
	}
	if length == 0 {
		return engine.StringValue(engine.EmptyString()), nil
	}
	minBytes := addInt64(length, length-1)
	if err := r.checkMemoryNeed(minBytes); err != nil {
		return engine.Undefined(), err
	}
	return r.joinElements(o, length, ",", 1, true)
}

// --- Array ------------------------------------------------------------------

func (r *Runtime) installArrayGuards() {
	mb := &r.memBuiltins
	orig, wrapped, proto := r.wrapConstructor("Array", 1, r.arrayCall, r.arrayCtor)
	if orig == nil {
		return
	}
	mb.origArrayCtor = orig
	mb.wrappedArrayCtor = wrapped

	mb.origArrayFrom = r.wrapMethod(wrapped, "from", 1, r.arrayFrom)
	if proto != nil {
		mb.origArrayFlat = r.wrapMethod(proto, "flat", 0, r.arrayFlat)
		mb.origArrayFlatMap = r.wrapMethod(proto, "flatMap", 1, r.arrayFlatMap)
		mb.origArrayConcat = r.wrapMethod(proto, "concat", 1, r.arrayConcat)
		mb.origArrayJoin = r.wrapMethod(proto, "join", 1, r.arrayJoin)
		mb.origArrayToLocale = r.wrapMethod(proto, "toLocaleString", 0, r.arrayToLocaleString)
		mb.origArraySlice = r.wrapMethod(proto, "slice", 2, r.arraySlice)
		mb.origArraySplice = r.wrapMethod(proto, "splice", 2, r.arraySplice)
		mb.origArrayToSpliced = r.wrapMethod(proto, "toSpliced", 2, r.arrayToSpliced)
		mb.origArrayToRev = r.wrapMethod(proto, "toReversed", 0, r.arrayToReversed)
		mb.origArrayToSort = r.wrapMethod(proto, "toSorted", 1, r.arrayToSorted)
		mb.origArrayWith = r.wrapMethod(proto, "with", 2, r.arrayWith)
		mb.origArrayFill = r.wrapMethod(proto, "fill", 1, r.arrayFill)
	}
}

func (r *Runtime) arrayCheckLenArg(args []engine.Value) error {
	if len(args) != 1 || !args[0].IsNumber() {
		return nil
	}
	f := args[0].AsNumber()
	if f >= 0 && f < 4294967296 && math.Trunc(f) == f {
		return r.checkMemoryNeed(mulInt64(int64(f), jsValueSize))
	}
	return nil
}

func (r *Runtime) arrayCall(realm *engine.Realm, _ engine.Value, args []engine.Value) (engine.Value, error) {
	if realm.MemoryLimit() > 0 {
		if err := r.arrayCheckLenArg(args); err != nil {
			return engine.Undefined(), err
		}
	}
	return realm.Construct(engine.ObjectValue(r.memBuiltins.origArrayCtor), args, r.memBuiltins.origArrayCtor)
}

func (r *Runtime) arrayCtor(realm *engine.Realm, args []engine.Value, newTarget *engine.Object) (engine.Value, error) {
	if realm.MemoryLimit() > 0 {
		if err := r.arrayCheckLenArg(args); err != nil {
			return engine.Undefined(), err
		}
	}
	mb := &r.memBuiltins
	target := delegateNewTarget(newTarget, mb.wrappedArrayCtor, mb.origArrayCtor)
	return realm.Construct(engine.ObjectValue(mb.origArrayCtor), args, target)
}

func (r *Runtime) arraySpeciesCreate(o *engine.Object, length int64) (*engine.Object, bool, error) {
	realm := r.realm
	isArr, err := realm.IsArray(engine.ObjectValue(o))
	if err != nil {
		return nil, false, err
	}
	if !isArr {
		return nil, false, nil
	}
	ctorVal, err := o.GetProp(realm, r.ctorKey)
	if err != nil {
		return nil, false, err
	}
	if ctorVal.IsObject() {
		co := ctorVal.AsObject()
		if co == r.memBuiltins.wrappedArrayCtor || co == r.memBuiltins.origArrayCtor {
			return nil, false, nil
		}
		specVal, err := co.GetProp(realm, r.speciesKey)
		if err != nil {
			return nil, false, err
		}
		if specVal.IsNull() || specVal.IsUndefined() {
			return nil, false, nil
		}
		if !engine.IsConstructor(specVal) {
			return nil, false, realm.TypeError("Array species is not a constructor")
		}
		if specVal.AsObject() == r.memBuiltins.wrappedArrayCtor || specVal.AsObject() == r.memBuiltins.origArrayCtor {
			return nil, false, nil
		}
		res, err := realm.Construct(specVal, []engine.Value{engine.NumberValue(float64(length))}, nil)
		if err != nil {
			return nil, false, err
		}
		return res.AsObject(), true, nil
	}
	if !ctorVal.IsUndefined() {
		return nil, false, realm.TypeError("Array constructor is not an object")
	}
	return nil, false, nil
}

func (r *Runtime) arrayFlat(realm *engine.Realm, this engine.Value, args []engine.Value) (engine.Value, error) {
	mb := &r.memBuiltins
	if realm.MemoryLimit() <= 0 {
		return realm.CallObject(mb.origArrayFlat, this, args)
	}
	o, err := realm.ToObject(this)
	if err != nil {
		return engine.Undefined(), err
	}
	sourceLen, err := realm.LengthOfArrayLike(o)
	if err != nil {
		return engine.Undefined(), err
	}
	depth := 1.0
	if len(args) > 0 && !args[0].IsUndefined() {
		depth, err = realm.ToIntegerOrInfinity(args[0])
		if err != nil {
			return engine.Undefined(), err
		}
		depth = max(depth, 0)
	}
	return r.flatten(o, sourceLen, depth, nil, engine.Undefined())
}

func (r *Runtime) arrayFlatMap(realm *engine.Realm, this engine.Value, args []engine.Value) (engine.Value, error) {
	mb := &r.memBuiltins
	if realm.MemoryLimit() <= 0 {
		return realm.CallObject(mb.origArrayFlatMap, this, args)
	}
	o, err := realm.ToObject(this)
	if err != nil {
		return engine.Undefined(), err
	}
	sourceLen, err := realm.LengthOfArrayLike(o)
	if err != nil {
		return engine.Undefined(), err
	}
	mapper := engine.Undefined()
	if len(args) > 0 {
		mapper = args[0]
	}
	if !engine.IsCallable(mapper) {
		return engine.Undefined(), realm.TypeError("flatMap mapper function is not callable")
	}
	thisArg := engine.Undefined()
	if len(args) > 1 {
		thisArg = args[1]
	}
	return r.flatten(o, sourceLen, 1, mapper.AsObject(), thisArg)
}

type guardedFlatTarget struct {
	r     *Runtime
	obj   *engine.Object
	items []engine.Value
	n     int64
}

func (t *guardedFlatTarget) add(v engine.Value) error {
	if t.n >= maxSafeInt64 {
		return t.r.realm.TypeError("Array length would surpass 2**53-1")
	}
	next := t.n + 1
	if next%memCheckStride == 0 || next == 1 {
		if err := t.r.checkMemoryNeed(mulInt64(next, jsValueSize)); err != nil {
			return err
		}
	}
	if t.obj != nil {
		if err := t.obj.CreateDataPropertyOrThrow(t.r.realm, indexPropertyKey(t.r.realm, t.n), v); err != nil {
			return err
		}
	} else {
		t.items = append(t.items, v)
	}
	t.n = next
	return nil
}

func (r *Runtime) flatten(o *engine.Object, sourceLen int64, depth float64, mapper *engine.Object, thisArg engine.Value) (engine.Value, error) {
	speciesObj, hasSpecies, err := r.arraySpeciesCreate(o, 0)
	if err != nil {
		return engine.Undefined(), err
	}
	t := &guardedFlatTarget{r: r}
	if hasSpecies {
		t.obj = speciesObj
	}
	if err := r.flattenInto(t, o, sourceLen, depth, mapper, thisArg); err != nil {
		return engine.Undefined(), err
	}
	if t.obj != nil {
		return engine.ObjectValue(t.obj), nil
	}
	if err := r.checkMemoryNeed(mulInt64(int64(len(t.items)), jsValueSize)); err != nil {
		return engine.Undefined(), err
	}
	return engine.ObjectValue(r.realm.NewArrayFromSlice(t.items)), nil
}

func (r *Runtime) flattenInto(target *guardedFlatTarget, source *engine.Object, sourceLen int64, depth float64, mapper *engine.Object, thisArg engine.Value) error {
	realm := r.realm
	if err := realm.EnterCall(); err != nil {
		return err
	}
	defer realm.ExitCall()

	// Fast path for plain dense arrays when depth == 0 and no mapper.
	if mapper == nil && depth == 0 && source.IsDenseArray() {
		elems := source.Elements()
		limit := min(int64(len(elems)), sourceLen)
		// Count present elements and pre-check memory before copying.
		if target.obj == nil {
			present := int64(0)
			for i := int64(0); i < limit; i++ {
				if !elems[i].IsHole() {
					present++
				}
			}
			if err := r.checkMemoryNeed(mulInt64(addInt64(target.n, present), jsValueSize)); err != nil {
				return err
			}
			for i := int64(0); i < limit; i++ {
				if !elems[i].IsHole() {
					if target.n >= maxSafeInt64 {
						return realm.TypeError("Array length would surpass 2**53-1")
					}
					target.items = append(target.items, elems[i])
					target.n++
				}
			}
			return nil
		}
	}

	for k := int64(0); k < sourceLen; k++ {
		if k%memCheckStride == 0 {
			if err := realm.CheckInterrupt(); err != nil {
				return err
			}
		}
		key := indexPropertyKey(realm, k)
		v, found, err := source.Lookup(realm, key)
		if err != nil {
			return err
		}
		if !found {
			continue
		}
		if mapper != nil {
			v, err = realm.CallObject(mapper, thisArg, []engine.Value{v, engine.NumberValue(float64(k)), engine.ObjectValue(source)})
			if err != nil {
				return err
			}
		}
		if depth > 0 {
			isArr, err := realm.IsArray(v)
			if err != nil {
				return err
			}
			if isArr {
				inner := v.AsObject()
				innerLen, err := realm.LengthOfArrayLike(inner)
				if err != nil {
					return err
				}
				if err := r.flattenInto(target, inner, innerLen, depth-1, nil, engine.Undefined()); err != nil {
					return err
				}
				continue
			}
		}
		if err := target.add(v); err != nil {
			return err
		}
	}
	return nil
}

func (r *Runtime) isConcatSpreadable(v engine.Value) (bool, error) {
	if !v.IsObject() {
		return false, nil
	}
	o := v.AsObject()
	spreadable, err := o.GetProp(r.realm, r.memBuiltins.spreadableKey)
	if err != nil {
		return false, err
	}
	if !spreadable.IsUndefined() {
		return engine.ToBoolean(spreadable), nil
	}
	return r.realm.IsArray(v)
}

func (r *Runtime) arrayConcat(realm *engine.Realm, this engine.Value, args []engine.Value) (engine.Value, error) {
	mb := &r.memBuiltins
	if realm.MemoryLimit() <= 0 {
		return realm.CallObject(mb.origArrayConcat, this, args)
	}
	o, err := realm.ToObject(this)
	if err != nil {
		return engine.Undefined(), err
	}
	speciesObj, hasSpecies, err := r.arraySpeciesCreate(o, 0)
	if err != nil {
		return engine.Undefined(), err
	}
	var items []engine.Value
	n := int64(0)
	for i := -1; i < len(args); i++ {
		var e engine.Value
		if i < 0 {
			e = engine.ObjectValue(o)
		} else {
			e = args[i]
		}
		spreadable, err := r.isConcatSpreadable(e)
		if err != nil {
			return engine.Undefined(), err
		}
		if spreadable {
			eo := e.AsObject()
			elLen, err := realm.LengthOfArrayLike(eo)
			if err != nil {
				return engine.Undefined(), err
			}
			if n+elLen > maxSafeInt64 {
				return engine.Undefined(), realm.TypeError("Array length would surpass 2**53-1")
			}
			if err := r.checkMemoryNeed(mulInt64(n+elLen, jsValueSize)); err != nil {
				return engine.Undefined(), err
			}
			if !hasSpecies && eo.IsDenseArray() && int64(len(eo.Elements())) == elLen {
				for _, v := range eo.Elements() {
					if v.IsHole() {
						items = append(items, engine.Hole())
					} else {
						items = append(items, v)
					}
					n++
				}
				continue
			}
			for k := int64(0); k < elLen; k++ {
				if k%memCheckStride == 0 {
					if err := realm.CheckInterrupt(); err != nil {
						return engine.Undefined(), err
					}
				}
				v, found, err := eo.Lookup(realm, indexPropertyKey(realm, k))
				if err != nil {
					return engine.Undefined(), err
				}
				if hasSpecies {
					if found {
						if err := speciesObj.CreateDataPropertyOrThrow(realm, indexPropertyKey(realm, n), v); err != nil {
							return engine.Undefined(), err
						}
					}
				} else {
					if found {
						items = append(items, v)
					} else {
						items = append(items, engine.Hole())
					}
				}
				n++
			}
		} else {
			if n >= maxSafeInt64 {
				return engine.Undefined(), realm.TypeError("Array length would surpass 2**53-1")
			}
			if err := r.checkMemoryNeed(mulInt64(n+1, jsValueSize)); err != nil {
				return engine.Undefined(), err
			}
			if hasSpecies {
				if err := speciesObj.CreateDataPropertyOrThrow(realm, indexPropertyKey(realm, n), e); err != nil {
					return engine.Undefined(), err
				}
			} else {
				items = append(items, e)
			}
			n++
		}
	}
	if hasSpecies {
		if err := speciesObj.SetProp(realm, r.lengthKey, engine.NumberValue(float64(n))); err != nil {
			return engine.Undefined(), err
		}
		return engine.ObjectValue(speciesObj), nil
	}
	return engine.ObjectValue(realm.NewArrayFromSlice(items)), nil
}

func (r *Runtime) arrayJoin(realm *engine.Realm, this engine.Value, args []engine.Value) (engine.Value, error) {
	mb := &r.memBuiltins
	if realm.MemoryLimit() <= 0 {
		return realm.CallObject(mb.origArrayJoin, this, args)
	}
	o, err := realm.ToObject(this)
	if err != nil {
		return engine.Undefined(), err
	}
	length, err := realm.LengthOfArrayLike(o)
	if err != nil {
		return engine.Undefined(), err
	}
	sep := ","
	sepBytes := int64(1)
	if len(args) > 0 && !args[0].IsUndefined() {
		s, err := realm.ToString(args[0])
		if err != nil {
			return engine.Undefined(), err
		}
		sep = s.GoString()
		sepBytes = stringByteSize(s)
	}
	if length == 0 {
		return engine.StringValue(engine.EmptyString()), nil
	}
	if sepBytes > 0 && length > 1 {
		if err := r.checkMemoryNeed(mulInt64(length-1, sepBytes)); err != nil {
			return engine.Undefined(), err
		}
	}
	return r.joinElements(o, length, sep, sepBytes, false)
}

func (r *Runtime) arrayToLocaleString(realm *engine.Realm, this engine.Value, args []engine.Value) (engine.Value, error) {
	mb := &r.memBuiltins
	if realm.MemoryLimit() <= 0 {
		return realm.CallObject(mb.origArrayToLocale, this, args)
	}
	o, err := realm.ToObject(this)
	if err != nil {
		return engine.Undefined(), err
	}
	length, err := realm.LengthOfArrayLike(o)
	if err != nil {
		return engine.Undefined(), err
	}
	if length == 0 {
		return engine.StringValue(engine.EmptyString()), nil
	}
	if length > 1 {
		if err := r.checkMemoryNeed(length - 1); err != nil {
			return engine.Undefined(), err
		}
	}
	return r.joinElements(o, length, ",", 1, true)
}

func (r *Runtime) joinElements(o *engine.Object, length int64, sep string, sepBytes int64, locale bool) (engine.Value, error) {
	realm := r.realm
	mb := &r.memBuiltins
	for _, active := range mb.joinStack {
		if active == o {
			return engine.StringValue(engine.EmptyString()), nil
		}
	}
	mb.joinStack = append(mb.joinStack, o)
	defer func() { mb.joinStack = mb.joinStack[:len(mb.joinStack)-1] }()

	var sb strings.Builder
	totalBytes := int64(0)
	for k := int64(0); k < length; k++ {
		if k%memCheckStride == 0 {
			if err := realm.CheckInterrupt(); err != nil {
				return engine.Undefined(), err
			}
		}
		if k > 0 && len(sep) > 0 {
			totalBytes = addInt64(totalBytes, sepBytes)
			if err := r.checkMemoryNeed(totalBytes); err != nil {
				return engine.Undefined(), err
			}
			sb.WriteString(sep)
		}
		v, err := o.GetProp(realm, indexPropertyKey(realm, k))
		if err != nil {
			return engine.Undefined(), err
		}
		if v.IsUndefined() || v.IsNull() {
			continue
		}
		var s *engine.String
		if locale {
			toLoc, err := realm.GetV(v, mb.toLocaleKey)
			if err != nil {
				return engine.Undefined(), err
			}
			if !engine.IsCallable(toLoc) {
				return engine.Undefined(), realm.TypeError("toLocaleString is not a function")
			}
			lv, err := realm.Call(toLoc, v, nil)
			if err != nil {
				return engine.Undefined(), err
			}
			s, err = realm.ToString(lv)
			if err != nil {
				return engine.Undefined(), err
			}
		} else {
			s, err = realm.ToString(v)
			if err != nil {
				return engine.Undefined(), err
			}
		}
		totalBytes = addInt64(totalBytes, stringByteSize(s))
		if err := r.checkMemoryNeed(totalBytes); err != nil {
			return engine.Undefined(), err
		}
		sb.WriteString(s.GoString())
	}
	if err := r.checkMemoryNeed(totalBytes); err != nil {
		return engine.Undefined(), err
	}
	return engine.StringValue(engine.FromGoString(sb.String())), nil
}

func (r *Runtime) arraySlice(realm *engine.Realm, this engine.Value, args []engine.Value) (engine.Value, error) {
	mb := &r.memBuiltins
	if realm.MemoryLimit() <= 0 {
		return realm.CallObject(mb.origArraySlice, this, args)
	}
	o, err := realm.ToObject(this)
	if err != nil {
		return engine.Undefined(), err
	}
	length, err := realm.LengthOfArrayLike(o)
	if err != nil {
		return engine.Undefined(), err
	}
	k := int64(0)
	if len(args) > 0 && !args[0].IsUndefined() {
		rel, err := realm.ToIntegerOrInfinity(args[0])
		if err != nil {
			return engine.Undefined(), err
		}
		k = clampRelativeIndex(rel, length)
	}
	final := length
	if len(args) > 1 && !args[1].IsUndefined() {
		rel, err := realm.ToIntegerOrInfinity(args[1])
		if err != nil {
			return engine.Undefined(), err
		}
		final = clampRelativeIndex(rel, length)
	}
	count := max(final-k, 0)
	if err := r.checkMemoryNeed(mulInt64(count, jsValueSize)); err != nil {
		return engine.Undefined(), err
	}
	if o.IsDenseArray() {
		return realm.CallObject(mb.origArraySlice, this, []engine.Value{
			engine.NumberValue(float64(k)),
			engine.NumberValue(float64(final)),
		})
	}
	// Generic array-like: copy using the length already read so getters are not invoked twice.
	speciesObj, hasSpecies, err := r.arraySpeciesCreate(o, count)
	if err != nil {
		return engine.Undefined(), err
	}
	var items []engine.Value
	if !hasSpecies {
		items = make([]engine.Value, 0, count)
	}
	for n := int64(0); k < final; k, n = k+1, n+1 {
		if n%memCheckStride == 0 {
			if err := realm.CheckInterrupt(); err != nil {
				return engine.Undefined(), err
			}
		}
		v, found, err := o.Lookup(realm, indexPropertyKey(realm, k))
		if err != nil {
			return engine.Undefined(), err
		}
		if hasSpecies {
			if found {
				if err := speciesObj.CreateDataPropertyOrThrow(realm, indexPropertyKey(realm, n), v); err != nil {
					return engine.Undefined(), err
				}
			}
		} else {
			if found {
				items = append(items, v)
			} else {
				items = append(items, engine.Hole())
			}
		}
	}
	if hasSpecies {
		if err := speciesObj.SetProp(realm, r.lengthKey, engine.NumberValue(float64(count))); err != nil {
			return engine.Undefined(), err
		}
		return engine.ObjectValue(speciesObj), nil
	}
	return engine.ObjectValue(realm.NewArrayFromSlice(items)), nil
}

func (r *Runtime) arraySplice(realm *engine.Realm, this engine.Value, args []engine.Value) (engine.Value, error) {
	mb := &r.memBuiltins
	if realm.MemoryLimit() <= 0 {
		return realm.CallObject(mb.origArraySplice, this, args)
	}
	o, err := realm.ToObject(this)
	if err != nil {
		return engine.Undefined(), err
	}
	length, err := realm.LengthOfArrayLike(o)
	if err != nil {
		return engine.Undefined(), err
	}
	actualStart := int64(0)
	if len(args) > 0 && !args[0].IsUndefined() {
		rel, err := realm.ToIntegerOrInfinity(args[0])
		if err != nil {
			return engine.Undefined(), err
		}
		actualStart = clampRelativeIndex(rel, length)
	}
	var actualDeleteCount int64
	var insertCount int64
	switch len(args) {
	case 0:
		actualDeleteCount = 0
	case 1:
		actualDeleteCount = length - actualStart
	default:
		insertCount = int64(len(args) - 2)
		dc, err := realm.ToIntegerOrInfinity(args[1])
		if err != nil {
			return engine.Undefined(), err
		}
		if math.IsInf(dc, 1) {
			actualDeleteCount = length - actualStart
		} else {
			actualDeleteCount = min(max(int64(dc), 0), length-actualStart)
		}
	}
	if err := r.checkMemoryNeed(mulInt64(addInt64(actualDeleteCount, insertCount), jsValueSize)); err != nil {
		return engine.Undefined(), err
	}
	callArgs := make([]engine.Value, 0, len(args))
	if len(args) >= 1 {
		callArgs = append(callArgs, engine.NumberValue(float64(actualStart)))
	}
	if len(args) >= 2 {
		callArgs = append(callArgs, engine.NumberValue(float64(actualDeleteCount)))
		callArgs = append(callArgs, args[2:]...)
	}
	return realm.CallObject(mb.origArraySplice, this, callArgs)
}

func (r *Runtime) arrayToSpliced(realm *engine.Realm, this engine.Value, args []engine.Value) (engine.Value, error) {
	mb := &r.memBuiltins
	if realm.MemoryLimit() <= 0 {
		return realm.CallObject(mb.origArrayToSpliced, this, args)
	}
	o, err := realm.ToObject(this)
	if err != nil {
		return engine.Undefined(), err
	}
	length, err := realm.LengthOfArrayLike(o)
	if err != nil {
		return engine.Undefined(), err
	}
	actualStart := int64(0)
	if len(args) > 0 && !args[0].IsUndefined() {
		rel, err := realm.ToIntegerOrInfinity(args[0])
		if err != nil {
			return engine.Undefined(), err
		}
		actualStart = clampRelativeIndex(rel, length)
	}
	var skipCount int64
	var insertCount int64
	switch len(args) {
	case 0:
		skipCount = 0
	case 1:
		skipCount = length - actualStart
	default:
		insertCount = int64(len(args) - 2)
		dc, err := realm.ToIntegerOrInfinity(args[1])
		if err != nil {
			return engine.Undefined(), err
		}
		if math.IsInf(dc, 1) {
			skipCount = length - actualStart
		} else {
			skipCount = min(max(int64(dc), 0), length-actualStart)
		}
	}
	newLen := length + insertCount - skipCount
	if newLen > maxSafeInt64 {
		return engine.Undefined(), realm.TypeError("Array length would surpass 2**53-1")
	}
	if err := r.checkMemoryNeed(mulInt64(newLen, jsValueSize)); err != nil {
		return engine.Undefined(), err
	}
	if o.IsDenseArray() {
		callArgs := make([]engine.Value, 0, len(args))
		if len(args) >= 1 {
			callArgs = append(callArgs, engine.NumberValue(float64(actualStart)))
		}
		if len(args) >= 2 {
			callArgs = append(callArgs, engine.NumberValue(float64(skipCount)))
			callArgs = append(callArgs, args[2:]...)
		}
		return realm.CallObject(mb.origArrayToSpliced, this, callArgs)
	}
	// Generic array-like: build directly using length read once.
	items := make([]engine.Value, 0, newLen)
	for i := int64(0); i < actualStart; i++ {
		v, err := o.GetProp(realm, indexPropertyKey(realm, i))
		if err != nil {
			return engine.Undefined(), err
		}
		items = append(items, v)
	}
	if len(args) > 2 {
		items = append(items, args[2:]...)
	}
	for i := actualStart + skipCount; i < length; i++ {
		v, err := o.GetProp(realm, indexPropertyKey(realm, i))
		if err != nil {
			return engine.Undefined(), err
		}
		items = append(items, v)
	}
	return engine.ObjectValue(realm.NewArrayFromSlice(items)), nil
}

func (r *Runtime) arrayToReversed(realm *engine.Realm, this engine.Value, args []engine.Value) (engine.Value, error) {
	mb := &r.memBuiltins
	if realm.MemoryLimit() <= 0 {
		return realm.CallObject(mb.origArrayToRev, this, args)
	}
	o, err := realm.ToObject(this)
	if err != nil {
		return engine.Undefined(), err
	}
	length, err := realm.LengthOfArrayLike(o)
	if err != nil {
		return engine.Undefined(), err
	}
	if err := r.checkMemoryNeed(mulInt64(length, jsValueSize)); err != nil {
		return engine.Undefined(), err
	}
	if o.IsDenseArray() {
		return realm.CallObject(mb.origArrayToRev, this, args)
	}
	items := make([]engine.Value, length)
	for k := int64(0); k < length; k++ {
		if k%memCheckStride == 0 {
			if err := realm.CheckInterrupt(); err != nil {
				return engine.Undefined(), err
			}
		}
		v, err := o.GetProp(realm, indexPropertyKey(realm, length-1-k))
		if err != nil {
			return engine.Undefined(), err
		}
		items[k] = v
	}
	return engine.ObjectValue(realm.NewArrayFromSlice(items)), nil
}

func (r *Runtime) arrayToSorted(realm *engine.Realm, this engine.Value, args []engine.Value) (engine.Value, error) {
	mb := &r.memBuiltins
	if realm.MemoryLimit() <= 0 {
		return realm.CallObject(mb.origArrayToSort, this, args)
	}
	if len(args) > 0 && !args[0].IsUndefined() && !engine.IsCallable(args[0]) {
		return engine.Undefined(), realm.TypeError("The comparison function must be either a function or undefined")
	}
	o, err := realm.ToObject(this)
	if err != nil {
		return engine.Undefined(), err
	}
	length, err := realm.LengthOfArrayLike(o)
	if err != nil {
		return engine.Undefined(), err
	}
	if err := r.checkMemoryNeed(mulInt64(length, jsValueSize)); err != nil {
		return engine.Undefined(), err
	}
	if o.IsDenseArray() {
		return realm.CallObject(mb.origArrayToSort, this, args)
	}
	items := make([]engine.Value, length)
	for k := int64(0); k < length; k++ {
		if k%memCheckStride == 0 {
			if err := realm.CheckInterrupt(); err != nil {
				return engine.Undefined(), err
			}
		}
		v, err := o.GetProp(realm, indexPropertyKey(realm, k))
		if err != nil {
			return engine.Undefined(), err
		}
		items[k] = v
	}
	arr := realm.NewArrayFromSlice(items)
	return realm.CallObject(mb.origArrayToSort, engine.ObjectValue(arr), args)
}

func (r *Runtime) arrayWith(realm *engine.Realm, this engine.Value, args []engine.Value) (engine.Value, error) {
	mb := &r.memBuiltins
	if realm.MemoryLimit() <= 0 {
		return realm.CallObject(mb.origArrayWith, this, args)
	}
	o, err := realm.ToObject(this)
	if err != nil {
		return engine.Undefined(), err
	}
	length, err := realm.LengthOfArrayLike(o)
	if err != nil {
		return engine.Undefined(), err
	}
	idxArg := engine.Undefined()
	valArg := engine.Undefined()
	if len(args) > 0 {
		idxArg = args[0]
	}
	if len(args) > 1 {
		valArg = args[1]
	}
	rel, err := realm.ToIntegerOrInfinity(idxArg)
	if err != nil {
		return engine.Undefined(), err
	}
	var actual int64
	if math.IsInf(rel, 1) {
		actual = length
	} else if math.IsInf(rel, -1) {
		actual = -1
	} else if rel >= 0 {
		actual = int64(rel)
	} else {
		actual = length + int64(rel)
	}
	if actual < 0 || actual >= length {
		return engine.Undefined(), realm.RangeError("Invalid index")
	}
	if err := r.checkMemoryNeed(mulInt64(length, jsValueSize)); err != nil {
		return engine.Undefined(), err
	}
	if o.IsDenseArray() {
		return realm.CallObject(mb.origArrayWith, this, []engine.Value{engine.NumberValue(float64(actual)), valArg})
	}
	items := make([]engine.Value, length)
	for k := int64(0); k < length; k++ {
		if k == actual {
			items[k] = valArg
			continue
		}
		v, err := o.GetProp(realm, indexPropertyKey(realm, k))
		if err != nil {
			return engine.Undefined(), err
		}
		items[k] = v
	}
	return engine.ObjectValue(realm.NewArrayFromSlice(items)), nil
}

func (r *Runtime) arrayFill(realm *engine.Realm, this engine.Value, args []engine.Value) (engine.Value, error) {
	mb := &r.memBuiltins
	if realm.MemoryLimit() <= 0 {
		return realm.CallObject(mb.origArrayFill, this, args)
	}
	o, err := realm.ToObject(this)
	if err != nil {
		return engine.Undefined(), err
	}
	length, err := realm.LengthOfArrayLike(o)
	if err != nil {
		return engine.Undefined(), err
	}
	val := engine.Undefined()
	if len(args) > 0 {
		val = args[0]
	}
	k := int64(0)
	if len(args) > 1 && !args[1].IsUndefined() {
		rel, err := realm.ToIntegerOrInfinity(args[1])
		if err != nil {
			return engine.Undefined(), err
		}
		k = clampRelativeIndex(rel, length)
	}
	final := length
	if len(args) > 2 && !args[2].IsUndefined() {
		rel, err := realm.ToIntegerOrInfinity(args[2])
		if err != nil {
			return engine.Undefined(), err
		}
		final = clampRelativeIndex(rel, length)
	}
	count := max(final-k, 0)
	if err := r.checkMemoryNeed(mulInt64(count, jsValueSize)); err != nil {
		return engine.Undefined(), err
	}
	if o.IsDenseArray() {
		return realm.CallObject(mb.origArrayFill, this, []engine.Value{
			val,
			engine.NumberValue(float64(k)),
			engine.NumberValue(float64(final)),
		})
	}
	for ; k < final; k++ {
		if k%memCheckStride == 0 {
			if err := realm.CheckInterrupt(); err != nil {
				return engine.Undefined(), err
			}
		}
		if err := o.SetProp(realm, indexPropertyKey(realm, k), val); err != nil {
			return engine.Undefined(), err
		}
	}
	return engine.ObjectValue(o), nil
}

func (r *Runtime) arrayFrom(realm *engine.Realm, this engine.Value, args []engine.Value) (engine.Value, error) {
	mb := &r.memBuiltins
	if realm.MemoryLimit() <= 0 || len(args) == 0 {
		return realm.CallObject(mb.origArrayFrom, this, args)
	}
	itemsArg := args[0]
	mapfn := engine.Undefined()
	thisArg := engine.Undefined()
	if len(args) > 1 && !args[1].IsUndefined() {
		if !engine.IsCallable(args[1]) {
			return engine.Undefined(), realm.TypeError("Array.from mapfn is not callable")
		}
		mapfn = args[1]
		if len(args) > 2 {
			thisArg = args[2]
		}
	}
	if itemsArg.IsString() {
		n := int64(itemsArg.AsString().Len())
		if err := r.checkMemoryNeed(mulInt64(n, jsValueSize+jsStringHeaderSize)); err != nil {
			return engine.Undefined(), err
		}
	}
	usingIter, err := realm.GetMethod(itemsArg, mb.iteratorKey)
	if err != nil {
		return engine.Undefined(), err
	}
	if !usingIter.IsUndefined() {
		return r.arrayFromIterable(this, itemsArg, usingIter, mapfn, thisArg)
	}
	o, err := realm.ToObject(itemsArg)
	if err != nil {
		return engine.Undefined(), err
	}
	length, err := realm.LengthOfArrayLike(o)
	if err != nil {
		return engine.Undefined(), err
	}
	if err := r.checkMemoryNeed(mulInt64(length, jsValueSize)); err != nil {
		return engine.Undefined(), err
	}
	var target *engine.Object
	custom := engine.IsConstructor(this) && this.AsObject() != mb.wrappedArrayCtor && this.AsObject() != mb.origArrayCtor
	if custom {
		v, err := realm.Construct(this, []engine.Value{engine.NumberValue(float64(length))}, nil)
		if err != nil {
			return engine.Undefined(), err
		}
		target = v.AsObject()
	} else {
		target = realm.NewArrayCap(int(length))
	}
	for k := int64(0); k < length; k++ {
		if k%memCheckStride == 0 {
			if err := realm.CheckInterrupt(); err != nil {
				return engine.Undefined(), err
			}
		}
		v, err := o.GetProp(realm, indexPropertyKey(realm, k))
		if err != nil {
			return engine.Undefined(), err
		}
		if !mapfn.IsUndefined() {
			v, err = realm.Call(mapfn, thisArg, []engine.Value{v, engine.NumberValue(float64(k))})
			if err != nil {
				return engine.Undefined(), err
			}
		}
		if err := target.CreateDataPropertyOrThrow(realm, indexPropertyKey(realm, k), v); err != nil {
			return engine.Undefined(), err
		}
	}
	if err := target.SetProp(realm, r.lengthKey, engine.NumberValue(float64(length))); err != nil {
		return engine.Undefined(), err
	}
	return engine.ObjectValue(target), nil
}

func (r *Runtime) arrayFromIterable(this, itemsArg, usingIter, mapfn, thisArg engine.Value) (engine.Value, error) {
	realm := r.realm
	mb := &r.memBuiltins
	var target *engine.Object
	custom := engine.IsConstructor(this) && this.AsObject() != mb.wrappedArrayCtor && this.AsObject() != mb.origArrayCtor
	if custom {
		v, err := realm.Construct(this, nil, nil)
		if err != nil {
			return engine.Undefined(), err
		}
		target = v.AsObject()
	}
	iterVal, err := realm.Call(usingIter, itemsArg, nil)
	if err != nil {
		return engine.Undefined(), err
	}
	if !iterVal.IsObject() {
		return engine.Undefined(), realm.TypeError("Iterator result is not an object")
	}
	iterObj := iterVal.AsObject()
	nextMethod, err := iterObj.GetProp(realm, mb.nextKey)
	if err != nil {
		return engine.Undefined(), err
	}
	if !engine.IsCallable(nextMethod) {
		return engine.Undefined(), realm.TypeError("Iterator next is not callable")
	}

	var out []engine.Value
	k := int64(0)
	for {
		if k%memCheckStride == 0 {
			if err := realm.CheckInterrupt(); err != nil {
				return engine.Undefined(), err
			}
		}
		stepVal, err := realm.Call(nextMethod, iterVal, nil)
		if err != nil {
			return engine.Undefined(), err
		}
		if !stepVal.IsObject() {
			return engine.Undefined(), realm.TypeError("Iterator result is not an object")
		}
		stepObj := stepVal.AsObject()
		doneVal, err := stepObj.GetProp(realm, mb.doneKey)
		if err != nil {
			return engine.Undefined(), err
		}
		if engine.ToBoolean(doneVal) {
			break
		}
		val, err := stepObj.GetProp(realm, mb.valueKey)
		if err != nil {
			return engine.Undefined(), err
		}
		if !mapfn.IsUndefined() {
			val, err = realm.Call(mapfn, thisArg, []engine.Value{val, engine.NumberValue(float64(k))})
			if err != nil {
				r.closeIterator(iterObj)
				return engine.Undefined(), err
			}
		}
		if !custom && len(out) == cap(out) {
			nextCap := max(int64(cap(out))*2, 16)
			if err := r.checkMemoryNeed(mulInt64(nextCap, jsValueSize)); err != nil {
				return engine.Undefined(), err
			}
		} else if k%memCheckStride == 0 || k == 0 {
			if err := r.checkMemoryNeed(mulInt64(k+1, jsValueSize)); err != nil {
				return engine.Undefined(), err
			}
		}
		if custom {
			if err := target.CreateDataPropertyOrThrow(realm, indexPropertyKey(realm, k), val); err != nil {
				r.closeIterator(iterObj)
				return engine.Undefined(), err
			}
		} else {
			out = append(out, val)
		}
		k++
	}
	if custom {
		if err := target.SetProp(realm, r.lengthKey, engine.NumberValue(float64(k))); err != nil {
			return engine.Undefined(), err
		}
		return engine.ObjectValue(target), nil
	}
	return engine.ObjectValue(realm.NewArrayFromSlice(out)), nil
}

func (r *Runtime) collectIterable(source, usingIter engine.Value, elemBytes int64) ([]engine.Value, error) {
	realm := r.realm
	mb := &r.memBuiltins
	iterVal, err := realm.Call(usingIter, source, nil)
	if err != nil {
		return nil, err
	}
	if !iterVal.IsObject() {
		return nil, realm.TypeError("Iterator result is not an object")
	}
	iterObj := iterVal.AsObject()
	nextMethod, err := iterObj.GetProp(realm, mb.nextKey)
	if err != nil {
		return nil, err
	}
	if !engine.IsCallable(nextMethod) {
		return nil, realm.TypeError("Iterator next is not callable")
	}
	var out []engine.Value
	perItem := addInt64(jsValueSize, elemBytes)
	for {
		if len(out)%memCheckStride == 0 {
			if err := realm.CheckInterrupt(); err != nil {
				return nil, err
			}
		}
		stepVal, err := realm.Call(nextMethod, iterVal, nil)
		if err != nil {
			return nil, err
		}
		if !stepVal.IsObject() {
			return nil, realm.TypeError("Iterator result is not an object")
		}
		stepObj := stepVal.AsObject()
		doneVal, err := stepObj.GetProp(realm, mb.doneKey)
		if err != nil {
			return nil, err
		}
		if engine.ToBoolean(doneVal) {
			break
		}
		val, err := stepObj.GetProp(realm, mb.valueKey)
		if err != nil {
			return nil, err
		}
		out = append(out, val)
		if len(out)%memCheckStride == 0 || len(out) == 1 {
			if err := r.checkMemoryNeed(mulInt64(int64(len(out)), perItem)); err != nil {
				return nil, err
			}
		}
	}
	if err := r.checkMemoryNeed(mulInt64(int64(len(out)), elemBytes)); err != nil {
		return nil, err
	}
	return out, nil
}

func (r *Runtime) closeIterator(iterObj *engine.Object) {
	ret, err := r.realm.GetMethod(engine.ObjectValue(iterObj), r.memBuiltins.returnKey)
	if err != nil || ret.IsUndefined() {
		return
	}
	_, _ = r.realm.Call(ret, engine.ObjectValue(iterObj), nil)
}

// --- String -----------------------------------------------------------------

func (r *Runtime) installStringGuards() {
	realm := r.realm
	mb := &r.memBuiltins

	strVal, err := realm.Global.GetProp(realm, realm.KeyFromGoString("String"))
	if err != nil || !strVal.IsObject() {
		return
	}
	strCtor := strVal.AsObject()
	mb.origStringRaw = r.wrapMethod(strCtor, "raw", 1, r.stringRaw)

	protoVal, err := strCtor.GetProp(realm, realm.KeyFromGoString("prototype"))
	if err != nil || !protoVal.IsObject() {
		return
	}
	proto := protoVal.AsObject()
	mb.origStringRepeat = r.wrapMethod(proto, "repeat", 1, r.stringRepeat)
	mb.origStringPadStart = r.wrapMethod(proto, "padStart", 1, r.stringPadStart)
	mb.origStringPadEnd = r.wrapMethod(proto, "padEnd", 1, r.stringPadEnd)
	mb.origStringSplit = r.wrapMethod(proto, "split", 2, r.stringSplit)
}

func (r *Runtime) stringRepeat(realm *engine.Realm, this engine.Value, args []engine.Value) (engine.Value, error) {
	mb := &r.memBuiltins
	if realm.MemoryLimit() <= 0 {
		return realm.CallObject(mb.origStringRepeat, this, args)
	}
	if this.IsNull() || this.IsUndefined() {
		return engine.Undefined(), realm.TypeError("String.prototype.repeat called on null or undefined")
	}
	s, err := realm.ToString(this)
	if err != nil {
		return engine.Undefined(), err
	}
	n := 0.0
	if len(args) > 0 && !args[0].IsUndefined() {
		n, err = realm.ToIntegerOrInfinity(args[0])
		if err != nil {
			return engine.Undefined(), err
		}
	}
	if n < 0 || math.IsInf(n, 1) {
		return engine.Undefined(), realm.RangeError("Invalid count value")
	}
	if n == 0 || s.Len() == 0 {
		return engine.StringValue(engine.EmptyString()), nil
	}
	var count int64
	if n >= float64(math.MaxInt64) {
		count = math.MaxInt64
	} else {
		count = int64(n)
	}
	if err := r.checkMemoryNeed(mulInt64(count, stringByteSize(s))); err != nil {
		return engine.Undefined(), err
	}
	return realm.CallObject(mb.origStringRepeat, engine.StringValue(s), []engine.Value{engine.NumberValue(n)})
}

func (r *Runtime) stringPadCommon(realm *engine.Realm, orig *engine.Object, this engine.Value, args []engine.Value) (engine.Value, error) {
	if realm.MemoryLimit() <= 0 {
		return realm.CallObject(orig, this, args)
	}
	if this.IsNull() || this.IsUndefined() {
		return engine.Undefined(), realm.TypeError("String.prototype.pad called on null or undefined")
	}
	s, err := realm.ToString(this)
	if err != nil {
		return engine.Undefined(), err
	}
	var intMaxLen int64
	if len(args) > 0 && !args[0].IsUndefined() {
		intMaxLen, err = realm.ToLength(args[0])
		if err != nil {
			return engine.Undefined(), err
		}
	}
	if intMaxLen <= int64(s.Len()) {
		return engine.StringValue(s), nil
	}
	filler := engine.FromGoString(" ")
	if len(args) > 1 && !args[1].IsUndefined() {
		filler, err = realm.ToString(args[1])
		if err != nil {
			return engine.Undefined(), err
		}
		if filler.Len() == 0 {
			return engine.StringValue(s), nil
		}
	}
	charSize := int64(1)
	if !s.IsASCII() || !filler.IsASCII() {
		charSize = 2
	}
	if err := r.checkMemoryNeed(mulInt64(intMaxLen, charSize)); err != nil {
		return engine.Undefined(), err
	}
	return realm.CallObject(orig, engine.StringValue(s), []engine.Value{
		engine.NumberValue(float64(intMaxLen)),
		engine.StringValue(filler),
	})
}

func (r *Runtime) stringPadStart(realm *engine.Realm, this engine.Value, args []engine.Value) (engine.Value, error) {
	return r.stringPadCommon(realm, r.memBuiltins.origStringPadStart, this, args)
}

func (r *Runtime) stringPadEnd(realm *engine.Realm, this engine.Value, args []engine.Value) (engine.Value, error) {
	return r.stringPadCommon(realm, r.memBuiltins.origStringPadEnd, this, args)
}

func (r *Runtime) stringSplit(realm *engine.Realm, this engine.Value, args []engine.Value) (engine.Value, error) {
	mb := &r.memBuiltins
	if realm.MemoryLimit() <= 0 || this.IsNull() || this.IsUndefined() {
		return realm.CallObject(mb.origStringSplit, this, args)
	}
	// Only pre-check the plain string separator case (custom Symbol.split delegates directly).
	if len(args) > 0 && args[0].IsObject() {
		return realm.CallObject(mb.origStringSplit, this, args)
	}
	s, err := realm.ToString(this)
	if err != nil {
		return engine.Undefined(), err
	}
	lim := uint32(math.MaxUint32)
	if len(args) > 1 && !args[1].IsUndefined() {
		lim, err = realm.ToUint32(args[1])
		if err != nil {
			return engine.Undefined(), err
		}
		if lim == 0 {
			return engine.ObjectValue(realm.NewArrayLen(0)), nil
		}
	}
	if len(args) == 0 || args[0].IsUndefined() {
		return realm.CallObject(mb.origStringSplit, engine.StringValue(s), []engine.Value{engine.Undefined(), engine.NumberValue(float64(lim))})
	}
	sep, err := realm.ToString(args[0])
	if err != nil {
		return engine.Undefined(), err
	}
	if sep.Len() == 0 {
		count := min(int64(s.Len()), int64(lim))
		if err := r.checkMemoryNeed(mulInt64(count, jsValueSize+jsStringHeaderSize)); err != nil {
			return engine.Undefined(), err
		}
	}
	return realm.CallObject(mb.origStringSplit, engine.StringValue(s), []engine.Value{engine.StringValue(sep), engine.NumberValue(float64(lim))})
}

func (r *Runtime) stringRaw(realm *engine.Realm, this engine.Value, args []engine.Value) (engine.Value, error) {
	mb := &r.memBuiltins
	if realm.MemoryLimit() <= 0 {
		return realm.CallObject(mb.origStringRaw, this, args)
	}
	template := engine.Undefined()
	if len(args) > 0 {
		template = args[0]
	}
	cooked, err := realm.ToObject(template)
	if err != nil {
		return engine.Undefined(), err
	}
	rawVal, err := cooked.GetProp(realm, mb.rawKey)
	if err != nil {
		return engine.Undefined(), err
	}
	rawObj, err := realm.ToObject(rawVal)
	if err != nil {
		return engine.Undefined(), err
	}
	literalSegments, err := realm.LengthOfArrayLike(rawObj)
	if err != nil {
		return engine.Undefined(), err
	}
	if literalSegments <= 0 {
		return engine.StringValue(engine.EmptyString()), nil
	}
	// Each segment can be at least checked against a huge segment count upfront.
	if err := r.checkMemoryNeed(literalSegments); err != nil {
		return engine.Undefined(), err
	}
	var sb strings.Builder
	totalBytes := int64(0)
	numSubs := int64(0)
	if len(args) > 1 {
		numSubs = int64(len(args) - 1)
	}
	for nextIndex := int64(0); nextIndex < literalSegments; nextIndex++ {
		if nextIndex%memCheckStride == 0 {
			if err := realm.CheckInterrupt(); err != nil {
				return engine.Undefined(), err
			}
		}
		segVal, err := rawObj.GetProp(realm, indexPropertyKey(realm, nextIndex))
		if err != nil {
			return engine.Undefined(), err
		}
		segStr, err := realm.ToString(segVal)
		if err != nil {
			return engine.Undefined(), err
		}
		totalBytes = addInt64(totalBytes, stringByteSize(segStr))
		if err := r.checkMemoryNeed(totalBytes); err != nil {
			return engine.Undefined(), err
		}
		sb.WriteString(segStr.GoString())
		if nextIndex+1 == literalSegments {
			break
		}
		if nextIndex < numSubs {
			subStr, err := realm.ToString(args[1+nextIndex])
			if err != nil {
				return engine.Undefined(), err
			}
			totalBytes = addInt64(totalBytes, stringByteSize(subStr))
			if err := r.checkMemoryNeed(totalBytes); err != nil {
				return engine.Undefined(), err
			}
			sb.WriteString(subStr.GoString())
		}
	}
	return engine.StringValue(engine.FromGoString(sb.String())), nil
}

// --- Helpers ----------------------------------------------------------------

func clampRelativeIndex(rel float64, length int64) int64 {
	if math.IsInf(rel, -1) {
		return 0
	}
	if math.IsInf(rel, 1) {
		return length
	}
	if rel < 0 {
		return max(length+int64(rel), 0)
	}
	return min(int64(rel), length)
}

func indexPropertyKey(realm *engine.Realm, idx int64) engine.PropertyKey {
	if idx >= 0 && idx < 4294967295 {
		return engine.IndexKey(uint32(idx))
	}
	return realm.KeyFromString(engine.NumberToString(float64(idx)))
}
