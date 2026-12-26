//go:build nsgodev

package ota

import (
	"encoding/json"
	"fmt"

	"github.com/nsgo-dev/nsgo-tsx/internal/devclient"
	"github.com/nsgo-dev/nsgo-tsx/pkg/nsgopkg"
)

func init() { followDev = follow }

// devPackage is an extension nsgo dev compiled, as the TSX plugin writes it (cmd/nsgo-tsx).
type devPackage struct {
	App          nsgopkg.App          `json:"app"`
	Extension    nsgopkg.Extension    `json:"extension"`
	Capabilities nsgopkg.Capabilities `json:"capabilities"`
	Source       string               `json:"source"`
}

func parseDevPackage(data string) (*nsgopkg.Package, error) {
	var d devPackage
	if err := json.Unmarshal([]byte(data), &d); err != nil {
		return nil, err
	}
	return nsgopkg.Unsigned(nsgopkg.Contents{App: d.App, Extension: &d.Extension, Capabilities: d.Capabilities, Source: d.Source}), nil
}

// DeclareDevExtension has Extensions run the extension in data, compiled by nsgo dev from its source and unsigned, in place of an installed one of its ID, without a trial, and again after each save. nsgo dev's builds call it from a file the TSX plugin adds to the app's main package; apps do not.
func DeclareDevExtension(data string) {
	p, err := parseDevPackage(data)
	if err != nil {
		panic(fmt.Errorf("ota: an extension of nsgo dev: %w", err))
	}
	if devExtensions == nil {
		devExtensions = map[string]*nsgopkg.Package{}
	}
	devExtensions[p.App.ID] = p
	devSources[p.App.ID] = data
}

// devSources are what devExtensions were read from: a save of the app's own TSX serves its extensions again too, and one that did not change keeps running.
var devSources = map[string]string{}

// follow loads each development extension again as nsgo dev serves it anew.
func follow(a *activation) {
	server := devclient.Address()
	if server == "" {
		return
	}
	for id := range devExtensions { // under x.mu, which Activate holds
		go devclient.Follow(a.cx.Context(), server, "extension:"+id, func(data string) {
			p, err := parseDevPackage(data)
			a.cx.Post(func() {
				if devSources[id] == data {
					return
				}
				devSources[id] = data
				if err != nil {
					a.report(id, err)
					return
				}
				a.x.mu.Lock()
				devExtensions[id] = p
				a.x.mu.Unlock()
				e := a.dev(id)
				if e.scope == nil && e.state == ExtensionInstalled {
					// Its turn has not come, or the app does not activate it.
					return
				}
				if e.scope != nil {
					e.scope.Dispose()
				}
				a.start(e, p, false, func() {})
			})
		})
	}
}
