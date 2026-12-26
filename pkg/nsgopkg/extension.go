package nsgopkg

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"path"
	"reflect"
	"slices"
	"strconv"
	"strings"
)

// ErrIncompatible is why an ExtensionHost refuses a package: it is no extension, or one of another app, of an API the host does not offer or with capabilities the host does not grant. An app's own packages are refused with it where they are extensions, which never run as an app.
var ErrIncompatible = errors.New("pkg: the extension does not fit its host")

// Extension says that a package is an extension of an app rather than an app: it runs only in that app, which gives it an API object. The header's critical list names it, so a runtime that does not know extensions refuses the package instead of running it as an app.
type Extension struct {
	// Host is the ID of the app it extends.
	Host string `json:"host"`
	// API is the version of the host's extension API it was built for, MAJOR.MINOR.
	API string `json:"api"`
	// Feed is the HTTP(S) URL of its own signed update manifest, when it has one.
	Feed string `json:"feed,omitempty"`
}

// extensionKey names the extension in the header and in its critical list.
const extensionKey = "extension"

var extensionFields = []string{"host", "api", "feed"}

// Check reports what is wrong with e as a signer writes it.
func (e *Extension) Check() error {
	if err := checkApp(App{ID: e.Host}); err != nil {
		return fmt.Errorf("an extension's host: %w", err)
	}
	if _, _, err := ParseAPI(e.API); err != nil {
		return err
	}
	if e.Feed != "" {
		u, err := url.Parse(e.Feed)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return fmt.Errorf("%w: an extension's feed %q must be an http or https URL", ErrFormat, e.Feed)
		}
	}
	return nil
}

// ParseAPI reads the version of an extension API, MAJOR.MINOR.
func ParseAPI(version string) (major, minor uint64, err error) {
	a, b, ok := strings.Cut(version, ".")
	number := func(s string) uint64 {
		n, err := strconv.ParseUint(s, 10, 64)
		// One spelling a version: no sign and no leading zeros.
		if err != nil || strconv.FormatUint(n, 10) != s {
			ok = false
		}
		return n
	}
	major, minor = number(a), number(b)
	if !ok {
		return 0, 0, fmt.Errorf("%w: the extension API %q is not MAJOR.MINOR", ErrFormat, version)
	}
	return major, minor, nil
}

// ExtensionHost is what an app offers extensions, which Check holds a package to.
type ExtensionHost struct {
	// App is the app's ID.
	App string
	// API is the version of the extension API it offers, MAJOR.MINOR: a new minor only adds to the API, a new major may break it.
	API string
	// Grant is the most an extension may reach. Nil grants nothing.
	Grant *Capabilities
}

// Check refuses, with ErrIncompatible, a package that is no extension, one of another app, one built for another major or a newer minor of the API, and one with capabilities beyond Grant.
func (h *ExtensionHost) Check(p *Info) error {
	if p.Extension == nil {
		return fmt.Errorf("%w: %s is an app, not an extension", ErrIncompatible, p.App.ID)
	}
	if p.Extension.Host != h.App {
		return fmt.Errorf("%w: %s extends %s, not %s", ErrIncompatible, p.App.ID, p.Extension.Host, h.App)
	}
	if p.App.ID == h.App {
		return fmt.Errorf("%w: %s has the ID of the app it extends", ErrIncompatible, p.App.ID)
	}
	major, minor, err := ParseAPI(h.API)
	if err != nil {
		return fmt.Errorf("the host's: %w", err)
	}
	wantMajor, wantMinor, err := ParseAPI(p.Extension.API)
	if err != nil {
		return err
	}
	if wantMajor != major || wantMinor > minor {
		return fmt.Errorf("%w: %s needs extension API %s, and %s offers %s", ErrIncompatible, p.App.ID, p.Extension.API, h.App, h.API)
	}
	grant := h.Grant
	if grant == nil {
		grant = &Capabilities{}
	}
	if missing := grant.Missing(&p.Capabilities); len(missing) > 0 {
		return fmt.Errorf("%w: %s declares what %s does not grant: %s", ErrIncompatible, p.App.ID, h.App, strings.Join(missing, ", "))
	}
	return nil
}

