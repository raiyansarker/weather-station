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
	h.probes[probeKey("dev-a", "old")] = time.Now().Add(-2 * probeTTL)
	h.cmds["old-cmd"] = time.Now().Add(-2 * probeTTL)
	h.pruneLocked(time.Now())
	probes, cmds := len(h.probes), len(h.cmds)
	h.mu.Unlock()

	if probes != 0 || cmds != 0 {
		t.Fatalf("stale entries kept: probes=%d cmds=%d", probes, cmds)
	}
}
