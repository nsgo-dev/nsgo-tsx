package nsgopkg

import (
	"crypto/ed25519"
	"encoding/hex"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"
)

// ManifestContext is the signing context for signed OTA update manifests
// (SignDocument / Signed.Open).
const ManifestContext = "app:nsgo-ota-v1"

// Manifest describes an available signed TSX OTA package for an app.
// It is carried inside a Signed document (SignDocument / Signed.Open) using
// ManifestContext, signed either directly by a root key (SignManifest) or by a
// certified release key (SignManifestWithCert).
type Manifest struct {
	// AppID is the target application identifier (must match the package's App.ID).
	AppID string `json:"appId"`
	// Version is the human-readable version string of the package.
	Version string `json:"version"`
	// Build is the monotonically increasing build number of the package.
	Build uint64 `json:"build"`
	// MinRuntime is the oldest runtime version the package runs on
	// (MAJOR.MINOR.PATCH); defaults to RuntimeVersion when empty on sign.
	MinRuntime string `json:"minRuntime"`
	// URL is the HTTP(S) download URL of the .nsgopkg file.
	URL string `json:"url"`
	// SHA256 is the lowercase hex SHA-256 of the .nsgopkg file.
	SHA256 string `json:"sha256"`
	// Size is the byte length of the .nsgopkg file when known (> 0).
	Size uint64 `json:"size,omitempty"`
	// Channel is an optional release channel name (such as "stable" or "beta").
	Channel string `json:"channel,omitempty"`
	// Notes is optional release notes for the update.
	Notes string `json:"notes,omitempty"`
	// PublishedAt is the Unix timestamp (seconds) when the manifest was signed.
	PublishedAt int64 `json:"publishedAt"`
	// ExpiresAt is an optional Unix timestamp (seconds) after which the manifest
	// is refused with ErrExpired. Zero means no expiry.
	ExpiresAt int64 `json:"expiresAt,omitempty"`
	// RevocationsURL is an optional HTTP(S) URL of a signed revocation list.
	RevocationsURL string `json:"revocationsUrl,omitempty"`
	// Extension is the package's, when it is an extension, so its host refuses one that does not fit before downloading it.
	Extension *Extension `json:"extension,omitempty"`
	// Certificate is present when the manifest was signed by a certified release
	// key rather than directly by a root key.
	Certificate *Certificate `json:"certificate,omitempty"`
}

// SignManifest signs m with a root key using SignDocument and ManifestContext.
// m.Certificate must be nil; use SignManifestWithCert to sign with a certified
// release key.
func SignManifest(root ed25519.PrivateKey, m Manifest) (Signed, error) {
	if m.Certificate != nil {
		return Signed{}, fmt.Errorf("%w: root-signed manifest must not carry a certificate", ErrFormat)
	}
	if err := prepareManifest(&m); err != nil {
		return Signed{}, err
	}
	return SignDocument(root, ManifestContext, m)
}

// SignManifestWithCert signs m with a release key certified by cert, using
// SignDocument and ManifestContext. It checks that cert covers m.AppID at
// m.PublishedAt so it refuses to sign what devices would refuse.
func SignManifestWithCert(key ed25519.PrivateKey, cert *Certificate, m Manifest) (Signed, error) {
	if cert == nil {
		return Signed{}, fmt.Errorf("%w: certificate is required", ErrCertificate)
	}
	if err := prepareManifest(&m); err != nil {
		return Signed{}, err
	}
	if err := checkSigner(key, cert, m.AppID, time.Unix(m.PublishedAt, 0)); err != nil {
		return Signed{}, err
	}
	m.Certificate = cert
	return SignDocument(key, ManifestContext, m)
}

func prepareManifest(m *Manifest) error {
	if m.MinRuntime == "" {
		m.MinRuntime = RuntimeVersion
	}
	if m.PublishedAt == 0 {
		m.PublishedAt = now().Unix()
	}
	m.SHA256 = strings.ToLower(strings.TrimSpace(m.SHA256))
	if err := validateManifest(m); err != nil {
		return err
	}
	if !versionAtLeast(RuntimeVersion, m.MinRuntime) {
		return fmt.Errorf("%w: the minimum runtime %s is newer than this one, %s", ErrFormat, m.MinRuntime, RuntimeVersion)
	}
	return nil
}

