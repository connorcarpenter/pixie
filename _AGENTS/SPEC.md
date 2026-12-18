# pixie: architecture spec

Status: draft, revision 2 (after review round 1). Owner: Connor.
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
| F1 | `POST /api/custom?name=N` with JSON creates or updates app N; an empty body deletes it. `save: true` writes it to flash; docs warn against saving frequently updated apps. | docs/api.md:152–210 |
| F2 | `draw` supports `dp`, `dl`, `dr`, `df`, `dc`, `dfc`, `dt`, `db` (bitmap: x, y, w, h, 24-bit color ints). The draw string is re-parsed into an 8 KB JSON document on every rendered frame; a larger payload fails silently. | src/DisplayManager.cpp:2340–2450 |
| F3 | `POST /api/notify` accepts `draw`, `duration` (s), `hold`, `rtttl`, `sound`, `stack`. With `stack: false` the new notification replaces `notifications[0]` and its start time is reset to now. Without `hold`, a notification expires `duration` seconds after its start time and the clock returns to its apps. | src/DisplayManager.cpp:765–1025 |
| F4 | `GET /api/stats` returns `lux`, `temp`, `hum`, `bat`, `bri`, `app` (`"Notification"` while one shows), `uid`, `version`, `ip_address`. | live clock, src/DisplayManager.cpp:1006 |
| F5 | Buttons: if `button_callback` is set in `/dev.json`, every press **and** release is sent as a synchronous `HTTPClient.POST` (`button=left|middle|right&state=0|1`) from the main loop. While it runs, the clock does nothing else; if the host is unreachable, it blocks until the TCP connect timeout. | src/ServerManager.cpp:393–433, src/PeripheryManager.cpp:455–470 |
| F6 | `/dev.json` holds many boot-time options and is read at boot only. The loader is not vendored; the claim rests on docs. **(hw)** | docs/dev.md:5–41 |
| F7 | `BLOCKN` (in `/api/settings`, persisted to flash) stops the buttons from acting on the clock: no app navigation, no notification dismiss, no menu (long Select), no display off (double Select). Callbacks are still sent. | src/PeripheryManager.cpp:132–230, src/DisplayManager.cpp:2038,2128 |
| F8 | Without `BLOCKN`, Select dismisses the current notification, long Select opens the settings menu, double Select turns the display off. | src/DisplayManager.cpp:1388–1412, src/PeripheryManager.cpp:188–230 |
| F9 | `POST /api/rtttl` plays an RTTTL string; `POST /api/sound` plays a saved melody. | docs/api.md:81–92 |
| F10 | `ATRANS` plus `TIM`, `DAT`, `HUM`, `TEMP`, `BAT` turn app rotation and the built-in apps on or off. | docs/api.md |
| F11 | Custom app `lifetime` is checked only when a transition to the next app finishes, so it never fires while rotation is off. | src/DisplayManager.cpp:1247 |
| F12 | mDNS: hostname `HOSTNAME`, services `_http._tcp` and `_awtrix._tcp` on port 80, TXT `id` (unique ID), `name`, `type=awtrix3`. | src/ServerManager.cpp:259–270 |
| F13 | A new GIF under an existing icon file name is not picked up until reboot. | existing pixie behaviour (reason `demo` reboots) |
| F14 | Full 32×8 `db` frame pushes via `POST /api/custom`, sequential: 40 frames in 4.68 s = 8.6 fps average (117 ms per request), worst single request 868 ms. | live clock, 2026-12-17, −66 dBm |
| F15 | The ESP32 web server handles one request at a time. | src/ServerManager.cpp (WebServer, single-threaded loop) |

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

| Package tree | May import |
|---|---|
| `internal/core/...` | standard library (minus the banned list below), `golang.org/x/net/dns/dnsmessage`, other `internal/core` |
| `internal/apps/...` | standard library (minus banned), `internal/core/...` |
| `internal/port` | standard library, `internal/core/...` |
| `internal/usecase/...` | standard library, `core`, `apps`, `port` |
| `internal/adapter/...` | anything except `usecase`, `cli`, other adapters' internals |
| `internal/cli`, `cmd/...` | anything |

