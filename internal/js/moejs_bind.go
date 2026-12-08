//go:build !js

package js

import (
	"math"
	"weak"

	"github.com/MoeForge/moejs/engine"
)

type boundMeta struct {
	depth  int
	isCtor bool
}

// installBindDepthGuard wraps Function.prototype.bind before hardening freezes
// it so bound chains past engine.MaxCallDepth stop growing moejs's linked
// FuncBound list. In moejs, FuncBound.IsConstructor walks the target chain
// recursively on every Construct hop, turning new / Reflect.construct of a
// deep bound chain into O(depth * MaxCallDepth) work that can exceed the call
// budget before hitting MaxCallDepth. Any chain at depth >= MaxCallDepth is
// guaranteed to overflow callDepth on both Call and Construct, so returning a
// guarded native function (constructor iff the underlying target is one)
// preserves ECMA-262 semantics while throwing a catchable RangeError in O(1).
func (r *Runtime) installBindDepthGuard() {
	realm := r.realm
	r.boundMeta = map[weak.Pointer[engine.Object]]boundMeta{}
	r.lengthKey = realm.KeyFromGoString("length")
	r.nameKey = realm.KeyFromGoString("name")
	r.boundSpaceStr = engine.FromGoString("bound ")

	fnCtorVal, err := realm.Global.GetProp(realm, realm.KeyFromGoString("Function"))
	if err != nil || !fnCtorVal.IsObject() {
		return
	}
	protoVal, err := fnCtorVal.AsObject().GetProp(realm, realm.KeyFromGoString("prototype"))
	if err != nil || !protoVal.IsObject() {
		return
	}
	proto := protoVal.AsObject()
	bindKey := realm.KeyFromGoString("bind")
	bindVal, err := proto.GetProp(realm, bindKey)
	if err != nil || !bindVal.IsObject() {
		return
	}

	r.functionProto = proto
	r.origFunctionBind = bindVal.AsObject()

	guardedBind := realm.NewHostFunction(engine.FromGoString("bind"), 1, r.functionBind)
	var bindDesc engine.PropertyDescriptor
	bindDesc.SetValue(engine.ObjectValue(guardedBind))
	bindDesc.SetWritable(true)
	bindDesc.SetEnumerable(false)
	bindDesc.SetConfigurable(true)
	_, _ = proto.DefineOwnProperty(realm, bindKey, bindDesc)
}

func (r *Runtime) functionBind(realm *engine.Realm, this engine.Value, args []engine.Value) (engine.Value, error) {
	if !engine.IsCallable(this) {
		return engine.Undefined(), realm.TypeError("Bind must be called on a function")
	}
	target := this.AsObject()
	meta, ok := r.boundMeta[weak.Make(target)]
	var depth int
	var isCtor bool
	if ok {
		depth = meta.depth
		isCtor = meta.isCtor
	} else {
		isCtor = engine.IsConstructor(this)
	}
	nextDepth := depth + 1

	if nextDepth < engine.MaxCallDepth {
		res, err := realm.CallObject(r.origFunctionBind, this, args)
		if err != nil {
			return engine.Undefined(), err
		}
		if res.IsObject() {
			r.recordBoundMeta(res.AsObject(), boundMeta{depth: nextDepth, isCtor: isCtor})
		}
		return res, nil
	}

	proto, err := realm.PrototypeOf(target)
	if err != nil {
		return engine.Undefined(), err
	}

	length := engine.IntValue(0)
	if target.HasOwnProperty(r.lengthKey) {
		lv, err := target.GetProp(realm, r.lengthKey)
		if err != nil {
			return engine.Undefined(), err
		}
		if lv.IsNumber() {
			f := lv.AsNumber()
			switch {
			case math.IsInf(f, 1):
				length = engine.NumberValue(math.Inf(1))
			case math.IsInf(f, -1) || math.IsNaN(f):
				length = engine.IntValue(0)
			default:
				intVal, err := realm.ToIntegerOrInfinity(lv)
				if err != nil {
					return engine.Undefined(), err
				}
				boundCount := 0
				if len(args) > 1 {
					boundCount = len(args) - 1
				}
				length = engine.NumberValue(max(0.0, intVal-float64(boundCount)))
			}
		}
	}

	nv, err := target.GetProp(realm, r.nameKey)
	if err != nil {
		return engine.Undefined(), err
	}
	targetName := engine.EmptyString()
	if nv.IsString() {
		targetName = nv.AsString()
	}
	name, err := realm.Concat(r.boundSpaceStr, targetName)
	if err != nil {
		return engine.Undefined(), err
	}

	var fn *engine.Object
	if isCtor {
		fn = realm.NewNativeConstructor(engine.EmptyString(), 0, throwBindOverflowCall, throwBindOverflowCtor)
	} else {
		fn = realm.NewHostFunction(engine.EmptyString(), 0, throwBindOverflowCall)
	}
	if proto != r.functionProto {
		fn.SetPrototypeOf(realm, proto)
	}

	var lenDesc engine.PropertyDescriptor
	lenDesc.SetValue(length)
	lenDesc.SetWritable(false)
	lenDesc.SetEnumerable(false)
	lenDesc.SetConfigurable(true)
	if _, err := fn.DefineOwnProperty(realm, r.lengthKey, lenDesc); err != nil {
		return engine.Undefined(), err
	}

	var nameDesc engine.PropertyDescriptor
	nameDesc.SetValue(engine.StringValue(name))
	nameDesc.SetWritable(false)
	nameDesc.SetEnumerable(false)
	nameDesc.SetConfigurable(true)
	if _, err := fn.DefineOwnProperty(realm, r.nameKey, nameDesc); err != nil {
		return engine.Undefined(), err
	}

	r.recordBoundMeta(fn, boundMeta{depth: nextDepth, isCtor: isCtor})
	return engine.ObjectValue(fn), nil
}

func (r *Runtime) recordBoundMeta(o *engine.Object, meta boundMeta) {
	if len(r.boundMeta) >= 2*r.boundCompacted+256 {
		r.compactBoundMeta()
	}
	r.boundMeta[weak.Make(o)] = meta
}

func (r *Runtime) compactBoundMeta() {
	for w := range r.boundMeta {
		if w.Value() == nil {
			delete(r.boundMeta, w)
		}
	}
	r.boundCompacted = len(r.boundMeta)
}

func throwBindOverflowCall(realm *engine.Realm, _ engine.Value, _ []engine.Value) (engine.Value, error) {
	return engine.Undefined(), realm.RangeError("Maximum call stack size exceeded")
}

func throwBindOverflowCtor(realm *engine.Realm, _ []engine.Value, _ *engine.Object) (engine.Value, error) {
	return engine.Undefined(), realm.RangeError("Maximum call stack size exceeded")
}
