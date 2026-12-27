<!-- status: implemented; live dark and resume verified 2026-11-10; idle suspension and resume FLUSH verified 2026-11-25 (up to 18m10s); long-silence rebuild verified 2026-11-26 (single member 7h10m, pair 42m9s at the committed 30-minute threshold) -->

# Idle standby

When saundo stays connected to a receiver but is not pushing RTP for a long time, the receiver should look idle, and the first audible sample should restore the stream without a lost start.

Only HomePod and HomePod mini at software 27.2 or later get a visible standby in this version. Every other receiver keeps its current behavior.

## What a receiver can do

Two levers exist. This repository has measured the first one only.

- **Dark.** `POST /command` with `updateMRPlaybackState 2` clears the receiver's Now Playing renderer and turns the HomePod top display dark while the control channel, event channel, and RTP session stay open. State 1 restores the current image. Measured on a HomePod mini `AudioAccessory5,1` 27.2 on 2026-11-07, with RTP flowing (protocol.md §10).
- **Disconnect.** TEARDOWN ends the session. A later start pays pair-verify, session SETUP, event channel, PTP readiness, and stream SETUP again. AirFlash's `standby.rs` closes the member sessions on silence and rebuilds the stream on new audio. Its default is off, 10 seconds, configurable 5 to 300 seconds.

There is no sleep command in the documented protocol. A HomePod's visible idle is its dark top display.

## Capability matrix

| Receiver | Dark standby | Behavior in this version |
|---|---|---|
| HomePod / mini, OS 27.2 or later | yes | dark after the idle threshold |
| HomePod / mini, OS below 27.2 or unknown | unknown | fail closed, no command, session stays lit |
| Stereo pair | per member | both capable members dark; the group filters |
| Mac AirPlay receiver | no | no command; session unchanged |
| Apple TV | no | no command; session unchanged |
| AirPlay 1, AirPort Express | no AP2 command channel | session unchanged |

The gate is the existing `device.TopDisplayCapable`: model prefix `AudioAccessory` and OS 27.2 or later. A missing model or version fails closed.

## Idle phases

The engine replaces the `audioPaused` boolean with one phase enum. A future disconnect standby adds `idleDetached`; it is not part of this version.

```go
type idlePhase uint8

const (
	idleActive    idlePhase = iota // pushing RTP, or a session that just started
	idleSuspended                  // source silent, session alive
	idleDark                       // lamp off, session alive
)
```

```go
func (e *Engine) idlePhase(now time.Time) idlePhase
```

Derivation, in order:

1. No streaming transport: `idleActive`.
2. The source has been audible within `audioPauseAfter` (5 s): `idleActive`.
3. Dark eligible and `now - darkBase >= standbyAfter`: `idleDark`.
4. Otherwise: `idleSuspended`.

Dark eligible means AP2, `TopDisplayCapable`, `Lamp.Off` false, standby enabled, and no manual hold.

The phase reads the captured source, not the pacer. A silent source suspends the RTP pacer five seconds after the last audible block, so the receiver's buffer drains while the session, sync, and control channel stay up. The first audible block resumes the pacer from a re-anchored timeline; a receiver that cannot suspend (AirPlay 1) keeps the continuous silence stream. The compact frame is now only the fill for a packet that starves while the pacer is running, not an idle keepalive.

Transitions:

- active to suspended: 5 s after the last audible block; the pacer suspends (`SetPaused(true)`), the silence meter stops filling the rings, and the phase, the tray, and the standby clock report the idle. A receiver that refuses the pause keeps the continuous silence stream.
- suspended to dark: `SetPlaybackState(false)`; one `updateMRPlaybackState` command with state 2. The command touches the display, not the RTP stream.
- dark to active: after a short idle the transition resumes the pacer, sends the resume `FLUSH`, and sends `SetPlaybackState(true)`, which restores the image and resends the cover, before the new stream's first packet. After a long idle the engine rebuilds the cohort first, and the new session applies the light.
- suspended to active: after a short idle the pacer resumes with a re-anchored RTP time, starts from the newest capture cushion, and sends `FLUSH` with the next sequence and RTP timestamp so the receiver discards buffered audio before the new point. After a long idle the rebuild below replaces the suspended stream.
- any to active on session close: reset the phase and clear the hold.
- dark to suspended when standby becomes ineligible: `SetPlaybackState(true)`, then follow the suspended rules.

