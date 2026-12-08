package tsx_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-tsx/pkg/nsgopkg"
	"github.com/nsgo-dev/nsgo-tsx/pkg/tsx"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

type webCapsAccess struct {
	c *nsgopkg.Capabilities
}

func (a webCapsAccess) Allows(req core.AccessRequest) bool {
	return a.c.Allows(req.Permission, req.Resource, req.Method)
}

func (a webCapsAccess) WebHosts() []string { return a.c.WebHosts() }

// TestSandboxWebViewNavigationPolicyAndRefMethods verifies that a sandboxed
// package's WebViews enforce webview capability host grants (rejecting
// ungranted hosts, Grant-narrowed hosts, and fs.read file:// URLs), preserve
// data:text/html and NoJavaScript configs, enforce Ref.Load grants, and forward
// WebView ref methods through the isolated web sandbox bridge.
func TestSandboxWebViewNavigationPolicyAndRefMethods(t *testing.T) {
	t.Run("InitialSourcesFSReadAndNoJS", func(t *testing.T) {
		p := verified(t, `import { mount, signal, Text, View, WebView } from "nsgo";
const errs = signal<string[]>([]);
const addErr = (tag: string) => (e: { message?: string }) => errs.set([...errs(), tag + ":" + (e.message || String(e))]);
const dataHTML = "data:text/html,<a href='https://evil.invalid/'>bad</a>";
mount(() => <View>
	<Text testID="errs">{() => errs().join("|")}</Text>
	<WebView testID="allowed" src="https://allowed.example/home" style={{ height: 40 }} onError={addErr("allowed")} />
	<WebView testID="denied" src="https://denied.example/" style={{ height: 40 }} onError={addErr("denied")} />
	<WebView testID="narrowed" src="https://extra.example/" style={{ height: 40 }} onError={addErr("narrowed")} />
	<WebView testID="fsfile" src="file:///tmp/secret.html" style={{ height: 40 }} onError={addErr("fsfile")} />
	<WebView testID="data" src={dataHTML} style={{ height: 40 }} onError={addErr("data")} />
	<WebView testID="html-ok-base" html="<p>ok</p>" baseUrl="https://allowed.example/base/" style={{ height: 40 }} />
	<WebView testID="html-bad-base" html="<p>bad</p>" baseUrl="https://denied.example/base/" style={{ height: 40 }} />
	<WebView testID="nojs" html="<a href='https://evil.invalid/'>bad</a>" javaScriptEnabled={false} style={{ height: 40 }} />
</View>);`, nsgopkg.Capabilities{
			WebView: &nsgopkg.WebView{Hosts: []string{"allowed.example", "*.sub.example", "extra.example"}},
			FS:      &nsgopkg.FS{Read: []string{"/tmp"}},
		})
		grant := &nsgopkg.Capabilities{
			WebView: &nsgopkg.WebView{Hosts: []string{"allowed.example", "*.sub.example"}},
			FS:      &nsgopkg.FS{Read: []string{"/tmp"}},
		}

		app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
			return tsx.View{Package: p, Grant: grant}
		})
		app.WaitFor("id:allowed", 10*time.Second)
		app.WaitUntil(10*time.Second, func() bool {
			got := app.Find("id:errs").Text
			return strings.Contains(got, "denied:") &&
				strings.Contains(got, "narrowed:") &&
				strings.Contains(got, "fsfile:")
		})

		gotErrs := app.Find("id:errs").Text
		if strings.Contains(gotErrs, "allowed:") || strings.Contains(gotErrs, "data:") {
			t.Fatalf("unexpected error for allowed or data:text/html source: %q", gotErrs)
		}

		allowed := app.Find("id:allowed").Web
		if !allowed.Restricted || allowed.Hosts != "allowed.example *.sub.example" {
			t.Fatalf("allowed WebConfig = restricted:%v hosts:%q", allowed.Restricted, allowed.Hosts)
		}
		if allowed.Source.Src != "https://allowed.example/home" {
			t.Fatalf("allowed src = %q", allowed.Source.Src)
		}
		if !allowed.Navigable("https://allowed.example/p") ||
			!allowed.Navigable("https://a.sub.example/p") ||
			allowed.Navigable("https://extra.example/") ||
			allowed.Navigable("https://denied.example/") ||
			allowed.Navigable("file:///tmp/secret.html") {
			t.Fatalf("unexpected Navigable decisions for hosts %q", allowed.Hosts)
		}
		if !allowed.SourceNavigable("data:text/html,<p>hi</p>") ||
			allowed.SourceNavigable("https://denied.example/") ||
			allowed.SourceNavigable("file:///tmp/secret.html") {
			t.Fatalf("unexpected SourceNavigable decisions for hosts %q", allowed.Hosts)
		}
		if ev := allowed.OpenWindowEvent(core.WebWindowRequest{URL: "https://denied.example/pop"}); ev.Kind != nsgotest.EventError {
			t.Fatalf("disallowed OpenWindowEvent kind = %v, want EventError", ev.Kind)
		}
		if ev := allowed.OpenWindowEvent(core.WebWindowRequest{URL: "https://a.sub.example/pop"}); ev.Kind == nsgotest.EventError {
			t.Fatalf("allowed OpenWindowEvent unexpectedly failed: %+v", ev)
		}

		for _, id := range []string{"denied", "narrowed", "fsfile"} {
			if src := app.Find("id:" + id).Web.Source.Src; src != "about:blank" {
				t.Fatalf("%s src = %q, want about:blank", id, src)
			}
		}
		if got := app.Find("id:data").Web.Source.Src; !strings.HasPrefix(got, "data:text/html,") {
			t.Fatalf("data:text/html src = %q", got)
		}
		if got := app.Find("id:html-ok-base").Web.Source.BaseURL; got != "https://allowed.example/base/" {
			t.Fatalf("allowed baseUrl = %q", got)
		}
		if got := app.Find("id:html-bad-base").Web.Source.BaseURL; got != "" {
			t.Fatalf("disallowed baseUrl = %q, want empty", got)
		}
		if nojs := app.Find("id:nojs").Web; !nojs.Restricted || !nojs.NoJavaScript {
			t.Fatalf("nojs WebConfig = restricted:%v noJS:%v, want true/true", nojs.Restricted, nojs.NoJavaScript)
		}
	})

	t.Run("RefLoadGrantsAndFSReadRejection", func(t *testing.T) {
		var ref core.Ref
		var errs []*core.WebError
		caps := &nsgopkg.Capabilities{
			WebView: &nsgopkg.WebView{Hosts: []string{"allowed.example"}},
			FS:      &nsgopkg.FS{Read: []string{"/tmp"}},
		}
		app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
			cx.ProvideAccess(webCapsAccess{caps})
			return core.WebView{
				TestID: "web",
				Ref:    &ref,
				Source: core.WebHTML("<p>base</p>", ""),
				Style:  core.Style{Height: core.Pt(50)},
				OnError: func(err error) {
					if we, ok := errors.AsType[*core.WebError](err); ok {
						errs = append(errs, we)
					}
				},
			}
		})
		app.WaitFor("id:web", 10*time.Second)

		app.Post(func() {
			ref.Load(core.WebSrc("https://denied.example/ref"))
			ref.Load(core.WebSrc("file:///tmp/secret.html"))
		})
		app.WaitUntil(10*time.Second, func() bool { return len(errs) >= 2 })

		var sawDenied, sawFile bool
		for _, we := range errs {
			if we.URL == "https://denied.example/ref" {
				sawDenied = true
			}
			if we.URL == "file:///tmp/secret.html" {
				sawFile = true
			}
		}
		if !sawDenied || !sawFile {
			t.Fatalf("Ref.Load errors = %+v, want denied host and file:// refusals", errs)
		}

		// Allowed host and data:text/html via Ref.Load produce no refusal errors.
		before := len(errs)
		app.Post(func() {
			ref.Load(core.WebSrc("https://allowed.example/next"))
			ref.Load(core.WebSrc("data:text/html,<p>ok</p>"))
		})
		app.Settle()
		if len(errs) != before {
			t.Fatalf("allowed Ref.Load reported unexpected errors: %+v", errs[before:])
		}
	})

	t.Run("IsolatedWebViewRefMethodsForward", func(t *testing.T) {
		p := verified(t, `import { mount, signal, Text, View, WebView } from "nsgo";
const status = signal("init");
let web: any = null;
mount(() => <View>
	<Text testID="status">{status}</Text>
	<WebView testID="web" ref={(el) => {
		web = el;
		if (web) {
			web.injectJavaScript("1+1");
			web.postMessage("ping");
			web.reload();
			web.goBack();
			web.goForward();
			web.stopLoading();
			status.set("ok");
		}
	}} html="<p>hi</p>" style={{ height: 40 }} />
</View>);`, nsgopkg.Capabilities{WebView: &nsgopkg.WebView{Hosts: []string{"allowed.example"}}})

		app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
			return tsx.View{Package: p}
		})
		app.WaitUntil(10*time.Second, func() bool {
			return app.Exists("id:status") && app.Find("id:status").Text == "ok"
		})
	})
}
