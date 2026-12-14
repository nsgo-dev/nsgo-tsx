package tsx_test

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/nsgo-tsx/pkg/compiler"
	"github.com/nsgo-dev/nsgo-tsx/pkg/nsgopkg"
	"github.com/nsgo-dev/nsgo-tsx/pkg/tsx"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

var desktopLinux = nsgotest.Environment(core.Environment{OS: core.OSLinux, Idiom: core.IdiomDesktop})

// runApp starts source as an app whose main view it mounts, which a desktop
// environment opens a window for as nsgo.Run does: a tray icon belongs to a
// window, and a root view alone has none.
func runApp(t *testing.T, source string, env nsgotest.Option) *nsgotest.App {
	t.Helper()
	root := compiler.App(fstest.MapFS{"App.tsx": {Data: []byte(source)}}, "App.tsx")
	return nsgotest.StartApp(t, func(app *core.Scope) { app.SetMainView(root) }, env)
}

// Tray.set adds the app's tray icon, follows its options and takes it away
// with null.
func TestTraySetAddsAnIconAndUpdatesIt(t *testing.T) {
	if nsgotest.Target() != "" {
		// A tray icon belongs to a window, and a target's host keeps the one
		// app it opened, which charges the next test's views.
		t.Skip("a tray icon needs a window, which only the headless host opens here")
	}
	for _, os := range []core.OS{core.OSMacOS, core.OSLinux, core.OSWindows} {
		t.Run(string(os), func(t *testing.T) {
			tray := runApp(t, `import { mount, signal, Text, View } from "nsgo";
import { Tray } from "nsgo/desktop";
const bell = '<svg viewBox="0 0 16 16" xmlns="http://www.w3.org/2000/svg"><circle cx="8" cy="8" r="6"/></svg>';
function App() {
	const picked = signal("none");
	Tray.set({ icon: bell, title: "9", tooltip: "Nine", menu: [{ label: "Open", onSelect: () => picked.set("chosen") }],
		onClick: () => picked.set("clicked") });
	return <View testID="root" style={{ flex: 1 }}>
		<Text testID="picked">{picked}</Text>
		<View testID="update" style={{ height: 40 }} onPress={() => Tray.set({ icon: bell, tooltip: "Ten" })} />
		<View testID="remove" style={{ height: 40 }} onPress={() => Tray.set(null)} />
	</View>;
}
mount(App);`, nsgotest.Environment(core.Environment{OS: os, Idiom: core.IdiomDesktop}))

			if icons := tray.Trays(); len(icons) != 1 {
				t.Fatalf("%d tray icons, want 1", len(icons))
			}
			if icon := tray.Trays()[0]; icon.Title != "9" || icon.Tooltip != "Nine" || !icon.HasView {
				t.Errorf("the tray icon is %+v, want title 9, tooltip Nine, drawn by a view", icon)
			}
			tray.ClickTrayIndex(0, core.MouseButtonLeft)
			if got := tray.Find("id:picked").Text; got != "clicked" {
				t.Errorf("a click on the icon left %q, want clicked", got)
			}
			tray.ClickTrayIndex(0, core.MouseButtonRight)
			tray.ChoosePopup("Open")
			if got := tray.Find("id:picked").Text; got != "chosen" {
				t.Errorf("the menu's item left %q, want chosen", got)
			}
			tray.Press("id:update")
			if icon := tray.Trays()[0]; icon.Tooltip != "Ten" || icon.Title != "" {
				t.Errorf("after set the tray icon is %+v, want tooltip Ten and no title", icon)
			}
			tray.Press("id:remove")
			if icons := tray.Trays(); len(icons) != 0 {
				t.Errorf("%d tray icons after set(null), want none", len(icons))
			}
		})
	}
}