## Long silence

A HomePod pair at software 27.3 stopped rendering the realtime stream after a long silent stretch while the keepalive still kept RTP flowing (measured 2026-11-24; devices.md and verification.md). The display still answered `updateMRPlaybackState`, and a volume nudge, a state 2→1 cycle, and a fresh cover did not restore the audio; only a new session did. With the idle suspension the stream is stopped before that point: the 2026-11-25 short-pause runs (48 s, 55 s, 3 m 25 s) resumed clean, and a long suspension still falls back to the rebuild.

The engine therefore keeps the session younger than `longIdleRebuildAfter` (30 minutes): while the source stays silent past the threshold it rebuilds the suspended session in the background, and repeats at every further threshold, so the first audible block does not pay the connect. The resume-time rebuild remains the fallback for a gap that grew while the engine was not ticking (a system sleep) or for a rebuild that was pending while the target was away. The suspended stream is discarded and the new session starts clean; a shorter pause resumes the live stream. A silent rebuild is automatic, so it keeps the standby dark clock's baseline and a lamp in standby stays dark. The threshold is independent of the standby setting, which only controls the display. A receiver that kept the continuous stream was never suspended, so the rebuild does not fire for it.

## Timing

`standbyAfter` is a setting. The default is 30 minutes. Stored values normalize to 1, 5, 10, or 30 minutes, and an unknown value becomes 30. The 5 second phase threshold stays a constant.

The dark baseline is `max(last audible block, sessionBaseline)`. The threshold starts when the source last made sound, not when the pacer stopped, so the suspension cannot postpone the dark display. `sessionBaseline` is set when the session starts:

- a user connect sets it to the session start, so a fresh connect shows the light and darkens only after a full idle period;
- an automatic reconnect sets it to zero, so a background reconnect while the PC has been silent for hours goes dark immediately and does not light the room.

AirFlash counts from the last audio sample; saundo does too.

## Manual lamp action

Any user `SetLamp` call while the session is idle lifts the dark phase and suppresses it until the next audible audio. This covers turning the light on and changing its mode or template. The hold is per session and is not written to settings. A manual light-off stays authoritative; dark standby is a no-op while `Lamp.Off` is true.

## Settings

```json
"standby": { "enabled": true, "idleMinutes": 30 }
```

`internal/settings.Settings` gains `Standby StandbySettings`. `Standby` joins `engineOwnedFields`, and the app writes it through the engine like `Lamp`. `Default` sets enabled true and 30 minutes. Normalization accepts 1, 5, 10, and 30.

## UI

- The lamp settings page gets one row at the bottom of the card, after the templates. It reads Turn off automatically and carries one 150×28 select with Never, 1, 5, 10, and 30 min. The default is 30 min. Selecting Never is the off state; there is no separate switch.
- The UI maps that single select to the settings pair. Never sets `Enabled` false, and a minute value sets `Enabled` true with that `IdleMinutes`.
- The flyout lamp card shows Standby and its power action reads `Turn on ambient light` while dark. Pressing it holds the light on until the next audio.
- The device row or footer shows `Standby · wakes when sound plays` while dark.
- `Snapshot` gains `Standby bool` for the live phase and `StandbyEnabled` and `StandbyMinutes` for the setting. `AudioIdle` keeps its current meaning for the tray face.
- New copy goes through `cmd/saundo/locales` in both languages.
- The settings row, the flyout label, and the power state get a mockup and approval before production UI code. The flyout template renders the standby state with `?state=standby`.

## Engine and sender changes