Banned imports in `core` and `apps`: `net`, `net/http`, `os`, `os/exec`,
`io/fs` (except via values passed in), `syscall`, `unsafe`, `sync`,
`crypto/rand`, `math/rand` (v1), `log`, `github.com/...` (any third party
except dnsmessage in `core/discovery`).

Banned calls in `core` and `apps` (checked on the AST):
`time.Now`, `time.Since`, `time.Until`, `time.Sleep`, `time.After`,
`time.Tick`, `time.NewTimer`, `time.NewTicker`, `time.AfterFunc`, and
package-level `math/rand/v2` functions (`rand.IntN`, `rand.Int`, …);
`rand.New` and `rand.NewPCG` are allowed. `time.Time` and `time.Duration`
values are allowed in `core`.

Extra rules for `apps` (lockstep, §7.4): no `float32`/`float64` types or
literals with a fractional part; no `time.Time` (apps see tick numbers).
Map iteration order cannot be caught statically without type checking;
the per-app determinism test (§7.4) catches it in practice.

`internal/archtest` enforces all of the above with `go/parser` and
`go/ast` and fails with file:line for each violation.

### 3.2 Sans-IO, concretely

- **Time** reaches cores as values. Apps see `Tick{N}` with a fixed tick
  period declared by the app; only the runtime reads the wall clock.
- **Randomness** comes from a `*rand.Rand` (math/rand/v2, PCG) owned by
  the state and seeded through the constructor (`New(seed)`).
- **Effects** leave as values (`[]Effect`) that the runtime executes.
- **Protocols**: `core/awtrix` builds `Request{Method, Path, ContentType,
  Body}` values and parses response bytes; `adapter/awtrixhttp` sends
  them. The same split applies to stock firmware and mDNS.

## 4. Packages

```
cmd/pixie/                     main
cmd/gengifs/                   regenerates gifs/ from scenes

internal/core/
  frame/      Frame (32×8 RGB), Color, drawing (pixel, line, rect, blit,
              text), Equal, Diff (bounding box), Bitmap() []uint32
  font/       the two existing pixel fonts as data + glyph lookup
  sprite/     Sprite (frames + delays); .pix parser (§5.6); GIF encode
              and decode (image/gif is pure)
  scene/      Christmas scenes, on frame/font/sprite
  input/      Button, Edge, Event; the press/tap/long-press/repeat state
              machine (§6.5)
  appkit/     App interface, Msg, Effect, Registry (§7.1)
  awtrix/     typed protocol (§5.1), request builders, parsers, the
              manifest model and its pure decision functions (§5.2, §6.6)
  stock/      stock protocol: form parse/build, zone table
  tz/         POSIX TZ from TZif footer bytes
  health/     pure checks: typed status values → []Result
  discovery/  mDNS query build/parse, /24 enumeration from given prefixes

internal/apps/                 interactive apps (pure, on appkit)
  desktop/  snake/  clockface/

internal/port/
  clock.go      Clock, AppHost, ClockOpener (§5.4)
  runtime.go    Display, Input, Sound, Sensors (§6)
  discover.go   Discoverer
  config.go     ConfigStore
  flasher.go    Flasher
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
  discovery/    mDNS over UDP and the /24 HTTP scan → Discoverer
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
`{"db":[x,y,w,h,[...]]}` and friends. A builder rejects draw arrays whose
JSON exceeds 6 KB (F2 limit is 8 KB for the whole document).

Request builders return `Request`; parsers take `[]byte`. No
`map[string]any` crosses a package boundary.

### 5.2 Only-app manifest (item 2)

Behaviour from commit e2b6cfd is kept and moved:

- `core/awtrix.Manifest` (JSON in `/pixie.json` on the clock):
  ```json
  {"only": ["message"],
   "run": {"owner": "host:pid", "since": "RFC3339",
           "blockn_before": false, "callback_before": ""}}
  ```
- Pure functions decide, given the manifest, current settings and an
  operation (show only / show shared / stop / run start / run end), the
  new manifest and the settings to write. A clock without a manifest is
  seeded from its settings (rotation off ⇒ legacy `pixie` demo).
- Writes are read-modify-write with no lock on the clock. Races are
  limited by §6.6 (a second `run` refuses to start) and are otherwise
  accepted: two people running `message` at the same moment on one clock
  is out of scope.
- `pixie apps list` shows custom apps in rotation (`GET /api/loop`) and
  marks pixie's and "only" ones. `pixie apps stop <name>` replaces the
  per-command `stop`s; `demo stop` and `message stop` stay as aliases.

### 5.3 No reboot for icons (item 3)

Icons are uploaded as `/ICONS/<app>-<hash8>.gif` (first 8 hex chars of
SHA-256). A changed icon is a new file name, so F13 does not apply and
`demo`/`message` stop rebooting. After the app points at the new icon,
other `/ICONS/<app>-*.gif` files and legacy `/ICONS/<app>.gif` are
deleted. Hardware check H3 (§11.2) confirms; if the firmware still shows
stale icons, the reboot stays and this item is dropped.

### 5.4 Firmware ports (item 4)

```go
// port.Clock: what both firmwares do. Adapters hide the differences
// (AWTRIX: POSIX TZ + NTP; stock: fixed offset table).
type Clock interface {
    Info(ctx) (ClockInfo, error)          // kind, version, host, id, name
    Status(ctx) (ClockStatus, error)      // typed raw values for checks
    SetZone(ctx, tz.Zone) error
    SetFormat(ctx, DisplayFormat) error   // 12/24 h, date order, °F/°C, week start
}

