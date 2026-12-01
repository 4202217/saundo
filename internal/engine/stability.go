package engine

import (
	"time"

	"saundo/internal/airplay/sender"
)

// The stability window is the trailing span the connection page judges
// stutter over. Joining a receiver or rebuilding a cohort can pad a packet or
// two with silence; that is a blip, not a session that is stuttering now, so
// the verdict and the counters beside it forget trouble older than this span.
const (
	stabilityWindow      = 60 * time.Second
	stabilitySampleEvery = time.Second
	// stabilityPublishEvery is how often a streaming session refreshes its
	// diagnostics. Without it the window could never age out on a quiet
	// session, because the engine publishes only on events.
	stabilityPublishEvery = 5 * time.Second
)

// stabilityCounts is the trailing-window evidence the projections read.
// Members follows the transport's sender order, so a target's count is the
// sum over its own members.
type stabilityCounts struct {
	Underruns     uint64
	Dropped       uint64
	SendErrors    uint64
	EncryptErrors uint64
	Members       []uint64
}

// counterWindow tracks how far a cumulative counter has grown since the
// trailing window began. Samples are throttled: a reading taken less than
// stabilitySampleEvery after the previous one replaces it, so a volume drag
// that publishes repeatedly cannot pile up samples. A counter that moves
// backwards means its sender session restarted, and the window starts over.
type counterWindow struct {
	samples []counterSample
}

type counterSample struct {
	at time.Time
	v  uint64
}

func (w *counterWindow) add(at time.Time, v uint64) {
	n := len(w.samples)
	if n == 0 {
		w.samples = append(w.samples, counterSample{at: at, v: v})
		return
	}
	last := &w.samples[n-1]
	if v < last.v {
		w.samples = append(w.samples[:0], counterSample{at: at})
		return
	}
	if at.Sub(last.at) < stabilitySampleEvery {
		last.v = v
		return
	}
	w.samples = append(w.samples, counterSample{at: at, v: v})
}

// recent is the counter's growth over the trailing window. A session younger
// than the window is measured from its transport's zero start, so its first
// minute reports everything it did.
func (w *counterWindow) recent(now time.Time) uint64 {
	n := len(w.samples)
	if n == 0 {
		return 0
	}
	cutoff := now.Add(-stabilityWindow)
	base, keep := uint64(0), 0
	for i, s := range w.samples {
		if s.at.After(cutoff) {
			break
		}
		base, keep = s.v, i
	}
	w.samples = w.samples[keep:]
	last := w.samples[len(w.samples)-1].v
	if last < base {
		return 0
	}
	return last - base
}

// sessionStability is the engine's trailing-window view: one underrun window
// per sender member for the device rows, and session windows for the counters
// the stability verdict reads. observe runs once per publish, before either
// projection reads recent.
type sessionStability struct {
	members       []counterWindow
	dropped       counterWindow
	sendErrors    counterWindow
	encryptErrors counterWindow
	recent        stabilityCounts
	clockAt       time.Time
	capAt         time.Time
	capFrames     uint64
	flagAt        time.Time
	flagDisc      uint64
	flagSilent    uint64
	satPrev       []bool
}

// observe folds the transport's current counters into the windows and
// recomputes the trailing-window values. Empty member stats keep the dropped
// window alive; only reset ends the session's view.
func (s *sessionStability) observe(now time.Time, members []sender.Stats, dropped uint64) {
	if len(s.members) != len(members) {
		s.members = make([]counterWindow, len(members))
		s.recent.Members = make([]uint64, len(members))
	}
	var send, encrypt uint64
	s.recent.Underruns = 0
	for i, m := range members {
		s.members[i].add(now, m.Underruns)
		s.recent.Members[i] = s.members[i].recent(now)
		s.recent.Underruns += s.recent.Members[i]
		send += m.SendErrors
		encrypt += m.EncryptErrors
	}
	s.dropped.add(now, dropped)
	s.recent.Dropped = s.dropped.recent(now)
	s.sendErrors.add(now, send)
	s.recent.SendErrors = s.sendErrors.recent(now)
	s.encryptErrors.add(now, encrypt)
	s.recent.EncryptErrors = s.encryptErrors.recent(now)
}

// reset forgets the view when the session's transport closes: its counters
// belonged to the transport that just ended.
func (s *sessionStability) reset() { *s = sessionStability{} }

// clockDiagEvery is how often a streaming session logs its clock picture. The
// PTP offset is boot-relative and huge, so only its slope matters: a linear
// slope is the rate difference between this host's media clock and the
// receiver's own clock, which slowly drains the receiver's jitter buffer. The
// member ring level shows the separate capture-versus-pacer balance.
const clockDiagEvery = 30 * time.Second