- `internal/engine`: `idle.go` owns the phase enum, the source-silence derivation, the 5 s pacer suspension and resume, the last-sound tracking, the threshold, the hold, the session baseline, the snapshot fields, `SetStandby`, and the log lines. `long_idle.go` owns the long-idle threshold and both rebuild steps, the silent refresh and the resume fallback; the rebuild reuses `rebuildSession` and holds the local mute.
- `internal/airplay/sender`: `SetPaused` suspends or resumes the pacer; the resume re-anchors the RTP time, starts from the newest cushion, and sends `FLUSH` with the next seq/rtptime so the receiver discards its buffered audio before the new point. The compact ALAC silence frame remains the fill for a packet that starves while the pacer is running (a capture hiccup), not an idle keepalive. `SetPlaybackState` handles the display; `SetPlaybackState(true)` already restores the artwork after a pause transition.
- `internal/settings`: struct, defaults, normalization, ownership.
- `internal/app`: settings row, flyout status and power state, locale strings.
- The capture ring stays at eight seconds at 48 kHz stereo: a silent source does not fill it — the meter is paused and the pacer is suspended — so silence never counts as capture overflow.
- No new sockets, timers, or goroutines. The existing 25 ms audio poll while the phase is idle also drives the threshold.

At stream start, compute the phase before `applyLamp`. An automatic reconnect that is already past the threshold goes straight to dark, without a state 1 flash.

## Failure and reconnect

- A clean control close during streaming stays a takeover. The engine clears standby and does not reconnect.
- A session that dies while dark follows the existing reconnect policy. The new session reapplies the phase at stream start.
- A user disconnect clears the phase and stays disconnected.
- PC sleep is not detected in this version. The session usually dies, and the reconnect policy handles the wake. No platform power notification is added.

## Tests

- Phase derivation with a fake clock: 5 second idle, threshold dark, loud resume, hold, session baseline, ineligible devices.
- The dark anchor tracks the last audible block, not the pacer; a suspended or stopped stream cannot move it (`TestDarkAnchorTracksSoundNotTheStream`).
- Idle suspension: five seconds of silence suspends the pacer and the meter, the first audible block resumes both with a re-anchored timeline and a `FLUSH` carrying the next seq/rtptime (`TestSilentSourceSuspendsTheStreamAndThePhaseIdles`, `TestPauseStopsAudioKeepsKeepAliveAndResumesAnchored`); a session launched into silence suspends immediately (`TestLaunchIntoSilenceSuspendsTheStream`).
- Exactly one playback-state command per transition; no duplicates and no redundant state 1.
- Stream start while already idle goes straight to dark.
- Stereo pair: both capable members receive the state; a non-capable member is filtered.
- Settings normalization and defaults.
- Snapshot and locale coverage for the new labels.
- Long idle: a gap at or above `longIdleRebuildAfter` rebuilds the cohort on the first audible block, a shorter gap keeps the suspended stream, a receiver that kept pushing is skipped, and an offline member or a non-streaming transport skips the rebuild (`TestLongIdleRebuildsTheSessionOnResume`, `TestShortIdleKeepsTheLiveStream`, `TestLongIdleRebuildSkipsAnUnaddressablePlan`, `TestLongIdleRebuildSkipsANonStreamingTransport`).

## Live verification

The 2026-11-07 measurement ran with RTP flowing. On 2026-11-10 a stereo pair went dark at both 1 minute and 5 minutes after the last push while the session stayed up, and the first sound sent state 1, restored both displays, and resumed the audio (see `docs/verification.md`, 2026-11-10). On 2026-11-25 the idle suspension was tested on the same pair: 48 s, 55 s, and 3 m 25 s pauses resumed clean, and the 10-second experimental dark threshold fired on both displays. After the resume `FLUSH` was added, 7 m 3 s, 6 m 35 s, and 18 m 10 s suspensions resumed clean, with every `FLUSH` answered `200 OK` on both members; the same day's pre-FLUSH session had developed persistent static after 14 resumes. On 2026-11-24 a long silent stretch left the same family silent until a new session; the rebuild-on-resume fix then ran live on 2026-11-26: a single member rebuilt after 7 h 10 m of silence in 2.08 s, and the pair rebuilt after a real 42 m 9 s silence in about 2.1 s at the committed 30-minute threshold. A two hour idle soak and the 30-minute dark threshold on a live pair remain owed.

## Out of scope

- Disconnect standby (the future `idleDetached` phase). It is the only lever for non-HomePod receivers and would need a reconnect-on-audio policy, a Now Playing pre-connect, and a busy-receiver probe.
- PC sleep and wake notifications.
- Using the Now Playing play state as a dark trigger.
