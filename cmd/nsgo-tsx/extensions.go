package main

import (
	"cmp"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo-tsx/pkg/bundler"
	"github.com/nsgo-dev/nsgo-tsx/pkg/nsgopkg"
	"github.com/nsgo-dev/nsgo/project"
	"github.com/nsgo-dev/nsgo/toolplugin"
)

// Extensions (package ota's Extensions): a host's extensions setting is given to package ota by a file added to its main package, with the packages it ships, verified as the app will; and nsgo dev compiles the extensions dev_extensions names, whose own nsgo.yaml has the extension setting nsgo tsx publish signs.

const otaPath = tsxPkgPrefix + "/ota"

// extensionsSetting is the extensions setting: what the app offers extensions and trusts them by.
type extensionsSetting struct {
	API apiVersion `json:"api"`
	// Roots are the public keys of the roots extensions are signed under, apart from those of the app's own updates.
	Roots []string `json:"roots"`
	// Capabilities are the most an extension may reach, nil for nothing.
	Capabilities capabilities `json:"capabilities"`
	// Feed is the URL of the extensions' manifests, with {id} for an extension's ID; empty uses each one's own.
	Feed string `json:"feed"`
	// Packages are the packages the app ships, files or patterns relative to nsgo.yaml.
	Packages []string `json:"packages"`
}

// extensionSetting is the extension setting, which makes the app of an nsgo.yaml an extension.
type extensionSetting struct {
	Host string     `json:"host"`
	API  apiVersion `json:"api"`
	// Entry is the module whose default export activates it, App.tsx when empty.
	Entry string `json:"entry"`
	// Feed is the URL of its own manifest, if it has one.
	Feed string `json:"feed"`
}

// apiVersion is an extension API's version. YAML reads an unquoted 1.10 as the number 1.1, so only a string is one.
type apiVersion string

func (v *apiVersion) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return fmt.Errorf("api: quote the version, as \"1.0\": YAML reads %s as a number", data)
	}
	if _, _, err := nsgopkg.ParseAPI(s); err != nil {
		return err
	}
	*v = apiVersion(s)
	return nil
}

// kind is the extension the setting makes a package.
func (e *extensionSetting) kind() *nsgopkg.Extension {
	if e == nil {
		return nil
	}
	return &nsgopkg.Extension{Host: e.Host, API: string(e.API), Feed: e.Feed}
}

// extensionHost is what the app id checks extensions against under s, with its roots.
func (s *extensionsSetting) extensionHost(id string) (*nsgopkg.ExtensionHost, []ed25519.PublicKey, error) {
	if s.API == "" {
		return nil, nil, errors.New("extensions: api is the version of the extension API the app offers, such as \"1.0\"")
	}
	if len(s.Roots) == 0 {
		return nil, nil, errors.New("extensions: roots are the public keys extensions are trusted by, as nsgo tsx keygen prints them")
	}
	var roots []ed25519.PublicKey
	for _, r := range s.Roots {
		root, err := nsgopkg.DecodePublicKey(r)
		if err != nil {
			return nil, nil, fmt.Errorf("extensions: roots: %w", err)
		}
		roots = append(roots, root)
	}
	return &nsgopkg.ExtensionHost{App: id, API: string(s.API), Grant: s.Capabilities.Capabilities}, roots, nil
}

// hostFile is the Go file of the package pkg that declares the extensions setting of the app in dir, none without the setting.
func hostFile(dir, pkg string, s settings) (string, error) {
	if s.Extensions == nil {
		if len(s.DevExtensions) > 0 {
			return "", errors.New("dev_extensions needs the extensions setting, which says what they run in")
		}
		return "", nil
	}
	cfg, err := project.Load(dir)
	if err != nil {
		return "", err
	}
	host, roots, err := s.Extensions.extensionHost(cfg.ID)
	if err != nil {
		return "", err
	}
	packages, err := shippedExtensions(dir, s.Extensions.Packages, host, roots)
	if err != nil {
		return "", err
	}
	data, err := json.Marshal(map[string]any{"app": cfg.ID, "api": s.Extensions.API, "roots": s.Extensions.Roots, "grant": host.Grant, "feed": s.Extensions.Feed})
	if err != nil {
		return "", err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "// Written by nsgo-tsx: the app's extensions setting.\n\npackage %s\n\nimport %q\n\nfunc init() {\n\tota.DeclareExtensions(%q", pkg, otaPath, data)
	for _, p := range packages {
		b.WriteString(",\n\t\t" + strconv.QuoteToASCII(string(p)))
	}
	b.WriteString(")\n}\n")
	return b.String(), nil
}

// shippedExtensions are the packages the patterns name in dir, each checked as the app will before it installs one.
func shippedExtensions(dir string, patterns []string, host *nsgopkg.ExtensionHost, roots []ed25519.PublicKey) ([][]byte, error) {
	trust := nsgopkg.NewTrust()
	for _, r := range roots {
		trust.AddRoot(r)
	}
	var out [][]byte
	seen := map[string]string{}
	for _, pattern := range patterns {
		files, err := filepath.Glob(filepath.Join(dir, filepath.FromSlash(pattern)))
		if err != nil {
			return nil, fmt.Errorf("extensions: packages: %s: %w", pattern, err)
		}
		if len(files) == 0 {
			return nil, fmt.Errorf("extensions: packages: no file matches %s", pattern)
		}
		for _, file := range files {
			data, err := os.ReadFile(file)
			if err != nil {
				return nil, err
			}
			p, err := trust.Verify(data)
			if err == nil {
				err = host.Check(&p.Info)
			}
			if err != nil {
				return nil, fmt.Errorf("extensions: %s: %w", rel(file), err)
			}
			if other := seen[p.App.ID]; other != "" {
				if other == file {
					continue
				}
				return nil, fmt.Errorf("extensions: %s and %s are both %s", rel(other), rel(file), p.App.ID)
			}
			seen[p.App.ID] = file
			out = append(out, data)
		}
	}
	return out, nil
}