// port.AppHost: AWTRIX 3 only.
type AppHost interface {
    Clock
    ShowApp(ctx, name string, app awtrix.CustomApp, icon []byte, only bool) error
    StopApp(ctx, name string) error
    ListApps(ctx) ([]AppInfo, error)
    Notify(ctx, awtrix.Notification) error
}

type ClockOpener interface {
    Open(ctx, Target) (Clock, error)      // Target: --ip, --clock, or default
}
```

`core/health` turns `ClockStatus` (and a separately gathered local `Env`:
time-API reachability, host time zone) into `[]Result`. Use cases that
need apps call `usecase.NeedAppHost(clock)`, which returns `ErrNeedsAwtrix`
with the flash hint. No use case branches on firmware kind.

### 5.5 Discovery and remembered clocks (item 5)

Lookup when no `--ip` is given:

1. `--clock <name>` or the config's default clock, if `Info` answers
   within 1 s.
2. mDNS: a one-shot query for `_awtrix._tcp.local` PTR sent from an
   ephemeral UDP port to `224.0.0.251:5353` (QU bit set, so responders
   may answer unicast; this coexists with avahi). Wait 1.5 s. If a
   remembered clock's `id` (TXT `id`) appears at a new address, the config
   is updated.
3. The /24 HTTP scan (stock firmware has no mDNS).

Config, `os.UserConfigDir()/pixie/config.json`, written atomically
(temp file + rename):

```json
{ "clocks": [ {"id": "awtrix_0e3e64", "name": "awtrix_0e3e64",
               "host": "10.4.102.30", "kind": "awtrix3"} ],
  "default": "awtrix_0e3e64",
  "scores": { "snake": 12 } }
```

- After a command succeeds, the clock it used becomes the default.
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
  --force                # take over a run another host left behind
pixie run --reset        # restore a clock after a crashed run (§6.6)
```

### 6.2 Display: frames as notifications

Frames are pushed as notifications (F3), not as a custom app:

```json
{"draw":[{"db":[0,0,32,8,[...]]}], "stack": false, "duration": 3,
 "hold": false}
```

- Each push replaces the previous notification and restarts its 3 s
  timer. While the frame is unchanged, the runtime re-sends it every 1 s
  as a keepalive.
