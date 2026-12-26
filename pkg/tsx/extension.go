package tsx

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo-tsx/pkg/nsgopkg"

	"github.com/nsgo-dev/nsgo/core"
)

// An extension package gets its host's API as an object, in a runtime of its own as every package has: extension.js, run after its bundle, builds the object from the names and values the host gives, its methods calling the host over the sandbox's host channel, and functions among their arguments staying in the extension under a number the host calls them by. So the object works the same over the web's isolated frame, and holds nothing of the host's realm.

//go:embed extension.js
var extensionScript string

const (
	// activateExport is the export extension.js adds, which calls the entry's default export with the API object.
	activateExport = "__nsgo_activate"
	// extensionPrefix starts the names of the host channel's handlers and events the API runs on.
	extensionPrefix = "nsgo.extension."
	// functionKey marks a function among a method's arguments, by its number.
	functionKey = "$nsgo.function"
)

// ExtensionHost is an app that runs extension packages, and the API object it gives them.
type ExtensionHost struct {
	nsgopkg.ExtensionHost
	// Values are the API object's plain values, by name, copied as JSON. The object's apiVersion is always the API's version.
	Values map[string]any
	// Methods are its methods, by name, a dot making a nested object ("commands.add"). Each returns a promise to the extension, settled as the method answers its call, on the engine goroutine.
	Methods map[string]func(*ExtensionCall)
}

// ExtensionCall is an extension's call of one of its host's Methods.
type ExtensionCall struct {
	// Extension is the extension calling, as its signed package names it.
	Extension nsgopkg.App
	// Args are the arguments, as JSON decodes them; a function is an *ExtensionFunc.
	Args []any
	call *core.HostCall
	cx   *core.Scope
}

// OnUnload runs fn when the runtime that called ends: a method that adds something to the app removes it there, as the extension is unloaded or fails to activate.
func (c *ExtensionCall) OnUnload(fn func()) { c.cx.Run(func() { c.cx.Cleanup(fn) }) }

// Arg returns the argument at i, nil when the extension gave fewer.
func (c *ExtensionCall) Arg(i int) any {
	if i < 0 || i >= len(c.Args) {
		return nil
	}
	return c.Args[i]
}

// Resolve answers the call with result, encoded as JSON. Only the first answer counts.
func (c *ExtensionCall) Resolve(result any) { c.call.Resolve(result) }

// Reject fails the call with err, whose code crosses when it is a *core.Error.
func (c *ExtensionCall) Reject(err error) { c.call.Reject(err) }

// ExtensionFunc is a function an extension gave its host.
type ExtensionFunc struct {
	c  *extensionChannel
	id float64
}

// ErrUnanswered is what ExtensionFunc.Call fails with when the function does not answer in time.
var ErrUnanswered = errors.New("tsx: the extension's function did not answer")

// Call calls the function with JSON arguments and passes its result, awaited when it is a promise, to done on the engine goroutine; done may be nil. It fails with ErrPluginClosed once the extension's runtime is gone, and with ErrUnanswered after core.HostCallTimeout without an answer. Call it on the engine goroutine.
func (f *ExtensionFunc) Call(args []any, done func(result any, err error)) {
	if done == nil {
		done = func(any, error) {}
	}
	c := f.c
	if c.cx.Disposed() {
		done(nil, ErrPluginClosed)
		return
	}
	c.next++
	call := c.next
	stop := func() bool { return false }
	c.pending[call] = func(result any, err error) {
		delete(c.pending, call)
		stop()
		done(result, err)
	}
	if args == nil {
		args = []any{}
	}
	if err := c.host.Send(extensionPrefix+"invoke", map[string]any{"function": f.id, "call": call, "args": args}); err != nil {
		c.pending[call](nil, err)
		return
	}
	c.cx.Run(func() {
		stop = c.cx.AfterFunc(core.HostCallTimeout, func() {
			if finish := c.pending[call]; finish != nil {
				finish(nil, ErrUnanswered)
			}
		})
	})
}

// extensionChannel is the host's end of one extension runtime's API.
type extensionChannel struct {
	host *core.Host
	// cx is the runtime's scope, which Sandbox.attachExtension gives it.
	cx      *core.Scope
	next    int
	pending map[int]func(result any, err error)
}

