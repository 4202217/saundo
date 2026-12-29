package engine

import (
	"errors"
	"time"

	"saundo/internal/airplay/device"
	"saundo/internal/receivers"
)

// autoPendingWait bounds how long the launch waits for a flagged row that
// has no address yet. Discovery usually answers within seconds; past the
// wait, the silent row drops and the rest launch, so one receiver that never
// comes back cannot hold the whole flagged set hostage.
const autoPendingWait = 15 * time.Second

func (e *Engine) autoPendingWake() time.Time {
	if e.autoPendingAt.IsZero() {
		return time.Time{}
	}
	return e.autoPendingAt.Add(autoPendingWait)
}

func (e *Engine) autoPendingDue(now time.Time) bool {
	return !e.autoTried && !e.autoPendingAt.IsZero() && !now.Before(e.autoPendingAt.Add(autoPendingWait))
}

// maybeAutoConnect connects the flagged receiver set once, when every row in
// it is addressable: the registry's auto-connect flags are the launch set,
// the same rows a user click would use, and they open as one cohort in
// registry order. A manual row is addressable immediately, a discovered one
// on the first snapshot that reports it online, and a remembered one through
// its cached endpoint. A row with no address holds the launch for discovery
// up to autoPendingWait, then drops with a line and the rest launch. A user
// connect or disconnect ends the launch phase, and a failure falls through
// to the ordinary reconnect policy.
//
// A target whose validity depends on a relationship — a software combo, or a
// remembered official pair — waits for this session's discovery to speak about
// its members before it launches from cache. The registry cannot answer: a
// relationship can be made or dissolved while the app is closed. Silence is
// unknown, not consent, so a relationship row that nothing vouches for drops
// at the deadline instead of launching on a guess.
func (e *Engine) maybeAutoConnect() bool {
	if e.autoTried {
		return false
	}
	flagged := receivers.AutoTargets(e.reg)
	if len(flagged) == 0 {
		e.autoTried = true
		e.autoPendingAt = time.Time{}
		return false
	}
	if e.tr != nil || e.life.reconnectWanted {
		e.autoTried = true
		e.autoPendingAt = time.Time{}
		return false
	}
	keys, views, pending, held := e.autoConnectSet(flagged)
	if len(pending) > 0 || len(held) > 0 {
		if e.autoPendingAt.IsZero() {
			e.autoPendingAt = e.now()
			return false
		}
		if e.now().Before(e.autoPendingAt.Add(autoPendingWait)) {
			return false
		}
		// The wait is up: the unanswering rows drop and the rest launch. The
		// flag stays on the dropped row, so the next app start tries it again.
		for _, key := range pending {
			e.logf("auto-connect: dropping %s; no address after %s", key, autoPendingWait)
		}
		for _, key := range held {
			e.logf("auto-connect: dropping %s; the stereo state stayed unknown after %s", key, autoPendingWait)
		}
	}
	e.autoTried = true
	e.autoPendingAt = time.Time{}
	if len(keys) == 0 {
		return false
	}
	e.connectLaunch(keys, views, keys[0])
	return true
}

