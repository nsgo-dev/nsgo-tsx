package ota

import (
	"cmp"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net/http"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/nsgo-dev/nsgo-tsx/pkg/nsgopkg"
	"github.com/nsgo-dev/nsgo-tsx/pkg/tsx"
	"github.com/nsgo-dev/nsgo/core"
)

// Errors of extensions.
var (
	// ErrNoExtension is the failure of naming an extension that is not installed.
	ErrNoExtension = errors.New("ota: no such extension is installed")
	// ErrActive is the failure of activating extensions that are active already.
	ErrActive = errors.New("ota: the extensions are active already")
	// ErrCrashed is why an extension's build was rolled back: the app ended while it was being activated.
	ErrCrashed = errors.New("ota: the app ended while the extension was being activated")
	// ErrActivateTimeout is the failure of an activate whose promise did not settle in time.
	ErrActivateTimeout = errors.New("ota: the extension did not finish activating in time")
)

// DefaultActivateTimeout is how long an extension's activate may take.
const DefaultActivateTimeout = 10 * time.Second

const extensionsFile = "extensions.json"

// ExtensionsConfig is what an app offers extensions and trusts them by. The nsgo tool's builds declare it from the extensions setting of nsgo.yaml (DeclareExtensions), and OpenExtensions takes from there the fields left empty of App ID to Packages.
type ExtensionsConfig struct {
	// AppID is the app's ID, which an extension names as its host.
	AppID string
	// API is the version of the extension API the app offers, MAJOR.MINOR.
	API string
	// Roots are the root public keys trusted for extensions, apart from those of the app's own updates.
	Roots []ed25519.PublicKey
	// Grant is the most an extension may reach; one that declares more is refused. Nil grants nothing.
	Grant *nsgopkg.Capabilities
	// Feed is the URL of extensions' signed manifests, with {id} for an extension's ID; empty uses the feed each extension names.
	Feed string
	// Packages are the .nsgopkg files the app ships, installed through the same checks as any other the first time the app starts with them.
	Packages [][]byte

	// Dir is where extensions, their state and their trust are kept, such as filepath.Join(cx.DataDir(), "extensions"). On the web it names them in the page's localStorage.
	Dir string
	// App, when set, is the client of the app's own updates: extensions start once its launch is not on trial, so none fails the app's.
	App *Client
	// Channel, RevocationsURL, RequireFreshRevocations, HTTPClient, MaxManifestSize and MaxPackageSize are Config's, for every extension.
	Channel                 string
	RevocationsURL          string
	RequireFreshRevocations bool
	HTTPClient              *http.Client
	MaxManifestSize         int64
	MaxPackageSize          int64
}

// devExtensions are the extensions nsgo dev compiles, by ID, and followDev has an activation load them again after each save. Only nsgodev builds have either.
var (
	devExtensions map[string]*nsgopkg.Package
	followDev     = func(*activation) {}
)

// declared is what the build says of nsgo.yaml's extensions.
var declared ExtensionsConfig

// DeclareExtensions gives OpenExtensions the app's extensions setting of nsgo.yaml, as the TSX plugin writes it (cmd/nsgo-tsx), and the packages it ships. The nsgo tool's builds call it from a file they add to the app's main package; apps do not.
func DeclareExtensions(data string, packages ...string) {
	var d struct {
		App   string                `json:"app"`
		API   string                `json:"api"`
		Roots []string              `json:"roots"`
		Grant *nsgopkg.Capabilities `json:"grant"`
		Feed  string                `json:"feed"`
	}
	if err := json.Unmarshal([]byte(data), &d); err != nil {
		panic(fmt.Errorf("ota: the extensions setting: %w", err))
	}
	declared = ExtensionsConfig{AppID: d.App, API: d.API, Grant: d.Grant, Feed: d.Feed}
	for _, r := range d.Roots {
		root, err := nsgopkg.DecodePublicKey(r)
		if err != nil {
			panic(fmt.Errorf("ota: the extensions setting's roots: %w", err))
		}
		declared.Roots = append(declared.Roots, root)
	}
	for _, p := range packages {
		declared.Packages = append(declared.Packages, []byte(p))
	}
}

