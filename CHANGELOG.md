# Changelog

All notable changes to saundo are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/), and this project uses
semantic versioning. `mygo build` reads the `## <version>` section as the
release notes.

## 0.6.8 - 2026-11-28

### Fixed

- Long playback no longer degrades into continuous noise after tens of
  minutes, and reconnecting is no longer needed to fix it.
- A volume slider's thumb no longer paints past the slider's ends at 0 and
  100.

### Changed

- The settings sidebar lists Capture next to Audio, so the sound pipeline
  reads as one group and the two tray-feature pages (Ambient light and
  Now Playing) sit together.

## 0.6.7 - 2026-11-26

### Fixed

- After a pause of 30 minutes or more, the HomePod no longer shows playing
  while silent; the first sound rebuilds the session.
- A silent source no longer streams keepalive audio; a pause costs no
  bandwidth.
- Resuming after repeated play/pause cycles no longer produces noise.
- A stereo pair or combo no longer streams a duplicate audio copy; a clean
  pair sends one copy per member again.
- On macOS, a track's progress no longer jumps between 0:00 and -0:01 at its
  start.
- A failed connection fails at once; a target that cannot join no longer
  affects the receivers already playing.
- Persistent encrypt or send failures end the session instead of showing a
  silent playing state.
- After an output device change or a capture reopen, the new audio and
  sample rate apply from the first packet; none of the old device's audio
  bleeds in.
- Brief stutters are counted again at a 48 kHz capture rate.

## 0.6.6 - 2026-11-23

### Fixed

- Resuming after a pause no longer produces noise and no longer needs a
  reconnect.
- Pausing a track no longer reads as stuttering.
- Playback at maximum volume no longer clicks, and a ring reset no longer
  replays old audio.
- A receiver password is not offered to a receiver that has not proven the
  pairing.
- A stalled event channel no longer loses control data or ends the session
  as an authentication failure.
- Rejected commands no longer disable the keep-alive; repeated event-channel
  decryption failures end the session instead of streaming silence.
- A clean control close no longer misreads as a takeover on AirPlay 1; the
  session retries.
- An AirPlay 2 HomePod or Mac that pairs by password now uses PTP timing;
  the stream is no longer silently ignored.
- A clean disconnect no longer counts pre-stream overflow as stutter, and
  switching to per-app capture restores the local output.
- A locked Keychain no longer quarantines the credentials file or triggers
  unnecessary re-pairing.
- A member that is gone or taken over is no longer retried.
- The password prompt submits the input as typed, including spaces.
- In English, the connection card's stability label keeps its width and the
  note carries its ellipsis.
- The hidden-receivers row's click target matches its pill, and the flyout
  device head sits close to its card.

## 0.6.5 - 2026-11-22

### Added

- Multi-device playback: one stream reaches several receivers at once, each
  with its own volume, channel, and flyout row; a member that leaves ends
  only its own playback while the rest continue, with a retry notice.
- Software stereo combos: link any two AirPlay 2 receivers into one stereo
  target, across the models and generations Apple's official pairing won't
  mix; hot side swap, one shared volume, in-place editing and unlink.
- A Model detail switch on the receivers page hides the parenthetical in
  model names.

### Changed

- Launch auto-connect accepts several receivers; toggling one no longer
  clears the others, and a combo takes over its members' flags.
- The stability verdict and the retransmit and underrun counters read the
  trailing 60 seconds; a join's transient blip no longer lasts the session.
- Receiver rows carry the chips and second line their title needs; only the
  flyout keeps model identifiers.
- Each receivers-page section carries its own create action; the enabled
  section is renamed Standalone receivers.
- The flyout playback head shows the effective latency only; rows drop
  their selection tint, and two or more live targets get Disconnect all.
- The flyout's latency segments center their icon-and-label pairs, matching
  the lamp, channel, and cover controls.

### Fixed

- Launch auto-connect no longer waits forever for a receiver that never
  reports an address; the flag is kept.
- Replies from a receiver with several addresses are routed by their
  connection and no longer cross into another session.
- Connecting with nothing playing no longer reports phantom underruns.
- A receiver that refuses its saved password opens the password prompt, and
  the survivors keep playing.
- Dissolving an official stereo pair returns the members' own rows within
  one discovery cycle.
- Apple Music's idle transparent thumbnail no longer draws a white line
  around the cover placeholder.
- Combo corrections: the create picker excludes the other side's receiver,
  a stereo target drops its channel button, swapping sides twice restores
  the original sides, a pair member cannot be linked or launched alone, and
  an offline add is refused without stopping the playing combo.
