package ota

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/nsgo-dev/nsgo-tsx/pkg/nsgopkg"
)

const (
	stateFile           = "state.json"
	defaultManifestSize = 1 << 20  // 1 MiB
	defaultPackageSize  = 64 << 20 // 64 MiB
	defaultHTTPTimeout  = 30 * time.Second
)

// Errors returned by OTA operations.
var (
	ErrConfig          = errors.New("ota: invalid configuration")
	ErrAppMismatch     = errors.New("ota: app ID does not match host configuration")
	ErrChannelMismatch = errors.New("ota: manifest channel does not match host configuration")
	ErrDowngrade       = fmt.Errorf("ota: downgrade refused: %w", nsgopkg.ErrRollback)
	ErrTooLarge        = errors.New("ota: response exceeds size limit")
)

// Mode describes which TSX bundle a launch is running.
type Mode int

const (
	// ModeBuiltin means the app is running its embedded built-in bundle.
	ModeBuiltin Mode = iota
	// ModeCurrent means the app is running a previously confirmed OTA package.
	ModeCurrent
	// ModeTrial means the app is trialing a newly installed OTA package.
	ModeTrial
)

func (m Mode) String() string {
	switch m {
	case ModeBuiltin:
		return "builtin"
	case ModeCurrent:
		return "current"
	case ModeTrial:
		return "trial"
	default:
		return fmt.Sprintf("mode(%d)", int(m))
	}
}

// InstallStatus describes the outcome of Install / CheckAndInstall / InstallPackage.
type InstallStatus int

const (
	// StatusInstalled means a new package was verified and staged for the next launch.
	StatusInstalled InstallStatus = iota
	// StatusUpToDate means no newer package is available or the package is already staged.
	StatusUpToDate
	// StatusSkippedBad means the package's SHA-256 previously failed trial and was skipped.
	StatusSkippedBad
)

// Config configures an OTA Client.
type Config struct {
	// Dir is the directory where OTA state, staged packages, and trust state are stored.
	Dir string
	// AppID is the expected nsgopkg.App.ID of manifests and packages.
	AppID string
	// BuiltinBuild is the build number of the app's embedded built-in bundle.
	// Packages with Build <= BuiltinBuild are neither installed nor launched.
	BuiltinBuild uint64
	// Roots are the trusted Ed25519 root public keys.
	Roots []ed25519.PublicKey
	// ManifestURL is the HTTP(S) URL of the signed OTA manifest JSON.
	ManifestURL string
	// RevocationsURL is an optional HTTP(S) URL of a signed revocation list.
	RevocationsURL string
	// Channel, when non-empty, requires the manifest's Channel to match.
	Channel string
	// RequireFreshRevocations forwards to nsgopkg.Trust.RequireFreshRevocations.
	RequireFreshRevocations bool
	// HTTPClient is used for manifest, revocation, and package downloads.
	// When nil, a default client with a 30-second timeout is used.
	HTTPClient *http.Client
	// MaxManifestSize bounds manifest and revocation downloads (default 1 MiB).
	MaxManifestSize int64
	// MaxPackageSize bounds .nsgopkg downloads (default 64 MiB).
	MaxPackageSize int64

	// host, set by Extensions, has the client keep an extension of that app rather than the app's own packages, and trust is then the store its extensions share.
	host  *nsgopkg.ExtensionHost
	trust *nsgopkg.Trust
}

// Launch is the package selected by Prepare for the current app start.
type Launch struct {
	Mode Mode
	// Package is the verified OTA package for ModeCurrent or ModeTrial, and nil for ModeBuiltin.
	Package *nsgopkg.Package
	// RolledBack is the SHA-256 of a previous trial package that crashed or failed
	// verification and was discarded during Prepare, or empty if none.
	RolledBack string
	// failure is why a newer build than the one it selects is not run.
	failure error
}

// InstallResult reports the outcome of checking and staging an update.
type InstallResult struct {
	Status   InstallStatus
	Manifest *nsgopkg.Manifest
	Package  *nsgopkg.Info
}