// ExtensionState is what an installed extension is doing.
type ExtensionState int

const (
	// ExtensionInstalled means it has not been activated since the app started.
	ExtensionInstalled ExtensionState = iota
	// ExtensionRunning means it is active.
	ExtensionRunning
	// ExtensionTrial means a build that never ran before is being activated.
	ExtensionTrial
	// ExtensionIncompatible means the app no longer offers the API or capabilities it needs, so it stays installed and is not loaded.
	ExtensionIncompatible
	// ExtensionFailed means it was loaded and failed, or cannot be.
	ExtensionFailed
)

func (s ExtensionState) String() string {
	switch s {
	case ExtensionInstalled:
		return "installed"
	case ExtensionRunning:
		return "running"
	case ExtensionTrial:
		return "trial"
	case ExtensionIncompatible:
		return "incompatible"
	case ExtensionFailed:
		return "failed"
	}
	return fmt.Sprintf("state(%d)", int(s))
}

// Extension describes an installed extension.
type Extension struct {
	ID, Name, Version string
	Build             uint64
	State             ExtensionState
	// Err is its last failure, such as why it is incompatible, or why its newest build was rolled back while an older one runs.
	Err error
	// Pending is the build that is tried the next time it is activated, nil without one.
	Pending *SlotInfo
}

// Extensions are the extensions installed in an app: signed packages, each with its own update, trial and rollback as Client gives an app's, activated with the app's API object in a sandbox of its own. Its methods are safe from any goroutine but for Activate and View, which run on the engine's. Install, Update, Remove and Check verify, read, write or download, so call them off the engine's goroutine; List never waits for them.
type Extensions struct {
	cfg   ExtensionsConfig
	host  nsgopkg.ExtensionHost
	trust *nsgopkg.Trust

	// ops has Install, Update and Remove change what is installed one at a time, and guards index. It is held while packages are verified and written, so nothing on the engine's goroutine takes it.
	ops   sync.Mutex
	index extensionIndex

	// mu guards what follows and the extensions' fields. It is held for moments only, never over a file, a verification or a client's lock, and is taken after ops.
	mu     sync.Mutex
	loaded map[string]*extension
	active *activation
}

// extensionIndex is what is kept of all extensions, by ID.
type extensionIndex struct {
	// Installed are the feeds their packages name, empty for none.
	Installed map[string]string `json:"installed,omitempty"`
	// Removed are those the app ships that were removed, which stay so.
	Removed []string `json:"removed,omitempty"`
}

type extension struct {
	id     string
	client *Client
	state  ExtensionState
	err    error
	// running is the package its runtime runs, and scope its scope.
	running *nsgopkg.Package
	scope   *core.Scope
}

// OpenExtensions opens the extensions kept in c.Dir and installs those the app ships. One of these that is refused does not fail it: List says why. It reads, hashes and writes packages, so call it before the app starts or off the engine's goroutine.
func OpenExtensions(c ExtensionsConfig) (*Extensions, error) {
	d := declared
	c.AppID, c.API, c.Feed = cmp.Or(c.AppID, d.AppID), cmp.Or(c.API, d.API), cmp.Or(c.Feed, d.Feed)
	c.Grant = cmp.Or(c.Grant, d.Grant)
	if len(c.Roots) == 0 {
		c.Roots = d.Roots
	}
	if c.Packages == nil {
		c.Packages = d.Packages
	}
	if c.Dir == "" || c.AppID == "" {
		return nil, fmt.Errorf("%w: extensions need Dir and AppID", ErrConfig)
	}
	if _, _, err := nsgopkg.ParseAPI(c.API); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrConfig, err)
	}
	if len(c.Roots) == 0 {
		return nil, fmt.Errorf("%w: extensions need a root public key", ErrConfig)
	}
	trust, err := openTrust(c.Dir, c.Roots, c.RequireFreshRevocations)
	if err != nil {
		return nil, err
	}
	x := &Extensions{cfg: c, trust: trust, loaded: map[string]*extension{},
		host: nsgopkg.ExtensionHost{App: c.AppID, API: c.API, Grant: c.Grant}}
	data, err := readBlob(c.Dir, extensionsFile)
	if err == nil {
		err = json.Unmarshal(data, &x.index)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("ota: read the extensions: %w", err)
	}
	for id, feed := range x.index.Installed {
		e, err := x.open(id, feed)
		if err != nil {
			return nil, err
		}
		x.loaded[id] = e
	}
	for _, data := range c.Packages {
		x.ship(data)
	}
	return x, nil
}

