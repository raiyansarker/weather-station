package hub

import (
	"encoding/json"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gofiber/contrib/websocket"
)

// WSConn is the part of a websocket connection the hub needs. It exists so
// tests can drive the hub without a real socket.
type WSConn interface {
	WriteJSON(v any) error
	WriteMessage(messageType int, data []byte) error
	Close() error
}

// Conn wraps a websocket connection with a write mutex and an inbound
// activity stamp.
//
// A powered-off device never sends a FIN: its TCP session stays open until
// retransmissions exhaust (minutes), so closure alone cannot be trusted for
// liveness. The server probes every 15 s and the stamp below moves on every
// inbound frame, including those pongs (see StaleAfter).
type Conn struct {
	WS       WSConn
	DeviceID string
	writeMu  sync.Mutex
	closing  bool
	lastIn   atomic.Int64 // unix nanoseconds of the newest inbound frame
}

// Touch records inbound activity from the device.
func (c *Conn) Touch() {
	c.lastIn.Store(time.Now().UnixNano())
}

// SinceInbound reports how long the device has been silent.
func (c *Conn) SinceInbound() time.Duration {
	last := c.lastIn.Load()
	if last == 0 {
		return 0
	}
	return time.Since(time.Unix(0, last))
}

func (c *Conn) WriteJSON(v any) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	if c.closing {
		return fmt.Errorf("connection closing")
	}
	return c.WS.WriteJSON(v)
}

func (c *Conn) WriteMessage(messageType int, data []byte) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	if c.closing {
		return fmt.Errorf("connection closing")
	}
	return c.WS.WriteMessage(messageType, data)
}

// Hub tracks authenticated device WebSocket sessions.
type Hub struct {
	mu      sync.RWMutex
	devices map[string]*Conn
	rtt     map[string]int64
	probes  map[string]time.Time // deviceID|probe id -> when we sent the ping
	cmds    map[string]time.Time // command id -> when we sent the command
}

// Timing constants.
const (
	// StaleAfter is how long a session may stay silent before it counts as
	// offline. The server probes every 15 s and every device answers a probe
	// with a pong, so three unanswered rounds means the device is gone even
	// though TCP has not noticed yet.
	StaleAfter = 45 * time.Second
	// MaxProbeRTT bounds what still counts as a latency sample. A pong that
	// arrives later sat in a stalled or half-dead socket while the device was
	// unreachable; recording it would report a minutes-long "ping".
	MaxProbeRTT = 10 * time.Second
	// probeTTL bounds the pending-probe map: a reply that never arrives
	// must not leak an entry.
	probeTTL = MaxProbeRTT
	// cmdTTL bounds the pending-command map, which is kept longer than a
	// probe because the panel waits up to 10 s for a command ack.
	cmdTTL = 5 * time.Minute
)

func New() *Hub {
	return &Hub{
		devices: make(map[string]*Conn),
		rtt:     make(map[string]int64),
		probes:  make(map[string]time.Time),
		cmds:    make(map[string]time.Time),
	}
}

// probeKey namespaces a probe id by device: one probe round reuses the id
// across all devices.
func probeKey(deviceID, id string) string { return deviceID + "|" + id }

// pruneLocked drops pending entries that are older than their TTL.
// The caller must hold h.mu.
func (h *Hub) pruneLocked(now time.Time) {
	for k, at := range h.probes {
		if now.Sub(at) > probeTTL {
			delete(h.probes, k)
		}
	}
	for k, at := range h.cmds {
		if now.Sub(at) > cmdTTL {
			delete(h.cmds, k)
		}
	}
}

// RecordProbe remembers when a probe was sent, so the pong can be timed by
// the server instead of trusting the device's echoed timestamp.
func (h *Hub) RecordProbe(deviceID, id string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	now := time.Now()
	h.pruneLocked(now)
	h.probes[probeKey(deviceID, id)] = now
}

// DropProbe forgets a probe that could not be written.
func (h *Hub) DropProbe(deviceID, id string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.probes, probeKey(deviceID, id))
}

// TakeProbeRTT consumes a recorded probe and reports how long its pong took.
// A pong that arrives after MaxProbeRTT is not a latency sample: the device
// was unreachable and the frame sat in a socket buffer, so the entry is
// dropped and reported as missing instead.
func (h *Hub) TakeProbeRTT(deviceID, id string) (int64, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	key := probeKey(deviceID, id)
	at, ok := h.probes[key]
	if !ok {
		return 0, false
	}
	delete(h.probes, key)
	rtt := time.Since(at)
	if rtt > MaxProbeRTT {
		return 0, false
	}
	return rtt.Milliseconds(), true
}

// MarkCommandSent remembers when a command was written to a device.
func (h *Hub) MarkCommandSent(id string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	now := time.Now()
	h.pruneLocked(now)
	h.cmds[id] = now
}

// DropCommand forgets a command that could not be written.
func (h *Hub) DropCommand(id string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.cmds, id)
}

