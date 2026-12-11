package tsx_test

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// onKeyDown reports the keys going down on the focused view in the web's
// KeyboardEvent.key spelling, and what it returns decides whether the key
// goes further.
func TestOnKeyDownHearsTheKeysOfTheFocusedView(t *testing.T) {
	app := run(t, `import { mount, signal, Text, View } from "nsgo";
function App() {
	const last = signal("none"), presses = signal(0);
	const heard = (e) => {
		last.set(e.key + (e.repeat ? " repeat" : "") + (e.modifiers.shift ? " shift" : ""));
		return e.key === "K";
	};
	return <View testID="root" style={{ flex: 1 }}>
		<View testID="recorder" focusable onKeyDown={heard} onPress={() => presses.update((n) => n + 1)}
			style={{ width: 100, height: 40 }} />
		<Text testID="last">{last}</Text>
		<Text testID="presses">{() => String(presses())}</Text>
	</View>;
}
mount(App);`, nsgotest.Environment(core.Environment{OS: core.OSLinux, Idiom: core.IdiomDesktop}))

	app.Focus("id:recorder")
	app.Key("k")
	if v := app.Find("id:last"); v.Text != "k" {
		t.Errorf("the view heard %q, want \"k\"", v.Text)
	}
	app.KeyDown("shift")
	app.Key("k")
	if v := app.Find("id:last"); v.Text != "K shift" {
		t.Errorf("with shift the view heard %q, want \"K shift\"", v.Text)
	}
	app.KeyDown("k")
	app.KeyDown("k")
	app.KeyUp("k")
	if v := app.Find("id:last"); v.Text != "K repeat shift" {
		t.Errorf("a held key repeats as %q, want \"K repeat shift\"", v.Text)
	}
	if v := app.Find("id:presses"); v.Text != "0" {
		t.Errorf("the view pressed %s times although onKeyDown consumed the key", v.Text)
	}
	app.KeyUp("shift")
	app.Key("space")
	if v := app.Find("id:last"); v.Text != " " {
		t.Errorf("the view heard %q, want \" \" for the space key", v.Text)
	}
	if v := app.Find("id:presses"); v.Text != "1" {
		t.Errorf("a key onKeyDown did not consume pressed the view %s times, want 1", v.Text)
	}
}

// A view without the focus hears nothing, Tab a focused view does not
// consume moves the focus on, and the named keys reach the view in the web's
// spelling.
func TestOnKeyDownNeedsTheFocusAndLeavesTab(t *testing.T) {
	app := run(t, `import { mount, signal, Text, View } from "nsgo";
function App() {
	const log = signal("none");
	const record = (name) => (e) => {
		log.set(name + ":" + e.key + ":" + e.code);
		return e.key === "K";
	};
	return <View style={{ flex: 1 }}>
		<View testID="first" focusable onKeyDown={record("first")} style={{ width: 100, height: 40 }} />
		<View testID="second" focusable onKeyDown={record("second")} style={{ width: 100, height: 40 }} />
		<Text testID="log">{log}</Text>
	</View>;
}
mount(App);`, nsgotest.Environment(core.Environment{OS: core.OSLinux, Idiom: core.IdiomDesktop}))

	app.Focus("id:first")
	app.KeyCode("KeyW")
	if v := app.Find("id:log"); v.Text != "first:w:KeyW" {
		t.Errorf("the focused view heard %q, want \"first:w:KeyW\"", v.Text)
	}
	app.Key("tab")
	if !app.Find("id:second").Focused {
		t.Fatalf("Tab the first view did not consume left the focus on it\n%s", app.Dump())
	}
	app.Key("k")
	if v := app.Find("id:log"); v.Text != "second:k:" {
		t.Errorf("after Tab the log reads %q, want \"second:k:\"", v.Text)
	}
	for key, want := range map[string]string{
		"left": "ArrowLeft", "pageup": "PageUp", "enter": "Enter", "escape": "Escape",
		"backspace": "Backspace", "f5": "F5", "f12": "F12", "f": "f", "shift": "Shift", "ctrl": "Control", "meta": "Meta",
	} {
		app.Key(key)
		if v := app.Find("id:log"); v.Text != "second:"+want+":" {
			t.Errorf("%q reached the view as %q, want %q", key, v.Text, "second:"+want+":")
		}
	}
}

// onKeyUp hears a key coming up at the view that heard it go down, with the
// event onKeyDown received, whether or not it consumed the key.
func TestOnKeyUpHearsTheKeyComingUp(t *testing.T) {
	app := run(t, `import { mount, signal, Text, View } from "nsgo";
function App() {
	const last = signal("none");
	const frame = (what) => (e) => last.set(what + " " + e.key + (e.modifiers.shift ? " shift" : "") + (e.repeat ? " repeat" : ""));
	return <View style={{ flex: 1 }}>
		<View testID="recorder" focusable onKeyDown={frame("down")} onKeyUp={frame("up")}
			style={{ width: 100, height: 40 }} />
		<Text testID="last">{last}</Text>
	</View>;
}
mount(App);`, nsgotest.Environment(core.Environment{OS: core.OSLinux, Idiom: core.IdiomDesktop}))

	app.Focus("id:recorder")
	app.KeyDown("k")
	if v := app.Find("id:last"); v.Text != "down k" {
		t.Errorf("the view heard %q, want \"down k\"", v.Text)
	}
	app.KeyUp("k")
	if v := app.Find("id:last"); v.Text != "up k" {
		t.Errorf("the key coming up reached the view as %q, want \"up k\"", v.Text)
	}
	app.KeyDown("shift")
	app.Key("a")
	if v := app.Find("id:last"); v.Text != "up A shift" {
		t.Errorf("a key with shift still held came up as %q, want \"up A shift\"", v.Text)
	}
	app.KeyUp("shift")
	if v := app.Find("id:last"); v.Text != "up Shift" {
		t.Errorf("the shift key came up as %q, want \"up Shift\"", v.Text)
	}
}