// autoConnectSet resolves the flagged launch set. Every kept key resolves to
// a wire view; an offline remembered row reads from its cached endpoint, the
// same view a user click on the offline row would validate. A row that no
// longer resolves or is structurally unusable (a stale unpaired group, the
// local receiver) drops with a line; a row that merely has no endpoint yet
// joins pending, so the caller waits for discovery rather than launching a
// partial set — and can drop exactly those rows once its wait runs out. A
// relationship row that discovery has not vouched for joins held, the same
// wait with a fail-closed ending.
func (e *Engine) autoConnectSet(flagged []string) (keys []string, views map[string]receivers.Target, pending, held []string) {
	views = make(map[string]receivers.Target, len(flagged))
	keys = make([]string, 0, len(flagged))
	have := make(map[string]bool, len(flagged)+1)
	add := func(key string, t receivers.Target) {
		if have[key] {
			return
		}
		have[key] = true
		keys = append(keys, key)
		views[key] = t
	}
	for _, key := range flagged {
		if have[key] {
			continue
		}
		t, found := e.target(key)
		if !found {
			e.logf("auto-connect: dropping %s; it is no longer remembered", key)
			continue
		}
		if t.Invalid && !t.Entry.IsCombo() {
			// The combo branch below owns the handover to the official pair;
			// this is the fail-closed catch for anything else marked invalid.
			e.logf("auto-connect: %s is invalid; a member belongs to an official stereo pair", t.Entry.DisplayName())
			continue
		}
		if t.Device.StereoID != "" && len(t.Device.Members) == 0 {
			// A receiver advertised as one half of a pair is not a standalone
			// target; flagged beside its pair it would fail the shared plan.
			e.logf("auto-connect: %s is a stereo-pair member; skipping", t.Entry.DisplayName())
			continue
		}
		if t.Entry.IsCombo() {
			// A combo is a relationship, not an identity: the registry cannot
			// say whether its members still play alone, and a relationship can
			// change while the app is closed. The launch waits for discovery.
			if t.Invalid {
				if successor, ok := e.comboSuccessor(t); ok {
					e.logf("auto-connect: %s hands the launch to the official pair %s",
						t.Entry.DisplayName(), successor.Device.Name)
					add(successor.Entry.Key, successor)
				} else {
					e.logf("auto-connect: %s is invalid; a member belongs to an official stereo pair", t.Entry.DisplayName())
				}
				continue
			}
			if !e.comboRelationshipKnown(t) {
				held = append(held, key)
				continue
			}
			// A combo launches from its members' own rows: an online member
			// takes its live view, an offline one reads its cached endpoint,
			// and a member with no address yet holds the launch for discovery.
			members := make([]device.Device, 0, len(t.Entry.Members))
			broken, addressless := false, false
			for _, m := range t.Entry.Members {
				mt, mfound := e.target(m.ID)
				if !mfound {
					e.logf("auto-connect: %s lost member %s; skipping", t.Entry.DisplayName(), m.Name)
					broken = true
					break
				}
				md := mt.Device
				if !md.Online {
					cached, ok := receivers.CachedDevice(mt.Entry, e.hasPassword(mt.Entry.Key))
					if !ok {
						addressless = true
						break
					}
					md = cached
				}
				if md.Host == "" || md.Port == 0 {
					addressless = true
					break
				}
				members = append(members, md)
			}
			if broken {
				continue
			}
			if addressless {
				pending = append(pending, key)
				continue
			}
			t.Device = receivers.ComboDevice(t.Entry, members)
			add(key, t)
			continue
		}
		d := t.Device
		if t.Entry.IsGroup() && !t.Seen {
			// A remembered pair is a relationship too. The members advertising
			// standalone prove it was dissolved; silence is unknown, and a
			// stale pair must not launch on a guess.
			if e.pairIsStandalone(t.Entry) {
				e.logf("auto-connect: %s is a stale stereo pair; skipping", t.Entry.DisplayName())
				continue
			}
			held = append(held, key)
			continue
		}
		if !t.Entry.IsGroup() && !t.Entry.IsCombo() {
			// A standalone row can be absorbed by an official pair: either the
			// user paired it, or it was one half of a combo whose flag came
			// back on unlink. The pair wins, exactly as it does for a combo.
			if pair, ok := e.seenPairFor(t.Entry.Key); ok {
				if e.pairLaunchable(pair) {
					e.logf("auto-connect: %s hands the launch to the official pair %s",
						t.Entry.DisplayName(), pair.Device.Name)
					add(pair.Entry.Key, pair)
				} else {
					e.logf("auto-connect: %s belongs to the official pair %s; skipping",
						t.Entry.DisplayName(), pair.Entry.DisplayName())
				}
				continue
			}
			if !t.Seen {
				if _, ok := e.rememberedPairFor(t.Entry.Key); ok {
					// Memory says this receiver belongs to a pair. Wait for the
					// network to confirm the pair still exists or that it was
					// dissolved, instead of launching one half on a guess.
					held = append(held, key)
					continue
				}
			}
		}
		if d.Local {
			e.logf("auto-connect: %s is the local receiver; skipping", d.Name)
			continue
		}
		if !d.Online {
			// The registry remembers the address, so a launch does not have
			// to wait for mDNS. Discovery keeps running and replaces this
			// view. The cached view is addressable by definition, which a
			// merged offline row is not: that is what distinguishes launch
			// from a user click.
			cached, ok := receivers.CachedDevice(t.Entry, e.hasPassword(t.Entry.Key))
			if !ok {
				pending = append(pending, key)
				continue
			}
			t.Device = cached
			d = cached
		}
		if d.Host == "" || d.Port == 0 {
			pending = append(pending, key)
			continue
		}
		add(key, t)
	}
	return keys, views, pending, held
}

