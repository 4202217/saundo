package engine

// Resumed tells the engine that the machine woke from sleep. The app forwards
// mygo.Power.OnResume here: the engine cannot see the sleep from its own
// sockets, because they usually die without a close event.
func (e *Engine) Resumed() { e.send(command{kind: cmdResume}) }

// onSystemResume rebuilds the session that the machine's sleep invalidated.
//
// The sockets die with the sleep, but a half-open connection keeps reporting
// a live stream: the sender's writes land in the local buffer, the receiver
// never answers, and no close event is ever raised, so the engine never arms
// its own reconnect. A retry that was already armed is aimed at a network
// that no longer exists. Closing the session here hands it to the ordinary
// retry path with a fresh ladder: after a resume the discovery of a pair can
// take far longer than the ladder lasts, and a spent budget would leave the
// session stopped for good.
func (e *Engine) onSystemResume() {
	if e.stopping {
		return
	}
	if e.tr == nil {
		// A retry armed before the sleep restarts here, and so does one that
		// gave up its ladder before the sleep: the wake is a new network. A
		// password prompt is waiting for the user, not for the network.
		if e.life.reconnectWanted || (e.reconnectShouldRetry() && len(e.life.wantedKeys) > 0 && !e.passwordRequired) {
			e.life.resumeRetry(e.now())
			e.logf("system resumed: retrying the connection now")
			e.publish()
		}
		return
	}
	// A PIN prompt cannot survive the sleep: the code on the receiver's
	// screen expired with it, so the session is rebuilt like any other.
	e.logf("system resumed: the session did not survive the sleep; reconnecting")
	e.closeSession(true) // the local mute stays held for the rebuild
	if !e.reconnectShouldRetry() {
		// Reconnect is off: the session is over, not retried.
		e.life.cancelRetry()
		e.restoreLocalMute()
		e.publish()
		return
	}
	e.life.resumeRetry(e.now())
	e.publish()
}
