# pixie implementation plan

Status: revision 6 (after review round 5, the last). Implements `_AGENTS/SPEC.md`.
Section references (§) are to the spec.

## 0. Ground rules

- **Branch**: `connor/pixie-additions`, remote `fork`. At least one
  commit per step, pushed after each step.
- **Green at every commit**: `go build ./...`, `go vet ./...`,
  `go test ./...` (archtest included from step 2).
- **Legacy list**: archtest skips the package paths on its legacy list.
  At step 2 the list holds every existing package
  (`internal/{scene,tz,health,device,device/devicetest,doctor,flash,preview}`;
  `internal/cli` and `cmd/...` need no entry, §3.1 lets them import
  anything). Each step that retires or fixes a package removes its entry
  in the same commit. The list must be empty at step 16.
- **New code beside old code**: new layered packages are built next to
  the old ones; callers switch over in one commit per area; the old
  package is then deleted in that commit. No step moves a package whose
  dependencies have not been moved yet.
- **Tests**: every existing test has a destination (Appendix A). A test
  is rewritten only where Appendix A says so, with the reason.
- **Real clock safety** (10.4.102.30, showing Nina's message):
  - Before the first hardware check, build commit `fc896ab` from a
    `git worktree` once into `/tmp/pixie-hw/pixie-orig` and save
    `/tmp/pixie-hw/recreate.sh`, which runs that binary:
    `pixie-orig message "I love you so much my Nina!!! <3" --icon heart
    --rainbow --effect TwinklingStars --only --ip 10.4.102.30`. This is
    the command used on 2026-12-17 (from the session transcript).
  - Snapshots also download the bytes of every `/ICONS/*` file and of
    every `/CUSTOMAPPS/*.json` (the saved `message` app definition). The
    primary restore is `POST /api/custom?name=message` with the saved
    `message.json`; `recreate.sh` is the fallback.
  - Before each check, snapshot into `/tmp/pixie-hw/<check>/before/`:
    full `/api/settings`, `/api/stats`, `/api/loop`, `/pixie.json`,
    `/pixie-run.json`, `/dev.json`, `/dev.json.pixie-bak` (each may be
    404), and the `/ICONS` and `/CUSTOMAPPS` listings.
  - Checks use raw HTTP requests on temporary names (`pixiehw…`), with
    `save:false` apps or notifications; they never call pixie's
    `ShowApp`/`StopApp` and never write `/pixie.json`.
  - After each check: restore what changed, take an `after/` snapshot,
    and diff it with `before/` (ignoring live values: stats sensors,
    uptime, RAM). Any unexpected difference: stop, restore by hand, and
    if the message is gone run `recreate.sh`.
  - Checks that write `/dev.json`, set `BLOCKN`, power the display off,
    or need button presses (H1 wakeup part, H4, H6) are done only with
    the user present. Without the user, those parts stay open and the
    code ships with the conservative choice named in the step.
- **Recording**: each hardware result goes into the spec's §1.2 table in
  the commit that uses it.

## 1. Module rename

1. `go mod edit -module github.com/connorcarpenter/pixie`; rewrite import
   paths in all `.go` files (including `cmd/gengifs`, `assets.go`) with
   `sed`; `gofmt -l .` empty; `go.sum` unchanged (only our own path
   changes).
2. README install line and a "fork of bencornia/pixie" line.
3. Done when: green; `grep -rn bencornia/pixie --include=*.go` empty.

## 2. archtest

1. `internal/archtest/archtest_test.go` (§3.1): parse every non-test (skipping `testdata` dirs; testdata cases run with an explicit root)
   `.go` file under `internal/` with `go/parser`; resolve each file's
   import names (aliases, dot imports); check per package path:
   - import allowlists per tree;
   - the closed lockstep-safe set
     `core/{frame,font,sprite,input,appkit,prng,rtttl}` and `apps/...`;
   - banned calls (selector on the resolved package name, or bare
     identifier from a dot import) and `time.Local`;
   - lockstep set + apps: no `time`/`math` imports, no `float32`/
     `float64` idents, no float literals, no `strconv.ParseFloat`/
     `FormatFloat`;
   - apps: no `go`/`select` statements, no `chan` types.
2. Rules key on path prefixes, so packages created later are covered on
   creation.
   The `core` allowlist includes the pure std packages `regexp`,
   `net/netip` and `net/url` (spec §3.1 amended in this step); the
   `net/url`-only-in-`core/awtrix` rule is dropped. `mime/multipart` and
   `embed` stay out of core: multipart bodies are built in adapters, and
   assets are embedded by the root `pixie` package and passed to core as
   bytes.
3. `internal/archtest/testdata/`: one tiny package per rule (violating),
   plus a clean one; a test runs the checker on each and expects exactly
   the listed `file:line: rule` findings.
4. Legacy list as in §0.
5. Done when: green on the tree; every testdata case fires as expected.

## 3. Lockstep-safe primitives (new code)

1. `core/prng`: PCG32 XSH-RR (64-bit state, increment from seed),
   `New(seed uint64)`, `Uint32`, `IntN` (Lemire with rejection). Golden
   test: first 10 outputs for seeds 0, 1, 42.
2. `core/input`: `Button` (Left, Select, Right), `Edge{Button, Down}`,
   `Event{Kind, Button, Player int, T int}` with kinds Press, Repeat,
   Release, Tap, LongPress (§6.5).
3. `core/gesture` (not lockstep-safe; the runtime uses it): §6.5 state
   machine on int64 ms (`Feed`, `Fire`, `NextDeadline`, `Reset`), §6.5
   constants. Table tests: tap, long press, repeat timing, two buttons
   at once, release without press, `Reset` mid-press.
4. `core/sprite` first: `Image{W, H, Pix []Color with Transparent}` and
   `Sprite{W, H, Frames []Image, DelaysMs []int}`; `Color` lives in
   `sprite` (integer RGB) and `frame` re-exports it. `core/frame` imports
   `sprite`, never the reverse: `Frame` (32×8), `Set`,
   `Line`, `Rect`, `Fill`, `Blit(sprite.Image, x, y)`, `Text(font, …)`,
   `Equal`, `Bitmap() []uint32`. Golden frames as text art.
5. `core/font`: the two pixel fonts as data (copied from
   `internal/scene/font.go`; `scene` keeps its copy until step 4).
6. `core/sprite`: the `.pix` parser (§5.6) with line-numbered errors.
7. `core/rtttl`: parse, validate, `DurationMs`; tests from the RTTTL
   spec examples (dotted notes, defaults, bpm bounds).
8. `core/colorx` (not lockstep-safe): HSV rainbow and other float colour
   math.
9. Done when: green; archtest applies the lockstep rules to these.

## 4. Scenes on the new primitives

1. `core/gifcodec`: `Encode(Sprite or frames)`/`Decode`, comment
   blocks, intro prepend (logic from `scene/gif.go`).
2. `core/scene`: Christmas scenes rewritten on `core/frame`/`font`/
   `sprite`, figure art as `assets/scenes/*.pix` (embedded by the root
   package, parsed and passed in by `cli` and `cmd/gengifs`), snow from `core/prng`,
   colours from `core/colorx` (scene is not lockstep-safe).
3. `assets/icons/heart.pix`. A temporary test in `internal/scene`
   (`heart_equiv_test.go`) proves the GIF from `heart.pix` via `gifcodec`
   equals `HeartIcon()` frame for frame; it is committed, run green, and
   deleted with `internal/scene` in 4.5. The lasting test in `gifcodec`
   keeps `TestHeartIcon`'s assertions (4 frames, each 8×8).
4. Snow uses a different RNG, so snow pixels change: `gifs/*.gif` are
   regenerated with `cmd/gengifs` (spec §10 amended: changed RNG output
   is an allowed re-record); the snow tests keep their properties
   (loops seamlessly, stays on screen, falls down, behind text) but any
   exact-pixel expectations are re-recorded (Appendix A).
5. Switch `cli`, `cmd/gengifs` and `cmd/pixie/main_test.go` (which keeps
   `devicetest` until step 8) to `core/scene`/`gifcodec`; `cli`'s
   `--icon heart` reads the embedded `heart.pix` and encodes it with
   `gifcodec` until the registry (step 9.1) replaces that; delete
   `internal/scene`; drop it from the legacy list.
6. Done when: green; README GIFs still render (checked by eye in the
   preview).

## 5. Typed AWTRIX protocol (§5.1)

1. `core/awtrix` (pool caps provisional until H5, step 7.9):
   - `Settings` and `DevConfig`, each with `Extra map[string]json.RawMessage`
     (round-trip tests: unknown keys survive);
   - `Stats` (temp float or absent, hum absent; real capture in
     `testdata/stats.json`);
   - `CustomApp`, `Notification` (with `wakeup`), `DrawCmd` sum type,
     `MarshalJSON` goldens;
   - `PoolCost` and caps; golden for a full-frame `db` notification;
   - `Request` builders for every endpoint pixie uses;
   - `Manifest`, `RunFile`, pure `DecideShow`/`DecideStop` (manifest +
     settings → manifest + writes + reboot-needed, with the built-in-app
     reboot rule), `IsPixieCallback` (`net/url`), `IconPath` (§5.3),
     app name validation.
2. Pure tests for `DecideShow`/`DecideStop` mirror the three e2b6cfd
   scenarios plus legacy seeding.
3. `core/stock`: form parse/build and zone table from
   `device/stock.go`, with `TestParseFormReadsRealStockMarkup`'s data.
4. `core/discovery`: FIND_AWTRIX bytes, reply parse, /24 enumeration
   (from `SubnetHosts`).
5. `core/tz`: new pure code: parse a POSIX TZ string (std/dst names,
   offsets, `M`/`J`/`n` rules), `Offset(utc time.Time)`, and extract the
   POSIX footer from TZif bytes. Tests: America/Denver, Europe/London,
   Australia/Sydney (southern DST), UTC, no-DST zones, transition edges.
6. `core/health`: `Result`, `Rating`, and pure checks from its own `health.Status`
   + `Env` values (signal, battery, memory, zone match, time offset).
7. Done when: green. Nothing calls these yet except tests.

## 6. Ports

1. `internal/port` (§4, §5.4): `Clock` (Info, Status, SetZone,
   SetFormat), `AppHost` (ShowApp, StopApp, ListApps, Notify),
   `ClockOpener`, `ClockInfo` (with `Zone`), `ClockStatus` (alias of `health.Status`), `AppSpec`,
   `AppInfo`, `NoteSpec`, `Style`, `DisplayFormat`, `Target`; `Part` (firmware part, used by `Flasher`
   and built by `assets.go`), `ZoneSource` (host zone: `Local`,
   `Lookup(name)`), `UserFiles` (user icon dir and icon paths); `Display`
   (Frame, Status, Stop), `Input`, `Sound`, `Sensors`, `Time`, `Log`,
   `Rand`, `RunHost`, `Discoverer`, `ConfigStore`, `Flasher`, `SysProbe`
   (doctor), `TimeAPI` (health's time-service check), `Hub`/`Session`.
2. `port/porttest`: in-memory fakes; fake `Time` with `Advance(d)`
   firing timers in deadline order (own tests).
3. `usecase/common`: `NeedAppHost(Clock) (AppHost, error)` and
   `ErrNeedsAwtrix` with the flash hint.
4. Done when: green.

## 7. Adapters for clocks, discovery, config, system

Built beside `internal/device`; nothing switches yet.

1. `adapter/awtrixhttp/awtrixtest`: copy of `devicetest` extended per
   §5.8 (notify + dismiss, loop, rtttl, `/dev.json` with 404, file read/
   write/delete, BLOCKN, per-request delay, request log, 500 on oversize
   notify).
2. `adapter/awtrixhttp`: `Clock` + `AppHost` over `core/awtrix`:
   ShowApp (hash-named icons; legacy `/ICONS/<app>.gif` deleted; reboot
   only when `DecideShow` says so), StopApp (deletes hash and legacy
   icons), ListApps, Notify, SetZone, SetFormat, Info, Status; 404 vs
   other errors.
3. `adapter/stockhttp` + `stocktest`.
4. `adapter/discovery`: FIND_AWTRIX broadcast on every non-virtual IPv4
   interface (bind 4211, 1 s), and the /24 scan → `Discoverer`. The scan
   keeps today's behaviour: candidates probed in parallel (up to 64 at
   once) with today's per-host timeout, so the use case receives only
   addresses that answered HTTP. Tests
   with a loopback responder.
5. `adapter/config`: JSON config, `flock`, atomic write; temp-dir tests
   incl. concurrent writers.
6. `adapter/esptool` (from `internal/flash`), `adapter/sys` (doctor's
   exec/group/USB/network probes from `internal/doctor`, and
   `ZoneSource` from `internal/tz`'s file reading), `adapter/timeapi`
   (health's HTTP time check), and `UserFiles` in `adapter/config`.
7. Adapter tests: ports of the device/flash/doctor tests per Appendix A.
8. **H3** (icons): raw requests: create `pixiehwicon` with `save:false`,
   icon file A under a hash name, `/api/switch` to it, look; upload icon
   B under a new hash name, update the app, look (no reboot); delete
   the app and both files; `/api/switch` back to `message`; diff. If the
   new icon does not show, `ShowApp` keeps a reboot on icon change and
   F13 records it.
9. **H5** (pool cap): `pixiehw` notifications of increasing `db` size
   with `duration: 1`; after each oversize send, check `/api/stats`
   answers and `app` returns to `message` (an oversized document might
   crash the ESP32; stop at the first sign); find the largest accepted; set the caps ≥ 20 %
   under it; record in F2.
10. **H7** (discovery): broadcast FIND_AWTRIX; record the reply in F12.
    If none, discovery step 2 stays, documented as best-effort.
11. Done when: green; H3, H5, H7 recorded.

## 8. Use cases and switch-over of existing commands

Line reading (`bufio`, prompts) stays in `cli`. The flash retry loop
and its two tests stay in `adapter/esptool`; only setup's reboot polling
uses `port.Time`.
One commit per area switches callers to the new code; the six old
packages are deleted together in 8.4. Waits (setup
reboot polling) go through `port.Time`, never `time.After`.
`usecase/doctor` takes `SysProbe`, `Discoverer` (network check) and the
`Flasher` port search (USB ports); its tests fake all three.

1. `usecase/clocks`: target resolution (§5.5): `--ip` (never changes the
   default), `--clock`, default with 1 s `Info` timeout and `uid` match,
   discovery (probing candidates via `ClockOpener`), the /24 fallback,
   the several-clocks prompt (through a `Chooser` func from cli),
   remembering a found id at a new address, becoming default after
   success. Tests for each rule.
2. `usecase/setup`, `usecase/demo`, `usecase/message`, `usecase/health`
   (gathers `ClockStatus` + `Env` through ports, then `core/health`),
   `usecase/doctor`, `usecase/flash`.
3. `internal/cli` reduced to flags, prompts, output and wiring.
4. Repoint `assets.go` to build `port.Part` values (`Blank` becomes a
   `port` helper). Deletion order is forced by imports: `health` →
   `doctor` → `device`/`flash`, so all six packages go in one commit after
   every caller has switched. `cli` tests get injected fakes for `ConfigStore`
   and `Discoverer` (no real config writes, no UDP broadcasts). Delete
   `internal/device`, `device/devicetest`, `internal/health`,
   `internal/tz`, `internal/doctor`, `internal/flash`.
5. Done when: green; legacy list holds only `internal/preview`.

## 9. New one-shot commands

1. `usecase/icons` (§5.6): built-ins from embedded
   `assets/icons/*.pix`; user icons read through `UserFiles` (adapter: `os.UserConfigDir()/pixie/icons/`)
   (`.pix` or `.gif`) override by name; an `--icon` value containing `/`
   or ending in `.gif`/`.pix` is a path; `message` and `notify` resolve
   through it. `pixie icons list|show` (show prints ASCII art; it uses the
   emulator from step 14 on).
2. `usecase/apps`: `pixie apps list|stop`; `demo stop` and `message stop` become aliases.
3. `usecase/notify`: `pixie notify` (§5.8).
4. `pixie clocks`, `clocks forget`, `clocks rename`.
5. Run-file awareness in every AppHost command (§6.6): live run → refuse
   changes, naming the owner; leftover → one-line `--reset` hint.
6. README command table.
7. Done when: CLI tests for each command against the fake clock.

## 10. Apps

1. `core/appkit`: `App`, `Msg`, `Effect`, `Info` (`New(seed, saved)`),
   `Registry` (§7.1).
2. `apps/snake` (§7.3): scripted tests (eat, turn, queued turn, self
   collision, win on a tiny board, pause), speed curve, determinism
   (§7.4).
3. `apps/desktop` (§7.2) with the Quit door icon (`assets/icons/door.pix`)
   and a determinism test (§7.4).
4. `apps/clockface` (§7.5): receives `WallTime{H, M, S}` already
   converted; the runtime computes it with `core/tz` from
   `ClockInfo.Zone` (apps cannot import `core/tz`).
5. `usecase/run` loop core (no IO): app stack (Desktop → app → back),
   the "hold OK = back" hint, tick numbering from 0 per launch/resume,
   long-press back, `Exit`, `Store` → `ConfigStore`, `TickEvery`
   clamped to ≥ 125 ms, WallTime and
   Sensors only to non-deterministic apps. Tests with fake time.
6. Done when: green; apps under archtest's lockstep rules.

## 11. Runtime adapters

1. **H1** (part without the user): `pixiehw` notifications at 8 fps,
   `stack:false`, 3 s duration, `wakeup:true`, for 20 s: observe flicker,
   transitions, sound; measure fps on `/api/notify`; stop and time the
   return to `message`. Record F14 and H1. If H1 fails, stop; amend the
   spec (§6.2 fallback) and this plan before step 11.3.
2. **H2** as in the spec, plus the sound rule: send a notification with
   `rtttl` replaced by another frame 100 ms later (does the sound play
   once and run to its end?), then two overlapping `/api/rtttl` calls.
   Records F16 and decides the sender's sound spacing; the spec's H2
   wording is updated to name both parts.
3. (`adapter/buttons` and `run` merge behind policy B with F5/F6/F7
   unconfirmed, per spec §11.2, until step 13.)
   `adapter/awtrixhttp` sender (§6.3) implementing `Display`, `Sound`,
   `Sensors`: priorities, mailbox, keepalive (no status, ≤ 1/s), sound
   serialisation using `core/rtttl`, an 8 fps frame cap, forced sensor reads, timeouts,
   `FrameWaiting`/`FrameDone`, `Stop` cancelling in-flight, and
   re-resolving the clock's address after 2 s of failed pushes (via a
   `Resolve` callback the use case supplies; success resets the 5 s exit
   timer and updates the listener's source-IP check). Tests with the
   fake clock's delays.
4. `adapter/awtrixhttp` `RunHost` (direct client).
5. `adapter/buttons` (§6.4): the local IP that routes to the clock (UDP
   "connect" to clock:80, no packets), the callback URL; tests (token, IP, size, overflow
   reset, `/alive`).
6. `adapter/systime`, `adapter/rand`.
7. Done when: green.

## 12. `pixie run`

1. `usecase/run` start, restore, `--reset`, `--uninstall`, input check
   (prints the firewall hint on timeout), liveness, "If pixie crashes…"
   line, loop wiring. Install policy (spec §6.4: A = keep the callback installed between
   sessions, B = install at start and remove at exit) is a parameter,
   default **B** until H4 says otherwise.
2. Tests with port fakes and fake time: happy path; each start step
   failing (restore undoes exactly what was done); start race read-back
   (both read-backs); leftover in phase `running` needs confirmation and
   fails without a TTY; restore partial failure keeps the run file;
   second Ctrl+C; 5 s push-failure exit; stall pause stops ticks not
   input; `TickEvery` re-read; `--reset` with a run file, with no run file
   and a pixie callback, and with neither (changes nothing); `--uninstall`
   refusing a live run.
3. CLI: `pixie run [app] --ip --clock --listen --yes` (`--emulator` is
   added in step 14); help text states that other notifications are
   replaced while running (§6.2),
   `--reset`, `--uninstall`.
4. Done when: green.

## 13. Real-clock checks with the user

Only with the user present. If the user is not available, skip this step
and list H1-wakeup, H4, H6 and the live session as open in the final
summary; policy B stays.

1. **H1 wakeup**: user double-presses Select to turn the display off;
   push `wakeup:true` frames; confirm they show; user turns the display
   back on; diff.
2. **H4/H6**:
   1. Snapshot; back up `/dev.json` (or record 404).
   2. Write `button_callback` to the laptop listener (read-modify-write,
      keeping all other keys; `/dev.json` diffed after restore); reboot; user presses
      each button (records names and that `state=1` is press).
   3. Stop the listener; user presses; measure the stall; repeat with
      firewalld blocking the port.
   4. Set BLOCKN; user tries long Select, double Select, a 600–1000 ms
      hold; reboot; confirm BLOCKN persisted.
   5. Restore in this order: `/dev.json` from backup (or, if it was 404,
      delete it with `DELETE /edit?path=/dev.json`); reboot; verify `button_callback` matches the snapshot;
      set BLOCKN to its snapshot value; verify `app == message`; diff
      (including that `/dev.json.pixie-bak` is absent if it was before).
   6. Record F5, F6, F7; choose policy A or B; update the default.
3. **Live session**: `pixie run`; Desktop, Snake to a death, Clock face,
   Quit. Then start again and `kill -9` it: display recovers ≤ 3 s;
   `pixie run --reset` restores buttons. Diff with the snapshot.
4. Fix what is found; record results.

## 14. Emulator

1. `adapter/emulator` (§6.8): localhost HTTP, SSE frames, keys → edges,
   Web Audio RTTTL, fixed sensors, no-op RunHost.
2. Replace `internal/preview`: its `Decode` and the three decode tests
   move to `core/gifcodec` here (the rest per Appendix A); drop
   it from the legacy list.
3. `pixie run --emulator`, `icons show` and `demo --preview` via the
   emulator, `message --preview` labelled as an approximation of the
   AWTRIX font.
4. Tests: SSE emits frames; key posts produce edges.

## 15. Multiplayer seam

Test-only lockstep harness: two Snake instances, same seed, same `Step`
stream through a fake `Hub`, identical frames for 500 ticks.

## 16. Finish

1. README: architecture, `run`, firewall note, recovery (`--reset`, web
   UI), fork note.
2. Spec: hardware results recorded; status "implemented"; open questions
   updated.
3. `go test -race ./...` green; legacy list empty.
4. Final push; summary to the user, with any open hardware checks.

## Appendix A. Where existing tests go

| Test (current file) | Destination | Change |
|---|---|---|
| `TestIdentifyAwtrix`, `TestIdentifyStock`, `TestIdentifyOtherWebServer` (device) | `adapter/awtrixhttp`/`stockhttp` `Info` tests + `usecase/clocks` | moved |
| `TestDiscoverReturnsOnlyClocks` | `usecase/clocks` (probing with fake opener) | moved |
| `TestSubnetHostsSkipsNetworkAndBroadcast` | `core/discovery` | moved |
| `TestSetTimeKeepsOtherConfig` | `adapter/awtrixhttp` `SetZone` | moved |
| `TestShowAppUploadsSavesTurnsOffRotationRebootsAndSwitches` | `adapter/awtrixhttp` as `TestShowAppUploadsHashIconSavesTurnsOffRotationRebootsAndSwitches` | rewritten: hash icon path (§5.3); still one reboot, because `--only` turns built-in apps off (§5.2, F10) |
| `TestRebootSucceedsWhenClockRestartsBeforeBodyArrives`, `TestRebootReportsHTTPErrors`, `TestPostJSONReportsHTTPErrors`, `TestWaitForGivesUpWhenContextEnds` | `adapter/awtrixhttp` | moved |
| `TestStockSaveSettingsKeepsOtherValues` | `adapter/stockhttp` | moved |
| `TestParseFormReadsRealStockMarkup`, `TestStockZone` | `core/stock` | moved |
| `TestStopKeepsOtherOnlyAppAlone`, `TestStopOfSharedAppLeavesSettingsAlone`, `TestStopOnClockWithoutManifestTurnsAppsOn` | `adapter/awtrixhttp` (end to end) + pure twins in `core/awtrix` | moved |
| health tests (`TestAwtrixHealthy`, `TestAwtrixWrongZoneAndNoServerFail`, `TestStockHealthyAndTimeServiceDown`, `TestStockWrongOffsetFails`) | `usecase/health` with fakes | rewritten: IO behind ports, same expectations |
| `TestRatings` | `core/health` | moved |
| `TestFooter` | `core/tz` | moved |
| `TestLookupByNameFromSystemDatabase`, `TestLookupLocalUsesSymlinkName`, `TestLookupRejectsPathTraversalAndUnknownZones` | `adapter/sys` | moved |
| `TestGlyphsHaveTheirFontHeightAndEqualWidths`, `TestGlyphRowsUpperCasesLetters` | `core/font` | moved |
| `TestTextReplacesName`, `TestLayoutWidthsAndFigureOrder`, `TestLayoutRejectsUnknownCharactersAndFigures`, `TestTextWithAndWithoutName`, `TestBannerLayoutPutsLeadRopeAndBannerBeforeText`, `TestBuiltinScenesRenderAndKeepTheirScene`, `TestHotCocoaSceneShowsCocoa` | `core/scene` | moved |
| `TestEncodeSavesSceneAndDecodes`, `TestSavedReportsMissingScene`, `TestCommentsSplitsLongCommentIntoSubBlocks`, `TestWithIntroPrependsTextToForeignGIF`, `TestWithIntroRejectsWrongSize` | `core/gifcodec` | moved |
| `TestFiguresAreEightRowsOfEqualWidthWithKnownColors`, `TestEveryArtKeyHasAColor` | `core/scene` | rewritten: figures are `.pix` files; checks become "every figure parses, is 8 rows high, uses only palette keys" |
| `TestSnowLoopsSeamlesslyAndStaysOnScreen`, `TestSnowFallsDown`, `TestSnowIsBehindText`, `TestFramesScrollInFromRightAndLeaveBlank` | `core/scene` | properties kept; any exact pixels re-recorded (new RNG) |
| `TestHeartIcon` | `core/gifcodec` (heart.pix equals old output) | rewritten |
| `TestWriteWritesPartsInOrderWithoutStub`, `TestWriteRetriesWhenFlashChipDoesNotAnswer`, `TestWriteGivesUpAfterTries`, `TestStopWriterStopsOnceAcrossChunks`, `TestExecRunnerWatchStopsCommand`, `TestStubOptionDropsNoStub`, `TestCommandWrapsInSGWithQuoting`, `TestFindPortsMatchesCH340Only` | `adapter/esptool` | moved |
| `TestBlankIsErasedFlash` | `port` | moved |
| `TestAllChecksPass`, `TestMissingEsptoolFailsWithoutFix`, `TestFixInstallsEsptoolWithUVThenPipx`, `TestFixWithoutInstallerFails`, `TestDialoutMissingAndFix`, `TestDialoutWarnsWhenSessionLacksGroup`, `TestUSBAndNetworkWarnings`, `TestNetworkListsEveryClock`, `TestPrintReturnsErrorOnFailure` | `usecase/doctor` (fake `SysProbe`) | moved; `Print` writes to an `io.Writer` |
| `TestInGroupIgnoresOtherGroups` | `adapter/sys` | moved |
| `TestDecodeCompositesPartialFrames`, `TestDecodeHonorsBackgroundDisposal`, `TestDecodeRejectsNonGIF` | `core/gifcodec` | moved |
| `TestRenderEmbedsFramesAndEscapesTitle`, `TestServeAnswersInsideReadyCallback`, `TestServeServesPageUntilCanceled` | `adapter/emulator` | moved |
| `cli_test.go` (all) | stay in `internal/cli` | `testApp` rewired to the new ports (fake opener, discoverer, config store; `tz`/`flash`/`device` fields replaced); expectations unchanged except below |
| `TestDemoWithNameRendersSavedSceneAndShowsIt`, `TestDemoWithoutNameUploadsGIFUnchanged`, `TestDemoAsksWhichClockWhenSeveralAnswer`, `TestDemoStopRemovesAppAndGIFAndRestoresRotation` | `internal/cli` | rewritten: icon path `/ICONS/pixie-<hash8>.gif` (§5.3); reboot counts follow `DecideShow`/`DecideStop` |
| `TestBinaryListsCommands` | `cmd/pixie` | unchanged (new commands appear as they land) |
| `TestBinaryDemoShowsNamedSceneOnClock` (`cmd/pixie/main_test.go`) | `cmd/pixie` | step 4: import `core/scene`; step 8.4: rewritten for `awtrixtest` and the hash icon path |
