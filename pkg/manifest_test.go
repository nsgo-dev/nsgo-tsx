package pkg_test

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-tsx/pkg"
)

func sampleManifest() pkg.Manifest {
	sum := sha256.Sum256([]byte("sample-package"))
	return pkg.Manifest{
		AppID:      "com.example.app",
		Version:    "1.2.0",
		Build:      42,
		MinRuntime: pkg.RuntimeVersion,
		URL:        "https://updates.example.com/app-1.2.0.nsgopkg",
		SHA256:     hex.EncodeToString(sum[:]),
		Size:       1024,
		Channel:    "stable",
		Notes:      "Bug fixes",
	}
}

func TestManifestRootSignedRoundTrip(t *testing.T) {
	root, err := pkg.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	otherRoot, err := pkg.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	rootPub := root.Public().(ed25519.PublicKey)
	otherPub := otherRoot.Public().(ed25519.PublicKey)

	want := sampleManifest()
	signed, err := pkg.SignManifest(root, want)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(signed)
	if err != nil {
		t.Fatal(err)
	}

	got, err := pkg.OpenManifest(data, []ed25519.PublicKey{rootPub})
	if err != nil {
		t.Fatal(err)
	}
	if got.AppID != want.AppID || got.Version != want.Version || got.Build != want.Build || got.URL != want.URL || got.SHA256 != want.SHA256 || got.Size != want.Size || got.Channel != want.Channel || got.Notes != want.Notes {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	if got.PublishedAt == 0 {
		t.Fatal("expected PublishedAt to be populated")
	}

	// Untrusted root is refused.
	if _, err := pkg.OpenManifest(data, []ed25519.PublicKey{otherPub}); !errors.Is(err, pkg.ErrUntrusted) {
		t.Fatalf("untrusted root: got %v, want ErrUntrusted", err)
	}

	// Tampered signature is refused.
	tampered := signed
	tampered.Signature = "AAAA" + tampered.Signature[4:]
	tData, _ := json.Marshal(tampered)
	if _, err := pkg.OpenManifest(tData, []ed25519.PublicKey{rootPub}); !errors.Is(err, pkg.ErrSignature) {
		t.Fatalf("tampered signature: got %v, want ErrSignature", err)
	}

	// Wrong document context is refused.
	wrongCtx, err := pkg.SignDocument(root, "app:other-v1", got)
	if err != nil {
		t.Fatal(err)
	}
	wData, _ := json.Marshal(wrongCtx)
	if _, err := pkg.OpenManifest(wData, []ed25519.PublicKey{rootPub}); !errors.Is(err, pkg.ErrSignature) {
		t.Fatalf("wrong context: got %v, want ErrSignature", err)
	}
}

func TestManifestReleaseCertAndRevocation(t *testing.T) {
	root, _ := pkg.GenerateKey()
	release, _ := pkg.GenerateKey()
	rootPub := root.Public().(ed25519.PublicKey)
	releasePub := release.Public().(ed25519.PublicKey)

	cert, err := pkg.Certify(root, releasePub, []string{"com.example.*"}, time.Now().Add(-time.Hour), time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	m := sampleManifest()
	signed, err := pkg.SignManifestWithCert(release, cert, m)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(signed)

	trust := pkg.NewTrust()
	trust.AddRoot(rootPub)

	got, err := trust.VerifyManifest(data)
	if err != nil {
		t.Fatalf("VerifyManifest: %v", err)
	}
	if got.Build != m.Build || got.Certificate == nil {
		t.Fatalf("got %+v", got)
	}

	// Revoking the release key rejects the manifest.
	rev, err := pkg.Revoke(root, 1, time.Time{}, []string{pkg.KeyID(releasePub)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := trust.UpdateRevocations(rev); err != nil {
		t.Fatal(err)
	}
	if _, err := trust.VerifyManifest(data); !errors.Is(err, pkg.ErrRevoked) {
		t.Fatalf("revoked release key: got %v, want ErrRevoked", err)
	}

	// Certificate for wrong app is refused on sign.
	otherApp := sampleManifest()
	otherApp.AppID = "org.other.app"
	if _, err := pkg.SignManifestWithCert(release, cert, otherApp); !errors.Is(err, pkg.ErrCertificate) {
		t.Fatalf("wrong app cert: got %v, want ErrCertificate", err)
	}
}

func TestManifestValidationAndExpiry(t *testing.T) {
	root, _ := pkg.GenerateKey()
	rootPub := root.Public().(ed25519.PublicKey)

	// Expired manifest is refused on OpenManifest.
	expired := sampleManifest()
	expired.PublishedAt = time.Now().Add(-2 * time.Hour).Unix()
	expired.ExpiresAt = time.Now().Add(-time.Hour).Unix()
	s, err := pkg.SignManifest(root, expired)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(s)
	if _, err := pkg.OpenManifest(data, []ed25519.PublicKey{rootPub}); !errors.Is(err, pkg.ErrExpired) {
		t.Fatalf("expired manifest: got %v, want ErrExpired", err)
	}

	// Invalid fields are refused on sign.
	badCases := []struct {
		name string
		edit func(*pkg.Manifest)
	}{
		{"zero build", func(m *pkg.Manifest) { m.Build = 0 }},
		{"bad url", func(m *pkg.Manifest) { m.URL = "file:///tmp/a.nsgopkg" }},
		{"bad sha256", func(m *pkg.Manifest) { m.SHA256 = "not-hex" }},
		{"bad minRuntime", func(m *pkg.Manifest) { m.MinRuntime = "1.2" }},
		{"bad appId", func(m *pkg.Manifest) { m.AppID = "com.example.*" }},
	}
	for _, tc := range badCases {
		m := sampleManifest()
		tc.edit(&m)
		if _, err := pkg.SignManifest(root, m); !errors.Is(err, pkg.ErrFormat) {
			t.Errorf("%s: got %v, want ErrFormat", tc.name, err)
		}
	}
}
