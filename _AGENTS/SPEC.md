# pixie: architecture spec

Status: implemented (revision 6; plan steps 1–16 done, hardware checks
H1 visual, H2, H4, H6 and a live session still open). Owner: Connor.
Date: 2026-12-17.

This spec describes how `pixie` is restructured into hexagonal (ports and
adapters) layers with sans-IO cores, and the features the new structure
must carry: the eight improvements from the first architecture review,
`pixie run` with interactive apps (Snake and a Desktop launcher), and the
seams for networked multiplayer and a later firmware target.

`_AGENTS/PLAN.md` holds the step-by-step implementation plan. This file
says *what* and *why*; the plan says *in which order*, and owns the
hardware checks listed in §11.2.

## 1. Context

### 1.1 The hardware

The Ulanzi TC001 is an ESP32 clock with a 32×8 WS2812 LED matrix, three
buttons (left, select/OK, right), a buzzer, a light sensor (LDR), a
temperature and humidity sensor, a battery and an RTC.

pixie supports two firmwares:

- **Stock Ulanzi 1.7.6.** HTML settings form, fixed UTC offset, time from
  worldtimeapi.org. pixie can flash it, set it up and check its health. No
  apps.
- **AWTRIX 3 0.98.** JSON HTTP API (and MQTT). Custom apps, notifications,
  drawing commands, file system, settings. Everything new in this spec
  targets AWTRIX 3.

### 1.2 Facts about AWTRIX 3 that the design depends on

"src" is `third_party/awtrix3/src`, "docs" is `third_party/awtrix3/docs`.
Facts marked **(hw)** must be confirmed on a real clock (§11.2) before the
code that depends on them is merged.

| # | Fact | Source |
|---|---|---|
| F1 | `POST /api/custom?name=N` with JSON creates or updates app N; an empty body deletes it. `save: true` writes it to flash; docs warn against saving frequently updated apps. | docs/api.md:150–160, 210, 320–322 |
| F2 | `draw` supports `dp`, `dl`, `dr`, `df`, `dc`, `dfc`, `dt`, `db` (bitmap: x, y, w, h, 24-bit color ints). Limits are ArduinoJson memory pools, not text sizes: `/api/notify` parses into a 6144-byte pool (too large → HTTP 500 `ErrorParsingJson`), and the draw string is re-parsed into an 8192-byte pool on every rendered frame. Each array element costs about 16 bytes of pool (estimate for 32-bit ArduinoJson 6, pinned by H5), so one full-frame `db` (256 colors) needs ~4.2 KB. **H5 (2026-12-17):** a full-frame `db` notification (estimate 4355) renders in full; the largest accepted had estimate 5923, the smallest rejected 6707 (HTTP 500). | src/DisplayManager.cpp:756–762, 2342; src/Overlays.cpp:172–175; src/ServerManager.cpp:109–116 |
| F3 | `POST /api/notify` accepts `draw`, `duration` (s), `hold`, `rtttl`, `sound`, `stack`. With `stack: false` the new notification replaces `notifications[0]` and its start time is reset to now. Without `hold`, a notification expires `duration` seconds after its start time and the clock returns to its apps. | src/DisplayManager.cpp:765–1025 |
| F4 | `GET /api/stats` returns `lux`, `temp`, `hum`, `bat`, `bri`, `app` (`"Notification"` while one shows), `uid`, `version`, `ip_address`; `temp` (a float) and `hum` only when sensor reading is on. | live clock, src/DisplayManager.cpp:1636–1670 (`getStats`) |
| F5 | Buttons: when `BUTTON_CALLBACK` is non-empty and the settings menu is closed, every press **and** release is sent as a synchronous `HTTPClient.POST` (`button=left|middle|right&state=0|1`) from the main loop; the clock does nothing else meanwhile. How long it blocks when the host is unreachable is not in the vendored source. **(hw, H4)** | src/ServerManager.cpp:393–433, src/PeripheryManager.cpp:455–470 |
| F6 | `/dev.json` holds boot-time options, including `button_callback`; it does not exist by default and is read at boot only. The code that loads it (`Globals.cpp`) is not vendored, so this rests on the docs. **(hw, H4)** | docs/dev.md:3–41 |
| F7 | `BLOCKN` (in `/api/settings`, persisted to flash) stops the buttons from acting on the clock: no app navigation, no notification dismiss, no menu (long Select), no display off (double Select). Callbacks are still sent. | src/PeripheryManager.cpp:132–230, src/DisplayManager.cpp:2038,2128 |
| F8 | Without `BLOCKN`, Select dismisses the current notification, long Select opens the settings menu, double Select turns the display off. | src/DisplayManager.cpp:1388–1412, src/PeripheryManager.cpp:188–230 |
| F9 | `POST /api/rtttl` plays an RTTTL string; `POST /api/sound` plays a saved melody. | docs/api.md:81–92 |
| F10 | `ATRANS` plus `TIM`, `DAT`, `HUM`, `TEMP`, `BAT` turn app rotation and the built-in apps on or off; the docs say the built-in app toggles need a reboot. | docs/api.md:386, 401–405 |
| F11 | Custom app `lifetime` is checked only when a transition to the next app finishes, so it never fires while rotation is off. | src/DisplayManager.cpp:1247 |
| F12 | Discovery: the clock answers a UDP datagram `FIND_AWTRIX` sent to port 4210 with a datagram to the sender's IP on port 4211, containing `HOSTNAME` (or `HOSTNAME:PORT` if the web port is not 80). Not in AP mode. (It also does mDNS, which pixie does not use.) **H7 (2026-12-17):** confirmed; reply `awtrix_0e3e64` from source port 4210 to 4211. | src/ServerManager.cpp:21, 280–309 |
| F13 | A new GIF under an existing icon file name is not picked up until reboot. A GIF under a new name is: **H3 (2026-12-17)** uploaded `pixiehw-<hash>.gif`, pointed a `save:false` app at it, then a second hash name; `/api/screen` showed the new icon each time, no reboot. | existing pixie behaviour (reason `demo` reboots); H3 |
| F14 | Full 32×8 `db` frame pushes via `POST /api/custom`, sequential: 40 frames in 4.68 s = 8.6 fps average (117 ms per request), worst single request 868 ms. Measured on `/api/custom`, not `/api/notify` (which `run` uses); H1 re-measures. **H1 timing (2026-12-17):** `/api/notify` full-frame `db`, `stack:false`, 3 s, `wakeup:true`, paced at 8 fps for 20 s: 157 frames, 7.7 fps, no errors, latency p50 61 ms, p95 620 ms, max 950 ms; 4.1 s after the last push the clock was back on `message`, snapshot unchanged. The visual parts (flicker, transition, re-sound) and the wakeup part wait for the user (step 13). | live clock, 2026-12-17, −66 dBm |
| F15 | The ESP32 web server (Arduino `WebServer`, served from the main loop via `mws.run()`) handles one request at a time. Whether it keeps connections alive is not in the vendored source; pixie assumes it does not. | lib/webserver/esp-fs-webserver.h:32, src/ServerManager.cpp:282 |
| F16 | A notification's `rtttl`/`sound` plays at its first render only if nothing is playing; it is marked played either way. A `stack:false` replacement does not stop a playing sound. So a sound attached to a frame can be lost. | src/Overlays.cpp:346–361, src/DisplayManager.cpp:1015–1022 |
| F17 | `stack:false` replaces only the notification showing (`notifications[0]`), including one from another source (e.g. Home Assistant, possibly held); notifications sent with `stack:true` queue behind it and show later. | src/DisplayManager.cpp:1007–1025 |
| F18 | When a notification expires, the firmware stops any playing sound, and moves to the next app only if `ATRANS` is on (otherwise it stays on the app it was showing). `POST /api/notify/dismiss` removes the current one and stops any playing sound. Each render clears the matrix and draws only the current notification's commands, so a partial `draw` shows on black. | src/Overlays.cpp:57–64, 76–77, 90, 172; src/DisplayManager.cpp:1400–1412; src/ServerManager.cpp:136 |
| F19 | With the matrix off (`MATRIX_OFF`), a notification is drawn only if it has `wakeup: true`; that raises brightness for it but leaves `MATRIX_OFF` set. Each such notification's first render calls `playFromFile("")`, harmless when the file is missing (PeripheryManager.cpp:347). | src/DisplayManager.cpp:69–75, 826; src/Overlays.cpp:50 |
| F20 | Button callbacks are form-encoded; with `ROTATE_SCREEN` on, the firmware swaps the `left`/`right` names. | src/ServerManager.cpp:393–433, src/PeripheryManager.cpp:457–462 |
| F21 | Every `POST /api/settings` calls `saveSettings()` (flash write). | src/DisplayManager.cpp:2252 |

