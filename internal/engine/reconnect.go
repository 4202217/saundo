package engine

import (
	"errors"
	"fmt"
	"time"
)

// The automatic reconnect loop. It lives apart from the engine's command
// dispatch because its policy is a ladder plus a set of refusals, and it is
// the part a system sleep invalidates.

func (e *Engine) planReconnect() {
	delay, scheduled := e.life.planRetry(e.now())
	if scheduled {
		e.logf("reconnect scheduled in %s (attempt %d)", delay, e.life.reconnectNum)
	} else {
		e.fail(ErrReconnectStopped, fmt.Sprint(e.life.reconnectNum))
		e.logf("giving up after %d reconnect attempts", e.life.reconnectNum)
	}
	e.publish()
}

func (e *Engine) reconnectPendingOff() {
	e.life.cancelRetry()
	e.publish()
}

// armReconnect schedules the next automatic retry when the gate allows one
// and none is pending. The zero retry time is the once guard: a retry that is
// already armed is consumed by its own due tick.
func (e *Engine) armReconnect() {
	if e.reconnectShouldRetry() && e.life.reconnectAt.IsZero() {
		e.planReconnect()
	}
}

func (e *Engine) attemptReconnect() {
	if e.life.retryDue(e.tr != nil && e.tr.Active(), e.now()) == retryPushOut {
		return
	}
	keys := e.pruneWanted(e.life.wantedKeys)
	if len(keys) == 0 {
		// The session is over while the wait goes on; the connection mute
		// must not outlive it (a wake-triggered rebuild holds the mute).
		e.restoreLocalMute()
		// The wait is indefinite by design; the log line is not. Throttle it
		// so a device that never returns logs once a minute, not every 5 s.
		e.life.reconnectAt = e.now().Add(5 * time.Second)
		if e.lastMissingLogAt.IsZero() || e.now().Sub(e.lastMissingLogAt) >= time.Minute {
			e.lastMissingLogAt = e.now()
			e.logf("reconnect: device %s not discovered yet", e.selectedID)
		}
		return
	}
	e.lastMissingLogAt = time.Time{}
	// A target that no longer passes a command guard (local, FairPlay, a
	// stereo member gone, a moved endpoint) is a synchronous refusal: surface
	// it, keep the wanted set, and let the backoff try again.
	if key, err := e.validateWanted(keys); err != nil {
		if errors.Is(err, errAwaitInput) {
			// The prompt is already set. Waiting for the user is not a
			// failure; the retry resumes when the user acts.
			e.restoreLocalMute()
			e.logf("reconnect: %s needs the user's input; waiting", key)
			e.publish()
			return
		}
		e.failPlan(err)
		e.settleReconnectRefusal(fmt.Sprintf("reconnect: %s refused: %v", key, err), err)
		e.publish()
		return
	}
	e.clearPasswordPrompt()
	e.life.setWanted(keys)
	e.life.attemptStarted()
	plan, err := e.buildPlan(keys)
	if err != nil {
		// A guard or clock conflict is deterministic; rebuilding the same
		// plan cannot succeed. Surface it and re-arm the backoff rather than
		// stopping the retry loop.
		e.failPlan(err)
		e.settleReconnectRefusal(fmt.Sprintf("reconnect: plan refused: %v", err), err)
		e.publish()
		return
	}
	e.startPlan(plan, false)
}

// settleReconnectRefusal decides what a refused automatic retry costs and
// reports it. A refusal that only says the target is not reachable right now
// is a wait, not a failed attempt: it must not spend the ladder, or a pair
// that re-announces a minute after a system resume would stop the retry loop
// before discovery caught up. The wait keeps polling at the steady delay and
// logs once a minute, like a target that is not discovered yet. Every other
// refusal is a real attempt and keeps the backoff.
func (e *Engine) settleReconnectRefusal(msg string, err error) {
	if targetUnavailable(err) {
		// The session is over while the retry waits for the receiver to
		// return; the connection mute must not outlive it.
		e.restoreLocalMute()
		if e.lastOfflineLogAt.IsZero() || e.now().Sub(e.lastOfflineLogAt) >= time.Minute {
			e.lastOfflineLogAt = e.now()
			e.logf("%s; waiting for it", msg)
		}
		e.life.waitForTarget(e.now())
		return
	}
	e.lastOfflineLogAt = time.Time{}
	e.logf("%s", msg)
	e.armReconnect()
}

func (e *Engine) reconnectShouldRetry() bool {
	return e.life.mayAutoRetry(e.stopping, e.setsValue.Reconnect, e.selectedID != "")
}
