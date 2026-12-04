# AGENTS.md

Operating guide for coding agents. Read this file before changing code. All project documentation is written in English; README.zh-CN.md and CHANGELOG.zh-CN.md are the Chinese counterparts of README.md and CHANGELOG.md, kept in sync with them.

The mechanical rules live in gates, not here. `scripts/check-arch` owns the import seams, the sans-I/O shape (no goroutine, timer, socket, or process there), the channel and timer rules, the dependency allowlist, and the ban on cgo. `scripts/check-size` owns the line budget, `scripts/check-platforms` the OS imports, `scripts/check-docs` the references in these documents, `scripts/verify-map` the verify skill's facts, and `scripts/check-commits` the commit record. Each file's doc comment is the spec. `device.Features` and `creds.Secret` put two fail-closed rules in the type system. What follows is only what no gate can see.

## Project

saundo is an AirPlay 2 audio sender for Windows and macOS written in pure Go. It captures the system audio and streams it to HomePod, HomePod mini, Apple TV, and Mac receivers.

- Audio only. No video, screen mirroring, or FairPlay. A plaintext AP1 fallback exists for `_raop`-only receivers, but AP1 is not a target.
- Pure Go, single process, single binary. `CGO_ENABLED=0`, no WebView.
- GPL-3.0-only. See `LICENSE` and `NOTICE`.

## Architecture

- One engine event-loop goroutine drives the sender and owns session timers. PTP and capture run their own goroutines; the UI runs on mygo's main thread. Do not share mutable state; use bounded queues and command channels.
- The engine is UI-agnostic and there is no IPC or sidecar: the UI talks to an `Engine` interface and channels.
- The OS bindings are ours. WASAPI and Core Audio are hand-written, macOS Now Playing goes through the vendored MediaRemote adapter, and discovery uses `hashicorp/mdns`. A new direct dependency needs a deliberate allowlist entry.
- When a document conflicts with the reference implementation or a real device, follow the reference and the device, then update the document.

## Code standards

- A failed read, parse, or decode means "unknown", never "empty". Where a previous value exists, keep it.
- Gate decisions fail closed: unknown input never takes the permissive path.
- Every bug fix ships a test that fails without the fix. A test that already fails on the current tree is a bug; fix it at its cause.
- Test fixtures live in the owning package's `testdata/`.
- One commit, one goal. The body is the durable record for the next agent: `Checks:` what ran and what it printed, with any unrun check listed as not run; `Pinned-by:` the test that fails without the change; `Finding:` device findings; `Docs:` which document moved. `scripts/check-commits` enforces the subject area and the `Checks:` line.
- Never log a PIN, a long-term key, or a session key.
- Report what ran, what it printed, and what did not run.

## Workflow

- `mingw32-make check` is the milestone gate and `mingw32-make build` restarts the running app; run both after a code change. A compiling binary is not a completed feature. On macOS use `make`. The Makefile comments say what each target does; it needs Go's `bin` on PATH, and cmake for the Now Playing adapter.
- When real-device behavior differs, capture logs and packets first, then change code, and record the finding in `docs/verification.md` with the matching profile in `docs/devices.md` or `docs/protocol.md`, in the same commit.
- macOS signing takes `SAUNDO_MAC_SIGN_IDENTITY` or `-sign`; no certificate is committed.
- Ask only for genuine product decisions; proceed on reversible engineering work. Do not commit unless the user asks.

## Documents

UI copy is quoted here in English; the Chinese strings live in `cmd/saundo/locales/zh-CN.json`. `docs/architecture.md` holds decisions and risks, `docs/protocol.md` the wire protocol, `docs/devices.md` per-family behavior, `docs/implementation.md` the code map, `docs/ui.md` and `docs/ui-copy.md` the UI language and copy, `docs/platforms.md` the platform seams, `docs/releasing.md` the release run, and `docs/standby.md` idle standby. `docs/verification.md` is an append-only evidence log: add to it, do not read it whole.

This file grows only by graduation: when the same mistake costs a third fix, distill it into Code standards here.
