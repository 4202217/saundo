# Ambient light

The HomePod top display renders the current Now Playing cover. The ambient
light is a permanent global card: a desk-lamp glyph and a power action turn
the top display off and on, and a two-way priority segment chooses between
the media cover and one of six generated templates. One global choice, not
per receiver.

## Sub-features

- Ambient light settings page and the flyout's ambient card. The card is always
  present; the flyout head carries the section label and the power action
  (Turn off ambient light when lit, Turn on ambient light when dark), while the desk-lamp glyph is on the
  settings card head and the settings sidebar, not in the flyout head. The
  row carries the compact Cover/Template priority
  segment left of the chevron. The settings page puts a Color source row
  (Cover / Template) at its right, under the 72-DIP preview and its name, and its
  head keeps the HomePod only tag. The tray menu carries a Ambient light submenu
  (`tray_menu.go:248-253`): its parent row subtitles Off when off,
  otherwise Cover or the template name, and its icon is the current preview or
  the lamp-off glyph. The submenu (`tray_menu.go:318-348`) holds the
  Turn off ambient light / Turn on ambient light power row, the Cover choice, and the six templates,
  each with a round preview; the current choice is disabled and ends in a
  single-color ✔, every choice is disabled while off, and the stored choice
  then carries Last used / Last used.
- Choices: the media cover (default) plus six templates: Ember, Dune, Moss,
  Tide, Orchid, Moon. `internal/lamp` renders each palette as a deterministic
  600×600 carrier of three flat color fields and caches it; the receiver's
  Lab k-means reduces the carrier back to the three colors. The cover has no
  rendered image.
