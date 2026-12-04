<!-- reviewed-through: 2026-11-25 -->

# saundo Architecture and Technology Selection

This page carries the stable design layer: goals, technology decisions, the system shape, design rationale, and risks. The wire-level protocol lives in [protocol.md](protocol.md), receiver profiles in [devices.md](devices.md), the code map and platform seams in [implementation.md](implementation.md) and [platforms.md](platforms.md), the UI design language in [ui.md](ui.md), and verification evidence in [verification.md](verification.md).

## 0. Goals and scope

Build a desktop application for Windows and macOS that streams the system audio over AirPlay 2 in real time to HomePod, HomePod mini, Apple TV, and macOS AirPlay receivers.

Constraints:

- Pure Go, single process, single binary.
- AirPlay audio only. No AirPlay video, no FairPlay.
- Distributed under GPL-3.0-only. Apache-2.0, MIT, and GPL reference code may be read and ported, including the AirFlash Rust engine.
- Correctness and verifiability over speed.
- mygo native UI. WASAPI loopback on Windows and a Core Audio process tap on macOS; the seams are in [platforms.md](platforms.md).

Not targets:

- Screen mirroring and video.
- FairPlay audio. Apple TV 3-class receivers fail fast at discovery; see [devices.md](devices.md).

Multi-room stereo pairs, application-level capture on macOS, and an AirPlay 1 fallback are implemented; they are documented where they belong, not here.

## 1. Decision

| Layer | Choice | License | Notes |
|---|---|---|---|
| Language | Go 1.27+ | BSD-3-Clause | Pure Go, `CGO_ENABLED=0` |
| UI | mygo native UI | MIT | Native rendering, tray, windows, installer and dmg |
| Primary reference | airplay2-sender-cpp | Apache-2.0 | About 7k lines, sans-i/o, verified against Apple TV, HomePod, and macOS in its shipping product |
| Secondary reference | pyatv | MIT | RAOP transport semantics, HAP pairing, test vectors |
| Code reference | AirFlash Rust engine | GPLv3+ | WASAPI capture, PTP, HomePod OS 27, HAP/RTP/session; ported under the GPLv3 option |
| Crypto | Go standard library + x/crypto | BSD-3-Clause | SHA-512, HMAC, HKDF, ChaCha20-Poly1305, X25519, Ed25519 |
| SRP | In-house | Standard library | SRP-6a 3072-bit, SHA-512, client side |
| TLV8 | In-house | Standard library | HAP pairing, 255-byte fragmentation |
| bplist | In-house | Standard library | Only the types used by AirPlay SETUP |
| Audio codec | In-house uncompressed ALAC | Standard library | No full ALAC encoder needed |
| Discovery | hashicorp/mdns | MIT | Actively maintained; multicast browse plus `miekg/dns` directed queries over the ARP table |
| Capture | In-house WASAPI and Core Audio bindings | Standard library | WASAPI loopback on Windows; Core Audio process tap on macOS. Reference AirFlash `wasapi.rs` and mygo's WASAPI output |
| Timing | NTP + PTP follower | Standard library | NTP for Apple TV; PTP follower for HomePod software 27 and macOS, which keep their own grandmaster; the sender is PTP master for stereo pairs |
| Credentials | DPAPI on Windows, Keychain on macOS | OS API | DPAPI through syscall; Keychain through purego |

Rejected:

- No AirFlash Rust engine as a runtime sidecar. Pure Go rewrite, but its Rust code may be ported as an implementation reference.
- No C#/WPF, no Electron/Tauri.
- No stale Go libraries such as go-wca or zeroconf on the critical path.
- No pyatv PCM path. Modern receivers require ALAC.

## 2. Reference split

Clone the reference repositories outside this repository and do not commit them:

```bash
git clone --depth 1 https://github.com/akustikrausch/airplay2-sender-cpp
git clone --depth 1 https://github.com/postlund/pyatv
git clone --depth 1 https://github.com/Ding-Kyoma/AirFlash
```

### airplay2-sender-cpp, primary blueprint

Apache-2.0, last commit 2026-09-05. It is the closest implementation to the goal. About 7k lines, roughly 3k core and 1.9k tests. It is a sans-i/o state machine that owns no socket, timer, or thread; it talks to the host through the six-method `RaopIo` interface. This maps well to Go.

Port map:

