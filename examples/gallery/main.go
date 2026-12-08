// Command gallery is the gallery's Components written in TSX: a page
// per family of components, on nsgo/ui and nsgo/base, with knobs that set
// their props. nsgo-tsx/pkg/ui gives TSX package ui's components, so they look as
// they do in Go; nsgo-tsx/pkg/compiler compiles the embedded sources as it starts.
package main

import (
	"embed"

	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo-tsx/pkg/compiler"
	_ "github.com/nsgo-dev/nsgo-tsx/pkg/editor"
	_ "github.com/nsgo-dev/nsgo-tsx/pkg/terminal"
	_ "github.com/nsgo-dev/nsgo-tsx/pkg/ui"
	_ "github.com/nsgo-dev/nsgo-tsx/pkg/ui/chat"
	_ "github.com/nsgo-dev/nsgo-tsx/pkg/ui/richeditor"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

//go:embed *.tsx *.ts demos/*.tsx demos/*.ts
var src embed.FS

var app = compiler.App(src, "App.tsx")

// Root is the app.
func Root(cx *core.Scope) core.Node { return app(cx) }

func main() {
	nsgo.Run(Root, nsgo.WindowSize(1080, 760), nsgo.WindowMaterial(desktop.WindowMaterialSidebar))
}
