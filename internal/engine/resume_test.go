package engine

import (
	"testing"
	"time"

	"saundo/internal/airplay/device"
	"saundo/internal/airplay/sender"
)

// TestSystemResumeRebuildsALiveSession pins the sleep/wake behavior: the
// transport still reports a live stream after the machine wakes, but its
// sockets died with the sleep, so the engine closes it and reconnects instead
// of streaming into the void forever.
func TestSystemResumeRebuildsALiveSession(t *testing.T) {
	h := newHarness(t)
	h.addDeviceOnline()
	h.connect()
	h.launch()
	if h.sessions != 1 || h.e.tr == nil || !h.e.tr.Active() {
		t.Fatalf("precondition: sessions=%d tr=%v", h.sessions, h.e.tr)
	}

	h.e.onSystemResume()
	if h.e.tr != nil {
		t.Fatal("the dead session survived the resume")
	}
	if !h.fake.stopped {
		t.Fatal("the dead transport was not stopped")
	}
	if !h.e.life.reconnectWanted || h.e.life.reconnectNum != 0 {
		t.Fatalf("retry not armed fresh: wanted=%v attempts=%d", h.e.life.reconnectWanted, h.e.life.reconnectNum)
	}
	if h.e.life.reconnectAt.After(h.now) {
		t.Fatalf("retry armed %s away, want it due at once", h.e.life.reconnectAt.Sub(h.now))
	}
	h.e.attemptReconnect()
	if h.sessions != 2 {
		t.Fatalf("sessions = %d, want a reconnect after the resume", h.sessions)
	}
}

// TestSystemResumeRestartsAStoppedRetry pins the recovery side: a retry that
// already spent its ladder before the sleep does not stay stopped; the wake is
// a new network, so the ladder starts over.
func TestSystemResumeRestartsAStoppedRetry(t *testing.T) {
	h := newHarness(t)
	h.addDeviceOnline()
	h.connect()
	h.launch()

	// Burn the whole ladder with refused launches.
	h.fake.state = sender.StateIdle
	h.e.onClosed()
	for _, d := range []time.Duration{time.Second, 2 * time.Second, 5 * time.Second, 10 * time.Second, 15 * time.Second} {
		h.advance(d)
		h.e.attemptReconnect()
		h.fake.launch(false, "Device refused")
	}
	if h.e.life.reconnectWanted || h.e.lastErrorKey != ErrReconnectStopped {
		t.Fatalf("precondition: wanted=%v key=%q", h.e.life.reconnectWanted, h.e.lastErrorKey)
	}
	before := h.sessions

	h.e.onSystemResume()
	if got := h.e.life.reconnectNum; got != 0 {
		t.Fatalf("the resume did not restart the ladder: attempts=%d", got)
	}
	h.e.attemptReconnect()
	if h.sessions != before+1 {
		t.Fatalf("sessions = %d, want %d after the resume", h.sessions, before+1)
	}
}

// TestSystemResumeRestartsAStoppedRetryWithoutATransport pins the other
// state a wake can find: the session was already closed when the ladder ran
// out, so no transport is left, and the wake must still restart the retry.
func TestSystemResumeRestartsAStoppedRetryWithoutATransport(t *testing.T) {
	h := newHarness(t)
	h.addDeviceOnline()
	h.connect()
	h.launch()

	h.fake.state = sender.StateIdle
	h.e.onClosed()
	for _, d := range []time.Duration{time.Second, 2 * time.Second, 5 * time.Second, 10 * time.Second, 15 * time.Second} {
		h.advance(d)
		h.e.attemptReconnect()
		h.fake.launch(false, "Device refused")
	}
	if h.e.life.reconnectWanted || h.e.lastErrorKey != ErrReconnectStopped {
		t.Fatalf("precondition: wanted=%v key=%q", h.e.life.reconnectWanted, h.e.lastErrorKey)
	}
	h.e.closeSession(false)
	if h.e.tr != nil {
		t.Fatal("precondition: the transport is still live")
	}
	before := h.sessions

	h.e.onSystemResume()
	if got := h.e.life.reconnectNum; got != 0 {
		t.Fatalf("the resume did not restart the ladder: attempts=%d", got)
	}
	if !h.e.life.reconnectWanted || !h.e.life.reconnectAt.Equal(h.now) {
		t.Fatalf("retry not armed fresh: wanted=%v due=%s", h.e.life.reconnectWanted, h.e.life.reconnectAt.Sub(h.now))
	}
	h.e.attemptReconnect()
	if h.sessions != before+1 {
		t.Fatalf("sessions = %d, want %d after the resume", h.sessions, before+1)
	}
}

// TestOfflinePairRefusalKeepsTheRetryAlive pins the ladder rule: a stereo
// pair that is merely offline is a wait, not a failed attempt. After a resume
// the pair can take far longer to re-announce than the whole ladder, so each
// offline refusal re-arms the wait without spending an attempt.
func TestOfflinePairRefusalKeepsTheRetryAlive(t *testing.T) {
	h := newHarness(t)
	pair := testPair("P", "AudioAccessory5,1")
	pair.Online = false
	pair.Members[0].Online = false
	pair.Members[1].Online = false
	h.e.setDevices([]device.Device{pair})
	h.e.life.wantedKeys = []string{pair.ID}
	h.e.life.reconnectWanted = true
	h.e.life.reconnectAt = h.now

	for i := 0; i < maxReconnectAttempts+2; i++ {
		h.e.attemptReconnect()
		if !h.e.life.reconnectWanted {
			t.Fatalf("attempt %d stopped the retry loop", i+1)
		}
		if h.e.life.reconnectNum != 0 {
			t.Fatalf("attempt %d spent a ladder step: attempts=%d", i+1, h.e.life.reconnectNum)
		}
		if got := h.e.life.reconnectAt.Sub(h.now); got != reconnectStaleDelay {
			t.Fatalf("attempt %d armed %s, want %s", i+1, got, reconnectStaleDelay)
		}
		h.advance(reconnectStaleDelay)
	}
	if h.e.lastErrorKey != ErrStereoMembersOffline {
		t.Fatalf("error key = %q, want stereoMembersOffline", h.e.lastErrorKey)
	}

	// The pair returns: the next wait connects instead of finding the budget
	// spent.
	pair.Online = true
	pair.Members[0].Online = true
	pair.Members[1].Online = true
	h.e.setDevices([]device.Device{pair})
	h.e.attemptReconnect()
	if h.sessions != 1 {
		t.Fatalf("sessions = %d, want the pair to connect once online", h.sessions)
	}
}
