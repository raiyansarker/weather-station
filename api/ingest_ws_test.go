package main

import (
	"encoding/json"
	"net"
	"testing"
	"time"

	"github.com/fasthttp/websocket"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/raiyan/weather-station/api/config"
	"github.com/raiyan/weather-station/api/database"
	"github.com/raiyan/weather-station/api/hub"
	"github.com/raiyan/weather-station/api/internal/testdb"
)

// ingestTestDeviceID is the devices.device_id a fake device names in its auth
// frame; ingestTestPrimaryKey is the ULID the hub keys the session on.
const (
	ingestTestDeviceID   = "esp32-station-01"
	ingestTestPrimaryKey = "01J9TESTDEVICE0000000000A"
)

// ingestTestDB answers the device lookup that ingest starts with.
func ingestTestDB() *testdb.DB {
	stamp := pgtype.Timestamptz{Time: time.Now().UTC(), Valid: true}
	return testdb.New(testdb.Handler{
		Match: "FROM devices WHERE device_id",
		Row: []any{
			ingestTestPrimaryKey,                   // id
			ingestTestDeviceID,                     // device_id
			"Hallway",                              // name
			"unused-when-auth-is-off",              // public_key_spki
			"Dhaka",                                // location
			"active",                               // status
			stamp,                                  // created_at
			stamp,                                  // last_seen_at
			nil, nil, nil, nil, nil, nil, nil, nil, // rssi, rtt, heap, uptime, fw, ip, ssid, status_at
		},
	})
}

// startIngestApp serves a built app on a loopback port and returns its
// /ws/devices URL.
func startIngestApp(t *testing.T, cfg *config.Config) (string, *hub.Hub) {
	t.Helper()
	deviceHub := hub.New()
	app, _ := buildApp(cfg, database.New(ingestTestDB()), deviceHub)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	go func() { _ = app.Listener(ln) }()
	t.Cleanup(func() { _ = app.Shutdown() })

	return "ws://" + ln.Addr().String() + "/ws/devices", deviceHub
}

// dialIngest opens a device socket and consumes the server's challenge, which
// the firmware waits for before it says anything.
func dialIngest(t *testing.T, url string) *websocket.Conn {
	t.Helper()
	conn, _, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		t.Fatalf("dial %s: %v", url, err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	if err := conn.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatalf("deadline: %v", err)
	}
	_, raw, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("read challenge: %v", err)
	}
	var challenge struct {
		Type  string `json:"type"`
		Nonce string `json:"nonce"`
	}
	if err := json.Unmarshal(raw, &challenge); err != nil || challenge.Type != "challenge" || challenge.Nonce == "" {
		t.Fatalf("expected a challenge frame, got %s", raw)
	}
	return conn
}

func mustSend(t *testing.T, conn *websocket.Conn, frame any) {
	t.Helper()
	raw, err := json.Marshal(frame)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if err := conn.WriteMessage(websocket.TextMessage, raw); err != nil {
		t.Fatalf("write: %v", err)
	}
}

// waitOnline polls the hub, because the frame is handled on the connection's
// own goroutine.
func waitOnline(t *testing.T, deviceHub *hub.Hub, want bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if deviceHub.IsOnline(ingestTestPrimaryKey) == want {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("hub online=%v for %s, wanted %v", !want, ingestTestPrimaryKey, want)
}

// TestIngestAcceptsUnsignedAuth is the default policy: an auth frame carrying
// only device_id registers the device and telemetry is stored, with no Ed25519
// signature anywhere in the exchange.
func TestIngestAcceptsUnsignedAuth(t *testing.T) {
	cfg := routeTestConfig()
	cfg.Ingest.RequireAuth = false
	url, deviceHub := startIngestApp(t, cfg)
	conn := dialIngest(t, url)

	mustSend(t, conn, map[string]any{"type": "auth", "device_id": ingestTestDeviceID})
	waitOnline(t, deviceHub, true)

	mustSend(t, conn, map[string]any{
		"type":                  "telemetry",
		"temperature_c":         24.5,
		"relative_humidity_pct": 55.0,
		"pressure_hpa":          1011.2,
		"light_level":           0,
	})

	// A keepalive is answered only after the telemetry frame was handled: an
	// error frame would arrive first if the frame had been refused.
	mustSend(t, conn, map[string]any{"type": "ping", "id": "p1", "ts": 1})
	if err := conn.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatalf("deadline: %v", err)
	}
	_, raw, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("read after telemetry: %v", err)
	}
	var reply struct {
		Type string `json:"type"`
		ID   string `json:"id"`
	}
	if err := json.Unmarshal(raw, &reply); err != nil || reply.Type != "pong" || reply.ID != "p1" {
		t.Fatalf("expected pong p1, got %s", raw)
	}
}

// TestIngestRejectsUnsignedAuthWhenEnabled is the other side of the switch:
// with INGEST_REQUIRE_AUTH on, a signature-less auth frame is refused and the
// device never joins the hub.
func TestIngestRejectsUnsignedAuthWhenEnabled(t *testing.T) {
	cfg := routeTestConfig()
	cfg.Ingest.RequireAuth = true
	url, deviceHub := startIngestApp(t, cfg)
	conn := dialIngest(t, url)

	mustSend(t, conn, map[string]any{"type": "auth", "device_id": ingestTestDeviceID})

	if err := conn.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatalf("deadline: %v", err)
	}
	_, raw, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("read after auth: %v", err)
	}
	var reply struct {
		Type    string `json:"type"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(raw, &reply); err != nil || reply.Type != "error" || reply.Message != "invalid auth frame" {
		t.Fatalf("expected \"invalid auth frame\", got %s", raw)
	}
	waitOnline(t, deviceHub, false)
}