### 1.3 The codebase today

About 2,600 lines of Go (4,750 with tests), module
`github.com/bencornia/pixie`, CLI built on cobra and fang.

| Package | Role today | Problem |
|---|---|---|
| `internal/cli` | cobra commands, prompts, clock choice | Commands orchestrate HTTP calls and firmware branching directly. |
| `internal/device` | AWTRIX and stock HTTP clients, discovery, manifest | Protocol, transport, discovery and policy are mixed. Payloads are `map[string]any`. |
| `internal/scene` | Christmas GIF scenes, font, art, GIF codec, heart icon | Pure, but content lives in Go source; mixes drawing, font, content and encoding. |
| `internal/preview` | browser emulator for GIFs | Only plays GIFs; cannot show live apps. |
| `internal/health`, `internal/doctor` | checks | Mix pure checks with IO. |
| `internal/flash` | esptool wrapper, USB port search | Already an adapter. |
| `internal/tz` | IANA → POSIX TZ | Pure apart from reading zoneinfo files. |

## 2. Goals and non-goals

### Goals

1. **Layers with a clear dependency direction** (§3), enforced by tests.
2. **Items 1–8 from the first review** (§5).
3. **`pixie run`**: a host process that runs interactive apps on a clock,
   with button input, sound and sensors (§6).
4. **Apps**: Snake and a Desktop launcher, written against a sans-IO app
   interface that is deterministic enough for lockstep multiplayer (§7).
5. **Tests**: cores have table, golden and determinism tests with no IO;
   adapters are tested against fakes; `go vet` and `go test ./...` pass at
   every commit.
6. **Shareable**: module renamed to `github.com/connorcarpenter/pixie`.

### Non-goals

- Custom ESP32 firmware (§8 names the seam only).
- Multiplayer gameplay. §7.4 defines the seams; no multiplayer app ships.
- Windows support. Linux first; macOS must keep building.
- Apps on stock firmware.

## 3. Layers

```
              ┌──────────────────────────────────────────┐
  driving     │ cmd/pixie → internal/cli (cobra)         │
  adapters    │ composition root: builds adapters         │
              └───────────────────┬──────────────────────┘
                                  │ calls
              ┌───────────────────▼──────────────────────┐
  use cases   │ internal/usecase/...                     │
              │ setup, message, demo, notify, health,    │
              │ apps, clocks, icons, run (runtime)       │
              └───────┬───────────────────────┬──────────┘
                      │ uses                  │ uses
   ┌──────────────────▼─────┐      ┌──────────▼──────────┐
   │ internal/core  (pure)  │◄─────│ internal/port       │
   │ internal/apps  (pure)  │      │ interfaces + values │
   └────────────────────────┘      └──────────▲──────────┘
                                              │ implement
              ┌───────────────────────────────┴──────────┐
  driven      │ internal/adapter/...                     │
  adapters    │ awtrixhttp, stockhttp, buttons, emulator,│
              │ discovery, config, esptool, sys          │
              └──────────────────────────────────────────┘
```

### 3.1 Dependency rules

Each tree has an import **allowlist**; anything else fails the test.