// Missing names what want reaches that c does not grant, by capability; none when c covers want. Where it cannot tell that a narrower rule is within a wider one, it names it.
func (c *Capabilities) Missing(want *Capabilities) []string {
	var out []string
	miss := func(ok bool, capability, what string) {
		if ok {
			return
		}
		if what != "" {
			capability += " " + what
		}
		out = append(out, capability)
	}
	if n := want.Network; n != nil {
		for _, h := range n.Hosts {
			miss(c.Network.covers(HTTPRule{Host: h}), capNetwork, h)
		}
		for _, r := range n.HTTP {
			miss(c.Network.covers(r), capNetwork, r.Host)
		}
	}
	if f := want.FS; f != nil {
		for _, root := range f.Read {
			miss(c.FS != nil && slices.ContainsFunc(c.FS.Read, func(have string) bool { return rootWithin(have, root) }), capFS, root)
		}
	}
	if w := want.WebView; w != nil {
		have := c.WebView
		if have == nil {
			have = &WebView{}
		}
		for _, h := range w.Hosts {
			miss(hostsCover(have.Hosts, h), capWebView, h)
		}
		miss(!w.Input || have.Input, capWebView, "input")
		for _, m := range w.Media {
			miss(slices.Contains(have.Media, m), capWebView, m)
		}
	}
	if o := want.OpenURL; o != nil {
		switch {
		case c.OpenURL == nil || len(o.Schemes) == 0 && len(c.OpenURL.Schemes) > 0:
			miss(false, capOpenURL, "")
		case len(c.OpenURL.Schemes) > 0:
			for _, s := range o.Schemes {
				miss(containsFold(c.OpenURL.Schemes, s), capOpenURL, s)
			}
		}
	}
	// The capabilities that are on or off, those added later included.
	have, wanted := reflect.ValueOf(*c), reflect.ValueOf(*want)
	for i := range wanted.NumField() {
		if f := wanted.Type().Field(i); f.Type.Kind() == reflect.Bool {
			name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
			miss(!wanted.Field(i).Bool() || have.Field(i).Bool(), name, "")
		}
	}
	for _, p := range want.Permissions {
		miss(slices.Contains(c.Permissions, p), capPermissions, p)
	}
	for _, g := range want.Host {
		miss(slices.ContainsFunc(c.Host, func(have string) bool {
			prefix, all := strings.CutSuffix(have, "*")
			return have == g || all && strings.HasPrefix(g, prefix)
		}), capHost, g)
	}
	return out
}

// covers reports whether n allows every request rule want does.
func (n *Network) covers(want HTTPRule) bool {
	if n == nil {
		return false
	}
	if hostsCover(n.Hosts, want.Host) {
		return true
	}
	// within reports whether what want is narrowed to is part of what a rule is: a rule's empty list is not narrowed.
	within := func(have, want []string) bool {
		return len(have) == 0 || len(want) > 0 && !slices.ContainsFunc(want, func(s string) bool { return !containsFold(have, s) })
	}
	return slices.ContainsFunc(n.HTTP, func(r HTTPRule) bool {
		return hostsCover([]string{r.Host}, want.Host) && within(r.Methods, want.Methods) && within(r.Schemes, want.Schemes) &&
			(r.Port == 0 || r.Port == want.Port) && r.pathsCover(want)
	})
}

// pathsCover reports whether every path want allows is one r does.
func (r *HTTPRule) pathsCover(want HTTPRule) bool {
	if len(r.Paths)+len(r.PathPrefixes) == 0 {
		return true
	}
	if len(want.Paths)+len(want.PathPrefixes) == 0 {
		return false
	}
	under := func(p string) bool {
		return slices.ContainsFunc(r.PathPrefixes, func(prefix string) bool {
			return p == prefix || strings.HasPrefix(p, strings.TrimSuffix(prefix, "/")+"/")
		})
	}
	return !slices.ContainsFunc(want.Paths, func(p string) bool { return !slices.Contains(r.Paths, p) && !under(p) }) &&
		!slices.ContainsFunc(want.PathPrefixes, func(p string) bool { return !under(p) })
}

// hostsCover reports whether a pattern of have matches every host the pattern want does.
func hostsCover(have []string, want string) bool {
	want = strings.ToLower(want)
	return slices.ContainsFunc(have, func(h string) bool {
		h = strings.ToLower(h)
		suffix, subdomains := strings.CutPrefix(h, "*.")
		return h == "*" || h == want || subdomains && want != "*" && strings.HasSuffix(strings.TrimPrefix(want, "*."), "."+suffix)
	})
}

// rootWithin reports whether the directory root is have or under it, as written: neither exists where a package is signed.
func rootWithin(have, root string) bool {
	if have == root {
		return true
	}
	if strings.Contains(have, `\`) || strings.Contains(root, `\`) {
		have, root = strings.ReplaceAll(have, `\`, "/"), strings.ReplaceAll(root, `\`, "/")
	}
	have, root = path.Clean(have), path.Clean(root)
	return have == root || strings.HasPrefix(root, strings.TrimSuffix(have, "/")+"/")
}

func containsFold(list []string, s string) bool {
	return slices.ContainsFunc(list, func(have string) bool { return strings.EqualFold(have, s) })
}

// unknownExtensionFields lists the keys of the header's extension this runtime does not know, which may narrow where it runs.
func unknownExtensionFields(rawHeader json.RawMessage) ([]string, error) {
	var h struct {
		Extension json.RawMessage `json:"extension"`
	}
	if err := json.Unmarshal(rawHeader, &h); err != nil || len(h.Extension) == 0 || string(h.Extension) == "null" {
		return nil, err
	}
	return unknownFields(h.Extension, extensionFields)
}
