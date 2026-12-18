# pixie: architecture spec

Status: draft for review. Owner: Connor. Date: 2026-12-17.

This spec describes how `pixie` is restructured into hexagonal (ports and
adapters) layers with sans-IO cores, and the features the new structure
must carry: the eight improvements from the first architecture review,
`pixie run` with interactive apps (Snake and a Desktop launcher), and the
seams for networked multiplayer and a later firmware target.

The implementation plan lives in `_AGENTS/PLAN.md`. This file says *what*
and *why*; the plan says *in which order*.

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

Each was checked in `third_party/awtrix3` (source and docs) or on a real
clock (AWTRIX 3 0.98, 2026-12-17).

| Fact | Source |
|---|---|
| `POST /api/custom?name=N` with JSON creates or updates app N; an empty body deletes it. `save: true` writes it to flash. | docs/api.md |
| The `draw` array supports `db` (bitmap: x, y, w, h, colors as 24-bit ints), `dp`, `dl`, `dr`, `df`, `dc`, `dt`. | src/DisplayManager.cpp |
| `GET /api/stats` returns `lux`, `temp`, `hum`, `bat`, `bri`, `app`, `uid`, `version`, `ip_address`, and more. | live clock |
| Buttons: when `button_callback` is set in `/dev.json`, the clock POSTs `button=left|middle|right&state=0|1` to that URL on every press and release. `/dev.json` is read at boot. | src/ServerManager.cpp, docs/dev.md |
| `BLOCKN` (in `/api/settings`) stops the buttons from navigating apps; presses are still reported. | src/PeripheryManager.cpp, docs/api.md |
| `POST /api/rtttl` plays an RTTTL melody; `POST /api/sound` plays a saved one. | docs/api.md |
| `ATRANS` plus `TIM`, `DAT`, `HUM`, `TEMP`, `BAT` turn app rotation and the built-in apps on or off. | docs/api.md |
| mDNS: hostname `HOSTNAME`, services `_http._tcp` and `_awtrix._tcp` port 80, TXT `id`, `name`, `type=awtrix3`. | src/ServerManager.cpp |
| A new GIF under an existing icon file name is not picked up until reboot (the reason `demo` reboots today). | existing pixie behaviour and commit history |
| Full 32×8 `db` frame pushes via `POST /api/custom`, sequential: 40 frames in 4.68 s = **8.6 fps average, worst single request 868 ms**. | live clock, 2026-12-17 |

### 1.3 The codebase today

About 2,600 lines of Go (4,750 with tests), module
`github.com/bencornia/pixie`, CLI built on cobra and fang.

| Package | Role today | Problem |
|---|---|---|
| `internal/cli` | cobra commands, prompts, clock choice | Commands orchestrate HTTP calls and firmware branching directly. |
| `internal/device` | AWTRIX and stock HTTP clients, discovery, manifest | Protocol (URLs, JSON shapes), transport (net/http), discovery (network scan) and policy (only-app manifest) are mixed. Payloads are `map[string]any`. |
| `internal/scene` | Christmas GIF scenes, font, art, GIF codec, heart icon | Pure, but content lives in Go source. Mixes drawing, font, content and GIF encoding. |
| `internal/preview` | browser emulator for GIFs | Only plays GIFs; cannot show live apps. |
| `internal/health`, `internal/doctor` | checks | Mix checks (pure) with IO (exec, HTTP). |
| `internal/flash` | esptool wrapper, USB port search | Fine; an adapter already. |
| `internal/tz` | IANA → POSIX TZ | Pure apart from reading zoneinfo files. |

## 2. Goals and non-goals

### Goals

1. **Layers with clear dependency direction** (§3). Cores do no IO and
   import no adapter. Adapters are replaceable and testable with fakes.
2. **Items 1–8 from the first review** (§5).
3. **`pixie run`**: a host process that runs interactive apps on a clock,
   with button input, sound and sensors (§6).
4. **Apps**: Snake and a Desktop launcher with icons, written against a
   sans-IO app interface that also fits networked multiplayer (§7).
5. **Tests**: every core has table tests with no network; every adapter has
   tests against fakes (`httptest`, fake runners). `go vet` and `go test
   ./...` stay green at every commit.
6. **Shareable**: module renamed to `github.com/connorcarpenter/pixie` so
   coworkers can `go install` it.

