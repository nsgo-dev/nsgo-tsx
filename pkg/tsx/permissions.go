package tsx

import (
	"github.com/nsgo-dev/nsgo-tsx/internal/js"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

// permissions is nsgo's Permissions on core's permission API: status(key),
// request(key) and openSettings(key). Core holds them to AccessPermissions (and
// to the sensor or notification capability for sensor/notification status and
// request), answering "unavailable" or false when a key is unknown or refused.
func (r *runtime) permissions() js.Value {
	o := r.vm.NewObject()
	_ = o.Set("status", r.function(func(call js.FunctionCall) js.Value {
		p, done := r.promise()
		r.cx.PermissionStatus(core.Permission(stringOf(arg(call, 0))), func(s core.PermissionStatus) {
			done(func() js.Value { return r.vm.ToValue(s.String()) })
		})
		return r.vm.ToValue(p)
	}))
	_ = o.Set("request", r.function(func(call js.FunctionCall) js.Value {
		p, done := r.promise()
		r.cx.RequestPermission(core.Permission(stringOf(arg(call, 0))), func(s core.PermissionStatus) {
			done(func() js.Value { return r.vm.ToValue(s.String()) })
		})
		return r.vm.ToValue(p)
	}))
	_ = o.Set("openSettings", r.function(func(call js.FunctionCall) js.Value {
		p, done := r.promise()
		r.cx.OpenPermissionSettings(core.Permission(stringOf(arg(call, 0))), func(opened bool) {
			done(func() js.Value { return r.vm.ToValue(opened) })
		})
		return r.vm.ToValue(p)
	}))
	return o
}

// guidePermission is nsgo/desktop's guide(permission, options) on
// desktop.GuidePermission: returns { result, stop() } where result resolves
// with the permission status once the guide ends and stop ends it early.
func (r *runtime) guidePermission(call js.FunctionCall) js.Value {
	op := r.options(arg(call, 1))
	opts := desktop.GuideOptions{
		App:  op.str("app", ""),
		Name: op.str("name", ""),
	}
	p, resolve, _ := r.newPromise()
	stop := desktop.GuidePermission(r.cx, core.Permission(stringOf(arg(call, 0))), opts, func(s core.PermissionStatus) {
		r.inJS(func() { _ = resolve(s.String()) })
	})
	g := r.vm.NewObject()
	_ = g.Set("result", p)
	_ = g.Set("stop", r.function(func(js.FunctionCall) js.Value {
		stop()
		return js.Undefined()
	}))
	return g
}