// devExtension is an extension compiled for nsgo dev, by the name it is served under, which is also its event's (ota.DeclareDevExtension).
type devExtension struct{ name, data string }

// compileExtensions compiles the extensions dev_extensions names, for the app in dir, holding each to what the app offers as its package would be.
func compileExtensions(dir string, s settings) ([]devExtension, error) {
	if len(s.DevExtensions) == 0 || s.Extensions == nil {
		return nil, nil
	}
	cfg, err := project.Load(dir)
	if err != nil {
		return nil, err
	}
	host, _, err := s.Extensions.extensionHost(cfg.ID)
	if err != nil {
		return nil, err
	}
	var out []devExtension
	for _, d := range s.DevExtensions {
		if d = filepath.FromSlash(d); !filepath.IsAbs(d) {
			d = filepath.Join(dir, d)
		}
		c, err := compileContents(d, "")
		if err != nil {
			return nil, fmt.Errorf("the extension in %s: %w", rel(d), err)
		}
		if err := host.Check(&nsgopkg.Info{App: c.App, Extension: c.Extension, Capabilities: c.Capabilities}); err != nil {
			return nil, fmt.Errorf("the extension in %s: %w", rel(d), err)
		}
		name := "extension:" + c.App.ID
		if slices.ContainsFunc(out, func(e devExtension) bool { return e.name == name }) {
			return nil, fmt.Errorf("dev_extensions: two extensions are %s", c.App.ID)
		}
		data, err := json.Marshal(map[string]any{"app": c.App, "extension": c.Extension, "capabilities": c.Capabilities, "source": c.Source})
		if err != nil {
			return nil, err
		}
		out = append(out, devExtension{name: name, data: string(data)})
	}
	return out, nil
}

// devFile is the Go file that gives package ota the extensions nsgo dev compiled.
func devFile(extensions []devExtension) string {
	var b strings.Builder
	fmt.Fprintf(&b, "// Written by nsgo-tsx: the extensions nsgo dev runs from their sources.\n\n//go:build nsgodev\n\npackage main\n\nimport %q\n\nfunc init() {\n", otaPath)
	for _, e := range extensions {
		fmt.Fprintf(&b, "\tota.DeclareDevExtension(%s)\n", strconv.Quote(e.data))
	}
	b.WriteString("}\n")
	return b.String()
}

// extensionFiles are the files a build adds to the main package for the app's extensions.
func extensionFiles(req *toolplugin.Request, s settings) ([]toolplugin.File, error) {
	host, err := hostFile(req.Dir, "main", s)
	if err != nil || host == "" {
		return nil, err
	}
	files := []toolplugin.File{{Name: "extensions.go", Content: host}}
	if !req.Dev {
		return files, nil
	}
	extensions, err := compileExtensions(req.Dir, s)
	if err != nil || len(extensions) == 0 {
		return files, err
	}
	return append(files, toolplugin.File{Name: "extensions_dev.go", Content: devFile(extensions)}), nil
}

// extensionTests adds the extensions setting to the package's tests, which run no build; a test binary for a target has the build's file.
func extensionTests(req *toolplugin.Request, s settings, resp *toolplugin.Response) (*toolplugin.Response, error) {
	if s.Extensions == nil || req.TestBinary {
		return resp, nil
	}
	pkg, _, err := packageName(req.Dir)
	if err != nil {
		return nil, err
	}
	file, err := hostFile(req.Dir, pkg, s)
	if err != nil {
		return nil, err
	}
	if resp == nil {
		resp = &toolplugin.Response{}
	}
	resp.Files = append(resp.Files, toolplugin.File{Name: "extensions_test.go", Content: file})
	return resp, nil
}

// compileContents compiles the app or extension in dir, from entry or else its own, with what its nsgo.yaml says of it.
func compileContents(dir, entry string) (nsgopkg.Contents, error) {
	var c nsgopkg.Contents
	cfg, err := project.Load(dir)
	if err != nil {
		return c, err
	}
	s, err := appSettings(cfg)
	if err != nil {
		return c, err
	}
	if s.Extension != nil {
		entry = cmp.Or(entry, s.Extension.Entry)
	}
	if entry, err = publishEntry(cfg.Dir, entry); err != nil {
		return c, err
	}
	if c.Source, err = bundler.Compile(os.DirFS(cfg.Dir), entry); err != nil {
		return c, err
	}
	c.App = nsgopkg.App{ID: cfg.ID, Name: cfg.Name, Version: cfg.Version, Build: uint64(cfg.VersionCode())}
	c.Extension = s.Extension.kind()
	if caps := s.Capabilities.Capabilities; caps != nil {
		c.Capabilities = *caps
	}
	return c, nil
}

// describePackage prints what a package or manifest of app is: an app's, or an extension's with its host.
func describePackage(app nsgopkg.App, e *nsgopkg.Extension) {
	name := ""
	if app.Name != "" {
		name = " (" + app.Name + ")"
	}
	if e == nil {
		detail("app %s %s build %d%s", app.ID, app.Version, app.Build, name)
		return
	}
	detail("%s (an extension of %s, API %s)", app.ID, e.Host, e.API)
	detail("version %s build %d%s", app.Version, app.Build, name)
}