- Interface corrections: the combo create entry waits for two eligible
  receivers, a refused save reports on the page, notices resize the flyout,
  an offline combo reads Offline, and the tray draws the mixed-size combo
  glyph.
- Chips and mixer marks sit level with the text beside them.

## 0.6.4 - 2026-11-17

### Added

- Media controls in the tray menu. While the system has a media session, the
  right-click menu offers previous, pause or play, and next after the
  receiver rows.

### Changed

- The tray menu is rebuilt around the session: six receiver rows to connect
  or switch, one session row for cancel, disconnect, or retry, and an
  ambient submenu with previews; the update row appears only when an update
  applies.
- The interface follows the desktop text scale; labels, values, and rows
  grow together without clipping.
- The media card's head places its app icon, name, and session switch on
  one line.

### Fixed

- A cold start to a stereo pair lights both top displays.
- Ambient light changes made during playback reach the second HomePod's
  top display again.
- Retry after the reconnect attempts are used up starts a fresh backoff; a
  failed manual retry no longer leaves the row stopped.

## 0.6.3 - 2026-11-14

### Added

- Per-app capture on the Mac: pick one or more running applications and
  stream only their audio; the selection survives restarts.
- Quick actions in the tray menu: one row per receiver, the playing one in
  the accent color, with mute and ambient light in the same menu.

### Changed

- Connecting another receiver while streaming switches to it in place; the
  local mute survives, and the previous output returns if the new session
  fails.
- The local mute survives a latency change that restarts the stream.
- The playback card orders media, latency, and volume on one content column.
  The volume row shows its integer percent on one line, the latency glyphs
  are larger, and the transport glyphs draw their circle only on hover.
- The latency preset cards share one height, so a wrapped description no
  longer leaves them uneven. The connecting row's action carries a cancel
  icon.
- The tray menu no longer offers Disconnect; the panel's active receiver row
  keeps it.

### Fixed

- An unknown receiver volume no longer means full scale, and a malformed
  value no longer reads as zero.
- The English flyout's latency segment shows the single word Low instead of
  a truncated label, and the capture page says System audio, or one or more
  apps. instead of a single app.

## 0.6.2 - 2026-11-12

### Added

- The Mac build updates in place from the signed release feed; without a
  Developer ID signature, an update can ask again for capture and Keychain
  access.
- A saved-pairing notice: when the pairing data cannot be read, the tray
  panel shows a notice offering to pair again or stop showing it; the
  unreadable file is moved aside and saving works again.

### Changed

- Every engine error follows the app language. An English install no longer
  shows Chinese text for a failed connect, receiver command, or update.
- A new install advertises its sender name in the app language.
- Duplicate capture endpoint names get a number suffix, and a follow-system
  switch no longer leaves a stale device label.
- The tray menu icons are drawn from the interface's vector set.
- The Mac build holds off App Nap while connecting, pairing, streaming, or
  reconnecting.
- The pairing dialogs fit inside the 420-wide tray panel, fractional sample
  rates print as 44.1 kHz, and the add-receiver hint no longer ends with a
  period.

### Fixed

- The Mac build now mutes the local output while connected.
- The Mac capture path no longer locks or allocates on the audio thread
  and stays smooth under load.
- A retransmit request is answered only to the session's receiver and is
  bounded, so a forged request cannot reflect audio to another address.
- Session keys are cleared when a session ends, and an audio packet that
  cannot be encrypted is dropped instead of sent in clear.
- A bad event frame no longer discards the frames that follow it.
- The frame clock keeps running past 4.84 days.
- A failed initial capture open retries, a failed settings write stays
  pending, and a full queue no longer drops a lifecycle event.
- Corrupt or newer receiver and settings files are never overwritten.
- Discovery keeps the local endpoint, rejects IPv6-only advertisements, and
  runs its directed pass off the publish path.
- PTP rejects an overflowing timestamp and an IPv6 peer, and the follower
  delivers packets outside its lock.
- The no-tray fallback window resizes with its content, and the receiver
  delay timer stops on quit.
- The Now Playing adapter's child process is bounded and its self-test
  retries; Now Playing bookkeeping stays on the main thread.

## 0.6.1 - 2026-11-11

### Added

- Ambient light idle standby: after the chosen period without playback the
  HomePod top display turns off, and sound turns it on again.
- The connection page health card shows the receiver's reported processing
  time and the session's stability.
- The filled receiver glyphs for HomePod, HomePod mini, Apple TV, AirPort
  Express, and the Mac laptop, mini, studio, and desktop forms. A Mac's form
  follows its model identifier.
- Session takeover shows Taken over by another device and offers Reconnect
  instead of looping.
