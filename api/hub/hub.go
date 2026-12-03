package hub

import (
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/gofiber/contrib/websocket"
)

// Conn wraps a websocket connection with a write mutex.
type Conn struct {
	WS       *websocket.Conn
	DeviceID string
	writeMu  sync.Mutex
	closing  bool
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

// probeTTL bounds the pending-probe and pending-command maps: a reply that
// never arrives must not leak an entry.
const probeTTL = 5 * time.Minute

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

// pruneLocked drops pending entries that are older than probeTTL.
// The caller must hold h.mu.
func (h *Hub) pruneLocked(now time.Time) {
	for k, at := range h.probes {
		if now.Sub(at) > probeTTL {
			delete(h.probes, k)
		}
	}
	for k, at := range h.cmds {
		if now.Sub(at) > probeTTL {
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
func (h *Hub) TakeProbeRTT(deviceID, id string) (int64, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	key := probeKey(deviceID, id)
	at, ok := h.probes[key]
	if !ok {
		return 0, false
	}
	delete(h.probes, key)
	return time.Since(at).Milliseconds(), true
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

// IsOnline reports whether a device has an active session.
func (h *Hub) IsOnline(deviceID string) bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	_, ok := h.devices[deviceID]
	return ok
}

// OnlineIDs returns ULID keys for currently connected devices.
func (h *Hub) OnlineIDs() []string {
	h.mu.RLock()
	defer h.mu.RUnlock()
	out := make([]string, 0, len(h.devices))
	for id := range h.devices {
		out = append(out, id)
	}
	return out
}

// CountOnline returns the number of connected sessions.
func (h *Hub) CountOnline() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.devices)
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