func validateManifest(m *Manifest) error {
	if err := checkApp(App{ID: m.AppID}); err != nil {
		return err
	}
	if m.Build == 0 {
		return fmt.Errorf("%w: manifest build must be positive", ErrFormat)
	}
	if _, ok := versionParts(m.MinRuntime); !ok {
		return fmt.Errorf("%w: the minimum runtime %q is not MAJOR.MINOR.PATCH", ErrFormat, m.MinRuntime)
	}
	if err := checkHTTPURL(m.URL, "url"); err != nil {
		return err
	}
	if m.RevocationsURL != "" {
		if err := checkHTTPURL(m.RevocationsURL, "revocationsUrl"); err != nil {
			return err
		}
	}
	if !isSHA256Hex(m.SHA256) {
		return fmt.Errorf("%w: manifest sha256 %q is not 64 hex characters", ErrFormat, m.SHA256)
	}
	if m.PublishedAt <= 0 {
		return fmt.Errorf("%w: manifest publishedAt must be positive", ErrFormat)
	}
	if m.Extension != nil {
		if err := m.Extension.Check(); err != nil {
			return err
		}
	}
	if m.ExpiresAt > 0 && m.ExpiresAt < m.PublishedAt {
		return fmt.Errorf("%w: manifest expiresAt precedes publishedAt", ErrFormat)
	}
	return nil
}

func checkHTTPURL(raw, field string) error {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("%w: manifest %s %q must be an http or https URL", ErrFormat, field, raw)
	}
	return nil
}

func isSHA256Hex(s string) bool {
	if len(s) != 64 {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}

// ParseSigned parses a JSON-encoded Signed envelope.
func ParseSigned(data []byte) (Signed, error) {
	var s Signed
	if err := decodeStrict(data, &s); err != nil {
		return Signed{}, err
	}
	if s.Body == "" || s.Signer == "" || s.Signature == "" {
		return Signed{}, fmt.Errorf("%w: incomplete signed document", ErrFormat)
	}
	return s, nil
}

// OpenManifest verifies a JSON-encoded signed OTA manifest against roots and
// returns the decoded Manifest. If the manifest was signed by a certified
// release key, its embedded certificate is verified against roots and checked
// for m.AppID at m.PublishedAt before verifying the document signature.
func OpenManifest(data []byte, roots []ed25519.PublicKey) (*Manifest, error) {
	return openManifest(data, roots, revoked{}, false)
}

// VerifyManifest verifies a JSON-encoded signed OTA manifest against the
// Trust's roots and revocation lists (checking release-key revocation and
// RequireFreshRevocations when applicable).
func (t *Trust) VerifyManifest(data []byte) (*Manifest, error) {
	t.mu.Lock()
	roots := slices.Clone(t.roots)
	r := t.revoked()
	requireFresh := t.requireFresh
	t.mu.Unlock()
	if err := r.checkFresh(requireFresh); err != nil {
		return nil, err
	}
	return openManifest(data, roots, r, true)
}

func openManifest(data []byte, roots []ed25519.PublicKey, r revoked, checkRevoked bool) (*Manifest, error) {
	s, err := ParseSigned(data)
	if err != nil {
		return nil, err
	}
	var m Manifest
	directRoot := false
	for _, root := range roots {
		if KeyID(root) == s.Signer {
			directRoot = true
			break
		}
	}
	if directRoot {
		if err := s.Open(ManifestContext, roots, &m); err != nil {
			return nil, err
		}
		if m.Certificate != nil {
			return nil, fmt.Errorf("%w: root-signed manifest must not carry a certificate", ErrFormat)
		}
	} else {
		var peek Manifest
		if err := s.unchecked(&peek); err != nil {
			return nil, err
		}
		if peek.Certificate == nil {
			return nil, fmt.Errorf("%w: key %s", ErrUntrusted, s.Signer)
		}
		cert, err := peek.Certificate.Verify(roots...)
		if err != nil {
			return nil, err
		}
		keyID := KeyID(cert.Key)
		if keyID != s.Signer {
			return nil, fmt.Errorf("%w: certificate certifies %s, not signer %s", ErrCertificate, keyID, s.Signer)
		}
		if checkRevoked {
			if err := r.checkKey(false, cert.Key); err != nil {
				return nil, err
			}
		}
		if err := s.Open(ManifestContext, []ed25519.PublicKey{cert.Key}, &m); err != nil {
			return nil, err
		}
		if err := cert.Covers(m.AppID, time.Unix(m.PublishedAt, 0)); err != nil {
			return nil, err
		}
	}
	if err := validateManifest(&m); err != nil {
		return nil, err
	}
	if m.ExpiresAt > 0 && now().Unix() > m.ExpiresAt {
		return nil, fmt.Errorf("%w: manifest expired at %s", ErrExpired, time.Unix(m.ExpiresAt, 0).UTC().Format(time.RFC3339))
	}
	m.SHA256 = strings.ToLower(m.SHA256)
	return &m, nil
}
