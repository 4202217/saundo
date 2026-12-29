package engine

import (
	"testing"

	"saundo/internal/airplay/device"
	"saundo/internal/airplay/sender"
	"saundo/internal/receivers"
)

// officialPair builds the stereo group discovery reports after the two
// harness receivers were paired in the Home app.
func officialPair() device.Device {
	left := onlineDevice()
	left.Name = "HomePod L"
	right := comboSecondDevice()
	right.Name = "HomePod R"
	return device.Device{
		ID: device.StereoGroupID("policy-tsid"), Name: "HomePods", StereoID: "policy-tsid",
		Host: left.Host, Port: left.Port, Model: "AudioAccessory5,1",
		Auth: device.AuthHAPTransient, AirPlay2: true, Online: true,
		Members: []device.Device{left, right},
	}
}

// flaggedCombo links the harness receivers into a combo and makes it the
// launch target, then rewinds the engine to a fresh start with no discovery
// answer yet.
func flaggedCombo(t *testing.T) (*harness, string) {
	t.Helper()
	h := newHarness(t)
	h.e.setDevices(comboDevices())
	h.e.handleCommand(command{kind: cmdLinkReceivers, ids: []string{testDeviceID, comboSecondDevice().ID}})
	key := comboKeyOf(h)
	if key == "" {
		t.Fatal("the combo was not created")
	}
	entry, _ := h.e.reg.Get(key)
	entry.AutoConnect = true
	h.e.reg.Put(entry)
	h.e.discovered = nil
	h.e.rebuildTargets()
	h.e.autoTried = false
	return h, key
}

// TestComboAutoConnectWaitsForTheDiscoveryAnswer pins the gate: with cached
// member endpoints and no discovery answer, the combo must not launch. The
// members advertising standalone on their own is the answer that releases it.
func TestComboAutoConnectWaitsForTheDiscoveryAnswer(t *testing.T) {
	h, key := flaggedCombo(t)
	if h.e.maybeAutoConnect() {
		t.Fatal("auto-connect launched the combo without a discovery answer")
	}
	if h.sessions != 0 {
		t.Fatalf("sessions = %d, want none before the survey", h.sessions)
	}
	if h.e.autoPendingAt.IsZero() {
		t.Fatal("the combo did not join the discovery wait")
	}
	h.e.setDevices(comboDevices())
	if h.sessions != 1 {
		t.Fatalf("sessions = %d, want the combo launched on the survey", h.sessions)
	}
	if got := h.plan.keys(); len(got) != 1 || got[0] != key {
		t.Fatalf("plan = %v, want the combo alone", got)
	}
}

// TestComboAutoConnectWaitsForEveryMember pins the per-member rule: one
// member advertising standalone does not release a combo while the other
// member's stereo state is still unknown.
func TestComboAutoConnectWaitsForEveryMember(t *testing.T) {
	h, _ := flaggedCombo(t)
	first := onlineDevice()
	first.Name = "HomePod L"
	h.e.setDevices([]device.Device{first})
	if h.e.maybeAutoConnect() {
		t.Fatal("auto-connect launched the combo on one member's answer")
	}
	if h.sessions != 0 {
		t.Fatalf("sessions = %d, want none while one member is unknown", h.sessions)
	}
	h.e.setDevices(comboDevices())
	if h.sessions != 1 {
		t.Fatalf("sessions = %d, want the combo launched once both members answered", h.sessions)
	}
}

// TestComboAutoConnectHandsTheLaunchToTheOfficialPair is the reported bug: a
// flagged software combo whose members the user paired officially must yield
// to the pair on the same launch instead of opening the combo from cache.
func TestComboAutoConnectHandsTheLaunchToTheOfficialPair(t *testing.T) {
	h, comboKey := flaggedCombo(t)
	pair := officialPair()
	h.e.setDevices([]device.Device{pair})
	if h.sessions != 1 {
		t.Fatalf("sessions = %d, want the pair launched once", h.sessions)
	}
	if got := h.plan.keys(); len(got) != 1 || got[0] != pair.ID {
		t.Fatalf("plan = %v, want the official pair %s instead of the combo %s", got, pair.ID, comboKey)
	}
	if n := countLogLines(h, "hands the launch to the official pair"); n != 1 {
		t.Fatalf("handover log lines = %d, want 1", n)
	}
}

// TestComboAutoConnectDropsWhenNothingAnswers pins the fail-closed ending: a
// relationship row that discovery never vouches for drops at the deadline
// rather than launching on the registry's word.
func TestComboAutoConnectDropsWhenNothingAnswers(t *testing.T) {
	h, _ := flaggedCombo(t)
	if h.e.maybeAutoConnect() {
		t.Fatal("auto-connect launched the combo without a discovery answer")
	}
	h.now = h.now.Add(autoPendingWait)
	h.e.onWake()
	if h.sessions != 0 {
		t.Fatalf("sessions = %d, want none when the stereo state stays unknown", h.sessions)
	}
	if !h.e.autoTried {
		t.Fatal("the launch wait did not end at the deadline")
	}
	if n := countLogLines(h, "stereo state stayed unknown"); n != 1 {
		t.Fatalf("unknown-state log lines = %d, want 1", n)
	}
}

