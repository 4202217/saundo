# Settings window

A separate `mygo.NewWindow` (`settings_window_create.go:48`): a 720×500 page
area (the window frame adds a few DIPs; min 640×420), hidden title bar,
created hidden at startup before the engine starts. The desktop text scale
multiplies the content size (`scaledSize`; 125% gives 900×625 and an 800×525
minimum) while the view carries the same scale as its content zoom, so the
layout stays 720 DIP wide. The title, cards
notes share one content column capped at 720 DIP and centered on a wider
window; the scroll gutter stays at the window edge. Title is localized: the
zh-CN catalog title under zh-CN, `Settings · Saundo` under en — match windows
by class `MyGoWindow` + pid;
`-TitleLike` is case-sensitive and the old `"saundo"` matches neither
locale.
Nine pages behind a 190 DIP sidebar, in nav order General, Connection, Receivers, Audio,
Capture, Ambient light, Now Playing, Updates, About; each page body scrolls in the gutter at the window edge, and a page switch starts that page at the top (`TestSettingsPageSwitchStartsAtTop`).

## Sub-features

- General page: Sender name (the name receivers show on their next connection),
  Start at login (a `HKCU\...\Run` value named `com.saundo.app` in the
  packaged build; a macOS login item on darwin), Tray animation, language
  Appearance (Follow system/Light/Dark; persists as `theme` and repaints both windows at
  once).
- Connection page: two sections above the switches card. Connected devices lists every
  target in the session: a 24-DIP glyph, the name, a second line of channel · volume, and the member state
  (Streaming, Connecting…, Reconnecting…, Connection failed) right-aligned and vertically
  centered. A retransmit share of at least 0.5% or any underrun joins the
  second line in the warning color; healthy devices show no counters. A
  dropped member leaves the list and appears under the card as
  `{name} disconnected` with Reconnect, from the engine's session notice. This connection
  appears only while streaming with measurements: a 2×2 grid of Connected for,
  Stability (Good or Stuttering, with `last 60 s · {drops} dropped` and `underruns` on the label line), Network retransmit,
  and Reconnects, above one full-width hairline. Both section labels use the group
  style (11.5 / 600 / letter-spacing) above the cards. No latency mode and no
  receiver-processing stat appear here. The sidebar's footer identity names a
  multi-member session `{name} and {n} more` (the
  first member plus a count, joined name on the tooltip); one member keeps
  its name, a stereo pair reads Connected · Stereo. Pinned by
  `TestConnectionPageDeviceList`, `TestConnectionPageDeviceHealthNotableOnly`,
  `TestConnectionPageSessionCard`, `TestConnectionPageSessionCardDegraded`,
  `TestConnectionPageLostNotice`, `TestConnectionPageHidesSessionCard`,
  `TestConnectionPagePairRow`, `TestConnectionPageSpeaksForTheSession`. Below
  the sections are Reconnect after a drop, Strict receiver verification, and Mute local output while connected (on
  by default).
  The mute row's subtitle follows the engine state (`MuteLocal`): off,
  waiting for a connection, muted now, or failed; the driver caveat under
  the card shows only while the switch is on. With a per-app selection on
  macOS the row reads Mute the selected apps while connected, its subtitle says only the selected
  apps are muted, and the note says other apps keep playing. Launch
  auto-connect is not here — it is per receiver on the Receivers page.
- Receivers page (receiver registry, `receivers_page.go`): every remembered or
  manually added row with Connect at launch (multi-select — every flagged
  receiver connects at launch as one cohort; Flag as many as you like; they connect together at launch),
  hidden, a volume
  slider, and a Channel segment (Stereo / Left / Right for a single receiver, a
  disabled Stereo on a discovered pair); the per-device delay slider stays out
  of settings. A password row only
  when the receiver can use one (a Mac, a manual row, or a saved password),
  masked, saved/cleared through the OS secret store (DPAPI on Windows,
  Keychain-backed AES on macOS); add/edit/password/
  remove dialogs (`receivers_dialogs.go`). A receiver on this host is the
  exception: it is forced into the hidden group with a Local chip, no switch,
  no expander, and no channel or password settings. The flyout and this list
  show
  manual receivers and online discovered receivers; an offline discovered
  receiver is hidden and returns with its saved settings. The active
  session's row stays reachable even when it just went offline. The Standalone receivers
  and Stereo combos sections each draw a head: the label, its count pill while the
  section has rows, and its create action at the right (Add / New combo). A
  section with no rows drops the pill and the action and shows its dashed row
  instead (Add receiver / Create stereo combo). A page with no visible receivers shows only the
  Standalone receivers head and the Add receiver row; once a receiver shows, the combo
  section follows, with its dashed create row when no combo exists — the
  candidate count never hides it.
