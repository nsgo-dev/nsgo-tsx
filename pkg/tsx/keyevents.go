package tsx

import (
	"strings"
	"unicode/utf8"

	"github.com/nsgo-dev/nsgo-tsx/internal/js"

	"github.com/nsgo-dev/nsgo/core"
)

// webKeyNames are NSGo's key names that the web spells otherwise.
var webKeyNames = map[string]string{
	"enter": "Enter", "escape": "Escape", "tab": "Tab", "space": " ",
	"backspace": "Backspace", "delete": "Delete", "insert": "Insert",
	"left": "ArrowLeft", "right": "ArrowRight", "up": "ArrowUp", "down": "ArrowDown",
	"home": "Home", "end": "End", "pageup": "PageUp", "pagedown": "PageDown",
	"shift": "Shift", "ctrl": "Control", "alt": "Alt", "meta": "Meta",
}

// webKey returns e's key as KeyboardEvent.key spells it: a named key by its
// web name, an F key as "F5", a letter uppercased while Shift is held. NSGo
// gives digits and signs unshifted, and on the web the keys it has no name
// for in lowercase ("printscreen"), so those stay as NSGo gives them.
func webKey(e core.KeyEvent) string {
	if name, ok := webKeyNames[e.Key]; ok {
		return name
	}
	if n, ok := strings.CutPrefix(e.Key, "f"); ok && n != "" && strings.Trim(n, "0123456789") == "" {
		return "F" + n
	}
	if e.Modifiers.Shift && utf8.RuneCountInString(e.Key) == 1 {
		return strings.ToUpper(e.Key)
	}
	return e.Key
}

// modifiers is a set of modifier keys as events report it.
func (r *runtime) modifiers(m core.Modifiers) *js.Object {
	o := r.vm.NewObject()
	_ = o.Set("control", m.Control)
	_ = o.Set("alt", m.Alt)
	_ = o.Set("shift", m.Shift)
	_ = o.Set("platform", m.Platform)
	return o
}

// keyEvent is the event a view hears for a key going down or coming up.
func (r *runtime) keyEvent(e core.KeyEvent) *js.Object {
	o := r.vm.NewObject()
	_ = o.Set("key", webKey(e))
	_ = o.Set("code", e.Code)
	_ = o.Set("modifiers", r.modifiers(e.Modifiers))
	_ = o.Set("repeat", e.Repeat)
	return o
}

// keyDownHandler wraps a JS onKeyDown, which reports whether it consumed
// the key, as NSGo's View.OnKeyDown does.
func (r *runtime) keyDownHandler(v js.Value) func(core.KeyEvent) bool {
	if !isFunction(v) {
		return nil
	}
	return func(e core.KeyEvent) bool {
		res := r.call(v, r.keyEvent(e))
		return isBool(res) && res.ToBoolean()
	}
}

// keyUpHandler wraps a JS onKeyUp, which hears the key coming up, as
// NSGo's View.OnKeyUp does.
func (r *runtime) keyUpHandler(v js.Value) func(core.KeyEvent) {
	if !isFunction(v) {
		return nil
	}
	return func(e core.KeyEvent) { r.call(v, r.keyEvent(e)) }
}
