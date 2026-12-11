package tests

import (
	"encoding/base64"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/push/integration/webpush"
)

func TestVAPIDKeyRoundTripsThroughPersistedForm(t *testing.T) {
	key, err := webpush.GenerateVAPIDKey()
	if err != nil {
		t.Fatal(err)
	}
	restored, err := webpush.ParseVAPIDKey(key.PrivateKeyBase64(), key.PublicKeyBase64())
	if err != nil {
		t.Fatalf("webpush.ParseVAPIDKey() error = %v", err)
	}
	if restored.PrivateKeyBase64() != key.PrivateKeyBase64() ||
		restored.PublicKeyBase64() != key.PublicKeyBase64() {
		t.Fatal("key pair did not survive its persisted representation")
	}
}

func TestParseVAPIDKeyRejectsMismatchedPair(t *testing.T) {
	first, err := webpush.GenerateVAPIDKey()
	if err != nil {
		t.Fatal(err)
	}
	second, err := webpush.GenerateVAPIDKey()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := webpush.ParseVAPIDKey(first.PrivateKeyBase64(), second.PublicKeyBase64()); err == nil {
		t.Fatal("webpush.ParseVAPIDKey() accepted a public key from another pair")
	}
}

func TestParseVAPIDKeyRejectsMalformedHalves(t *testing.T) {
	key, err := webpush.GenerateVAPIDKey()
	if err != nil {
		t.Fatal(err)
	}
	for name, pair := range map[string][2]string{
		"private not base64": {"%%%", key.PublicKeyBase64()},
		"private too short":  {"AAAA", key.PublicKeyBase64()},
		"public not base64":  {key.PrivateKeyBase64(), "%%%"},
		"public too short":   {key.PrivateKeyBase64(), "AAAA"},
		// Zero is not a valid P-256 private scalar.
		"private not a scalar": {base64.RawURLEncoding.EncodeToString(make([]byte, 32)), key.PublicKeyBase64()},
		// An uncompressed point of zeros is not on the curve.
		"public not on the curve": {key.PrivateKeyBase64(), base64.RawURLEncoding.EncodeToString(append([]byte{4}, make([]byte, 64)...))},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := webpush.ParseVAPIDKey(pair[0], pair[1]); err == nil {
				t.Fatal("ParseVAPIDKey() accepted a malformed key")
			}
		})
	}
}