- The Receivers page's Model details card sits below the receiver sections: one
  setting row, title Model details over Off hides the parenthetical part of the model name, with the
  switch at its right (accessible name Show model details). Off hides the
  parenthetical part of every model label (MacBook Air, Apple TV 4K,
  HomePod), here and in the flyout. Pinned by
  `TestReceiverPageModelDetailSwitch`.
- Every target's glyph carries the green online dot at its bottom-right —
  single receiver, stereo group, or combo — only when discovery has seen it;
  a manual address is attemptable without ever being seen, so it shows none.
  A stereo group's title line also shows 2/2 in green (or 1/2 in red) in a
  pill with no dot glyph after the name, accessible name `2 online` / `1 offline`. After the name
  come the password or auth chip (a lock + Password required, a key + Password saved,
  an exclamation mark + Password incorrect, key + PIN Pair, alert + Authentication required / Not supported) and the
  Manual / Connect at launch / Hidden chips. The second line reads address · Channel · model · version
  (Left channel / Right channel / Stereo) with the marketing name for a known HomePod,
  Apple TV, or Mac identifier (HomePod mini, Apple TV 4K (3rd gen),
  MacBook Air (M2, 2022)); unknown identifiers fall back to the family. A
  stereo group starts at
  the model and lists its two member addresses; a combo lists its member
  names instead. No
  model identifier reaches the page. Pinned by
  `TestReceiverPageRendersGroupsAndRows`,
  `TestReceiverDetailCarriesAddressChannelFamilyAndVersion`, and
  `TestReceiverAuthPillStates`.