- The preview follows what the top display follows: the session the app
  pushes (the system's current session), not the media card's arrow
  selection — switching the card to a paused session leaves the preview on
  the pushed cover. Cover priority runs the cover through the same Lab
  k-means the receiver uses for `MediaColors` (`lamp.CoverPreset`) and
  paints the three-color glow. With no cover yet it
  paints a neutral cover tile with the media glyph, and the row shows the
  No media / No media chip (`lamp.go:307-321`); the receiver's own
  fresh-session placeholder is a white center on a dark ring and is not
  previewed. Template priority paints the selected template's three-color
  glow; the carrier itself is not shown.
- In cover priority the flyout row shows the preview, the current source and
  the segment: no chevron and no template list. Choosing Template shows the
  chevron; the six swatches stay collapsed until it is clicked. Picking a
  template keeps template priority and leaves the flyout list open. Hiding
  the flyout folds the list, so the next open starts collapsed. The settings
  page keeps the six templates visible in both priorities.
- While the light is off the preview dims to 35% like the templates, the name
  and a Off chip mark the state, the priority segment and the templates
  are disabled, and only Turn on ambient light works. Turning the light on restores the
  current choice and leaves the template list collapsed.
- A template leaves as one `SET_PARAMETER image/jpeg` cover on the encrypted
  control channel. It is sent when the choice changes and when a stream
  starts; the artwork POST command is not used.
- The light follows the cover, not the play/pause state: a paused track
  keeps the current light, and a new cover (a track change) updates it. The
  manual Turn off ambient light action and the idle standby are the two ways to darken the
  display; a media pause itself does not.
- Turn off ambient light posts the updateMRPlaybackState command with `mrPlaybackState` 2;
  Turn on ambient light posts state 1 and then resends the current cover. A new
  standalone session assumes playing and does not send a redundant state 1; a
  pair member does send one explicit state 1 before its first cover, because
  the follower does not assume playing. The state is
  persisted as `lamp.off`; the light is on by default, and an old
  `lamp.enabled: false` migrates to off.
- Cover priority is persisted as `lamp.cover`. An old `preset: "media"` or
  an unknown/empty preset turns it on and resets the template to `dune`; a
  valid old template keeps it off. The priority segment and the template
  grid write the same flag.
- While the light is off, picking a template or the cover segment does
  nothing and the grid is disabled; only Turn on ambient light restores the current choice.
  `TestLampOffIgnoresPriorityAndPreset` pins the early return.
- With cover priority on and no media cover, the sender stops sending an
  image and the receiver keeps its last light. A fresh session with no
  artwork shows the receiver's white-center placeholder. The sender has no
  clear-artwork command, so the placeholder is not reachable after a
  template or cover has been shown without a new session.
- One artwork slot: cover priority hands it to the media cover and a
  template owns it; the playback state is independent. A media cover change
  updates the text without displacing a template.
- Capability gate. `device.TopDisplayCapable` accepts any `AudioAccessory*`
  model at software 27.2 or later (6,1 included; there is no model
  whitelist) and fails closed on an unknown model or version. A stereo
  group or software combo fans the image out to each capable member — the
  cohort's fan-out goes to every plan member, and a combo plans two
  (`cohort.go:495-512`, `plan.go:281-324`); the playback state goes
  to every member.
- Sound Glow must be enabled on the HomePod's own settings. Without it the
  top stays white.
- Idle standby: one row at the bottom of the settings page, Turn off automatically,
  with a Never/1/5/10/30 minute select (default 30). Five seconds of digital
  silence stops the RTP pacer, and once the configured idle time has passed
  since the last push the engine sends playback state 2. The first audible
  sample sends state 1 and resumes; pressing Turn on ambient light while the display is dark
  relights it immediately and holds it on until the next sound
  (`lamp.go:226-236`; `engine.go:840-864`; the gate at `:841-847`, cleared
  on sound at `:874-877`). The flyout chip reads Standby,
  the power action Turn on ambient light, and the footer `Standby · wakes when sound plays`.

## How to get to it (user POV)

Settings → Ambient light, or the ambient card under the playback card in the flyout.
The power glyph turns the top display off and on; the Cover/Template segment in
the flyout row, left of the chevron, and the Color source segment (Cover / Template)
on the settings page choose the source. With Cover chosen the flyout has no
template list; choosing Template reveals the chevron; the six swatches stay
collapsed until it is clicked.

## Driving it

Headless UI:

```bash
go test -run 'TestTrayMenuLampSubmenu|TestTrayMenuLampOffDisablesChoices|TestTrayMenuLampPresetOrder|TestMenuPreviewPNG|TestFlyoutLampCardStaysWhenOff|TestFlyoutLampExpandsAndChoosesPreset|TestFlyoutLampOffRequiresTurningOn|TestLampOffIgnoresPriorityAndPreset|TestFlyoutLampCoverHidesTheGrid|TestFlyoutCloseCollapsesLampList|TestSettingsLampPrioritySegmentTurnsCoverOn|TestSettingsLampPrioritySegmentTurnsCoverOff|TestSettingsLampPickingPresetWhileCoverOnTurnsCoverOff|TestSettingsLampPowerTurnsTheLightOff|TestSettingsLampPageChoosesPreset|TestSettingsLampPageOffRequiresTurningOn|TestLampSurfacesInEnglish|TestLampTemplateTilesKeepTheirSize|TestLampPreviewFollowsThePushedSessionNotTheCard|TestSettingsLampStandbySelect|TestFlyoutLampShowsStandby' -v ./internal/app/
```

Renderer, cover palette, and settings:

```bash
go test -run 'TestPresetsMatchCatalog|TestGeneratedJPEGsAre600Square|TestPresetCarriersRecoverTheirPalette|TestPresetColorsAreDistinct|TestPresetWeightsSumToOne|TestGeneratorCachesPerPreset|TestCoverPresetClustersTheCover|TestCoverPresetRejectsEmptyImages|TestCoverPresetIsDeterministic' -v ./internal/lamp/
go test -run 'TestTopDisplayCapable' -v ./internal/airplay/device/
go test -run 'TestLampDefaultsOnAndCover|TestLampOldFileLoadsDefaults|TestLampLegacyEnabledInvertsToOff|TestLampOldMediaPresetTurnsCoverOn|TestLampOldTemplatePresetTurnsCoverOff|TestLampRoundTrips' -v ./internal/settings/
```

Sender and engine:

```bash
go test -run 'TestSetLampArtworkSendsCover|TestSetLampArtworkWaitsForStreaming|TestSetLampArtworkDuplicateIsNoOp|TestSetLampArtworkDoesNotTouchDMAPText|TestSetLampArtworkClearSendsNothing|TestFirstCoverResendsOnceOnAPair|TestFirstCoverRetrySendsTheCurrentCover|TestFirstCoverRetrySkipsAStandalone|TestFirstCoverRetryStopsWithTheSession|TestPairSessionSendsPlayingStateBeforeTheFirstCover|TestPairSessionKeepsAPreStartPause|TestStandaloneSessionStillAssumesPlaying|TestSetPlaybackStateSendsCommand|TestSetPlaybackStateWaitsForStreaming|TestSetPlaybackStateAssumesPlayingOnSessionStart|TestSetPlaybackStateResumesWithTheCover|TestMediaCoverWinsWhenLampIsOff|TestLampCoverWinsWhileOn' -v ./internal/airplay/sender/
go test -run 'TestLampOffOnAppliesAndPersists|TestLampAppliedWhenStreamingStarts|TestLampUnknownPresetFallsBackToDefault|TestLampCoverKeepsPlayingOnPause|TestLampSkipsIncapableReceivers|TestLampTogglingTwiceLogsTheSkipOnce|TestCohortArtworkFansOutToCapableMembers|TestCohortArtworkSkipsIncapableMember|TestStandbyDarkensAtThresholdAndResumesOnSound|TestDarkAnchorTracksSoundNotTheStream' -v ./internal/engine/
```

Live, with a HomePod at software 27.2 or later and Sound Glow on:

1. Connect and stream, then open Settings → Ambient light. Cover priority is on by
   default; the preview follows the current cover and the top repaints
   within a second or two. The flyout card shows the preview, Cover and the
   segment, with no chevron and no template list.
2. Choose Template in the flyout row. The chevron appears; click it to show the
   six swatches, then pick Tide and the top repaints. The list stays open.
   Close and reopen the flyout; the list is collapsed again. The settings
   page shows the same change.
3. Choose Cover. The chevron and the swatches hide; the top follows the
   cover again.
4. Pause the track. The light stays on the current cover.
5. Press Turn off ambient light. The top goes dark; the card stays and the glyph shows Turn on ambient light.
   The preview dims like the templates, the segment and templates disable,
   and the chip reads Off. A template cannot be picked while off.
6. Press Turn on ambient light. The top shows the current cover or template again; only now can
   the segment and templates be changed.
7. With the light on, pick another template in the settings page. The
   priority becomes template.
8. Restart the app while the light is off. It stays off; Turn on ambient light restores it.
9. Repeat with a stereo pair: each capable member repaints and goes dark.
   On the first connect, both members log `playback state: 1` before the
   first cover and `cover: first-light retry` about 2 s later; the
   follower's top should not stay dark or white. Verified 2026-11-16: R
   lights on the first connect without tapping.

Both probes need the app stopped: they bind PTP UDP 319/320, which a running
instance owns. Do not run them while it streams.

Idle standby on a stereo pair (verified 2026-11-10):

1. Set Settings → Ambient light → Turn off automatically to 1 min.
2. Connect, play, and confirm both displays are lit.
3. Stop playback and stay quiet. Five seconds later the log reads
   `audio idle for 5s, stream suspended` and the pacer stops
   ([session-controls.md](session-controls.md)); one minute after the last
   audible block the log reads `standby: lamp off after 1m0s idle on
   HomePods`, and both displays go dark. The session stays up; the flyout
   chip reads Standby and the footer `Standby · wakes when sound plays`.
4. Play a sound. The log reads `audio resumed`, then `standby: lamp on`;
   both displays light and the audio resumes.
5. Set the select back to 30 min. The flyout is hidden while the settings
   window is open; capture it separately if the chip is the evidence.

The playback-state probe (muted, 27.2) is:

```bash
SAUNDO_PLAYBACK_STATE_TEST=1 go test ./internal/airplay/sender -run TestLivePlaybackState -v
```

The no-media placeholder probe (muted, stereo pair 27.3) is:

```bash
SAUNDO_PLACEHOLDER_TEST=1 go test ./internal/airplay/sender -run TestLivePlaceholderReturn -v
```

It sends a tide template, clears the artwork slot, cycles playback state
2→1, and sends a new item without artwork. The observed result is blue and
dark, with no white center: the receiver keeps the last image. The white
center appears only on a fresh session with no artwork.

Proven end state: the priority segment and the six templates share one
global choice; cover priority hides the flyout chevron and template list;
template priority shows the chevron and expands the list only on click; the
preview follows the cover's extracted
palette; each template carrier yields its three designed colors under the
receiver's k-means, and the template preview paints those three colors, not
the carrier; the app preview shows a media-glyph tile when there is no cover;
the receiver's fresh session shows its white-center placeholder; after a
template, the last light survives clearing the slot; the power action
darkens and restores the display without stopping the stream; the choice
and the off state survive a settings-window close/reopen and an app restart.

## Gotchas

- The `SAUNDO_PLAYBACK_STATE_TEST` and `SAUNDO_PLACEHOLDER_TEST` probes need
  the app stopped: they bind PTP UDP 319/320, which a running instance owns.
  The playback-state probe also needs inbound UDP timing allowed through
  Windows Firewall (`playback_state_live_test.go:48-52`), and both probes
  auto-select the first transient AirPlay 2 receiver
  (`placeholder_live_test.go:36-46`), so with several HomePods they may not
  hit the intended pair.

- Sound Glow off leaves the top white. That is the HomePod setting, not the
  app; the app cannot enable it.
- Turn off ambient light is a playback state, not an image. There is no black or white reset
  image; the display goes dark through the Now Playing renderer.
- The white-center placeholder is the receiver's fresh-session scene, not
  the cover and not the Sound Glow palette. The sender cannot set it, and
  clearing the artwork slot after a template does not bring it back. The app
  preview shows a neutral media-glyph tile for the same no-cover state.
- Cover priority needs the media cover. The receiver track-info push is
  always on; a coverless track keeps the previous light rather than showing
  white.
- The cover preview is local. The receiver runs its own Lab k-means and its
  own audio-driven Sound Glow; the preview mirrors the palette, not the live
  LED frames.
- The template carrier is not a picture. It is three flat color fields; the
  app preview paints the three colors the receiver extracts, not the carrier.
- The flyout list stays open after a template pick; hiding the flyout folds
  it, so the next open starts collapsed.
- The light must be on before the priority segment or a template changes. The
  off preview dims like the templates, and the off chip reads Off.
- `TopDisplayCapable` accepts any `AudioAccessory*` at 27.2 or later,
  including 6,1; there is no model whitelist. An unknown model or version
  stays off.
- A stereo pair's simultaneous mid-session repaint is not yet verified; the
  image is skipped for a member that is not top-display capable, while the
  playback state still reaches every member. A remembered pair's cold-start
  light is pinned by `TestRememberedStereoPairKeepsTopDisplayCapability`
  (`internal/engine/receivers_test.go`): relaunch with the pair remembered
  and check both tops light before mDNS answers.
- A stereo follower's top follows the pair's HomeKit/tightSync media-system
  sync, not its own session's artwork stream. The session's first light is a
  one-shot race; a pair member re-sends it 2 s later (`coverRetry`, log line
  `cover: first-light retry`). A pair member also sends an explicit state `1`
  at stream start, before the first cover, because the follower does not
  assume playing (log line `playback state: 1`). The receiver ignores SETPEERS
  on a PTP session, so it is not the display-sync seed; a pair member still
  sends it to gate the stream SETUP. If a
  follower is already stuck white, reconnect.
- A software combo member is not a pair follower: its plan carries no group
  UUID (`plan.go:292-297`), so the first-light retry and the explicit
  state-1 preamble are not sent (`cover.go:131-134` and the playback-state
  gate key on `groupUUID != ""`) — a combo member assumes playing and takes
  the session's lamp sync like a standalone. A combo lamp run must show no
  `playback state: 1` and no `cover: first-light retry`; no combo lamp test
  exists yet (`combo_test.go` has none), so the live drive is the proof.