| C++ | Content | Go target |
|---|---|---|
| `src/airplay_crypto.cpp` | SRP-6a, TLV8, bplist, ChaCha20-Poly1305, HKDF, X25519, Ed25519, digest auth | `internal/airplay/crypto` |
| `src/raop_sender.cpp` | Pairing, encrypted control channel, event channel, AP2 SETUP, ALAC, pacing, retransmit | `internal/airplay/sender` |
| `src/raop_io.h` | Six-method I/O interface | `internal/airplay/io` |
| `src/raop_loop.cpp` | poll/WSAPoll host | `internal/airplay/io` (package `raopio`), rewritten with Go net |
| `src/ring_buffer.h` | Single-producer single-consumer ring buffer | `internal/audio/ring` |
| `src/raop_creds.h` | Credential JSON | `internal/airplay/creds` |
| `test/core_tests.cpp` | In-process fake receiver covering both handshakes and encrypted audio | Go tests in `internal/airplay/sender` |

It reports verification of:

- Apple TV 4K PIN pairing and the encrypted control channel.
- HomePod and macOS transient pairing.
- Realtime streams must use ALAC; receivers ignore `ct` and `audioFormat`.

The standalone build's real-hardware pass is still listed on its roadmap. The same sender code ships in a real product.

### pyatv, secondary blueprint

MIT, last commit 2026-06-19. `raop/protocols/airplayv2.py` is the AirPlay 2 audio sender reference, including HAP pair-verify, encrypted RTSP, the `shk` audio key, ChaCha20 with an 8-byte nonce, feedback, and the NTP timing server. The C++ implementation also credits pyatv as the RAOP transport source. Use pyatv to cross-check fields and flow.

Note: pyatv uses PCM (`ct=1`); the C++ blueprint uses ALAC (`ct=2`). Modern receivers require ALAC.

### AirFlash, code reference

GPLv3+ (dual-licensed with a commercial option), last commit 2026-10-29. It uses PTP and PCM/ALAC and supports HomePod OS 27, stereo pairs, EQ, and WASAPI application capture. saundo uses the GPLv3 option, so the combined work is distributed under GPL-3.0-only. The AirFlash Rust engine is a code reference; port `wasapi.rs`, `clock.rs`, `session.rs`, `transport.rs`, `auth.rs`, `rtsp.rs`, `rtp.rs`, `credentials.rs`, `buffered.rs`, `profile.rs`, `receiver_capabilities.rs`, `main.rs`, and related modules as needed. Record the source in the file header and in NOTICE. The Go implementation still follows its own package structure.

### Unused references

- goplay2, Apache-2.0, unmaintained since 2023. It is a receiver with a PulseAudio/portaudio stack; useful only for the receiver perspective.
- UxPlay, GPLv3, receiver, not relevant to a sender.
- airplay2-rs, GPLv3, alpha, useful as a behavior reference; the primary code references remain C++ and AirFlash.

## 3. System architecture

```
┌─────────────────────────────────────────────────────────────┐
│                     mygo native UI / Tray                    │
│  device list  pairing PIN  volume  settings window  diag     │
└──────────────────────────┬──────────────────────────────────┘
                           │ method calls / events
┌──────────────────────────▼──────────────────────────────────┐
│                     Session Controller                      │
│  Idle → Connecting → Pairing → Handshake → Streaming        │
└───────┬───────────────┬───────────────────┬─────────────────┘
        │               │                   │
┌───────▼──────┐ ┌──────▼───────┐ ┌─────────▼───────────────┐
│ Discovery    │ │ Pairing      │ │ Sender                  │
│ mDNS browse  │ │ HAP SRP      │ │ RTSP control            │
│ TXT /info    │ │ pair-verify  │ │ AP2 SETUP / event       │
└──────────────┘ └──────────────┘ │ ALAC RTP / pacing       │
                                  └─────────┬───────────────┘
                                            │
┌───────────────┐   ┌──────────────┐  ┌─────▼──────────────┐
│ Capture       │──▶│ Resample     │─▶│ Ring Buffer        │
│ WASAPI        │   │ 48k → 44.1k  │  │ 352 frames/packet  │
│ loopback      │   │ s16le stereo │  └─────┬──────────────┘
└───────────────┘   └──────────────┘        │
                                    ┌────────▼────────┐
                                    │ AirPlay receiver│
                                    │ HomePod / ATV   │
                                    └─────────────────┘

Cross-cutting: Settings (JSON), Receiver registry (JSON), Credentials (OS secret store), Diagnostics (logs and metrics)
```

The diagram shows the Windows leaves. macOS replaces WASAPI with the Core Audio process tap, DPAPI with the Keychain, and the NSIS installer with a dmg; the sender, engine, and UI above the seams are the same.

There are four primary concurrency roles:

- The mygo UI main thread.
- The engine goroutine, which owns session lifecycle, timers, the settings merge, and snapshot publishing, and drives the sans-i/o sender through
  `NextDeadline`, `Tick`, and `HandleEvent`.
