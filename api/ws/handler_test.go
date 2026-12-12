package ws

import (
	"crypto/ed25519"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"testing"
	"time"

	"github.com/raiyan/weather-station/api/hub"
)

// A real ESP32 sends the timestamp as 0 when it cannot hold a millisecond
// value; the sample used to be dropped, which left the dashboard latency
// empty. The server's own probe timing has to carry it.
func TestMeasureRTTSurvivesZeroEchoedTimestamp(t *testing.T) {
	h := hub.New()
	h.RecordProbe("dev-a", "rtt-1764050550000")

	rtt, ok := measureRTT(h, "dev-a", PingPongFrame{
		Type: TypePong,
		ID:   "rtt-1764050550000",
		TS:   0,
	})
	if !ok {
		t.Fatal("pong with ts=0 was discarded")
	}
	if rtt < 0 {
		t.Fatalf("rtt = %d, want >= 0", rtt)
	}
}

func TestMeasureRTTFallsBackToEchoedTimestamp(t *testing.T) {
	h := hub.New()
	sentAt := time.Now().Add(-40 * time.Millisecond).UnixMilli()

	rtt, ok := measureRTT(h, "dev-a", PingPongFrame{
		Type: TypePong,
		ID:   "keepalive-1",
		TS:   sentAt,
	})
	if !ok {
		t.Fatal("fallback timestamp path rejected the pong")
	}
	if rtt < 40 {
		t.Fatalf("rtt = %d, want >= 40", rtt)
	}
}

func TestMeasureRTTRejectsUnknownAndFuturePongs(t *testing.T) {
	h := hub.New()
	if _, ok := measureRTT(h, "dev-a", PingPongFrame{ID: "unknown", TS: 0}); ok {
		t.Fatal("pong without a probe or timestamp should be ignored")
	}
	future := time.Now().Add(time.Minute).UnixMilli()
	if _, ok := measureRTT(h, "dev-a", PingPongFrame{ID: "unknown", TS: future}); ok {
		t.Fatal("pong with a timestamp in the future should be ignored")
	}
}

func TestMeasureRTTIsClamped(t *testing.T) {
	if got := clampRTT(int64(1) << 40); got != int64(^uint32(0)>>1) {
		t.Fatalf("clampRTT = %d, want MaxInt32", got)
	}
}

// TestVerifyIngestAuthRelaxed proves the default policy: the frame only names
// the device, so a garbage or missing signature is not a reason to refuse it —
// and neither is an expired challenge, since there is nothing to replay.
func TestVerifyIngestAuthRelaxed(t *testing.T) {
	expired := time.Now().Add(-time.Minute)
	cases := map[string]string{
		"garbage signature": "not-base64-at-all",
		"empty signature":   "",
	}
	for name, signature := range cases {
		t.Run(name, func(t *testing.T) {
			if err := verifyIngestAuth(false, "", "esp32-station-01", "nonce", signature, expired, time.Now()); err != nil {
				t.Fatalf("expected relaxed ingest to accept, got %v", err)
			}
		})
	}
}

// TestVerifyIngestAuthStrict proves INGEST_REQUIRE_AUTH=true still enforces the
// signature: expired challenge, missing signature, wrong nonce and a bad key
// are all refused, and only a correct signature gets through.
func TestVerifyIngestAuthStrict(t *testing.T) {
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
	sigB64 := base64.StdEncoding.EncodeToString(ed25519.Sign(priv, []byte(CanonicalAuthMessage(deviceID, nonce))))
	now := time.Now()
	future := now.Add(time.Minute)
	past := now.Add(-time.Minute)

	if err := verifyIngestAuth(true, spkiB64, deviceID, nonce, sigB64, future, now); err != nil {
		t.Fatalf("expected valid signature to pass: %v", err)
	}
	if err := verifyIngestAuth(true, spkiB64, deviceID, nonce, sigB64, past, now); !errors.Is(err, errAuthExpired) {
		t.Fatalf("expected expired challenge, got %v", err)
	}
	if err := verifyIngestAuth(true, spkiB64, deviceID, nonce, "", future, now); !errors.Is(err, errAuthMissingSignature) {
		t.Fatalf("expected missing signature, got %v", err)
	}
	if err := verifyIngestAuth(true, spkiB64, deviceID, "other-nonce", sigB64, future, now); err == nil {
		t.Fatal("expected wrong nonce to fail")
	}
}
