package tsx

import (
	"reflect"
	"strconv"
	"time"

	"github.com/nsgo-dev/nsgo-tsx/internal/js"

	"github.com/nsgo-dev/nsgo/core"
)

var nodeKey = js.NewSymbol("nsgo.node")

// nodeTarget holds the Go node without exposing its methods to either
// engine's reflection bridge.
type nodeTarget struct{ node *node }

// nodePrototype exposes the methods of NSH's YNode through the same
// argument and result conversions as TSX's other Go methods.
func (r *runtime) nodePrototype() *js.Object {
	if r.nodeProto == nil {
		r.nodeProto = r.vm.NewObject()
		t := reflect.TypeFor[*node]()
		for i := range t.NumMethod() {
			m := t.Method(i)
			name := lowerCamel(m.Name)
			_ = r.nodeProto.Set(name, r.function(func(call js.FunctionCall) js.Value {
				n := r.mustNode(call.This)
				return r.callGo("Node."+name, reflect.ValueOf(n).Method(i), call.Arguments)
			}))
		}
	}
	return r.nodeProto
}

// Focus focuses an <Input>.
func (n *node) Focus() {
	if ref := n.coreRef(); ref != nil {
		ref.Focus()
	}
}

// Blur unfocuses an <Input>.
func (n *node) Blur() {
	if ref := n.coreRef(); ref != nil {
		ref.Blur()
	}
}

// CommitComposition ends an active input-method composition in an <Input>.
func (n *node) CommitComposition() {
	if ref := n.coreRef(); ref != nil {
		ref.CommitComposition()
	}
}

// AnimateLayout animates layout changes in n and what they push or resize on the next commit.
func (n *node) AnimateLayout(config, onEnd js.Value) {
	anim := n.r.layoutAnimation(config)
	if isFunction(onEnd) {
		anim.OnEnd = func() { n.r.call(onEnd) }
	}
	if ref := n.coreRef(); ref != nil {
		ref.AnimateLayout(anim)
	} else if anim.OnEnd != nil {
		anim.OnEnd()
	}
}

// SetSelection selects start..end of an <Input>, a caret without end.
func (n *node) SetSelection(start int, end js.Value) {
	ref := n.coreRef()
	if ref == nil {
		return
	}
	e := start
	if defined(end) {
		e = int(end.ToInteger())
	}
	ref.SetSelection(start, e)
}

// Command calls command name of a native component with args.
func (n *node) Command(name string, args js.Value) {
	ref := n.coreRef()
	if ref == nil {
		return
	}
	var v any
	if defined(args) {
		v = args.Export()
	}
	ref.Command(name, v)
}

// ScrollTo scrolls a <Scroll> or a List to { x, y, animated }.
func (n *node) ScrollTo(options js.Value) {
	ref := n.coreRef()
	if ref == nil {
		return
	}
	o := n.r.options(options)
	ref.ScrollTo(core.Point{X: core.Points(o.float("x", 0)), Y: core.Points(o.float("y", 0))}, o.bool("animated", true))
}

// ScrollBy moves a <Scroll> or a List by { x, y } without stopping an active glide.
func (n *node) ScrollBy(options js.Value) {
	ref := n.coreRef()
	if ref == nil {
		return
	}
	o := n.r.options(options)
	ref.ScrollBy(core.Point{X: core.Points(o.float("x", 0)), Y: core.Points(o.float("y", 0))})
}

// ZoomTo zooms a zoomable <Scroll> to { scale, x, y, animated }.
func (n *node) ZoomTo(options js.Value) {
	ref := n.coreRef()
	if ref == nil {
		return
	}
	o := n.r.options(options)
	var center *core.Point
	if o.has("x") || o.has("y") {
		center = &core.Point{X: core.Points(o.float("x", 0)), Y: core.Points(o.float("y", 0))}
	}
	ref.ZoomTo(float32(o.float("scale", 1)), center, o.bool("animated", true))
}

// ScrollToOffset scrolls a List to { offset } along its axis.
func (n *node) ScrollToOffset(options js.Value) {
	ref := n.coreRef()
	if ref == nil {
		return
	}
	o := n.r.options(options)
	at := core.Point{Y: core.Points(o.float("offset", 0))}
	if n.horizontal {
		at = core.Point{X: at.Y}
	}
	ref.ScrollTo(at, o.bool("animated", true))
}

// ScrollToIndex scrolls item { index } of a List into view, placed by
// viewPosition and viewOffset.
func (n *node) ScrollToIndex(options js.Value) {
	ref := n.coreRef()
	if ref == nil {
		return
	}
	o := n.r.options(options)
	ref.ScrollToIndexAt(int(o.float("index", 0)), float32(o.float("viewPosition", 0)),
		core.Points(o.float("viewOffset", 0)), o.bool("animated", true))
}

// ScrollToEnd scrolls a <Scroll> or a List to its content's end.
func (n *node) ScrollToEnd(options js.Value) {
	if ref := n.coreRef(); ref != nil {
		ref.ScrollToEnd(n.r.options(options).bool("animated", true))
	}
}

