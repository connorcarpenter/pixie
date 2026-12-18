# pixie implementation plan

Status: draft, revision 1. Implements `_AGENTS/SPEC.md` (revision 6).
Section references (§) are to the spec.

## 0. Ground rules

- **Branch**: `connor/pixie-additions`, remote `fork`
  (github.com/connorcarpenter/pixie). One commit per step (or several for
  large steps), pushed after each step.
- **Green at every step**: `go build ./...`, `go vet ./...`,
  `go test ./...` and (from step 3) `go test ./internal/archtest` pass
  before each commit. No step leaves dead code paths "to be wired later"
  unless the step says so.
- **Moves before rewrites**: a package is first moved (imports updated,
  tests unchanged), then changed in a later commit, so `git log --follow`
  and review stay readable.
- **Tests are moved, not dropped** (§10). If a test is rewritten because
  its behaviour moved layers, the commit message names the old and new
  test.
- **The real clock** (10.4.102.30, `awtrix_0e3e64`) is showing Nina's
  message (`message` app, `--only`, heart icon, rainbow,
  TwinklingStars). Before any hardware check, snapshot `/api/settings`,
  `/api/loop`, `/pixie.json`, `/dev.json` (may be 404) and the file list
  of `/ICONS` into `/tmp/pixie-hw/<check>/before/`. After the check,
  restore anything changed, compare with the snapshot, and confirm the
  clock shows `message` again (`/api/stats` `app`). Hardware checks never
  delete the `message` app or its icon.
- **Checks that need someone to press buttons** (H4 press part, H6) are
  done with the user. If the user is unavailable, the code ships with the
  conservative choice named in the step, and the check stays listed as
  open in the spec's §1.2.
- **Recording results**: each hardware check's result is written into
  the spec's §1.2 table (as a new fact or an update) in the same commit as
  the code that depends on it.

## 1. Module rename

1. Change `go.mod` to `module github.com/connorcarpenter/pixie`; rewrite
   all imports (`gofmt -r` is not enough for import paths; use
   `go mod edit -module` plus `sed` on `.go` files, then `goimports`-free
   `gofmt -l` check).
2. README: install line becomes
   `go install github.com/connorcarpenter/pixie/cmd/pixie@latest`; add a
   line saying this is a fork of bencornia/pixie.
3. Done when: build, vet, tests pass; `grep -r bencornia/pixie --include=*.go`
   is empty.

## 2. Pure core: move existing pure code

Moves only; behaviour unchanged.

1. `internal/scene` → split:
   - `internal/core/frame`: the frame type and drawing used by scenes
     (from `scene.go`, `art.go`), plus `Bitmap() []uint32`.
   - `internal/core/font`: `font.go`.
   - `internal/core/gifcodec`: `gif.go` and `heart.go`'s GIF encoding.
   - `internal/core/scene`: the Christmas scenes.
   Tests follow their code (`scene_test.go` split by what it tests;
   `heart_test.go` to gifcodec).
2. `internal/tz` → `internal/core/tz`.
3. `internal/health` → `internal/core/health` (its pure parts; any IO in
   it moves to `internal/usecase/health` in step 9).
4. `internal/preview` stays where it is until step 14 (emulator).
5. Done when: all tests pass under the new paths; no package outside
   `cmd/` still imports `internal/scene`.

## 3. archtest

1. `internal/archtest/archtest_test.go`: walks `internal/` with
   `go/parser`, builds per-file import maps (resolving aliases and dot
   imports), and checks:
   - the import allowlists of §3.1 per package tree;
   - the closed lockstep-safe set (§3.1) for `core/{frame,font,sprite,
     input,appkit,prng,rtttl}` and `apps/...`;
   - banned calls (§3.1) via selector expressions on the resolved
     package name, plus dot-imported bare identifiers;
   - in the lockstep set and apps: no `float32`/`float64` identifiers, no
     float literals, no `strconv.ParseFloat`/`FormatFloat`;
   - in apps: no `go`, `select`, `chan`.
   Test files are skipped. Each violation is reported as `file:line: rule`.
2. archtest has its own tests: a `testdata/` tree of tiny violating
   packages, each rule must fire exactly where expected, and a clean
   package passes.
3. Packages that don't exist yet are fine (rules apply by path prefix).
4. Current tree: existing packages outside the layout (`internal/device`,
   `internal/doctor`, `internal/flash`, `internal/cli`, `internal/preview`)
   are on a temporary **legacy list** in the test, which shrinks as steps
   land and must be empty by step 16.
