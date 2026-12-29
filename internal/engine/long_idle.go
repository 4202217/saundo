package engine

import (
	"time"

	"saundo/internal/airplay/sender"
)

// longIdleRebuildAfter is how long the captured source may stay silent before
// the session is rebuilt. A HomePod 27.3 stereo pair stops rendering the
// realtime stream after a long silent stretch even though RTP keeps flowing
// with the compact silence frame: the display state, a volume change, and a
// fresh cover do not revive it, and only a new session does (measured
// 2026-11-24). Thirty minutes is the maintainer's middle ground after the
// 2026-11-25 failure: a 59-minute silence resumed with PLC static, so the
// limit sits below an hour, while the 5-minute resume of 2026-11-10 was clean.
// The engine rebuilds at the threshold while the source is still silent, so
// the first audible block does not pay the connect; a receiver that gives up
// sooner than the threshold still needs a manual reconnect.
const longIdleRebuildAfter = 30 * time.Minute

// rebuildAfterLongIdle keeps the session younger than the receiver's
// long-silence wedge. It rebuilds proactively while the source stays silent
// past the threshold, and it keeps the resume-time rebuild as the fallback for
// a gap that grew while the engine was not ticking (a system sleep) or for a
// rebuild that was pending while the target was away. It reports whether a
// rebuild started.
func (e *Engine) rebuildAfterLongIdle() bool {
	if e.silence == nil {
		return false
	}
	if e.longIdlePending {
		if e.rebuildPendingLongIdle() {
			return true
		}
	}
	loud := e.silence.LastLoud()
	if loud.After(e.lastLoudSeen) {
		return e.rebuildOnResume(loud)
	}
	return e.rebuildWhileSilent(e.now())
}

// rebuildOnResume rebuilds when the source becomes audible again after a long
// silent stretch. It is the fallback: with the proactive rebuild below the
// session is usually already fresh, and this path fires for a gap that grew
// while the engine was not ticking (a system sleep) or when the proactive
// rebuild was refused. A gap shorter than the threshold keeps the live stream
// and its seamless resume.
func (e *Engine) rebuildOnResume(loud time.Time) bool {
	gap := loud.Sub(e.lastLoudSeen)
	e.lastLoudSeen = loud
	// Record the measured gap on every long resume, so a missed rebuild shows
	// whether the silence was under the threshold or a guard refused it.
	if gap >= 5*time.Minute {
		e.logf("source audible after %s of silence (rebuild threshold %s)", gap.Round(time.Second), longIdleRebuildAfter)
	}
	if gap < longIdleRebuildAfter || e.stopping || e.tr == nil || e.tr.State() != sender.StateStreaming {
		return false
	}
	if e.tr.Pushing() {
		// The pacer never suspended (an AirPlay 1 receiver, or one that
		// refused the pause): its continuous silence kept the renderer fed,
		// so there is no renderer to revive.
		return false
	}
	if e.tr.WaitingForPin() || !e.plan.live() {
		return false
	}
	if missing, offline, ok := e.sessionAddressable(); !ok {
		// The audible block is consumed, but the rebuild is not. Keep the
		// intent pending so the first wake after the target returns still
		// rebuilds; otherwise a receiver that was briefly unreachable keeps
		// the live stream and stays silent for the rest of the session.
		e.longIdlePending = true
		if !e.longIdlePendingLog {
			e.longIdlePendingLog = true
			name := missing
			if name == "" {
				name = offline
			}
			e.logf("long idle %s: %s is unavailable; keeping the live stream, rebuild pending", gap.Round(time.Second), name)
		}
		return false
	}
	e.longIdlePending = false
	e.longIdlePendingLog = false
	old := e.tr
	e.logf("long idle %s: rebuilding the session on resume", gap.Round(time.Second))
	e.life.userRebuild()
	e.rebuildSession()
	return e.tr != nil && e.tr != old
}

// rebuildWhileSilent refreshes the session while the source stays silent. The
// wedge is the silent age of the session, not the moment playback returns, so
// rebuilding at the threshold keeps the next resume on a session younger than
// the threshold and moves the connect out of the first audible moment. It
// repeats every threshold, because a session that stays silent ages like any
// other. A refused rebuild is deterministic, so the next attempt waits for the
// next threshold instead of retrying on every tick.
func (e *Engine) rebuildWhileSilent(now time.Time) bool {
	if now.Sub(e.lastLoudSeen) < longIdleRebuildAfter || now.Before(e.life.silentRebuildAt) {
		return false
	}
	if e.stopping || e.tr == nil || e.tr.State() != sender.StateStreaming {
		return false
	}
	if e.tr.Pushing() || e.tr.WaitingForPin() || !e.plan.live() {
		return false
	}
	if missing, offline, ok := e.sessionAddressable(); !ok {
		// Nothing will become audible to trigger the resume path, so keep the
		// intent pending and let the first return rebuild it.
		e.longIdlePending = true
		if !e.longIdlePendingLog {
			e.longIdlePendingLog = true
			name := missing
			if name == "" {
				name = offline
			}
			e.logf("long idle %s: %s is unavailable; rebuild pending", now.Sub(e.lastLoudSeen).Round(time.Second), name)
		}
		return false
	}
	old := e.tr
	e.logf("long idle %s: rebuilding the session while silent", now.Sub(e.lastLoudSeen).Round(time.Second))
	e.life.autoRebuild()
	e.rebuildSession()
	if e.tr == nil || e.tr == old {
		e.life.silentRebuildAt = now.Add(longIdleRebuildAfter)
		return false
	}
	e.life.silentRebuildAt = time.Time{}
	return true
}

// rebuildPendingLongIdle runs the rebuild a long gap asked for while the
// target was unreachable. The first wake after the address returns performs
// it, even when no new audible block arrives.
func (e *Engine) rebuildPendingLongIdle() bool {
	if e.stopping || e.tr == nil || e.tr.State() != sender.StateStreaming || !e.plan.live() {
		e.longIdlePending = false
		e.longIdlePendingLog = false
		return false
	}
	if e.tr.WaitingForPin() {
		e.longIdlePending = false
		e.longIdlePendingLog = false
		return false
	}
	// A reachable target may have resumed and started pushing while this
	// intent waited; that does not satisfy the rebuild for the target that
	// has only now become addressable.
	missing, offline, ok := e.sessionAddressable()
	if !ok {
		if !e.longIdlePendingLog {
			e.longIdlePendingLog = true
			name := missing
			if name == "" {
				name = offline
			}
			e.logf("long idle: %s is unavailable; rebuild still pending", name)
		}
		return false
	}
	e.longIdlePending = false
	e.longIdlePendingLog = false
	old := e.tr
	e.logf("long idle: the target is reachable; rebuilding the pending session")
	e.life.autoRebuild()
	e.rebuildSession()
	return e.tr != old
}

// resetIdle returns the session's idle tracking to the active phase and
// re-anchors the long-idle clock to the new session, so a resume from before
// the session cannot rebuild it.
func (e *Engine) resetIdle() {
	e.idle = idleActive
	e.standbyHoldAt = time.Time{}
	e.darkBaseline = time.Time{}
	e.lastLoudSeen = e.now()
	e.longIdlePending = false
	e.longIdlePendingLog = false
	e.life.silentRebuildAt = time.Time{}
	if e.silence != nil {
		e.silence.SetPaused(false)
	}
}