- If pixie dies, the last frame expires within 3 s and the clock shows its
  normal apps again. This replaces `lifetime` (F11).
- Notifications are never saved, so there is no flash wear (F1).
- Rotation and built-in apps are not touched.
- Hardware check H1 (§11.2) confirms that a replaced notification does
  not flicker, replay a transition, or re-trigger sound. If it fails, the
  fallback is a custom app with `save` absent, rotation off via the
  manifest, `/api/switch` to it, and crash cleanup by `--reset` only;
  the spec is updated before that code is written.

### 6.3 Scheduling requests to the clock (F15)

`adapter/awtrixhttp` owns one sender goroutine and one HTTP keep-alive
connection per clock. Everything that talks to the clock during `run`
goes through it:

| Kind | Policy | Priority |
|---|---|---|
| frame | single-slot mailbox: a newer frame replaces an unsent one | 2 |
| sound | queue of 1; a newer sound replaces an unsent one | 1 (first) |
| sensors | `GET /api/stats` at most every 10 s, skipped if a frame is waiting | 3 |

The app loop never blocks on the clock. The sender reports
`PushStarted`/`PushDone` to the loop (for §6.7 stall handling).

Sound is attached to the next frame's notification as `rtttl` when one is
pending; otherwise sent with `POST /api/rtttl`. Hardware check H2 decides
between "attach" and "always separate".

### 6.4 Input: the button callback

1. `run` computes the callback URL: the local IP that routes to the clock
   (UDP "connect" to the clock, no packets sent), port from `--listen`
   (default 7311), and a random 128-bit token path:
   `http://10.4.102.7:7311/b/<token>`. The token is kept in config per
   clock so the URL is stable across runs on the same host and network.
2. `run` reads `/dev.json`. If it does not parse, `run` stops with an
   error and changes nothing. Otherwise it saves a backup as
   `/dev.json.pixie-bak` (first time only), sets `button_callback` (keeping
   every other key, §5.1) and records the previous value in the manifest's
   `run.callback_before`.
3. Because `/dev.json` is read at boot (F6), `run` reboots the clock after
   changing it. It asks first unless `--yes`.
4. On exit, `run` restores `button_callback` to `callback_before`
   (normally absent) and reboots again, because a callback to a host that
   is gone blocks the clock for the TCP connect timeout on every press and
   release (F5). Hardware check H4 measures that stall; if it is short
   (< 300 ms), the restore-and-reboot on exit becomes opt-in
   (`--restore-callback`), and the spec is updated.
5. The listener binds only the routed local address, accepts only
   `POST /b/<token>`, bodies ≤ 64 bytes, and source IP equal to the clock;
   read timeout 2 s. Anything else gets 404 and is dropped. (The LAN is
   trusted for availability; the token stops casual spoofing.)
6. If another host's callback is configured (`callback_before` is a URL
   that is not ours and a non-stale run entry exists), `run` refuses
   unless `--force` (§6.6).

### 6.5 Button semantics

`core/input` turns raw edges into events, with the runtime's clock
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

- Start: read the manifest. If `run` exists and is **live** (`/api/stats`
  `app` is `"Notification"`), refuse unless `--force`. If it exists and is
  stale, recover it (below) first.
- Start writes `run = {owner, since, blockn_before, callback_before}`,
  sets `BLOCKN: true`, then configures the callback (§6.4).
- Clean exit (Ctrl+C, `Exit` effect, push failures for 5 s): stop pushing,
  restore `BLOCKN` to `blockn_before`, restore the callback (§6.4),
  delete `run` from the manifest. Each step is attempted even if an
  earlier one fails; failures are printed with the `--reset` hint.
- Crash: the display recovers by itself (§6.2), but `BLOCKN` (persisted,
  F7) keeps the buttons dead and the callback may stall the clock (F5).
  Recovery:
  - `pixie run --reset` performs the clean-exit restore from the manifest.
  - Every pixie command that opens an AppHost checks for a stale `run`
    entry and, if found, prints one line and performs the same restore.
  - `run` prints "If pixie crashes, run: pixie run --reset" at start.
  - The clock can always be recovered without pixie by the web UI
    (settings page) or by reflashing; documented in the README.