- A receiver that runs on this computer is never a target. It appears in the
  hidden group with a Local chip, is never auto-connected, and the app
  refuses to connect to it.
- The diagnostic log moves to the About page, which opens it over the
  settings window.

### Changed

- Launch is faster. The receiver group, its features, and its authentication
  are cached, so auto-connect starts without waiting for discovery.
- The sender chooses one, two, or three packet copies from the last
  session's retransmit rate and sends two prefill packets, which cuts
  retransmits on a lossy link.
- The macOS tray panel style setting is removed; the rounded flyout is the
  only style.
- The receiver password row appears only for a Mac, a manual receiver, or a
  row with a saved password that can still be cleared; a PIN-paired HomePod
  or Apple TV with no saved password hides it.
- The tray panel footer carries the face, the phase, and the update chip.
- Settings row hints carry no final period, and the language and appearance
  subtitles are shorter.

### Fixed

- The update channel stays on the chosen setting after a restart instead of
  reverting to Beta.
- A HomePod that uses an AirPlay password keeps the HomePod profile; the
  receiver profile follows the receiver's family, not its pairing method.
- A capture device that becomes invalid retries with growing delays and logs
  at most once a minute instead of every two seconds.
- The stability readout counts only drops from the current session, so an
  idle capture overflow no longer marks a clean session as Stuttering.
- On a network without IPv6, discovery no longer floods the log with bind
  failures.

## 0.6.0 - 2026-11-09

### Added

- macOS support on Apple Silicon: system audio capture through a Core
  Audio process tap, credentials in the login Keychain, and the media card
  reading the system media session.
- The media card names the app playing and shows its icon, resolved from
  the Windows shell's Applications folder, then the running executable's
  version resource. An app without an icon shows the name alone.
- The media card follows the system's current media session. The switch
  arrow pins another open session until a different one becomes current.
- The flyout style setting (macOS only): a system popover or the rounded
  flyout.

### Changed

- The app is named Saundo in the interface, the window titles, the
  installer, and the About page.
- The Now Playing settings page is the Media card page. Its switch reads
  Show in tray panel and only hides the card in the tray panel; the
  preview and the option rows stay active. The cover options read None,
  Default, and Media.
- The Ambient light page has a Color source row (Cover or Template), and
  its six template swatches keep one size and wrap on a narrow page.
- The settings content column caps at 720 DIP and centers on a wide
  window. The Audio page stacks the three latency presets as full-width
  rows below 714 DIP, so no name, value, or description is cut. Caveats
  sit under their cards as info notes.
- The tray menu item reads Show tray panel, and receiver copy replaces
  device copy throughout.
- The About page names the license GPL-3.0-only.
- The Windows update feed stays on; the mac build disables its updater.

### Fixed

- After a failed session, the other online receivers stay connectable
  instead of showing a disabled Connect.
- Cancelling a connection clears the previous failure instead of leaving
  a stale banner.
- A receiver discovered through the other AirPlay service no longer keeps
  the service suffix in its name.
- The lamp preview follows the session the app pushes to the receiver,
  not the card's arrow selection, so the preview and the top display
  cannot disagree.
- The window title follows a language change.
- On macOS, the capture tap no longer reopens on a false device-stopped
  signal; the aggregate liveness probe was removed.
- The tray panel style setting survives an engine snapshot, so the toggle
  no longer appears to revert.
- The tray panel's update-ready chip uses the ready wording instead of the
  restart action.
- The release copy review's fixes: the capture description and receiver
  port hint fit at the default width, the macOS build says computer and
  local output instead of PC, the update-failed line keeps its reason
  localized, and the receiver launch chip, Chinese receiver and license
  terms, and About notices match the copy standard.

## 0.5.0 - 2026-11-07

### Added

- The Now Playing card in the flyout: app, cover, title, artist, a live
  meter, elapsed and remaining time, and the transport controls; the arrow
  switches between media sessions.
- The Now Playing settings page: the display switch, cover mode, cover
  colors, the audio level, playback controls, and the receiver track-info
  push.
- Ambient light: six presets plus a default reset paint the HomePod top
  display on software 27.2 and later; with the light off the receiver keeps
  its cover.
- Receiver cover art: the media thumbnail reaches the receiver on the
  control channel; the light takes the slot while it is on.
- Mute the PC output while streaming; the earlier state returns on
  disconnect, quit, or the switch, and a crash guard restores it too.
- Appearance. The General page follows Windows, light, or dark, and both
  windows repaint when the choice changes.
- The About page. It shows the version, the project links, the GPL
  license, and the third-party notices.