// ship installs a package the app ships, unless it was removed.
func (x *Extensions) ship(data []byte) {
	info, err := nsgopkg.Inspect(data)
	if err != nil {
		// Nothing says whose it is; the build verified it.
		return
	}
	id := info.App.ID
	if slices.Contains(x.index.Removed, id) {
		return
	}
	if _, err := x.install(data); err != nil && !errors.Is(err, nsgopkg.ErrRollback) {
		e := x.loaded[id]
		if e == nil {
			e = &extension{id: id}
			x.loaded[id] = e
		}
		if e.err = err; e.client == nil {
			e.state = failedState(err)
		}
	}
}

func failedState(err error) ExtensionState {
	if errors.Is(err, nsgopkg.ErrIncompatible) {
		return ExtensionIncompatible
	}
	return ExtensionFailed
}

// open is the extension id, with its client, whose updates come from the app's feed or else from feed, its own. One that was not installed is not in x.loaded yet.
func (x *Extensions) open(id, feed string) (*extension, error) {
	if e, err := x.lookup(id); err == nil {
		if x.cfg.Feed == "" && feed != "" {
			e.client.setManifestURL(feed)
		}
		return e, nil
	}
	if x.cfg.Feed != "" {
		feed = strings.ReplaceAll(x.cfg.Feed, "{id}", url.PathEscape(id))
	}
	client, err := Open(Config{Dir: filepath.Join(x.cfg.Dir, "installed", id), AppID: id, Roots: x.cfg.Roots, ManifestURL: feed,
		Channel: x.cfg.Channel, RevocationsURL: x.cfg.RevocationsURL, HTTPClient: x.cfg.HTTPClient,
		MaxManifestSize: x.cfg.MaxManifestSize, MaxPackageSize: x.cfg.MaxPackageSize, host: &x.host, trust: x.trust})
	if err != nil {
		return nil, err
	}
	return &extension{id: id, client: client}, nil
}

func (x *Extensions) saveIndex() error {
	data, err := json.MarshalIndent(x.index, "", "  ")
	if err != nil {
		return err
	}
	return writeBlobAtomic(x.cfg.Dir, extensionsFile, append(data, '\n'))
}

// lookup is the installed extension id.
func (x *Extensions) lookup(id string) (*extension, error) {
	x.mu.Lock()
	defer x.mu.Unlock()
	if e := x.loaded[id]; e != nil && e.client != nil {
		return e, nil
	}
	return nil, fmt.Errorf("%w: %s", ErrNoExtension, id)
}

// Trust returns the store that verifies the extensions, apart from the app's own.
func (x *Extensions) Trust() *nsgopkg.Trust { return x.trust }