// SlotInfo describes one installed or staged OTA package slot.
type SlotInfo struct {
	AppID   string `json:"appId"`
	Name    string `json:"name,omitempty"`
	Version string `json:"version"`
	Build   uint64 `json:"build"`
	SHA256  string `json:"sha256"`
	File    string `json:"file"`
}

// Status is a snapshot of the client's persisted OTA state.
type Status struct {
	Current   *SlotInfo
	Pending   *SlotInfo
	Trial     *SlotInfo
	BadHashes []string
}

type persistedState struct {
	Current   *SlotInfo `json:"current,omitempty"`
	Pending   *SlotInfo `json:"pending,omitempty"`
	Trial     *SlotInfo `json:"trial,omitempty"`
	BadHashes []string  `json:"badHashes,omitempty"`
}

// Client manages signed TSX OTA updates, atomic storage, trial promotion, and
// crash/error rollback for a single app. Its methods are safe for concurrent use.
type Client struct {
	mu       sync.Mutex
	cfg      Config
	trust    *nsgopkg.Trust
	state    persistedState
	prepared bool
	active   Launch
	// removed is set once clear took what the client kept: another client may keep the same extension there by then, so this one writes nothing more.
	removed bool
	// status is state as of the last unlock, for Status, which waits for no package being verified or written.
	status atomic.Pointer[persistedState]
	// settled is closed once the launch is known not to be, or no longer to be, on trial.
	settled     chan struct{}
	settledOnce sync.Once
}

// Open opens (or initializes) an OTA Client backed by cfg.Dir.
func Open(cfg Config) (*Client, error) {
	if cfg.Dir == "" {
		return nil, fmt.Errorf("%w: Dir is required", ErrConfig)
	}
	if cfg.AppID == "" {
		return nil, fmt.Errorf("%w: AppID is required", ErrConfig)
	}
	if len(cfg.Roots) == 0 {
		return nil, fmt.Errorf("%w: at least one root public key is required", ErrConfig)
	}
	if cfg.HTTPClient == nil {
		cfg.HTTPClient = &http.Client{Timeout: defaultHTTPTimeout}
	}
	if cfg.MaxManifestSize <= 0 {
		cfg.MaxManifestSize = defaultManifestSize
	}
	if cfg.MaxPackageSize <= 0 {
		cfg.MaxPackageSize = defaultPackageSize
	}
	trust := cfg.trust
	if trust == nil {
		var err error
		if trust, err = openTrust(cfg.Dir, cfg.Roots, cfg.RequireFreshRevocations); err != nil {
			return nil, err
		}
	}

	c := &Client{cfg: cfg, trust: trust, settled: make(chan struct{})}
	if err := c.loadStateLocked(); err != nil {
		return nil, err
	}
	c.publishLocked()
	return c, nil
}

// publishLocked has Status report the state.
func (c *Client) publishLocked() {
	s := c.state
	s.BadHashes = slices.Clone(s.BadHashes)
	c.status.Store(&s)
}

// unlock ends a change of the state.
func (c *Client) unlock() {
	c.publishLocked()
	c.mu.Unlock()
}

// openTrust opens the trust store kept in dir, with roots.
func openTrust(dir string, roots []ed25519.PublicKey, fresh bool) (*nsgopkg.Trust, error) {
	trust, err := nsgopkg.OpenTrust(filepath.Join(dir, "trust"))
	if err != nil {
		return nil, err
	}
	for _, r := range roots {
		trust.AddRoot(r)
	}
	trust.RequireFreshRevocations(fresh)
	return trust, nil
}

// fits refuses a package this client's app does not run: an extension, unless the client keeps an extension, which must fit its host.
func (c *Client) fits(p *nsgopkg.Info) error {
	if c.cfg.host != nil {
		return c.cfg.host.Check(p)
	}
	if p.Extension != nil {
		return fmt.Errorf("%w: %s is an extension of %s, not an app", nsgopkg.ErrIncompatible, p.App.ID, p.Extension.Host)
	}
	return nil
}

