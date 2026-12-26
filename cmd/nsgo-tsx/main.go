// Command nsgo-tsx is the nsgo tool's TSX plugin (package toolplugin). An app whose go.mod declares it as a tool (go get -tool github.com/nsgo-dev/nsgo-tsx/cmd/nsgo-tsx) and whose nsgo.yaml enables it under plugins has nsgo compile its TSX ahead into its builds and a web release's site, reload it in nsgo dev without a Go build, write its declarations for editors, type-check it in nsgo check, refuse it in mini programs, and run its *.test.tsx, and an entry with the steps of standard input, in nsgo test.
//
// It reads the settings: capabilities, what the app's TSX may reach once signed into a package, in snake case as nsgo-tsx/pkg/nsgopkg's Capabilities; limits, which runs the app sandboxed under nsgo dev as tsx.View runs a package: within the default limits (limits: default or true), or those given as tsx.ParseLimits reads them (limits: nodes=1000,call=500ms), and held to capabilities; and theme, the app's theme file, tailwind, which extends Tailwind's theme, and status_bar, the app's default status bar, which the bundler gives the runtime. extensions says what the app offers extensions (package ota's Extensions): api, the version of its extension API; roots, the keys they are trusted by; capabilities, the most one may reach; feed, the URL of their manifests; and packages, those it ships. dev_extensions are the directories of extensions nsgo dev compiles, runs and reloads beside the app. extension, in an extension's own nsgo.yaml, names its host, the api it was built for, its entry and its feed.
//
// Run as nsgo tsx, the extension its name makes it, it signs packages (nsgo-tsx/pkg/nsgopkg) with its commands:
//
//	nsgo tsx keygen                                         print a root or release key pair
//	nsgo tsx certify -key P -apps A [-days N] [-out F]      have NSGO_ROOT_KEY's root certify a release key for apps
//	nsgo tsx publish -cert C [-entry E] [-min-runtime V] [-extra F] [-out F] [dir | package]
//	                                                        compile a TSX app into a package signed with NSGO_RELEASE_KEY's key, or sign one again
//	nsgo tsx verify  [-root P,... [-revocations F,...]] package
//	                                                        check a package and print what it holds
//	nsgo tsx manifest -url U [-cert C] [-channel Ch] [-notes N] [-days N] [-revocations-url U] [-out F] package
//	                                                        sign an OTA manifest for package with NSGO_ROOT_KEY, or NSGO_RELEASE_KEY when -cert is given
//	nsgo tsx verify-manifest -root P,... [-revocations F,...] manifest
//	                                                        check a signed OTA manifest and print what it holds
//	nsgo tsx revoke  -sequence N [-days N] [-keys IDs] [-packages H,...] -out F
//	                                                        have NSGO_ROOT_KEY's root sign a revocation list
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo/toolplugin"
)

func main() {
	toolplugin.Handle(handle)
	os.Exit(command(os.Args[1:]))
}

// settings are the plugin's in nsgo.yaml.
type settings struct {
	// Capabilities are what the app's TSX may reach once signed, nil for nothing.
	Capabilities capabilities `json:"capabilities"`
	// Limits are nsgo dev's sandbox's, empty for none.
	Limits limits `json:"limits"`
	// Theme is the app's theme file, relative to nsgo.yaml, whose tokens the types declare; the bundler reads it, Tailwind and StatusBar from nsgo.yaml and checks them.
	Theme     string `json:"theme"`
	Tailwind  any    `json:"tailwind"`
	StatusBar any    `json:"status_bar"`
	// Extensions is what the app offers extensions, nil when it runs none; DevExtensions are the directories of those nsgo dev compiles and runs beside it, which -plugin tsx.dev_extensions=[dir] gives for a run.
	Extensions    *extensionsSetting `json:"extensions"`
	DevExtensions []string           `json:"dev_extensions"`
	// Extension makes what nsgo.yaml describes an extension of another app.
	Extension *extensionSetting `json:"extension"`
}

// limits is the limits setting: true or default for the sandbox's default limits, false for none, or limits as tsx.ParseLimits reads them.
type limits string

func (l *limits) UnmarshalJSON(data []byte) error {
	var v any
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}
	switch v := v.(type) {
	case nil:
		*l = ""
	case bool:
		*l = ""
		if v {
			*l = "default"
		}
	case string:
		for kv := range strings.SplitSeq(v, ",") {
			if k, _, _ := strings.Cut(kv, "="); v != "" && v != "default" && !slices.Contains(limitNames, k) {
				return fmt.Errorf("limits: no limit %q: %s", k, strings.Join(limitNames, ", "))
			}
		}
		*l = limits(v)
	default:
		return errors.New("limits: use true, default or limits such as nodes=1000,call=500ms")
	}
	return nil
}

// limitNames are the limits tsx.ParseLimits reads.
var limitNames = []string{"load", "call", "call-total", "nodes", "timers", "requests", "sounds", "body", "storage", "memory"}

func handle(req *toolplugin.Request) (*toolplugin.Response, error) {
	var s settings
	if err := req.Decode(&s); err != nil {
		return nil, err
	}
	ctx := context.Background()
	switch req.Hook {
	case toolplugin.Build:
		return build(ctx, req, s)
	case toolplugin.Test:
		resp, err := tests(req)
		if err != nil {
			return nil, err
		}
		return extensionTests(req, s, resp)
	case toolplugin.Check:
		return check(ctx, req, s)
	case toolplugin.Watch:
		return watch(req, s)
	case toolplugin.Built:
		return built(ctx, req, s)
	case toolplugin.Reload:
		return reload(req, s), nil
	}
	return nil, nil
}
