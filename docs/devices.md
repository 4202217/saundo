<!-- reviewed-through: 2026-11-28 -->

# Receiver profiles

One section per receiver family: how it advertises, which pairing path it takes, which keys, timing, and latency it needs, and the quirks verified on hardware. The wire mechanics are in [protocol.md](protocol.md); verification evidence in [verification.md](verification.md). Update this page in the same commit as a device finding.

## HomePod / HomePod mini (software 27.x)

- Advertises `AudioAccessory5,1` (and siblings) with the HAP feature bits; feature bit 41 set.
- Model identifiers: `AudioAccessory1,1` is HomePod, `AudioAccessory5,1` HomePod mini, `AudioAccessory6,1` HomePod (2nd gen), and `AudioAccessory11,1` HomePod mini 2. `device.HomePodModelName` maps the four; an unknown identifier falls back to the HomePod family, and the mini glyph reads the 5 and 11 prefixes as mini. Source: EveryMac's Apple HomePod Models table, reviewed 2026-11-21.
- Pairs with HAP transient pairing by default: `Flags=0x10`, fixed PIN `3939`, stop at M4 (protocol.md §2.1). A HomePod can gate AirPlay with a password; it then uses HAP password pairing (protocol.md §2.3) but keeps the HomePod `shk` and latency profile. The family comes from `AudioAccessory`, not from the pairing method.
- `shk` and the audio ChaCha20 key: first 32 bytes of the 64-byte SRP K, no HKDF (protocol.md §2.5).
- **PTP required.** It accepts an NTP session SETUP and RECORD, then silently ignores the stream SETUP. The sender runs the PTP follower against the HomePod's grandmaster; for this family it also fails closed to PTP when the features value did not parse. Two or more standalone HomePods share one `ptp.Followers` socket pair, and each maps the shared RTP timeline onto its own clock, so the rooms align only as well as the two grandmasters.
- Latency: `latencyMin` = `latencyMax` = the configured latency in samples (`latencyMS × 44.1`, 8820 at the default 200 ms). The stream SETUP response reports `arrivalToRenderLatencyMs`, the receiver's own output latency, computed as `PlatformAudioLatency + PlatformIOBufferSize`; a stereo pair reported 69 ms live on 2026-11-09. It is not the sender's presentation latency and is not added to the configured latency. saundo records it for the settings connection card and diagnostics. A 2026-11-10 sweep with a steady 1 kHz tone on a HomePod mini stereo pair found the receiver's render pipeline breaking up below roughly 200 ms: severe at 100 ms, frequent and regular at 160 ms, mild at 180 ms, and gone at 200 ms, with the sender counters clean. Earlier 90/100 ms runs were clean at the transport for 60 seconds and two-packet prefill with two copies kept 80/90 ms stable under 3% loss and 20 ms jitter, but the receiver artifact is the floor. Production stays at the 200 ms preset.
- A standalone HomePod treats SETPEERS as a no-op on a PTP session, so the sender skips it and activates the PTP follower as soon as RECORD is answered, saving the round trip. A stereo pair member still sends it (see the stereo section).
- **Realtime renderer and the idle stream.** The receiver's realtime path is a pull jitter buffer with PLC, and a resumed stream can leave it or its PLC in a bad state: a 2026-11-22 run crackled on pauses of 3.5 s through 2 h until the session was rebuilt, and a 2026-11-25 stop-send session developed persistent static after 14 resumes. The idle policy is therefore suspend and flush: a silent source suspends the pacer after 5 s, and the resume re-anchors the RTP timeline and sends `FLUSH` with the next `seq` and `rtptime`, which both members answer `200 OK` (protocol.md §6). A silent stretch of at least 30 minutes rebuilds the cohort on the first sound, because this family stops rendering the realtime stream after a long silence (the 2026-11-24 wedge, below). An AirPlay 1 receiver keeps the continuous silence stream, and a fully starved packet while the pacer runs still carries the compact ALAC silence frame. The other long-play failure is a clock-rate mismatch: on 2026-11-27 the pair's PTP clocks ran 46 and 29 ppm faster than the host, a host-paced RTP timeline drained the realtime jitter buffer, and the stream crackled after about 45 minutes at the 200 ms preset with 0 retransmits and no pacer lag, while a reconnect restored it. The sender now paces each member's RTP timeline on that receiver's own PTP clock (`sender/mediaClock`) and corrects the resampler rate so every member consumes the capture stream at the same rate, so the host skew no longer reaches a buffer and a combo's channels stay content-aligned.
- **Wi-Fi metrics.** The stream SETUP response can carry `wiFiMetrics` on its first stream object: `rssi` in integer dBm, `ssid`, and `wifiBand` (`1`/`2`/`3` = 2.4/5/6 GHz). It is a device-side snapshot that can be up to 30 minutes old, not a live reading; a session under 30 seconds or a receiver with collection off omits it. saundo records it in the engine snapshot and treats a missing object as unknown. The live capture that confirms the field and its band values is pending (verification.md).
- `SETRATEANCHORTIME` returns plist `status: -12782` and is ignored on realtime streams.
- **Per-device controls.** A standalone HomePod is one target with its own volume and its own stereo side. The side is a sender-side mix after resampling, so `left` or `right` plays that input into both outputs and a live change needs no session rebuild; the receiver itself is unchanged. The per-device delay remains the sync control across device types: the 2026-11-17 three-receiver session used 200 ms for both HomePods and the MacBook Air, after a 1500 ms probe. The live per-device volume and left/right run is still owed; see verification.md.
- Event-channel keys derive from the SRP shared secret; feedback every 2 s.
- **Session takeover.** A second sender's session displaces the active one. The displaced sender's control connection closes cleanly with no error and no takeover command; the winner keeps streaming. A HomePod does not send `hijackID` to the loser. The sender treats a clean close during streaming as terminal and does not reconnect. Observed on a stereo pair member `AudioAccessory5,1` 27.2 on 2026-11-09 (protocol.md §11).
- **Directed discovery.** Multicast is intermittent on this network: the
  2026-11-06 failure report described an 8-second browse that saw only the
  MacBook Air and the Redmi, and three repeated 2-second browse runs during
  verification alternated between the complete 卧室 group, the two HomePods as
  separate `_raop`-only rows (the `_airplay` replies were lost, so no `tsid`),
  and the MacBook/REDMI only. Both HomePods answered a directed DNS-SD query
  on UDP 5353 (`_airplay._tcp` and `_raop._tcp` PTR, then SRV, TXT, and A)
  every time, in about 10 to 30 ms, and both accepted TCP 7000. Discovery
  keeps the multicast browse and adds a directed pass every fifth cycle over
  the Windows ARP neighbor table and the remembered receiver addresses; the
  directed reply carries the same TXT fields, including the stereo `tsid` and
  `gpn`. The offline window outlasts one directed pass plus its timeout (16.5 s
  at production settings), so a receiver seen only by that pass stays online
  between passes.