### Non-goals (for this spec)

- Custom ESP32 firmware. §8 only names the seam that a later firmware
  target plugs into.
- Multiplayer gameplay. §7.4 defines the seams (player IDs, a hub port);
  no multiplayer app ships in this round.
- Windows and macOS support beyond what works today (Linux first; nothing
  should gratuitously break macOS).
- Stock-firmware apps. Stock firmware keeps flash, setup and health only.

## 3. Layers

```
              ┌──────────────────────────────────────────┐
  driving     │ cmd/pixie  →  internal/cli (cobra)       │
  adapters    └───────────────────┬──────────────────────┘
                                  │ calls
              ┌───────────────────▼──────────────────────┐
  application │ internal/app/...  use cases (services)   │
              │ setup, message, demo, notify, health,    │
              │ apps list/stop, run (runtime loop)       │
              └───────┬───────────────────────┬──────────┘
                      │ uses                  │ uses
              ┌───────▼────────┐   ┌──────────▼──────────┐
  core        │ internal/core  │   │ internal/port       │
  (sans-IO)   │ pure logic     │   │ interfaces only     │
              └────────────────┘   └──────────▲──────────┘
                                              │ implement
              ┌───────────────────────────────┴──────────┐
  driven      │ internal/adapter/...                     │
  adapters    │ awtrixhttp, stockhttp, discovery (mdns,  │
              │ scan), buttons (http callback), emulator │
              │ (browser), config (file), esptool, ...   │
              └──────────────────────────────────────────┘
```

### 3.1 Dependency rules (enforced by a test)

- `internal/core/...` imports only the standard library and other
  `internal/core` packages. It never imports `net`, `net/http`, `os`,
  `os/exec`, `time.Now`/`time.Sleep` users excepted as values passed in
  (see §3.2). It never reads the clock or randomness from globals.
- `internal/port` imports only `internal/core` and the standard library.
  It holds interfaces and the small value types they need.
- `internal/app/...` imports `core` and `port`, never `adapter`.
- `internal/adapter/...` imports `core` and `port`, never `app` or `cli`.
- `internal/cli` and `cmd/...` are the composition root: they build
  adapters and pass them to `app` services.

An `internal/archtest` test parses imports with `go/parser` and fails on any
violation (including importing `net`, `net/http`, `os`, `os/exec` from
`core`).

### 3.2 Sans-IO, concretely

A sans-IO core is a state machine whose inputs and outputs are values:

- Time comes in as a value (`Tick{Now time.Time}` or a `dt`), never from
  `time.Now()`.
- Randomness comes from a seeded `*rand.Rand` (math/rand/v2 PCG) owned by
  the state, seeded by the caller.
- Effects go out as values (`[]Effect`) that the caller executes: play a
  sound, switch app, quit.
- Protocols are split the same way: the AWTRIX protocol package builds
  `Request{Method, Path, Body}` values and parses response bytes; the
  transport adapter sends them. This lets the protocol be tested without
  `httptest`, and lets the same protocol run over HTTP or MQTT.

## 4. Packages

Target layout (names are final unless review changes them):