// settle says that the launch is not on trial.
func (c *Client) settle() { c.settledOnce.Do(func() { close(c.settled) }) }

// Trust returns the client's underlying nsgopkg.Trust store.
func (c *Client) Trust() *nsgopkg.Trust { return c.trust }

// UpdateRevocations applies a signed revocation list to the client's Trust store.
func (c *Client) UpdateRevocations(list *nsgopkg.Revocations) error {
	return c.trust.UpdateRevocations(list)
}

// IsBad reports whether sha256Hex was previously recorded as a failed trial package.
func (c *Client) IsBad(sha256Hex string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.isBadLocked(strings.ToLower(strings.TrimSpace(sha256Hex)))
}

// Status returns a snapshot of the current, pending, trial, and bad package records, as the last call that finished left them. It never waits for one that is verifying or writing a package.
func (c *Client) Status() Status {
	state := c.status.Load()
	var s Status
	if state.Current != nil {
		cp := *state.Current
		s.Current = &cp
	}
	if state.Pending != nil {
		cp := *state.Pending
		s.Pending = &cp
	}
	if state.Trial != nil {
		cp := *state.Trial
		s.Trial = &cp
	}
	s.BadHashes = slices.Clone(state.BadHashes)
	return s
}

// Prepare resolves which bundle this launch should run.
//
// If a previous launch entered trial and exited or crashed before
// ConfirmHealthy was called, Prepare records that trial's SHA-256 as bad,
// removes it, and rolls back to current (or the built-in bundle). If a valid
// pending package is staged, Prepare promotes it to trial and persists that
// state before returning it so a crash during startup is detected on the next
// launch. Subsequent calls on the same Client return the same Launch.
func (c *Client) Prepare() (Launch, error) {
	c.mu.Lock()
	defer c.unlock()
	if c.prepared {
		return c.active, nil
	}
	launch, err := c.prepareLocked()
	if err != nil || launch.Mode != ModeTrial {
		c.settle()
	}
	return launch, err
}

func (c *Client) prepareLocked() (Launch, error) {
	var (
		rolledBack string
		failure    error
	)

	// 1. Crash detection: a leftover Trial means the previous launch never confirmed health.
	if c.state.Trial != nil {
		old := c.state.Trial
		rolledBack, failure = old.SHA256, ErrCrashed
		c.markBadLocked(old.SHA256)
		c.state.Trial = nil
		if err := c.saveStateLocked(); err != nil {
			return Launch{}, err
		}
		c.removeIfUnreferencedLocked(old.File)
	}

	// 2. Promote Pending -> Trial before running any code from it. An extension its host does not fit now stays staged for one that does.
	unfit := c.unfitLocked(c.state.Pending)
	if unfit != nil {
		failure = unfit
	}
	if c.state.Pending != nil && unfit == nil {
		pending := c.state.Pending
		if c.isBadLocked(pending.SHA256) || pending.Build <= c.cfg.BuiltinBuild {
			c.state.Pending = nil
			if err := c.saveStateLocked(); err != nil {
				return Launch{}, err
			}
			c.removeIfUnreferencedLocked(pending.File)
		} else {
			c.state.Trial = pending
			c.state.Pending = nil
			if err := c.saveStateLocked(); err != nil {
				c.state.Pending = pending
				c.state.Trial = nil
				return Launch{}, err
			}
		}
	}

	// 3. Attempt to load and verify Trial.
	if c.state.Trial != nil {
		trial := c.state.Trial
		p, err := c.loadAndVerifySlotLocked(trial)
		if err == nil {
			c.active = Launch{Mode: ModeTrial, Package: p, RolledBack: rolledBack, failure: failure}
			c.prepared = true
			return c.active, nil
		}
		// Corrupted, revoked, or incompatible trial: mark bad and roll back.
		rolledBack, failure = trial.SHA256, err
		c.markBadLocked(trial.SHA256)
		c.state.Trial = nil
		_ = c.saveStateLocked()
		c.removeIfUnreferencedLocked(trial.File)
	}

	// 4. Fall back to Current if present and newer than BuiltinBuild.
	if c.state.Current != nil {
		cur := c.state.Current
		if cur.Build <= c.cfg.BuiltinBuild {
			c.state.Current = nil
			_ = c.saveStateLocked()
			c.removeIfUnreferencedLocked(cur.File)
		} else if p, err := c.loadAndVerifySlotLocked(cur); err == nil {
			// An extension its host does not fit stays installed.
			if err := c.fits(&p.Info); err != nil {
				failure = err
			} else {
				c.active = Launch{Mode: ModeCurrent, Package: p, RolledBack: rolledBack, failure: failure}
				c.prepared = true
				return c.active, nil
			}
		} else {
			// Current is missing, corrupted, or revoked: drop it and use built-in.
			failure = err
			c.state.Current = nil
			_ = c.saveStateLocked()
			c.removeIfUnreferencedLocked(cur.File)
		}
	}

	// 5. Built-in bundle fallback.
	c.active = Launch{Mode: ModeBuiltin, RolledBack: rolledBack, failure: failure}
	c.prepared = true
	return c.active, nil
}