// List describes the installed extensions, by ID, with those the app ships that were refused.
func (x *Extensions) List() []Extension {
	x.mu.Lock()
	defer x.mu.Unlock()
	var out []Extension
	for _, id := range slices.Sorted(maps.Keys(x.loaded)) {
		e := x.loaded[id]
		d := Extension{ID: id, State: e.state, Err: e.err}
		if e.client != nil {
			s := e.client.Status()
			d.Pending = s.Pending
			if slot := cmp.Or(s.Trial, s.Current, s.Pending); slot != nil {
				d.Name, d.Version, d.Build = slot.Name, slot.Version, slot.Build
			}
		}
		if p := e.running; p != nil {
			d.Name, d.Version, d.Build = p.App.Name, p.App.Version, p.App.Build
		}
		out = append(out, d)
	}
	return out
}

// Install verifies the extension package data and installs it, to run the next time the extensions are activated. It refuses, with nsgopkg.ErrIncompatible, one that does not fit the app.
func (x *Extensions) Install(data []byte) (*InstallResult, error) {
	x.ops.Lock()
	defer x.ops.Unlock()
	return x.install(data)
}

func (x *Extensions) install(data []byte) (*InstallResult, error) {
	p, err := x.trust.Verify(data)
	if err != nil {
		return nil, err
	}
	if err := x.host.Check(&p.Info); err != nil {
		return nil, err
	}
	id := p.App.ID
	if id != filepath.Base(id) || strings.Contains(id, `\`) || id == "." || id == ".." {
		return nil, fmt.Errorf("%w: %q is not an extension's ID", nsgopkg.ErrFormat, id)
	}
	e, err := x.open(id, p.Extension.Feed)
	if err != nil {
		return nil, err
	}
	res, err := e.client.InstallPackage(data)
	if err != nil {
		return nil, err
	}
	x.mu.Lock()
	x.loaded[id] = e
	x.mu.Unlock()
	return res, x.record(id, p.Extension.Feed)
}

// record keeps that the extension id is installed, with the feed its package names.
func (x *Extensions) record(id, feed string) error {
	if have, ok := x.index.Installed[id]; ok && have == feed {
		return nil
	}
	old := x.index
	x.index.Installed = maps.Clone(old.Installed)
	if x.index.Installed == nil {
		x.index.Installed = map[string]string{}
	}
	x.index.Installed[id] = feed
	x.index.Removed = slices.DeleteFunc(slices.Clone(old.Removed), func(r string) bool { return r == id })
	if err := x.saveIndex(); err != nil {
		x.index = old
		return err
	}
	return nil
}

// Remove uninstalls the extension id, unloading it when it runs. One the app ships stays removed until Install installs it again.
func (x *Extensions) Remove(id string) error {
	x.ops.Lock()
	defer x.ops.Unlock()
	e, err := x.lookup(id)
	if err != nil {
		return err
	}
	old := x.index
	x.index.Installed = maps.Clone(old.Installed)
	delete(x.index.Installed, id)
	x.index.Removed = append(slices.Clone(old.Removed), id)
	if err := x.saveIndex(); err != nil {
		x.index = old
		return err
	}
	x.mu.Lock()
	delete(x.loaded, id)
	a, scope := x.active, e.scope
	e.scope, e.running = nil, nil
	x.mu.Unlock()
	if a != nil && scope != nil {
		a.cx.Post(func() {
			scope.Dispose()
			a.changed.Update(func(n int) int { return n + 1 })
		})
	}
	return e.client.clear()
}

// Check fetches the signed manifest of the installed extension id's newest build, from the app's feed or the extension's own.
func (x *Extensions) Check(ctx context.Context, id string) (*nsgopkg.Manifest, error) {
	e, err := x.lookup(id)
	if err != nil {
		return nil, err
	}
	return e.client.Check(ctx)
}

// Update downloads the installed extension id's newest build, when it is newer, to be tried the next time the extensions are activated.
func (x *Extensions) Update(ctx context.Context, id string) (*InstallResult, error) {
	e, err := x.lookup(id)
	if err != nil {
		return nil, err
	}
	res, err := e.client.CheckAndInstall(ctx)
	if errors.Is(err, errRemoved) {
		return nil, fmt.Errorf("%w: %s", ErrNoExtension, id)
	}
	if err != nil || res.Status != StatusInstalled {
		return res, err
	}
	x.ops.Lock()
	defer x.ops.Unlock()
	if now, err := x.lookup(id); err != nil || now != e {
		// It was removed since, and what was downloaded with it.
		return nil, fmt.Errorf("%w: %s", ErrNoExtension, id)
	}
	feed := res.Package.Extension.Feed
	if _, err := x.open(id, feed); err != nil {
		return nil, err
	}
	return res, x.record(id, feed)
}

// ActivateOptions is what extensions are activated with.
type ActivateOptions struct {
	// Values and Methods make the API object, as tsx.ExtensionHost's.
	Values  map[string]any
	Methods map[string]func(*tsx.ExtensionCall)
	// IDs are the extensions to activate, in order; nil activates all, by ID.
	IDs []string
	// Sandbox gives their limits and the Go modules they import. The extension's package and the app's grant decide its capabilities.
	Sandbox tsx.Sandbox
	// Timeout is how long an activate may take, DefaultActivateTimeout when 0.
	Timeout time.Duration
	// OnError hears on the engine goroutine what an extension throws, as it is activated or later, and why one is not loaded.
	OnError func(id string, err error)
	// OnDone hears on the engine goroutine that every extension was activated or failed to be.
	OnDone func()
}

// activation is the extensions active under a scope.
type activation struct {
	x       *Extensions
	cx      *core.Scope
	o       ActivateOptions
	changed *core.Signal[int]
	closed  atomic.Bool
}

// Activate calls the activate each extension's entry exports as its default, with the app's API object, one after another, each in a sandbox of its own under cx until cx ends. What one throws goes to OnError and never stops the others or reaches a core.Catch of the app's. A build that never ran before is on trial until its activate finished: when it throws, or the app ends meanwhile, the extension goes back to its last build, and that build never runs again. It returns at once: packages are verified off the engine's goroutine, on which it is called, and with ExtensionsConfig.App the extensions wait until the app's own launch is not on trial.
func (x *Extensions) Activate(cx *core.Scope, o ActivateOptions) error {
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.active != nil {
		return ErrActive
	}
	a := &activation{x: x, cx: cx, o: o, changed: core.NewSignal(cx, 0)}
	x.active = a
	cx.Cleanup(a.close)
	followDev(a)
	ids := o.IDs
	if ids == nil {
		ids = slices.Sorted(maps.Keys(x.loaded))
		for id := range devExtensions {
			if x.loaded[id] == nil {
				ids = append(ids, id)
			}
		}
		slices.Sort(ids)
	}
	ctx := cx.Context()
	go func() {
		if app := x.cfg.App; app != nil {
			select {
			case <-app.settled:
			case <-ctx.Done():
				return
			}
		}
		a.next(slices.Clone(ids))
	}()
	return nil
}

// close ends the activation with its scope. A trial it cut short is not a failure.
func (a *activation) close() {
	x := a.x
	var clients []*Client
	defer func() {
		for _, c := range clients {
			c.restart()
		}
	}()
	x.mu.Lock()
	defer x.mu.Unlock()
	a.closed.Store(true)
	x.active = nil
	for _, e := range x.loaded {
		if e.client != nil {
			clients = append(clients, e.client)
		}
		if e.state == ExtensionTrial || e.state == ExtensionRunning {
			e.state = ExtensionInstalled
		}
		e.running, e.scope = nil, nil
	}
}

// next activates the first of ids, then the rest. It runs off the engine's goroutine.
func (a *activation) next(ids []string) {
	if a.closed.Load() {
		return
	}
	if len(ids) == 0 {
		a.cx.Post(func() {
			if a.o.OnDone != nil {
				a.o.OnDone()
			}
		})
		return
	}
	id := ids[0]
	then := func() { go a.next(ids[1:]) }
	if p := a.x.devPackage(id); p != nil {
		a.cx.Post(func() { a.start(a.dev(id), p, false, then) })
		return
	}
	e, err := a.x.lookup(id)
	if err != nil {
		a.cx.Post(func() {
			if a.x.refused(id) == nil {
				a.report(id, err)
			}
			then()
		})
		return
	}
	launch, err := e.client.Prepare()
	if a.closed.Load() {
		// close may have come before the trial was marked.
		e.client.restart()
		return
	}
	a.cx.Post(func() {
		if err = cmp.Or(err, launch.failure); err != nil {
			a.fail(e, err, failedState(err))
		}
		switch {
		case launch.Package != nil:
			a.start(e, launch.Package, launch.Mode == ModeTrial, then)
			return
		case err == nil:
			a.fail(e, errNoBuild, ExtensionFailed)
		}
		then()
	})
}

// errNoBuild is why an extension whose every build failed before does not run.
var errNoBuild = errors.New("ota: every installed build of the extension failed")

// devPackage is the extension id as nsgo dev compiled it last, nil for one it does not.
func (x *Extensions) devPackage(id string) *nsgopkg.Package {
	x.mu.Lock()
	defer x.mu.Unlock()
	return devExtensions[id]
}

// dev is the entry of an extension nsgo dev compiles.
func (a *activation) dev(id string) *extension {
	a.x.mu.Lock()
	defer a.x.mu.Unlock()
	e := a.x.loaded[id]
	if e == nil {
		e = &extension{id: id}
		a.x.loaded[id] = e
	}
	return e
}

// refused is why the shipped extension id was refused as the extensions were opened.
func (x *Extensions) refused(id string) error {
	x.mu.Lock()
	defer x.mu.Unlock()
	if e := x.loaded[id]; e != nil {
		return e.err
	}
	return nil
}

func (a *activation) report(id string, err error) {
	if a.o.OnError != nil && err != nil {
		a.o.OnError(id, err)
	}
}

// fail records why e is in state, and reports it, unless e was removed.
func (a *activation) fail(e *extension, err error, state ExtensionState) {
	if a.set(e, state, err, nil, nil) {
		a.report(e.id, err)
	}
}

// set records what e is doing, keeping its last failure while err is nil, and has its views follow. It reports whether e is still installed; one that was removed does nothing.
func (a *activation) set(e *extension, state ExtensionState, err error, running *nsgopkg.Package, scope *core.Scope) bool {
	a.x.mu.Lock()
	if a.x.loaded[e.id] != e {
		a.x.mu.Unlock()
		return false
	}
	e.state, e.running, e.scope = state, running, scope
	if err != nil {
		e.err = err
	}
	a.x.mu.Unlock()
	a.changed.Update(func(n int) int { return n + 1 })
	return true
}

// host is what the extensions run in.
func (a *activation) host() *tsx.ExtensionHost {
	return &tsx.ExtensionHost{ExtensionHost: a.x.host, Values: a.o.Values, Methods: a.o.Methods}
}

// start loads p and activates it, then calls then once: after p's activate finished, or after the extension's last build did when p, on trial, failed.
func (a *activation) start(e *extension, p *nsgopkg.Package, trial bool, then func()) {
	state := ExtensionRunning
	if trial {
		state = ExtensionTrial
	}
	// Child and Load make what the running scope owns, whichever scope they are given: Run makes the extension's the app's, and its runtime the extension's, so that disposing inner ends it.
	var inner *core.Scope
	a.cx.Run(func() { inner = a.cx.Child() })
	if !a.set(e, state, nil, p, inner) {
		// It was removed since its package was read.
		inner.Dispose()
		then()
		return
	}
	// over is set once activate finished, and failed once it did with an error, which finish handles alone: unloading the runtime tells OnStop of a limit it ran past too.
	over, failed := false, false
	finish := func(err error) {
		if over {
			return
		}
		over = true
		if inner.Disposed() || errors.Is(err, tsx.ErrPluginClosed) {
			// The app closed, or it was removed or replaced, before it finished, which says nothing of the build.
			then()
			return
		}
		if err != nil {
			failed = true
			inner.Dispose()
			a.fail(e, err, ExtensionFailed)
		}
		switch {
		case trial:
			go a.decide(e, p, inner, err, then)
			return
		case err == nil:
			a.set(e, ExtensionRunning, nil, p, inner)
		}
		then()
	}
	s := a.o.Sandbox
	s.Extension = a.host()
	s.Capabilities, s.Grant = nil, nil
	s.OnError = func(err error) { a.report(e.id, err) }
	s.OnStop = func(err error) {
		if errors.Is(err, tsx.ErrPluginClosed) || !over || failed || inner.Disposed() {
			return
		}
		a.fail(e, err, ExtensionFailed)
		inner.Dispose()
	}
	var plugin *tsx.Plugin
	var err error
	inner.Run(func() { plugin, err = tsx.Load(inner, p, s) })
	if err != nil {
		finish(err)
		return
	}
	inner.Run(func() {
		stop := inner.AfterFunc(cmp.Or(a.o.Timeout, DefaultActivateTimeout), func() { finish(ErrActivateTimeout) })
		plugin.Activate(func(err error) {
			stop()
			finish(err)
		})
	})
}

// decide records whether p, e's build on trial that runs under inner, activated or failed with err, then goes on: with the extension's last build when p does not stay. It runs off the engine's goroutine, as the last build is read and verified anew.
func (a *activation) decide(e *extension, p *nsgopkg.Package, inner *core.Scope, err error, then func()) {
	var unhealthy, rejected error
	if err == nil {
		// A build that cannot be recorded as healthy, such as one revoked meanwhile, does not stay.
		unhealthy = e.client.ConfirmHealthy()
	}
	var last *nsgopkg.Package
	if err != nil || unhealthy != nil {
		last, rejected = e.client.RejectTrial()
	}
	a.cx.Post(func() {
		if unhealthy != nil && !inner.Disposed() {
			inner.Dispose()
			a.fail(e, unhealthy, ExtensionFailed)
		}
		a.report(e.id, rejected)
		switch {
		case last != nil:
			a.start(e, last, false, then)
			return
		case err == nil && unhealthy == nil && !inner.Disposed():
			a.set(e, ExtensionRunning, nil, p, inner)
		}
		then()
	})
}

// View shows the component export of the running extension id's entry, with props, JSON's, and the app's API object as its host prop, in a sandbox and with state of its own. Place it once Activate was called. It shows nothing while the extension does not run, and once what it shows threw, which goes to OnError.
func (x *Extensions) View(id, export string, props map[string]any) core.Node {
	return extensionView{x, id, export, props}
}

type extensionView struct {
	x          *Extensions
	id, export string
	props      map[string]any
}

// Render implements core.Node.
func (v extensionView) Render(cx *core.Scope) core.Node {
	x := v.x
	x.mu.Lock()
	a := x.active
	x.mu.Unlock()
	if a == nil {
		return nil
	}
	// Another extension's change leaves the view, with its state, as it is.
	running := core.NewMemo(cx, func() *nsgopkg.Package {
		a.changed.Get()
		x.mu.Lock()
		defer x.mu.Unlock()
		if e := x.loaded[v.id]; e != nil && e.state == ExtensionRunning {
			return e.running
		}
		return nil
	})
	return core.Dynamic(func(*core.Scope) core.Node {
		p := running.Get()
		if p == nil {
			return nil
		}
		s := a.o.Sandbox
		s.Extension = a.host()
		s.Capabilities, s.Grant = nil, nil
		return core.Catch{
			Try: tsx.View{Package: p, Export: v.export, Props: v.props, Sandbox: s}.Render,
			Fallback: func(_ *core.Scope, err error, _ func()) core.Node {
				a.report(v.id, err)
				return nil
			},
		}
	})
}
