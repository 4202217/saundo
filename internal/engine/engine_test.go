package engine

import (
	"bytes"
	"errors"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"saundo/internal/airplay/device"
	raopio "saundo/internal/airplay/io"
	"saundo/internal/airplay/sender"
	"saundo/internal/audio/ring"
	"saundo/internal/capture"
	"saundo/internal/receivers"
	"saundo/internal/settings"
)

const testDeviceID = "AA:BB:CC:DD:EE:01"

type fakeTransport struct {
	evs            chan raopio.Event
	ev             sender.Events
	plan           sessionPlan
	started        bool
	stopped        bool
	state          sender.State
	lost           string
	failure        LaunchFailure
	identity       sender.Identity
	strict         bool
	inputRates     []int
	targetVolumes  map[string]float64
	targetChannels map[string]sender.ChannelMode
	memberChannels map[string]sender.ChannelMode
	initialByKey   map[string]float64
	nowPlaying     []string
	nowCover       []byte
	nowCoverMIME   string
	artwork        [][]byte
	artworkMIME    []string
	artworkOn      []bool
	playback       []bool
	pins           []string
	waitingPin     bool
	pauses         []bool
	pauseOK        bool
	pushing        bool
	initialPct     float64
	hasInitial     bool
	rings          []*ring.Buffer
	stats          []sender.Stats
	dropped        uint64
}

func newFakeTransport(ev sender.Events) *fakeTransport {
	return &fakeTransport{evs: make(chan raopio.Event, 16), ev: ev, pauseOK: true, pushing: true}
}

func (f *fakeTransport) Events() <-chan raopio.Event { return f.evs }
func (f *fakeTransport) Dead() <-chan struct{}       { return nil }
func (f *fakeTransport) LostTarget() string          { return f.lost }
func (f *fakeTransport) Failure() LaunchFailure      { return f.failure }
func (f *fakeTransport) Start()                      { f.started = true }
func (f *fakeTransport) Stop() {
	f.stopped = true
	f.state = sender.StateIdle
	f.pushing = false
}
func (f *fakeTransport) Active() bool             { return f.state != sender.StateIdle }
func (f *fakeTransport) State() sender.State      { return f.state }
func (f *fakeTransport) HandleEvent(raopio.Event) {}
func (f *fakeTransport) Tick()                    {}
func (f *fakeTransport) NextDeadline() time.Time  { return time.Time{} }
func (f *fakeTransport) SetPaused(paused bool) bool {
	f.pauses = append(f.pauses, paused)
	if f.pauseOK {
		f.pushing = !paused
	}
	return f.pauseOK
}
func (f *fakeTransport) Pushing() bool                  { return f.pushing }
func (f *fakeTransport) SetIdentity(id sender.Identity) { f.identity = id }
func (f *fakeTransport) Rings() []*ring.Buffer          { return f.rings }
func (f *fakeTransport) SetInputFormat(rate int)        { f.inputRates = append(f.inputRates, rate) }
func (f *fakeTransport) SetTargetVolume(key string, p float64) {
	if f.targetVolumes == nil {
		f.targetVolumes = map[string]float64{}
	}
	f.targetVolumes[key] = p
}
func (f *fakeTransport) SetTargetChannel(key string, mode sender.ChannelMode) {
	if f.targetChannels == nil {
		f.targetChannels = map[string]sender.ChannelMode{}
	}
	f.targetChannels[key] = mode
}
func (f *fakeTransport) SetMemberChannel(key string, index int, mode sender.ChannelMode) {
	if f.memberChannels == nil {
		f.memberChannels = map[string]sender.ChannelMode{}
	}
	f.memberChannels[key+"\x00"+strconv.Itoa(index)] = mode
}
func (f *fakeTransport) SetStrictReceiverAuth(v bool) { f.strict = v }
func (f *fakeTransport) SubmitPin(code string)        { f.pins = append(f.pins, code) }
func (f *fakeTransport) WaitingForPin() bool          { return f.waitingPin }
func (f *fakeTransport) InitialVolumePercentFor(key string) (float64, bool) {
	if p, ok := f.initialByKey[key]; ok {
		return p, true
	}
	return f.initialPct, f.hasInitial
}
func (f *fakeTransport) SetNowPlaying(title, artist, album string, cover []byte, coverMIME string) {
	f.nowPlaying = append(f.nowPlaying, title+"\x00"+artist+"\x00"+album)
	f.nowCover = append([]byte(nil), cover...)
	f.nowCoverMIME = coverMIME
}
func (f *fakeTransport) SetLampArtwork(data []byte, mime string, on bool) {
	f.artwork = append(f.artwork, append([]byte(nil), data...))
	f.artworkMIME = append(f.artworkMIME, mime)
	f.artworkOn = append(f.artworkOn, on)
}
func (f *fakeTransport) SetPlaybackState(playing bool) {
	f.playback = append(f.playback, playing)
}
func (f *fakeTransport) PTP() (bool, bool, float64) { return false, false, 0 }
func (f *fakeTransport) PTPPeers() []PTPPeer        { return nil }
func (f *fakeTransport) Stats() []sender.Stats      { return f.stats }
func (f *fakeTransport) DroppedEvents() uint64      { return f.dropped }

// launch simulates the sender reporting a launch result.
func (f *fakeTransport) launch(ok bool, err string) {
	if ok {
		f.state = sender.StateStreaming
		f.pushing = true
	} else {
		f.state = sender.StateIdle
		f.pushing = false
	}
	f.ev.Launched(ok, err)
}

type fakeCaptureSource struct {
	stopped bool
	openSeq uint64
	rate    int
	device  string
}

func (f *fakeCaptureSource) Stop() { f.stopped = true }
func (f *fakeCaptureSource) Stats() capture.Stats {
	rate := f.rate
	if rate == 0 {
		rate = 48000
	}
	device := f.device
	if device == "" {
		device = "TestOut"
	}
	return capture.Stats{Running: true, Rate: rate, Device: device, OpenSeq: f.openSeq}
}

type harness struct {
	e        *Engine
	fake     *fakeTransport
	plan     sessionPlan
	now      time.Time
	sessions int
	rings    []*ring.Buffer
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	return newHarnessWithRegistry(t)
}

func (h *harness) addDevice() {
	h.e.setDevices([]device.Device{{
		ID: testDeviceID, Name: "客厅 HomePod", Host: "192.0.2.10", Port: 7000,
		Model: "AudioAccessory5,1", Auth: device.AuthHAPTransient, AirPlay2: true,
	}})
}

func (h *harness) connect() {
	h.e.handleCommand(command{kind: cmdConnect, deviceID: testDeviceID})
}

func (h *harness) launch() {
	h.fake.launch(true, "")
}

// flushSettings forces the debounced settings write, for tests that assert
// what persisted.
func (h *harness) flushSettings() {
	h.e.saveSettingsNow()
}

