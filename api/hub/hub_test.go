package hub

import (
	"testing"
	"time"
)

func TestProbeRTTIsMeasuredPerDevice(t *testing.T) {
	h := New()
	h.RecordProbe("dev-a", "rtt-1")
	h.RecordProbe("dev-b", "rtt-1")

	rtt, ok := h.TakeProbeRTT("dev-a", "rtt-1")
	if !ok {
		t.Fatal("probe for dev-a was not recorded")
	}
	if rtt < 0 {
		t.Fatalf("rtt = %d, want >= 0", rtt)
	}

	// One probe round reuses the id across devices: consuming dev-a's
	// probe must leave dev-b's in place.
	if _, ok := h.TakeProbeRTT("dev-b", "rtt-1"); !ok {
		t.Fatal("probe for dev-b was consumed by dev-a's pong")
	}
}

func TestTakeProbeIsSingleUse(t *testing.T) {
	h := New()
	h.RecordProbe("dev-a", "rtt-1")
	if _, ok := h.TakeProbeRTT("dev-a", "rtt-1"); !ok {
		t.Fatal("first take should succeed")
	}
	if _, ok := h.TakeProbeRTT("dev-a", "rtt-1"); ok {
		t.Fatal("a probe must not be timed twice")
	}
}

func TestDropProbeForgetsUnsentProbe(t *testing.T) {
	h := New()
	h.RecordProbe("dev-a", "rtt-1")
	h.DropProbe("dev-a", "rtt-1")
	if _, ok := h.TakeProbeRTT("dev-a", "rtt-1"); ok {
		t.Fatal("dropped probe still resolvable")
	}
}

func TestCommandRTT(t *testing.T) {
	h := New()
	h.MarkCommandSent("cmd-1")
	rtt, ok := h.TakeCommandRTT("cmd-1")
	if !ok {
		t.Fatal("command was not recorded")
	}
	if rtt < 0 {
		t.Fatalf("command rtt = %d, want >= 0", rtt)
	}
	if _, ok := h.TakeCommandRTT("cmd-1"); ok {
		t.Fatal("a command must not be timed twice")
	}
	if _, ok := h.TakeCommandRTT("never-sent"); ok {
		t.Fatal("unknown command reported a round trip")
	}
}

func TestPruneDropsStaleEntries(t *testing.T) {
	h := New()
	h.mu.Lock()
	// Probes and commands age out on their own TTLs: a probe is only a
	// latency sample, a command ack may legitimately take longer.
	h.probes[probeKey("dev-a", "old")] = time.Now().Add(-2 * probeTTL)
	h.cmds["old-cmd"] = time.Now().Add(-2 * cmdTTL)
	h.pruneLocked(time.Now())
	probes, cmds := len(h.probes), len(h.cmds)
	h.mu.Unlock()

	if probes != 0 || cmds != 0 {
		t.Fatalf("stale entries kept: probes=%d cmds=%d", probes, cmds)
	}
}

// fakeConn records writes and closes so tests can drive the hub without a
// real socket.
type fakeConn struct {
	closed bool
	writes int
}

func (f *fakeConn) WriteJSON(any) error { return f.WriteMessage(0, nil) }

func (f *fakeConn) WriteMessage(int, []byte) error {
	f.writes++
	return nil
}

func (f *fakeConn) Close() error {
	f.closed = true
	return nil
}

// A pong that arrives minutes late is a frame that sat in a buffer while the
// device was unreachable; recording it would show a minutes-long ping.
func TestTakeProbeRTTRejectsLatePong(t *testing.T) {
	h := New()
	h.RecordProbe("dev-a", "rtt-1")
	if _, ok := h.TakeProbeRTT("dev-a", "rtt-1"); !ok {
		t.Fatal("fresh probe was rejected")
	}

	h.RecordProbe("dev-a", "rtt-2")
	h.mu.Lock()
	h.probes[probeKey("dev-a", "rtt-2")] = time.Now().Add(-MaxProbeRTT - time.Second)
	h.mu.Unlock()

	if rtt, ok := h.TakeProbeRTT("dev-a", "rtt-2"); ok {
		t.Fatalf("late pong accepted as rtt=%d", rtt)
	}
	if _, ok := h.TakeProbeRTT("dev-a", "rtt-2"); ok {
		t.Fatal("late probe was not consumed")
	}
}

// A powered-off device never sends a FIN, so its socket stays in the hub's
// map for minutes while TCP retransmits. Liveness must come from inbound
// frames, not from the map entry.
func TestIsOnlineRequiresRecentInbound(t *testing.T) {
	h := New()
	conn := &Conn{WS: &fakeConn{}}
	conn.Touch()
	h.Register("dev-a", conn)

	if !h.IsOnline("dev-a") {
		t.Fatal("touched session reported offline")
	}

	conn.lastIn.Store(time.Now().Add(-StaleAfter - time.Second).UnixNano())
	if h.IsOnline("dev-a") {
		t.Fatal("session silent beyond StaleAfter still reported online")
	}
	if got := h.CountOnline(); got != 0 {
		t.Fatalf("CountOnline = %d, want 0", got)
	}
	if ids := h.OnlineIDs(); len(ids) != 0 {
		t.Fatalf("OnlineIDs = %v, want empty", ids)
	}
}

func TestReapStaleClosesAndForgetsSilentSessions(t *testing.T) {
	h := New()
	dead := &fakeConn{}
	live := &fakeConn{}

	deadConn := &Conn{WS: dead}
	deadConn.lastIn.Store(time.Now().Add(-2 * StaleAfter).UnixNano())
	h.Register("dev-dead", deadConn)

	liveConn := &Conn{WS: live}
	liveConn.Touch()
	h.Register("dev-live", liveConn)

	if n := h.ReapStale(); n != 1 {
		t.Fatalf("ReapStale = %d, want 1", n)
	}
	if !dead.closed {
		t.Fatal("stale connection was not closed")
	}
	if live.closed {
		t.Fatal("live connection was closed")
	}
	if h.IsOnline("dev-dead") {
		t.Fatal("reaped session still reported online")
	}
	if !h.IsOnline("dev-live") {
		t.Fatal("live session lost")
	}
}
