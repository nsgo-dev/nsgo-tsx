package nsgopkg_test

import (
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-tsx/pkg/nsgopkg"
)

// signed signs c with keys of its own and returns the package with a trust of its root.
func signed(t *testing.T, c nsgopkg.Contents) ([]byte, *nsgopkg.Trust, error) {
	t.Helper()
	root, err := nsgopkg.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	release, err := nsgopkg.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	cert, err := nsgopkg.Certify(root, release.Public().(ed25519.PublicKey), []string{"*"}, time.Now().Add(-time.Hour), time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	trust := nsgopkg.NewTrust()
	trust.AddRoot(root.Public().(ed25519.PublicKey))
	data, err := nsgopkg.Build(c, release, cert)
	return data, trust, err
}

func extension(host, api string) nsgopkg.Contents {
	return nsgopkg.Contents{App: nsgopkg.App{ID: "com.example.clock", Name: "Clock", Version: "1.0.0", Build: 1}, Source: "1",
		Extension: &nsgopkg.Extension{Host: host, API: api}}
}

func TestExtensionPackages(t *testing.T) {
	data, trust, err := signed(t, extension("com.example.app", "1.2"))
	if err != nil {
		t.Fatal(err)
	}
	p, err := trust.Verify(data)
	if err != nil {
		t.Fatal(err)
	}
	if p.Extension == nil || p.Extension.Host != "com.example.app" || p.Extension.API != "1.2" || len(p.Ignored) != 0 {
		t.Fatalf("the package's extension is %+v, ignoring %q", p.Extension, p.Ignored)
	}
	// A runtime refuses what the critical list names and it does not know, so one older than extensions refuses the package.
	i, j := slices.Index(data, '{'), strings.Index(string(data), `"critical":`)
	var header struct {
		Critical []string `json:"critical"`
	}
	if i < 0 || j < 0 {
		t.Fatal("no header in the package")
	}
	if err := json.NewDecoder(strings.NewReader(string(data[i:]))).Decode(&header); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(header.Critical, "extension") {
		t.Errorf("critical = %q, want the extension in it", header.Critical)
	}
	// An app's package keeps the list older runtimes know.
	app := extension("", "")
	app.Extension = nil
	if data, _, err = signed(t, app); err != nil || strings.Contains(string(data), `"extension"`) {
		t.Errorf("an app's package names an extension (%v)", err)
	}
	for _, c := range []struct {
		name   string
		change func(*nsgopkg.Contents)
	}{
		{"no host", func(c *nsgopkg.Contents) { c.Extension.Host = "" }},
		{"no API", func(c *nsgopkg.Contents) { c.Extension.API = "" }},
		{"a patch in the API", func(c *nsgopkg.Contents) { c.Extension.API = "1.2.3" }},
		{"a leading zero", func(c *nsgopkg.Contents) { c.Extension.API = "1.02" }},
		{"a file feed", func(c *nsgopkg.Contents) { c.Extension.Feed = "file:///feed.json" }},
		{"no build", func(c *nsgopkg.Contents) { c.App.Build = 0 }},
	} {
		contents := extension("com.example.app", "1.2")
		c.change(&contents)
		if _, _, err := signed(t, contents); !errors.Is(err, nsgopkg.ErrFormat) {
			t.Errorf("%s: %v, want ErrFormat", c.name, err)
		}
	}
}

func TestExtensionHostChecks(t *testing.T) {
	grant := &nsgopkg.Capabilities{Clipboard: true}
	for _, c := range []struct {
		name, host, api string
		caps            nsgopkg.Capabilities
		want            string
	}{
		{"the same API", "com.example.app", "1.2", nsgopkg.Capabilities{Clipboard: true}, ""},
		{"an older minor", "com.example.app", "1.0", nsgopkg.Capabilities{}, ""},
		{"a newer minor", "com.example.app", "1.3", nsgopkg.Capabilities{}, "API 1.3"},
		{"another major", "com.example.app", "2.0", nsgopkg.Capabilities{}, "API 2.0"},
		{"another host", "com.example.other", "1.2", nsgopkg.Capabilities{}, "com.example.other"},
		{"wider capabilities", "com.example.app", "1.2", nsgopkg.Capabilities{Clipboard: true, Biometrics: true}, "biometrics"},
	} {
		h := nsgopkg.ExtensionHost{App: "com.example.app", API: "1.2", Grant: grant}
		info := &nsgopkg.Info{App: nsgopkg.App{ID: "com.example.clock"}, Extension: &nsgopkg.Extension{Host: c.host, API: c.api}, Capabilities: c.caps}
		err := h.Check(info)
		if c.want == "" {
			if err != nil {
				t.Errorf("%s: %v", c.name, err)
			}
			continue
		}
		if !errors.Is(err, nsgopkg.ErrIncompatible) || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want ErrIncompatible naming %q", c.name, err, c.want)
		}
	}
	h := nsgopkg.ExtensionHost{App: "com.example.app", API: "1.2"}
	if err := h.Check(&nsgopkg.Info{App: nsgopkg.App{ID: "com.example.app"}}); !errors.Is(err, nsgopkg.ErrIncompatible) {
		t.Errorf("an app's package: %v", err)
	}
	// Without a grant, nothing is granted.
	if err := h.Check(&nsgopkg.Info{App: nsgopkg.App{ID: "a.b"}, Extension: &nsgopkg.Extension{Host: "com.example.app", API: "1.2"}, Capabilities: nsgopkg.Capabilities{Audio: true}}); !errors.Is(err, nsgopkg.ErrIncompatible) {
		t.Errorf("no grant: %v", err)
	}
}