- Verified on software 27.2 (2026-10-31): pairing, PTP, a 35-second muted session, a six-minute app run, a 30-minute soak at exactly 44100 × 1800 frames with zero drops, an audible tone with volume restore — and a cold start that needed more than 10 s to re-establish PTP after a long session (the handshake deadline is now 30 s).
- Ambient light / Sound Glow (2026-11-07): the top display renders the current Now Playing cover once Sound Glow is enabled in the HomePod settings; without it the top stays white. A new 600×600 `SET_PARAMETER image/jpeg` cover on the encrypted control channel repaints it. `POST /artwork/command` is not needed and was removed after three consecutive cover changes repainted an `AudioAccessory5,1` at 27.2. The ambient light has a permanent card, a power action, and a 封面/模板 priority segment. Cover priority (the default) hands the slot to the media cover; template priority shows one of six templates. The manual 关灯 sends the `updateMRPlaybackState` command (`POST /command`, binary plist, `mrPlaybackState: 2`), which clears the Now Playing renderer while the RTP stream keeps running; state `1` restores the current image. Observed on a muted `AudioAccessory5,1` 27.2 on 2026-11-07 (blue → off → blue → off, session streaming throughout). A media pause keeps the current light; only the manual 关灯 or the idle-standby threshold sends state `2`, and 开灯 or the first audible sample sends `1`. With cover priority on and no media cover, the sender sends no image and the receiver keeps its last light. A stereo pair `AudioAccessory5,1` 27.3 probe on 2026-11-07 confirmed that clearing the slot, a state 2→1 cycle, and a new item without artwork keep the last image; the white-center placeholder appears only on a fresh session. The sender keeps one artwork slot: a template owns it or cover mode hands it to the media cover; the playback state is independent. The on-device `SoundBoardServices` XPC (`setLEDContents:`, `disable_leds`) remains a local-only path with entitlement. `TopDisplayCapable` accepts the HomePod family at 27.2 or later. A remembered
stereo pair must cache each member's `osVersion`; a cold start before
discovery otherwise fails the capability gate and skips the template for both
members (fixed 2026-11-15). Template palettes (2026-11-08): the top display renormalizes the three MediaColors and dims the result; a pure gold `#E0B000` and the pale `#F0C050` read white, while `#C08A00` with zero blue, `#C47A1E`, and `#7A3F14` read dark gold.