// displays reports what the platform gives, and follows a change.
func TestDisplaysFollowTheEnvironment(t *testing.T) {
	app := run(t, `import { mount, Text, View } from "nsgo";
import { displays } from "nsgo/desktop";
function App() {
	const first = () => {
		const d = displays()[0];
		return d ? d.bounds.size.width + "x" + d.bounds.size.height + " @" + d.scale : "none";
	};
	return <View testID="root" style={{ flex: 1 }}>
		<Text testID="count">{() => String(displays().length)}</Text>
		<Text testID="first">{first}</Text>
	</View>;
}
mount(App);`, nsgotest.Environment(core.Environment{OS: core.OSLinux, Idiom: core.IdiomDesktop,
		Displays: []core.DisplayInfo{
			{ID: "builtin", Frame: core.Bounds{Size: core.Size{Width: 1440, Height: 900}}, Scale: 2, Main: true},
			{ID: "side", Frame: core.Bounds{Size: core.Size{Width: 1280, Height: 720}}},
		}}))

	if got := app.Find("id:count").Text; got != "2" {
		t.Errorf("displays() has %s, want 2", got)
	}
	if got := app.Find("id:first").Text; got != "1440x900 @2" {
		t.Errorf("the first display is %q, want 1440x900 @2", got)
	}
	app.SetEnvironment(core.Environment{OS: core.OSLinux, Idiom: core.IdiomDesktop,
		Displays: []core.DisplayInfo{{ID: "wide", Frame: core.Bounds{Size: core.Size{Width: 3840, Height: 2160}}, Scale: 1}}})
	if got := app.Find("id:count").Text; got != "1" {
		t.Errorf("displays() has %s after a change, want 1", got)
	}
	if got := app.Find("id:first").Text; got != "3840x2160 @1" {
		t.Errorf("the first display is %q after a change, want 3840x2160 @1", got)
	}
}

// Application.quit ends the app, and on returns the function that stops
// listening. nsgotest reports no reopen event, so the listener cannot run
// here.
func TestApplicationQuitEndsTheApp(t *testing.T) {
	app := run(t, `import { mount, Text, View } from "nsgo";
import { Application } from "nsgo/desktop";
const stop = Application.on("reopen", () => {});
function App() {
	return <View testID="root" style={{ flex: 1 }}>
		<Text testID="stop">{() => typeof stop}</Text>
		<View testID="quit" style={{ height: 40 }} onPress={() => { stop(); Application.quit(); }} />
	</View>;
}
mount(App);`, desktopLinux)

	if got := app.Find("id:stop").Text; got != "function" {
		t.Errorf("Application.on returned a %q, want the function that stops it", got)
	}
	if app.Quits != 0 {
		t.Fatalf("the app quit %d times before it was asked", app.Quits)
	}
	app.Press("id:quit")
	if app.Quits != 1 {
		t.Errorf("the app quit %d times, want 1", app.Quits)
	}
}

// currentWindow() is the app's window, which Window acts on.
func TestCurrentWindowIsTheAppsWindow(t *testing.T) {
	app := run(t, `import { mount, Text, View } from "nsgo";
import { currentWindow, Window } from "nsgo/desktop";
function App() {
	return <View testID="root" style={{ flex: 1 }}>
		<Text testID="same">{() => String(currentWindow() === Window)}</Text>
		<View testID="rename" style={{ height: 40 }} onPress={() => currentWindow().setTitle("Renamed")} />
	</View>;
}
mount(App);`, desktopLinux)

	if got := app.Find("id:same").Text; got != "true" {
		t.Errorf("currentWindow() === Window is %q, want true", got)
	}
	app.Press("id:rename")
	if app.Title != "Renamed" {
		t.Errorf("the window's title is %q, want Renamed", app.Title)
	}
}

// <TitleBar> is as tall as the title bar area at least, and keeps its content
// clear of the window controls only where it meets them.
func TestTitleBarKeepsClearOfTheWindowControls(t *testing.T) {
	cases := map[string]struct {
		app string
		// inset is where the bar's content starts in the bar.
		inset core.Points
	}{
		"at the window's edge": {`import { mount, Text, View } from "nsgo";
import { TitleBar } from "nsgo/base";
function App() {
	return <View testID="root" style={{ flex: 1, flexDirection: "row" }}>
		<TitleBar testID="bar"><Text testID="title" style={{ width: 40 }}>T</Text></TitleBar>
	</View>;
}
mount(App);`, 78},
		// The bar of a pane that starts past the traffic lights keeps clear of
		// nothing.
		"past the controls": {`import { mount, Text, View } from "nsgo";
import { TitleBar } from "nsgo/base";
function App() {
	return <View testID="root" style={{ flex: 1, flexDirection: "row" }}>
		<View testID="side" style={{ width: 240 }} />
		<View testID="pane" style={{ flex: 1 }}>
			<TitleBar testID="bar"><Text testID="title" style={{ width: 40 }}>T</Text></TitleBar>
		</View>
	</View>;
}
mount(App);`, 0},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			app := run(t, c.app, nsgotest.Environment(core.Environment{OS: core.OSLinux, Idiom: core.IdiomDesktop,
				TitleBar: core.Edges{Top: 28, Left: 78}}))
			if h := app.Find("id:bar").Frame.Size.Height; h < 28 {
				t.Errorf("the bar is %v points tall, want the title bar area's 28 at least", h)
			}
			if x := app.Find("id:title").Frame.Origin.X; x != c.inset {
				t.Errorf("the bar's content starts at x %v in it, want %v", x, c.inset)
			}
		})
	}
}