// unfitLocked is why the intact package in s does not fit, nil when it does or cannot be read.
func (c *Client) unfitLocked(s *SlotInfo) error {
	if c.cfg.host == nil {
		return nil
	}
	p, err := c.loadAndVerifySlotLocked(s)
	if err != nil {
		return nil
	}
	return c.fits(&p.Info)
}

// restart has the next Prepare select a launch anew, as an extension's host closed: a trial that was not decided is put back to be tried again.
func (c *Client) restart() {
	c.mu.Lock()
	defer c.unlock()
	undecided := c.prepared && c.active.Mode == ModeTrial && c.state.Trial != nil
	c.prepared, c.active = false, Launch{}
	if !undecided {
		return
	}
	trial, pending := c.state.Trial, c.state.Pending
	if pending == nil {
		c.state.Pending = trial
	}
	c.state.Trial = nil
	if err := c.saveStateLocked(); err != nil {
		c.state.Trial, c.state.Pending = trial, pending
		return
	}
	c.removeIfUnreferencedLocked(trial.File)
}

// setManifestURL changes where updates come from, for an extension whose package names its feed.
func (c *Client) setManifestURL(url string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.cfg.ManifestURL = url
}

func (c *Client) manifestURL() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.cfg.ManifestURL
}

// errRemoved is what a client whose extension was removed refuses packages with.
var errRemoved = errors.New("ota: the extension was removed")

// clear removes everything the client keeps but its trust, whose floor still refuses older builds. The client keeps nothing from then on.
func (c *Client) clear() error {
	c.mu.Lock()
	defer c.unlock()
	c.removed = true
	old := c.state
	c.state, c.prepared, c.active = persistedState{}, false, Launch{}
	for _, s := range []*SlotInfo{old.Current, old.Pending, old.Trial} {
		if s != nil {
			if err := removeBlob(c.cfg.Dir, s.File); err != nil {
				return err
			}
		}
	}
	return removeBlob(c.cfg.Dir, stateFile)
}

// ConfirmHealthy promotes the currently running trial package to current and
// calls Trust.Accept to raise the minimum accepted build floor. It is a no-op
// when the launch is not in ModeTrial.
func (c *Client) ConfirmHealthy() error {
	c.mu.Lock()
	defer c.unlock()
	if !c.prepared || c.active.Mode != ModeTrial || c.active.Package == nil || c.state.Trial == nil {
		return nil
	}
	if err := c.trust.Accept(c.active.Package); err != nil {
		return err
	}
	oldCurrent := c.state.Current
	promoted := c.state.Trial
	c.state.Current = promoted
	c.state.Trial = nil
	if err := c.saveStateLocked(); err != nil {
		c.state.Current = oldCurrent
		c.state.Trial = promoted
		return err
	}
	c.active.Mode = ModeCurrent
	c.settle()
	if oldCurrent != nil {
		c.removeIfUnreferencedLocked(oldCurrent.File)
	}
	return nil
}

