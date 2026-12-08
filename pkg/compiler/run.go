//go:build !nsgodev

package compiler

import (
	"github.com/nsgo-dev/nsgo-tsx/pkg/tsx"
	"github.com/nsgo-dev/nsgo/core"
)

// run runs bundle code.
func run(cx *core.Scope, entry, code string) core.Node { return tsx.App(entry, code)(cx) }