| Package tree | May import |
|---|---|
| `internal/core/...` | std: `bytes`, `cmp`, `encoding/*`, `errors`, `fmt`, `hash/*`, `crypto/sha256`, `image`, `image/color`, `image/gif`, `io`, `iter`, `maps`, `math`, `math/bits`, `net/netip`, `net/url`, `regexp`, `slices`, `sort`, `strconv`, `strings`, `time`, `unicode/*`; other `internal/core/...`. Not `embed` or `mime/multipart`: assets are embedded by the root package and passed in as bytes; multipart bodies are built by adapters |
| `internal/apps/...` | std: `errors`, `fmt`, `math/bits`, `slices`, `strconv`, `strings`, `unicode/*`; the **lockstep-safe core** only: `internal/core/{frame,font,sprite,input,appkit,prng,rtttl}`; other `internal/apps/...` (held to the same rules) |
| `internal/port` | the `core` std list plus `context`; `internal/core/...` |
| `internal/usecase/...` | the `core` std list plus `context`, `sync`, `log/slog`; `internal/core/...`, `internal/apps/...`, `internal/port`, other `internal/usecase/...` (e.g. `usecase/common`) |
| `internal/adapter/...` | anything except `internal/usecase`, `internal/cli`, and another adapter (each adapter's `*test` fake package may be imported by tests of any package) |
| `internal/cli`, `cmd/...` | anything |

Banned calls in `core`, `apps`, `port` and `usecase`, checked on the AST
after resolving the import's local name (aliases and dot imports
included): `time.Now`, `time.Since`, `time.Until`, `time.Sleep`,
`time.After`, `time.Tick`, `time.NewTimer`, `time.NewTicker`,
`time.AfterFunc`. Time, timers and tickers reach use cases through
`port.Time` (separate from `port.Clock`) (`Now()`, `After(d)`, `NewTicker(d)`),
with a real adapter and a fake. `math/rand` (any version) is not on any
allowlist; randomness comes from `core/prng` (§3.2).

The lockstep-safe core packages may import only each other plus the
`apps` std list, so the set is closed; archtest checks this per package.