- Directed discovery finds receivers that miss the multicast browse, so a
  HomePod is still found and reachable after a restart.

### Changed

- The flyout and the Receivers page list only receivers that can be used:
  manual entries, online discovered receivers, and the active session's
  row. An offline discovered receiver's saved settings return with the
  device.
- The Receivers page renders an empty list as plain prose, with the add
  row as the only plus, and collapses hidden rows when their group closes.
- The meter gates band energy below -50 dBFS and floors each band's gain,
  so dither and room tone no longer fill the bars during quiet passages.
- The update notes dialog reads the offered version's entry from the
  localized changelog, so a Chinese dialog no longer shows English notes.
- A local build reports its git describe stamp, and the updater still
  offers the release that the build sits past.
- The app now builds on mygo 0.8.0.
- The local-output mute, ambient light, and receiver track-info switches
  now default on.

### Fixed

- The cover art now reaches the receiver; the engine passed an empty
  thumbnail.
- A song change no longer replaces the ambient light, and turning the
  light off hands the slot back to the artwork.
- A stereo group name arrives as RFC 1035 byte escapes in the TXT `gpn`
  field and is now decoded, so a UTF-8 name such as the Chinese for
  "bedroom" no longer appears as escapes.
- A stale media thumbnail, such as Chrome's placeholder logo, is replaced
  when the artwork changes under the same title.
- The disconnected idle tray face is an open-eyed line face, distinct from
  the silent-session smile.
- Connecting to a remembered receiver without a host or port fails closed
  instead of dialing an empty address.

## 0.4.2 - 2026-11-04

### Added

- Receiver management on the Receivers page: add by IP or hostname, edit,
  remove, hide, and one auto-connect target; each receiver keeps its own
  delay and password, and discovered receivers persist across a power-off.
- Latency modes: low 200 ms, standard 1.5 s, stable 2 s, or custom
  20-2000 ms; a live change restarts the stream in place.
- Tray animation for the connect and stream faces; the General page can
  turn it off, and Windows animation effects off holds the static face.
- Updates in settings: available, downloading, ready, and failed states
  plus the release history; a found update appears as a flyout chip and a
  tray tooltip without taking focus.
- Stereo groups prompt for a member's receiver password and reconnect the
  pair after it is entered.

### Changed

- Settings are written once after a short delay instead of on every volume
  tick or toggle, so a slow disk no longer stalls playback.
- Diagnostics rotate by byte count, and the sender reports pacer lag,
  dropped host events, and bounded teardown write failures.
- Quitting no longer waits for an in-flight mDNS query, so the window closes
  without a freeze of up to 1.5 seconds.
- UDP sockets use a 256 KB receive buffer for timing and retransmit bursts.
- Restarting capture stops the previous source on its own goroutine, so it
  no longer blocks the playback loop.

### Fixed

- A stale PIN dialog is cleared when another device connects.
- A reconnect retry no longer tears down an active session.
- A stereo group whose member drops before launch now fails cleanly and
  reconnects instead of staying half-dead.
- Changing latency while a PIN dialog is open no longer cancels the pairing,
  and an offline receiver is reported instead of silently keeping the old
  session.
- The tray and flyout show the resting face when a connected stream has been
  silent for two seconds.
- A receiver that rejects stored pairing credentials now pairs again on the
  same connection instead of failing every retry.
- The receiver page keeps its selected row, expanded state, and scroll
  position across refreshes, and the hidden-group animation no longer
  squeezes the enabled card.

## 0.4.1 - 2026-11-02

### Fixed

- The volume readout now shows 0% to 100%, not 0% to 10000%.
- Dropped samples are shown only while streaming; idle capture no longer
  reports a growing count.
- Non-ASCII sender names are encoded as UTF-16BE in the AP2 session plist,
  so a Mac receiver shows the Chinese name instead of mojibake.
- The settings window uses one background across its title bar, sidebar, and
  content.

## 0.4.0 - 2026-11-02

### Added

- English and Simplified Chinese interfaces, with a language setting and a
  system-language default. The tray menu, flyout, settings, dialogs, and
  screen-reader labels follow the selected language.
- Typed message catalogs in `cmd/saundo/locales`, generated by mygo, with a
  key-parity test and `mygo i18n check` in the gate.
- English and pseudo-locale (`en-XA`) rendering tests.

### Changed

- Interface copy now comes from the catalogs; code and diagnostics remain
  English.
- The project documentation is split into architecture, protocol, devices,
  UI, implementation, and verification.
- `make check` now validates the catalogs and the mygo UI rules.

### Fixed

- Window lifecycle, keyboard operation, and idle-frame work from the
  accessibility branch.