- Stereo combos section (`receiverComboRow`): created combos live in their own
  card under the same group-head style, so the combo's expanded body never
  runs into a single receiver's card. The row shows the stereo glyph, the
  online count chip (no dot glyph) after the name, and the name with no Stereo combo chip
  (the section head labels it); the second line joins the member names with
  ` · ` in playback order, or stays empty when the name already carries
  both. If any member ID belongs to an official stereo pair, the pair wins:
  the row carries Unavailable with A member now belongs to a stereo pair, its expanded body keeps only
  the layout map with the swap disabled, its edit dialog still reaches
  Unlink, the enable switch is disabled, the
  flyout and tray omit it (they list connectable targets only), a member that
  is online on its own returns as a standalone row, and auto-connect skips it.
  Pinned by
  `TestMergeInvalidatesAComboWhoseMemberJoinedAnOfficialPair` and
  `TestValidateTargetRefusesAStaleCombo`; `TestInvalidComboRowIsMarked` pins
  the settings row and the flyout's absence, and
  `TestVisibleFiltersHiddenAndKeepsActive` pins the projection.
  The expanded
  body is Connect at launch, the Channel layout map (Left/Right side labels over each
  member, the offline side dimmed, a swap button between them that flips the
  sides in place without a rebuild), a warning bar naming an offline member,
  and one volume for both members. While expanded the head carries Edit in
  the attached slot before the switch, the same one a manual row uses; it
  opens the combo edit dialog (Edit stereo combo): a picker per side that keeps
  the combo's current members listed, the name, Unlink at the footer's left,
  and Cancel/Save. Saving renames or changes a side in place; a reorder of the
  same pair hot-applies, a different pair ends the session. Unlink opens the
  red confirm dialog. Create stereo combo (the dashed row, or the
  Stereo combos head's New combo once the section has rows) opens the create dialog: a Left/Right select per side,
  the derived `A + B` name suggestion, and Create at 40% until both sides are
  chosen. Members drop from the list and the flyout while linked
  (`TestReceiverComboRowRendersTheChannelMap`,
  `TestReceiverComboUnlinkOpensTheConfirmDialog`,
  `TestReceiverComboCreateDialogOpensAndNames`).
- Audio page: latency mode tiles (Low/Standard/Stable/Custom), the custom slider
  (20–2000 ms, applies 500 ms after the last change), the Show in tray panel
  header switch that shows or hides the flyout's latency segment row
  read-only format/sync rows. Below 714 DIP the three presets stack as
  full-width rows in the custom tile's shape; at every width they take the
  height their wrapped description needs, so no text leaves its card. The
  latency caveat sits under the card as an infoNote.
- Ambient light page: the top-display card with the HomePod only tag and the power
  action, a 72-DIP preview of the current preset with its localized name, a
  Color source row (Cover / Template) whose segment sits at its right, a Templates block
  whose six fixed 68-DIP tiles (Ember, Dune, Moss, Tide, Orchid, Moon) wrap on a
  narrow page, its six-preset light colors description, the Sound Glow reminder
  the Turn off automatically row (from Never to 30 min, default 30). Off dims the
  preview to 35% and disables the grid and the standby select. The page and
  the flyout's ambient card read the same global choice; see
  [ambient-light.md](ambient-light.md).
- Capture page: capture endpoint picker (Follow system default or pinned) and, on
  macOS only, per-app capture (Core Audio process families with app icons,
  helpers folded into their app, checked multi-select applied live after a
  250 ms pause and persisted as the bundle ID or `pid:<n>`; the list is a
  launch-time snapshot). Windows offers the system source only: process
  loopback cannot keep the selected app off the local output without
  silencing the capture. The status row counts a multi-app selection and
  keeps the rate visible, with the full names in its tooltip; it shows
  `{active}/{selected}` with a warning dot when some apps are missing
  "Waiting for the selected apps" until one has a process. Both
  pickers are 220 DIP wide, for device and app names. The status keeps the
  row's right-hand column, capped at 55% and ellipsized so a long device name
  cannot squeeze the title; the full name is in its tooltip.
- Now Playing page: one card. The header is the Media card title with the
  Show in tray panel chip and the display switch (`showNowPlayingPanel`, on);
  below it a preview of the real media card (the live session, or a sample
  card when nothing plays); a playing live session's meter animates at 30 fps
  (Reduce Motion off), a paused one stays still, and the sample's stays still. Then a Cover row whose three-way segmented control
  sits at its right (None / Default / Media, default media; persists as
  `coverMode`), then Playback controls (`playbackControls`), Cover colors
  (`coverColors`), and Audio level (`audioLevel`). The receiver track info is always pushed; there
  is no row and no setting. The display switch only hides the flyout card; the
  preview and every row stay active. New
  `settings.json` keys default on; missing keys read their defaults; changes
  save immediately and resize the flyout.
- Updates page: update states, channel (stable/beta), and a Full-notes link to
  the release-notes dialog, which holds the release history — see
  [updates.md](updates.md).
- About page: the identity card shows the app's smile mark and the version
  line. Below it are the project links, the Diagnostic log card whose row opens the
  log dialog in this window (view and copy its last 200 lines), and the
  license/notices rows; the version line never shows the git describe
  suffix. A reopened settings window dismisses the log dialog.

## How to get to it (user POV)

Settings (gear) in the flyout header, or Settings… in the tray menu. The flyout
hides when the settings window opens; closing the settings window hides it
and the app stays in the tray.

## Driving it

Headless UI pins the split and rendering:

```bash
go test -run 'TestSettingsPageSwitchStartsAtTop|TestDesignCarriesTextScaleAsZoom|TestPaletteFollowsHighContrast|TestScaledSizes|TestSettingsPagesRender|TestSettingsColumnCapsAndCenters|TestAudioPageKeepsLatencyTextInsideItsCards|TestLampTemplateTilesKeepTheirSize|TestNowPlayingCoverOptionsSitInTheRow|TestCaptureStatusRowKeepsItsTitle|TestCaptureStatusCountsMultipleApps|TestCaptureStatusWaitsForTheApp|TestCaptureStatusShowsPartialSelection|TestAppCapturePickerChoosesMultipleApps|TestMigrateLegacyAppSelection|TestConnectionMuteCopyNamesTheSelectedApp|TestCapturePageHidesPerAppWhenUnsupported|TestConnectionPageMuteLocalStates|TestConnectionPageDeviceList|TestConnectionPageSessionCard|TestConnectionPageLostNotice|TestMuteLocalSettingPersists|TestFlyoutKeepsPlaybackControlsOnly|TestSettingsAudioPageScrollsAtMinimumHeight|TestReceiverPageRendersGroupsAndRows|TestReceiverPageEmptyListShowsTheAddRow|TestReceiverPageAllHiddenShowsTheListHead|TestNowPlayingCoverModes|TestNowPlayingCoverModePersists|TestNowPlayingSettingsPersist|TestNowPlayingPanelHiddenWhenOff|TestNowPlayingControlsSetting|TestConnectionPageDeviceHealthNotableOnly|TestConnectionPageSessionCardDegraded|TestConnectionPagePairRow|TestConnectionPageSpeaksForTheSession|TestReceiverComboRowRendersTheChannelMap|TestReceiverComboUnlinkOpensTheConfirmDialog|TestReceiverComboCreateDialogOpensAndNames|TestReceiverComboOfflineWarning|TestComboCreateRefusesAnIncompleteForm|TestComboDetailUsesMemberNames|TestReceiverDetailCarriesAddressChannelFamilyAndVersion|TestFlyoutDetailDropsTheAddress|TestReceiverAuthPillStates|TestFlyoutComboRowKeepsItsNameBesideTheLead|TestComboPickRowsExcludeTheOtherSide|TestReceiverPageShowsSaveErrors|TestStereoIconFollowsMembers' -v ./internal/app/
```

Settings defaults:

```bash
go test -run 'TestDefaultsEnableLocalMute|TestLampDefaultsOnAndCover|TestLampOldFileLoadsDefaults' -v ./internal/settings/
```

Live engine path for the mute (Windows-only; the test is windows-tagged.
macOS uses the Core Audio output-device mute. It mutes the receiver first,
drives the engine directly, and restores the local endpoint and the
receiver's remembered volume):

```bash
SAUNDO_MUTE_TEST=1 go test -run TestLiveMuteLocal -v ./internal/engine/
```

E2E UI drives this window from the e2e build: launch it as SKILL.md's e2e
launch block shows, press the flyout's gear (Settings) to raise the window
act on the refs a snapshot prints:

```bash
bin/mygo-automation.exe open --socket "$(cygpath -w /tmp/saundo-e2e.sock)"
bin/mygo-automation.exe snapshot -i              # the flyout; find the gear by its Settings label
bin/mygo-automation.exe press @e4 --settle       # refs are examples: take them from the snapshot
bin/mygo-automation.exe windows                  # w2 "Settings · Saundo" now reports visible
bin/mygo-automation.exe snapshot -i --window 2   # sidebar pages, cards, rows
bin/mygo-automation.exe press @e9 --settle       # a sidebar page: the ref beside Connection
bin/mygo-automation.exe screenshot /tmp/saundo-verify/settings.png --window 2
```

Take refs from the latest snapshot; a control keeps its ref while the
window shows it, and the labels beside the refs are what to match.
`--window 2` is the `Settings · Saundo` entry in `windows`, created hidden at
startup. The PNG is evidence only while that window is visible; a hidden
window captures the frame it would draw. On macOS the commands drop the
`.exe` suffix and cygpath, and `--socket` belongs to `open` only. The e2e
build shares the single-instance lock with the release app, so stop that
instance first; the Windows `--settle` timeout on the hidden flyout is in
tray-and-flyout.md.

Live app (for what the window tree cannot show): open via the flyout's
gear (and once via the tray menu — the Settings… entry is a separate path),
confirm the window class is `MyGoWindow`,
the sidebar order is General/Connection/Receivers/Audio/Capture/Ambient light/Now Playing/Updates/About, and the
window is ~720 DIP wide. Open Now Playing, turn Show in tray panel off: the flyout
(reopened) has no media card and is shorter, while the preview stays live
and every option row stays active; the value persists in settings.json after
a restart. Flip one Receivers toggle, close via the title-bar button
(process must stay alive, window reopens), restart the app and read the
value back from `receivers.json` on disk — never trust the UI echo. On Connection,
turn on Mute local output while connected while streaming: the PC speakers mute, the
HomePod keeps playing, and the subtitle reads `Local speakers are muted`; disconnecting or
quitting restores the speakers, even when they were muted before the session.
A forced kill while muted leaves `mute-guard.json` under `%APPDATA%\saundo\`
on Windows (`~/Library/Application Support/saundo/` on macOS), and the next
launch releases the endpoint and removes the file.

Proven end state: the change survives a settings-window close/reopen and an
app restart, and the corresponding engine command fired (log line or state
change in the flyout).

## Gotchas

- A snapshot-driven redraw of the open settings window was not separately
  exercised (on the docs/verification.md pending list).
- A settings change during a live session may restart the session
  (latency presets, receiver delay) with the 300/500 ms debounce — one
  restart with the final value is correct; one per click is a bug. The
  connection mute is held across that in-place restart
  (`cohort.go:562-609`; `closeSession` in `engine.go:965-978`); a mute
  dropping there is a bug, not the expected release.
- Per-app claims need macOS 14.4+; on Windows the picker, its status states,
  and the per-app mute copy are unreachable. In per-app mute mode no
  `mute-guard.json` is written, so the forced-kill guard step needs system
  capture. The picker list is a launch-time snapshot: launch apps before
  saundo, and `pid:<n>` selections do not survive a restart.
- The window title follows the app locale (`Settings · Saundo` in English, a
  localized title in Chinese); capture-window.ps1 with `-TitleLike "saundo"` matches neither
  locale — use `-Class MyGoWindow` plus `-ProcId`.
- The audio page's custom slider debounces; a screenshot taken mid-debounce
  shows the old value with the new selection.
- The media card display switch only hides the flyout card; the settings
  preview and the option rows stay active. It is not the same as no media:
  the flyout card is hidden either way and the flyout shrinks the same amount,
  but the settings preview shows the live or sample card.
- The receiver track info is always pushed while streaming; the display
  switch does not gate it.
- Passwords never render back — dots only (`receivers_page.go:486-492`). A
  page showing a stored password verbatim is a bug.
