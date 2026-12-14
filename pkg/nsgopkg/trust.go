package nsgopkg

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"sync"
)

// A Trust verifies packages: it holds the roots an app trusts, each root's newest revocation list and the highest build accepted of each app. Its methods may be called from any goroutine; verifying hashes the whole package, so call Verify off the engine's.
type Trust struct {
	mu           sync.Mutex
	roots        []ed25519.PublicKey
	state        trustState
	dir          string
	requireFresh bool
}

type trustState struct {
	// Lists holds each root's newest revocation list, by the root's key ID.
	Lists  map[string]*Revocations `json:"revocationLists,omitempty"`
	Builds map[string]uint64       `json:"builds,omitempty"`
	// Revocations is the one list a state written before lists were kept per root holds, which OpenTrust files under the root that signed it.
	Revocations *Revocations `json:"revocations,omitempty"`
}

// NewTrust returns a Trust whose state lasts as long as it does.
func NewTrust() *Trust {
	return &Trust{state: trustState{Lists: map[string]*Revocations{}, Builds: map[string]uint64{}}}
}

// OpenTrust returns a Trust whose state is kept in dir, made when first written, so rollback protection and revocations survive restarts. On the web, which has no files, the page's localStorage keeps it under a key of dir's.
func OpenTrust(dir string) (*Trust, error) {
	t := NewTrust()
	t.dir = dir
	data, err := readState(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return t, nil
	}
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrState, err)
	}
	if err := json.Unmarshal(data, &t.state); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrState, err)
	}
	if t.state.Lists == nil {
		t.state.Lists = map[string]*Revocations{}
	}
	if t.state.Builds == nil {
		t.state.Builds = map[string]uint64{}
	}
	// A signed list names its signer, and is checked against that root whenever it is used.
	if old := t.state.Revocations; old != nil {
		if _, ok := t.state.Lists[old.s.Signer]; !ok {
			t.state.Lists[old.s.Signer] = old
		}
		t.state.Revocations = nil
	}
	return t, nil
}

// AddRoot trusts the certificates root signs, and its revocation lists.
func (t *Trust) AddRoot(root ed25519.PublicKey) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if !slices.ContainsFunc(t.roots, func(r ed25519.PublicKey) bool { return r.Equal(root) }) {
		t.roots = append(t.roots, root)
	}
}

// RequireFreshRevocations has Verify, Accept, CheckKey and CheckDigest refuse with ErrExpired while a trusted root's newest revocation list has passed its NotAfter, or the Trust holds no list of that root at all, until UpdateRevocations takes a current one: a host that requires fresh lists cannot tell a root that never published one from a feed that never arrived, so it requires a list of every root it trusts. Without it, Verify reports the roots whose list expired in Package.ExpiredRevocations, and a root without a list revokes nothing.
func (t *Trust) RequireFreshRevocations(require bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.requireFresh = require
}

// UpdateRevocations takes list when a trusted root signed it and it is newer than the list of that root the Trust holds. A root's lists replace only its own, so while several roots are trusted, as when they rotate, none undoes what another revoked. If saving fails, the previous list stays in force and the update may be retried.
func (t *Trust) UpdateRevocations(list *Revocations) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	info, err := list.Verify(t.roots...)
	if err != nil {
		return err
	}
	signer := list.s.Signer
	held, had := t.state.Lists[signer]
	if had {
		if have, err := held.Verify(t.roots...); err == nil && info.Sequence <= have.Sequence {
			return fmt.Errorf("%w: list %d, where the Trust holds %d of root %s", ErrStale, info.Sequence, have.Sequence, signer)
		}
	}
	t.state.Lists[signer] = list
	if err := t.save(); err != nil {
		if had {
			t.state.Lists[signer] = held
		} else {
			delete(t.state.Lists, signer)
		}
		return err
	}
	return nil
}

// revoked is what the lists of the roots still trusted revoke together.
type revoked struct {
	keys, packages []string
	// expired names the roots whose list has passed its NotAfter, and missing those the Trust holds no list of.
	expired, missing []string
}

func (t *Trust) revoked() revoked {
	var r revoked
	for _, root := range t.roots {
		id := KeyID(root)
		list, ok := t.state.Lists[id]
		if !ok {
			r.missing = append(r.missing, id)
			continue
		}
		info, err := list.Verify(root)
		if err != nil {
			r.missing = append(r.missing, id)
			continue
		}
		r.keys = append(r.keys, info.Keys...)
		r.packages = append(r.packages, info.Packages...)
		if info.expired() {
			r.expired = append(r.expired, id)
		}
	}
	return r
}

func (r revoked) checkFresh(requireFresh bool) error {
	if requireFresh && len(r.expired) > 0 {
		return fmt.Errorf("%w: root %s", ErrExpired, r.expired[0])
	}
	if requireFresh && len(r.missing) > 0 {
		return fmt.Errorf("%w: root %s has no revocation list", ErrExpired, r.missing[0])
	}
	return nil
}

