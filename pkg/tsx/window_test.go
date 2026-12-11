package tsx_test

import (
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/nsgo-tsx/pkg/compiler"
	"github.com/nsgo-dev/nsgo-tsx/pkg/tsx"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func init() {
	tsx.Register("app/window", map[string]core.Node{"WindowHost": windowHost{}})
}

// windowHost opens a window showing the content the TSX gives it: the
// app's own scope opens it, so the window's content is the same runtime's.
type windowHost struct {
	Title   string
	Content func() core.Node
}

func (h windowHost) Render(cx *core.Scope) core.Node {
	title, content := h.Title, h.Content
	// Opened after the render, as a click would open it.
	cx.Post(func() {
		desktop.OpenWindow(cx, desktop.WindowOptions{Title: title, Width: 320, Height: 320},
			func(*core.Scope) core.Node { return content() })
	})
	return core.View{}
}

const windowSrc = `import { mount, signal, Image, Text, View } from "nsgo";
import { WindowHost } from "app/window";
const loaded = signal("no");
const loaded2 = signal("no");
function Mini() {
	return <View testID="mini" style={{ flex: 1 }}>
		<Text>Second</Text>
		<Image testID="img" src="asset:/logo.png" style={{ width: 20, height: 20 }} onLoad={() => loaded.set("yes")} />
		<Text testID="state">{loaded()}</Text>
		<If when={loaded() === "yes"}>
			<Image testID="img2" src="asset:/logo2.png" style={{ width: 20, height: 20 }} onLoad={() => loaded2.set("yes")} />
			<Text testID="state2">{loaded2()}</Text>
		</If>
	</View>;
}
function App() {
	return <View testID="root" style={{ flex: 1 }}>
		<Text>Main</Text>
		<WindowHost title="Second" content={() => <Mini />} />
	</View>;
}
mount(App);`

func TestSecondWindowGetsTheEventsOfItsImages(t *testing.T) {
	app := compiler.App(fstest.MapFS{"App.tsx": {Data: []byte(windowSrc)}}, "App.tsx")
	a := nsgotest.StartApp(t, func(cx *core.Scope) { cx.SetMainView(app) },
		nsgotest.Environment(core.Environment{OS: core.OSLinux, Idiom: core.IdiomDesktop}))

	main, second := a.Surface("index:0"), a.Surface("title:Second")
	if !second.Exists("text:Second") {
		t.Fatalf("the second window shows no text: %s", second.Dump())
	}
	if img := second.Find("id:img"); img.Image.Source.URI != "asset:/logo.png" {
		t.Errorf("the second window's image is %+v", img.Image)
	}
	// The platform loads an image for the window whose tree holds it: on the
	// main window's tree, the load never reaches the second window's image.
	second.Load("id:img", core.Size{Width: 20, Height: 20})
	if got := second.Find("id:state").Text; got != "yes" {
		t.Errorf("the second window's image did not load: onLoad left %q", got)
	}
	// An element a reactive update makes after the first render is on the
	// window's tree too.
	second.Load("id:img2", core.Size{Width: 20, Height: 20})
	if got := second.Find("id:state2").Text; got != "yes" {
		t.Errorf("an element made by an update did not load in its window: %q", got)
	}
	// Its elements are the second window's: closing it releases them there,
	// and the main window keeps what it shows.
	second.Close()
	if !main.Exists("text:Main") {
		t.Errorf("the main window lost its content: %s", main.Dump())
	}
}