// <TitleBar> reads the window it draws in, so a bar in a second window
// follows that window's title bar area. currentWindow() and titleBar stay the
// app's window there.
func TestTitleBarInASecondWindowFollowsThatWindow(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("a second window runs headless only")
	}
	app := runApp(t, `import { mount, Text, View } from "nsgo";
import { WindowHost } from "app/window";
import { currentWindow, titleBar, Window } from "nsgo/desktop";
import { TitleBar } from "nsgo/base";
function App() {
	return <View style={{ flex: 1 }}>
		<TitleBar testID="mainbar" />
		<WindowHost title="Second" content={() => <View style={{ flex: 1 }}>
			<Text testID="same">{() => String(currentWindow() === Window)}</Text>
			<Text testID="area">{() => String(titleBar().height)}</Text>
			<TitleBar testID="bar" />
		</View>} />
	</View>;
}
mount(App);`, nsgotest.Environment(core.Environment{OS: core.OSLinux, Idiom: core.IdiomDesktop, TitleBar: core.Edges{Top: 28, Left: 78}}))

	second := app.Surface("title:Second")
	app.SetWindowEnvironment("Second", func(env *core.Environment) {
		env.TitleBar = core.Edges{Top: 40}
	})
	if h := second.Find("id:bar").Frame.Size.Height; h != 40 {
		t.Errorf("the second window's bar is %v points tall, want that window's title bar area 40", h)
	}
	if h := app.Find("id:mainbar").Frame.Size.Height; h != 28 {
		t.Errorf("the main window's bar is %v points tall, want its title bar area 28", h)
	}
	if got := second.Find("id:same").Text; got != "true" {
		t.Errorf("currentWindow() === Window in the second window is %q, want true", got)
	}
	if got := second.Find("id:area").Text; got != "28" {
		t.Errorf("titleBar() in the second window is %q, want the app's window's 28", got)
	}
}

func TestTitleBarKeepsTheAppsMinHeight(t *testing.T) {
	app := run(t, `import { mount, Text } from "nsgo";
import { TitleBar } from "nsgo/base";
mount(() => <TitleBar testID="bar" style={{ minHeight: 52 }}><Text>T</Text></TitleBar>);`,
		nsgotest.Environment(core.Environment{OS: core.OSLinux, Idiom: core.IdiomDesktop, TitleBar: core.Edges{Top: 28}}))
	if h := app.Find("id:bar").Frame.Size.Height; h != 52 {
		t.Errorf("the bar is %v points tall, want the app's minHeight 52", h)
	}
}

// Primary click opens the tray menu when onClick is absent, both initially and
// after a later Tray.set drops onClick.
func TestTrayPrimaryClickOpensMenuWithoutOnClick(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("a tray icon needs a window, which only the headless host opens here")
	}
	app := runApp(t, `import { mount, signal, Text, View } from "nsgo";
import { Tray } from "nsgo/desktop";
const bell = '<svg viewBox="0 0 16 16" xmlns="http://www.w3.org/2000/svg"><circle cx="8" cy="8" r="6"/></svg>';
function App() {
	const picked = signal("none");
	const menu = [{ label: "Open", onSelect: () => picked.set("menu") }];
	Tray.set({ icon: bell, menu });
	return <View testID="root" style={{ flex: 1 }}>
		<Text testID="picked">{picked}</Text>
		<View testID="withClick" style={{ height: 40 }} onPress={() => Tray.set({ icon: bell, menu, onClick: () => picked.set("click") })} />
		<View testID="menuOnly" style={{ height: 40 }} onPress={() => Tray.set({ icon: bell, menu })} />
	</View>;
}
mount(App);`, desktopLinux)

	app.ClickTrayIndex(0, core.MouseButtonLeft)
	app.ChoosePopup("Open")
	if got := app.Find("id:picked").Text; got != "menu" {
		t.Fatalf("primary click without onClick left %q, want menu", got)
	}
	app.Press("id:withClick")
	app.ClickTrayIndex(0, core.MouseButtonLeft)
	if got := app.Find("id:picked").Text; got != "click" {
		t.Fatalf("primary click after adding onClick left %q, want click", got)
	}
	app.Press("id:menuOnly")
	app.ClickTrayIndex(0, core.MouseButtonLeft)
	app.ChoosePopup("Open")
	if got := app.Find("id:picked").Text; got != "menu" {
		t.Fatalf("primary click after dropping onClick left %q, want menu", got)
	}
}