func (r revoked) checkKeyID(requireFresh bool, id string) error {
	if err := r.checkFresh(requireFresh); err != nil {
		return err
	}
	if slices.Contains(r.keys, id) {
		return fmt.Errorf("%w: release key %s", ErrRevoked, id)
	}
	return nil
}

func (r revoked) checkKey(requireFresh bool, key ed25519.PublicKey) error {
	if len(key) != ed25519.PublicKeySize {
		return fmt.Errorf("%w: the release key is %d bytes", ErrKey, len(key))
	}
	return r.checkKeyID(requireFresh, KeyID(key))
}

func (r revoked) checkDigestHex(requireFresh bool, sum string) error {
	if err := r.checkFresh(requireFresh); err != nil {
		return err
	}
	if slices.Contains(r.packages, sum) {
		return fmt.Errorf("%w: package %s", ErrRevoked, sum)
	}
	return nil
}

func (r revoked) checkDigest(requireFresh bool, digest []byte) error {
	if len(digest) != sha256.Size {
		return fmt.Errorf("%w: digest is %d bytes, not %d", ErrFormat, len(digest), sha256.Size)
	}
	return r.checkDigestHex(requireFresh, hex.EncodeToString(digest))
}

// check refuses a package r revokes, and every package while a root's list expired or is missing if fresh ones are required.
func (r revoked) check(requireFresh bool, p *Package) error {
	if err := r.checkKeyID(requireFresh, p.KeyID); err != nil {
		return err
	}
	return r.checkDigestHex(requireFresh, p.SHA256)
}

// CheckKey reports whether the trust store's current revocations cover key, or
// whether a trusted root's revocation list has expired or is missing while
// RequireFreshRevocations is set.
func (t *Trust) CheckKey(key ed25519.PublicKey) error {
	t.mu.Lock()
	r := t.revoked()
	requireFresh := t.requireFresh
	t.mu.Unlock()
	return r.checkKey(requireFresh, key)
}

// CheckDigest reports whether the trust store's current revocations cover a
// 32-byte SHA-256 content digest, or whether a trusted root's revocation list
// has expired or is missing while RequireFreshRevocations is set.
func (t *Trust) CheckDigest(digest []byte) error {
	t.mu.Lock()
	r := t.revoked()
	requireFresh := t.requireFresh
	t.mu.Unlock()
	return r.checkDigest(requireFresh, digest)
}

// Verify checks a package: its certificate's root, its release key and itself not revoked by any trusted root's list, its signature, its certificate covering its app and signing time, its minimum runtime, its files' hashes and its build no older than one accepted before.
func (t *Trust) Verify(data []byte) (*Package, error) {
	t.mu.Lock()
	roots := slices.Clone(t.roots)
	r := t.revoked()
	requireFresh := t.requireFresh
	t.mu.Unlock()
	p, sum, err := open(data, roots, r)
	if err != nil {
		return nil, err
	}
	if err := r.checkDigest(requireFresh, sum[:]); err != nil {
		return nil, err
	}
	if accepted, ok := t.AcceptedBuild(p.App.ID); ok && p.App.Build < accepted {
		return nil, fmt.Errorf("%w: %s build %d, where build %d was accepted", ErrRollback, p.App.ID, p.App.Build, accepted)
	}
	p.ExpiredRevocations = r.expired
	return p, nil
}

// Accept records a package's build as the oldest its app may run from now on. A host accepts a package once it proved healthy, so until then the app may go back to what it accepted before. A package or key revoked since it was verified is not accepted. If saving fails, the previous build stays in force and acceptance may be retried.
func (t *Trust) Accept(p *Package) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if err := t.revoked().check(t.requireFresh, p); err != nil {
		return err
	}
	have, had := t.state.Builds[p.App.ID]
	if had && p.App.Build <= have {
		return nil
	}
	t.state.Builds[p.App.ID] = p.App.Build
	if err := t.save(); err != nil {
		if had {
			t.state.Builds[p.App.ID] = have
		} else {
			delete(t.state.Builds, p.App.ID)
		}
		return err
	}
	return nil
}

// AcceptedBuild is the highest build of app accepted.
func (t *Trust) AcceptedBuild(app string) (uint64, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	b, ok := t.state.Builds[app]
	return b, ok
}

// save writes the state whole.
func (t *Trust) save() error {
	if t.dir == "" {
		return nil
	}
	data, err := json.MarshalIndent(t.state, "", "  ")
	if err != nil {
		return err
	}
	if err := writeState(t.dir, data); err != nil {
		return fmt.Errorf("%w: %v", ErrState, err)
	}
	return nil
}