5. Done when: archtest passes on the tree and fails on each testdata case.

## 4. Lockstep-safe core primitives

1. `core/prng`: PCG32 (O'Neill's `pcg32` XSH-RR, 64-bit state, stream
   from seed), `Uint32`, `IntN` (Lemire, rejection), `New(seed uint64)`.
   Golden test: first 10 outputs for seeds 0, 1, 42 pinned.
2. `core/input`: `Button` (Left, Select, Right), `Edge{Button, Down bool}`,
   `Event` kinds (Press, Repeat, Tap, LongPress — §6.5) with `Button`.
3. `core/gesture`: the §6.5 state machine on int64 ms: `Feed`, `Fire`,
   `NextDeadline`, `Reset`. Constants: repeat delay and period, tap
   < 600 ms, long press 600 ms (§6.5). Table tests: tap, long press,
   repeat timing, interleaved buttons, release without press (ignored),
   `Reset` mid-press.
4. `core/sprite`: `Sprite{W, H, Frames []Image, DelaysMs []int}`,
   `.pix` parser (§5.6) with line-numbered errors. `Image` is a palette
   index grid or RGB grid with transparency, integer only.
   `core/gifcodec` gains `Encode(Sprite)` and `Decode(bytes) (Sprite)`.
   The heart moves to `assets/icons/heart.pix`; a test checks the
   GIF from `.pix` is frame-for-frame identical to today's `HeartIcon()`
   output, then `HeartIcon()` is deleted.
5. `core/rtttl`: parse (name, defaults, notes), validate, `DurationMs`.
   Tests from the RTTTL spec examples and edge cases (dotted, default
   octave, bpm bounds).
6. `core/frame` made lockstep-safe: integer-only colour helpers;
   anything needing floats (HSV rainbow) goes to `core/colorx` (not
   lockstep-safe).
7. Done when: all of the above under archtest's lockstep rules.

## 5. Typed AWTRIX protocol (§5.1)

1. `core/awtrix`:
   - `Settings` (typed fields used by pixie + `Extra map[string]json.RawMessage`,
     round-trip test proving unknown keys survive);
   - `Stats` parse (`temp` float/absent, `hum` absent; real clock capture
     in `testdata/stats.json`);
   - `CustomApp`, `Notification`, `DrawCmd` (closed sum type),
     `MarshalJSON` goldens;
   - `PoolCost(v)` and the caps (§5.1) with a golden for a full-frame
     `db` notification;
   - `Request{Method, Path, ContentType, Body}` builders for every
     endpoint pixie uses (custom, notify, dismiss, settings, stats, loop,
     switch, reboot, rtttl, edit upload/delete, file read);
   - `Manifest` (§5.2) and `RunFile` (§6.6) models, and pure decision
     functions: `DecideShow`, `DecideStop` (manifest + settings → new
     manifest + settings writes + reboot needed), `IsPixieCallback(url)`
     (uses `net/url`), `IconPath(app, gifBytes)` (§5.3, name rules).
   - App name validation (16 chars `[a-z0-9_-]`).
2. Port the e2b6cfd stop-semantics tests to pure tests of
   `DecideShow`/`DecideStop` (the old device tests stay until step 7).
3. Done when: core/awtrix has no IO and covers every request the old
   `device/awtrix.go` sends.

## 6. Ports

1. `internal/port`: `Clock`, `AppHost`, `ClockOpener`, `ClockInfo`
   (with `Zone`), `ClockStatus`, `AppSpec`, `NoteSpec`, `Style`,
   `DisplayFormat`, `Target`; `Display`, `Input`, `Sound`, `Sensors`,
   `Time`, `Log`, `Rand`, `RunHost`, `Discoverer`, `ConfigStore`,
   `Flasher`, `Hub`/`Session`. Doc comments say which spec section each
   serves.
2. `internal/port/porttest`: in-memory fakes for each (fake `Time` with
   `Advance(d)` that fires timers deterministically).
3. Done when: fakes have their own small tests (fake time ordering).

## 7. AWTRIX adapter

1. Move `internal/device/devicetest` → `internal/adapter/awtrixhttp/awtrixtest`
   and extend (§5.8): `/api/notify` (+dismiss), `/api/loop`, `/api/rtttl`,
   `/dev.json` (404 when absent), file read/write/delete, BLOCKN in
   settings, per-request delay, request log, 500 for oversize notify.