// comboRelationshipKnown reports whether discovery has spoken about every
// member of the combo this session. A member seen on its own proves it no
// longer plays in a pair; a member claimed by an official pair makes the
// target Invalid before this runs. An all-manual combo needs no network
// answer because no pair can claim a local key. Any unseen or unresolved
// member leaves the relationship unknown.
func (e *Engine) comboRelationshipKnown(t receivers.Target) bool {
	for _, m := range t.Entry.Members {
		mt, found := e.target(m.ID)
		if !found {
			return false
		}
		if mt.Entry.IsManual() {
			continue
		}
		if !mt.Seen {
			return false
		}
	}
	return true
}

// comboSuccessor resolves the official pair named by the merged row when it is
// a launchable pair right now. An offline pair is not a successor: opening it
// would fail the whole launch and take the rest of the set with it.
func (e *Engine) comboSuccessor(t receivers.Target) (receivers.Target, bool) {
	if t.SuccessorKey == "" {
		return receivers.Target{}, false
	}
	st, ok := e.target(t.SuccessorKey)
	if !ok || !e.pairLaunchable(st) {
		return receivers.Target{}, false
	}
	return st, true
}

// pairLaunchable reports whether the target is an official pair the launch can
// open now: a stereo group with both members online.
func (e *Engine) pairLaunchable(t receivers.Target) bool {
	d := t.Device
	return d.IsStereoGroup() && d.Online && len(d.Members) == 2
}

// seenPairFor returns the official pair advertising id as a member right now,
// if any. A speaker that joined a pair stops advertising standalone, so its
// remembered row must not launch on its own.
func (e *Engine) seenPairFor(id string) (receivers.Target, bool) {
	for _, d := range e.discovered {
		if !d.IsStereoGroup() {
			continue
		}
		for _, m := range d.Members {
			if m.ID == id {
				return e.target(d.ID)
			}
		}
	}
	return receivers.Target{}, false
}

// rememberedPairFor returns the remembered official pair whose members include
// id. Memory cannot prove the pair still exists, so a hit only extends the
// wait for discovery rather than blocking the launch.
func (e *Engine) rememberedPairFor(id string) (receivers.Entry, bool) {
	for _, entry := range e.reg.Entries {
		if !entry.IsGroup() {
			continue
		}
		for _, m := range entry.Members {
			if m.ID == id {
				return entry, true
			}
		}
	}
	return receivers.Entry{}, false
}

// connectLaunch opens the auto-connect cohort. It mirrors the user-click
// path's guards and reset without the single-key intent policy: every key
// validates against its resolved view, one plan opens, and the first flagged
// key is the joiner whose row offers the cancel.
func (e *Engine) connectLaunch(keys []string, views map[string]receivers.Target, joiner string) {
	e.life.freshAttempt(keys...)
	e.pinRequired, e.pinDevice = false, ""
	e.clearError()
	e.notice = SessionNotice{}
	for _, key := range keys {
		if err := e.validateTarget(views[key]); err != nil {
			if errors.Is(err, errAwaitInput) {
				e.publish()
				return
			}
			e.failPlan(err)
			e.logf("auto-connect: %s refused: %v", views[key].Device.Name, err)
			e.publish()
			return
		}
	}
	e.clearPasswordPrompt()
	plan, err := e.buildPlan(keys)
	if err != nil {
		e.failPlan(err)
		e.publish()
		return
	}
	plan.joinKey = joiner
	e.startPlan(plan, false)
}

// pairIsStandalone reports whether discovery currently advertises every
// remembered member of a stereo pair as its own standalone receiver. The
// unpaired pair's key can linger in the registry, but its members no longer
// play as one.
func (e *Engine) pairIsStandalone(entry receivers.Entry) bool {
	if len(entry.Members) == 0 {
		return false
	}
	singles := make(map[string]bool, len(e.discovered))
	for _, d := range e.discovered {
		if !d.IsStereoGroup() {
			singles[d.ID] = true
		}
	}
	for _, m := range entry.Members {
		if m.ID == "" || !singles[m.ID] {
			return false
		}
	}
	return true
}
