package nsgopkg_test

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-tsx/pkg/nsgopkg"
)

func sampleManifest() nsgopkg.Manifest {
	sum := sha256.Sum256([]byte("sample-package"))
	return nsgopkg.Manifest{
		AppID:      "com.example.app",
		Version:    "1.2.0",
		Build:      42,
		MinRuntime: nsgopkg.RuntimeVersion,
		URL:        "https://updates.example.com/app-1.2.0.nsgopkg",
		SHA256:     hex.EncodeToString(sum[:]),
		Size:       1024,
		Channel:    "stable",
		Notes:      "Bug fixes",
	}
}

func TestManifestRootSignedRoundTrip(t *testing.T) {
	root, err := nsgopkg.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	otherRoot, err := nsgopkg.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	rootPub := root.Public().(ed25519.PublicKey)
	otherPub := otherRoot.Public().(ed25519.PublicKey)

	want := sampleManifest()
	signed, err := nsgopkg.SignManifest(root, want)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(signed)
	if err != nil {
		t.Fatal(err)
	}

	got, err := nsgopkg.OpenManifest(data, []ed25519.PublicKey{rootPub})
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
	if _, err := nsgopkg.OpenManifest(data, []ed25519.PublicKey{otherPub}); !errors.Is(err, nsgopkg.ErrUntrusted) {
		t.Fatalf("untrusted root: got %v, want ErrUntrusted", err)
	}

	// Tampered signature is refused.
	tampered := signed
	tampered.Signature = "AAAA" + tampered.Signature[4:]
	tData, _ := json.Marshal(tampered)
	if _, err := nsgopkg.OpenManifest(tData, []ed25519.PublicKey{rootPub}); !errors.Is(err, nsgopkg.ErrSignature) {
		t.Fatalf("tampered signature: got %v, want ErrSignature", err)
	}

	// Wrong document context is refused.
	wrongCtx, err := nsgopkg.SignDocument(root, "app:other-v1", got)
	if err != nil {
		t.Fatal(err)
	}
	wData, _ := json.Marshal(wrongCtx)
	if _, err := nsgopkg.OpenManifest(wData, []ed25519.PublicKey{rootPub}); !errors.Is(err, nsgopkg.ErrSignature) {
		t.Fatalf("wrong context: got %v, want ErrSignature", err)
	}
}

func TestManifestReleaseCertAndRevocation(t *testing.T) {
	root, _ := nsgopkg.GenerateKey()
	release, _ := nsgopkg.GenerateKey()
	rootPub := root.Public().(ed25519.PublicKey)
	releasePub := release.Public().(ed25519.PublicKey)

	cert, err := nsgopkg.Certify(root, releasePub, []string{"com.example.*"}, time.Now().Add(-time.Hour), time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	m := sampleManifest()
	signed, err := nsgopkg.SignManifestWithCert(release, cert, m)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(signed)

	trust := nsgopkg.NewTrust()
	trust.AddRoot(rootPub)

	got, err := trust.VerifyManifest(data)
	if err != nil {
		t.Fatalf("VerifyManifest: %v", err)
	}
	if got.Build != m.Build || got.Certificate == nil {
		t.Fatalf("got %+v", got)
	}

	// Revoking the release key rejects the manifest.
	rev, err := nsgopkg.Revoke(root, 1, time.Time{}, []string{nsgopkg.KeyID(releasePub)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := trust.UpdateRevocations(rev); err != nil {
		t.Fatal(err)
	}
	if _, err := trust.VerifyManifest(data); !errors.Is(err, nsgopkg.ErrRevoked) {
		t.Fatalf("revoked release key: got %v, want ErrRevoked", err)
	}

	// Certificate for wrong app is refused on sign.
	otherApp := sampleManifest()
	otherApp.AppID = "org.other.app"
	if _, err := nsgopkg.SignManifestWithCert(release, cert, otherApp); !errors.Is(err, nsgopkg.ErrCertificate) {
		t.Fatalf("wrong app cert: got %v, want ErrCertificate", err)
	}
}

func TestManifestValidationAndExpiry(t *testing.T) {
	root, _ := nsgopkg.GenerateKey()
	rootPub := root.Public().(ed25519.PublicKey)

	// Expired manifest is refused on OpenManifest.
	expired := sampleManifest()
	expired.PublishedAt = time.Now().Add(-2 * time.Hour).Unix()
	expired.ExpiresAt = time.Now().Add(-time.Hour).Unix()
	s, err := nsgopkg.SignManifest(root, expired)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(s)
	if _, err := nsgopkg.OpenManifest(data, []ed25519.PublicKey{rootPub}); !errors.Is(err, nsgopkg.ErrExpired) {
		t.Fatalf("expired manifest: got %v, want ErrExpired", err)
	}

	// Invalid fields are refused on sign.
	badCases := []struct {
		name string
		edit func(*nsgopkg.Manifest)
	}{
		{"zero build", func(m *nsgopkg.Manifest) { m.Build = 0 }},
		{"bad url", func(m *nsgopkg.Manifest) { m.URL = "file:///tmp/a.nsgopkg" }},
		{"bad sha256", func(m *nsgopkg.Manifest) { m.SHA256 = "not-hex" }},
		{"bad minRuntime", func(m *nsgopkg.Manifest) { m.MinRuntime = "1.2" }},
		{"bad appId", func(m *nsgopkg.Manifest) { m.AppID = "com.example.*" }},
	}
	for _, tc := range badCases {
		m := sampleManifest()
		tc.edit(&m)
		if _, err := nsgopkg.SignManifest(root, m); !errors.Is(err, nsgopkg.ErrFormat) {
			t.Errorf("%s: got %v, want ErrFormat", tc.name, err)
		}
	}
}
