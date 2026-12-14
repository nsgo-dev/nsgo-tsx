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

// TestSignedDocumentWithCertificateAndRevocations verifies an application JSON
// document signed with SignDocument by a certified release key end to end
// (certificate chain, scope, key revocation, content digest revocation, and
// freshness) without constructing a *Package.
func TestSignedDocumentWithCertificateAndRevocations(t *testing.T) {
	const indexContext = "app:library-index-v1"

	type indexDoc struct {
		App      string   `json:"app"`
		SignedAt int64    `json:"signedAt"`
		Version  uint64   `json:"version"`
		Items    []string `json:"items"`
	}

	root, err := nsgopkg.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	otherRoot, err := nsgopkg.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	release, err := nsgopkg.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	rootPub := root.Public().(ed25519.PublicKey)
	otherRootPub := otherRoot.Public().(ed25519.PublicKey)
	releasePub := release.Public().(ed25519.PublicKey)

	notBefore := time.Now().Add(-time.Hour).Truncate(time.Second)
	notAfter := time.Now().Add(time.Hour).Truncate(time.Second)
	cert, err := nsgopkg.Certify(root, releasePub, []string{"com.example.game.*"}, notBefore, notAfter)
	if err != nil {
		t.Fatal(err)
	}

	// Round-trip certificate through JSON as a real distributor/client would.
	certJSON, err := json.Marshal(cert)
	if err != nil {
		t.Fatal(err)
	}
	parsedCert, err := nsgopkg.ParseCertificate(certJSON)
	if err != nil {
		t.Fatal(err)
	}

	signIndex := func(d indexDoc) ([]byte, nsgopkg.Signed) {
		t.Helper()
		signed, err := nsgopkg.SignDocument(release, indexContext, d)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := json.Marshal(signed)
		if err != nil {
			t.Fatal(err)
		}
		return raw, signed
	}

	trust := nsgopkg.NewTrust()
	trust.AddRoot(rootPub)

	verifyIndex := func(raw []byte, cert *nsgopkg.Certificate, roots ...ed25519.PublicKey) (indexDoc, error) {
		certInfo, err := cert.Verify(roots...)
		if err != nil {
			return indexDoc{}, err
		}
		if err := trust.CheckKey(certInfo.Key); err != nil {
			return indexDoc{}, err
		}
		signed, err := nsgopkg.ParseSigned(raw)
		if err != nil {
			return indexDoc{}, err
		}
		var doc indexDoc
		if err := signed.Open(indexContext, []ed25519.PublicKey{certInfo.Key}, &doc); err != nil {
			return indexDoc{}, err
		}
		if err := certInfo.Covers(doc.App, time.Unix(doc.SignedAt, 0)); err != nil {
			return indexDoc{}, err
		}
		sum := sha256.Sum256(raw)
		if err := trust.CheckDigest(sum[:]); err != nil {
			return indexDoc{}, err
		}
		return doc, nil
	}

	signedAt := time.Now().Truncate(time.Second)
	rawV1, _ := signIndex(indexDoc{
		App:      "com.example.game.library",
		SignedAt: signedAt.Unix(),
		Version:  1,
		Items:    []string{"mod-a", "mod-b"},
	})
	rawV2, _ := signIndex(indexDoc{
		App:      "com.example.game.library",
		SignedAt: signedAt.Unix(),
		Version:  2,
		Items:    []string{"mod-a", "mod-b", "mod-c"},
	})

	// Happy path: valid certificate, scope, signature, and unrevoked key/digest.
	got, err := verifyIndex(rawV1, parsedCert, rootPub)
	if err != nil {
		t.Fatalf("verify valid document: %v", err)
	}
	if got.Version != 1 || len(got.Items) != 2 {
		t.Fatalf("unexpected decoded document: %+v", got)
	}

	// Wrong root refuses certificate verification.
	if _, err := verifyIndex(rawV1, parsedCert, otherRootPub); !errors.Is(err, nsgopkg.ErrUntrusted) {
		t.Fatalf("wrong root: got %v, want ErrUntrusted", err)
	}

	// App outside certificate scope is refused by Covers.
	rawWrongApp, _ := signIndex(indexDoc{
		App:      "org.other.library",
		SignedAt: signedAt.Unix(),
		Version:  1,
	})
	if _, err := verifyIndex(rawWrongApp, parsedCert, rootPub); !errors.Is(err, nsgopkg.ErrCertificate) {
		t.Fatalf("wrong app scope: got %v, want ErrCertificate", err)
	}

	// Timestamp outside certificate validity window is refused by Covers.
	rawOutOfWindow, _ := signIndex(indexDoc{
		App:      "com.example.game.library",
		SignedAt: notAfter.Add(time.Minute).Unix(),
		Version:  1,
	})
	if _, err := verifyIndex(rawOutOfWindow, parsedCert, rootPub); !errors.Is(err, nsgopkg.ErrCertificate) {
		t.Fatalf("outside validity window: got %v, want ErrCertificate", err)
	}

	// Freshness check refuses until a fresh revocation list is loaded.
	trust.RequireFreshRevocations(true)
	if _, err := verifyIndex(rawV1, parsedCert, rootPub); !errors.Is(err, nsgopkg.ErrExpired) {
		t.Fatalf("freshness required without list: got %v, want ErrExpired", err)
	}

	// Revoke rawV1's content digest; verify the list standalone via Revocations.Verify first.
	sumV1 := sha256.Sum256(rawV1)
	revDigest, err := nsgopkg.Revoke(root, 1, time.Now().Add(time.Hour), nil, []string{hex.EncodeToString(sumV1[:])})
	if err != nil {
		t.Fatal(err)
	}
	revJSON, err := json.Marshal(revDigest)
	if err != nil {
		t.Fatal(err)
	}
	parsedRev, err := nsgopkg.ParseRevocations(revJSON)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parsedRev.Verify(otherRootPub); !errors.Is(err, nsgopkg.ErrUntrusted) {
		t.Fatalf("revocations verified with wrong root: got %v, want ErrUntrusted", err)
	}
	revInfo, err := parsedRev.Verify(rootPub)
	if err != nil {
		t.Fatalf("revocations verified with root: %v", err)
	}
	if revInfo.Sequence != 1 || len(revInfo.Packages) != 1 || revInfo.Packages[0] != hex.EncodeToString(sumV1[:]) {
		t.Fatalf("unexpected revocations info: %+v", revInfo)
	}

	if err := trust.UpdateRevocations(parsedRev); err != nil {
		t.Fatal(err)
	}
	// rawV1 is now revoked by digest, while rawV2 signed by the same key still verifies.
	if _, err := verifyIndex(rawV1, parsedCert, rootPub); !errors.Is(err, nsgopkg.ErrRevoked) {
		t.Fatalf("revoked document digest: got %v, want ErrRevoked", err)
	}
	if gotV2, err := verifyIndex(rawV2, parsedCert, rootPub); err != nil || gotV2.Version != 2 {
		t.Fatalf("unrevoked v2 document: got %+v, %v", gotV2, err)
	}

	// Revoking the release key rejects rawV2 as well.
	revKey, err := nsgopkg.Revoke(root, 2, time.Now().Add(time.Hour), []string{nsgopkg.KeyID(releasePub)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := trust.UpdateRevocations(revKey); err != nil {
		t.Fatal(err)
	}
	if _, err := verifyIndex(rawV2, parsedCert, rootPub); !errors.Is(err, nsgopkg.ErrRevoked) {
		t.Fatalf("revoked release key: got %v, want ErrRevoked", err)
	}
}
