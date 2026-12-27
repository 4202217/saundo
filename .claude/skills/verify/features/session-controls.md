# Session controls

The flyout's playback area: the Now Playing media card, the latency
segments, and the per-target mixers on the session's device rows. Capture
status lives on the settings Capture page, and the diagnostics log row lives
on the settings About page.

## Sub-features

- Per-target volume: a session member's device row is a compact mixer — a
  mute speaker button, that target's slider, and the integer percent in a
  fixed 34-DIP right column — and each target keeps its mixer while the
  cohort re-establishes (`flyout_devices.go:109-174,218-303`; the mute
  button at `:255-268` takes the target volume to zero and restores
  `preMuteVolume`). It sends `SET_PARAMETER volume` for that member while
  streaming (`target_controls.go:202-212` → `cohort.go:395-401`); 0 mutes
  (the `-144` dBFS sentinel); a remembered device reconnects at its stored
  volume; a first connection adopts the receiver's `initialVolume`. An
  absent, malformed, non-numeric, or positive `initialVolume` sends no
  volume request and the receiver keeps its own level; `-144` stays the mute
  sentinel. While streaming, the sender polls `GET /info` every second — a
  knob moved on the receiver itself mirrors back into that row's slider.
  AP2 only; an AP1 session never arms the poll.
- Row actions and the notice bar: the trailing action column is one fixed
  92 DIP and its verb comes from the published TargetState — the joining row
  offers Cancel, members and reopening rows offer Disconnect, a failed row offers
  Retry (`flyout_devices.go:425-478`; `target_controls.go:12-26,145-180`);
  rows carry no selection tint (`flyout_devices.go:126-133`), and the device
  head carries Disconnect all only for two or more live targets. A member that
  dies while the rest keep playing, or a join that briefly pauses the
  others, shows a 44-DIP accent bar under the device card — the loss names
  the member with Retry and a dismiss, the join warns with a dismiss; it
  clears on the next user action or after 8 s, and the flyout grows 52 DIP
  while it shows (`session_notice.go:53-121`; `flyout_height.go:47`;
  `TestMemberDeathPublishesANotice`, `TestSessionNoticeAddsItsHeight`).
- Latency: the flyout's four segments (Low / Standard / Stable / Custom, default
  Low) sit under the media card; the values
  (200 ms / 1.5 s / 2 s / 20–2000 ms) are the settings Audio tile text. Their
  14-DIP mode glyphs lead-align with an 8-DIP inner inset, and the first
  glyph sits on the 22-DIP content column. The effective value shows on the
  playback head
  (a bare `700 ms`, no label). Preset clicks debounce the session restart 300 ms,
  the custom slider 500 ms (constants `latency.go:20-21`); the effective
  value is base + the receiver's DSP/DAC delay, clamped 20–4000 ms
  (`EffectiveLatencyMS`). The Show in tray panel switch that
  hides the
  segment row lives in the settings window's Audio page latency-card header,
  not in the flyout.
- Now Playing media card: an 18-DIP shell-resolved app icon and app name
  (Unknown app only when the shell cannot resolve one) with the session-switch
  arrow on a 20-DIP button; the card follows the system's current session,
  and the arrow pins another until the current session changes; a
  fixed-52-DIP-tall poster whose width follows
  the cover's aspect ratio (a 16:9 thumbnail gets a wider poster; the card
  height does not change); title and artist; a five-band meter delayed by
  the session's base latency; and a full-width progress row. Enabled
  transport controls (prev / play-pause / next) sit at the row's left as
  bare foreground-colored 12-DIP glyphs on 24-DIP hit areas, 2 DIP apart
  and starting on the card's content column; only the hovered button draws
  its 24-DIP circle, and each calls `nowplaying.Control`. The row then shows
  elapsed, the cover-field fill (solid `p.fg` when Cover colors is off; only the
  cover-sampled gradient is gated), thumb, and remaining. A session with no timeline
  keeps the same row as an empty track: no fill, thumb, times, or copy.
  Refreshed every 2 s from the platform Now Playing source (SMTC on Windows,
  the MediaRemote adapter on macOS; `nowplaying.Read`); only controls the
  session reports enabled are drawn. The cover falls back to a note tile
  when the thumbnail is absent; the tile uses the card's own fill, so the
  first-artwork placeholder has no light edge.
  With no session at all the card is not drawn: the playback card keeps the
  latency row alone — and with neither media nor the latency row the whole
  playback section drops out, taking its head, borders, and 33-DIP gap with
  it — and `fitFlyout` shrinks the flyout by the card's 150 DIP. The Now Playing settings page controls the card: the Media card
  header's Show in tray panel switch, Cover (None/Default/Media), Playback controls, Cover colors,
  and Audio level. The switch only hides the flyout card and shortens the
  flyout; the preview stays live and the option rows stay active. The
  settings preview shows the live card, or a sample when nothing plays.
  There is no receiver-push switch: changed tracks always forward as DMAP
  plus the cover image while streaming, independent of the card's display
  setting.