// pairedMember seeds a remembered official pair that owns the harness's first
// receiver, plus that receiver's own flagged row — the state after a combo is
// unlinked (its flag returns to both members) or a standalone is paired.
func pairedMember(h *harness) {
	h.e.reg.Put(receivers.Entry{
		Key: "stereo:policy-tsid", Kind: receivers.KindDiscovered, Name: "HomePods",
		Host: "192.0.2.10", Port: 7000,
		Members: []receivers.Member{
			{ID: testDeviceID, Name: "HomePod L"},
			{ID: comboSecondDevice().ID, Name: "HomePod R"},
		},
	})
	h.e.reg.Put(receivers.Entry{
		Key: testDeviceID, Kind: receivers.KindDiscovered, Name: "HomePod L", AutoConnect: true,
	})
}

// TestAutoConnectHandsAPairedMemberToItsOfficialPair pins the same rule for a
// standalone row: a remembered member of an official pair must not launch one
// half from cache. The pair takes the launch instead.
func TestAutoConnectHandsAPairedMemberToItsOfficialPair(t *testing.T) {
	h := newHarnessWithRegistry(t)
	pairedMember(h)
	h.e.rebuildTargets()
	if h.e.maybeAutoConnect() {
		t.Fatal("auto-connect launched a remembered pair member on a guess")
	}
	pair := officialPair()
	h.e.setDevices([]device.Device{pair})
	if h.sessions != 1 {
		t.Fatalf("sessions = %d, want the pair launched once", h.sessions)
	}
	if got := h.plan.keys(); len(got) != 1 || got[0] != pair.ID {
		t.Fatalf("plan = %v, want the official pair instead of the member", got)
	}
	if n := countLogLines(h, "hands the launch to the official pair"); n != 1 {
		t.Fatalf("handover log lines = %d, want 1", n)
	}
}

// TestAutoConnectLaunchesAPairedMemberOnceItAdvertisesStandalone pins the other
// direction: the remembered pair was dissolved, the member now advertises on
// its own, and its flag launches it as the standalone row it is.
func TestAutoConnectLaunchesAPairedMemberOnceItAdvertisesStandalone(t *testing.T) {
	h := newHarnessWithRegistry(t)
	pairedMember(h)
	h.e.rebuildTargets()
	if h.e.maybeAutoConnect() {
		t.Fatal("auto-connect launched a remembered pair member on a guess")
	}
	h.e.setDevices([]device.Device{onlineDevice()})
	if h.sessions != 1 {
		t.Fatalf("sessions = %d, want the member launched standalone", h.sessions)
	}
	if got := h.plan.keys(); len(got) != 1 || got[0] != testDeviceID {
		t.Fatalf("plan = %v, want the standalone member", got)
	}
}

// TestConnectSwitchesTheSupersededComboForTheOfficialPair pins the mid-session
// handover: while the superseded combo still streams, clicking the pair swaps
// the covered target for the pair in one rebuild instead of doing nothing.
func TestConnectSwitchesTheSupersededComboForTheOfficialPair(t *testing.T) {
	h, comboKey := linkCombo(t)
	h.e.handleCommand(command{kind: cmdConnect, deviceID: comboKey})
	h.launch()
	if got := h.plan.keys(); len(got) != 1 || got[0] != comboKey {
		t.Fatalf("initial plan = %v, want the combo", got)
	}
	// The user pairs the speakers in the Home app; discovery reports the pair
	// while the combo session keeps playing.
	pair := officialPair()
	h.e.setDevices([]device.Device{pair})
	before := h.sessions
	h.e.handleCommand(command{kind: cmdConnect, deviceID: pair.ID})
	if h.sessions != before+1 {
		t.Fatalf("sessions = %d, want one rebuild for the switch", h.sessions)
	}
	if got := h.plan.keys(); len(got) != 1 || got[0] != pair.ID {
		t.Fatalf("plan after the switch = %v, want the official pair alone", got)
	}
}

// TestConnectSwitchesTheSupersededComboWhileHandshaking pins the same swap
// while the combo has not reached streaming: the click replaces the
// handshaking cohort instead of reading as already in the session.
func TestConnectSwitchesTheSupersededComboWhileHandshaking(t *testing.T) {
	h, comboKey := linkCombo(t)
	h.e.handleCommand(command{kind: cmdConnect, deviceID: comboKey})
	h.fake.state = sender.StateConnecting
	pair := officialPair()
	h.e.setDevices([]device.Device{pair})
	before := h.sessions
	h.e.handleCommand(command{kind: cmdConnect, deviceID: pair.ID})
	if h.sessions != before+1 {
		t.Fatalf("sessions = %d, want one rebuild for the handshake switch", h.sessions)
	}
	if got := h.plan.keys(); len(got) != 1 || got[0] != pair.ID {
		t.Fatalf("plan after the switch = %v, want the official pair alone", got)
	}
}
