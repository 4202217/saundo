package engine

import (
	"time"

	raopio "saundo/internal/airplay/io"
	"saundo/internal/airplay/sender"
	"saundo/internal/audio/ring"
)

// LaunchFailure names the member whose handshake failed. Auth marks a receiver
// that refused the saved password, which retrying cannot fix.
type LaunchFailure struct {
	TargetKey string
	DeviceID  string
	Name      string
	Auth      bool
}

// PTPPeer is one member's view of its receiver clock, for the streaming clock
// diagnostic. OffsetMS is meaningless as an absolute value (a receiver's PTP
// clock has its own epoch); the slope between samples is the rate difference
// between the media clock and that receiver's clock.
type PTPPeer struct {
	Name     string
	Ready    bool
	OffsetMS float64
}

// transport is one live sender session. The production implementation is a
// cohort of one or more senders sharing one start gate and at most one PTP
// role; tests replace it.
type transport interface {
	Events() <-chan raopio.Event
	// Dead closes when the transport is beyond saving (a member died, a
	// launch failed) and closeSession must run. Nil for transports that never
	// signal this.
	Dead() <-chan struct{}
	// LostTarget names the target whose member closed first. The engine keeps
	// the other members playing instead of retrying the whole cohort. Empty
	// when the failure has no single owner (a launch failure).
	LostTarget() string
	// Failure names the member whose launch failed this attempt, empty when
	// the failure has no single owner.
	Failure() LaunchFailure
	// Start opens every member's handshake. Endpoints and auth ride the plan.
	Start()
	Stop()
	Active() bool
	State() sender.State
	HandleEvent(ev raopio.Event)
	Tick()
	NextDeadline() time.Time
	// SetPaused suspends or resumes the audio pacer. It reports whether the
	// transport applied the request.
	SetPaused(paused bool) bool
	// Pushing reports whether the realtime stream is currently sending RTP.
	Pushing() bool
	SetIdentity(id sender.Identity)
	Rings() []*ring.Buffer
	SetInputFormat(rate int)
	// SetTargetVolume applies a volume to one target's members; a pair shares
	// it and a single receiver gets its own.
	SetTargetVolume(key string, pct float64)
	// SetTargetChannel applies a stereo map to one target's members without a
	// session rebuild.
	SetTargetChannel(key string, mode sender.ChannelMode)
	// SetMemberChannel applies a stereo map to one member by its index within
	// its target's window. A combo's swap addresses each side directly, which
	// the whole-target setter cannot express.
	SetMemberChannel(key string, index int, mode sender.ChannelMode)
	SetStrictReceiverAuth(strict bool)
	SubmitPin(code string)
	WaitingForPin() bool
	// InitialVolumePercentFor is the first report among one target's members.
	InitialVolumePercentFor(key string) (float64, bool)
	SetNowPlaying(title, artist, album string, cover []byte, coverMIME string)
	SetLampArtwork(data []byte, mime string, on bool)
	SetPlaybackState(playing bool)
	PTP() (active, ready bool, offsetMS float64)
	// PTPPeers reports each PTP member's own receiver clock, in member order.
	PTPPeers() []PTPPeer
	// Stats returns one sender.Stats per member session, in plan order.
	Stats() []sender.Stats
	// DroppedEvents is how many host notifications the event queue discarded
	// for this session.
	DroppedEvents() uint64
}