## HomePod stereo pair

- Both members advertise the same `tsid`; `gpn` carries the group name (`HomePods`). A UTF-8 group name arrives in RFC 1035 `\DDD` byte escapes, the same presentation form as the instance name, and must be decoded before display. `igl=1` marks the leader; `gcgl` alone does not. The 2026-10-31 pair marked only HomePod R, and the re-merged 2026-11-06 pair marked both members.
- Discovery collapses the pair into one target `stereo:<tsid>`, hides the member rows, and reports online only when both members are online.
- Dissolving the pair in the Home app stops the speakers' advertisements from carrying the `tsid`; the record merge takes the latest `_airplay` record's tsid, so the dissolved pair de-synthesizes within one discovery cycle and the members return as standalone rows. The earlier merge kept the last tsid forever, and the directed pass kept the record's freshness, so a dissolved pair showed `2/2` online indefinitely and no refresh could reveal the split (2026-11-21; `TestMergeDropsThePairTsidWhenTheAdvertisementStopsCarryingIt`).
- The official pair wins over a manual combo. If any of a combo's member IDs belongs to a native stereo pair as it currently advertises, Merge marks the combo invalid: the settings row shows 不可用 with 成员已加入立体声组, the flyout and tray omit it (they list connectable targets only), auto-connect skips it, and the engine refuses a connect with a combo-stale error. The row never reads `0/2` and never auto-connects; its expanded body keeps only the layout, while its edit dialog still carries 解除组合. DropLinked stops hiding the members of an invalid combo, so a member that is online on its own returns as a standalone row while the one the pair took stays behind the pair's row. Unlinking the combo clears it. Grouping reads from this session's advertisements only — the registry caches endpoints and preferences and never asserts a relationship, so a remembered pair whose members advertise standalone is stale memory that neither invalidates a combo nor hides the members; PruneStaleGroups still clears the dead entry after GroupGrace as cache hygiene. Without the invalidation the combo read `● 0/2` while the session it had auto-connected stayed live (2026-11-21; `TestMergeInvalidatesAComboWhoseMemberJoinedAnOfficialPair`); the same day the remembered-half of the rule was dropped because it pinned the combo 不可用 for the GroupGrace window after the pair was dissolved in the Home app (2026-11-21; `TestMergeLetsAStaleRememberedPairGo`).
- A directed query to a member returns only that member's own instance, so
  rebuilding the pair needs both addresses in the candidate list. The ARP
  neighbor table usually holds both after the sender's earlier TCP
  connections; the remembered group row stores the leader's host and port as
  its next-probe seed.
- When both members carry `igl=1`, the collapse sorts leaders first and then
  by name, so it still produces one stable leader-first group.
