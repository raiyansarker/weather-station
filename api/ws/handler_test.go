package ws

import (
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
