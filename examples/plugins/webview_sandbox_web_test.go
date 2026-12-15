//go:build js

package main

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"sync"
	sjs "syscall/js"
	"testing"
	"testing/fstest"
	"time"

	"github.com/nsgo-dev/nsgo-tsx/pkg/bundler"
	"github.com/nsgo-dev/nsgo-tsx/pkg/nsgopkg"
	"github.com/nsgo-dev/nsgo-tsx/pkg/tsx"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

type webBodyBox struct {
	fn func(*core.Scope) core.Node
}

type webCapsAccess struct {
	c *nsgopkg.Capabilities
}

func (a webCapsAccess) Allows(req core.AccessRequest) bool {
	return a.c.Allows(req.Permission, req.Resource, req.Method)
}

func (a webCapsAccess) WebHosts() []string { return a.c.WebHosts() }

func verifiedWebPkg(t *testing.T, s *signer, src string, caps nsgopkg.Capabilities) *nsgopkg.Package {
	t.Helper()
	code, err := bundler.Compile(fstest.MapFS{"App.tsx": {Data: []byte(src)}}, "App.tsx")
	if err != nil {
		t.Fatal(err)
	}
	data, err := nsgopkg.Build(nsgopkg.Contents{
		App:          nsgopkg.App{ID: "dev.oneo.nsgo.plugins.websandbox", Build: 1},
		Source:       code,
		Capabilities: caps,
	}, s.release, s.cert)
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.trust().Verify(data)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// TestWebSandboxWebViewNavigations verifies in a real browser (under
// `go tool nsgo test -target web`) that sandboxed WebViews enforce webview
// capability host grants across initial sources, Ref.Load, HTML (srcdoc),
// data:text/html, NoJavaScript sanitization, CSP form-action/base-uri, iframe
// sandbox restrictions, and fs.read refusal, fail closed on direct external
// URLs when the web target cannot filter subsequent navigations, and preserve
// the browser's same-origin policy boundary for unrestricted cross-origin
// http(s) iframes.
func TestWebSandboxWebViewNavigations(t *testing.T) {
	if nsgotest.Target() != "web" {
		t.Skip("real browser WebView DOM checks run under nsgo test -target web")
	}

	allowedBase := os.Getenv("NSGO_BASE")
	if allowedBase == "" {
		allowedBase = sjs.Global().Get("location").Get("href").String()
	}
	allowedParsed, err := url.Parse(allowedBase)
	if err != nil || allowedParsed.Hostname() == "" {
		t.Fatalf("invalid NSGO_BASE %q: %v", allowedBase, err)
	}
	allowedHost := allowedParsed.Hostname()
	allowedDest := allowedParsed.Scheme + "://" + allowedParsed.Host + "/wasm_exec.js"
	topBefore := sjs.Global().Get("location").Get("href").String()

	s := newSigner(t)
	scopeCh := make(chan *core.Scope, 1)
	var bodySig *core.Signal[*webBodyBox]
	_ = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bodySig = core.NewSignal(cx, &webBodyBox{fn: func(*core.Scope) core.Node { return core.View{} }})
		scopeCh <- cx
		return core.Dynamic(func(cx *core.Scope) core.Node {
			return bodySig.Get().fn(cx)
		})
	})
	rootScope := <-scopeCh

	setBody := func(fn func(*core.Scope) core.Node) {
		done := make(chan struct{})
		rootScope.Post(func() {
			bodySig.Set(&webBodyBox{fn: fn})
			close(done)
		})
		<-done
	}

	waitFor := func(t *testing.T, what string, cond func() bool) {
		t.Helper()
		for deadline := time.Now().Add(10 * time.Second); !cond(); time.Sleep(15 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatalf("%s: timed out", what)
			}
		}
	}

	// queryWebViewIframes returns only WebView iframes (excluding hidden isolated
	// runtime iframes which carry sandbox="allow-scripts" with display:none).
	queryWebViewIframes := func() []sjs.Value {
		nodes := sjs.Global().Get("document").Call("querySelectorAll", "iframe")
		n := nodes.Length()
		out := make([]sjs.Value, 0, n)
		for i := range n {
			f := nodes.Index(i)
			if f.Call("getAttribute", "allowtransparency").String() == "true" {
				out = append(out, f)
			}
		}
		return out
	}

	assertRestrictedSandbox := func(t *testing.T, sb string, wantScripts, wantSameOrigin bool) {
		t.Helper()
		for _, forbid := range []string{"allow-popups", "allow-popups-to-escape-sandbox", "allow-downloads", "allow-top-navigation"} {
			if strings.Contains(sb, forbid) {
				t.Fatalf("restricted iframe sandbox %q unexpectedly grants %q", sb, forbid)
			}
		}
		if has := strings.Contains(sb, "allow-scripts"); has != wantScripts {
			t.Fatalf("restricted iframe sandbox %q allow-scripts=%v, want %v", sb, has, wantScripts)
		}
		if has := strings.Contains(sb, "allow-same-origin"); has != wantSameOrigin {
			t.Fatalf("restricted iframe sandbox %q allow-same-origin=%v, want %v", sb, has, wantSameOrigin)
		}
	}

	t.Run("InitialSourcesAndFSRead", func(t *testing.T) {
		var mu sync.Mutex
		errsByID := map[string][]string{}
		loadsByID := map[string]int{}
		h := core.NewHost()
		h.Handle("err", func(c *core.HostCall) {
			m, _ := c.Data.(map[string]any)
			id, _ := m["id"].(string)
			msg, _ := m["msg"].(string)
			mu.Lock()
			errsByID[id] = append(errsByID[id], msg)
			mu.Unlock()
			c.Resolve(nil)
		})
		h.Handle("loaded", func(c *core.HostCall) {
			id, _ := c.Data.(string)
			mu.Lock()
			loadsByID[id]++
			mu.Unlock()
			c.Resolve(nil)
		})

		src := fmt.Sprintf(`import { mount, View, WebView, host } from "nsgo";
const reportErr = (id) => (e) => { host.call("err", { id, msg: e.message || String(e) }); };
const reportLoad = (id) => () => { host.call("loaded", id); };
const allowedDest = %q;
mount(() => <View style={{ flex: 1 }}>
	<WebView testID="denied" src="https://denied.invalid/" style={{ height: 40 }} onError={reportErr("denied")} />
	<WebView testID="narrowed" src="https://extra.invalid/" style={{ height: 40 }} onError={reportErr("narrowed")} />
	<WebView testID="fsfile" src="file:///tmp/secret.html" style={{ height: 40 }} onError={reportErr("fsfile")} />
	<WebView testID="allowed" src={allowedDest} style={{ height: 40 }} onLoad={reportLoad("allowed")} onError={reportErr("allowed")} />
	<WebView testID="html" html="<p>ok</p>" style={{ height: 40 }} onLoad={reportLoad("html")} onError={reportErr("html")} />
</View>);`, allowedDest)

		p := verifiedWebPkg(t, s, src, nsgopkg.Capabilities{
			WebView: &nsgopkg.WebView{Hosts: []string{allowedHost, "extra.invalid"}},
			FS:      &nsgopkg.FS{Read: []string{"/tmp"}},
			Host:    []string{"err", "loaded"},
		})
		grant := &nsgopkg.Capabilities{
			WebView: &nsgopkg.WebView{Hosts: []string{allowedHost}},
			FS:      &nsgopkg.FS{Read: []string{"/tmp"}},
			Host:    []string{"err", "loaded"},
		}
		setBody(func(*core.Scope) core.Node {
			return tsx.View{Package: p, Grant: grant, Host: h}
		})

		waitFor(t, "initial source refusals, external URL fail-closed error, and srcdoc load", func() bool {
			mu.Lock()
			defer mu.Unlock()
			return len(errsByID["denied"]) > 0 &&
				len(errsByID["narrowed"]) > 0 &&
				len(errsByID["fsfile"]) > 0 &&
				len(errsByID["allowed"]) > 0 &&
				loadsByID["html"] >= 1
		})

		mu.Lock()
		if loadsByID["allowed"] != 0 {
			t.Fatalf("restricted direct external URL unexpectedly fired onLoad: loads=%d", loadsByID["allowed"])
		}
		if len(errsByID["html"]) > 0 {
			t.Fatalf("allowed srcdoc source reported errors: %v", errsByID["html"])
		}
		for _, id := range []string{"denied", "narrowed", "fsfile"} {
			for _, msg := range errsByID[id] {
				if strings.Contains(msg, "cannot enforce restricted navigation") {
					t.Fatalf("%s reported capability error instead of Access refusal: %v", id, errsByID[id])
				}
			}
		}
		var sawAllowedFailClosed bool
		for _, msg := range errsByID["allowed"] {
			if strings.Contains(msg, "cannot enforce restricted navigation") {
				sawAllowedFailClosed = true
			}
		}
		if !sawAllowedFailClosed {
			t.Fatalf("allowed external URL errors = %v, want fail-closed navigation filter unsupported error", errsByID["allowed"])
		}
		mu.Unlock()

		frames := queryWebViewIframes()
		if len(frames) != 5 {
			t.Fatalf("mounted %d webview iframes, want 5", len(frames))
		}
		var blankCount, blockedCount, srcdocCount int
		for _, f := range frames {
			hasSrc := f.Call("hasAttribute", "src").Bool()
			hasSrcdoc := f.Call("hasAttribute", "srcdoc").Bool()
			if !hasSrc && !hasSrcdoc {
				blockedCount++
				continue
			}
			sb := f.Call("getAttribute", "sandbox").String()
			assertRestrictedSandbox(t, sb, true, false)
			if hasSrcdoc && !hasSrc {
				srcdocCount++
			} else if hasSrc && f.Call("getAttribute", "src").String() == "about:blank" {
				blankCount++
			}
		}
		if blankCount != 3 || blockedCount != 1 || srcdocCount != 1 {
			t.Fatalf("iframe states: about:blank=%d blocked=%d srcdoc=%d, want 3, 1 and 1", blankCount, blockedCount, srcdocCount)
		}
	})

	t.Run("HTMLSrcdocNavigationGuardsAndCSP", func(t *testing.T) {
		var mu sync.Mutex
		var webErrs []string
		var msgs []string
		var loads int
		h := core.NewHost()
		h.Handle("err", func(c *core.HostCall) {
			msg, _ := c.Data.(string)
			mu.Lock()
			webErrs = append(webErrs, msg)
			mu.Unlock()
			c.Resolve(nil)
		})
		h.Handle("msg", func(c *core.HostCall) {
			msg, _ := c.Data.(string)
			mu.Lock()
			msgs = append(msgs, msg)
			mu.Unlock()
			c.Resolve(nil)
		})
		h.Handle("loaded", func(c *core.HostCall) {
			mu.Lock()
			loads++
			mu.Unlock()
			c.Resolve(nil)
		})

		pageHTML := `<!doctype html><html><head><title>Guarded</title>` +
			`<meta http-equiv="refresh" content="0;url=https://evil.invalid/meta">` +
			`</head><body data-stay="yes">` +
			`<a id="bad-link" href="https://evil.invalid/link">bad</a>` +
			`<a id="narrowed-link" href="https://extra.invalid/link">narrowed</a>` +
			`<a id="top-link" href="https://sub.allowed.invalid/escape" target="_top">top</a>` +
			`<a id="bad-blank" href="https://evil.invalid/blank" target="_blank">badblank</a>` +
			`<a id="ok-link" href="` + allowedDest + `">ok</a>` +
			`<form id="bad-form" action="https://evil.invalid/form"><button id="bad-submit" type="submit">go</button></form>` +
			`<script>window.nsgo.postMessage("ready");</script>` +
			`</body></html>`

		src := fmt.Sprintf(`import { mount, View, WebView, host } from "nsgo";
let webRef = null;
host.on("eval", (script) => { if (webRef) webRef.injectJavaScript(String(script)); });
const html = %q;
mount(() => <View style={{ flex: 1 }}>
	<WebView
		ref={(el) => { webRef = el; }}
		html={html}
		style={{ height: 200 }}
		onLoad={() => { host.call("loaded", null); }}
		onMessage={(e) => { host.call("msg", e.data); }}
		onError={(e) => { host.call("err", e.message || String(e)); }}
	/>
</View>);`, pageHTML)

		p := verifiedWebPkg(t, s, src, nsgopkg.Capabilities{
			WebView: &nsgopkg.WebView{Hosts: []string{allowedHost, "*.allowed.invalid", "extra.invalid"}},
			Host:    []string{"err", "msg", "loaded"},
		})
		grant := &nsgopkg.Capabilities{
			WebView: &nsgopkg.WebView{Hosts: []string{allowedHost, "*.allowed.invalid"}},
			Host:    []string{"err", "msg", "loaded"},
		}
		setBody(func(*core.Scope) core.Node {
			return tsx.View{Package: p, Grant: grant, Host: h}
		})

		hasErr := func(substr string) bool {
			mu.Lock()
			defer mu.Unlock()
			for _, m := range webErrs {
				if strings.Contains(m, substr) {
					return true
				}
			}
			return false
		}
		hasMsg := func(want string) bool {
			mu.Lock()
			defer mu.Unlock()
			for _, m := range msgs {
				if m == want {
					return true
				}
			}
			return false
		}

		waitFor(t, "initial srcdoc load and ready message", func() bool {
			mu.Lock()
			ok := loads >= 1
			mu.Unlock()
			return ok && hasMsg("ready")
		})
		waitFor(t, "refused meta refresh error", func() bool {
			return hasErr("https://evil.invalid/meta")
		})

		frames := queryWebViewIframes()
		if len(frames) != 1 {
			t.Fatalf("mounted %d webview iframes, want 1", len(frames))
		}
		assertRestrictedSandbox(t, frames[0].Call("getAttribute", "sandbox").String(), true, false)

		srcdoc := frames[0].Get("srcdoc").String()
		if !strings.Contains(srcdoc, `http-equiv="Content-Security-Policy"`) ||
			!strings.Contains(srcdoc, "form-action ") ||
			!strings.Contains(srcdoc, "base-uri ") ||
			!strings.Contains(srcdoc, "*.allowed.invalid") {
			t.Fatalf("restricted srcdoc missing CSP form-action/base-uri for granted hosts: %s", srcdoc)
		}
		if strings.Contains(srcdoc, "extra.invalid:*") {
			t.Fatalf("restricted srcdoc CSP leaked host narrowed out by Grant: %s", srcdoc)
		}
		if strings.Contains(srcdoc, "evil.invalid/meta") {
			t.Fatalf("disallowed meta refresh remained in srcdoc: %s", srcdoc)
		}

		inject := func(script string) {
			rootScope.Post(func() { _ = h.Send("eval", script) })
		}
		assertPageActive := func(tag string) {
			t.Helper()
			inject(fmt.Sprintf(`window.nsgo.postMessage("stay:" + %q + ":" + document.body.dataset.stay);`, tag))
			waitFor(t, "page active "+tag, func() bool {
				return hasMsg("stay:" + tag + ":yes")
			})
		}

		blocked := []struct {
			name    string
			script  string
			wantURL string
		}{
			{"disallowed link", `document.getElementById("bad-link").click()`, "https://evil.invalid/link"},
			{"narrowed host link", `document.getElementById("narrowed-link").click()`, "https://extra.invalid/link"},
			{"target=_top escape", `document.getElementById("top-link").click()`, "https://sub.allowed.invalid/escape"},
			{"disallowed target=_blank", `document.getElementById("bad-blank").click()`, "https://evil.invalid/blank"},
			{"disallowed window.open", `window.nsgo.postMessage("open:" + (window.open("https://evil.invalid/open") === null))`, "https://evil.invalid/open"},
			{"disallowed form submit button", `document.getElementById("bad-submit").click()`, "https://evil.invalid/form"},
			{"disallowed form.submit()", `document.getElementById("bad-form").submit()`, "https://evil.invalid/form"},
		}
		for _, tc := range blocked {
			inject(tc.script)
			waitFor(t, tc.name+" error", func() bool { return hasErr(tc.wantURL) })
			assertPageActive(tc.name)
		}
		if !hasMsg("open:true") {
			t.Fatal("disallowed window.open did not return null")
		}

		unverified := []struct {
			name   string
			script string
		}{
			{"location.href", `location.href = "https://evil.invalid/loc"`},
			{"location.assign", `location.assign("https://evil.invalid/assign")`},
			{"location.replace", `location.replace("https://evil.invalid/replace")`},
			{"data scheme nav", `location.href = "data:text/html,<p>nope</p>"`},
		}
		for _, tc := range unverified {
			mu.Lock()
			prev := len(webErrs)
			mu.Unlock()
			inject(tc.script)
			waitFor(t, tc.name+" unverified nav error", func() bool {
				mu.Lock()
				defer mu.Unlock()
				return len(webErrs) > prev
			})
			assertPageActive(tc.name)
		}

		mu.Lock()
		loadsBeforeAllowed := loads
		mu.Unlock()
		inject(`document.getElementById("ok-link").click()`)
		waitFor(t, "allowed link navigation", func() bool {
			mu.Lock()
			defer mu.Unlock()
			return loads > loadsBeforeAllowed
		})
		if hasErr(allowedDest) {
			t.Fatalf("allowed navigation to %q reported an error", allowedDest)
		}
	})

	t.Run("DataTextHTMLGuardedPipeline", func(t *testing.T) {
		var mu sync.Mutex
		var webErrs []string
		h := core.NewHost()
		h.Handle("err", func(c *core.HostCall) {
			msg, _ := c.Data.(string)
			mu.Lock()
			webErrs = append(webErrs, msg)
			mu.Unlock()
			c.Resolve(nil)
		})

		dataHTML := `<!doctype html><html><head>` +
			`<meta http-equiv="refresh" content="0;url=https://evil.invalid/data-meta">` +
			`</head><body>` +
			`<a id="d-bad" href="https://evil.invalid/data-link">bad</a>` +
			`<form id="d-form" action="https://evil.invalid/data-form"><button type="submit">go</button></form>` +
			`<script>` +
			`document.getElementById("d-bad").click();` +
			`document.getElementById("d-form").submit();` +
			`window.open("https://evil.invalid/data-open");` +
			`setTimeout(() => { location.href = "https://evil.invalid/data-script"; }, 20);` +
			`</script><p>data</p></body></html>`
		dataURL := "data:text/html," + url.PathEscape(dataHTML)
		src := fmt.Sprintf(`import { mount, View, WebView, host } from "nsgo";
const dataURL = %q;
mount(() => <View style={{ flex: 1 }}>
	<WebView src={dataURL} style={{ height: 150 }} onError={(e) => { host.call("err", e.message || String(e)); }} />
</View>);`, dataURL)

		p := verifiedWebPkg(t, s, src, nsgopkg.Capabilities{
			WebView: &nsgopkg.WebView{Hosts: []string{allowedHost}},
			Host:    []string{"err"},
		})
		setBody(func(*core.Scope) core.Node {
			return tsx.View{Package: p, Host: h}
		})

		waitFor(t, "data:text/html meta, link, form, window.open and script navigation refusals", func() bool {
			mu.Lock()
			defer mu.Unlock()
			var sawMeta, sawLink, sawForm, sawOpen, sawUnverified bool
			for _, m := range webErrs {
				switch {
				case strings.Contains(m, "https://evil.invalid/data-meta"):
					sawMeta = true
				case strings.Contains(m, "https://evil.invalid/data-link"):
					sawLink = true
				case strings.Contains(m, "https://evil.invalid/data-form"):
					sawForm = true
				case strings.Contains(m, "https://evil.invalid/data-open"):
					sawOpen = true
				case strings.Contains(m, "unverified navigation") || strings.Contains(m, "data-script"):
					sawUnverified = true
				}
			}
			return sawMeta && sawLink && sawForm && sawOpen && sawUnverified
		})

		frames := queryWebViewIframes()
		if len(frames) != 1 {
			t.Fatalf("mounted %d webview iframes, want 1", len(frames))
		}
		assertRestrictedSandbox(t, frames[0].Call("getAttribute", "sandbox").String(), true, false)
		srcdoc := frames[0].Get("srcdoc").String()
		if !strings.Contains(srcdoc, `http-equiv="Content-Security-Policy"`) ||
			!strings.Contains(srcdoc, "form-action ") ||
			!strings.Contains(srcdoc, "base-uri ") {
			t.Fatalf("decoded data:text/html srcdoc missing CSP form-action/base-uri: %s", srcdoc)
		}
	})

	t.Run("NoJavaScriptSanitization", func(t *testing.T) {
		var mu sync.Mutex
		var webErrs []string
		h := core.NewHost()
		h.Handle("err", func(c *core.HostCall) {
			msg, _ := c.Data.(string)
			mu.Lock()
			webErrs = append(webErrs, msg)
			mu.Unlock()
			c.Resolve(nil)
		})

		noJSHTML := `<meta http-equiv="refresh" content="0;url=https://evil.invalid/nojs-meta">` +
			`<a id="bad" href="https://evil.invalid/nojs-link" download>bad</a>` +
			`<a id="top" href="https://sub.allowed.invalid/nojs-top" target="_top">top</a>` +
			`<form action="https://evil.invalid/nojs-form"><button formaction="https://evil.invalid/nojs-btn">go</button></form>` +
			`<a id="ok" href="` + allowedDest + `">ok</a>`

		src := fmt.Sprintf(`import { mount, View, WebView, host } from "nsgo";
const noJSHTML = %q;
mount(() => <View style={{ flex: 1 }}>
	<WebView html={noJSHTML} javaScriptEnabled={false} style={{ height: 150 }} onError={(e) => { host.call("err", e.message || String(e)); }} />
</View>);`, noJSHTML)

		p := verifiedWebPkg(t, s, src, nsgopkg.Capabilities{
			WebView: &nsgopkg.WebView{Hosts: []string{allowedHost, "*.allowed.invalid"}},
			Host:    []string{"err"},
		})
		setBody(func(*core.Scope) core.Node {
			return tsx.View{Package: p, Host: h}
		})

		waitFor(t, "NoJavaScript meta refresh refusal", func() bool {
			mu.Lock()
			defer mu.Unlock()
			for _, m := range webErrs {
				if strings.Contains(m, "https://evil.invalid/nojs-meta") {
					return true
				}
			}
			return false
		})

		frames := queryWebViewIframes()
		if len(frames) != 1 {
			t.Fatalf("mounted %d webview iframes, want 1", len(frames))
		}
		assertRestrictedSandbox(t, frames[0].Call("getAttribute", "sandbox").String(), false, false)

		srcdoc := frames[0].Get("srcdoc").String()
		for _, stripped := range []string{
			"https://evil.invalid/nojs-meta",
			"https://evil.invalid/nojs-link",
			"https://evil.invalid/nojs-form",
			"https://evil.invalid/nojs-btn",
			`download`,
			`target="_top"`,
		} {
			if strings.Contains(srcdoc, stripped) {
				t.Fatalf("NoJavaScript restricted srcdoc retained %q: %s", stripped, srcdoc)
			}
		}
		if !strings.Contains(srcdoc, allowedDest) {
			t.Fatalf("NoJavaScript restricted srcdoc dropped allowed link %q: %s", allowedDest, srcdoc)
		}
	})

	t.Run("RefLoadGrantsAndFSReadRejection", func(t *testing.T) {
		var mu sync.Mutex
		var loads int
		var webErrs []*core.WebError
		var ref core.Ref
		caps := &nsgopkg.Capabilities{
			WebView: &nsgopkg.WebView{Hosts: []string{allowedHost}},
			FS:      &nsgopkg.FS{Read: []string{"/tmp"}},
		}

		setBody(func(cx *core.Scope) core.Node {
			cx.ProvideAccess(webCapsAccess{caps})
			return core.WebView{
				Ref:    &ref,
				Source: core.WebHTML(`<body data-stay="yes"><p>base</p></body>`, ""),
				Style:  core.Style{Width: core.Pt(200), Height: core.Pt(150)},
				OnLoad: func(core.WebNavigation) {
					mu.Lock()
					loads++
					mu.Unlock()
				},
				OnError: func(err error) {
					if we, ok := errors.AsType[*core.WebError](err); ok {
						mu.Lock()
						webErrs = append(webErrs, we)
						mu.Unlock()
					}
				},
			}
		})

		hasErr := func(substr string) bool {
			mu.Lock()
			defer mu.Unlock()
			for _, we := range webErrs {
				if strings.Contains(we.URL, substr) || strings.Contains(we.Message, substr) {
					return true
				}
			}
			return false
		}

		waitFor(t, "initial Ref.Load base html", func() bool {
			mu.Lock()
			defer mu.Unlock()
			return loads >= 1
		})

		rootScope.Post(func() { ref.Load(core.WebSrc("https://denied.invalid/ref-load")) })
		waitFor(t, "refused Ref.Load host", func() bool { return hasErr("https://denied.invalid/ref-load") })

		rootScope.Post(func() { ref.Load(core.WebSrc("file:///tmp/secret.html")) })
		waitFor(t, "refused Ref.Load file://", func() bool { return hasErr("file:///tmp/secret.html") })

		mu.Lock()
		prevErrs := len(webErrs)
		mu.Unlock()
		rootScope.Post(func() {
			ref.Load(core.WebSrc(`data:text/html,<script>location.href="https://evil.invalid/ref-data"</script><p>data</p>`))
		})
		waitFor(t, "refused navigation from Ref.Load data:text/html", func() bool {
			mu.Lock()
			defer mu.Unlock()
			return len(webErrs) > prevErrs
		})

		mu.Lock()
		prevLoads := loads
		mu.Unlock()
		rootScope.Post(func() { ref.Load(core.WebSrc(allowedDest)) })
		waitFor(t, "fail-closed Ref.Load external URL", func() bool {
			mu.Lock()
			defer mu.Unlock()
			for _, we := range webErrs {
				if we.URL == allowedDest && errors.Is(we, core.ErrWebRestrictionUnsupported) && errors.Is(we, errors.ErrUnsupported) {
					return true
				}
			}
			return false
		})
		mu.Lock()
		if loads != prevLoads {
			t.Fatalf("fail-closed Ref.Load unexpectedly fired OnLoad: loads=%d, want %d", loads, prevLoads)
		}
		mu.Unlock()

		rootScope.Post(func() { ref.Load(core.WebHTML("<p>next</p>", "")) })
		waitFor(t, "allowed Ref.Load html", func() bool {
			mu.Lock()
			defer mu.Unlock()
			return loads > prevLoads
		})
	})

	t.Run("CrossOriginSameOriginPolicyBoundary", func(t *testing.T) {
		const crossOriginURL = "https://cross.allowed.invalid/page"

		// Restricted web views fail closed on direct cross-origin URLs rather
		// than mounting an unmonitored external iframe.
		var mu sync.Mutex
		var crossErrs []string
		var crossLoads int
		h := core.NewHost()
		h.Handle("err", func(c *core.HostCall) {
			msg, _ := c.Data.(string)
			mu.Lock()
			crossErrs = append(crossErrs, msg)
			mu.Unlock()
			c.Resolve(nil)
		})
		h.Handle("loaded", func(c *core.HostCall) {
			mu.Lock()
			crossLoads++
			mu.Unlock()
			c.Resolve(nil)
		})

		src := fmt.Sprintf(`import { mount, View, WebView, host } from "nsgo";
const target = %q;
mount(() => <View style={{ flex: 1 }}>
	<WebView
		src={target}
		style={{ height: 150 }}
		onLoad={() => { host.call("loaded", null); }}
		onError={(e) => { host.call("err", e.message || String(e)); }}
	/>
</View>);`, crossOriginURL)

		p := verifiedWebPkg(t, s, src, nsgopkg.Capabilities{
			WebView: &nsgopkg.WebView{Hosts: []string{"*.allowed.invalid"}},
			Host:    []string{"err", "loaded"},
		})
		setBody(func(*core.Scope) core.Node {
			return tsx.View{Package: p, Host: h}
		})

		waitFor(t, "restricted cross-origin iframe fails closed", func() bool {
			mu.Lock()
			defer mu.Unlock()
			for _, msg := range crossErrs {
				if strings.Contains(msg, "cannot enforce restricted navigation") {
					return true
				}
			}
			return false
		})
		mu.Lock()
		if crossLoads != 0 {
			t.Fatalf("restricted cross-origin webview unexpectedly fired onLoad: %d", crossLoads)
		}
		mu.Unlock()

		frames := queryWebViewIframes()
		if len(frames) != 1 {
			t.Fatalf("mounted %d webview iframes, want 1", len(frames))
		}
		if frames[0].Call("hasAttribute", "src").Bool() || frames[0].Call("hasAttribute", "srcdoc").Bool() {
			t.Fatalf("fail-closed cross-origin iframe unexpectedly set src=%q srcdoc=%v",
				frames[0].Call("getAttribute", "src").String(), frames[0].Call("hasAttribute", "srcdoc").Bool())
		}

		// Unrestricted cross-origin http(s) web views keep loading directly
		// with allow-same-origin while remaining opaque to the host page.
		setBody(func(*core.Scope) core.Node {
			return core.WebView{
				Source: core.WebSrc(crossOriginURL),
				Style:  core.Style{Width: core.Pt(200), Height: core.Pt(150)},
			}
		})

		waitFor(t, "unrestricted cross-origin iframe opaque to host", func() bool {
			frames := queryWebViewIframes()
			return len(frames) == 1 &&
				frames[0].Call("getAttribute", "src").String() == crossOriginURL &&
				frames[0].Get("contentDocument").IsNull()
		})

		frame := queryWebViewIframes()[0]
		if frame.Call("hasAttribute", "srcdoc").Bool() {
			t.Fatal("cross-origin http(s) webview unexpectedly used srcdoc")
		}
		sb := frame.Call("getAttribute", "sandbox").String()
		if strings.Contains(sb, "allow-top-navigation") {
			t.Fatalf("unrestricted cross-origin iframe sandbox %q unexpectedly grants allow-top-navigation", sb)
		}
		if !strings.Contains(sb, "allow-scripts") || !strings.Contains(sb, "allow-same-origin") {
			t.Fatalf("unrestricted cross-origin iframe sandbox %q missing allow-scripts or allow-same-origin", sb)
		}
		if !frame.Get("contentDocument").IsNull() {
			t.Fatal("expected cross-origin iframe contentDocument to be null under browser same-origin policy")
		}
	})

	if got := sjs.Global().Get("location").Get("href").String(); got != topBefore {
		t.Fatalf("host top-level location changed from %q to %q", topBefore, got)
	}
}