2. `adapter/awtrixhttp`: `Clock`/`AppHost` over `core/awtrix`, with
   ShowApp (hash-named icons, no reboot unless a built-in toggle changes,
   legacy icon deletion), StopApp, ListApps, Notify. Distinguishes 404 from
   other errors when reading files.
3. Move the existing device tests to exercise the adapter through the
   fake (names kept); delete `internal/device/awtrix.go`.
4. **H3** (hash-named icons, no reboot): on the real clock, create a
   temporary app `pixiehw`, show it with icon A, then icon B under a new
   hash name, without reboot; observe; stop it. Record F13/H3 result. If
   it fails, keep the reboot in ShowApp when the icon changes and record
   that.
5. **H5** (pool cap): push notifications of increasing size (temporary,
   `duration: 2`), find the largest accepted; compare with `PoolCost`;
   adjust the caps to stay ≥ 20 % under the measured limit. Record in F2.
6. Done when: device tests pass against the adapter; H3, H5 recorded.

## 8. Stock adapter, discovery, config

1. `core/stock` (from `device/stock.go`'s pure parts) and
   `adapter/stockhttp` + `stocktest`; existing stock tests move.
2. `core/discovery`: FIND_AWTRIX request bytes, reply parse
   (`host` or `host:port`), /24 enumeration from given prefixes.
3. `adapter/discovery`: UDP 4211 bind, broadcast on every non-virtual
   IPv4 interface, 1 s collect; the /24 HTTP scan (moved from
   `device/discover.go`). Tests: loopback fake responder.
4. **H7**: broadcast FIND_AWTRIX from the laptop; record the reply in F12.
   If no reply, discovery step 2 is kept but documented as best-effort.
5. `adapter/config`: JSON at `os.UserConfigDir()/pixie/config.json`,
   `flock` on `config.json.lock`, atomic write. Tests in a temp dir,
   including two concurrent writers.
6. `usecase/clocks`: target resolution (§5.5 steps 1–3, `uid` check,
   default rules), list/forget/rename.
7. Done when: `internal/device` is empty and deleted.

## 9. Use cases for existing commands

1. `usecase/setup`, `usecase/demo`, `usecase/message`, `usecase/health`,
   `usecase/doctor`, `usecase/flash` — logic moved from `internal/cli`
   and `internal/doctor`/`internal/flash`; IO through ports
   (`adapter/esptool` for flashing, `adapter/sys` for doctor's probes).
2. `internal/cli` keeps only flag parsing, prompts, output, and wiring
   (composition root).
3. All `cli_test.go` and `cmd/pixie/main_test.go` tests keep passing
   unchanged except for import paths.
4. Done when: the legacy list in archtest contains only `internal/preview`.

## 10. New one-shot commands (§5.2, §5.6, §5.8)

1. Icon registry (`usecase/icons`): built-in `assets/icons/*.pix`
   (embedded), user dir overrides, path detection rules;
   `pixie icons list`, `pixie icons show <name>` (prints ASCII art until
   the emulator exists; switches to the emulator in step 14).
2. Christmas figure art → `.pix` assets; scene tests unchanged.
3. `pixie apps list|stop`; `demo stop`/`message stop` become aliases.
4. `pixie notify` (§5.8).
5. `pixie clocks`, `clocks forget`, `clocks rename`.
6. Run-file awareness for all AppHost commands (§6.6 Crash bullets):
   live run → refuse changes; leftover → one-line `--reset` hint.
7. README command table updated.
8. Done when: each command has CLI tests against the fake clock.

## 11. appkit and apps

1. `core/appkit`: `App`, `Msg` types, `Effect` types, `Info`
   (`New(seed, saved)`), `Registry` (§7.1).
2. `apps/snake` (§7.3) with: scripted play tests (eat, turn, queued turn,
   self-collision, win on a tiny board, pause), speed curve test,
   determinism tests (§7.4).
3. `apps/desktop` (§7.2) with Quit door icon; tests: wrap, launch effect,
   resumed state, entries list.
4. `apps/clockface` (§7.5): WallTime display, Select shows sensors 3 s.
5. `usecase/run/loopcore`: the app host logic independent of IO — app
   stack (Desktop → app → back), hint (§7.2), tick numbering, long-press
   back, Exit, Store → ConfigStore. Tests with fake time and scripted
   input.
6. Done when: apps pass archtest's lockstep rules and their tests.

## 12. Runtime: sender, listener, run use case

1. **H1** and **H2-sound** before writing the sender: on the real clock,
   push a temporary 8 fps animation as `stack:false` notifications
   (`wakeup:true`, 3 s duration) for 20 s; observe flicker/transition;
   measure fps on `/api/notify`; stop and time the return to `message`;
   play two overlapping `/api/rtttl` melodies to confirm the second
   waits or cuts (decides the 50 ms gap rule). Record F14/H1, F16. If H1
   fails, stop and update the spec (fallback in §6.2) before continuing.
2. `adapter/awtrixhttp` sender (§6.3): priorities, mailbox, sound
   serialisation with `core/rtttl` durations, sensors cadence, keepalive,
   timeouts, `FrameWaiting`/`FrameDone`, `Stop`. Tests with the fake
   clock's per-request delay: priority order, mailbox replacement,
   keepalive cadence, no status for keepalive, forced sensor read,
   timeout behaviour, stop cancels in-flight.
3. `adapter/buttons`: listener (§6.4): bind routed address, token path,
   source-IP check, 64-byte limit, 64-edge buffer with overflow reset,
   `/alive`. Tests: wrong token, wrong IP, oversize body, overflow,
   alive.
4. `adapter/awtrixhttp` `RunHost` (direct client).
5. `adapter/systime`, `adapter/rand` (crypto/rand).
6. **H4** and **H6** with the user: install a callback to the laptop
   (backup `/dev.json` first), reboot, have the user press each button
   (confirm `state=1` = press and the names), then stop the listener and
   have the user press again to measure the stall (also with firewalld
   blocking the port); BLOCKN on: user tries long/double Select and
   a 600–1000 ms hold; reboot and confirm BLOCKN persisted; restore
   everything. Record F5/F6/F7 results; choose install policy A or B
   (§6.4). Without the user: policy B (install and remove each session).
7. `usecase/run`: start sequence, restore, `--reset`, `--uninstall`,
   input check, liveness, the loop (§6.7) wired to loopcore. Tests with
   port fakes and fake time: happy path; each start step failing (restore
   undoes exactly what was done); start race read-back; leftover with
   phase running needs confirmation; no TTY → error; restore partial
   failure keeps the run file; second Ctrl+C; 5 s push failure exit;
   stall pause stops ticks but not input; TickEvery re-read.
8. `pixie run` CLI wiring.
9. Done when: all tests pass; `pixie run --emulator` is not yet
   available (step 14).

## 13. Real-clock run

1. With the user: `pixie run` on the real clock; play Snake to a death,
   use the Desktop, open the Clock face, Quit. Then `kill -9` a run and
   confirm the display recovers ≤ 3 s and `pixie run --reset` restores
   the buttons. Confirm Nina's `message` is showing afterwards.
2. Fix anything found; note results in the spec where they change facts.
3. Without the user: run the same session non-interactively with the
   input check skipped by a hidden test flag (`--no-input-check`, not in
   help) to verify display, restore and crash recovery; button behaviour
   stays open.

## 14. Emulator

1. `adapter/emulator` (§6.8): HTTP server on localhost, SSE frames,
   key → edges, Web Audio RTTTL, fixed sensors; implements Display,
   Input, Sound, Sensors, and a no-op RunHost.
2. Replace `internal/preview` with an emulator mode (GIF preview);
   preview tests move.
3. `pixie run --emulator`, `pixie icons show` via emulator,
   `message --preview`.
4. Tests: SSE stream emits frames; key posts produce edges.
5. Done when: archtest legacy list is empty.

## 15. Multiplayer seam check

1. A test-only lockstep harness in `usecase/run` tests: two Snake
   instances with the same seed fed the same `Step` stream through a fake
   `Hub` produce identical frames for 500 ticks.
2. No real network Hub this round (spec non-goal).

## 16. Finish

1. README: architecture section (layers, link to spec), `run` docs,
   firewall note, recovery (`--reset`, web UI), fork note.
2. Spec: all hardware results recorded; status "implemented"; open
   questions updated.
3. `go test -race ./...` passes.
4. Archtest legacy list empty; `internal/device`, `internal/scene`,
   `internal/preview`, `internal/doctor`, `internal/flash`,
   `internal/health`, `internal/tz` gone.
5. Final push; summary to the user with any open hardware checks.
