//go:build nsgodev

package compiler

import (
	"encoding/base64"
	"strings"

	"github.com/nsgo-dev/nsgo-tsx/internal/devclient"
	"github.com/nsgo-dev/nsgo-tsx/pkg/nsgopkg"
	"github.com/nsgo-dev/nsgo-tsx/pkg/tsx"
	"github.com/nsgo-dev/nsgo/core"
)

// devLimits, set by the TSX plugin's limits under nsgo dev, has the app run sandboxed within
// them (tsx.ParseLimits), held to devCapabilities, the plugin's capabilities
// setting as base64url JSON, when it declares any.
var devLimits, devCapabilities string

// run runs bundle code under nsgo dev: each bundle the server compiles
// from a save replaces it, in a VM of its own, with no Go build.
func run(cx *core.Scope, entry, code string) core.Node {
	server := devclient.Address()
	if server == "" {
		return tsx.App(entry, code)(cx)
	}
	if devLimits != "" {
		s := devSandbox()
		current := core.NewSignal(cx, code)
		go devclient.Follow(cx.Context(), server, entry, func(next string) { cx.Post(func() { current.Set(next) }) })
		return core.Dynamic(func(cx *core.Scope) core.Node { return tsx.Sandboxed(entry, current.Get(), s)(cx) })
	}
	if hot(code) {
		// A hot bundle updates in place: what did not change keeps its
		// state.
		app, update := tsx.Hot(entry, code)
		go devclient.Follow(cx.Context(), server, entry, func(next string) { cx.Post(func() { update(next) }) })
		return app(cx)
	}
	current := core.NewSignal(cx, code)
	go devclient.Follow(cx.Context(), server, entry, func(next string) { cx.Post(func() { current.Set(next) }) })
	return core.Dynamic(func(cx *core.Scope) core.Node { return tsx.App(entry, current.Get())(cx) })
}

// devSandbox is the sandbox the TSX plugin's limits run the app in: what a
// host's View would give a package of it, but for every module.
func devSandbox() tsx.Sandbox {
	limits, err := tsx.ParseLimits(devLimits)
	if err != nil {
		panic(err)
	}
	s := tsx.Sandbox{Limits: &limits, Modules: []string{"*"}}
	if devCapabilities != "" {
		data, err := base64.RawURLEncoding.DecodeString(devCapabilities)
		if err != nil {
			panic(err)
		}
		caps, _, err := nsgopkg.ParseCapabilities(data, false)
		if err != nil {
			panic(err)
		}
		s.Capabilities = &caps
	}
	return s
}

// hot reports whether a bundle was compiled for hot updates
// (CompileHot).
func hot(code string) bool { return strings.Contains(code[:min(len(code), 64)], "__nsgo_hot") }