Extra rules for `apps` and the lockstep-safe core packages (lockstep,
§7.4): they may not import `time` or `math`; no `float32`/`float64`
identifiers, no floating-point literals, and no `strconv.ParseFloat`/
`FormatFloat`. In `apps` also: no `go` statements, no `select`
statements, no `chan` types. Anything that needs floats or time (HSV
rainbow, the clock face's formatting of `WallTime`) lives in other core
packages that apps cannot import, or is integer-only.

Banned calls also include, in `core`, `apps`, `port` and `usecase`:
`fmt.Print`, `fmt.Printf`, `fmt.Println`, `time.LoadLocation`,
`time.LoadLocationFromTZData` (core/tz parses POSIX TZ strings itself),
and the identifier `time.Local`. Output goes through effects or a
`port.Log`.

Map iteration order cannot be caught without type checking; the per-app
determinism test (§7.4) catches it in practice.

`internal/archtest` enforces all of the above with `go/parser` and
`go/ast` and fails with file:line for each violation. Test files
(`_test.go`) are exempt.

### 3.2 Sans-IO, concretely

- **Time** reaches cores as values. Apps see `Tick{N}` with a fixed tick
  period declared by the app; only the runtime reads the wall clock.
- **Randomness** comes from `core/prng`, a small PCG32 implementation
  with its own `IntN` (Lemire's method), owned by the state and seeded
  through the constructor (`New(seed)`). It is pixie's own code so its
  output never changes with Go releases; golden tests pin it.
- **Effects** leave as values (`[]Effect`) that the runtime executes.
- **Protocols**: `core/awtrix` builds `Request{Method, Path, ContentType,
  Body}` values and parses response bytes; `adapter/awtrixhttp` sends
  them. The same split applies to stock firmware and UDP discovery.

## 4. Packages

```
cmd/pixie/                     main
cmd/gengifs/                   regenerates gifs/ from scenes

internal/core/
  frame/      Frame (32×8 RGB), Color, drawing (pixel, line, rect, blit,
              text), Equal, Bitmap() []uint32
  font/       the two existing pixel fonts as data + glyph lookup
  sprite/     Sprite (frames + integer delays); .pix parser (§5.6)
              (lockstep-safe)
  gifcodec/   Sprite ⇄ GIF encode/decode (image/gif); not lockstep-safe
  scene/      Christmas scenes, on frame/font/sprite
  input/      Button, Edge, Event types only (lockstep-safe)
  gesture/    the press/tap/long-press/repeat state machine (§6.5); pure,
              times as int64 ms: Feed(edge, nowMs), Fire(nowMs),
              NextDeadline() (ms, ok), Reset()
  appkit/     App interface, Msg, Effect, Registry (§7.1)
  awtrix/     typed protocol (§5.1), request builders, parsers, the
              manifest model and its pure decision functions (§5.2, §6.6)
  stock/      stock protocol: form parse/build, zone table
  tz/         POSIX TZ from TZif footer bytes
  health/     pure checks: typed status values → []Result
  discovery/  FIND_AWTRIX request/reply parse, /24 enumeration from given
              prefixes
  prng/       PCG32 with IntN (§3.2)
  rtttl/      RTTTL parser: validation and play duration (§6.3)

internal/apps/                 interactive apps (pure, on appkit)
  desktop/  snake/  clockface/

internal/port/
  clock.go      Clock, AppHost, ClockOpener (§5.4)
  runtime.go    Display, Input, Sound, Sensors, Time (§6)
  log.go        Log (leveled lines; the cli adapter prints them)
  sys.go        SysProbe (doctor's exec/group/USB probes), TimeAPI
                (health's time-service check), ZoneSource (host zone:
                Local, Lookup(name) → tz.Zone)
  files.go      UserFiles (read user icons dir and icon paths)
  flasher.go    Flasher and Part (firmware part value type)
  rand.go       Rand: Uint64(); adapter uses crypto/rand, tests a fake.
                The run use case draws run_id, the callback token (first
                use) and each app's seed from it.
  discover.go   Discoverer (finds candidate addresses only; the discover
                use case probes them with ClockOpener)
  runhost.go    RunHost, used only by start and restore (§6.6):
                ReadRunFile, WriteRunFile, DeleteRunFile, ReadDevConfig,
                WriteDevConfig, BackupDevConfig, DeleteDevBackup,
                SetBlockNav, Reboot, WaitReady. A direct client, never
                the sender; the loop uses only Display (Frame, Status,
                Stop), Sound, Sensors, Input.
  config.go     ConfigStore
  hub.go        Hub, Session (§7.4; interface only)

internal/usecase/
  setup/ message/ demo/ notify/ health/ apps/ clocks/ icons/ run/
  doctor/ flash/

internal/adapter/
  awtrixhttp/   transport for core/awtrix; implements Clock, AppHost,
                Display, Sound, Sensors; owns the request scheduler (§6.3)
  awtrixhttp/awtrixtest/  fake AWTRIX clock (moved from devicetest)
  stockhttp/    Clock for stock firmware (+ stocktest fake)
  buttons/      HTTP listener for button_callback → Input (§6.4)
  emulator/     browser emulator: Display, Input, Sound, Sensors (§6.8)
  discovery/    FIND_AWTRIX over UDP broadcast and the /24 HTTP scan →
                Discoverer
  systime/      real port.Time
  config/       JSON file under os.UserConfigDir()/pixie → ConfigStore
  esptool/      existing flash code → Flasher
  sys/          doctor's exec/group/USB probes

internal/cli/                  cobra commands, prompts, composition root
internal/archtest/             §3.1 enforcement
assets/                        firmware, GIFs, icons (*.pix)
```

Existing packages move into this layout; their tests move with them and
keep passing. `internal/app` (singular) is not used, to avoid confusion
with `internal/apps`.

## 5. Improvements 1–8

### 5.1 Typed AWTRIX protocol (item 1)

`core/awtrix` defines `CustomApp`, `Notification`, `Settings`, `Stats` and
`DevConfig` (the `/dev.json` document) as structs with `json` tags.
Pointer fields (`*bool`, `*int`) are used wherever the zero value must be
sendable (for example `ATRANS: false`). `Settings` and `DevConfig` keep
unknown fields (`Extra map[string]json.RawMessage`, merged on marshal) so
a read-modify-write never drops settings pixie does not know.

`DrawCmd` is a closed sum type with `MarshalJSON` producing
`{"db":[x,y,w,h,[...]]}` and friends. `awtrix.PoolCost(v)` estimates the
ArduinoJson pool size of a document (16 bytes per value, plus 16 per
object member, plus string bytes); builders reject notifications and draw arrays over
4608 bytes of estimated pool, more than 20 % under the largest
notification H5 saw accepted (F2). A golden test pins
the estimate for a full-frame `db` notification.

Request builders return `Request`; parsers take `[]byte`. No
`map[string]any` crosses a package boundary.

### 5.2 Only-app manifest (item 2)

Behaviour from commit e2b6cfd is kept and moved:

- `core/awtrix.Manifest` stays in `/pixie.json` as `{"only": [...]}`,
  unchanged in shape, so older pixie binaries that rewrite it keep working.
  Run state goes to a separate file, `/pixie-run.json` (§6.6), so an older
  binary cannot erase it.
- Pure functions decide, given the manifest, current settings and an
  operation (show only / show shared / stop), the new manifest and the
  settings to write. A clock without a manifest is seeded from its
  settings (rotation off ⇒ legacy `pixie` demo).
- Reading distinguishes "file absent" (HTTP 404) from other errors; only
  404 means "no manifest". Any other error aborts the command.
- When the decided settings change a built-in app toggle (F10), the
  operation includes a reboot (as today); rotation-only changes do not.
- Writes are read-modify-write with no lock on the clock. Two people
  changing apps on one clock at the same moment is out of scope.
- `pixie apps list` shows custom apps in rotation (`GET /api/loop`) and
  marks pixie's and "only" ones. `pixie apps stop <name>` replaces the
  per-command `stop`s; `demo stop` and `message stop` stay as aliases.

### 5.3 No reboot for icons (item 3)

Icons are uploaded as `/ICONS/<app>-<hash8>.gif` (first 8 hex chars of
SHA-256). App names are limited to 16 characters of `[a-z0-9_-]` so the
path stays within LittleFS's 31-character name limit. A changed icon is a new file name, so F13 does not apply and
`demo`/`message` stop rebooting. After the app points at the new icon,
other `/ICONS/<app>-*.gif` files and legacy `/ICONS/<app>.gif` are
deleted. Hardware check H3 (§11.2) confirms; if the firmware still shows
stale icons, the reboot stays and this item is dropped.

### 5.4 Firmware ports (item 4)

Ports use pixie's own value types, not AWTRIX's; adapters map them.

```go
// port.Clock: what both firmwares do. Adapters hide the differences
// (AWTRIX: POSIX TZ + NTP; stock: fixed offset table).
type Clock interface {
    Info(ctx) (ClockInfo, error)          // kind, version, host, id, name, Zone (POSIX TZ)
    Status(ctx) (ClockStatus, error)      // typed raw values for checks
    SetZone(ctx, tz.Zone) error
    SetFormat(ctx, DisplayFormat) error   // 12/24 h, date order, °F/°C, week start
}

// port.AppHost: firmware that runs saved apps (AWTRIX 3 today).
type AppHost interface {
    Clock
    ShowApp(ctx, AppSpec) error           // name, Text, Style, Icon []byte, Only
    StopApp(ctx, name string) error
    ListApps(ctx) ([]AppInfo, error)
    Notify(ctx, NoteSpec) error           // Text, Style, Icon, Sound, Hold, Duration
}

type ClockOpener interface {
    Open(ctx, Target) (Clock, error)      // Target: --ip, --clock, or default
}
```

`Style` holds pixie-level options (color, rainbow, effect, overlay,
scroll speed, case); `adapter/awtrixhttp` maps them to `core/awtrix`
types. `core/health` turns `ClockStatus` (and a separately gathered local
`Env`: time-API reachability, host time zone) into `[]Result`. Use cases
that need apps call `usecase/common.NeedAppHost(clock)`, which returns
`ErrNeedsAwtrix` with the flash hint. No use case branches on firmware
kind.

### 5.5 Discovery and remembered clocks (item 5)

Lookup when no `--ip` is given:

1. `--clock <name>` or the config's default clock: `Info` must answer
   within 1 s **and** report the remembered `id` (AWTRIX `uid`; stock:
   none, host match only).
2. UDP discovery (F12): bind UDP 4211 (if busy, skip this step with a
   debug line), broadcast `FIND_AWTRIX` to port 4210 on the broadcast
   address of every non-virtual IPv4 interface, collect replies for 1 s.
   Each reply's source IP is then asked for `Info`. If a remembered `id`
   appears at a new address, the config is updated.
3. The /24 HTTP scan (stock firmware does not answer step 2).

`--ip` bypasses all three and never changes the default.

Config, `os.UserConfigDir()/pixie/config.json`, read-modify-written under
an advisory file lock (`config.json.lock`, `flock`), saved atomically
(temp file + rename):

```json
{ "clocks": [ {"id": "awtrix_0e3e64", "name": "awtrix_0e3e64",
               "host": "10.4.102.30", "kind": "awtrix3",
               "token": "<hex>"} ],
  "default": "awtrix_0e3e64",
  "data": { "snake.best": "12" } }
```

- After a command succeeds with a clock found by steps 1–3 or
  `--clock`, it becomes the default.
- `pixie clocks` lists remembered clocks; `pixie clocks forget <name>`;
  `pixie clocks rename <old> <new>`.

### 5.6 Content as data (item 6)

`.pix`, a text format for pixel art:

```
# heart
size 8x8
palette . #000000
palette r #E60028
palette p #FF5A96
frame 450ms
........
.rr.rr..
(8 rows per frame)
frame 120ms
...
```

Rules: one palette key per line, single printable non-space char; `.` is
transparent when blitted onto a frame and black when encoded to GIF; rows
must have exactly `width` chars; at least one frame; delays 10–10000 ms.
Parse errors carry line numbers.

- Built-in icons: `assets/icons/*.pix`, embedded.
- User icons: `os.UserConfigDir()/pixie/icons/*.pix|*.gif`, overriding
  built-ins by name.
- `--icon heart` resolves through the registry; a value containing `/` or
  ending in `.gif`/`.pix` is a path.
- `pixie icons list`, `pixie icons show <name>` (emulator).
- The Christmas figure art moves to `.pix`; scene generation stays Go.
- `message --preview` renders the text with pixie's font in the emulator,
  labelled as an approximation of the AWTRIX font.

### 5.7 Long-running mode (item 7)

`pixie run` (§6). MQTT is not required; the protocol/transport split
leaves room for an MQTT transport later.

### 5.8 Notify and tests (item 8)

- `pixie notify <text> [--icon] [--color|--rainbow] [--rtttl|--sound]
  [--hold] [--duration]`, a one-off notification.
- The fake AWTRIX clock grows `/api/notify`, `/api/loop`, `/api/rtttl`,
  `/dev.json`, `BLOCKN`, a configurable per-request delay, and request
  recording, so use cases and the runtime are tested without a clock.

## 6. `pixie run`

### 6.1 Command

```
pixie run [app]          # default: desktop
  --ip / --clock         # which clock
  --emulator             # browser emulator instead of a clock
  --listen ADDR          # button listener, default <routed-local-ip>:7311
  --yes                  # do not ask before changing /dev.json and rebooting
pixie run --reset        # restore a clock after a crashed run (§6.6)
```

### 6.2 Display: frames as notifications

Frames are pushed as notifications (F3), not as a custom app:

```json
{"draw":[{"db":[0,0,32,8,[...]]}], "stack": false, "duration": 3,
 "hold": false, "wakeup": true}
```

- Each push replaces the previous notification and restarts its 3 s
  timer. The **sender** (§6.3) re-sends the last frame when 1 s has passed
  since its last successful frame push (keepalive); the loop is not
  involved. Keepalives report no frame status (they never pause the
  game) and are attempted at most once per second. While the loop runs,
  no control requests are made (they happen only in start and restore).
- `wakeup: true` shows frames even if the display was switched off (F19).
- On exit the runtime does not dismiss (that would cut a final sound or
  remove a newer foreign notification, F18); the last frame expires
  within 3 s. The clock then returns to the app it was
  showing (with rotation off it stays there, F18).
- If pixie dies, the last frame expires within 3 s and the clock shows its
  normal apps again. This replaces `lifetime` (F11).
- Notifications are never saved, so there is no flash wear (F1).
- Rotation and built-in apps are not touched.
- `stack:false` overwrites any other notification showing (F17); while
  `run` is active, notifications from other sources (e.g. Home Assistant)
  replace the one showing (it is lost, even if held); stacked ones wait
  and show after `run` ends. Documented in
  `pixie run --help`.
- Frames never carry `rtttl`/`sound` (F16).
- Hardware check H1 (§11.2) confirms that a replaced notification does
  not flicker, replay a transition, or re-trigger sound. If it fails, the
  fallback is a custom app with `save` absent, rotation off via the
  manifest, `/api/switch` to it, and crash cleanup by `--reset` only;
  the spec is updated before that code is written.
- A push that returns HTTP 500 is a frame error (F2): logged once, counted
  toward the 5 s failure exit (§6.6).

### 6.3 Scheduling requests to the clock (F15)

`adapter/awtrixhttp` owns one sender goroutine per clock. While `run` is
active, every request pixie makes to that clock goes through it, one at a
time, highest priority first:

| Kind | Policy | Priority |
|---|---|---|
| control (settings, `/dev.json`, manifest files, reboot) | FIFO, caller waits for the result | 0 (first) |
| sound | queue of 1; a newer sound replaces an unsent one | 1 |
| frame | single-slot mailbox: a newer frame replaces an unsent one | 2 |
| sensors | `GET /api/stats` at most every 10 s, skipped while a frame waits | 3 |

The app loop never blocks on the clock. The sender reports
`FrameWaiting` and `FrameDone{Err}` to the loop (§6.7).

Sounds are always sent with `POST /api/rtttl`, never attached to frames
(F16). `core/rtttl` computes each melody's duration; the sender does not
send a new sound until the previous one has finished (plus 50 ms), and a
newer sound replaces a waiting one. So the death sound after an eat sound
plays after it, and a burst of eat sounds collapses to the latest.

No HTTP keep-alive is assumed (F15); every request opens a connection.

Rules:

- Timeouts per request: frame 2 s, sound 2 s, sensors 2 s, control 5 s
  (reboot polling has its own 30 s budget).
- Frame status: `FrameWaiting` when a frame enters the empty mailbox,
  `FrameDone` when the frame that was last enqueued has been delivered
  (or failed). Other kinds report nothing. The stall timer (§6.7) is
  armed on `FrameWaiting`, so a frame stuck behind a sound or sensor
  read also pauses the game.
- A sound waiting for the previous melody to end does not block: the
  sender picks the highest-priority request that is *ready*.
- Sensors are skipped while a frame waits, but a read is forced if the
  last one is more than 30 s old.
- Restore (§6.6) does not go through the sender: the loop stops the sender
  first, cancelling any in-flight request (at most 1 s wait), then restores with
  its own client.

### 6.4 Input: the button callback

**Callback URL.** `http://<local-ip>:<port>/b/<token>`: the local IP is
the one that routes to the clock (UDP "connect", no packets sent),
recomputed at every start; the port comes from `--listen` (default 7311);
the token is 128 random bits stored per clock in config. The token is not
a secret (anyone on the LAN can read `/dev.json` from the clock); it only
stops blind spoofing and identifies pixie's own callbacks.

**Reading `/dev.json`.** HTTP 404 means an empty document. A document
that does not parse stops `run` before anything changes. All unknown keys
are kept (§5.1).

**Who owns the callback.** A callback URL whose path starts with `/b/` is
pixie's. If it is pixie's and differs from ours (other host, or our IP
changed), `run` treats it as stale unless the run file (§6.6) shows that
run as live.

**Install policy** (decided by hardware check H4):

- **Policy A (keep installed)**: if an unreachable callback stalls the clock < 300 ms per edge, the
  callback stays installed after `run` exits. Later runs from the same
  host and network need no reboot. `pixie run --uninstall` (refuses if a
  run is live; restores `button_callback` from `/dev.json.pixie-bak`, or
  removes the key; reboots; then deletes the backup) removes it
  (one reboot).
- **Policy B (per session)**: otherwise the callback is installed at start and removed at exit (two
  reboots per session), and the README recommends an always-on host (e.g.
  a Raspberry Pi), which makes the stall moot.

**Listener.** Binds only the routed local address; accepts only
`POST /b/<token>` with body ≤ 64 bytes from the clock's IP, and
`GET /b/<token>/alive` from anyone (liveness, §6.6); read timeout 2 s;
anything else gets 404. The handler never waits on the app: it puts the
edge in a buffered channel (64 edges) and answers 200 at once (the clock
is blocked until it does, F5). If the buffer is full the edge is
dropped and `core/gesture` is told to reset its state (all buttons
released), since a lost edge would otherwise corrupt it. The source IP is
the clock's address as resolved at start; if pushes start failing,
pixie re-resolves it (§5.5) and updates the check.

**Input check.** After any reboot that installs the callback, `run` shows
"Press any button" on the clock and waits 15 s for the first callback. On
timeout it prints a firewall hint (`firewalld`/`ufw` command for the
port), restores the clock (§6.6) and exits with an error. With the
callback already installed and no reboot, the same check runs but only
warns.

**Why not MQTT.** AWTRIX also reports buttons over MQTT without a
blocking HTTP call, but that needs a broker and a broker configuration on
the clock (also a reboot). It is the natural upgrade path behind the
same `port.Input` and is out of scope for this round.

### 6.5 Button semantics

Buttons are mapped by the names the firmware sends, which already follow
the screen rotation (F20), so Left is always the button on the left as
the user sees the screen.

`core/gesture` turns raw edges into events, with the runtime's clock
supplying times:

- Left, Right: `Press` on press (sent immediately), `Repeat` every 150 ms
  after 400 ms held, `Release`.
- Select: nothing on press. `Tap` on release before 600 ms. At 600 ms held
  the runtime consumes `LongPress` itself: inside an app it returns to the
  Desktop; inside the Desktop it does nothing. Apps never see Select
  `Press` or `LongPress`.

Each event carries `Player` (0 locally) and the tick number `T` at which
the runtime applies it (§7.4). It carries no wall time.

### 6.6 Run state, concurrency and crash recovery

**Run file.** `/pixie-run.json` on the clock:

```json
{"run_id": "<128-bit hex>", "owner": "laptop:4242",
 "alive": "http://10.4.102.7:7311/b/<token>/alive",
 "phase": "starting|running|stopping",
 "blockn_before": false, "callback_before": ""}
```

It is an intent log: written before anything it describes is changed.

**Liveness.** A run is live if `GET <alive>` answers 200 within 1 s; the
listener answers only while its run is in progress, and it starts before
the run file is written. Nothing else (e.g. `/api/stats` `app`) is used.
If the check fails once, it is retried once after 2 s.

**Start sequence.** Each step happens only if the previous one succeeded;
on failure, the restore below runs for whatever was already changed.

1. Read settings, `/dev.json`, `/pixie-run.json`. If a run file exists
   and is live, stop with an error naming its owner (there is no takeover
of a live run).
   If it exists and is not live, it is a leftover; if its phase is
   `running` (the owner may be alive but unreachable from here), ask
   for confirmation even with `--yes`. Use its `*_before`
   values (do not re-read them from the clock, which still has the dead
   run's settings).
2. Decide the before-values: from a leftover, inherit them; otherwise
   read them now. A `callback_before` that is pixie's
   (path `/b/`) is treated as absent; if `/dev.json.pixie-bak` exists,
   its `button_callback` is used instead.
3. Ask for confirmation if a reboot is needed (unless `--yes`).
4. Start the listener (needed for liveness and input).
5. Write the run file with `phase: starting`, then read it back; if its
   `run_id` is not ours, another start won the race: stop the listener
   and exit with an error, changing nothing.
6. Set `BLOCKN: true`.
7. If the callback must change: back up `/dev.json` to
   `/dev.json.pixie-bak` (first time only), write `/dev.json`, reboot,
   wait for the clock.
8. Input check (§6.4).
9. Re-read the run file (abort as in 5 if not ours), then rewrite it with
   `phase: running`. Start the loop.

All waits in start and restore (liveness 1 s and retry, 15 s input check,
reboot polling, the 5 s failure exit) use `port.Time` deadlines, so they
run under fake time in tests. Where a question must be asked but there
is no terminal, `run` fails with the `--reset` hint instead.

**Restore** (clean exit, failed start, `--reset`) runs under its own
context, not the cancelled run context. Steps, in order:

1. Stop the sender (cancelling any in-flight request).
2. Re-read the run file. If the read fails, stop here and print the
   `--reset` hint. If its `run_id` is not ours (own run), or it is live
   (`--reset`), stop here without changing anything.
3. (No dismiss: dismissing would cut a final sound and could remove a
   newer foreign notification. The last frame expires within 3 s.)
4. Set `phase: stopping`.
5. Set `BLOCKN` to `blockn_before` (missing field: leave it).
6. If the install policy removes the callback: restore `callback_before`
   in `/dev.json`, reboot, wait for the clock; only then delete
   `/dev.json.pixie-bak`.
7. Delete the run file, but only if steps 5–6 all succeeded.

On any failure, the remaining steps that do not depend on it are still
tried, the run file stays (`phase: stopping`), and the `--reset` hint is
printed. Running restore again is safe.

The first Ctrl+C cancels the run context and starts the restore; a
second Ctrl+C cancels the restore context and prints the `--reset` hint.

**Exit triggers.** Ctrl+C or SIGTERM, `Exit` from the Desktop, or 5 s of
consecutive push failures.

**Crash.** The display recovers by itself (§6.2). `BLOCKN` (persisted, F7)
keeps the buttons dead until a restore:

- `pixie run --reset` performs the restore from the run file. If there is
  none but a pixie callback is installed, it removes the callback and
  sets `BLOCKN: false`; with no run file and no pixie callback it
  changes nothing and says so.
- Any other pixie command that opens an AppHost and finds a **live** run
  file refuses to change the clock (read-only commands still work) and
  names the owner.
- Any pixie command that opens an AppHost and finds a run file that is
  not live prints one line: "A crashed pixie run left the buttons
  blocked; run: pixie run --reset". It does not restore by itself.
- `run` prints "If pixie crashes, run: pixie run --reset" at start.
- Without pixie, the clock can be fixed from its web UI (settings) or by
  reflashing; the README says how.

### 6.7 The loop (`usecase/run`)

```
loop:
  select {
  case raw := <-input.Raw():      for ev in gest.Feed(raw, ms(t.Now())): apply(ev)
                                  re-arm gestTimer from gest.NextDeadline()
  case <-gestTimer.C:             for ev in gest.Fire(ms(t.Now())): apply(ev)
                                  re-arm gestTimer from gest.NextDeadline()
  case <-tick.C:                  if !stalled { deliver(Tick{N}); N++ }
                                  re-arm tick with app.TickEvery()
  case <-inputReset:              gest.Reset()
  case s := <-sender.Status():    FrameWaiting → arm stallTimer(250ms)
                                  FrameDone    → stop stallTimer; stalled = false
  case <-stallTimer.C:            stalled = true
  case r := <-sensors:            if !app.Deterministic { deliver(r) }
  case <-wallTimer.C:             if !app.Deterministic { deliver(WallTime) }
  case <-ctx.Done():              restore; return
  }
  after each deliver: run effects; if View changed → sender.Frame(f)
```

- `t` is the `port.Time` (fake in tests).
- One goroutine calls the app.
- Input is applied on arrival, stamped with the current tick N (it
  applies before `Tick{N}`).
- **Stall pause**: from 250 ms after a frame started waiting until it is
  delivered, no
  `Tick` is delivered; input still is. The tick counter does not advance,
  so a frozen display never hides moves.
- Tick numbering: N starts at 0 when an app is launched or resumed
  (after any hint, §7.2) and counts that app's ticks only.
- `TickEvery()` is re-read after every `Update`; the runtime clamps it to
  ≥ 125 ms (F14).
- Tested with fake time, fake input and a slow fake sender.

### 6.8 Emulator

`--emulator` serves a page that draws frames streamed over Server-Sent
Events, maps keys (←, ↓/Enter/Space as Select, →) to raw button edges
posted back, plays RTTTL with Web Audio, and returns fixed sensor values.
It implements the same ports, so Snake and the Desktop run unchanged. The
existing GIF preview becomes a mode of the emulator.

### 6.9 Latency

Button press → clock's blocking POST to pixie (~20–60 ms) → applied on
arrival → frame push (~117 ms average, up to ~900 ms on spikes) →
displayed. Apps that act on input immediately (Desktop): **150–250 ms
typical, up to ~1 s on spikes**. Apps that act on the next tick (Snake)
add up to one tick period: **about 150–550 ms**. That is playable for
Snake at ≤ 6 moves/s; §7.3 is set accordingly.
Every press and release also stalls the clock's own rendering for one
round trip (F5); with a host on the LAN that is tens of milliseconds.

## 7. Apps

### 7.1 The App interface (`core/appkit`)

```go
type App interface {
    TickEvery() int                // ms between Ticks (runtime clamps)
    Init() []Effect
    Update(msg Msg) []Effect
    View(f *frame.Frame)           // draws into f; pure and cheap
}

type Msg interface{ msg() }
// Tick{N int}; input.Event; Resumed{};
// only for Deterministic == false apps:
//   Sensors{Lux, TempC, Humidity int}; WallTime{Hour, Minute, Second int}

type Effect interface{ effect() }
// PlaySound{RTTTL}, Launch{ID}, Exit{},
// Store{Key, Value string}, Log{Text}

type Info struct {
    ID, Name      string
    Icon          sprite.Sprite
    Deterministic bool            // false if it uses WallTime or Sensors
    New           func(seed uint64, saved map[string]string) App
}
```

Saved data (config `data`, keys prefixed with the app ID) is passed to
`New` once, before `Init`. It is local and must only affect what is shown
(e.g. a best score), never game state; in multiplayer it is not
replicated. `Store` writes it back.

`appkit.Registry` holds `Info`s in a fixed order. The runtime handles
`Launch`, `Exit` (back to Desktop, or ends `run` from the Desktop),
`Store`, and the long-press return (§6.5).

### 7.2 Desktop

- Layout: selected app's icon at x 0–7; its name in pixie's small font at
  x 9–31 (about 5–6 characters), scrolling if it does not fit.
- Left/Right (and Repeat) move the selection, wrapping; the change is
  immediate (no animation; at ≤ 8 fps a slide would be one frame).
- Select Tap launches the selected app; the Desktop gets `Resumed` when
  the app exits.
- Entries: every registered app except the Desktop, then "Quit" (with a
  door icon), which ends `run`.
- The first time an app is launched in a session, the runtime shows
  "hold OK = back" for 2 s before the app starts; input during the hint
  is discarded, and the app's tick 0 starts after it.
- The Desktop is a normal (deterministic) app; only the Select
  long-press is runtime state.

### 7.3 Snake

- 32×8 board, wrapping at the edges.
- Left turns counter-clockwise, Right turns clockwise (relative steering).
  At most one turn per tick is applied; a second turn in the same tick is
  queued for the next (one slot).
- Speed: tick period starts at 300 ms (3.3 moves/s) and drops by 10 ms
  per food to a minimum of 170 ms (≈ 6 moves/s). Integer milliseconds
  only.
- Start length 3, heading right, at row 3.
- Food: a random free cell from a `prng.PCG32` seeded with the `seed`
  given to `New`. If no cell is
  free, the player wins.
- Death on self-collision: the body blinks for 1 s, death sound, then the
  score (length − 3) and best score are shown; Select Tap restarts.
- Best score: read from `saved["snake.best"]` in `New`, `Store` on a new
  best.
- Select Tap during play pauses and resumes (shows "II"); ticks still
  count but the snake does not move.
- Sounds: one short RTTTL on eat, one on death.

### 7.4 Determinism and multiplayer seams

Lockstep model: every participant runs the same app with the same seed
and applies the same ordered stream of `(T, Player, Event)`; ticks are
numbered, not timed. To make that possible now:

- Apps see no wall time, no sensors and no floats (§3.1, §7.1);
  randomness is `core/prng`, stable across Go versions.
- Order within a tick: all events stamped T (in stream order), then
  `Tick{T}`.
- Tick periods (`TickEvery`) only change in response to `Update`, so
  every peer computes the same schedule; in multiplayer the hub, not the
  local timer, decides when tick T is complete.
- Saved data never affects game state (§7.1).
- The Select long-press is runtime state and never enters the stream.
  Desktop navigation is not replicated: multiplayer sessions start inside
  a game, not from the Desktop.
- `Deterministic: false` apps (Clock face) are single-player only.
- `port.Hub` (interface only):
  ```go
  type Hub interface {
      Join(ctx context.Context, room, app string, seed uint64) (Session, error)
  }
  type Session interface {
      Send(ev input.Event) error             // local input
      Steps() <-chan Step                    // Step{T int; Events []input.Event}
      Close() error
  }
  ```
- Each deterministic app has a test that runs it twice with the same seed
  and input script and compares every frame, and once with a different
  seed to prove the seed matters.

### 7.5 Clock face

Shows `WallTime` (sent by the runtime every second, computed by
`core/tz` from the POSIX TZ string read from the clock's settings, which
`ClockInfo.Zone` carries) and, on Select Tap, the latest `Sensors` (temperature,
humidity, lux) for 3 s. `Deterministic: false`. It exists to prove the
sensors and wall-time paths. Brightness control is left out: every
settings write goes to flash (F21), and the firmware's auto-brightness
already uses the light sensor.

## 8. Firmware seam (later)

App cores depend only on `core`. A later firmware target can port chosen
cores to C++ inside an AWTRIX fork, or add a fast "remote display"
protocol (UDP frames and button events) to a fork and replace the
`Display`/`Input` adapters. Nothing in this round depends on which.

## 9. Limits

- Push rate ~8 fps average, spikes to ~0.9 s (F14). Default frame cap:
  8 fps. Pushes are strictly sequential (F15).
- Every push is a full frame: a partial draw would show on black (F18),
  so there are no diff pushes on the notification transport.
- Notifications are capped by estimated JSON pool size (F2, §5.1).

## 10. Compatibility and migration

- Module path: `github.com/connorcarpenter/pixie`. README install lines
  change accordingly.
- Commands keep their names and flags: `flash`, `setup`, `demo`, `demo
  stop`, `message`, `message stop`, `device health`, `doctor`. New:
  `notify`, `apps list|stop`, `clocks`, `icons`, `run`.
- Clocks set up by older pixie (no manifest) keep working (§5.2), and
  older pixie binaries can still rewrite `/pixie.json` without breaking
  newer ones (run state is in its own file).
- Legacy icon files (`/ICONS/pixie.gif`, `/ICONS/message.gif`) are deleted
  by `apps stop` and replaced on the next `demo`/`message`.
- Tests whose expected pixels come from the old RNG (snow) are
  re-recorded when scenes move to `core/prng`; their properties stay.
- Existing tests are moved, not dropped; a test may be rewritten only if
  the behaviour it checks moved to another layer, and the plan names it.

## 11. Testing

### 11.1 Automated

- Core: table tests; golden frames as text art in testdata; .pix parser
  errors with line numbers.
- Apps: determinism tests (§7.4); scripted play tests (Snake eats, turns,
  dies, wins on a tiny board; Desktop launches and resumes).
- Protocol: builders compared with expected JSON; parsers fed captured
  responses (stats from the real clock in testdata).
- Adapters: fake AWTRIX and stock clocks (`httptest`), fake FIND_AWTRIX
  responder on loopback, temp-dir config, button listener tests (token,
  source IP, size limits).
- Use cases and the runtime: in-memory port fakes, fake time, a slow fake
  sender.
- `internal/archtest` (§3.1).

### 11.2 Hardware checks (owned by the plan, done on the real clock)

| ID | Check | Decides |
|---|---|---|
| H1 | Notification frames at 8 fps with `stack:false`: no flicker, no transition, no re-sound; expiry returns to apps in ≈3 s; `wakeup` shows frames with the display off; fps on `/api/notify` (F14). | §6.2 approach vs fallback |
| H2 | `rtttl` on a replacing notification plays once and is not cut by the next frame. | §6.3 sound attach vs separate |
| H3 | Hash-named icons show the new icon without reboot. | §5.3 |
| H4 | `/dev.json` `button_callback` takes effect after reboot (F6) and posts as in F5 (confirm `state=1` is press); with the host unreachable (and with the port firewalled), the stall per press. | §6.4 install policy |
| H5 | The largest notification accepted vs `PoolCost` (F2). | §5.1 caps |
| H6 | `BLOCKN` blocks long and double Select (F7) and survives reboot (persisted by F21); a 600–1000 ms Select hold does nothing on the firmware side. | §6.6 wording |
| H7 | `FIND_AWTRIX` broadcast gets a reply on port 4211 (F12). | §5.5 step 2 |

Each result is recorded in this spec (§1.2 table) before the dependent
code is merged, with one exception: H4, H6 and the H1 wakeup part need the user
present, so `adapter/buttons` and `pixie run` may merge first behind
policy B with F5/F6/F7/F19 marked unconfirmed. Until they pass, the README
and `run --help` say button input is unverified on hardware.

## 12. Open questions

1. Should the Desktop also list saved non-interactive apps (`message`,
   `demo`) to show them? Proposed: not now.
2. MQTT input (§6.4) would remove the blocking callback and the reboots;
   revisit after H4.
3. A real `port.Hub` adapter (relay server or peer-to-peer) and how a
   session agrees on the seed and the tick rate; the lockstep driver and
   its fake-hub test exist (`usecase/lockstep`).
4. The emulator's message preview uses pixie's font, not the AWTRIX one;
   embedding the AWTRIX font would make it exact.