// RejectTrial discards the currently running trial package (for example when
// its entry module throws inside core.Catch), records its SHA-256 as bad so it
// will not be launched again, and returns the verified previous current package
// (or nil to fall back to the built-in bundle).
func (c *Client) RejectTrial() (*nsgopkg.Package, error) {
	c.mu.Lock()
	defer c.unlock()
	if !c.prepared || c.active.Mode != ModeTrial || c.state.Trial == nil {
		return nil, nil
	}
	bad := c.state.Trial
	c.markBadLocked(bad.SHA256)
	c.state.Trial = nil
	if err := c.saveStateLocked(); err != nil {
		return nil, err
	}
	c.removeIfUnreferencedLocked(bad.File)
	c.settle()

	if c.state.Current != nil && c.state.Current.Build > c.cfg.BuiltinBuild {
		if p, err := c.loadAndVerifySlotLocked(c.state.Current); err == nil {
			if err := c.fits(&p.Info); err != nil {
				c.active = Launch{Mode: ModeBuiltin, RolledBack: bad.SHA256, failure: err}
				return nil, nil
			}
			c.active = Launch{Mode: ModeCurrent, Package: p, RolledBack: bad.SHA256}
			return p, nil
		}
		old := c.state.Current
		c.state.Current = nil
		_ = c.saveStateLocked()
		c.removeIfUnreferencedLocked(old.File)
	}
	c.active = Launch{Mode: ModeBuiltin, RolledBack: bad.SHA256}
	return nil, nil
}

// Check fetches and verifies the signed OTA manifest from Config.ManifestURL.
func (c *Client) Check(ctx context.Context) (*nsgopkg.Manifest, error) {
	manifest := c.manifestURL()
	if manifest == "" {
		return nil, fmt.Errorf("%w: ManifestURL is required", ErrConfig)
	}
	if c.cfg.RevocationsURL != "" {
		if err := c.fetchRevocations(ctx, c.cfg.RevocationsURL); err != nil {
			return nil, err
		}
	}
	data, err := c.fetchBytes(ctx, manifest, c.cfg.MaxManifestSize)
	if err != nil {
		return nil, err
	}
	m, err := c.trust.VerifyManifest(data)
	if err != nil {
		return nil, err
	}
	if err := c.checkManifestMetadata(m); err != nil {
		return nil, err
	}
	if c.cfg.host != nil && m.Extension != nil {
		if err := c.fits(&nsgopkg.Info{App: nsgopkg.App{ID: m.AppID}, Extension: m.Extension}); err != nil {
			return nil, err
		}
	}
	return m, nil
}

// Install downloads, verifies, and stages the package described by m for the
// next launch. The currently running process is not replaced.
func (c *Client) Install(ctx context.Context, m *nsgopkg.Manifest) (*InstallResult, error) {
	if m == nil {
		return nil, fmt.Errorf("%w: nil manifest", nsgopkg.ErrFormat)
	}
	if err := c.checkManifestMetadata(m); err != nil {
		return nil, err
	}
	if m.RevocationsURL != "" {
		if err := c.fetchRevocations(ctx, m.RevocationsURL); err != nil {
			return nil, err
		}
	}

	c.mu.Lock()
	if status, err := c.checkCandidateLocked(m.Build, m.SHA256); err != nil || status != StatusInstalled {
		c.mu.Unlock()
		if err != nil {
			return nil, err
		}
		return &InstallResult{Status: status, Manifest: m}, nil
	}
	c.mu.Unlock()

	data, err := c.fetchBytes(ctx, m.URL, c.cfg.MaxPackageSize)
	if err != nil {
		return nil, err
	}
	if m.Size > 0 && uint64(len(data)) != m.Size {
		return nil, fmt.Errorf("%w: downloaded %d bytes, manifest says %d", nsgopkg.ErrIntegrity, len(data), m.Size)
	}
	sum := sha256.Sum256(data)
	gotHash := hex.EncodeToString(sum[:])
	if gotHash != strings.ToLower(m.SHA256) {
		return nil, fmt.Errorf("%w: downloaded sha256 %s, manifest says %s", nsgopkg.ErrIntegrity, gotHash, m.SHA256)
	}

	p, err := c.trust.Verify(data)
	if err != nil {
		return nil, err
	}
	if p.App.ID != m.AppID || p.App.Build != m.Build || p.App.Version != m.Version || p.SHA256 != strings.ToLower(m.SHA256) {
		return nil, fmt.Errorf("%w: package metadata does not match signed manifest", nsgopkg.ErrIntegrity)
	}

	if err := c.fits(&p.Info); err != nil {
		return nil, err
	}

	res, err := c.stageVerified(p, data)
	if err != nil {
		return nil, err
	}
	res.Manifest = m
	return res, nil
}