func TestMissingCapabilities(t *testing.T) {
	parse := func(s string) *nsgopkg.Capabilities {
		c, _, err := nsgopkg.ParseCapabilities([]byte(s), true)
		if err != nil {
			t.Fatalf("%s: %v", s, err)
		}
		return &c
	}
	for _, c := range []struct {
		grant, want string
		missing     []string
	}{
		{`{}`, `{}`, nil},
		{`{"network":{"hosts":["*.example.com"]}}`, `{"network":{"hosts":["api.example.com","*.cdn.example.com"]}}`, nil},
		{`{"network":{"hosts":["*.example.com"]}}`, `{"network":{"hosts":["example.com"]}}`, []string{"network example.com"}},
		{`{"network":{"hosts":["api.example.com"]}}`, `{"network":{"hosts":["*.example.com"]}}`, []string{"network *.example.com"}},
		{`{"network":{"hosts":["example.com"]}}`, `{"network":{"http":[{"host":"example.com","methods":["GET"]}]}}`, nil},
		{`{"network":{"http":[{"host":"example.com","methods":["GET"],"pathPrefixes":["/v1/"]}]}}`, `{"network":{"http":[{"host":"example.com","methods":["GET"],"paths":["/v1/time"]}]}}`, nil},
		{`{"network":{"http":[{"host":"example.com","methods":["GET"]}]}}`, `{"network":{"http":[{"host":"example.com","methods":["GET","POST"]}]}}`, []string{"network example.com"}},
		{`{"network":{"http":[{"host":"example.com","pathPrefixes":["/v1/"]}]}}`, `{"network":{"http":[{"host":"example.com"}]}}`, []string{"network example.com"}},
		{`{"openUrl":{}}`, `{"openUrl":{"schemes":["https"]}}`, nil},
		{`{"openUrl":{"schemes":["https"]}}`, `{"openUrl":{}}`, []string{"openUrl"}},
		{`{"clipboard":true}`, `{"clipboard":true,"audio":true}`, []string{"audio"}},
		{`{"host":["notes.*"]}`, `{"host":["notes.add","files.read"]}`, []string{"host files.read"}},
	} {
		if got := parse(c.grant).Missing(parse(c.want)); !slices.Equal(got, c.missing) {
			t.Errorf("%s does not cover of %s: %q, want %q", c.grant, c.want, got, c.missing)
		}
	}
}