- Capture source: System audio follows the platform default output (WASAPI on
  Windows, the Core Audio tap on macOS), pins a specific endpoint, or, on
  macOS 14.4+, captures one or more selected apps (`settings_window.go:813-849`;
  the app picker at `:985-1045`; a queued async restart supersedes the
  in-flight one). The settings Capture status
  row names the endpoint and rate; the flyout does not.
- Mute local output: the Connection page's Mute local output while connected switch mutes the
  local render endpoint while streaming and restores it on disconnect, quit,
  or switch-off, with a guard file for a crash
  (`settings_window.go:551-568`; `internal/engine/mute.go`). On macOS with a
  per-app selection the switch reads Mute the selected apps while connected and tap-mutes the
  selected apps instead; no guard file is written in that mode. The mute is
  held across a cohort rebuild for a latency or receiver-delay edit or an
  added target, and it is restored if the rebuild fails
  (`startPlan` in `cohort.go`; `closeSession` in `engine.go`).
- Receiver add: while streaming, another online receiver row offers `Connect`;
  choosing it adds that receiver to the session and rebuilds the whole cohort
  from a new plan, so the mute and the session's settings survive the gap
  (`connectTargets` and `startPlan` in `cohort.go`; the row action in
  `flyout.go`). An active row's Disconnect removes only that target; the device head's Disconnect all ends the whole session. A
  rejected add (clock conflict, local receiver, offline pair, FairPlay)
  publishes its reason while the cohort keeps streaming. While a connect is
  in progress the other rows are disabled, and an add that cannot open its new
  cohort restores the local output.
- Takeover: a clean control close during streaming is terminal. The flyout
  footer reads Taken over by another device and the active receiver row offers
  Reconnect (`flyout.go:418-426`; the row action at
  `flyout_devices.go:459-478`; `docs/ui.md`).
- Idle standby: five seconds after the last audible block the source idle
  phase starts, and after the configured threshold counted from that block
  the engine sends playback state 2, the top display goes dark, and the
  flyout lamp card shows the Standby chip (`internal/engine/engine.go` idle
  phase and dark base; the dark gate; see [ambient-light.md](ambient-light.md)).
- Idle suspension: five seconds after the last audible block the engine
  suspends the pacer and pauses the silence meter
  (`audio idle for 5s, stream suspended`); the first sound resumes it
  (`audio resumed`) with a re-anchored RTP timeline and a `FLUSH` before the
  first resumed packet, so a pause costs no bandwidth and resumes with no
  crackle (`internal/engine/idle.go`, `internal/airplay/sender/stream.go`
  `sendAudioPacket`). A fully starved packet that occurs while the pacer is
  running, such as a capture hiccup, still carries the 16-byte compressed
  ALAC silence frame (`internal/airplay/alac/encoder.go`
  `EncodeCompactSilence`). An AirPlay 1 receiver cannot suspend and keeps the
  continuous silence stream (`audio idle: the receiver keeps the continuous
  silence stream`). After 30 minutes of source silence the engine rebuilds the
  whole session while it is still silent, and repeats at each further
  threshold (`long idle ...: rebuilding the session while silent`), so the
  first sound does not pay the connect; a gap that grew while the engine was
  not ticking still rebuilds on the first sound (`source audible after ...`
  and `long idle ...: rebuilding the session on resume`), and a rebuild whose
  target is unreachable stays pending until it returns
  (`TestSilentIdleRebuildsBeforeTheNextAudibleBlock`,
  `TestSilentIdleRebuildWaitsForAnOfflineTarget`).
- Streaming clock diagnostic: while a session streams, the engine logs one
  `clock: <member>` line per member every 30 s — PTP offset, readiness,
  cushion frames, correction ppm, media frames, capture fps, underruns —
  plus `audio starved` lines on the first starved commits
  (`internal/engine/stability.go` `logClockDiag`). The pacer advances each
  member's timeline on that member's own receiver clock, so a healthy long
  session holds its cushion near the start level and the correction stays
  within tens of ppm (`internal/airplay/sender/media_clock.go`); a rising
  underrun count with a sagging cushion means the capture delivery, not the
  receiver.
- Diagnostics card: the Diagnostic log row on the settings About page opens a log
  dialog whose Copy button puts the visible log on the clipboard
  (`log_dialog.go:11-42`).

## How to get to it (user POV)

Open the flyout from the tray icon. All controls are on the playback card.

## Driving it

Headless UI drives the real view functions:

```bash
go test -run 'TestViewRendersDevicesAndStatus|TestFlyoutLatencySegmentSelects|TestAudioModeTileSelects|TestNowPlayingCardShowsTrack|TestNowPlayingCardHidesWithoutMedia|TestNowPlayingPlaceholderStandsOutFromTheCard|TestNowPlayingCardControlsSendActions|TestNowPlayingArtworkRefreshes|TestNowPlayingSettingsPersist|TestNowPlayingPanelHiddenWhenOff|TestNowPlayingControlsSetting|TestNowPlayingCoverModes|TestNowPlayingCoverModePersists|TestCoverFieldCompressesLightness' -v ./internal/app/
go test -run 'TestMeterLevelBandsAndDelay|TestMeterGatesNoiseBelowTheFloor|TestMeterQuietToneKeepsBarsLow|TestFollowIgnoresSubBarChanges' -v ./internal/audio/analyze/
go test -run 'TestSilenceMeterFeedsTheLevelMeter' -v ./internal/engine/
SAUNDO_SMTC=1 go test -run TestSMTCLiveSessions -v ./internal/nowplaying/
SAUNDO_PREVIEW_DIR="$EV/frames" go test -run TestRenderPreviews ./internal/app/
```

Live app: connect (see discovery-and-connect), then move the slider and
confirm `SET_PARAMETER volume` answered 200 in the log; switch latency and
confirm one `streaming to` restart with the new latency value on the ALAC
line; play a real 440 Hz WAV through the default device (Windows `Add-Type`
with `System.Media.SoundPlayer`, or any player) and confirm the stream stays
up with no drop warning in the diagnostics log. Start a media session in
Chrome or Apple Music and
confirm the card picks up its app name, title, artist, cover, progress, and
available controls within two polls; use the transport controls in the
progress row, pressing play/pause only when changing the user's playback is
acceptable. While audio plays, confirm the five bars move with the beat and
settle to five dots when the session pauses. Switch between a square cover
and a 16:9 Chrome thumbnail and confirm the poster gets wider while the card
height stays fixed. A session with no timeline (some browser video tabs)
must show an empty progress track, not a status line or a fake fill. In the
Settings → Now Playing page, turn Show in tray panel off: the flyout card disappears
and the flyout shortens, while the preview stays live and the option rows
stay active; turn it on again and the card returns. Close
every player and confirm the media card disappears entirely and the flyout
shrinks; the latency row remains, with no empty card,
status line, or reserved blank under the device card.

Proven end state: the playback head carries the selected latency, the
member row's mixer matches the receiver's own volume, and the settings
Capture status names the endpoint that is actually rendering.

## Gotchas

- macOS differences: the app name and icon come from LaunchServices and
  NSWorkspace; the MediaRemote adapter reports every transport capability,
  so all three controls draw; `Read` returns one system session, so the
  switch arrow never appears. The live recipe's `%APPDATA%`, `bin/saundo.exe`,
  PowerShell, and `SAUNDO_SMTC` steps are Windows-only; on macOS use
  `~/Library/Application Support/saundo/saundo.log` and `screencapture -x`.

- The progress-row transport controls change the user's real media playback;
  never press them in an automated check without asking.
- Per-app capture and its tap mute are unreachable on Windows and need
  macOS 14.4+ (`capture_darwin.go:488-496`). Expect `captured app muted
  locally` in the log and no `mute-guard.json`; the volume mirror needs AP2,
  and an AP1 session never polls.
- A no-timeline session's empty progress track is the design, not a failed
  read; do not expect a status line or a fill. With no session at all the
  card is absent and the flyout shrinks — do not look for a no-media card.
- The note tile on the first play is the artwork placeholder, not a broken
  image; it shares the card's fill and should show no edge.
- A player can expose a placeholder thumbnail first (Chrome's logo) and the
  real cover a poll later; the card must refresh when the thumbnail bytes
  change under the same session title.
- The meter reads the captured desktop, not the media session, so another
  app's sound moves it. It is delayed by the selected presentation latency
  (`Engine.LevelFrame`); a bar that trails the beat by the latency is the
  design, not a bug. It only animates with a real flyout window; a headless
  tester shows one static frame.
- App names come from the Windows shell (the Applications folder, then the
  running executable's version resource); the fixed map is only the last
  fallback. Only an app the shell cannot resolve shows Unknown app while the
  session's title and art still render. Do not treat that as a read failure.
- A silent desktop proves nothing about audio content — WASAPI on a silent
  desktop still negotiates formats. Audible output is user-confirmed.
- Preset changes restart a live session; the app holds the last streaming
  snapshot up to 3 s so rows keep their streaming face with a spinner. A
  snapshot showing streaming during that window is the hold, not a second
  session.
- Latency custom values below 200 ms are reference-marked unverified; the
  SETUP clamps to 20–4000 ms only.
- The receiver's volume poll can move the slider under you while streaming —
  that is the two-way sync, not a fight between user input and the engine.
- Capture restarts are async: a quick endpoint switch queues and supersedes;
  two restarts in the log do not mean two capture streams.
- The sender never sends `SETRATEANCHORTIME` — the realtime stream takes
  its timeline from the UDP sync channel (protocol.md). If you exercise the
  method by hand, a HomePod answers plist `status: -12782` even with a
  well-formed anchor; the method is for buffered streams, and the reply is
  not an auth or formatting failure.