- One AP2 session per member with `groupUUID = tsid`; a standalone PTP receiver skips SETPEERS while a pair member still sends it to gate the stream SETUP, the master starts with the session, and each member's stream SETUP waits for that member's master readiness (protocol.md §7–8) — the opposite of the standalone HomePod's follower role. One master serves every member of every timed pair in a session, with no two-peer cap; a session still runs at most one PTP role family, so a follower set beside a master is refused before connecting, while two standalone PTP receivers share one follower set.
- Capture fans out to one ring per member; both sessions must reach streaming before the group launches.
- A pair is one target for volume and channel: both members share one volume, and the pair is forced to stereo. The settings row shows the pair's shared volume and a disabled 立体声; the flyout's selected-target slider controls it too, and a non-stereo channel patch is ignored. The per-device delay is still the pair's sync control.
- A pair member can wedge after Home-app un-pair/re-pair (2026-11-21): every connect to the re-created pair stalled at the member's final stream SETUP — HomePod L's reply took 5.4–6.5 s for nine straight sessions while R answered in ~120 ms, pairing and SETPEERS stayed sub-100 ms, and combo connects stayed fast on the same minutes — until the stuck speaker power cycled and connects returned to ~1 s. The late reply flushed together with the member's event-channel `POST /command`, marking receiver-internal state rather than a network loss. A connect that slows to a fixed multi-second stall at stream SETUP only is receiver state: power-cycle the member before suspecting the sender. Evidence in verification.md, same day.
- Verified (2026-10-31): both member sessions streamed through the sender-supplied master, a system tone caused zero drops, the flyout showed the streaming footer (then `正在播放到 HomePods`, now `正在通过 HomePods 播放`), and a 60 s silence suspend kept both sessions up and resumed audibly.
- Ambient light on the pair (2026-11-07): `updateMRPlaybackState` reaches both members and state `2` darkens both. A state `1` on the follower can leave its renderer white; a new session restores it. The sender assumes playing on a fresh standalone session (no redundant state `1`); a pair member gets one explicit state `1` at stream start, before the first cover, because the follower does not assume playing. It resends the artwork after a resume's state `1`; after a disconnect/reconnect and a resume, both members were normal. If a follower is already stuck white, reconnect.
- Stereo control plane and the follower's display (2026-11-15, corrected 2026-11-16): identical template bytes pushed to both member sessions — every `SET_PARAMETER image/jpeg` answered `200 OK` on both — repainted only the leader on 2026-11-15; the follower kept its session-start image through artwork-only pushes, real state 2→1 cycles, and artwork riding the resume. The follower's top follows the pair's HomeKit/tightSync media-system sync, not its own session's artwork stream. The 2026-11-15 attribution to the SETPEERS announcement was not the mechanism: on a PTP session SETPEERS is a no-op on the receiver, so it cannot seed the display sync; the same-day live success came from the freshly power-cycled pair, as the commit body already noted. The control plane (metadata, artwork, playback state) stays fanned out per member. The first light is a one-shot race: a pair member now re-sends the current cover 2 s later so the follower's media-system sync can attach it (`internal/airplay/sender` `coverRetry`), and it sends an explicit state `1` at stream start, before the first cover, because the follower does not assume playing. Live on 2026-11-16: with the stream-start state `1` and the 2 s retry, R lights on the first connect without tapping. Evidence in verification.md (2026-11-16).
- Idle standby (2026-11-10): with the threshold at 1 minute, both members stopped pushing after 5 s of silence and both top displays went dark at `after 1m0s idle on HomePods`; the session stayed up. The first sound sent state 1 and resumed both (`audio resumed`, `standby: lamp on`), and both displays lit again. The 5 minute threshold also darkened both on an earlier run. The setting is 从不 plus 1/5/10/30 minutes, default 30.
- **A long silent stretch stops the realtime renderer (2026-11-24).** On a `AudioAccessory5,1` pair at software 27.3, a pause long enough to leave the stream silent for tens of minutes left both members silent when the source came back, while the session, the sync channel, and the feedback kept running and the sender kept pushing (the keepalive was the idle policy then). The capture side was clean (a loopback probe read the source audio at the same moment), and the receiver still answered `GET`/`FEEDBACK` with `200 OK`. A volume nudge and a state 2→1 cycle changed nothing; only a new session (a manual reconnect) restored the audio, and the top display had responded to state 1 throughout. A manual 关灯 for one minute with music still playing did not disturb the audio, so `updateMRPlaybackState` is not the trigger. The 0.6.6 pause/resume test had already decoded the compact silence frame as silence, so the trigger is the long silence itself, not the frame. The current design suspends the pacer after 5 s of silence and resumes with a re-anchored timeline plus a `FLUSH` that both members answer `200 OK`; the 2026-11-25 runs (48 s, 55 s, 3 m 25 s, then 7 m 3 s, 6 m 35 s, and 18 m 10 s after the flush) resumed clean, while the same day's pre-flush session developed static after 14 resumes. A suspension of at least `longIdleRebuildAfter` (30 minutes) still rebuilds the cohort on the first sound. Evidence in verification.md, 2026-11-24 through 2026-11-26. A live rebuild ran on a single member at 2026-11-26 07:41 after 7 h 10 m of silence and reached a live stream in 2.08 s. The pair path was verified the same day: a temporary 90 s threshold rebuilt it in about 1.4 s, and the production 30-minute threshold then rebuilt it after a real 42 m 9 s silence in about 2.1 s, with the new session's event channel open before RECORD. An AP2 Mac under the flush is still owed.