// logClockDiag writes one clock line per interval while streaming, so a
// session that starts crackling after tens of minutes can be dated against a
// measured clock drift instead of a guess. The cushion is the sender's real
// content buffer (resampler staging plus ring); the controller holds it near
// the start cushion.
func (e *Engine) logClockDiag(now time.Time) {
	if !e.stability.clockAt.IsZero() && now.Sub(e.stability.clockAt) < clockDiagEvery {
		return
	}
	e.stability.clockAt = now
	// The capture delivery rate over the interval: below ~48000 fps means the
	// source or the endpoint is starving the sender, above means a burst. The
	// flag deltas count packets whose buffer flags mark a hole in the
	// content: a glitch that entered the stream before capture shows there
	// and nowhere else. A negative delta after a counter reset reports 0.
	capFPS := -1.0
	dc, sil := int64(-1), int64(-1)
	if e.capture != nil {
		cs := e.capture.Stats()
		frames := cs.Frames
		if !e.stability.capAt.IsZero() {
			if dt := now.Sub(e.stability.capAt).Seconds(); dt > 0 {
				capFPS = float64(frames-e.stability.capFrames) / dt
			}
		}
		e.stability.capAt, e.stability.capFrames = now, frames
		if !e.stability.flagAt.IsZero() {
			dc = int64(cs.Discontinuities) - int64(e.stability.flagDisc)
			sil = int64(cs.Silent) - int64(e.stability.flagSilent)
			if dc < 0 {
				dc = 0
			}
			if sil < 0 {
				sil = 0
			}
		}
		e.stability.flagAt, e.stability.flagDisc, e.stability.flagSilent = now, cs.Discontinuities, cs.Silent
	}
	members := e.tr.Stats()
	peers := e.tr.PTPPeers()
	if len(peers) == len(members) {
		for i, p := range peers {
			e.logf("clock: %s ptp offset %.6f s ready=%v cushion=%d frames corr=%.0f ppm media=%d cap=%.0f fps underruns=%d dc=%d sil=%d",
				p.Name, p.OffsetMS/1000, p.Ready, members[i].CushionFrames, members[i].CushionCorrPPM,
				members[i].FramesSent, capFPS, members[i].Underruns, dc, sil)
		}
	} else {
		for _, p := range peers {
			e.logf("clock: %s ptp offset %.6f s ready=%v cap=%.0f fps", p.Name, p.OffsetMS/1000, p.Ready, capFPS)
		}
		for i, st := range members {
			name := ""
			if i < len(e.plan.members) {
				name = e.plan.members[i].device.Name
			}
			e.logf("clock: %s cushion=%d frames corr=%.0f ppm media=%d underruns=%d",
				name, st.CushionFrames, st.CushionCorrPPM, st.FramesSent, st.Underruns)
		}
	}
	e.reportSaturation(members)
}

// reportSaturation logs the edge when a member's cushion controller first
// clamps at the rail: the capture deficit has outrun the loop's authority,
// the cushion drains into pads until it recovers, and the pads are audible
// on real content.
func (e *Engine) reportSaturation(members []sender.Stats) {
	if len(e.stability.satPrev) != len(members) {
		e.stability.satPrev = make([]bool, len(members))
		for i, m := range members {
			e.stability.satPrev[i] = m.CushionSat
		}
	} else {
		for i, m := range members {
			if m.CushionSat && !e.stability.satPrev[i] {
				name := ""
				if i < len(e.plan.members) {
					name = e.plan.members[i].device.Name
				}
				e.logf("cushion controller saturated at %.0f ppm (%s): capture is under-delivering real time; padded audio likely",
					m.CushionCorrPPM, name)
			}
			e.stability.satPrev[i] = m.CushionSat
		}
	}
}

// statsDue reports whether the streaming session should publish its
// diagnostics now. The window needs a publish after trouble ages out, so this
// timer is what turns 有卡顿 back into 良好 without another engine event.
func (e *Engine) statsDue(now time.Time) bool {
	if e.tr == nil || e.tr.State() != sender.StateStreaming {
		e.statsAt = time.Time{}
		return false
	}
	if !e.statsAt.IsZero() && now.Before(e.statsAt) {
		return false
	}
	e.statsAt = now.Add(stabilityPublishEvery)
	e.logClockDiag(now)
	return true
}

// streams.
func (e *Engine) statsWake() time.Time {
	if e.tr == nil || e.tr.State() != sender.StateStreaming {
		return time.Time{}
	}
	if e.statsAt.IsZero() {
		return e.now()
	}
	return e.statsAt
}