// Updating Tray.set's icon updates the tray's view live without recreating the tray.
func TestTrayIconViewUpdatesLive(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("a tray icon needs a window, which only the headless host opens here")
	}
	app := runApp(t, `import { mount, View } from "nsgo";
import { Tray } from "nsgo/desktop";
const bell = '<svg viewBox="0 0 16 16" xmlns="http://www.w3.org/2000/svg"><circle cx="8" cy="8" r="6"/></svg>';
function App() {
	Tray.set({ icon: bell, tooltip: "SVG" });
	return <View testID="root" style={{ flex: 1 }}>
		<View testID="swap" style={{ height: 40 }} onPress={() => Tray.set({ icon: "https://example.com/icon.png", tooltip: "Image" })} />
	</View>;
}
mount(App);`, desktopLinux)

	tr := app.Tray("index:0")
	if tr.Surface == nil {
		t.Fatal("tray has no surface")
	}
	firstID := tr.ID
	before := tr.Surface.Dump()
	if !strings.Contains(before, "canvas") || strings.Contains(before, "image") {
		t.Fatalf("initial SVG tray surface dump = %q, want canvas without image", before)
	}
	app.Press("id:swap")
	tr = app.Tray("index:0")
	if tr.ID != firstID {
		t.Errorf("tray was recreated (id %d -> %d) on icon-only update", firstID, tr.ID)
	}
	after := tr.Surface.Dump()
	if !strings.Contains(after, "image") || strings.Contains(after, "canvas") {
		t.Fatalf("updated image tray surface dump = %q, want image without canvas", after)
	}
}

// <TitleBar> keeps class min-height when no system title bar area is active,
// and updates class reactively without remounting its children.
func TestTitleBarClassMinHeightAndReactiveClass(t *testing.T) {
	app := run(t, `import { mount, signal, Text, View } from "nsgo";
import { TitleBar } from "nsgo/base";
let mounts = 0;
function Child() {
	mounts++;
	return <Text testID="mounts">{() => String(mounts)}</Text>;
}
function App() {
	const active = signal(false);
	return <View style={{ flex: 1 }}>
		<TitleBar testID="bar" class="min-h-12" classList={{ "bg-black": active() }}>
			<Child />
		</TitleBar>
		<View testID="toggle" style={{ height: 40 }} onPress={() => active.set(!active())} />
	</View>;
}
mount(App);`, desktopLinux)

	if h := app.Find("id:bar").Frame.Size.Height; h != 48 {
		t.Errorf("bar height with class min-h-12 and zero titleBar area is %v, want 48", h)
	}
	app.Press("id:toggle")
	if got := app.Find("id:mounts").Text; got != "1" {
		t.Errorf("Child mounted %s times after reactive class change, want 1", got)
	}
	if bg := app.Find("id:bar").Style.Background; bg != core.RGB(0) {
		t.Errorf("bar background after toggle is %#x, want black", bg)
	}
}

// Tray, Application and Application.quit stay withheld from sandboxes unless
// Sandbox.Modules names them.
func TestDesktopSandboxWithholdsTrayAndApplication(t *testing.T) {
	attempts := `
	tray: async () => typeof (await import("nsgo/desktop")).Tray,
	app: async () => typeof (await import("nsgo/desktop")).Application,
	on: async () => { const a = (await import("nsgo/desktop")).Application; return a ? typeof a.on : "none"; },
	quit: async () => { const a = (await import("nsgo/desktop")).Application; return a ? typeof a.quit : "none"; },
	`
	got := results(t, attempts, nsgopkg.Capabilities{}, tsx.Sandbox{Modules: []string{"nsgo/desktop.guide"}})
	if got["tray"] != "undefined" || got["app"] != "undefined" {
		t.Errorf("with guide only: %v", got)
	}
	got = results(t, attempts, nsgopkg.Capabilities{}, tsx.Sandbox{Modules: []string{"nsgo/desktop.Application"}})
	if got["tray"] != "undefined" || got["on"] != "function" || got["quit"] != "undefined" {
		t.Errorf("with Application only: %v", got)
	}
	got = results(t, attempts, nsgopkg.Capabilities{}, tsx.Sandbox{Modules: []string{"nsgo/desktop.Tray", "nsgo/desktop.Application", "nsgo/desktop.Application.quit"}})
	if got["tray"] != "object" || got["on"] != "function" || got["quit"] != "function" {
		t.Errorf("with all named: %v", got)
	}
}