## macOS AirPlay receiver (Require Password)

Tested on a MacBook Air, `Mac14,2`, 2026-11-01.

- Advertises the HAP feature bits with **no `pw` TXT** and `sf` bit 7 set (`sf=0x284` on the Mac14,2). The `Mac` model selects the Mac key and latency profile; the password is only the pairing method.
- The advertised `model` is an identifier (`Mac14,2`), not a marketing name. `internal/airplay/device/macmodel.go` maps 144 identifiers to the laptop, mini, studio, or desktop form (`MacFormFor`), with a prefix fallback for unknown Macs; `MacModelName` keeps the marketing name for a subtitle. The filled glyph follows the form.
- Transient pairing (`Flags=0x10`) is rejected with TLV error 3. It pairs with HAP pair-setup method 0 keyed by the receiver password: M1 without Flags, M3 with the password as the SRP secret, M5/M6, then pair-verify (protocol.md §2.3).
- The app prompts for the password on first connect with a masked dialog, saves it per receiver in the OS secret store (DPAPI on Windows, the Keychain-backed store on macOS), and reconnects; the receiver's row on the settings 接收器 page can change or clear it. A receiver that needs a password and has none stored never starts a session.
- The AP2 session SETUP answers 401 with a Digest challenge; the sender replays with RFC 2069, username `AirPlay` (protocol.md §4).
- `shk` is the Events-Write key (protocol.md §2.5).
- **PTP required** (feature bit 41, or an unparsed features value, fail closed); the same follower serves it, its clock likewise boot-relative.
- Latency: `latencyMin 11025`, `latencyMax 88200`, plus a 66150-sample scheduling latency.
- **Now Playing metadata.** While streaming, the sender's DMAP `mlit` and the follow-up image `SET_PARAMETER` reach its Now Playing UI. The pushed SMTC cover was confirmed on screen on 2026-11-07 (MacBook Air, `Mac14,2`).
- **The local receiver is not a target.** The receiver advertised by the machine running saundo is marked `Local` by discovery. The receiver list keeps it in the hidden group with a 本机 chip and no enable switch or expander, the flyout never lists it, the engine refuses a connect before pairing, and the sender stops a connection whose socket local and peer addresses match, which covers a manual row to this host. On 2026-11-10 the sender ran on the same MacBook Air (`Mac14,2`, `192.168.31.200`, deviceid `02:8F:B8:25:3A:B2`); HAP pairing, pair-verify, the encrypted control channel, and `GET /info` succeeded, the AP2 session SETUP returned 401 with the Digest challenge, and the authenticated replay returned 400. The same receiver completed the replay and reached streaming from another machine on 2026-11-01, so the Mac profile is unchanged; the receiver refuses a session from its own host. A local target would also share one audio path and loop. Evidence: [verification.md](verification.md), 2026-11-10.