// CheckAndInstall fetches the signed manifest and installs the update for the
// next launch if a newer, valid, non-bad build is available.
func (c *Client) CheckAndInstall(ctx context.Context) (*InstallResult, error) {
	m, err := c.Check(ctx)
	if err != nil {
		return nil, err
	}
	return c.Install(ctx, m)
}

// InstallPackage verifies a locally supplied .nsgopkg byte slice against
// nsgopkg.Trust and stages it as pending for the next launch.
func (c *Client) InstallPackage(data []byte) (*InstallResult, error) {
	p, err := c.trust.Verify(data)
	if err != nil {
		return nil, err
	}
	if p.App.ID != c.cfg.AppID {
		return nil, fmt.Errorf("%w: got %q, want %q", ErrAppMismatch, p.App.ID, c.cfg.AppID)
	}
	if err := c.fits(&p.Info); err != nil {
		return nil, err
	}
	return c.stageVerified(p, data)
}

func (c *Client) stageVerified(p *nsgopkg.Package, data []byte) (*InstallResult, error) {
	c.mu.Lock()
	defer c.unlock()
	if c.removed {
		return nil, errRemoved
	}
	if status, err := c.checkCandidateLocked(p.App.Build, p.SHA256); err != nil || status != StatusInstalled {
		if err != nil {
			return nil, err
		}
		return &InstallResult{Status: status, Package: &p.Info}, nil
	}
	file := filepath.Join("packages", p.SHA256+".nsgopkg")
	if err := writeBlobAtomic(c.cfg.Dir, file, data); err != nil {
		return nil, err
	}
	oldPending := c.state.Pending
	c.state.Pending = &SlotInfo{
		AppID:   p.App.ID,
		Name:    p.App.Name,
		Version: p.App.Version,
		Build:   p.App.Build,
		SHA256:  p.SHA256,
		File:    file,
	}
	if err := c.saveStateLocked(); err != nil {
		c.state.Pending = oldPending
		c.removeIfUnreferencedLocked(file)
		return nil, err
	}
	if oldPending != nil {
		c.removeIfUnreferencedLocked(oldPending.File)
	}
	info := p.Info
	return &InstallResult{Status: StatusInstalled, Package: &info}, nil
}

func (c *Client) checkManifestMetadata(m *nsgopkg.Manifest) error {
	if m.AppID != c.cfg.AppID {
		return fmt.Errorf("%w: got %q, want %q", ErrAppMismatch, m.AppID, c.cfg.AppID)
	}
	if c.cfg.Channel != "" && m.Channel != c.cfg.Channel {
		return fmt.Errorf("%w: got %q, want %q", ErrChannelMismatch, m.Channel, c.cfg.Channel)
	}
	return nil
}