```
cmd/pixie/                     main: builds the CLI
cmd/gengifs/                   regenerates gifs/ from scenes

internal/core/
  frame/        Frame (32×8 RGB), Color, drawing (pixel, line, rect, blit,
                text), diff, encode to []uint32 for `db`
  font/         pixel fonts (the two existing ones) as data + glyph lookup
  sprite/       Sprite: frames of pixel art with delays; parse from text
                format (§5.6); encode to GIF (image/gif is pure, allowed)
  scene/        Christmas scenes (existing), built on frame/font/sprite
  input/        Button (Left, Select, Right), Edge (Press, Release),
                Event{Player, Button, Edge, At}; long-press and repeat
                detection as a pure state machine
  appkit/       the interactive App interface, Context, Effect (§7.1)
  awtrix/       AWTRIX 3 protocol: typed CustomApp, Notification,
                Settings, Stats, DrawCmd; request builders; response
                parsers; manifest model (only-apps)
  stock/        stock firmware protocol: form parse/build, zone table
  tz/           IANA → POSIX TZ from TZif footer bytes (file read moves out)
  health/       pure checks: Stats + Env values → []Result
  discovery/    mDNS query build/parse (x/net/dns/dnsmessage), subnet
                enumeration from addresses passed in

internal/port/
  clock.go      Clock (firmware-agnostic) + AppHost (AWTRIX-only) (§5.4)
  display.go    Display: Push(Frame) for interactive apps
  input.go      Input: Events() <-chan input.Event
  sound.go      Sound: Play(rtttl string)
  sensors.go    Sensors: Read() (Readings)
  discover.go   Discoverer: Find(ctx) ([]ClockInfo)
  config.go     ConfigStore: Load/Save the user config (§5.5)
  flasher.go    Flasher: Write(parts)
  hub.go        Hub: multiplayer seam (§7.4), interface only

internal/app/
  setup/ message/ demo/ notify/ health/ apps/ run/ doctor/ flash/

internal/apps/                 interactive apps (sans-IO, on appkit)
  desktop/ snake/ clockface/

internal/adapter/
  awtrixhttp/   Transport for core/awtrix requests over net/http;
                implements port.Clock, port.AppHost, port.Display,
                port.Sound, port.Sensors
  stockhttp/    implements port.Clock for stock firmware
  buttons/      HTTP server receiving button_callback POSTs →
                port.Input
  emulator/     browser emulator: serves a page, streams frames over SSE,
                takes keyboard input → port.Display + port.Input +
                port.Sound (Web Audio) + port.Sensors (fake)
  discovery/    mDNS (UDP 5353) and /24 scan → port.Discoverer
  config/       JSON file in os.UserConfigDir()/pixie → port.ConfigStore
  esptool/      existing flash code → port.Flasher
  sys/          doctor's exec/group/USB probes

internal/cli/                  cobra commands, prompts; composition root
internal/archtest/             dependency rule test (§3.1)
assets/                        firmware, GIFs, icons (*.pix), melodies
```

Moving `internal/device`, `internal/scene`, `internal/preview`,
`internal/health`, `internal/doctor`, `internal/flash` and `internal/tz`
into this layout is part of the work; their tests move with them and keep
passing.

## 5. Improvements 1–8

### 5.1 Typed AWTRIX protocol (item 1)

`core/awtrix` defines structs with `json:",omitempty"` tags for
`CustomApp` (text, textCase, color, gradient, rainbow, icon, pushIcon,
repeat, duration, scrollSpeed, effect, overlay, draw, lifetime, save, …),
`Notification` (adds hold, sound, rtttl, …), `Settings` (ATRANS, TIM, DAT,
HUM, TEMP, BAT, BLOCKN, TMODE, TFORMAT, DFORMAT, CEL, SOM, BRI, ABRI, …)
and `Stats`.

Pointer fields (`*bool`, `*int`) are used where the zero value is
meaningful and must be sent (for example `ATRANS: false`).

`DrawCmd` is a sum type with a `MarshalJSON` that produces
`{"db": [x, y, w, h, [...]]}` etc.

Request builders return `Request{Method, Path string; Body []byte;
ContentType string}`. Parsers take `[]byte` and return typed values.
No `map[string]any` crosses a package boundary.

### 5.2 Only-app manifest (item 2)

Already implemented in `internal/device` (commit e2b6cfd). It moves:

- The manifest model and the decision logic (given manifest, settings and
  an operation, return the new manifest and the settings to write) move to
  `core/awtrix` as a pure function.
- `app/apps` uses it through `port.AppHost`.
- New command `pixie apps list` shows the pixie apps on the clock (from the
  manifest plus `GET /api/loop`, which lists apps in rotation) and which
  ones are "only".
- `pixie apps stop <name>` replaces the per-command `stop` subcommands;
  `demo stop` and `message stop` stay as aliases.

The manifest also records `run` sessions (§6.4).

### 5.3 No reboot for icons (item 3)

Icons are uploaded as `/ICONS/<app>-<hash>.gif` where hash is the first 8
hex chars of SHA-256 of the GIF. A changed icon gets a new file name, so the
GIF player never serves a stale cached file and no reboot is needed. After
switching the app to the new icon, older `/ICONS/<app>-*.gif` files are
deleted. `demo` and `message` stop rebooting.

Risk: if the firmware caches by file name only within one boot and still
misbehaves with many files, we fall back to reboot. Verified on the real
clock during implementation; the plan has an explicit check.

### 5.4 Firmware ports (item 4)

