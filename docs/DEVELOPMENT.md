# ZeroDesk development

Developer notes. End-user documentation is in the [README](../README.md).

## Layout

| Path | What |
|---|---|
| `agent/` | Device service (Go, single static binary). The web UI is embedded, so every front-end change needs a Go rebuild. Routes are in `routes.go` |
| `agent/deploy/zerodesk.service` | systemd **user** unit, listens on `:8686` and `:80` |
| `ui/` | Front end: Svelte 5 (runes) + Vite; the window shell started from [macOS Web](https://github.com/PuruVJ/macos-web) by PuruVJ (MIT, see `ui/LICENSE` and `THIRD_PARTY_NOTICES.md`). Path alias `🍎/` = `ui/src/`. Build output goes to `agent/web/` |
| `packaging/` | Debian package (nfpm): `build-deb.sh`, the package's systemd user unit, maintainer scripts |
| `examples/level/` | Example app with its own ZeroDesk window (docs/APP-SPEC.md) |
| `vfb/` | `LD_PRELOAD` virtual framebuffer for running third-party device apps inside a window |
| `design/icon-gen/` | Generated icon artwork; `ui/scripts/build-icons.py` turns it into `ui/public/icons/*.webp` |
| `design/wallpaper-gen/` | Built-in wallpapers: `pnpm install && pnpm build` there writes `ui/public/wallpapers/<id>-light.svg` and `<id>-dark.svg` (fixed seeds, flat colour, no gradients). A new set also needs its id in `ui/src/lib/wallpapers.ts` and a `settings.wall_<id>` name in each language |
| `docs/macos-reference.md` | Measured macOS 26/27 specs (window, sidebar, toolbar, lists). Follow it |
| `docs/cardputer-settings.md` | Every device setting and the command or file behind it |
| `docs/APP-SPEC.md` | Format for apps that ship a native ZeroDesk window |

## Platforms

The same binary runs on two kinds of machine (`agent/platform.go`): **cp0**, the CardputerZero (found by its `tca8418` keyboard, or `-platform cp0`), and **generic**, any other Linux computer. `GET /api/capabilities` (also inside `GET /api/session`) says what this machine offers: `device_screen`, `device_keyboard`, `launcher_apps`, `virtual_screen`, `desktop_apps`, `graphical_session`, `linux_desktop`, `store` (the CardputerZero Store), `app_store` (the App Store window: the CardputerZero Store, or Flathub on a generic machine Flathub builds for; `store_kind` says which), `flatpak`, `microphone`, `zagent`. A window in `ui/src/configs/apps/apps-config.ts` with `requires: '<capability>'` is shown only where it is available (Dock, menus, Apps, phone); routes that make no sense on a generic machine answer `404 {"error":"not available on this machine"}` instead of falling through to the web UI. Before sign-in, `GET /api/hello` tells the sign-in page only the platform and whether pairing applies.

On a generic machine:

| | |
|---|---|
| Apps | freedesktop `.desktop` files from `$XDG_DATA_HOME` and `$XDG_DATA_DIRS` (`agent/xdgapps.go`); opened with `gio launch` (or `gtk-launch`) in a `systemd-run --user --scope`, in the user's graphical session (a Wayland or X socket that answers); `409` when neither launcher is installed |
| Wallpaper | the running desktop's own picture (GNOME, KDE, Xfce, LXQt/pcmanfm), then the distribution's default |
| Settings | Network, Devices, General, Appearance, Terminal, Date & Time |
| Files read from the system | opened with `O_NONBLOCK` and checked to be regular files (`agent/servefile.go`), so a FIFO cannot hang a request |

## Several devices on one desktop

`agent/peers.go`. The desktop the browser signed in to keeps the other devices in `~/.config/zerodesk/peers.json` (0600: id, name, URL, token; written before the list in memory changes). Tokens never reach the browser: `GET /api/peers` lists devices without them, and `GET /api/access-token` (this device's own token, to paste into another desktop) answers only a signed-in browser. Adding a device probes it without redirects and checks that it is a ZeroDesk before the token is stored; this device's own token is never sent.

**A window of another device is not trusted with this desktop's origin.** The desktop asks for a capability (`POST /api/peers/{id}/window`, signed-in browser only; a script with the token gets 403) and `PeerApp.svelte` frames `/p/<capability>/?embed=<window id>` in an iframe sandboxed without `allow-same-origin`. The page gets an opaque origin: no cookies or storage of this desktop, no access to its document or API. Every answer from `/p/` carries `Access-Control-Allow-Origin: *`, `Cross-Origin-Resource-Policy: cross-origin`, `Referrer-Policy: no-referrer` and this desktop's own sandbox as a separate `Content-Security-Policy` (the device's `frame-ancestors` is dropped; its other policies stay, and the browser enforces all of them).

- **Proxying:** `/p/<cap>/…` goes to the device with `httputil.ReverseProxy`. The browser's cookies, `Origin`, `Referer` and `Sec-Fetch-*` are dropped and the device's token goes in `X-ZeroDesk-Token`. `Set-Cookie` is dropped from answers and a `Location` inside the window's reach gets the prefix back (others are removed). WebSockets pass through.
- **Web apps inside such a window:** a `/x/` web app gets a child capability (`POST /p/<cap>/.zerodesk/child {"path":"/x/<app cap>/"}`, answered by this desktop, never sent on). `/p/<child>/…` reaches only `/x/<app cap>/…` on the device, so the app's URL never holds the window's capability, which reaches the whole device.
- **Revocation:** a capability ends with the browser session that asked for it (sign-out, Sign Out All), when the window closes (`DELETE /api/peers/windows/{cap}`), when the device is removed, and after 12 hours. Its children end with it. Each end also closes every connection it opened (tracked as `pw:<cap>`).
- **Reclaiming on the device:** the other device cannot tell when the frame disappears. A virtual copy of an app stops 20 s after its last `/ws/vapp` viewer leaves, or 20 s after it starts if no viewer ever connects. A web app window opened with a token (no browser session there) sends a heartbeat every 30 s and closes after 3 minutes of silence, and its backend stops with it.

**Reaching a device.** Each device is reached one of three ways:

- **`http://`:** only to an address on a local network (private, link-local and loopback ranges, and 100.64/10 for Tailscale and CGNAT), checked on the address actually connected to. Anywhere else the token would cross the Internet in clear text, so the device is refused with `public_http`, both when it is added and on every connection. Plain-http devices never use a proxy from the environment.
- **`https://`:** certificates are checked, and redirects are not followed.
- **`ssh://[user@]host[:port][?zerodesk=<port>]`:** for a VPS or a computer on another network (`agent/sshtunnel.go`). The agent runs `ssh -N -L` with BatchMode and `StrictHostKeyChecking=yes`, as the service's own user and with that user's keys and `known_hosts`, so it never prompts. Failures come back as `ssh_host_key`, `ssh_auth`, `ssh_unreachable` or `ssh_missing`. There is one tunnel per device, started on demand and restarted with backoff. It stops when the device is removed, after 15 minutes unused, or when the agent exits.

**Connectors** (`agent/connectors.go`, Settings › Connectors). 1Password (`agent/onepassword.go`) is the first:

- The agent holds a service account token in `~/.config/zerodesk/connectors/1password.json` (0600).
- It keeps this device's token in the chosen vault as a Login item, `ZeroDesk — <hostname>`, tagged `zerodesk`, with the device's addresses as URLs. The item is saved again after Sign Out All.
- From the same vault it adds other devices: the agent reads their tokens itself, and the browser never sees one.
- Tokens reach `op` through its environment and stdin, never argv. `op` gets a home of its own, and the daemons it starts are ended after use.
- The CLI is installed from 1Password's apt repository after its signing key is checked against the published fingerprint.

`Embed.svelte` mounts just that window's content instead of the desktop. Every absolute path the UI uses goes through `devpath()` (`ui/src/lib/base.ts`) so it carries the `/p/<cap>` prefix there; `api()`, `post()` and `ws_url()` do it already, and links the agent sends back (icons, store assets) are prefixed where they are loaded.

**Messages.** The page has an opaque origin, so it posts with target `'*'` through `tell_host()` and nothing it sends is secret. The desktop accepts a message only if `e.origin === 'null'` and `e.source` is one of its own `iframe[data-peer]` frames, and it opens only windows that device offers (`peer_can_open`).

- **Page to desktop:** `open` (with the window's layout from the device's manifest, checked and clamped), `icon` (that device's icon as a `data:image` URL of at most 256 KB), `close`, `focus`, `drag`, `zoom`, `resize`, `ready` and `host-settings`.
- **Desktop to page:** `prefs` (scheme, language, reduced motion, terminal settings) and `nav` (a Settings pane).

Window ids are `peer:<peer id>:<window id>`.

## App Store

One window (`ui/src/components/apps/AppStore/`) for every device: the sidebar lists the devices that have a store (`StoreDevices.svelte`, hidden inside another device's window). This device's store is `StoreMain.svelte`; a connected device's is that device's own page in a frame (`PeerStore.svelte`: `/p/<cap>/?embed=appstore&nested=1`, sandboxed like `PeerApp.svelte`, `data-window="appstore"` so its title bar moves this window). With `nested` the page shows no sidebar or tabs; the window around it sends `{zerodesk: 'store-nav', pane, query, reset}` and gets `{zerodesk: 'store-state', pane, query, updates}` back.

| | CardputerZero | Generic Linux |
|---|---|---|
| Catalogue | `GET /api/store/catalog`, `/api/store/asset` (`store.go`) | Flathub API v2, fetched and cached by the agent (`flathub.go`): `GET /api/flathub/list?c=popular\|new\|updated\|trending\|cat:<id>&page&per&lang`, `/search?q`, `/app?id`, `/asset?u` (dl.flathub.org only), `/status` (flatpak present, Flathub remote, installed apps, updates from `flatpak remote-ls --updates`) |
| Install | download, sha256, one root command (`cp0Install`) | `flatpak install --user -y flathub <id>` (`flathub_cli.go`); also `update` and `uninstall`; ids checked with `validFlatpakID`, no shell |
| Without flatpak | | `POST /api/flathub/setup {password}`: the distribution's package (apt, dnf, zypper, pacman, apk) through the password flow (`privileged.go`), then `flatpak remote-add --user --if-not-exists flathub …` |

Installs are jobs of the device (`storejobs.go`): `POST /api/store/jobs {action, id, name, icon, password}` answers at once (`202 {id}`; a CardputerZero Store job checks the password now and keeps it in memory only until its root command has run); `GET /api/store/jobs` lists them (`state` queued, running, done, failed; `pct` 0..1 or -1; `step`, the Flatpak operation running; `log`, the end of the output); `DELETE /api/store/jobs/{id}` cancels a waiting job or clears a finished one. One job runs at a time; closing the window does not stop them. Flatpak apps appear in Apps because `xdgDataDirs` adds Flatpak's export directories (the user's, then `/var/lib/flatpak`) on a generic machine.

## Windows and their data sources

| Window | Source |
|---|---|
| Cardputer | `/dev/fb0` (320×170 RGB565), only changed rows are sent; keys are written to the `tca8418` evdev node |
| Linux desktop | system wayvnc started on demand (127.0.0.1 only, stopped 20 s after the last viewer), shown with noVNC |
| Finder | `/api/fs/*`, uploads stream to disk, `.deb` installs via `sudo dpkg -i` |
| Terminal | pty + xterm.js |
| Apps | CardputerZero: `/usr/share/APPLaunch/applications/*.desktop`; opening one stops the launcher service, runs the app and restores the launcher when it exits. Generic Linux: see [Platforms](#platforms) |
| Settings | `/api/settings`, `/api/wifi/*`, `/api/system/reboot` (see `docs/cardputer-settings.md`). One component per pane in `ui/src/components/apps/Settings/`, sharing `settings_state.svelte.ts` and `settings.css` (scoped to `.settings .pane`) |
| Voice Memos | `/api/rec/*`, `/api/audio/peaks` (shown where a sound card can record: capability `microphone`) |
| Web apps | `/api/webapps/*` and `/x/<capability>/` (docs/APP-SPEC.md); backends as transient `zerodesk-app-<id>` user units |
| Wallpaper | built-in pictures from the embedded UI; `/api/wallpaper` (the device's own Linux desktop wallpaper); `/api/wallpaper/custom` (GET/PUT/DELETE, the user's picture in `~/.local/share/zerodesk/wallpaper/custom`). The browser scales a picture to 2560 px on the long edge and sends WebP or JPEG, so the device never decodes images. Which wallpaper shows is a per-browser preference |
| Piano | Splendid Grand Piano samples via `/api/piano/{name}` (fetched once by the device, cached in `~/.local/share/zerodesk/piano`) |

## Virtual screens: sharpness and input

- Scaling (`ui/src/lib/upscale.ts`): **Pixel** picks a whole number of device pixels per LCD pixel and snaps the canvas to the device-pixel grid (`ScreenView.svelte`). **Smooth** fills the window with WebSR (`@websr/webgl`, network `websr/cnn-m`, falling back to `cnn-s`; weights vendored in `ui/public/websr/`, sha256-checked against the WebSR docs) and falls back to a sharp-bilinear shader. WebGPU is not used: it needs a secure context and ZeroDesk is plain HTTP.
- Scrolling: wheel notches and trackpad pixels become arrow keys (vertical and horizontal); a pause starts a new gesture.
- Mouse: apps on a virtual screen get a pointer FIFO in `LV_LINUX_MOUSE_DEVICE` (absolute `ABS_X/ABS_Y` + `BTN_TOUCH`/`BTN_LEFT`, screen pixels). Only apps that honour that variable (cp0_lvgl's `cp0_keyboard_create_lvgl_input_devices`) react; the official apps are keypad-only, so their mouse support comes from native ZeroDesk windows. The device's own screen gets no pointer: LVGL opens the device blocking, so a FIFO in the launcher's environment would stall its start-up whenever ZeroDesk is not running.

## Build

```bash
cd ui && pnpm install && pnpm build
cd ../agent && GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -ldflags='-s -w -X main.version=<version>' -o build/zerodesk .
```

`GOARCH=amd64` for a PC. `zerodesk -version` prints the version. UI strings are in `ui/src/state/i18n/` (one file per language; `en.ts` is the reference and the fallback, and the other languages must have every key).

## Editions

One codebase, two Debian packages, same package name `zerodesk-cp0` and the same Store-compliant layout (every installed path starts with the package name). Up to 0.2.8 the package was called `zerodesk`; that name belongs to another Store app, so 0.3.0 was renamed, and its postinst switches off and removes the old `zerodesk` package if it is ZeroDesk's own (Maintainer `ZeroDesk`). User data (`~/.config/zerodesk`, `~/.local/share/zerodesk`) keeps its old paths.

| | Store edition | GitHub edition |
|---|---|---|
| Built with | `go build -tags store` (`agent/edition_store.go`) | default build (`agent/edition.go`) |
| File | `zerodesk-cp0_<version>-<rev>_arm64.deb` | `zerodesk-cp0_<version>-<rev>+full_arm64.deb` |
| Distributed | CardputerZero Store | GitHub Releases |
| Administrator actions | always ask for the user's password | run directly when the device allows `sudo` without a password, otherwise ask |
| Apps whose launcher entry runs them through `sudo` | not started by ZeroDesk (open them from the launcher) | started when `sudo` works without a password |

`/api/session` reports the edition (`edition: "store" | "full"`).

### Root audit (Store rule: "Applications that run with root privileges are not allowed")

ZeroDesk runs as the system service `zerodesk-cp0.service` with `User=pi` (Store policy: system services must name a non-root user; same layout as the published `czproxy`). On a device whose account is called something else, `postinst.sh` writes a drop-in, `/etc/systemd/system/zerodesk-cp0.service.d/device-user.conf`, naming that account instead: ZeroDesk must run as the owner of the desktop session to reach the launcher's user units, PulseAudio and the home directory, so creating a `pi` user would not work. At start it sets `XDG_RUNTIME_DIR` and the session bus address itself (`agent/sessionenv.go`) so it can still reach the user's systemd (launcher, web-app backends) and PulseAudio.

| Was | Now | Why it is allowed |
|---|---|---|
| `sudo setcap` in deploy | `setcap cap_net_bind_service` in `postinst` (install time) | Port 80 without root; the published `czproxy` package does the same |
| `sudo timedatectl set-ntp` | `systemctl start/stop systemd-timesyncd` | Raspberry Pi OS polkit rules let any user manage that unit |
| `systemctl reboot` | unchanged | polkit allows members of `sudo` (factory-test rules) |
| `sudo kill` of a root foreground app | hold ESC (key injection) | the launcher's own force-quit ends the app with the launcher's rights |
| `sudo dpkg -i`, `sudo apt-get remove`, `sudo date`/`hwclock`, `sudo cardputer-adb` | user enters their password; `sudo -S -v`, the fixed command with `sudo -n`, then `sudo -K` (`agent/privileged.go`) | the same model as the system Store's `cp0_sudo` password prompt; ZeroDesk holds no rights of its own and keeps no password |
| starting `sudo …` launcher entries (virtual screen, Open on Zero) | refused in the Store edition | ZeroDesk would start a root process |

Nothing is left out of the Store edition yet. Planned native apps for the NFC, SubG and GPS caps need hardware access the original apps get through `sudo`; the GitHub edition will ship narrowly scoped sudo rules for them, the Store edition will use group permissions where they suffice.

## Launcher entry

`/usr/bin/zerodesk-cp0-screen` (a link to `zerodesk-cp0`, `agent/devicescreen.go`) is the app the launcher starts: a 320×170 status screen with ZeroDesk's state and the address to open on a computer, ESC to quit, S to shut ZeroDesk down or start it again.

Shut Down and Restart (ZeroDesk menu, `POST /api/zerodesk/power`, `agent/power.go`) act on ZeroDesk, not on the device. Shut Down exits with status 0, which `Restart=on-failure` leaves alone, so ZeroDesk stays off until the next boot; Restart execs the binary again in place (same PID). The screen shuts it down through the same endpoint (it runs as the same user and reads the token). It cannot start a system service itself, and Store packages may not install polkit rules, so the package ships `zerodesk-cp0.path`: it starts `zerodesk-cp0.service` when `/run/zerodesk-cp0/start` changes, a directory owned by the device user (`/usr/lib/tmpfiles.d/zerodesk-cp0.conf`, overridden in `/etc/tmpfiles.d/` by postinst when the account is not `pi`). A development install (user unit) is started with `systemctl --user`. It reads the keyboard without grabbing it, so the service can still grab it for a pairing prompt; while that prompt is up (`$XDG_RUNTIME_DIR/zerodesk-pairing` exists) it does not redraw.

## Package

```bash
packaging/build-deb.sh 0.5.0-beta 1      # -> dist/zerodesk-cp0_0.5.0-beta-1_arm64.deb and dist/zerodesk-cp0_0.5.0-beta-1+full_arm64.deb
scripts/store-check.sh dist/zerodesk-cp0_0.5.0-beta-1_arm64.deb
```

`build-deb.sh` needs pnpm, Go, Docker (the virtual-screen library is compiled in an arm64 `debian:trixie` container) and Python with Pillow (`packaging/store-assets.py` makes the 100 px launcher icon and the 256 px Store icon). `store-check.sh` runs, in Docker, the same checks as `czdev publish` before it uploads anything (with a stub GitHub login) and the packages repository's validate-pr checks, using fresh clones of `CardputerZero/AppBuilder` and `CardputerZero/packages` in `.cache/`. Nothing is uploaded.

Package contents: `/usr/bin/zerodesk-cp0`, `/usr/bin/zerodesk-cp0-screen`, `/usr/lib/systemd/system/zerodesk-cp0.service` and `zerodesk-cp0.path`, `/usr/lib/tmpfiles.d/zerodesk-cp0.conf`, `/usr/share/APPLaunch/applications/zerodesk-cp0.desktop` and its icon, `/usr/share/zerodesk-cp0/apps/`, `/usr/lib/zerodesk-cp0/zd_vfb.so`, `/usr/share/doc/zerodesk-cp0/`. Store listing: `app-builder.json`, `store/icon.png`, `store/screenshots/` (rendered by `TestRenderScreen` with a placeholder address from 192.0.2.0/24).

## Deploy to a device

```bash
./deploy.sh pi@<device-host>
```

Builds both parts, copies the binary and the unit, compiles the virtual-framebuffer library on the device, re-grants `cap_net_bind_service` (replacing the file drops it) and restarts the service. Run it with a timeout; SSH over a flaky Wi-Fi link can hang.

The device's `pi` user has **no** passwordless sudo, and replacing the binary drops its file capability, so every development deploy would lose port 80. On a development device, let ordinary programs bind port 80 once: in ZeroDesk open Settings → General → Web Address → Turn On and enter the device password (ZeroDesk binds port 80 right away, no restart), or run:

```bash
echo 'net.ipv4.ip_unprivileged_port_start=80' | sudo tee /etc/sysctl.d/90-zerodesk.conf && sudo sysctl -p /etc/sysctl.d/90-zerodesk.conf
```

`deploy.sh` then skips `setcap`. Without it, `deploy.sh` tries `sudo -n setcap` (works only with a cached sudo timestamp) and otherwise prints the command to run.

A development install lives in `~/.local/bin/zerodesk` with a user unit in `~/.config/systemd/user/`. It and the package's system service both listen on 8686/80, so stop one before running the other.

Web UI auth: each browser has its own session (cookie `zd_session`, `agent/sessions.go`), made by pairing, the one-time QR code, or `POST /api/login {token}` with the contents of `~/.config/zerodesk/token`. Scripts send the token in `X-ZeroDesk-Token` instead. Never print or commit the token.

## Screenshot checks

Before calling a UI change done, screenshot it in light and dark at 1440 and 375 px wide: Playwright with the local Chrome (`channel: 'chrome'`), `deviceScaleFactor: 2`, a session from `POST /api/login {token}`, and `localStorage['zerodesk:preferences'] = {"appearance":"light"|"dark","theme":{"scheme":"light"|"dark"},"lang":"zh"}` via `addInitScript`. Screenshot `section.window.active` for app windows. Dock items have `aria-label`. Check for line overflow and visible scrollbars.

## UI rules

1. Research the real macOS app / HIG first; match real layouts (`docs/macos-reference.md`).
2. Reuse existing libraries instead of hand-rolling (in use: wavesurfer.js, framework7-icons, smplr).
3. Official CardputerZero apps get native macOS-style web apps, not an emulated screen.
4. Icons: original art in macOS 27 grammar, light and dark variants, flat, real tile corner shape; third-party icons without a white plate.
5. No blue accent, no gradients in UI chrome (icon art is exempt). Short labels, no explanatory prose.

## Known gotchas

- lightningcss drops `backdrop-filter` when a `-webkit-` version follows it: write only the unprefixed property.
- The default ALSA device has no capture; the recorder uses `plughw:N,M` from `/proc/asound/pcm`.
- `~/.config/cardputerzero/config.json` belongs to the launcher; the agent only replaces top-level keys (`brightness`, `dark_time`, `volume`) and the launcher may overwrite them.
- Piano sample names mix case (`PP`, `Mp`, `Mf`, `MF`, `FF`); the agent's name check must allow lower case.

## Measured footprint (2026-11-17, real device)

| State | ZeroDesk | wayvnc |
|---|---|---|
| Idle | 5.9 MB | not running |
| Device screen + Linux desktop open | 8.7 MB / 7% CPU | 39 MB / 10% CPU |

## Open work

1. Native apps for the official CardputerZero apps (Compass, Camera, IR Remote / IR Chat, LoRa, LoRa GPS, NFC, SubG Chat, Keyboard Guide, Factory Test), built in the docs/APP-SPEC.md format where it fits. Hardware notes per app: Compass reads BMI270/BMM150 from IIO sysfs (find the device by `name`, the index differs between units); IR apps use `/dev/lirc*` (mode2 receive, pulse send, 38 kHz); GPS is NMEA on `/dev/ttyS0` at 115200; LoRa (SX1262), NFC (ST25R3916) and SubG (CC1101) need user-space SPI drivers and share SPI0 and GPIO 22/23/26, and the Cap 5 V rail must never be switched off while the LCD is in use; Camera needs libcamera (`rpicam-*`).
2. Voice Memos: keep the playhead centred from the start (wavesurfer's autoCenter only centres after it scrolls).
3. The virtual-screen window: clarify with the user what still needs to change before touching it.