func (c *Client) checkCandidateLocked(build uint64, hash string) (InstallStatus, error) {
	hash = strings.ToLower(strings.TrimSpace(hash))
	if c.isBadLocked(hash) {
		return StatusSkippedBad, nil
	}
	floor := c.cfg.BuiltinBuild
	if accepted, ok := c.trust.AcceptedBuild(c.cfg.AppID); ok && accepted > floor {
		floor = accepted
	}
	if c.state.Current != nil && c.state.Current.Build > floor {
		floor = c.state.Current.Build
	}
	if c.state.Trial != nil && c.state.Trial.Build > floor {
		floor = c.state.Trial.Build
	}
	if build < floor {
		return StatusUpToDate, fmt.Errorf("%w: build %d is older than %d", ErrDowngrade, build, floor)
	}
	// An extension removed and installed again may come back at the build it had.
	removed := c.cfg.host != nil && c.state.Current == nil && c.state.Trial == nil && build > c.cfg.BuiltinBuild
	if build == floor && !removed {
		return StatusUpToDate, nil
	}
	if c.state.Pending != nil {
		if c.state.Pending.SHA256 == hash {
			return StatusUpToDate, nil
		}
		if build < c.state.Pending.Build {
			return StatusUpToDate, fmt.Errorf("%w: build %d is older than staged build %d", ErrDowngrade, build, c.state.Pending.Build)
		}
		if build == c.state.Pending.Build {
			return StatusUpToDate, nil
		}
	}
	return StatusInstalled, nil
}

func (c *Client) loadAndVerifySlotLocked(s *SlotInfo) (*nsgopkg.Package, error) {
	if s == nil || s.File == "" {
		return nil, fs.ErrNotExist
	}
	data, err := readBlob(c.cfg.Dir, s.File)
	if err != nil {
		return nil, err
	}
	p, err := c.trust.Verify(data)
	if err != nil {
		return nil, err
	}
	if p.App.ID != c.cfg.AppID {
		return nil, fmt.Errorf("%w: got %q, want %q", ErrAppMismatch, p.App.ID, c.cfg.AppID)
	}
	if p.SHA256 != s.SHA256 || p.App.Build != s.Build {
		return nil, fmt.Errorf("%w: stored package does not match state", nsgopkg.ErrIntegrity)
	}
	if p.App.Build <= c.cfg.BuiltinBuild {
		return nil, fmt.Errorf("%w: stored build %d is not newer than built-in %d", ErrDowngrade, p.App.Build, c.cfg.BuiltinBuild)
	}
	return p, nil
}

func (c *Client) fetchRevocations(ctx context.Context, url string) error {
	data, err := c.fetchBytes(ctx, url, c.cfg.MaxManifestSize)
	if err != nil {
		return err
	}
	list, err := nsgopkg.ParseRevocations(data)
	if err != nil {
		return err
	}
	if err := c.trust.UpdateRevocations(list); err != nil && !errors.Is(err, nsgopkg.ErrStale) {
		return err
	}
	return nil
}

func (c *Client) fetchBytes(ctx context.Context, url string, maxBytes int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.cfg.HTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("ota: GET %s: HTTP %d", url, resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxBytes {
		return nil, fmt.Errorf("%w: %s exceeds %d bytes", ErrTooLarge, url, maxBytes)
	}
	return data, nil
}

func (c *Client) loadStateLocked() error {
	data, err := readBlob(c.cfg.Dir, stateFile)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("ota: read state: %w", err)
	}
	if err := json.Unmarshal(data, &c.state); err != nil {
		return fmt.Errorf("ota: decode state: %w", err)
	}
	return nil
}

func (c *Client) saveStateLocked() error {
	data, err := json.MarshalIndent(c.state, "", "  ")
	if err != nil {
		return err
	}
	return writeBlobAtomic(c.cfg.Dir, stateFile, append(data, '\n'))
}

func (c *Client) isBadLocked(hash string) bool {
	return slices.Contains(c.state.BadHashes, hash)
}

func (c *Client) markBadLocked(hash string) {
	if hash != "" && !c.isBadLocked(hash) {
		c.state.BadHashes = append(c.state.BadHashes, hash)
	}
}

func (c *Client) removeIfUnreferencedLocked(file string) {
	if file == "" {
		return
	}
	if (c.state.Current != nil && c.state.Current.File == file) ||
		(c.state.Pending != nil && c.state.Pending.File == file) ||
		(c.state.Trial != nil && c.state.Trial.File == file) {
		return
	}
	_ = removeBlob(c.cfg.Dir, file)
}
