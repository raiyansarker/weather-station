package ws

import (
	"crypto/ed25519"
	"crypto/x509"
	"encoding/base64"
	"testing"
)

func TestVerifyAuthSignature(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	spki, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	spkiB64 := base64.StdEncoding.EncodeToString(spki)

	deviceID := "esp32-station-01"
	nonce := "test-nonce"
	msg := CanonicalAuthMessage(deviceID, nonce)
	sig := ed25519.Sign(priv, []byte(msg))
	sigB64 := base64.StdEncoding.EncodeToString(sig)

	if err := VerifyAuthSignature(spkiB64, deviceID, nonce, sigB64); err != nil {
		t.Fatalf("expected valid signature: %v", err)
	}
	if err := VerifyAuthSignature(spkiB64, deviceID, "other", sigB64); err == nil {
		t.Fatal("expected failure for wrong nonce")
	}
}
