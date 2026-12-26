package tsx_test

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-tsx/pkg/nsgopkg"
	"github.com/nsgo-dev/nsgo-tsx/pkg/tsx"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// A MenuButton opens the system's menu of its items, which follow the signals they read, and runs the chosen one's onSelect and then onClose.
func TestMenuButtonFromTSX(t *testing.T) {
	app := run(t, `import { mount, signal, Text, View } from "nsgo";
import { MenuButton } from "nsgo/base";
function App() {
	const log = signal(""), desc = signal(false), off = signal(false);
	const note = (s: string) => log.set(log() + s + ";");
	return <View>
		<MenuButton testID="sort" accessibilityLabel="Sort" disabled={off()} style={{ width: 80, height: 30 }} onClose={() => note("closed")} items={[
			{ label: "Name", onSelect: () => note("name") },
			{ type: "separator" },
			false,
			{ label: "Descending", checked: desc(), onSelect: () => desc.set(!desc()) },
			{ label: "More", submenu: [{ label: "Size", onSelect: () => note("size") }] },
		]}><Text>Sort</Text></MenuButton>
		<Text testID="off" onPress={() => off.set(true)}>Off</Text>
		<Text testID="log">{() => "log:" + log()}</Text>
	</View>;
}
mount(App);`, nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	app.Press("id:sort")
	if m := app.PopupMenu; len(m) != 4 || m[0].Label != "Name" || !m[1].Separator || m[2].Checked || len(m[3].Items) != 1 {
		t.Fatalf("the menu is %+v", m)
	}
	app.ChoosePopup("Descending")
	app.Press("id:sort")
	if m := app.PopupMenu; len(m) != 4 || !m[2].Checked {
		t.Fatalf("after Descending the menu is %+v", m)
	}
	app.ChoosePopup("More", "Size")
	if got := app.Find("id:log").Text; got != "log:closed;size;closed;" {
		t.Errorf("the choices ran %q", got)
	}
	app.Press("id:off")
	if !app.Find("id:sort").Props.Disabled {
		t.Error("disabled does not reach the button")
	}
}

// A menu item's role acts on the whole app, so a sandbox imports MenuButton only when the host names it.
func TestMenuButtonIsWithheldFromSandboxes(t *testing.T) {
	attempts := `button: async () => typeof (await import("nsgo/base")).MenuButton,
	split: async () => typeof (await import("nsgo/base")).SplitView,
	uiSplit: async () => typeof (await import("nsgo/ui")).SplitView,
	`
	got := results(t, attempts, nsgopkg.Capabilities{}, tsx.Sandbox{})
	if got["button"] != "undefined" || got["split"] != "function" || got["uiSplit"] != "function" {
		t.Errorf("by default: %v", got)
	}
	got = results(t, attempts, nsgopkg.Capabilities{}, tsx.Sandbox{Modules: []string{"nsgo/base.MenuButton"}})
	if got["button"] != "function" {
		t.Errorf("given, MenuButton is %s", got["button"])
	}
}

// Both modules' SplitView lay their columns out within the widths given, follow visibility and show one column in a narrow window.
func TestSplitViewFromTSX(t *testing.T) {
	for _, module := range []string{"nsgo/base", "nsgo/ui"} {
		app := run(t, `import { mount, signal, Text, View } from "nsgo";
import { SplitView } from "`+module+`";
function App() {
	const visibility = signal<"all" | "doubleColumn" | "detailOnly">("all");
	return <SplitView testID="split" visibility={visibility()} onVisibilityChange={(e) => visibility.set(e.visibility)} compactWidth={600}
		sidebarWidth={{ ideal: 240, max: 300 }} handleAccessibilityLabel="Resize"
		sidebar={<Text testID="folders" onPress={() => visibility.set("doubleColumn")}>Folders</Text>}
		content={<Text testID="messages" onPress={() => visibility.set("detailOnly")}>Messages</Text>}
		detail={<Text testID="message">Message</Text>} />;
}
mount(App);`, nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}), nsgotest.Size(1000, 600))
		check := func(when string, want map[string]core.Points) {
			t.Helper()
			for _, id := range []string{"sidebar", "content", "detail"} {
				w, shown := want[id]
				if app.Exists("id:split-"+id) != shown {
					t.Errorf("%s, %s: the %s shows %v", module, when, id, !shown)
				} else if shown && app.Find("id:split-"+id).Frame.Size.Width != w {
					t.Errorf("%s, %s: the %s is %v wide, want %v", module, when, id, app.Find("id:split-"+id).Frame.Size.Width, w)
				}
			}
		}
		check("at first", map[string]core.Points{"sidebar": 240, "content": 320, "detail": 440})
		app.Pan("id:split-handle-0", core.Point{X: 200})
		check("dragged past max", map[string]core.Points{"sidebar": 300, "content": 320, "detail": 380})
		app.Press("id:folders")
		check("doubleColumn", map[string]core.Points{"content": 320, "detail": 680})
		app.Press("id:messages")
		check("detailOnly", map[string]core.Points{"detail": 1000})
		app.Resize(400, 600)
		check("narrow", map[string]core.Points{"detail": 400})
	}
}