```go
// port.Clock: what every firmware can do.
type Clock interface {
    Info(ctx) (ClockInfo, error)          // kind, version, host, name
    Health(ctx) ([]health.Result, error)
    SetTime(ctx, tz.Zone, now time.Time) error
    SetDisplayFormat(ctx, Format) error   // 12/24h, date order, °F/°C, SOM
}

// port.AppHost: firmware that runs custom apps (AWTRIX 3 only).
type AppHost interface {
    Clock
    ShowApp(ctx, name string, app awtrix.CustomApp, icon []byte, only bool) error
    StopApp(ctx, name string) error
    ListApps(ctx) ([]AppInfo, error)
    Notify(ctx, awtrix.Notification) error
}
```

Use cases ask a `ClockOpener` for a `Clock` and type-assert to `AppHost`
when they need apps, returning one shared error
(`ErrNeedsAwtrix`) with the flash hint. No command branches on `Kind`
itself.

### 5.5 Discovery and remembered clock (item 5)

Order of lookup when no `--ip` is given:

1. The remembered clock from config, if it answers `Info` within 1 s.
2. mDNS: query `_awtrix._tcp.local` PTR on 224.0.0.5353 for 1.5 s.
3. The existing /24 HTTP scan (stock firmware does not do mDNS).

Config file: `$XDG_CONFIG_HOME/pixie/config.json` (via
`os.UserConfigDir`):

```json
{ "clocks": [ {"name": "awtrix_0e3e64", "host": "10.4.102.30", "kind": "awtrix3"} ],
  "default": "awtrix_0e3e64" }
```

- After any successful command, the clock used is saved as default.
- `--clock <name>` picks a remembered clock by name.
- `pixie clocks` lists remembered clocks; `pixie clocks forget <name>`.
- If a remembered clock moved IP, mDNS finds it by `id` and the config is
  updated.

### 5.6 Content as data (item 6)

A text format for pixel art, `.pix`:

```
# heart, 8x8
palette: . = #000000, r = #E60028, p = #FF5A96, w = #FFDCEB
size: 8x8

frame 450ms
........
.rr.rr..
...
frame 120ms
...
```

- `core/sprite` parses it (pure, from `[]byte`) and encodes GIFs.
- Built-in icons live in `assets/icons/*.pix`, embedded with `embed`.
- User icons: `$XDG_CONFIG_HOME/pixie/icons/*.pix` and `*.gif`, overriding
  built-ins by name.
- `--icon heart` resolves through this registry; `--icon ./file.gif` or
  `./file.pix` loads a path.
- `pixie icons list` and `pixie icons preview <name>`.
- The existing Christmas scenes stay in Go (they are generated, not
  drawn), but their figure art moves to `.pix` files.
- `--preview` works for `message` too: the emulator renders the text with
  pixie's font (approximation of AWTRIX's font, documented as such).

### 5.7 Long-running mode (item 7)

`pixie run` (§6). `lifetime` is set on every app pushed by `run` so the
clock drops it if pixie dies without cleanup. MQTT is not required; the
transport seam (§3.2) leaves room for an MQTT transport later.

### 5.8 Notify and tests (item 8)

- `pixie notify <text> [--icon] [--color] [--rainbow] [--sound|--rtttl]
  [--hold] [--duration]`: a one-off notification, not saved.
- Tests for every use case with fakes; `devicetest` fakes move to
  `internal/adapter/awtrixhttp/awtrixtest` and grow the endpoints used
  (`/api/notify`, `/api/loop`, `/api/rtttl`, `/dev.json`, `BLOCKN`).

## 6. `pixie run`: the runtime

### 6.1 What it does

```
pixie run [app]   # default app: desktop
  --ip / --clock  # which clock
  --emulator      # run in the browser emulator instead of a clock
  --fps N         # cap, default from §9.1
```

1. Open the clock (`AppHost`), or the emulator.
2. Prepare input (§6.3).
3. Register `pixie-run` as an only-app in the manifest (turns off rotation
   and built-in apps) and set `BLOCKN: true`.
4. Loop: feed events and ticks to the app core; when the frame changed,
   push it; execute effects.
5. On exit (Ctrl+C, app `Quit` effect, or error): delete the `pixie-run`
   app, restore `BLOCKN` to its prior value, remove `pixie-run` from the
   manifest (which restores rotation if it was the last only-app).

### 6.2 The loop (application layer, `app/run`)