## Apple TV (on-screen PIN)

- `POST /pair-pin-start` with `X-Apple-HKP: 3` makes the TV display a 4-digit code; the app opens its 配对码 dialog.
- M1–M6 with the PIN, then pair-verify; a reconnect skips the dialog and runs pair-verify from stored credentials.
- NTP timing; no PTP requirement known.
- Model identifiers: `AppleTV1,1` → Apple TV (1st gen), `AppleTV2,1` → 2nd gen, `AppleTV3,1` and `AppleTV3,2` → 3rd gen, `AppleTV5,3` → Apple TV HD, `AppleTV6,2` → Apple TV 4K (1st gen), `AppleTV11,1` → 4K (2nd gen), `AppleTV14,1` → 4K (3rd gen), and `AppleTV18,1` → 4K (4th gen). `device.AppleTVModelName` maps the nine; an unknown identifier falls back to the Apple TV family. Source: EveryMac's All Apple TV Models table, reviewed 2026-11-21. A set that advertises an Apple TV identifier is named by the advertised identifier, not by its physical product.
- **Live verification pending** — the remaining definition-of-done gap. The pairing and control-channel path is covered by the fake receiver and by the C++ blueprint's shipped product.

## FairPlay TVs (`AppleTV3,x`) — unsupported

Tested on a Redmi TV, 2026-11-01.

- Advertises `AppleTV3,2` over `_raop` and `_airplay`, `et=0,3,5`, and a working `/fp-setup`; the iPhone Music app plays to it. The escaped mDNS name decodes to UTF-8 (`REDMI 显示器 …`).
- A third-party sender cannot play: AP1 `SETUP` returns 400, the AP2 session `SETUP` returns 500, and the stream-only AP2 `SETUP` accepts but produces no sound with ALAC, PCM, encrypted, or plaintext audio. The audio path requires Apple FairPlay.
- Discovery maps `AppleTV3,x` to `AuthLegacyPin` and the sender fails fast with a FairPlay message instead of starting a silent session.

## AirPlay 1 (`_raop`-only) — fallback, not a target

- A receiver advertising only `_raop` without HAP bits stays on the plaintext AirPlay 1 path: RECORD starts the stream, the 25 s probe keeps it alive, and the ring-empty state pushes continuous silence (no suspend).
- AP1 sessions are deliberately excluded from the silence-suspend behavior (protocol.md §6).

## Manual receivers (no mDNS)

- Added on the settings 接收器 page with a name, one of three types, and a
  bare IP or hostname. The port defaults to 5000 for AirPort Express and
  AirPlay 1 and 7000 for AirPlay 2. The row keys by `m:` plus 16 hex
  characters; editing keeps the key and updates the fields.
- There is no advertisement, so there are no feature bits. The row gets a
  synthetic model (AirPlay 2, AirPort Express, or AirPlay 1), which never
  starts with `AudioAccessory` or `Mac`; a manual row therefore always runs
  NTP. A receiver that requires PTP
  (HomePod software 27, macOS) must be discovered; the finalized add dialog
  has no PTP control.
- The declared type chooses the pairing path: AirPort Express uses
  auth-setup, AirPlay 2 uses HAP transient pairing or HAP password pairing
  when a password is stored, and AirPlay 1 uses the plaintext path or
  digest password authentication.
- A manual AirPlay 2 row with a password has no model, so it uses the
  generic HAP key and latency profile, which is the HomePod rule. A Mac with
  Require Password must be discovered so its `Mac` model selects the Mac
  profile.
- The password is stored in the OS secret store under the `password:m:<key>` namespace,
  never in `settings.json` or the log. An unreadable stored password is
  treated as absent: the engine prompts again instead of attempting the
  permissive path.
- A manual row is always attemptable (`Online` true), even when the
  receiver is powered off; a failed dial surfaces as a session error and
  falls into the reconnect policy.

## AirPort (auth-setup) — untested path

- `am=AirPort*` in the TXT record maps to the auth-setup path (`AuthSetup`). No AirPort hardware has been tested; treat the path as scaffolding until one is.
