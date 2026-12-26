package main

import (
	"context"
	"path/filepath"
	"slices"

	"github.com/nsgo-dev/nsgo-tsx/pkg/ota"
	"github.com/nsgo-dev/nsgo-tsx/pkg/tsx"
	"github.com/nsgo-dev/nsgo/core"
)

// clockID is the extension the app ships, clock.nsgopkg.
const clockID = "dev.oneo.nsgo.plugins.clock"

// command is a button an extension added.
type command struct {
	title string
	run   *tsx.ExtensionFunc
}

// Extensions runs the app's extensions, kept in dir: what nsgo.yaml says it offers them is the build's, and this is the API api/index.d.ts describes to them.
func Extensions(cx *core.Scope, dir string) core.Node {
	// Opening them verifies packages, off the engine's goroutine.
	opened := core.NewResource(cx, nil, func(context.Context, struct{}, core.ResourceInfo) (*ota.Extensions, error) {
		return ota.OpenExtensions(ota.ExtensionsConfig{Dir: filepath.Join(dir, "extensions")})
	})
	return core.Dynamic(func(cx *core.Scope) core.Node {
		if err := opened.Err(); err != nil {
			return refused(err)
		}
		x, ok := opened.Get()
		if !ok {
			return nil
		}
		commands := core.NewSignalFunc[[]*command](cx, nil, nil)
		said := core.NewSignal(cx, "")
		err := x.Activate(cx, ota.ActivateOptions{
			Values: map[string]any{"app": map[string]any{"name": "Plugins"}},
			Methods: map[string]func(*tsx.ExtensionCall){"commands.add": func(c *tsx.ExtensionCall) {
				given, _ := c.Arg(0).(map[string]any)
				title, _ := given["title"].(string)
				run, _ := given["run"].(*tsx.ExtensionFunc)
				if title == "" || run == nil {
					c.Reject(&core.Error{Code: "ERR_COMMAND", Message: "a command needs a title and run"})
					return
				}
				added := &command{title, run}
				commands.Update(func(all []*command) []*command { return append(slices.Clone(all), added) })
				c.OnUnload(func() {
					commands.Update(func(all []*command) []*command {
						return slices.DeleteFunc(slices.Clone(all), func(c *command) bool { return c == added })
					})
				})
				c.Resolve(nil)
			}},
			OnError: func(id string, err error) { said.Set(id + ": " + err.Error()) },
		})
		if err != nil {
			return refused(err)
		}
		return core.View{Class: "gap-2", Children: []core.Node{
			x.View(clockID, "Panel", nil),
			core.Dynamic(func(*core.Scope) core.Node {
				var buttons []core.Node
				for _, c := range commands.Get() {
					buttons = append(buttons, core.View{TestID: "command", Class: "self-start px-3 py-2 rounded-lg bg-neutral-900 dark:bg-white",
						OnPress: func(core.PressEvent) {
							c.run.Call(nil, func(v any, err error) {
								if err != nil {
									said.Set(err.Error())
									return
								}
								text, _ := v.(string)
								said.Set(text)
							})
						},
						Children: []core.Node{core.Text{Class: "text-sm font-medium text-white dark:text-neutral-900", Content: c.title}}})
				}
				return core.View{Class: "gap-2", Children: buttons}
			}),
			core.Text{TestID: "said", Class: "text-sm text-neutral-600 dark:text-neutral-300", ContentFunc: said.Get},
		}}
	})
}
