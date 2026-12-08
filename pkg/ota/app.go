package ota

import (
	"context"
	"path/filepath"

	"github.com/nsgo-dev/nsgo-tsx/pkg/nsgopkg"
	"github.com/nsgo-dev/nsgo-tsx/pkg/tsx"
	"github.com/nsgo-dev/nsgo/core"
)

// AppOptions configures how App and AppWithConfig run OTA packages and check
// for updates.
type AppOptions struct {
	// Sandbox configures the sandbox used to run OTA packages.
	// Capabilities is always bound to the verified package's declared
	// capabilities, and Grant bounds the maximum capabilities an OTA package
	// may receive. When Grant is nil, an empty nsgopkg.Capabilities is used so an
	// OTA package never gains capabilities the host did not explicitly grant.
	Sandbox tsx.Sandbox
	// CheckOnStart runs CheckAndInstall in the background when the app starts,
	// staging any newer package for the next launch without hot-replacing the
	// running process.
	CheckOnStart bool
	// ManualHealthConfirm disables automatic health confirmation after the
	// trial package mounts its first frame; the host must call
	// client.ConfirmHealthy explicitly once it considers the launch healthy.
	ManualHealthConfirm bool
	// OnLaunch is called on the engine goroutine once Prepare selects the
	// launch mode and package.
	OnLaunch func(Launch)
	// OnUpdateInstalled is called on the engine goroutine when a background
	// CheckOnStart stages a new update for the next launch.
	OnUpdateInstalled func(*InstallResult)
	// OnCheckError is called on the engine goroutine when CheckOnStart fails.
	OnCheckError func(error)
	// OnTrialFailed is called on the engine goroutine when a trial package
	// throws during load/render and rolls back.
	OnTrialFailed func(error)
	// OnOpenError is called by AppWithConfig when Open fails before falling
	// back to the built-in app.
	OnOpenError func(error)
}

// App wraps a built-in app (such as compiler.App(src, "App.tsx")) with OTA
// startup loading, trial health confirmation, crash/error rollback, and
// optional background update checks.
func App(fallback func(cx *core.Scope) core.Node, client *Client, options ...AppOptions) func(cx *core.Scope) core.Node {
	var opts AppOptions
	if len(options) > 0 {
		opts = options[0]
	}
	return func(cx *core.Scope) core.Node {
		if client == nil {
			return fallback(cx)
		}
		return runApp(cx, fallback, client, opts)
	}
}

// AppWithConfig is like App, opening the OTA Client inside the app's root
// scope. When cfg.Dir is empty, it defaults to filepath.Join(cx.DataDir(), "ota").
func AppWithConfig(fallback func(cx *core.Scope) core.Node, cfg Config, options ...AppOptions) func(cx *core.Scope) core.Node {
	var opts AppOptions
	if len(options) > 0 {
		opts = options[0]
	}
	return func(cx *core.Scope) core.Node {
		local := cfg
		if local.Dir == "" {
			local.Dir = filepath.Join(cx.DataDir(), "ota")
		}
		client, err := Open(local)
		if err != nil {
			if opts.OnOpenError != nil {
				opts.OnOpenError(err)
			}
			return fallback(cx)
		}
		return runApp(cx, fallback, client, opts)
	}
}

func runApp(cx *core.Scope, fallback func(*core.Scope) core.Node, client *Client, opts AppOptions) core.Node {
	if opts.CheckOnStart && client.cfg.ManifestURL != "" {
		ctx, cancel := context.WithCancel(context.Background())
		cx.Cleanup(cancel)
		go func() {
			res, err := client.CheckAndInstall(ctx)
			if err != nil {
				if ctx.Err() == nil && opts.OnCheckError != nil {
					cx.Post(func() {
						if !cx.Disposed() {
							opts.OnCheckError(err)
						}
					})
				}
				return
			}
			if res != nil && res.Status == StatusInstalled && opts.OnUpdateInstalled != nil {
				cx.Post(func() {
					if !cx.Disposed() {
						opts.OnUpdateInstalled(res)
					}
				})
			}
		}()
	}

	launch, err := client.Prepare()
	if err != nil {
		return fallback(cx)
	}
	if opts.OnLaunch != nil {
		opts.OnLaunch(launch)
	}
	if launch.Mode == ModeBuiltin || launch.Package == nil {
		return fallback(cx)
	}

	sandbox := boundSandbox(opts.Sandbox, launch.Package)
	return core.Catch{
		Try: func(inner *core.Scope) core.Node {
			node := tsx.View{Package: launch.Package, Sandbox: sandbox}.Render(inner)
			if launch.Mode == ModeTrial && !opts.ManualHealthConfirm {
				inner.Post(func() {
					if !inner.Disposed() {
						_ = client.ConfirmHealthy()
					}
				})
			}
			return node
		},
		Fallback: func(inner *core.Scope, err error, _ func()) core.Node {
			if launch.Mode == ModeTrial {
				fallbackPkg, _ := client.RejectTrial()
				if opts.OnTrialFailed != nil {
					opts.OnTrialFailed(err)
				}
				if fallbackPkg != nil {
					fbSandbox := boundSandbox(opts.Sandbox, fallbackPkg)
					return core.Catch{
						Try: tsx.View{Package: fallbackPkg, Sandbox: fbSandbox}.Render,
						Fallback: func(fbCx *core.Scope, _ error, _ func()) core.Node {
							return fallback(fbCx)
						},
					}
				}
			}
			return fallback(inner)
		},
	}
}

// boundSandbox guarantees an OTA package's capabilities never exceed what the
// package declared AND what the host explicitly granted.
func boundSandbox(base tsx.Sandbox, p *nsgopkg.Package) tsx.Sandbox {
	s := base
	s.Capabilities = &p.Capabilities
	if s.Grant == nil {
		s.Grant = &nsgopkg.Capabilities{}
	}
	return s
}
