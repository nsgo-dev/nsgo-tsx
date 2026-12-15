package tsx_test

import (
	"bytes"
	"io"
	"net/http"
	"os"
	"testing"
	"testing/fstest"
	"time"

	"golang.org/x/image/font/gofont/gomedium"

	"github.com/nsgo-dev/nsgo-tsx/pkg/compiler"
	"github.com/nsgo-dev/nsgo-tsx/pkg/nsgopkg"
	"github.com/nsgo-dev/nsgo-tsx/pkg/tsx"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// registerFontSource builds an app that fetches url into a Uint8Array and
// registers it, showing the family or the error.
func registerFontSource(url string) string {
	return `import { registerFont, mount, signal, Text } from "nsgo";
function App() {
	const out = signal("");
	(async () => {
		const res = await fetch("` + url + `");
		const bytes = new Uint8Array(await res.bytes());
		const font = await registerFont(bytes);
		out.set("family=" + font.family);
	})().catch((e) => out.set("error=" + [e.name, e.message].join("|")));
	return <Text testID="out">{out}</Text>;
}
mount(App);`
}

// fontFetcher answers any request with font.
func fontFetcher(font []byte) func(*http.Request) (*http.Response, error) {
	return func(req *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(font)), Request: req}, nil
	}
}

func TestRegisterFontRegistersData(t *testing.T) {
	fsys := fstest.MapFS{"App.tsx": {Data: []byte(registerFontSource("https://example.com/font.ttf"))}}
	app := nsgotest.Start(t, tsx.WithFetcher(compiler.App(fsys, "App.tsx"), fontFetcher(gomedium.TTF)))
	app.WaitUntil(5*time.Second, func() bool { return app.Find("id:out").Text != "" })
	if got := app.Find("id:out").Text; got != "family=Go Medium" {
		t.Errorf("registerFont gave %q, want the font's family", got)
	}
}

func TestRegisterFontRegistersWOFF2(t *testing.T) {
	woff2, err := os.ReadFile("../../internal/woff/testdata/Pacifico-Regular.woff2")
	if err != nil {
		t.Fatal(err)
	}
	fsys := fstest.MapFS{"App.tsx": {Data: []byte(registerFontSource("https://example.com/font.woff2"))}}
	app := nsgotest.Start(t, tsx.WithFetcher(compiler.App(fsys, "App.tsx"), fontFetcher(woff2)))
	app.WaitUntil(5*time.Second, func() bool { return app.Find("id:out").Text != "" })
	if got := app.Find("id:out").Text; got != "family=Pacifico" {
		t.Errorf("registerFont gave %q, want the WOFF2 font's family", got)
	}
}

func TestRegisterFontRejectsDataThatIsNoFont(t *testing.T) {
	app := run(t, `import { registerFont, mount, signal, Text } from "nsgo";
function App() {
	const out = signal("");
	registerFont(new Uint8Array([1, 2, 3])).then(
		(font) => out.set("family=" + font.family),
		(e) => out.set([e.name, e.message.slice(0, 12)].join("|")),
	);
	return <Text testID="out">{out}</Text>;
}
mount(App);`)
	app.WaitUntil(2*time.Second, func() bool { return app.Find("id:out").Text != "" })
	if got := app.Find("id:out").Text; got != "Error|registerFont" {
		t.Errorf("registerFont gave %q, want an Error from registerFont", got)
	}
}

func TestRegisterFontRefusesNetworkWithoutCapability(t *testing.T) {
	p := verified(t, `import { registerFont, mount, signal, Text } from "nsgo";
function App() {
	const out = signal("");
	registerFont("https://evil.example.com/Brand.woff2").then(
		() => out.set("registered"),
		(e) => out.set([e.name, e.code, e.permission, e.resource].join("|")),
	);
	return <Text testID="out">{out}</Text>;
}
mount(App);`, nsgopkg.Capabilities{})
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node { return tsx.View{Package: p} })
	app.WaitUntil(2*time.Second, func() bool { return app.Find("id:out").Text != "" })
	want := "Error|ERR_ACCESS_DENIED|network|https://evil.example.com/Brand.woff2"
	if got := app.Find("id:out").Text; got != want {
		t.Errorf("registerFont gave %q, want %q", got, want)
	}
}

func TestRegisterFontLoadsNetworkUrlWithCapability(t *testing.T) {
	woff2, err := os.ReadFile("../../internal/woff/testdata/Pacifico-Regular.woff2")
	if err != nil {
		t.Fatal(err)
	}
	p := verified(t, `import { registerFont, mount, signal, Text } from "nsgo";
function App() {
	const out = signal("");
	registerFont("https://api.example.com/Brand.woff2").then(
		(font) => out.set("family=" + font.family),
		(e) => out.set("error=" + [e.name, e.message].join("|")),
	);
	return <Text testID="out">{out}</Text>;
}
mount(App);`, nsgopkg.Capabilities{Network: &nsgopkg.Network{Hosts: []string{"api.example.com"}}})
	app := nsgotest.Start(t, tsx.WithFetcher(func(cx *core.Scope) core.Node {
		return tsx.View{Package: p}
	}, fontFetcher(woff2)))
	app.WaitUntil(5*time.Second, func() bool { return app.Find("id:out").Text != "" })
	if got := app.Find("id:out").Text; got != "family=Pacifico" {
		t.Errorf("registerFont gave %q, want the font's family", got)
	}
}