// A sheet rests at the detents TSX gives, and onDetentChange reports each in the form it was given in, so an app can set it back.
func TestSheetDetentsFromTSX(t *testing.T) {
	phone := nsgotest.Environment(core.Environment{OS: core.OSIOS, Idiom: core.IdiomPhone, SafeArea: core.Edges{Top: 44}})
	for _, module := range []string{"nsgo/base", "nsgo/ui"} {
		grabber := "{ grabber: true, grabberStyle: { height: 20 } }" // nsgo/ui's sheet has its own.
		if module == "nsgo/ui" {
			grabber = "{}"
		}
		app := run(t, `import { mount, signal, Text, View } from "nsgo";
import { Sheet, type SheetDetent } from "`+module+`";
const order: SheetDetent[] = [200, "medium", "large"];
const grabber = `+grabber+`;
function App() {
	const detent = signal<SheetDetent>(order[0]), log = signal("");
	return <View style={{ flex: 1 }}>
		<Sheet testID="sheet" open detents={order} detent={detent()} {...grabber}
			onDetentChange={(e) => { log.set(log() + JSON.stringify(e.detent) + ";"); detent.set(e.detent); }}>
			<Text testID="log">{() => "log:" + log()}</Text>
		</Sheet>
	</View>;
}
mount(App);`, phone, nsgotest.Size(390, 844))
		app.Advance(2 * time.Second)
		below := func() float64 { return float64(app.Find("id:sheet").Animated.TranslateY) }
		// The room is 800 points tall and the viewport 844.
		if y := below(); math.Abs(y-600) > 0.5 {
			t.Fatalf("%s: the sheet stands %v below its top, want 600", module, y)
		}
		app.Press("role:adjustable")
		app.Advance(time.Second)
		if y := below(); math.Abs(y-378) > 0.5 {
			t.Errorf("%s: at medium the sheet stands %v below its top, want 378; %q", module, y, app.Find("id:log").Text)
		}
		app.Press("role:adjustable")
		app.Advance(time.Second)
		if y := below(); math.Abs(y) > 0.5 {
			t.Errorf("%s: at large the sheet stands %v below its top", module, y)
		}
		app.Press("role:adjustable")
		app.Advance(time.Second)
		if got := app.Find("id:log").Text; got != `log:"medium";"large";200;` {
			t.Errorf("%s: onDetentChange reported %q", module, got)
		}
	}
}

func TestSheetDetentFormsRoundTrip(t *testing.T) {
	app := run(t, `import { mount, signal, Text, View } from "nsgo";
import { Sheet, type SheetDetent } from "nsgo/base";
function App() {
	const list: SheetDetent[] = [120.5, { fraction: 0.4 }, "large"];
	const log = signal("");
	return <Sheet testID="sheet" open detents={list} defaultDetent={list[0]} grabber grabberAccessibilityLabel="Size" grabberStyle={{ height: 20 }}
		onDetentChange={({ detent }) => log.set(log() + JSON.stringify(detent) + ";")}><Text testID="log">{() => "log:" + log()}</Text></Sheet>;
}
mount(App);`, nsgotest.Environment(core.Environment{OS: core.OSIOS, Idiom: core.IdiomPhone}), nsgotest.Size(390, 844))
	app.Advance(2 * time.Second)
	for range 3 {
		app.Press("role:adjustable Size")
		app.Advance(time.Second)
	}
	if got := app.Find("id:log").Text; got != `log:{"fraction":0.4};"large";120.5;` {
		t.Errorf("onDetentChange reported %q", got)
	}
}

func TestMenuButtonSplitViewAndDetentDeclarations(t *testing.T) {
	decls := tsx.Declarations()
	for file, wants := range map[string][]string{
		"types/nsgo/base.d.ts": {"export interface MenuButtonProps", `items?: readonly (import("./desktop").MenuItem | null | undefined | false)[]`,
			"export interface SplitViewProps", "ideal?: number", "onVisibilityChange?: (e: { visibility: ColumnVisibility }) => void",
			`export type SheetDetent = "medium" | "large" | number | { fraction: number };`, "detents?: ", "onDetentChange?: (e: { detent: SheetDetent }) => void"},
		"types/nsgo/ui.d.ts": {"export interface SplitViewProps", "export type SheetDetent =", "onDetentChange?: (e: { detent: SheetDetent }) => void"},
	} {
		for _, want := range wants {
			if !strings.Contains(decls[file], want) {
				t.Errorf("no %q in %s", want, file)
			}
		}
	}
}
