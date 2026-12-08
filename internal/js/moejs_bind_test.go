//go:build !js

package js

import (
	"testing"
	"time"
)

func TestBindDepthGuardDeepChain(t *testing.T) {
	r := newRuntime(t)

	start := time.Now()
	got := run(t, r, `
		let ctor = function Base(a, b) { this.v = [a, b]; };
		for (let i = 0; i < 100000; i++) ctor = ctor.bind(null);

		let arrow = () => 1;
		for (let i = 0; i < 100000; i++) arrow = arrow.bind(null);

		function Other() { this.ok = true; }

		function catchName(fn) {
			try {
				fn();
				return "ok";
			} catch (e) {
				return e.name;
			}
		}

		const asNT = Reflect.construct(Other, [], ctor);
		const results = {
			ctorCall: catchName(() => ctor()),
			ctorNew: catchName(() => new ctor()),
			ctorReflect: catchName(() => Reflect.construct(ctor, [])),
			ctorReflectOtherNT: catchName(() => Reflect.construct(ctor, [], Other)),
			ctorAsNewTarget: asNT.ok === true && Object.getPrototypeOf(asNT) === Object.prototype,
			ctorProxyNew: catchName(() => new (new Proxy(ctor, {}))()),
			ctorHasProto: Object.prototype.hasOwnProperty.call(ctor, "prototype"),
			ctorToString: Function.prototype.toString.call(ctor),
			ctorLength: ctor.length,
			ctorNamePrefix: ctor.name.startsWith("bound bound "),
			arrowCall: catchName(() => arrow()),
			arrowNew: catchName(() => new arrow()),
			arrowReflect: catchName(() => Reflect.construct(arrow, [])),
			arrowAsNewTarget: catchName(() => Reflect.construct(Other, [], arrow)),
		};
		JSON.stringify(results);
	`).String()
	elapsed := time.Since(start)

	want := `{"ctorCall":"RangeError","ctorNew":"RangeError","ctorReflect":"RangeError","ctorReflectOtherNT":"RangeError","ctorAsNewTarget":true,"ctorProxyNew":"RangeError","ctorHasProto":false,"ctorToString":"function () { [native code] }","ctorLength":2,"ctorNamePrefix":true,"arrowCall":"RangeError","arrowNew":"TypeError","arrowReflect":"TypeError","arrowAsNewTarget":"TypeError"}`
	if got != want {
		t.Fatalf("deep bind results:\n got: %s\nwant: %s", got, want)
	}
	if elapsed > 2*time.Second {
		t.Fatalf("deep bind chain took %v, expected well under 2s", elapsed)
	}
}

func TestBindSemanticsPreserved(t *testing.T) {
	r := newRuntime(t)

	got := run(t, r, `
		function Target(a, b, c) {
			if (new.target) {
				this.nt = new.target;
				this.args = [a, b, c];
				return;
			}
			return [this.tag, a, b, c];
		}
		Target.prototype.marker = 42;

		const b1 = Target.bind({ tag: "t1" }, 1);
		const b2 = b1.bind({ tag: "t2" }, 2);

		function Sub() {}
		Sub.prototype = { sub: true };

		const instNew = new b2(3);
		const instReflect = Reflect.construct(b2, [3], Sub);

		// Custom prototype inheritance on bound function.
		const customProto = Object.create(Function.prototype);
		function Custom() {}
		Object.setPrototypeOf(Custom, customProto);
		const customBound = Custom.bind(null);

		// Deep chain length & custom prototype preservation.
		let deep = function Deep(a, b, c, d) {};
		Object.setPrototypeOf(deep, customProto);
		for (let i = 0; i < 4100; i++) deep = deep.bind(null);
		const deepBoundArg = deep.bind(null, 1, 2);

		// Non-callable throws TypeError.
		let nonCallableErr = "";
		try {
			Function.prototype.bind.call({});
		} catch (e) {
			nonCallableErr = e.name;
		}

		// Descriptor checks on Function.prototype.bind.
		const bindDesc = Object.getOwnPropertyDescriptor(Function.prototype, "bind");

		JSON.stringify({
			callRes: b2(3),
			newArgs: instNew.args,
			newNTIsTarget: instNew.nt === Target,
			newInstanceOfTarget: instNew instanceof Target,
			newInstanceOfBound: instNew instanceof b2,
			reflectArgs: instReflect.args,
			reflectNTIsSub: instReflect.nt === Sub,
			reflectProtoIsSub: Object.getPrototypeOf(instReflect) === Sub.prototype,
			b1Name: b1.name,
			b2Name: b2.name,
			b1Length: b1.length,
			b2Length: b2.length,
			customProtoPreserved: Object.getPrototypeOf(customBound) === customProto,
			deepProtoPreserved: Object.getPrototypeOf(deepBoundArg) === customProto,
			deepLength: deep.length,
			deepBoundArgLength: deepBoundArg.length,
			nonCallableErr,
			bindName: Function.prototype.bind.name,
			bindLength: Function.prototype.bind.length,
			bindWritable: bindDesc.writable,
			bindEnumerable: bindDesc.enumerable,
			bindConfigurable: bindDesc.configurable,
		});
	`).String()

	want := `{"callRes":["t1",1,2,3],"newArgs":[1,2,3],"newNTIsTarget":true,"newInstanceOfTarget":true,"newInstanceOfBound":true,"reflectArgs":[1,2,3],"reflectNTIsSub":true,"reflectProtoIsSub":true,"b1Name":"bound Target","b2Name":"bound bound Target","b1Length":2,"b2Length":1,"customProtoPreserved":true,"deepProtoPreserved":true,"deepLength":4,"deepBoundArgLength":2,"nonCallableErr":"TypeError","bindName":"bind","bindLength":1,"bindWritable":true,"bindEnumerable":false,"bindConfigurable":true}`
	if got != want {
		t.Fatalf("bind semantics:\n got: %s\nwant: %s", got, want)
	}
}