// Measure resolves with { bounds, pagePosition } once this turn's changes
// are laid out, or null when the view is not in the tree.
func (n *node) Measure() *js.Promise {
	p, resolve, _ := n.r.newPromise()
	ref := n.coreRef()
	if ref == nil {
		_ = resolve(js.Null())
		return p
	}
	answer := func(frame, page core.Bounds, ok bool) {
		n.r.inJS(func() {
			if !ok {
				_ = resolve(js.Null())
				return
			}
			o := n.r.vm.NewObject()
			_ = o.Set("bounds", n.r.bounds(frame))
			_ = o.Set("pagePosition", n.r.point(page.Origin))
			_ = resolve(o)
		})
	}
	if _, mounted := ref.Frame(); !mounted {
		// The node is not in the tree yet, as in its ref callback: ask
		// once this turn ends.
		n.r.cx.Post(func() { ref.Measure(answer) })
		return p
	}
	ref.Measure(answer)
	return p
}

// Reload reloads a WebView's page.
func (n *node) Reload() {
	if ref := n.coreRef(); ref != nil {
		ref.Reload()
	}
}

// GoBack goes back in a WebView's history.
func (n *node) GoBack() {
	if ref := n.coreRef(); ref != nil {
		ref.GoBack()
	}
}

// GoForward goes forward in a WebView's history.
func (n *node) GoForward() {
	if ref := n.coreRef(); ref != nil {
		ref.GoForward()
	}
}

// StopLoading stops a WebView loading.
func (n *node) StopLoading() {
	if ref := n.coreRef(); ref != nil {
		ref.StopLoading()
	}
}

// InjectJavaScript runs script in a WebView's page.
func (n *node) InjectJavaScript(script string) {
	if ref := n.coreRef(); ref != nil {
		ref.InjectJavaScript(script)
	}
}

// PostMessage sends data to a WebView's page.
func (n *node) PostMessage(data string) {
	if ref := n.coreRef(); ref != nil {
		ref.PostMessage(data)
	}
}

// SendInput gives a WebView's page input as the user's own: { type: "click", x, y, button?, clicks? }, { type: "text", text }, { type: "key", key }, { type: "move", x, y }, { type: "down", x, y, button? }, { type: "up", x, y, button? } or { type: "wheel", x, y, deltaX?, deltaY? }, each with modifiers? as a Modifiers.
func (n *node) SendInput(input js.Value) {
	ref := n.coreRef()
	if ref == nil {
		return
	}
	o := opts{}
	if obj, ok := input.(*js.Object); ok {
		o = opts{obj}
	}
	x, y := core.Points(o.float("x", 0)), core.Points(o.float("y", 0))
	var in core.WebInput
	switch o.str("type", "") {
	case "click":
		in = core.WebClick(x, y)
		in.Clicks = int(o.float("clicks", 1))
	case "text":
		in = core.WebText(o.str("text", ""))
	case "key":
		in = core.WebKey(o.str("key", ""))
	case "move":
		in = core.WebMove(x, y)
	case "down":
		in = core.WebDown(x, y)
	case "up":
		in = core.WebUp(x, y)
	case "wheel":
		in = core.WebWheel(x, y, core.Points(o.float("deltaX", 0)), core.Points(o.float("deltaY", 0)))
	default:
		return
	}
	switch o.str("button", "left") {
	case "right":
		in.Button = core.MouseButtonRight
	case "middle":
		in.Button = core.MouseButtonMiddle
	}
	if m, ok := o.get("modifiers").(*js.Object); ok {
		mods := opts{m}
		in.Modifiers = core.Modifiers{Control: mods.bool("control", false), Alt: mods.bool("alt", false), Shift: mods.bool("shift", false), Platform: mods.bool("platform", false)}
	}
	ref.SendInput(in)
}

// Seek jumps a Video to seconds.
func (n *node) Seek(seconds float64) {
	if ref := n.coreRef(); ref != nil {
		ref.Seek(time.Duration(seconds * float64(time.Second)))
	}
}

// opts reads an options object: absent keys take the defaults given.
type opts struct{ o *js.Object }

func (r *runtime) options(v js.Value) opts {
	o, _ := v.(*js.Object)
	return opts{o}
}

func (o opts) get(k string) js.Value {
	if o.o == nil {
		return nil
	}
	return o.o.Get(k)
}

func (o opts) has(k string) bool { return defined(o.get(k)) }

func (o opts) float(k string, def float64) float64 {
	if v := o.get(k); defined(v) {
		return v.ToFloat()
	}
	return def
}

func (o opts) bool(k string, def bool) bool {
	if v := o.get(k); defined(v) {
		return v.ToBoolean()
	}
	return def
}

func (o opts) str(k, def string) string {
	if v := o.get(k); defined(v) {
		return v.String()
	}
	return def
}

// defined reports whether v is a value: not missing, undefined or null.
func defined(v js.Value) bool { return v != nil && !js.IsUndefined(v) && !js.IsNull(v) }

func (r *runtime) bounds(b core.Bounds) *js.Object {
	o := r.vm.NewObject()
	_ = o.Set("origin", r.point(b.Origin))
	_ = o.Set("size", r.size(b.Size))
	return o
}

// js32 is f as JS reads it: the number its shortest decimal writes, 1.1
// for float32(1.1), not the 1.100000023841858 float64(f) would give.
func js32[T ~float32](f T) float64 {
	v, _ := strconv.ParseFloat(strconv.FormatFloat(float64(f), 'g', -1, 32), 64)
	return v
}
