<!-- reviewed-through: 2026-12-04 -->

# UI copy standard

Scope: every string in `cmd/saundo/locales/en.json` and `cmd/saundo/locales/zh-CN.json`, plus any string built in code that reaches a surface. This page is the rulebook for writing and reviewing that copy. The catalogs are the source of truth. When code and this page disagree, code wins and this page is updated in the same commit. The forbidden synonyms for both locales live in `TestCatalogBannedTerms`; this page states the rules that list encodes.

## One entity, one name

| Concept | English | Not |
|---|---|---|
| AirPlay receiver | receiver | device, endpoint, current receiver |
| The tray panel (the flyout) | tray panel | panel alone, control panel, control center |
| Playback | play | stream, push |
| Capture | capture | recording |
| The media card | media card | no short form |
| Ambient light | ambient light | top display light as the feature name |
| The light's target | top display | screen |
| A target's volume | volume | volume size, output volume |
| A target's stereo side | channel | left channel, right channel, or stereo as the receiver row's word; the channel segment and the combo layout use the short left and right |
| A receiver on the machine running saundo | local | this device, this Mac as the chip |

The receiver is the product concept. The flyout section head and the settings page use the same word. A Windows audio endpoint is named system audio, never receiver or device. A receiver on this machine is never a target. `Local` as a receiver label appears only on its row; the mute-local copy uses `local output` for the computer's audio output.

The ambient light is turned off with `Turn off ambient light` and on with `Turn on ambient light`. Do not name the act of switching it off any other way.

The tray menu's receiver rows keep the flyout's Offline status. The session action row uses `Cancel connection`, `Disconnect`, and `Retry connection`. The ambient submenu uses `Turn off ambient light` or `Turn on ambient light`, `Cover`, and the template names. The choices are disabled while the light is off; `Turn on ambient light` turns it on first. While lit, the current choice is disabled, greyed, and its label ends in a single-color check; while off, the stored choice carries `Last used`.

## Latency and stability

| Concept | English | Not |
|---|---|---|
| The sender buffer the user chooses | latency mode | scheduling buffer, buffering delay |
| Session audio stability | stability | dropped samples, dropped frames |
| Where the latency mode is changed | `Adjust on Audio` | — |

The connection page shows no latency value; the latency mode lives on Audio and the flyout's playback head carries the effective value. The receiver's own processing time is measured for diagnostics and has no surface.

## Per-device controls

A target is one receiver, one native stereo pair, or one user-created stereo combo. Volume and channel belong to the target. The settings receiver row keeps the volume slider and the channel segment; the per-device delay row was removed from settings at the user's request. In the flyout, each session member's row carries its own volume slider under the name; a single receiver also carries an icon-only channel button before the name, and a stereo target draws no channel control at all, because its members play one side each. The row's second line yields while the device is a member. A row the engine is joining or reopening is plain and its second line reads `Connecting…` while joining and `Reconnecting…` while an automatic retry reopens it. The joining row's `Cancel` removes just that target; a member's `Disconnect` removes only that row's target; the device section head's `Disconnect all` ends the whole session. The slider's label names its target: `Volume · HomePods`. The channel button has no visible text: its tooltip and accessible name read `Channel: {current} · Click for {next}`. The button's solid side is the current side. The speaker glyph is a button with no visible label; its tooltip and accessible name read `Mute {device}`, or `Unmute {device}` at zero volume.

On the settings receiver page, every target's glyph carries a green dot at its bottom-right, single receiver, stereo group, or combo, and only when discovery has seen it; a manual address is attemptable without ever being seen, so it carries no dot until then. A stereo target also shows its member count after the name: `2/2` in a pill with no dot glyph, green when every member is online and red when one is down, with the accessible name `2 online` or `1 offline`. A password gate is a chip after the name: a lock with `Password required` when none is saved (accent), a key with `Password saved` (neutral), an exclamation mark with `Password incorrect` (red; it clears on the next attempt or a success). `PIN pairing` uses the key, `Authentication required` and `Not supported` use the alert glyph. A stereo row carries no `Stereo` chip (the section head labels it); its glyph keeps the online dot and the count chip carries how many members are up. The second line carries the detail: address · channel · model · system version, e.g. `192.168.31.200:7000 · Stereo · MacBook Air (M2, 2022)`; the channel word is `Stereo`, `Left`, or `Right`. A known HomePod, Apple TV, or Mac identifier shows its marketing name (HomePod mini, HomePod (2nd gen), HomePod mini 2, Apple TV 4K (3rd gen), MacBook Air (M2, 2022)); an unknown identifier falls back to the family. A stereo group starts at the model and lists both member addresses, with no channel word (`HomePod mini · 192.168.31.46:7000 · 192.168.31.164:7000`); the count chip and the glyph already say it is a stereo target. A combo lists its members in playback order joined with ` · ` and repeats neither the address nor the title. Volume and the AirPlay version stay off this line.