var methodName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*(\.[A-Za-z_][A-Za-z0-9_]*)*$`)

// ofExtension is script for an extension package.
func (s Sandbox) ofExtension(p *nsgopkg.Package, export string) (Sandbox, string, error) {
	if s.Extension == nil {
		return s, "", fmt.Errorf("%w: %s extends %s; run it with Sandbox.Extension", nsgopkg.ErrIncompatible, p.App.ID, p.Extension.Host)
	}
	h := s.Extension
	if err := h.Check(&p.Info); err != nil {
		return s, "", err
	}
	values := maps.Clone(h.Values)
	if values == nil {
		values = map[string]any{}
	}
	values["apiVersion"] = h.API
	c := &extensionChannel{host: core.NewHost(), pending: map[int]func(any, error){}}
	// Never nil, which the script would read as null.
	methods := slices.AppendSeq([]string{}, maps.Keys(h.Methods))
	slices.Sort(methods)
	for _, name := range methods {
		if !methodName.MatchString(name) {
			return s, "", fmt.Errorf("tsx: %q does not name a method of an extension API", name)
		}
		method := h.Methods[name]
		c.host.Handle(extensionPrefix+"call."+name, func(call *core.HostCall) {
			args, _ := c.decode(call.Data).([]any)
			method(&ExtensionCall{Extension: p.App, Args: args, call: call, cx: c.cx})
		})
	}
	c.host.Handle(extensionPrefix+"result", func(call *core.HostCall) {
		reply, _ := call.Data.(map[string]any)
		id, _ := reply["call"].(float64)
		finish := c.pending[int(id)]
		if finish == nil {
			return
		}
		if failure, ok := reply["error"].(map[string]any); ok {
			finish(nil, extensionError(failure))
			return
		}
		finish(reply["value"], nil)
	})
	spec, err := json.Marshal(map[string]any{"values": values, "methods": methods, "view": export,
		"prefix": extensionPrefix, "functionKey": functionKey, "activate": activateExport})
	if err != nil {
		return s, "", fmt.Errorf("tsx: an extension API's values: %w", err)
	}
	s.Host = c.host
	// The API is the host's to give, whatever host handlers the package declares.
	s.Capabilities, s.Grant = withExtensionHost(s.Capabilities), withExtensionHost(h.granted(s.Grant))
	s.extension = c
	return s, extensionSource(p.Source(), string(spec)), nil
}

// granted is the grant the extension runs within: the sandbox's own when it has one, else the host's.
func (h *ExtensionHost) granted(grant *nsgopkg.Capabilities) *nsgopkg.Capabilities {
	switch {
	case grant != nil:
		return grant
	case h.Grant != nil:
		return h.Grant
	}
	return &nsgopkg.Capabilities{}
}

// withExtensionHost is c with the API's channel.
func withExtensionHost(c *nsgopkg.Capabilities) *nsgopkg.Capabilities {
	out := *c
	out.Host = append(slices.Clone(c.Host), extensionPrefix+"*")
	return &out
}

// attachExtension ties the extension's channel to the scope its runtime runs in, before any of its code does.
func (s Sandbox) attachExtension(cx *core.Scope) {
	c := s.extension
	if c == nil {
		return
	}
	c.cx = cx
	cx.Cleanup(func() {
		for _, id := range slices.Sorted(maps.Keys(c.pending)) {
			if finish := c.pending[id]; finish != nil {
				finish(nil, ErrPluginClosed)
			}
		}
	})
}

// decode is v, a value of a method's arguments, with the functions the extension gave.
func (c *extensionChannel) decode(v any) any {
	switch v := v.(type) {
	case []any:
		for i := range v {
			v[i] = c.decode(v[i])
		}
	case map[string]any:
		if id, ok := v[functionKey].(float64); ok && len(v) == 1 {
			return &ExtensionFunc{c: c, id: id}
		}
		for k := range v {
			v[k] = c.decode(v[k])
		}
	}
	return v
}

func extensionError(failure map[string]any) error {
	message, _ := failure["message"].(string)
	if code, _ := failure["code"].(string); code != "" {
		return &core.Error{Code: code, Message: message}
	}
	return errors.New(message)
}

// extensionSource is an extension's bundle with extension.js after it, before the source map its last line holds, whose lines stay the bundle's.
func extensionSource(src, spec string) string {
	script := "\n;(" + strings.TrimSpace(extensionScript) + ")(" + spec + ");"
	if i := strings.LastIndex(src, "\n//# sourceMappingURL="); i >= 0 {
		return src[:i] + script + src[i:]
	}
	return src + script
}

// Activate calls the default export of an extension's entry with the host's API object, and done, on the engine goroutine, once it returned and any promise it returned settled, with what it threw or rejected with. Call it once, on the engine goroutine.
func (p *Plugin) Activate(done func(err error)) {
	p.Call(activateExport, nil, func(_ any, err error) { done(err) })
}