### 6.7 The loop (`usecase/run`)

```
loop:
  select {
  case raw  := <-input.Raw():   events := buttons.Feed(raw, now)
                                for ev in events: apply(ev)   // immediately
  case <-tick:                  if !stalled { app.Update(Tick{N}); N++ }
  case r := <-sensors:          app.Update(Sensors{...})
  case s := <-sender.Status():  stalled = s.InFlight > 250ms
  case <-ctx.Done():            cleanup; return
  }
  run effects; if View changed → sender.Frame(f)
```

- One goroutine calls the app; the app is never called concurrently.
- Input is applied on arrival, not on the next tick.
- **Stall pause**: while a push has been in flight > 250 ms, ticks are not
  delivered to the app (the game freezes with the display instead of
  moving blind). Input still updates state.
- The app's tick period comes from the app (`App.TickEvery()`), and the
  runtime clamps it to ≥ 125 ms (8 fps, F14) for apps whose frames change
  every tick.
- Tested with fake time, fake input and a fake sender that can be made
  slow.

### 6.8 Emulator

`--emulator` serves a page that draws frames streamed over Server-Sent
Events, maps keys (←, ↓/Enter/Space as Select, →) to raw button edges
posted back, plays RTTTL with Web Audio, and returns fixed sensor values.
It implements the same ports, so Snake and the Desktop run unchanged. The
existing GIF preview becomes a mode of the emulator.

### 6.9 Latency

Button press → clock's blocking POST to pixie (~20–60 ms) → applied on
arrival → frame push (~117 ms average, up to ~900 ms on spikes) →
displayed. Expected: **150–250 ms typical, up to ~1 s on spikes**.
That is playable for Snake at ≤ 6 moves/s; §7.3 is set accordingly.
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
// Tick{N int}; input.Event; Sensors{Lux, TempC, Humidity int};
// WallTime{Hour, Minute, Second int} (non-deterministic, §7.4);
// Resumed{}; Stored{Key string; Value []byte} (response to Load)

type Effect interface{ effect() }
// PlaySound{RTTTL}, Launch{ID}, Exit{}, SetBrightness{Level 0–255},
// Store{Key, Value []byte}, Load{Key}, Log{Text}