```
for {
  select {
  case ev := <-input.Events(): effects = app.Update(ctx, ev)
  case now := <-ticker:          effects = app.Update(ctx, Tick{now})
  case <-sensorsTicker:          effects = app.Update(ctx, Sensors{...})
  case <-ctx.Done():             cleanup; return
  }
  execute(effects)
  if f := app.View(); f != last && pushAllowed() { display.Push(f) }
}
```

- The loop is single-goroutine; the app is never called concurrently.
- Frame pushes are rate-limited to the measured maximum (§9.1); frames
  produced faster are coalesced (only the newest is sent).
- Push errors are retried with backoff; after 5 s of failures `run` exits
  with an error and runs cleanup best-effort.
- The loop is tested with a fake display, fake input and a fake ticker,
  with no real time.

### 6.3 Input

The clock POSTs button events to a URL. `run` needs that URL to reach it:

- `adapter/buttons` listens on `:0` (or `--listen`) and reports its URL
  using the local address that routes to the clock (UDP dial trick, no
  packets sent).
- `pixie run` checks `/dev.json`. If `button_callback` is missing or
  different, it asks once (`--yes` skips) and writes it, then reboots the
  clock. A fixed port (`--listen :7311`, default 7311) keeps the URL stable
  across runs so the reboot happens only the first time.
- When pixie is not running, the clock's POSTs fail fast (connection
  refused) and the clock behaves normally. Verified in implementation: the
  firmware's `http.POST` blocking time when the host is down must not stall
  the clock noticeably; if it does, `run` clears `button_callback` on exit
  (which needs a reboot) and the spec is updated.
- Only POSTs from the clock's IP are accepted.
- `core/input` turns raw press/release into events: Press, Release,
  LongPress (≥ 600 ms), Repeat (every 150 ms after LongPress).

### 6.4 Crash safety

If pixie is killed, `pixie-run` stays registered and `BLOCKN` stays on.
Mitigations:

- Every pushed frame sets `lifetime: 5` (seconds), so the app disappears
  5 s after the last push.
- The manifest stores `run: {blockn_before: bool, since: time}`.
- Every pixie command that opens an AppHost checks for a stale run entry
  (no app named `pixie-run` present) and restores `BLOCKN` and rotation,
  printing one line.

## 7. Apps

### 7.1 The App interface (`core/appkit`)

```go
type App interface {
    // Init returns the first effects (e.g. sound). Called once.
    Init(ctx Context) []Effect
    // Update handles one message. Messages: input.Event, Tick, Sensors,
    // Resumed, and app-specific values from Effect results.
    Update(ctx Context, msg Msg) []Effect
    // View draws the current state. Must be pure and cheap.
    View(f *frame.Frame)
}

type Context struct {
    Rand  *rand.Rand   // seeded per app instance
    Now   time.Time    // time of the message
    Size  image.Point  // 32×8
}

type Effect interface{ effect() }
// PlaySound{RTTTL}, Launch{AppID}, Exit{}, SetBrightness{N},
// Persist{Key, Value} (high score), Log{Msg}
```

Apps are registered in an `appkit.Registry` with `{ID, Name, Icon
sprite.Sprite, New func(seed uint64) App}`.

### 7.2 Desktop

The launcher shown by `pixie run` with no app.

- Shows up to 3 app icons (8×8) at a time with the selected one centered
  and highlighted; the app name scrolls under... (the screen is 8 px tall,
  so instead: the selected icon is at the left, its name scrolls to its
  right).
- Left/Right move the selection with a slide animation (150 ms).
- Select launches the app (`Launch` effect). The runtime swaps the active
  app and sends `Resumed` to the desktop when that app exits.
- Long-press Select inside any app returns to the desktop (handled by the
  runtime, not the app, so every app gets it for free).
- Icons come from the registry (§5.6). Entries: Snake, Clock face, plus a
  "Quit" entry that ends `run`.

### 7.3 Snake

- 32×8 board, wraps at edges (8 rows is too short for walls to be fun).
- Controls: Left turns counter-clockwise, Right turns clockwise (relative
  steering; three buttons cannot do 4-way absolute).
- Speed starts at 4 moves/s, +0.25 per food, max 8 (§9.1).
- Food is placed with `ctx.Rand` on a free cell.
- Death on self-collision: flash, death sound, score shown, Select restarts.
- High score persisted with `Persist` (stored by the runtime in config).
- Sounds: short RTTTL blip on eat, falling tune on death. Sound effects are
  rate-limited by the runtime (one in flight).

