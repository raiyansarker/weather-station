package ws

import (
	"crypto/ed25519"
	"crypto/x509"
	"encoding/base64"
	"fmt"
)

// VerifyAuthSignature checks an Ed25519 signature over the canonical auth message.
// publicKeySpkiB64 is the SPKI public key as produced by Web Crypto (admin UI).
// signatureB64 is the raw 64-byte signature, base64-encoded.
func VerifyAuthSignature(publicKeySpkiB64, deviceID, nonce, signatureB64 string) error {
	pubDER, err := base64.StdEncoding.DecodeString(publicKeySpkiB64)
	if err != nil {
		return fmt.Errorf("decode public key: %w", err)
	}
	pubAny, err := x509.ParsePKIXPublicKey(pubDER)
	if err != nil {
		return fmt.Errorf("parse public key: %w", err)
	}
	pub, ok := pubAny.(ed25519.PublicKey)
	if !ok {
		return fmt.Errorf("public key is not Ed25519")
	}

	sig, err := base64.StdEncoding.DecodeString(signatureB64)
	if err != nil {
		return fmt.Errorf("decode signature: %w", err)
	}

	msg := CanonicalAuthMessage(deviceID, nonce)
	if !ed25519.Verify(pub, []byte(msg), sig) {
		return fmt.Errorf("invalid signature")
	}
	return nil
}

// CanonicalAuthMessage is the byte string devices must sign at connect.
func CanonicalAuthMessage(deviceID, nonce string) string {
	return fmt.Sprintf("v1|%s|%s", deviceID, nonce)
}