type Info struct {
    ID, Name      string
    Icon          sprite.Sprite
    Deterministic bool            // false if it uses WallTime or Sensors
    New           func(seed uint64) App
}
```

`appkit.Registry` holds `Info`s in a fixed order. The runtime handles
`Launch`, `Exit` (back to Desktop, or ends `run` from the Desktop),
`Store`/`Load` (config `scores` and per-app data), and the long-press
return (§6.5).

### 7.2 Desktop

- Layout: selected app's icon at x 0–7; its name in pixie's small font at
  x 9–31, scrolling if it does not fit, static if it does.
- Left/Right (and Repeat) move the selection, wrapping, with a 150 ms
  slide of the icon.
- Select Tap launches the selected app; the Desktop gets `Resumed` when
  the app exits.
- Entries: every registered app except the Desktop, then "Quit", which
  ends `run`.

### 7.3 Snake

- 32×8 board, wrapping at the edges.
- Left turns counter-clockwise, Right turns clockwise (relative steering).
  At most one turn per tick is applied; a second turn in the same tick is
  queued for the next (one slot).
- Speed: tick period starts at 300 ms (3.3 moves/s) and drops by 10 ms
  per food to a minimum of 170 ms (≈ 6 moves/s). Integer milliseconds
  only.
- Start length 3, heading right, at row 3.
- Food: a random free cell from the app's own `*rand.Rand`. If no cell is
  free, the player wins.
- Death on self-collision: the body blinks for 1 s, death sound, then the
  score (length − 3) and best score are shown; Select Tap restarts.
- Best score: `Load{"snake.best"}` at Init, `Store` on a new best.
- Sounds: one short RTTTL on eat, one on death.

### 7.4 Determinism and multiplayer seams

Lockstep model: every participant runs the same app with the same seed
and applies the same ordered stream of `(T, Player, Event)`; ticks are
numbered, not timed. To make that possible now:

- Apps see no wall time and no floats (§3.1); `Tick{N}` carries a number.
- Input events carry the tick `T` at which they apply. Locally the
  runtime stamps the current tick. In multiplayer, the hub assigns `T`
  and a total order, and the runtime advances tick N only when the hub
  says N is complete.
- The Select long-press and Desktop navigation are runtime state outside
  the app, so they never enter the replicated stream.
- `Deterministic: false` apps (Clock face) are single-player only.
- `port.Hub` (interface only):
  ```go
  type Hub interface {
      Join(ctx context.Context, room string, app string, seed uint64) (Session, error)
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

Shows `WallTime` (sent by the runtime every second, in the clock's
configured zone) and adjusts brightness from `Sensors.Lux` via
`SetBrightness`. `Deterministic: false`. It exists to prove the sensors
and brightness paths.

## 8. Firmware seam (later)

App cores depend only on `core`. A later firmware target can port chosen
cores to C++ inside an AWTRIX fork, or add a fast "remote display"
protocol (UDP frames and button events) to a fork and replace the
`Display`/`Input` adapters. Nothing in this round depends on which.

## 9. Limits

- Push rate ~8 fps average, spikes to ~0.9 s (F14). Default frame cap:
  8 fps. Pushes are strictly sequential (F15).
- Smaller payloads may be faster: the sender sends a `db` of the changed
  bounding box when it is smaller than half the frame; hardware check H5
  benchmarks this and the render cost of draw payloads. If diffs are not
  faster, they are removed.
- Draw JSON is capped at 6 KB (F2).

## 10. Compatibility and migration

- Module path: `github.com/connorcarpenter/pixie`. README install lines
  change accordingly.
- Commands keep their names and flags: `flash`, `setup`, `demo`, `demo
  stop`, `message`, `message stop`, `device health`, `doctor`. New:
  `notify`, `apps list|stop`, `clocks`, `icons`, `run`.
- Clocks set up by older pixie (no manifest) keep working (§5.2).
- Legacy icon files (`/ICONS/pixie.gif`, `/ICONS/message.gif`) are deleted
  by `apps stop` and replaced on the next `demo`/`message`.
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
- Adapters: fake AWTRIX and stock clocks (`httptest`), fake mDNS
  responder on loopback, temp-dir config, button listener tests (token,
  source IP, size limits).
- Use cases and the runtime: in-memory port fakes, fake time, a slow fake
  sender.
- `internal/archtest` (§3.1).

### 11.2 Hardware checks (owned by the plan, done on the real clock)

| ID | Check | Decides |
|---|---|---|
| H1 | Notification frames at 8 fps with `stack:false`: no flicker, no transition, no re-sound; expiry returns to apps in ≈3 s. | §6.2 approach vs fallback |
| H2 | `rtttl` on a replacing notification plays once and is not cut by the next frame. | §6.3 sound attach vs separate |
| H3 | Hash-named icons show the new icon without reboot. | §5.3 |
| H4 | With `button_callback` pointing at an unreachable host: stall per press. Also confirm `/dev.json` is read only at boot (F6). | §6.4 step 4 |
| H5 | Diff (`db` bounding box) push rate vs full frame. | §9 diffs |
| H6 | `BLOCKN` blocks long and double Select (F7) and survives reboot. | §6.6 wording |

Each result is recorded in this spec (§1.2 table) before the dependent
code is merged.

## 12. Open questions

1. Should the Desktop also list saved non-interactive apps (`message`,
   `demo`) to show them? Proposed: not now.
2. A Raspberry Pi as a permanent host would make the callback stall moot
   (the host is always up). Worth documenting as the recommended setup
   once `run` works.