// TakeCommandRTT consumes a recorded command and reports its round trip.
func (h *Hub) TakeCommandRTT(id string) (int64, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	at, ok := h.cmds[id]
	if !ok {
		return 0, false
	}
	delete(h.cmds, id)
	return time.Since(at).Milliseconds(), true
}

// Register binds an authenticated connection to a device ID.
// Replaces any existing connection for that device.
func (h *Hub) Register(deviceID string, conn *Conn) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if prev, ok := h.devices[deviceID]; ok && prev != conn {
		prev.writeMu.Lock()
		prev.closing = true
		prev.writeMu.Unlock()
		_ = prev.WS.Close()
	}
	conn.DeviceID = deviceID
	h.devices[deviceID] = conn
}

// Unregister removes the connection if it is still the active one for the device.
func (h *Hub) Unregister(conn *Conn) {
	if conn.DeviceID == "" {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if cur, ok := h.devices[conn.DeviceID]; ok && cur == conn {
		delete(h.devices, conn.DeviceID)
	}
}

// IsOnline reports whether a device has an active, live session. A session
// whose device has gone silent for longer than StaleAfter is not live: a
// powered-off device leaves its TCP connection half-open for minutes, so the
// map entry alone would keep reporting it online.
func (h *Hub) IsOnline(deviceID string) bool {
	h.mu.RLock()
	conn, ok := h.devices[deviceID]
	h.mu.RUnlock()
	if !ok {
		return false
	}
	return conn.SinceInbound() <= StaleAfter
}

// ReapStale closes and forgets sessions that have been silent for longer
// than StaleAfter, so a dead socket cannot linger in the hub (or keep its
// handler goroutine blocked in ReadMessage). Returns the number reaped.
func (h *Hub) ReapStale() int {
	h.mu.Lock()
	reaped := make([]*Conn, 0, len(h.devices))
	for id, conn := range h.devices {
		if conn.SinceInbound() <= StaleAfter {
			continue
		}
		delete(h.devices, id)
		reaped = append(reaped, conn)
	}
	h.mu.Unlock()

	for _, conn := range reaped {
		conn.writeMu.Lock()
		conn.closing = true
		conn.writeMu.Unlock()
		_ = conn.WS.Close()
	}
	return len(reaped)
}

// OnlineIDs returns ULID keys for currently live devices.
func (h *Hub) OnlineIDs() []string {
	h.mu.RLock()
	defer h.mu.RUnlock()
	out := make([]string, 0, len(h.devices))
	for id, conn := range h.devices {
		if conn.SinceInbound() > StaleAfter {
			continue
		}
		out = append(out, id)
	}
	return out
}

// CountOnline returns the number of live sessions.
func (h *Hub) CountOnline() int {
	return len(h.OnlineIDs())
}

// SendJSON sends a JSON payload to a connected device.
func (h *Hub) SendJSON(deviceID string, v any) error {
	h.mu.RLock()
	conn, ok := h.devices[deviceID]
	h.mu.RUnlock()
	if !ok {
		return ErrDeviceOffline
	}
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return conn.WriteMessage(websocket.TextMessage, data)
}

// BroadcastJSON sends v to every connected device.
func (h *Hub) BroadcastJSON(v any) {
	data, err := json.Marshal(v)
	if err != nil {
		return
	}
	h.mu.RLock()
	conns := make([]*Conn, 0, len(h.devices))
	for _, c := range h.devices {
		conns = append(conns, c)
	}
	h.mu.RUnlock()
	for _, c := range conns {
		_ = c.WriteMessage(websocket.TextMessage, data)
	}
}

// ProbeRTT sends an application-level ping to every connected device.
// Each probe is recorded here, so the pong is timed by the server: the
// measurement does not depend on the device echoing ts (a millisecond
// timestamp does not fit in a firmware's 32-bit long) or on clock sync.
func (h *Hub) ProbeRTT() {
	ts := time.Now().UnixMilli()
	id := fmt.Sprintf("rtt-%d", ts)
	h.mu.RLock()
	conns := make([]*Conn, 0, len(h.devices))
	for _, c := range h.devices {
		conns = append(conns, c)
	}
	h.mu.RUnlock()
	for _, c := range conns {
		payload := map[string]any{
			"type": "ping",
			"id":   id,
			"ts":   ts,
		}
		if rtt := h.GetRTT(c.DeviceID); rtt > 0 {
			payload["rtt_ms"] = rtt
		}
		data, err := json.Marshal(payload)
		if err != nil {
			continue
		}
		h.RecordProbe(c.DeviceID, id)
		if err := c.WriteMessage(websocket.TextMessage, data); err != nil {
			h.DropProbe(c.DeviceID, id)
		}
	}
}

func (h *Hub) SetRTT(deviceID string, rttMs int64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.rtt[deviceID] = rttMs
}

func (h *Hub) GetRTT(deviceID string) int64 {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.rtt[deviceID]
}

var ErrDeviceOffline = fmt.Errorf("device offline")