### 7.4 Multiplayer seams (no multiplayer app yet)

- `input.Event` carries `Player int` (0 for the local clock).
- `appkit.Context` gets `Players []PlayerID` (length 1 today).
- `port.Hub` (interface only):
  ```go
  type Hub interface {
      Join(ctx, room string) (Session, error)
  }
  type Session interface {
      Send(input.Event) error            // local inputs to the room
      Events() <-chan input.Event        // everyone's inputs, ordered
      Close() error
  }
  ```
  The intended model is deterministic lockstep: every client runs the same
  sans-IO app with the same seed and applies the same ordered input
  stream. This is why apps must be pure and seeded (§3.2), and why the
  spec forbids reading time or randomness inside apps.
- A determinism test runs Snake twice with the same seed and inputs and
  compares every frame.

### 7.5 Clock face

A minimal example app: time (from `ctx.Now` in the configured zone),
brightness follows `Sensors.Lux`. Proves the sensors path.

## 8. Firmware seam (later)

The app cores are pure Go and depend only on `core`. A later firmware
target can either:

- port selected cores to C++ inside an AWTRIX fork, or
- run a thin "remote display" protocol in an AWTRIX fork (UDP frames,
  button events back) and keep the cores in Go, replacing
  `adapter/awtrixhttp`'s Display/Input with a faster adapter.

Nothing in this round depends on which.

## 9. Performance and limits

### 9.1 Frame rate

Measured on the real clock (2026-12-17, Wi-Fi −66 dBm): sequential
full-frame `db` pushes via `POST /api/custom`, about 2.3 KB of JSON each,
averaged **8.6 fps**, with the slowest single request taking **868 ms**.

Consequences:

- Default push cap: 8 fps. Requests are strictly sequential (one in
  flight); the ESP32 web server handles one connection at a time.
- Snake's speed range is 4–8 moves/s, not 5–12 (§7.3).
- Smaller payloads should be faster. The runtime sends the smaller of a
  full `db` frame and a diff (`db` of the bounding box of changed pixels).
  The plan includes a benchmark of diff pushes; if they are not faster,
  diffs are dropped to keep the code simple.
- Spikes of up to ~0.9 s happen. Coalescing (only the newest frame is
  sent) keeps the display from falling behind; game logic runs on host
  ticks, not on push completion, so a spike drops frames but never slows
  the game.

### 9.2 Latency budget

Button → host (HTTP POST over Wi-Fi) + update + push (HTTP POST) ≈
30–100 ms. Acceptable for Snake at ≤ 8 moves/s; frame-push spikes (§9.1) add
occasional visible stutter that the design tolerates but cannot remove.

## 10. Compatibility and migration

- Module path changes to `github.com/connorcarpenter/pixie`.
- Existing commands keep their names and flags: `flash`, `setup`, `demo`,
  `demo stop`, `message`, `message stop`, `device health`, `doctor`.
- Clocks set up by older pixie (no manifest) keep working (§5.2 seeding).
- Icon files from older pixie (`/ICONS/pixie.gif`, `/ICONS/message.gif`)
  are cleaned up by `apps stop`.

## 11. Testing strategy

- Core: table tests, golden frames (frames rendered as text art in
  testdata), determinism tests for apps.
- Protocol: request builders compared to expected JSON; parsers fed real
  captured responses (stats from the live clock in testdata).
- Adapters: `httptest` fakes for AWTRIX and stock; a fake UDP responder for
  mDNS; temp dirs for config.
- Application: use cases with in-memory port fakes.
- Architecture: `archtest` (§3.1).
- Manual checks on the real clock, listed in the plan, for the facts that
  only hardware can confirm (§5.3 icon caching, §6.3 callback behaviour,
  §9.1 frame rate).

## 12. Open questions

1. Does replacing a custom app's `draw` at ~8 Hz flicker? (The benchmark
   ran on the real clock, but nobody watched the display; check visually.)
2. Does the firmware's blocking `http.POST` to a dead callback host stall
   button handling or rendering? (§6.3.)
3. Should the Desktop also list saved non-interactive apps (`message`,
   `demo`) so they can be shown from it? Proposed: not now.