The receivers page's `Model details` card below the sections controls the parenthetical part of the model label on both the settings page and the flyout. Its row reads `Model details` over `Off hides the parenthetical part of the model name`; the switch's accessible name is `Show model details`. With it off, the model name keeps its base form (MacBook Air (M2, 2022) becomes MacBook Air, Apple TV 4K (1st gen) becomes Apple TV 4K, HomePod (2nd gen) becomes HomePod); an unknown identifier still falls back to the family.

The flyout row keeps the name and the same status chip; its second line is the channel, model, and system version without the address (`MacBook Air (M2, 2022) · 15.2` for a single; a stereo group starts at the model, since its glyph and chip carry stereo), a joining or reopening row's `Connecting…` or `Reconnecting…`, or a combo's members joined with ` · `. The combo tag stays on the flyout row because the flyout has no section head, and both surfaces keep the dot at the glyph's bottom-right. Both wait for a live sighting, so an unseen manual address shows none.

The channel choices are `Stereo`, `Left`, and `Right`. Left or right copies that input channel into both outputs. The settings row hints this with `Left or right copies that channel to both outputs`; as a row hint it carries no terminal punctuation. A stereo pair always plays stereo: its settings row shows a disabled `Stereo`, never `Left` or `Right`.

A stereo combo reads `Stereo combos` as its section label and the same word as its row chip (`Stereo combo`, singular), and names itself `{left} + {right}` from its two members. When a member joins an official stereo pair, the pair wins and the combo is marked `Unavailable`; its second line reads `A member now belongs to a stereo pair`. The combo stays on the receivers page as configuration, its expanded body keeps only the layout, and `Unlink` moves into the edit dialog, while the flyout and tray list only connectable targets, so the combo is absent there; a member that is online on its own returns as an ordinary receiver row. The create entry reads `Create stereo combo` with the hint `One receiver per channel`; the dialog commits as `Create`. Each side excludes the receiver the other side holds, so the same receiver cannot be chosen twice. The layout row reads `Channel layout` and the swap action `Swap left and right`. Editing reads `Edit` on the expanded row and opens `Edit stereo combo`, its subtitle `Change the combo's name or the receiver on each side.` `Unlink` sits at that dialog's footer left; it opens the confirm dialog `Unlink stereo combo`, which states `{name} splits back into two standalone receivers.` and the hint `The combo volume stops applying; each receiver keeps its own settings.` An offline member warns `{name} is offline, so the combo cannot start`. The engine's refusal reads `These receivers cannot form a stereo combo.`

A multi-target session names itself as `{name} + {name}` where the engine publishes one name (`ConnectedName`); the settings sidebar instead names it `{name} and {n} more`, the first member plus a count, because a joined name overflows the 190-DIP sidebar, and the joined form rides that row's tooltip. The connection page's `Connected devices` card lists every target and its own state; the `This connection` card reports the measured session health.

A member that leaves while the rest continue reads `{name} disconnected; the other devices keep playing`; a join in progress reads `Adding {name}; the other devices pause briefly`. The notice's dismiss action is `Dismiss`, and its only other action is `Retry` on the loss.

A refused saved password reads `The receiver did not accept the password for {device}.` The masked password dialog that opens is the same one used on first connect; the error explains why it reopened.

The connection page names its two sections `Connected devices` and `This connection`, in the group-label style above the card. A device row's state reuses `Streaming`, `Connecting…`, `Reconnecting…`, and `Connection failed`. A device dropped while the rest continue appears as `{name} disconnected` with `Reconnect`. The measured card reads `Connected for`, `Stability` with `last 60 s · {drops} dropped · {underruns} underruns`, `Network retransmit`, and `Reconnects`. Stability and both counters read the trailing 60 seconds, so a blip while another device joins stops reading as `Stuttering` once it ages out; a healthy device's counters stay hidden, and a notable one reads `{pct}% retransmitted` and `{n} underruns`, the underrun count over that same window.