- The host I/O goroutines: `internal/airplay/io`'s `Host` reads the protocol
  sockets, `internal/airplay/ptp` runs its own loop, and a cohort adds one
  forwarder per member.
- The capture goroutine, which owns WASAPI capture and ring-buffer writes.

The engine also runs a mute worker and a level-analysis worker, both fed by bounded queues so the audio thread never blocks on them.

They interact through bounded queues and command channels. No mutable state is shared.

## 4. Protocol

The wire-level protocol — discovery and auth selection, pairing, the encrypted control channel, the AP2 session, the event channel, RTP streaming, timing, and the stereo session topology — lives in [protocol.md](protocol.md), with per-receiver profiles in [devices.md](devices.md). This page used to carry a summary of it alongside implementation notes; the two copies drifted, so the wire detail now has exactly one home.

## 5. Key design decisions

**Port the sans-i/o structure.** Define the six `RaopIo` methods as Go interfaces: TCP connect/send/close and UDP bind/send/close. The sender does not hold sockets directly; the host pushes data back in. Tests can run the full handshake with a fake host and no network. The Go net host uses goroutines and channels.

**Single process, no sidecar.** Protocol, capture, and UI live in one process. One less IPC layer and simpler debugging.

**ALAC for AP2, raw PCM only for AP1.** Modern receivers require ALAC on the
realtime stream. Real audio is sent as uncompressed ALAC frames, not the
compression algorithm; the encoder is about 40 lines. One hand-built
compressed frame exists: a fully starved packet while the pacer is running
carries the compact silence frame (`alac.EncodeCompactSilence`, the rice
coder's zero-run case), so a capture hiccup does not send a full-size
silence frame. An idle source suspends the pacer instead. The plaintext AP1
fallback for `_raop`-only receivers sends big-endian int16 PCM, and AP1 is
not a target.

**Receiver family is separate from pairing method.** `device.Auth` selects the
pairing flow; `device.Family` selects the audio key, latency profile, and
request headers. A HomePod that gates AirPlay with a password still uses the
HomePod `shk` and configured latency; only a `Mac` model uses the
Events-Write key and the wide latency range. Discovery derives the family from
`model`/`am`; an unknown model is not guessed from the auth method.

**NTP by default, PTP for HomePod and macOS.** The C++ blueprint uses NTP and
was verified against HomePod and Apple TV, but a standalone HomePod on software
27 keeps its own PTP grandmaster and ignores an NTP-timed stream. A macOS
AirPlay receiver behaves the same way: it advertises feature bit 41, accepts an
NTP session SETUP, then silently ignores the stream SETUP. The Go port therefore
runs a PTP follower (ported from AirFlash's `clock.rs`) when the receiver's
model starts with `AudioAccessory` or `Mac` and it either advertises feature
bit 41 or reports no usable features value; that last case fails closed,
because an NTP-timed stream would be silently ignored.
The sender talks to it through a narrow `PTPClock` interface, so NTP stays the
path for Apple TV.

**One cohort, one start epoch.** A session is data: an immutable
`sessionPlan` of 1..N targets, where a target is one receiver, a native stereo
pair, or a user-created stereo combo. `buildPlan` derives the whole session
from the selected registry keys: target order, one member per sender,
per-member latency from the target's registry key, pair identity (`groupUUID`
and SETPEERS peers), auth material, the duplicate policy, and the one clock
role. A combo is not a native pair: it sends no group UUID and no SETPEERS
peers, gives each member one input side, and lets each member time against its
own grandmaster through the shared follower set. `cohortTransport` then applies
the plan at construction: one `raopio.Host`, `sender.Sender`, and capture ring
per member, one `StartGate` over every member, one merged event channel routed
by peer host, and one forwarder per member. The single-receiver session and the
stereo `groupTransport` are deleted, so one target and many take the same
path. The last arrival seals one epoch and the one trim covers the whole
capture fanout, so NTP and PTP members begin together. Connecting a target
while a session streams rebuilds the whole cohort from the new plan; the
already-playing rooms hear a gap, which the design accepts in exchange for one
gate and one epoch.

**Per-target volume and channel.** Volume and stereo side belong to the
target, not the session. The plan carries both: a stereo pair shares one
volume and is forced to stereo, while a single receiver may play its left or
right input into both outputs. The mix runs per packet in the sender after
resampling and before ALAC, so a live channel change reaches the next packet
without a rebuild; a volume change is a `SET_PARAMETER` on that target's
members. The per-device delay remains the sync control across device types: a
delay change still rebuilds the cohort, and the app's latency hold masks the
restart. The engine keeps the per-device delay data and its `UpdateReceiver`
delay path. The settings receiver row keeps the volume slider and the channel
segment; the per-device delay row was removed from settings at the user's
request; the flyout keeps the selected-target volume slider and the latency
switch.

**One PTP role family per session.** A session runs at most one of the two PTP
role families, because both bind UDP 319/320: a follower set for any number of
standalone PTP receivers, or the sender as grandmaster for every member of
every synchronized stereo pair. NTP receivers join either. `clockPlanFor` is
the only writer of the role, and the plan rejects a follower set beside a
master with a user-facing error before any socket opens. `ptp.Followers` opens
the socket pair once and demultiplexes replies by source IPv4 address; every
peer keeps its own grandmaster, offset, and readiness, and each member's stream
SETUP waits for that member's clock. The master serves any number of distinct
IPv4 peers.

Each standalone receiver maps the one shared RTP timeline onto its own clock,
so two HomePods align only as well as their two grandmasters. The live
two-HomePod run is the test that decides whether that is good enough; a shared
clock would be a different protocol question.

**No old Go libraries.** SRP, TLV8, bplist, ALAC, WASAPI, and Core Audio are implemented in-house or ported from C++/Rust. Only discovery uses hashicorp/mdns, for the multicast browse, plus miekg/dns for a directed query to the ARP neighbor table and remembered receiver addresses when multicast does not reach the machine. This avoids dependence on unmaintained go-wca and zeroconf.

**OS secret stores for credentials.** Long-term keys never touch disk in plaintext: DPAPI on Windows, the login Keychain on macOS, where a 32-byte master key encrypts the credential JSON with AES-256-GCM. Logs never contain PINs, long-term keys, or session keys.

**LAN threat model.** The local network is untrusted. mDNS and the directed discovery pass are unauthenticated: any host can advertise an existing `deviceid` at an address it controls, and saundo cannot tell that record from the receiver's own. Three rules contain the boundary. A remembered receiver with stored credentials is pinned to the endpoint it was paired with, and a different advertised address never redirects its session. The sender requires the receiver to prove possession of the stored long-term key before offering any stored key material; a failed proof fails the session. New profiles also enable `strictReceiverAuth` for the first pairing; an existing settings file keeps the value it wrote, so a user who wants the reference-compatible permissive behavior can turn the setting off. A receiver password is not re-offered through an automatic repair when a password-gated receiver rejects the stored pairing, because an RFC 2069 Digest response is offline-crackable. A deliberate address edit on a manual receiver clears the pin; otherwise re-pairing is the only way to move it.

**Minimal 200 OK.** Event-channel response headers are strictly minimal. This is a failure mode the C++ blueprint already hit.

**Connect adds a target; Disconnect ends the cohort.** A session holds 1..N
targets that all share one start epoch. `SelectedID` names the cohort's first
target; it seeds the flyout's selection memory and the tray's current-device
marker, and it is not a privilege: volume, channel, and delay belong to each
target's own key. `Snapshot.ActiveTargets` carries the cohort's keys in target
order and `Snapshot.Active` answers a row, and `ConnectedName` joins the target
names with ` + `. A Connect on a
streaming cohort adds the target and rebuilds every member from a new plan; a
Connect on an active key is a no-op. Validation and the plan run before
anything stops, so a rejected add publishes its error and leaves the live
cohort playing. One Disconnect ends every target. The wanted key set survives
a failed launch, so Retry on any active row retries the whole request, and
only Disconnect, a takeover, and shutdown clear it. `lastDeviceId` persists
only after the session reaches streaming — a failed attempt never becomes the
next auto-connect target.

**Capture discontinuities are not errors.** Loopback sets `DATA_DISCONTINUITY` when the render stream pauses, the device is reconfigured, or spuriously; capture ignores the flag, and a successful capture notification clears any stale error instead of leaving one on screen.

**Advertisements are the truth; memory caches and restores, never asserts.** Grouping (official stereo pairs, combo membership) reads from this session's advertisements only. The registry remembers user preferences and endpoint caches keyed by stable identity, so a powered-off receiver returns intact; it never asserts a relationship, so a remembered pair whose members advertise standalone is stale memory that changes nothing — a combo over those members is valid again the moment the pair stops advertising, and PruneStaleGroups clears the dead entry as cache hygiene. What is not advertising now does not exist for decisions; this is the same rule the online dot already follows (Seen, not Online). The failure this replaced: a remembered pair kept a combo Unavailable for the whole GroupGrace window after the pair was dissolved in the Home app, because memory out-argued reality. See [devices.md](devices.md).

## 6. Risks

**Event channel and keep-alive.** This is the most likely cause of "connected but silent." Response headers must be minimal, and every event must be decrypted and answered with 200. Cover it with the C++ blueprint and fake-receiver tests.

**Pairing path differences.** Apple TV uses PIN plus pair-verify; HomePod uses transient pairing by default; a password-protected receiver uses HAP password pairing. A password-protected Mac also answers the session SETUP with a Digest challenge. The model, not the pairing method, selects the audio key and latency profile. Use test vectors for each path; the profiles are in [devices.md](devices.md).

**ALAC frame format.** Receivers require ALAC; PCM produces silence. Follow the C++ bit layout and byte-compare with the fake receiver.

**WASAPI capture.** A pure-Go COM binding needs careful lifetime handling and default-device switching. Reference AirFlash's `wasapi.rs` and mygo's WASAPI output.

**Core Audio capture and macOS privacy.** The process tap needs TCC audio-capture consent keyed to the app bundle, and macOS 15+ drops mDNS, RTSP, and PTP until Local Network is allowed. A tap-only aggregate device refuses to start; the output device must be a sub-device and the clock master. The distribution is ad-hoc signed until a Developer ID exists, so a quarantined download needs the user's Open Anyway approval once per cdhash. The in-app updater installs the signed darwin manifest, and an update on an ad-hoc build can ask again for TCC and Keychain access. See [platforms.md](platforms.md).

**mDNS and firewall.** Windows Firewall, multiple NICs, and VPNs all affect discovery. The multicast browse is primary; when a receiver's multicast does not reach the PC, a directed query on UDP 5353 to addresses in the ARP neighbor table and the remembered receiver list still resolves it.

**A receiver on the sender's own host is never a target.** Discovery marks an advertisement whose address is one of this host's interface addresses as local. The receiver list keeps the row in the hidden group to show that it was seen, but the row cannot be enabled or expanded, the flyout never lists it, the engine refuses every connect to it, and the sender stops a connection whose local and peer addresses match. The sender and its own receiver share one audio path and would loop, and macOS refuses the AP2 session SETUP from the receiver's own host. See [devices.md](devices.md).

**HomePod OS differences.** Confirmed on real hardware on 2026-10-31: HomePod
software 27.2 accepts an NTP session SETUP and RECORD but silently ignores the
stream SETUP, so the sender timed out. With PTP negotiation, SETPEERS, and a
ready PTP follower it streams. The app selects PTP automatically for
`AudioAccessory` and `Mac` receivers that advertise feature bit 41.

**License.** saundo is distributed under GPL-3.0-only. The C++ blueprint is Apache-2.0 and pyatv is MIT; keep NOTICE and copyright headers when porting. AirFlash is dual-licensed under GPLv3+ or a commercial license; this project uses the GPLv3 option, which requires the combined work to be distributed under GPLv3.

## 7. Dependencies and licenses

| Dependency | License | Last commit | Usage |
|---|---|---|---|
| Go standard library | BSD-3-Clause | With Go | Foundation |
| golang.org/x/crypto | BSD-3-Clause | Active | ChaCha20-Poly1305, HKDF, Ed25519, X25519 |
| github.com/egoist/mygo | MIT | 2026-11 | UI, tray, packaging |
| github.com/hashicorp/mdns | MIT | 2026-10 | mDNS discovery |
| github.com/miekg/dns | BSD-3-Clause | Active | Directed DNS-SD queries |
| airplay2-sender-cpp | Apache-2.0 | 2026-09 | Primary reference; keep NOTICE when porting |
| pyatv | MIT | 2026-06 | Secondary reference; keep copyright notices when porting |
| AirFlash | GPLv3+ (or commercial) | 2026-10 | Code reference; ported under the GPLv3 option |
| Apple SF Symbols | Apple license, not GPL | n/a | Receiver glyph silhouettes in `internal/app/icons_sf_gen.go`, traced and shipped by owner decision; disclosed in NOTICE |

Do not introduce go-wca, zeroconf, or howett.net/plist. Implement or port the corresponding capability instead.

## 8. Reference links

- airplay2-sender-cpp: https://github.com/akustikrausch/airplay2-sender-cpp
- pyatv: https://github.com/postlund/pyatv
- AirFlash: https://github.com/Ding-Kyoma/AirFlash
- mygo: https://github.com/egoist/mygo
- mygo-cloudmusic: https://github.com/egoist/mygo-cloudmusic
- AirFlash PTP reference: https://github.com/owntone/libairptp
- hashicorp/mdns: https://github.com/hashicorp/mdns
- goplay2: https://github.com/openairplay/goplay2
- UxPlay: https://github.com/FDH2/UxPlay

