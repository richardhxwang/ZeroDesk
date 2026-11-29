# Recording the Linux animations

The `docs/media/linux-*.webp` animations are recorded with these scripts: a
headless Chrome at 1440 × 900 (scaled to 960 × 600), a drawn pointer, and a
screencast turned into an animated WebP at 10 frames a second.

| File | What it does |
|---|---|
| `setup-device.sh` | prepares a fresh Debian or Ubuntu machine: an account, a headless labwc session with `wayvnc` and `wlr-randr`, `gio`, flatpak with Flathub and a few apps, some ordinary files, and ZeroDesk installed with the one-line installer |
| `record.mjs` | records one scene: `node record.mjs <scene> [out.webp]` (default output: `docs/media/<scene>.webp`) |
| `scenes.mjs` | what each scene does |
| `lib.mjs` | browser, pointer, screencast and WebP encoder |

## What you need

- On the computer that records: Node.js 20 or later, Google Chrome, `ffmpeg` and `img2webp` (from libwebp; on macOS `brew install ffmpeg webp`), and `playwright-core`:

  ```sh
  cd scripts/record-media
  npm install --no-save playwright-core
  ```

- Two throwaway Linux machines with ZeroDesk, for example LXD containers (the recordings were made with Debian 13 and Ubuntu 24.04 containers). `flatpak` needs nesting in a container.

## 1. Prepare the machines

For example with LXD, on the host:

```sh
lxc launch images:debian/13 zd-rec-debian13 -c limits.cpu=4 -c limits.memory=4GiB -c security.nesting=true
lxc launch ubuntu:24.04 zd-rec-ubuntu2404 -c limits.cpu=2 -c limits.memory=2GiB -c security.nesting=true
lxc exec zd-rec-debian13 -- hostnamectl set-hostname home-server
lxc exec zd-rec-ubuntu2404 -- hostnamectl set-hostname cloud-vps
lxc file push setup-device.sh zd-rec-debian13/root/ && lxc file push setup-device.sh zd-rec-ubuntu2404/root/
lxc exec zd-rec-debian13 -- sh /root/setup-device.sh alex --desktop --apps "org.gnome.TextEditor org.gnome.Calculator"
lxc exec zd-rec-ubuntu2404 -- sh /root/setup-device.sh alex
```

The first machine (with the desktop, about 3 GB with the GNOME runtime) is used for every scene; the second only appears in `linux-devices`.

## 2. Reach ZeroDesk from the recording computer

Forward port 8686 of the first machine to a local port, for example through the host over SSH:

```sh
ssh -N -L 127.0.0.1:18686:<first machine's address>:8686 <host>
```

Use `127.0.0.1`, not `localhost`. Then make a one-time sign-in link on the first machine:

```sh
lxc exec zd-rec-debian13 -- su - alex -c 'zerodesk -signin-link'
```

The link works once and for 10 minutes. With `ZD_STATE` set, the first scene signs in with it and keeps the browser's cookies in that file (mode 0600) for the next scenes; delete the file when you are done.

```sh
export ZD_URL=http://127.0.0.1:18686
export ZD_SIGNIN='<the link printed above>'
export ZD_STATE=/tmp/zd-rec-cookies.json
```

## 3. Record

```sh
node record.mjs linux-add          # zerodesk.cc/add only; needs no device
node record.mjs linux-hero
node record.mjs linux-finder
node record.mjs linux-terminal
node record.mjs linux-settings
node record.mjs linux-apps         # opens Text Editor in the session
node record.mjs linux-desktop      # needs Text Editor open (left by linux-apps)
node record.mjs linux-appstore     # installs GNOME Clocks; the download is cut out
node record.mjs linux-devices      # needs the second device connected first
```

Before each scene:

- `linux-apps`, `linux-appstore`: close the session's apps first, as the account: `for a in $(flatpak ps --columns=application); do flatpak kill $a; done`.
- `linux-appstore`: Clocks must not be installed: `flatpak uninstall --user -y org.gnome.clocks`. The download can take minutes; the animation leaves that wait out, and `flatpak install --user -y --no-deploy flathub org.gnome.clocks` beforehand downloads it without installing it, so **Get** finishes in seconds.
- `linux-devices`: connect the second device in **Settings → Devices** (its address and its access token from `~/.config/zerodesk/token`) before recording, so no token is shown. `ZD2_NAME` is its name (default `cloud-vps`).

`ZD_KEEP_FRAMES=1` keeps the frames next to the output (`<out>.webp.frames/`) so the WebP can be encoded again with other settings (`encodeFrames` in `lib.mjs`).

## 4. Check

Each file should be 960 × 600, loop, and stay around 1 MB or less (`webpmux -info <file>`). Look through the frames for personal data, tokens and addresses that matter. The claim key in `linux-add` is one the headless browser makes up and never uses.

## 5. Clean up

Stop the SSH forward, delete the cookie file, and delete the machines (`lxc delete --force zd-rec-debian13 zd-rec-ubuntu2404`).