## One state, one phrase

| State | Long form | Short form |
|---|---|---|
| Connecting | `Connecting…` | `Connecting` |
| Reconnecting | `Reconnecting…` | `Connecting` |
| Pairing | `Pairing…` | — |
| Streaming | `Streaming to {name}` | `Streaming` |
| Standby | `Standby · wakes when sound plays` | `Standby` |
| Connected | `Connected` | `Connected` |
| Disconnected | `Not connected` | `Not connected` |
| Failed | `Connection failed` | `Connection failed` |
| Taken over | `Taken over by another device` | `Taken over by another device` |
| Update available | `Version {version} is available` | `{version} available` |
| Update downloading | `Downloading {version}` | `Downloading {percent}%` |
| Update ready | `{version} is ready` | `Update ready` |
| Update installing | `Restart to finish installing.` | — |

The long form goes in the footer, the sidebar, and a status line. The short form goes in a chip. Never invent a third wording for the same state.

The takeover state keeps the error phase. Its active-row action is `Reconnect`.

## Tone

The interface speaks to the person using it, not about how it is built.

- Do not mention reference implementations, backoff schedules, pairing proofs, signatures, or handshakes. Say what the user experiences.
- A subtitle adds a fact. It never restates its title.
- A dialog subtitle names the fields or the effect. It never repeats the row hint that opened it.
- An action names its object. `Check for updates` is an action. `Check now` is a fragment.
- Use `Set` for a first-time value and `Change` for an existing one. Use `Enable` and `Close` for switches. Do not use `Open` for a switch.

## Units and format

- Latency uses one formatter, `settings.LatencyText`. Below 1000 ms it prints `700 ms`. At or above 1000 ms a whole number of seconds prints without a decimal, `2 s`; any other value prints one decimal, `1.5 s`. Slider scale endpoints follow the same rule.
- Media clocks use `formatClock`: whole seconds as `m:ss` (elapsed) and a literal `-m:ss` prefix for remaining, never a negative time. A position advances from the payload's playback timestamp and is capped when that stamp is stale, so the two clocks cannot bounce between `0:00` and `-0:01` at the start of a track.
- Volume prints as an integer percent.
- Sample rates print as `44.1 kHz` or `48 kHz`.
- The Chinese catalog uses full-width punctuation and ends prose with the full-width period: page descriptions, card body text, notes, dialog copy, status lines, and empty states. A settings-row subtitle, a link description, and a chip label carry no terminal punctuation. English labels and menu items use sentence case, except product names.
- The ellipsis is the single character `…`, with no space before it.
- An IP address, a port, and a version number use their own digits and units. Do not localize them.

## Allowed technical terms

`ALAC`, `AirPlay`, `AirPlay 1`, `AirPlay 2`, `PTP`, `NTP`, `mDNS`, `DSP/DAC`, `IP`, `PIN`, `Windows`, `HomePod`, `Mac`.

Every other protocol or implementation term needs a plain-language replacement before it reaches a surface. `auth-setup`, `handshake`, `pairing proof`, and `backoff` are not allowed.

## Redundancy

- The row hint and the dialog subtitle explain different things. The row says why the feature exists. The dialog says what to fill in.
- A status line and its card title do not repeat the same sentence.
- A chip may shorten a state. It may not rename it.

## Notes

- A caveat about something outside the card sits under the card with an info glyph. It names the control or setting it concerns.
- An interaction hint or a description stays inside the card as plain secondary text, without the glyph.

## Review gates

- `TestCatalogHasNoDeadKeys` fails when a catalog key has no caller.
- `TestCatalogBannedTerms` fails when copy contains a banned synonym or an implementation term, in either locale.
- `TestPerDeviceControlCopyBudgets` keeps the new labels within their one-line budgets.
- `TestLatencyText` pins the unit rule.

A new UI string lands with its key, both languages, the surface that shows it, and the gate that covers its rule. Deleting a surface deletes its keys in the same change.