func (h *harness) advance(d time.Duration) {
	h.now = h.now.Add(d)
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("condition not met in time")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestUsesPTPSelectsHomePodAndMac(t *testing.T) {
	cases := []struct {
		name string
		dev  device.Device
		want bool
	}{
		{"homepod", device.Device{Model: "AudioAccessory5,1", Features: device.NewFeatures(ptpFeatureBit), Auth: device.AuthHAPTransient}, true},
		{"mac", device.Device{Model: "Mac14,2", Features: device.NewFeatures(ptpFeatureBit), Auth: device.AuthHAPPassword}, true},
		{"mac without ptp bit", device.Device{Model: "Mac14,2", Features: device.NewFeatures(0), Auth: device.AuthHAPPassword}, false},
		{"unknown features on a homepod", device.Device{Model: "AudioAccessory6,1", Auth: device.AuthHAPTransient}, true},
		{"unknown features on a mac", device.Device{Model: "Mac14,2", Auth: device.AuthHAPPassword}, true},
		{"unknown features on a non-ptp family", device.Device{Model: "AppleTV6,2", Auth: device.AuthHAPPIN}, false},
		{"non-ap2 mac", device.Device{Model: "Mac14,2", Features: device.NewFeatures(ptpFeatureBit), Auth: device.AuthNone}, false},
		// An AP2 receiver of a PTP family needs the follower whatever the
		// pairing method is: the family picks the clock, not the auth.
		{"password ap2 mac", device.Device{Model: "Mac14,2", Features: device.NewFeatures(ptpFeatureBit), Auth: device.AuthPassword, AirPlay2: true}, true},
		{"open ap2 homepod", device.Device{Model: "AudioAccessory5,1", Features: device.NewFeatures(ptpFeatureBit), Auth: device.AuthNone, AirPlay2: true}, true},
		{"fairplay tv", device.Device{Model: "AppleTV3,2", Auth: device.AuthLegacyPin}, false},
	}
	for _, c := range cases {
		if got := usesPTP(c.dev); got != c.want {
			t.Errorf("%s: usesPTP = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestConnectAppliesRememberedVolume(t *testing.T) {
	h := newHarness(t)
	h.e.setsValue.VolumeByDevice = map[string]float64{testDeviceID: 42}
	h.addDevice()
	h.connect()
	if !h.fake.started {
		t.Fatal("session did not start")
	}
	m := h.plan.members[0]
	if m.auth.deviceID != testDeviceID || !m.auth.airplay2 {
		t.Fatalf("auth not applied: dev=%q ap2=%v", m.auth.deviceID, m.auth.airplay2)
	}
	if got := h.plan.targets[0]; !got.volumeSet || got.volume != 42 {
		t.Fatalf("planned volume = %v set=%v, want 42 set", got.volume, got.volumeSet)
	}
}

// TestConnectRefusesTheLocalReceiver pins the guard every entry point passes
// through: a receiver on this host never starts a session, and the row
// explains why.
func TestConnectRefusesTheLocalReceiver(t *testing.T) {
	h := newHarness(t)
	h.e.setDevices([]device.Device{{
		ID: testDeviceID, Name: "本机", Host: "192.0.2.10", Port: 7000,
		Model: "Mac14,2", Auth: device.AuthHAPPassword, AirPlay2: true,
		Online: true, Local: true,
	}})
	h.connect()
	if h.sessions != 0 || h.fake != nil {
		t.Fatalf("a local receiver started a session (sessions=%d)", h.sessions)
	}
	if snap := h.e.Snapshot(); snap.ErrorKey != ErrLocalReceiver {
		t.Fatalf("error key = %q, want localReceiver", snap.ErrorKey)
	}
}

// TestAutoConnectSkipsTheLocalReceiver pins the launch path: a stored flag
// that points at the local receiver does not connect or publish an error.
func TestAutoConnectSkipsTheLocalReceiver(t *testing.T) {
	h := newHarnessWithRegistry(t)
	h.e.reg.Put(receivers.Entry{Key: testDeviceID, Kind: receivers.KindDiscovered, AutoConnect: true})
	d := onlineDevice()
	d.Local = true
	h.e.setDevices([]device.Device{d})
	if h.sessions != 0 || h.fake != nil {
		t.Fatalf("auto-connect started the local receiver (sessions=%d)", h.sessions)
	}
	if !h.e.autoTried {
		t.Fatal("the launch wait did not end after skipping the local receiver")
	}
	if err := h.e.Snapshot().Error; err != "" {
		t.Fatalf("skipping the local receiver published an error: %q", err)
	}
}

func TestFirstLaunchAdoptsReceiverVolume(t *testing.T) {
	h := newHarness(t)
	h.addDevice()
	h.connect()
	h.fake.initialPct, h.fake.hasInitial = 37, true
	if len(h.fake.targetVolumes) != 0 {
		t.Fatalf("volume sent before launch: %v", h.fake.targetVolumes)
	}
	h.launch()
	if got := h.e.setsValue.Volume; got != 37 {
		t.Fatalf("stored volume = %f, want 37", got)
	}
}

func TestVolumeCommandStoresPerDevice(t *testing.T) {
	h := newHarness(t)
	h.addDevice()
	h.connect()
	h.launch()
	h.e.handleCommand(command{kind: cmdTargetVolume, deviceID: testDeviceID, value: 55})
	if got := h.e.setsValue.VolumeByDevice[testDeviceID]; got != 55 {
		t.Fatalf("per-device volume = %f, want 55", got)
	}
	if got := h.fake.targetVolumes[testDeviceID]; got != 55 {
		t.Fatalf("target volume = %f, want 55", got)
	}
}

func TestReceiverLatencyUpdatesSnapshot(t *testing.T) {
	h := newHarness(t)
	h.addDevice()
	h.connect()
	if got := h.e.Snapshot().ReceiverLatencyMS; got != 0 {
		t.Fatalf("initial receiver latency = %d, want 0", got)
	}

	h.fake.ev.ReceiverLatencyChanged(70)
	if got := h.e.Snapshot().ReceiverLatencyMS; got != 70 {
		t.Fatalf("receiver latency = %d, want 70", got)
	}
	found := false
	for _, line := range h.e.Snapshot().LogLines {
		if strings.Contains(line, "receiver reports 70 ms arrival-to-render latency") {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("diagnostics log missing receiver latency line: %v", h.e.Snapshot().LogLines)
	}

	h.e.onClosed()
	if got := h.e.Snapshot().ReceiverLatencyMS; got != 0 {
		t.Fatalf("receiver latency after close = %d, want 0", got)
	}
}

// overflowRing fills the ring with half-second blocks and pushes one beyond
// its capacity, so the drop counter is nonzero whatever the ring size.
func overflowRing(b *ring.Buffer) {
	block := make([]int16, 48000)
	for i := 0; i <= b.Capacity()/len(block); i++ {
		b.Push(block)
	}
}

// TestSessionDroppedSamplesExcludeIdleOverflow pins the "this session" scope:
// capture runs before a stream and the ring discards its oldest samples with
// no sink draining it, so a clean session must not inherit those drops.
func TestSessionDroppedSamplesExcludeIdleOverflow(t *testing.T) {
	h := newHarness(t)
	fanout := &ring.Fanout{}
	fanout.Add(h.e.ring)
	h.e.captureSink = fanout

	overflowRing(h.e.ring)
	if fanout.Dropped() == 0 {
		t.Fatal("precondition: the idle ring never dropped")
	}

	h.addDevice()
	h.connect()
	h.launch()
	if got := h.e.Snapshot().DroppedSamples; got != 0 {
		t.Fatalf("session drops = %d after idle overflow, want 0", got)
	}

	h.e.ring.Push(make([]int16, 48000))
	h.e.publish()
	if got := h.e.Snapshot().DroppedSamples; got == 0 {
		t.Fatal("a drop after streaming began did not reach the snapshot")
	}
}

// TestSessionDroppedSamplesSurviveCaptureReset pins the accumulation across a
// mid-session capture reset: the raw counter goes to zero, but the session
// total and later drops must still be visible.
func TestSessionDroppedSamplesSurviveCaptureReset(t *testing.T) {
	h := newHarness(t)
	fanout := &ring.Fanout{}
	fanout.Add(h.e.ring)
	h.e.captureSink = fanout
	h.addDevice()
	h.connect()
	h.launch()

	overflowRing(h.e.ring)
	h.e.publish()
	before := h.e.Snapshot().DroppedSamples
	if before == 0 {
		t.Fatal("precondition: the streaming ring did not drop")
	}

	h.e.resetCaptureSink()
	h.e.publish()
	if got := h.e.Snapshot().DroppedSamples; got != before {
		t.Fatalf("session drops after reset = %d, want the pre-reset %d", got, before)
	}

	overflowRing(h.e.ring)
	h.e.publish()
	if got := h.e.Snapshot().DroppedSamples; got <= before {
		t.Fatalf("post-reset drops = %d, want more than %d", got, before)
	}
}

// TestSessionDropsBeginAtStreamingState pins the real sender's order: it
// publishes StateStreaming before Launched, so the baseline must be set at
// the state transition and must not be reset by the later Launched callback.
func TestSessionDropsBeginAtStreamingState(t *testing.T) {
	h := newHarness(t)
	fanout := &ring.Fanout{}
	fanout.Add(h.e.ring)
	h.e.captureSink = fanout
	h.addDevice()
	h.connect()

	overflowRing(h.e.ring)
	h.fake.state = sender.StateStreaming
	h.e.onStateChanged(sender.StateStreaming)
	if got := h.e.Snapshot().DroppedSamples; got != 0 {
		t.Fatalf("drops at the streaming transition = %d, want 0", got)
	}

	h.e.ring.Push(make([]int16, 48000))
	h.e.publish()
	if got := h.e.Snapshot().DroppedSamples; got == 0 {
		t.Fatal("a drop after StateStreaming did not reach the snapshot")
	}

	h.launch()
	if got := h.e.Snapshot().DroppedSamples; got == 0 {
		t.Fatal("Launched reset the session drop baseline")
	}
}

func TestReconnectBackoffThenSuccess(t *testing.T) {
	h := newHarness(t)
	h.addDevice()
	h.connect()
	h.launch()

	h.fake.state = sender.StateIdle // the receiver went away; the sender is idle before Closed fires
	h.e.onClosed()
	if !h.e.Snapshot().Reconnecting {
		t.Fatal("no reconnect scheduled after close")
	}
	if got := h.e.life.reconnectAt.Sub(h.now); got != time.Second {
		t.Fatalf("first backoff = %s, want 1s", got)
	}
	h.advance(time.Second)
	h.e.attemptReconnect()
	if h.sessions != 2 {
		t.Fatalf("sessions = %d, want 2", h.sessions)
	}
	h.launch()
	if h.e.Snapshot().Reconnecting {
		t.Fatal("successful launch left a retry armed")
	}

	h.fake.state = sender.StateIdle
	h.e.onClosed()
	if got := h.e.life.reconnectAt.Sub(h.now); got != time.Second {
		t.Fatalf("backoff after reset = %s, want 1s", got)
	}
}

func TestTakeoverStopsReconnect(t *testing.T) {
	h := newHarness(t)
	h.addDevice()
	h.connect()
	h.launch()

	h.e.onPreempted("receiver closed the session")
	if h.e.life.reconnectWanted {
		t.Fatal("takeover scheduled a reconnect")
	}
	if !h.e.Snapshot().TakenOver {
		t.Fatal("snapshot does not report the takeover")
	}

	h.fake.state = sender.StateIdle
	h.e.onClosed()
	if h.e.life.reconnectWanted {
		t.Fatal("onClosed scheduled a reconnect after a takeover")
	}

	h.connect()
	if h.e.Snapshot().TakenOver {
		t.Fatal("a user connect did not clear the takeover")
	}
}

// TestStaleReconnectDoesNotKillActiveSession pins the guard against the
// stale-retry scenario: the user reconnects while a retry is pending, and
// the due timer must not tear down that live handshake.
func TestStaleReconnectDoesNotKillActiveSession(t *testing.T) {
	h := newHarness(t)
	h.addDevice()
	h.connect()
	h.launch()

	h.fake.state = sender.StateIdle
	h.e.onClosed() // schedules a retry in 1 s
	h.advance(500 * time.Millisecond)
	h.connect() // the user reconnects before the retry fires
	if h.sessions != 2 {
		t.Fatalf("sessions = %d, want 2", h.sessions)
	}
	h.fake.state = sender.StateConnecting // the replacement session is mid-handshake

	h.advance(500 * time.Millisecond) // the stale retry comes due
	h.e.attemptReconnect()
	if h.sessions != 2 {
		t.Fatal("stale reconnect tore down the active handshake")
	}
	if got := h.e.life.reconnectAt.Sub(h.now); got != 5*time.Second {
		t.Fatalf("retry not rescheduled: %s, want 5s", got)
	}
}

func TestReconnectBackoffEscalatesAndGivesUp(t *testing.T) {
	h := newHarness(t)
	h.addDevice()
	h.connect()
	h.launch()

	// First failure: 1 s. Each failed launch schedules the next attempt.
	h.fake.state = sender.StateIdle
	h.e.onClosed()
	if got := h.e.life.reconnectAt.Sub(h.now); got != time.Second {
		t.Fatalf("first backoff = %s, want 1s", got)
	}
	h.advance(time.Second)
	h.e.attemptReconnect()
	h.fake.launch(false, "Device refused")
	for _, d := range []time.Duration{2 * time.Second, 5 * time.Second, 10 * time.Second, 15 * time.Second} {
		if got := h.e.life.reconnectAt.Sub(h.now); got != d {
			t.Fatalf("backoff = %s, want %s", got, d)
		}
		h.advance(d)
		h.e.attemptReconnect()
		h.fake.launch(false, "Device refused")
	}
	// The sixth schedule exceeds maxReconnectAttempts.
	if h.e.life.reconnectWanted {
		t.Fatal("reconnect did not give up after five attempts")
	}
	if h.e.lastErrorKey != ErrReconnectStopped || len(h.e.lastErrorArgs) != 1 {
		t.Fatalf("error key = %q args = %q, want reconnectStopped with a count", h.e.lastErrorKey, h.e.lastErrorArgs)
	}
	if h.sessions != 6 {
		t.Fatalf("sessions = %d, want 6", h.sessions)
	}
}

// TestUserRetryAfterGiveUpResumesReconnect pins the retry row's recovery
// path: once the automatic budget is spent, a user connect is a fresh
// attempt, so its failure schedules the backoff again instead of re-entering
// the give-up branch and leaving every later click a dead one-shot.
func TestUserRetryAfterGiveUpResumesReconnect(t *testing.T) {
	h := newHarness(t)
	h.addDevice()
	h.connect()
	h.launch()

	h.fake.state = sender.StateIdle
	h.e.onClosed()
	for _, d := range []time.Duration{time.Second, 2 * time.Second, 5 * time.Second, 10 * time.Second, 15 * time.Second} {
		h.advance(d)
		h.e.attemptReconnect()
		h.fake.launch(false, "Device refused")
	}
	if h.e.Snapshot().Reconnecting || h.e.lastErrorKey != ErrReconnectStopped {
		t.Fatalf("precondition: budget not exhausted, reconnecting=%v key=%q", h.e.Snapshot().Reconnecting, h.e.lastErrorKey)
	}

	h.connect()
	if h.sessions != 7 {
		t.Fatalf("the retry did not start a session: sessions = %d, want 7", h.sessions)
	}
	h.fake.launch(false, "Device refused")
	if !h.e.Snapshot().Reconnecting {
		t.Fatal("a failed retry left the reconnect loop stopped")
	}
	if got := h.e.life.reconnectAt.Sub(h.now); got != time.Second {
		t.Fatalf("retry after the failed attempt = %s, want the first backoff 1s", got)
	}
}

func TestUserDisconnectDoesNotReconnect(t *testing.T) {
	h := newHarness(t)
	h.addDevice()
	h.connect()
	h.launch()
	h.e.handleCommand(command{kind: cmdDisconnect})
	h.e.onClosed()
	if h.e.life.reconnectWanted || !h.e.life.reconnectAt.IsZero() {
		t.Fatal("user disconnect scheduled a reconnect")
	}
	if !h.fake.stopped {
		t.Fatal("session was not stopped")
	}
}

// TestUserDisconnectClearsConnectionError pins the cancel path: ending a
// failed or retrying session returns the UI to idle instead of leaving the
// previous failure in the snapshot.
func TestUserDisconnectClearsConnectionError(t *testing.T) {
	h := newHarness(t)
	h.addDevice()
	h.connect()
	h.fake.launch(false, "Connection closed by the device")
	if got := h.e.Snapshot().Error; got == "" {
		t.Fatal("precondition: failure did not set an error")
	}
	h.e.handleCommand(command{kind: cmdDisconnect})
	if got := h.e.Snapshot().Error; got != "" {
		t.Fatalf("cancel kept the stale error %q", got)
	}
}

// TestConnectClearsPreviousError pins the recovery path: a new connection
// attempt starts from a clean snapshot, so the flyout leaves the error phase
// instead of keeping the previous receiver's failure on screen.
func TestConnectClearsPreviousError(t *testing.T) {
	h := newHarness(t)
	h.addDevice()
	h.connect()
	h.fake.launch(false, "boom")
	if got := h.e.Snapshot().Error; got == "" {
		t.Fatal("precondition: failure did not set an error")
	}
	h.connect()
	if got := h.e.Snapshot().Error; got != "" {
		t.Fatalf("new connect kept the stale error %q", got)
	}
}

// TestConnectClearsStalePINPrompt pins the stale-PIN fix: connecting again
// while a pairing waits for a code must close the dialog instead of leaving
// it on screen for a session that no longer exists.
func TestConnectClearsStalePINPrompt(t *testing.T) {
	h := newHarness(t)
	h.addDevice()
	h.connect()
	h.e.onPinRequired("客厅 HomePod")
	if !h.e.Snapshot().PinRequired {
		t.Fatal("precondition: PIN prompt not raised")
	}
	h.connect()
	snap := h.e.Snapshot()
	if snap.PinRequired || snap.PinDevice != "" {
		t.Fatalf("stale PIN prompt survived: required=%v device=%q", snap.PinRequired, snap.PinDevice)
	}
}

// TestReconnectWaitThrottlesLogging pins the wait-log throttle: waiting for
// a device that never comes back logs once per minute, and finding it again
// makes the next disappearance log right away.
func TestReconnectWaitThrottlesLogging(t *testing.T) {
	h := newHarness(t)
	h.addDevice()
	h.connect()
	h.launch()
	h.fake.state = sender.StateIdle
	h.e.onClosed()

	// The device is gone entirely: the retry waits, logging only on entry
	// and then once per minute.
	h.e.selectedID = "AA:BB:CC:DD:EE:99"
	h.e.life.wantedKeys = []string{h.e.selectedID}
	h.advance(time.Second)
	h.e.attemptReconnect()
	h.advance(5 * time.Second)
	h.e.attemptReconnect()
	if n := countLogLines(h, "not discovered yet"); n != 1 {
		t.Fatalf("missing-device log lines = %d, want 1", n)
	}

	// The device returns; the engine reconnects and clears the throttle.
	h.e.selectedID = testDeviceID
	h.e.life.wantedKeys = []string{testDeviceID}
	h.e.setDevices([]device.Device{onlineDevice()})
	h.e.attemptReconnect()
	if h.sessions != 2 {
		t.Fatalf("sessions = %d, want 2", h.sessions)
	}

	// A later disappearance logs immediately again.
	h.fake.state = sender.StateIdle
	h.e.onClosed()
	h.e.selectedID = "AA:BB:CC:DD:EE:99"
	h.e.life.wantedKeys = []string{h.e.selectedID}
	h.advance(time.Second)
	h.e.attemptReconnect()
	if n := countLogLines(h, "not discovered yet"); n != 2 {
		t.Fatalf("missing-device log lines after reset = %d, want 2", n)
	}
}

func countLogLines(h *harness, substr string) int {
	n := 0
	for _, l := range h.e.log.Lines() {
		if strings.Contains(l, substr) {
			n++
		}
	}
	return n
}

// TestSenderLogTagsTheReceiver pins the stereo-pair diagnostic: every sender
// line carries the member name, so the shared log can attribute a cover or
// playback-state line to the receiver that received it.
func TestSenderLogTagsTheReceiver(t *testing.T) {
	h := newHarness(t)
	h.e.senderLogFor("Left")(sender.LevelWarn, "cover: %d bytes", 12)
	h.e.senderLogFor("")(sender.LevelInfo, "unnamed line")
	if n := countLogLines(h, "warn [Left]: cover: 12 bytes"); n != 1 {
		t.Fatalf("tagged line count = %d, want 1; lines: %q", n, h.e.log.Lines())
	}
	if n := countLogLines(h, "info: unnamed line"); n != 1 {
		t.Fatalf("untagged line count = %d, want 1; lines: %q", n, h.e.log.Lines())
	}
}

func TestReconnectToggleOffCancelsPending(t *testing.T) {
	h := newHarness(t)
	h.addDevice()
	h.connect()
	h.launch()
	h.e.onClosed()
	h.e.handleCommand(command{kind: cmdReconnect, value: 0})
	if h.e.life.reconnectWanted || !h.e.life.reconnectAt.IsZero() {
		t.Fatal("toggling reconnect off did not cancel the pending retry")
	}
}

func TestLatencyAndPasswordReachSession(t *testing.T) {
	h := newHarness(t)
	h.addDevice()
	h.e.handleCommand(command{kind: cmdLatency, value: 500})
	h.e.handleCommand(command{kind: cmdPassword, deviceID: testDeviceID, name: "secret"})
	if h.e.setsValue.LatencyMS != 500 {
		t.Fatalf("latency not stored: %+v", h.e.setsValue)
	}
	if !h.e.creds.HasPassword(testDeviceID) {
		t.Fatal("password did not reach the DPAPI store")
	}
	h.connect()
	if got := string(h.plan.members[0].auth.password); got != "secret" {
		t.Fatalf("password = %q", got)
	}
	if got := h.plan.members[0].latencyMS; got != 500 {
		t.Fatalf("latency at connect = %d, want 500", got)
	}
}

func TestFairPlayReceiverFailsFast(t *testing.T) {
	h := newHarness(t)
	h.e.setDevices([]device.Device{{
		ID: testDeviceID, Name: "REDMI 显示器", Model: "AppleTV3,2", Auth: device.AuthLegacyPin,
	}})
	h.connect()
	if h.sessions != 0 {
		t.Fatal("a FairPlay receiver started a session")
	}
	if snap := h.e.Snapshot(); snap.ErrorKey != ErrFairPlay || len(snap.ErrorArgs) != 1 || snap.ErrorArgs[0] != "REDMI 显示器" {
		t.Fatalf("error = %q args = %q, want fairPlay with the device name", snap.ErrorKey, snap.ErrorArgs)
	}
}

func TestMissingPasswordPromptsAndUsesIt(t *testing.T) {
	for _, auth := range []device.Auth{device.AuthHAPPassword, device.AuthPassword} {
		t.Run(auth.String(), func(t *testing.T) {
			h := newHarness(t)
			h.e.setDevices([]device.Device{{
				ID: testDeviceID, Name: "MacBook Air", Host: "192.168.1.20", Port: 7000,
				Model: "Mac14,2", Auth: auth, AirPlay2: true,
			}})
			h.connect()
			if h.sessions != 0 {
				t.Fatal("session started without a password")
			}
			snap := h.e.Snapshot()
			if !snap.PasswordRequired || snap.PasswordDevice != "MacBook Air" || snap.PasswordDeviceID != testDeviceID {
				t.Fatalf("password prompt = %+v", snap)
			}
			h.e.handleCommand(command{kind: cmdDismissPassword})
			if h.e.Snapshot().PasswordRequired {
				t.Fatal("dismiss left the password prompt open")
			}
			h.e.handleCommand(command{kind: cmdPassword, deviceID: testDeviceID, name: "secret"})
			h.connect()
			if h.sessions != 1 || string(h.plan.members[0].auth.password) != "secret" {
				t.Fatalf("sessions=%d password=%q, want one session with the entered password", h.sessions, h.plan.members[0].auth.password)
			}
			if h.e.Snapshot().PasswordRequired {
				t.Fatal("password prompt stayed open after connecting")
			}
		})
	}
}

func TestCaptureRateChangeMidSession(t *testing.T) {
	h := newHarness(t)
	h.addDevice()
	h.connect()
	h.launch()
	h.e.ring.Push([]int16{1, 2, 3, 4})
	h.e.applyCaptureInfo(captureInfo{rate: 44100})
	if len(h.fake.inputRates) == 0 || h.fake.inputRates[len(h.fake.inputRates)-1] != 44100 {
		t.Fatalf("input format not updated: %v", h.fake.inputRates)
	}
	if h.e.ring.Available() != 0 {
		t.Fatalf("ring not reset: %d samples", h.e.ring.Available())
	}
	if h.e.tr.State() != sender.StateStreaming {
		t.Fatalf("state regressed to %s", h.e.tr.State())
	}
}

func TestAsyncCaptureStartDoesNotBlock(t *testing.T) {
	h := newHarness(t)
	gate := make(chan *fakeCaptureSource)
	var calls atomic.Int32
	h.e.captureStartFn = func(capture.Config) (captureSource, error) {
		calls.Add(1)
		src := <-gate
		if src == nil {
			return nil, errors.New("closed")
		}
		return src, nil
	}

	start := time.Now()
	h.e.restartCapture()
	waitFor(t, func() bool { return calls.Load() == 1 })
	if elapsed := time.Since(start); elapsed > 100*time.Millisecond {
		t.Fatalf("restartCapture blocked for %s", elapsed)
	}
	if !h.e.captureStarting {
		t.Fatal("restartCapture ran synchronously")
	}
	h.e.restartCapture()
	if calls.Load() != 1 {
		t.Fatalf("queued restart started a second capture early (calls=%d)", calls.Load())
	}

	src1 := &fakeCaptureSource{}
	gate <- src1
	var res captureStart
	select {
	case res = <-h.e.captureResult:
	case <-time.After(2 * time.Second):
		t.Fatal("no capture result")
	}
	h.e.applyCaptureStart(res)
	if !src1.stopped {
		t.Fatal("superseded capture was not stopped")
	}
	waitFor(t, func() bool { return calls.Load() == 2 })

	src2 := &fakeCaptureSource{}
	gate <- src2
	select {
	case res = <-h.e.captureResult:
	case <-time.After(2 * time.Second):
		t.Fatal("no second capture result")
	}
	h.e.applyCaptureStart(res)
	if src2.stopped {
		t.Fatal("the adopted capture was stopped")
	}
	if !h.e.captureRunning || h.e.captureRate != 48000 {
		t.Fatalf("capture not running: %+v", h.e.Snapshot())
	}
}

// blockingSource models a WASAPI teardown that takes a while.
type blockingSource struct {
	release chan struct{}
	stopped chan struct{}
}

func (b *blockingSource) Stop() {
	close(b.stopped)
	<-b.release
}

func (b *blockingSource) Stats() capture.Stats {
	return capture.Stats{Running: true, Rate: 48000}
}

// TestRestartCaptureDoesNotBlockOnOldSourceStop pins the async teardown:
// restarting capture must not wait for the old source's Stop, the way it
// does not wait for WASAPI initialization.
func TestRestartCaptureDoesNotBlockOnOldSourceStop(t *testing.T) {
	h := newHarness(t)
	release := make(chan struct{})
	blocked := &blockingSource{release: release, stopped: make(chan struct{})}
	h.e.captureStartFn = func(capture.Config) (captureSource, error) {
		return blocked, nil
	}
	h.e.restartCapture()
	var res captureStart
	select {
	case res = <-h.e.captureResult:
	case <-time.After(2 * time.Second):
		t.Fatal("no capture result")
	}
	h.e.applyCaptureStart(res) // adopts the blocking source

	start := time.Now()
	h.e.restartCapture() // must not wait for the blocked Stop
	if elapsed := time.Since(start); elapsed > 100*time.Millisecond {
		t.Fatalf("restartCapture blocked on the old source's Stop for %s", elapsed)
	}
	if !h.e.captureStarting {
		t.Fatal("the replacement capture did not start")
	}
	waitFor(t, func() bool {
		select {
		case <-blocked.stopped:
			return true
		default:
			return false
		}
	})
	close(release)
}

func TestConnectSelectsTheDeviceBeingConnected(t *testing.T) {
	h := newHarness(t)
	const staleID = "AA:BB:CC:DD:EE:99"
	// The previous session's device is stale: the user connected a different
	// device from the list.
	h.e.selectedID = staleID
	h.e.setsValue.LastTargets = []string{staleID}
	h.e.setDevices([]device.Device{
		{ID: staleID, Name: "REDMI", Model: "AppleTV3,2", Auth: device.AuthLegacyPin},
		{ID: testDeviceID, Name: "客厅 HomePod", Host: "192.0.2.10", Port: 7000,
			Model: "AudioAccessory5,1", Auth: device.AuthHAPTransient, AirPlay2: true},
	})
	h.connect()
	if h.fake == nil || !h.fake.started {
		t.Fatal("session did not start")
	}
	h.launch()

	snap := h.e.Snapshot()
	if snap.SelectedID != testDeviceID {
		t.Fatalf("selected device = %q, want %q", snap.SelectedID, testDeviceID)
	}
	if snap.ConnectedName != "客厅 HomePod" {
		t.Fatalf("connected name = %q, want 客厅 HomePod", snap.ConnectedName)
	}
	h.flushSettings()
	if got := h.e.sets.Load().LastTargets; len(got) != 1 || got[0] != testDeviceID {
		t.Fatalf("persisted last targets = %v, want [%s]", got, testDeviceID)
	}
}

func TestFailedLaunchDoesNotReplaceLastTargets(t *testing.T) {
	h := newHarness(t)
	last := []string{"AA:BB:CC:DD:EE:99"}
	h.e.setsValue.LastTargets = last
	h.flushSettings() // the previous combination is on disk
	h.addDevice()
	h.connect()
	h.fake.launch(false, "Device refused")
	h.flushSettings()

	if got := h.e.setsValue.LastTargets; !slices.Equal(got, last) {
		t.Fatalf("last targets after a failed launch = %v, want %v", got, last)
	}
	if got := h.e.sets.Load().LastTargets; !slices.Equal(got, last) {
		t.Fatalf("failed launch replaced the persisted combination with %v", got)
	}
}

func TestCaptureErrorClearsWhenCaptureRecovers(t *testing.T) {
	h := newHarness(t)
	h.e.applyCaptureInfo(captureInfo{err: errors.New("capture: audio discontinuity on the capture stream")})
	if got := h.e.Snapshot().CaptureError; got == "" {
		t.Fatal("capture error was not reported")
	}
	// The stream reopened after the transient failure; the UI must not keep
	// showing the old error.
	h.e.applyCaptureInfo(captureInfo{name: "扬声器", rate: 48000})
	if got := h.e.Snapshot().CaptureError; got != "" {
		t.Fatalf("stale capture error after recovery: %q", got)
	}
}

func TestOfflineStereoGroupDoesNotStart(t *testing.T) {
	h := newHarness(t)
	group := device.Device{
		ID: device.StereoGroupID("tsid"), Name: "HomePods", StereoID: "tsid",
		Members: []device.Device{
			{ID: "AA:BB:CC:DD:EE:01", Name: "HomePod L", Host: "192.0.2.10", Online: true},
			{ID: "AA:BB:CC:DD:EE:02", Name: "HomePod R", Host: "192.0.2.11", Online: false},
		},
		Online: false,
	}
	h.e.setDevices([]device.Device{group})
	h.e.handleCommand(command{kind: cmdConnect, deviceID: group.ID})
	if h.sessions != 0 {
		t.Fatalf("offline stereo group started %d sessions", h.sessions)
	}
	if h.e.lastErrorKey != ErrStereoMembersOffline {
		t.Fatalf("error key = %q, want stereoMembersOffline", h.e.lastErrorKey)
	}
}

// stereoPasswordGroup is a two-member pair whose members both need a
// receiver password.
func stereoPasswordGroup() device.Device {
	return device.Device{
		ID: device.StereoGroupID("tsid"), Name: "HomePods", StereoID: "tsid", Online: true,
		Members: []device.Device{
			{ID: "AA:BB:CC:DD:EE:01", Name: "HomePod L", Host: "192.0.2.10", Port: 7000, Auth: device.AuthHAPPassword, StereoID: "tsid", Online: true},
			{ID: "AA:BB:CC:DD:EE:02", Name: "HomePod R", Host: "192.0.2.11", Port: 7000, Auth: device.AuthHAPPassword, StereoID: "tsid", Online: true},
		},
	}
}

// TestStereoMemberPasswordPrompts pins the member gate: a group member that
// needs a receiver password and has none raises the password dialog instead
// of burning reconnects on 401 digest challenges.
func TestStereoMemberPasswordPrompts(t *testing.T) {
	h := newHarness(t)
	group := stereoPasswordGroup()
	h.e.setDevices([]device.Device{group})
	h.e.handleCommand(command{kind: cmdConnect, deviceID: group.ID})
	if h.sessions != 0 {
		t.Fatal("the group connected without the member's password")
	}
	snap := h.e.Snapshot()
	if !snap.PasswordRequired || snap.PasswordDeviceID != "AA:BB:CC:DD:EE:01" || snap.PasswordTargetID != group.ID {
		t.Fatalf("password prompt = %+v, want the left member's password saved for the pair", snap)
	}

	// The UI saves each member's password under the member's own key and
	// reconnects the pair: members are not addressable targets of their own.
	// The second member prompts after the first password lands.
	for _, member := range []string{"AA:BB:CC:DD:EE:01", "AA:BB:CC:DD:EE:02"} {
		snap = h.e.Snapshot()
		if !snap.PasswordRequired || snap.PasswordDeviceID != member || snap.PasswordTargetID != group.ID {
			t.Fatalf("member prompt = %+v, want %s saved for the pair", snap, member)
		}
		h.e.handleCommand(command{kind: cmdPassword, deviceID: snap.PasswordDeviceID, name: "member-secret"})
		h.e.handleCommand(command{kind: cmdConnect, deviceID: snap.PasswordTargetID})
	}
	if h.sessions != 1 {
		snap := h.e.Snapshot()
		t.Fatalf("sessions after both member passwords = %d, want 1 (error=%q key=%q args=%q)", h.sessions, snap.Error, snap.ErrorKey, snap.ErrorArgs)
	}
	if snap := h.e.Snapshot(); snap.PasswordRequired {
		t.Fatal("the password prompt survived the submit")
	}
}

// TestStereoGroupPasswordFallbackSkipsPrompt pins the shared-password case:
// a password stored under the pair's own key already serves both members,
// so the connect must not ask for it again.
func TestStereoGroupPasswordFallbackSkipsPrompt(t *testing.T) {
	h := newHarness(t)
	group := stereoPasswordGroup()
	h.e.setDevices([]device.Device{group})
	if err := h.e.savePassword(group.ID, "pair-secret"); err != nil {
		t.Fatal(err)
	}
	h.e.handleCommand(command{kind: cmdConnect, deviceID: group.ID})
	if snap := h.e.Snapshot(); snap.PasswordRequired {
		t.Fatal("prompted even though the pair's password is stored")
	}
	if h.sessions != 1 {
		snap := h.e.Snapshot()
		t.Fatalf("sessions = %d, want 1 (error=%q key=%q args=%q)", h.sessions, snap.Error, snap.ErrorKey, snap.ErrorArgs)
	}
}

func TestGroupMemberRingsTakeOverCapture(t *testing.T) {
	h := newHarness(t)
	rings := []*ring.Buffer{ring.New(16), ring.New(16)}
	h.rings = rings
	h.addDevice()
	h.connect()
	if h.fake == nil || !h.fake.started {
		t.Fatal("session did not start")
	}
	if len(h.e.memberRings) != 2 {
		t.Fatalf("member rings = %d, want 2", len(h.e.memberRings))
	}
	h.e.captureSink.Push([]int16{1, 2, 3, 4})
	for i, r := range rings {
		if r.Available() != 4 {
			t.Fatalf("member ring %d available = %d, want 4", i, r.Available())
		}
	}
	if h.e.ring.Available() != 0 {
		t.Fatalf("single ring received group audio: %d", h.e.ring.Available())
	}

	h.e.closeSession(false)
	if len(h.e.memberRings) != 0 {
		t.Fatal("member rings not detached")
	}
	h.e.captureSink.Push([]int16{5, 6})
	if h.e.ring.Available() != 2 {
		t.Fatalf("single ring after detach = %d, want 2", h.e.ring.Available())
	}
}

// TestTrayAnimationCommandUpdatesSnapshotOnly pins the ownership split: the
// engine reports the new state in its snapshot, but the app owns the
// persistence and the engine's save leaves the stored value alone.
func TestTrayAnimationCommandUpdatesSnapshotOnly(t *testing.T) {
	h := newHarness(t)
	cfg := h.e.sets.Load()
	cfg.TrayAnimation = false
	if err := h.e.sets.Save(cfg); err != nil {
		t.Fatal(err)
	}
	h.e.handleCommand(command{kind: cmdTrayAnimation, value: 1})
	if !h.e.buildSnapshot().TrayAnimation {
		t.Fatal("snapshot did not turn tray animation on")
	}
	h.e.setsValue.Volume = 42
	h.e.markSettingsDirty()
	h.flushSettings()
	got := h.e.sets.Load()
	if got.Volume != 42 {
		t.Fatalf("the engine's save did not write its own volume: %v", got.Volume)
	}
	if got.TrayAnimation {
		t.Fatal("the engine's save wrote the app-owned tray animation")
	}
	h.e.handleCommand(command{kind: cmdTrayAnimation, value: 0})
	if h.e.buildSnapshot().TrayAnimation {
		t.Fatal("snapshot kept tray animation on")
	}
	h.flushSettings()
	if h.e.sets.Load().TrayAnimation {
		t.Fatal("the engine's save wrote the app-owned tray animation")
	}
}

func TestNowPlayingCommandForwards(t *testing.T) {
	h := newHarness(t)
	h.addDevice()
	h.connect()
	h.launch()

	h.e.handleCommand(command{kind: cmdNowPlaying, text: "歌", name: "手", album: "片",
		cover: []byte{0x89, 'P', 'N', 'G'}, coverMIME: "image/png"})
	if len(h.fake.nowPlaying) != 1 || h.fake.nowPlaying[0] != "歌\x00手\x00片" {
		t.Fatalf("now playing = %q", h.fake.nowPlaying)
	}
	if !bytes.Equal(h.fake.nowCover, []byte{0x89, 'P', 'N', 'G'}) || h.fake.nowCoverMIME != "image/png" {
		t.Fatalf("cover = %v mime = %q", h.fake.nowCover, h.fake.nowCoverMIME)
	}
}

func TestApplyLatencyRestartsActiveSession(t *testing.T) {
	h := newHarness(t)
	h.addDeviceOnline()
	h.e.handleCommand(command{kind: cmdLatency, value: 200})
	h.connect()
	h.launch()
	before := h.sessions
	h.e.handleCommand(command{kind: cmdLatency, value: 1500, reconnect: true})
	if h.sessions != before+1 {
		t.Fatalf("sessions = %d, want %d after applying latency", h.sessions, before+1)
	}
	if got := h.plan.members[0].latencyMS; got != 1500 {
		t.Fatalf("new session latency = %d, want 1500", got)
	}
}

// TestLatencyApplySparesPINWait pins the pairing guard: a latency restart
// must not tear down a session that is waiting for the user's PIN.
func TestLatencyApplySparesPINWait(t *testing.T) {
	h := newHarness(t)
	h.addDevice()
	h.connect()
	h.fake.state = sender.StatePairing
	h.fake.waitingPin = true
	h.e.handleCommand(command{kind: cmdLatency, value: 1500, reconnect: true})
	if h.sessions != 1 {
		t.Fatal("latency apply destroyed the PIN wait")
	}
	if h.e.setsValue.LatencyMS != 1500 {
		t.Fatalf("latency not saved: %d", h.e.setsValue.LatencyMS)
	}
	if h.e.lastError != "" {
		t.Fatalf("unexpected error: %q", h.e.lastError)
	}
	if got := h.e.Snapshot().LatencyMS; got != 1500 {
		t.Fatalf("snapshot latency = %d, want the applied 1500", got)
	}
}

// TestLatencyApplyReportsOfflineDevice pins the reporting fix: when the
// selected receiver has dropped off discovery the latency is still saved,
// but the engine says the session was left alone instead of silently
// dialing a device it cannot see.
func TestLatencyApplyReportsOfflineDevice(t *testing.T) {
	h := newHarness(t)
	h.addDevice()
	h.connect()
	h.launch()
	h.e.setDevices(nil) // the registry keeps the row; discovery no longer sees it
	h.e.handleCommand(command{kind: cmdLatency, value: 1500, reconnect: true})
	if h.sessions != 1 {
		t.Fatal("latency apply rebuilt a session to an offline device")
	}
	if h.e.lastError == "" {
		t.Fatal("offline device was not reported")
	}
}

func TestLatencySettingsReachStore(t *testing.T) {
	h := newHarness(t)
	// The app owns the show-in-panel switch; seed it off so the engine's save
	// cannot pass by agreeing with the default.
	cfg := h.e.sets.Load()
	cfg.ShowLatencySwitch = false
	if err := h.e.sets.Save(cfg); err != nil {
		t.Fatal(err)
	}
	h.e.handleCommand(command{kind: cmdLatencySettings, text: "standard", value: 1500, show: true})
	if !h.e.setsValue.ShowLatencySwitch {
		t.Fatal("the command did not update the engine state")
	}
	h.flushSettings()
	got := h.e.sets.Load()
	if got.LatencyMode != settings.LatencyStandard || got.LatencyCustomMS != 1500 {
		t.Fatalf("latency settings = %+v", got)
	}
	if got.ShowLatencySwitch {
		t.Fatal("the engine's save wrote the app-owned show switch")
	}
}

// TestLaunchAutoConnectWaitsForTheSurveyOnARememberedPair pins the launch gate
// for a relationship: the registry's cached pair alone must not open a
// session, because the pair may have been dissolved while the app was closed.
// The first discovery answer that still shows the pair releases the launch.
func TestLaunchAutoConnectWaitsForTheSurveyOnARememberedPair(t *testing.T) {
	h := newHarness(t)
	h.e.reg.Put(receivers.Entry{
		Key: "stereo:tsid", Kind: receivers.KindDiscovered, Name: "Pair",
		Host: "192.0.2.10", Port: 7000, Model: "AudioAccessory5,1", AirPlay2: true,
		AutoConnect: true,
		Members: []receivers.Member{
			{ID: "L", Name: "L", Host: "192.0.2.10", Port: 7000, Model: "AudioAccessory5,1", AirPlay2: true},
			{ID: "R", Name: "R", Host: "192.0.2.11", Port: 7000, Model: "AudioAccessory5,1", AirPlay2: true},
		},
	})
	h.e.discovered = nil
	h.e.rebuildTargets()
	if h.e.maybeAutoConnect() {
		t.Fatal("auto-connect launched the remembered pair without a discovery answer")
	}
	if h.e.autoPendingAt.IsZero() {
		t.Fatal("the pair did not join the discovery wait")
	}
	pair := device.Device{
		ID: "stereo:tsid", Name: "Pair", StereoID: "tsid",
		Host: "192.0.2.10", Port: 7000, Model: "AudioAccessory5,1", AirPlay2: true, Online: true,
		Members: []device.Device{
			{ID: "L", Name: "L", Host: "192.0.2.10", Port: 7000, Model: "AudioAccessory5,1", AirPlay2: true, Online: true},
			{ID: "R", Name: "R", Host: "192.0.2.11", Port: 7000, Model: "AudioAccessory5,1", AirPlay2: true, Online: true},
		},
	}
	h.e.setDevices([]device.Device{pair})
	waitFor(t, func() bool { return h.e.selectedID == "stereo:tsid" })
}

func TestOnClosedRemembersRetransmitRatio(t *testing.T) {
	h := newHarness(t)
	h.e.setDevices([]device.Device{onlineDevice()})
	h.connect()
	h.launch()
	h.fake.stats = []sender.Stats{{Retransmits: 4, SentBlocks: 100}}
	h.e.onClosed()
	entry, ok := h.e.reg.Get(testDeviceID)
	if !ok || entry.LastRetransmits != 4 || entry.LastSentBlocks != 100 {
		t.Fatalf("remembered stats = %+v, ok=%v", entry, ok)
	}
}

// TestRememberSessionStatsPerTarget pins the per-target fold: each target's
// own counters land in its own registry entry, not the session total in the
// primary's row.
func TestRememberSessionStatsPerTarget(t *testing.T) {
	h, b := connectTwo(t)
	h.e.reg.Put(receivers.Entry{Key: b.ID, Kind: receivers.KindDiscovered})
	h.fake.stats = []sender.Stats{
		{Retransmits: 3, SentBlocks: 100},
		{Retransmits: 5, SentBlocks: 200},
	}
	h.e.publish()
	h.e.onClosed()

	first, ok := h.e.reg.Get(testDeviceID)
	if !ok || first.LastRetransmits != 3 || first.LastSentBlocks != 100 {
		t.Fatalf("first target stats = %+v ok=%v", first, ok)
	}
	second, ok := h.e.reg.Get(b.ID)
	if !ok || second.LastRetransmits != 5 || second.LastSentBlocks != 200 {
		t.Fatalf("second target stats = %+v ok=%v", second, ok)
	}
}

func TestRememberDiscoveredCachesGroupMembers(t *testing.T) {
	h := newHarness(t)
	group := device.Device{
		ID: "stereo:tsid", Name: "Pair", StereoID: "tsid",
		Host: "192.0.2.10", Port: 7000, Model: "AudioAccessory5,1",
		AirPlay2: true, Auth: device.AuthHAPTransient, Online: true,
		Members: []device.Device{
			{ID: "L", Name: "L", Host: "192.0.2.10", Port: 7000, Model: "AudioAccessory5,1", AirPlay2: true, Auth: device.AuthHAPTransient, Features: device.NewFeatures(1 << 41)},
			{ID: "R", Name: "R", Host: "192.0.2.11", Port: 7000, Model: "AudioAccessory5,1", AirPlay2: true, Auth: device.AuthHAPTransient, Features: device.NewFeatures(1 << 41)},
		},
	}
	h.e.setDevices([]device.Device{group})
	entry, ok := h.e.reg.Get("stereo:tsid")
	if !ok || len(entry.Members) != 2 || entry.Members[1].Host != "192.0.2.11" {
		t.Fatalf("remembered group = %+v, ok=%v", entry, ok)
	}
	if entry.Members[1].Features != 1<<41 || entry.Members[1].Auth != device.AuthHAPTransient {
		t.Fatalf("member capabilities = %+v", entry.Members[1])
	}
}

func TestCaptureErrorLogsOncePerMinute(t *testing.T) {
	h := newHarness(t)
	before := len(h.e.log.Lines())
	err := errors.New("capture: no audio output device")
	h.e.applyCaptureInfo(captureInfo{err: err})
	h.e.applyCaptureInfo(captureInfo{err: err})
	if got := len(h.e.log.Lines()) - before; got != 1 {
		t.Fatalf("capture error log lines = %d, want 1", got)
	}
	h.e.applyCaptureInfo(captureInfo{name: "扬声器", rate: 48000})
	if got := h.e.Snapshot().CaptureError; got != "" {
		t.Fatalf("stale capture error after recovery: %q", got)
	}
}

// TestUnsupportedPlatformDropsAppSelection pins the fail-closed load: a
// saved app selection from a build that offered it cannot strand system
// capture where the feature is no longer offered.
func TestUnsupportedPlatformDropsAppSelection(t *testing.T) {
	if capture.AppCaptureSupported() {
		t.Skip("per-app capture is offered on this platform")
	}
	h := newHarness(t)
	h.e.captureProcess = 1234
	h.e.captureApps = []string{"path:music"}
	h.e.captureAppNames = []string{"music.exe"}
	h.e.setsValue.CaptureProcessPID = 1234
	h.e.setsValue.CaptureProcessName = "music.exe"
	h.e.setsValue.CaptureAppIDs = []string{"path:music"}
	h.e.setsValue.CaptureAppNames = []string{"music.exe"}
	if !h.e.dropUnsupportedAppSelection() {
		t.Fatal("the stale app selection was not dropped")
	}
	if h.e.captureProcess != 0 || len(h.e.captureApps) != 0 || len(h.e.captureAppNames) != 0 {
		t.Fatalf("engine still holds the app selection")
	}
	if h.e.setsValue.CaptureProcessPID != 0 || len(h.e.setsValue.CaptureAppIDs) != 0 || len(h.e.setsValue.CaptureAppNames) != 0 {
		t.Fatalf("settings still hold the app selection")
	}
	if h.e.dropUnsupportedAppSelection() {
		t.Fatal("a second call reported a change")
	}
}

// TestLastSessionFirstFallsBackToTheLegacyDeviceID pins the upgrade path: a
// settings file written before LastTargets still seeds the selection.
func TestLastSessionFirstFallsBackToTheLegacyDeviceID(t *testing.T) {
	cfg := settings.Settings{LastDeviceID: "AA:00"}
	if got := lastSessionFirst(cfg); got != "AA:00" {
		t.Fatalf("fallback = %q, want the legacy device id", got)
	}
	cfg.LastTargets = []string{"combo:01", "AA:00"}
	if got := lastSessionFirst(cfg); got != "combo:01" {
		t.Fatalf("first = %q, want the remembered combo", got)
	}
}

// TestCleanDisconnectRebasesDropAccounting pins the session-end rule: a
// clean disconnect must end the drop session, so the next connection opens a
// fresh baseline and the session total starts at zero instead of inheriting
// the previous session's drops.
func TestCleanDisconnectRebasesDropAccounting(t *testing.T) {
	h := newHarness(t)
	fanout := &ring.Fanout{}
	fanout.Add(h.e.ring)
	h.e.captureSink = fanout
	h.addDevice()
	h.connect()
	h.launch()

	overflowRing(h.e.ring)
	h.e.publish()
	if h.e.Snapshot().DroppedSamples == 0 {
		t.Fatal("precondition: the streaming ring did not drop")
	}

	h.e.handleCommand(command{kind: cmdDisconnect})
	h.connect()
	h.launch()
	if got := h.e.Snapshot().DroppedSamples; got != 0 {
		t.Fatalf("session drops after a clean reconnect = %d, want 0", got)
	}
}

// TestRememberDiscoveredUpdatesKnownZeroFeatures pins the cache rule: an
// advertisement with a parsed zero features value is the receiver's current
// truth and replaces the cached bits; an unknown value leaves the cache.
func TestRememberDiscoveredUpdatesKnownZeroFeatures(t *testing.T) {
	h := newHarness(t)
	h.e.setDevices([]device.Device{{
		ID: testDeviceID, Name: "客厅 HomePod", Host: "192.0.2.10", Port: 7000,
		Model: "AudioAccessory5,1", Auth: device.AuthHAPTransient, AirPlay2: true,
		Features: device.NewFeatures(1 << 41),
	}})
	if entry, ok := h.e.reg.Get(testDeviceID); !ok || entry.Features != 1<<41 {
		t.Fatalf("cached features = %+v ok=%v, want bit 41", entry, ok)
	}

	h.e.setDevices([]device.Device{{
		ID: testDeviceID, Name: "客厅 HomePod", Host: "192.0.2.10", Port: 7000,
		Model: "AudioAccessory5,1", Auth: device.AuthHAPTransient, AirPlay2: true,
		Features: device.NewFeatures(0),
	}})
	entry, ok := h.e.reg.Get(testDeviceID)
	if !ok || entry.Features != 0 {
		t.Fatalf("features after a known-zero advertisement = %d ok=%v, want 0", entry.Features, ok)
	}
	if entry.FeaturesUnknown {
		t.Fatal("a parsed zero must not read as unknown")
	}
}
