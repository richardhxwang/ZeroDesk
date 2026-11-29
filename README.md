# ZeroDesk

**English** | [简体中文](README.zh-CN.md)

**A desktop for your CardputerZero and your Linux computers, in your computer's or phone's browser.**

ZeroDesk runs on the M5Stack CardputerZero, or on any Linux computer (preview), and you use it from any computer or phone on the same network. On a computer it is a full desktop with windows and a Dock; on a phone it is a home screen of apps. Install and update CardputerZero apps from the built-in App Store, control the hardware (camera, compass, IR, LoRa, GPS, NFC, Sub-GHz) in native windows, manage files in Finder, run a Terminal, change settings, play music and the piano, record voice memos, and use the CardputerZero's own screen and apps with your mouse and keyboard. Connect several devices and use their windows side by side on one desktop. Nothing to install on the computer or phone you open it from.

![ZeroDesk: opening Finder and Piano from the Dock and Apps](docs/media/hero.webp)

## Contents

- [Features](#features)
  - [Several devices on one desktop](#several-devices-on-one-desktop) · [Linux computers](#linux-computers-preview) · [App Store](#app-store) · [Install apps like on a Mac](#install-apps-like-on-a-mac) · [Hardware in windows](#hardware-in-windows) · [On your phone](#on-your-phone)
- [What you need](#what-you-need)
- [Install](#install)
- [First connection](#first-connection)
- [Connect another device](#connect-another-device)
- [Connectors](#connectors)
- [Keyboard shortcuts](#keyboard-shortcuts)
- [Troubleshooting and FAQ](#troubleshooting-and-faq)
- [Security and privacy](#security-and-privacy)
- [Update](#update)
- [Uninstall](#uninstall)
- [For developers](#for-developers)
- [Contributing](#contributing)
- [Acknowledgements](#acknowledgements)
- [License](#license)

## Features

### Several devices on one desktop

Connect your ZeroDesk devices to each other in **Settings → Devices**, for example a CardputerZero and a Linux PC, and use them side by side in one desktop: every device is listed alike, in **Settings → Devices** and in the **Devices** menu, with its windows (Finder, Terminal, Settings, About…, and for a CardputerZero its screen, Linux desktop and App Store). With several devices, every window has its device's name in the title and its device's icon on its Dock icon. When the device whose address you opened has no CardputerZero screen or Store, the Cardputer and App Store icons in the Dock open those of a connected CardputerZero.

![Two devices on one desktop: a Terminal of each, and the Devices menu](docs/media/devices.webp)

### Linux computers (preview)

On a Linux computer, ZeroDesk shows the machine's files in Finder, a Terminal, its installed desktop apps (each opens in the computer's graphical session, when there is one), the Linux desktop window (a wlroots Wayland session such as labwc, sway or Wayfire, with `wayvnc` and `wlr-randr`), Music, Piano and Voice Memos (when the computer has a microphone), and Settings for network, appearance, Terminal, connected devices and date and time, and an App Store with the apps of [Flathub](https://flathub.org). The CardputerZero's screen and hardware windows appear when you connect a CardputerZero.

### App Store

Every app in the CardputerZero Store, laid out like the Mac App Store: Discover, Categories, search and Updates (with a badge when an update is waiting). Each app has its page with screenshots, permissions, size and source code link. **Get** downloads the package on the Zero, checks it against the Store's checksum and installs it together with what it depends on; the button turns into a progress ring and then into **Open**. Works on the computer and on the phone.

On a Linux computer the App Store shows Flathub instead, and installs its apps with `flatpak` for the signed-in user (no administrator rights, except once to install `flatpak` itself with **Install Flatpak**); installed apps can be updated and uninstalled, and appear in **Apps**. The first app may take a while: it also downloads the shared runtime it needs, which can be several hundred MB. With several devices connected, pick a device at the top of the sidebar to see its store. Installs run on the device: closing the window does not stop them, and the window shows their progress again when it opens.

![App Store: Discover, an app page, Categories and Updates](docs/media/appstore.webp)

### Install apps like on a Mac

Drop a `.deb` from your computer anywhere on ZeroDesk, or double-click one in Finder. It opens like a disk image: the app on the left, Applications on the right. Drag the app onto Applications, enter your password, and it is installed, with its dependencies. An installed version is replaced only after you confirm.

![Dropping a .deb on ZeroDesk and dragging it to Applications](docs/media/install.webp)

### Hardware in windows

The CardputerZero's hardware apps run as native windows with real controls: Camera, Compass, Keyboard Guide, IR Remote, IR Chat, and the LoRa, GPS, NFC and SubG Chat caps. They talk to the same chips and use the same radio formats and files as the original apps, so a ZeroDesk window can chat with someone using the device's own app. See [docs/HARDWARE-APPS.md](docs/HARDWARE-APPS.md).

![Compass and Keyboard Guide in windows](docs/media/hardware.webp)

### On your phone

On a phone ZeroDesk becomes an iPhone-style home screen: pages of app icons, a widget with the Zero's battery and address, a Dock, and apps that open full screen. Add it to your home screen for a full-screen app. To sign in, scan the code on the Zero's screen with the phone's camera.

![ZeroDesk on a phone: home screen, App Store and Compass](docs/media/phone.webp)

### Desktop, Dock and appearance

Windows with the familiar traffic lights, resizable from every edge and corner. The Dock works like a Mac's: Finder on the left, then the apps you keep there, then the apps that are open, then the Trash. Drag an icon to move it, drag an app in from Apps or Finder to keep it, drag it out (or right-click **Remove from Dock**) to let it go. The icons magnify under the pointer and shrink to fit a smaller screen. Light and dark appearance, or automatic by time of day, in English or Chinese.

![Dock, Settings and switching to dark appearance](docs/media/desktop.webp)

| Light | Dark |
|---|---|
| ![Desktop, light](docs/media/desktop-light.jpg) | ![Desktop, dark](docs/media/desktop-dark.jpg) |

### Apps

Every app installed on the CardputerZero, sorted by category, with search. Type to filter, press Return to open.

![Apps: categories and search](docs/media/launchpad.webp)

| Light | Dark |
|---|---|
| ![Apps, light](docs/media/apps-light.jpg) | ![Apps, dark](docs/media/apps-dark.jpg) |

### Finder

Browse the device's files, upload by dragging files from your computer into a window, download, rename, move to the Trash, preview with Space, and install `.deb` packages with a double-click.

![Finder: opening a folder and previewing a file](docs/media/finder.webp)

### Terminal

A full shell on the device, with tabs and splits, find, clickable links, inline images, copy from the shell (OSC 52), and files dropped onto the window uploaded to `~/Downloads` with their paths typed in.

Colour schemes that follow light and dark appearance, fonts (including Nerd Fonts for Powerline prompts, or any font installed on your computer) and shell add-ons such as Oh My Zsh, Powerlevel10k, Starship, fzf and zoxide are in **Settings → Terminal**. Nothing is bundled: each one is downloaded when you pick it and checked against a checksum pinned in ZeroDesk.

![Terminal](docs/media/terminal.webp)

### Music

Plays the songs in the device's `~/Music` folder: a library with search, a player bar with shuffle and repeat, and drag-and-drop to add songs.

![Music](docs/media/music.webp)

### Piano

An 88-key piano with real grand-piano samples. Play with the mouse (slide across the keys for a glissando) or with the keyboard; sustain pedal and octave controls in the toolbar.

![Piano](docs/media/piano.webp)

### Voice Memos

Records with the CardputerZero's microphone. Scrub through the waveform, skip 15 seconds, rename and delete recordings.

![Voice Memos](docs/media/voicememos.webp)

### Settings

Wi-Fi, network, connected devices, battery, general (signed-in browsers, names, restart, developer options), appearance (light and dark, wallpaper: built-in pictures with light and dark versions or your own photo, language), Terminal, display brightness and sleep, sound, expansion-port power, and date and time. On a Linux computer, only the panes that apply to it.

![Settings](docs/media/settings.webp)

### The CardputerZero's screen

The **Cardputer** window shows the device's own screen live, and you use it like a phone: on the home screen, click an app to open it and click the arrows to page; swipe or scroll to move; right-click to go back. A click on the dark or locked screen wakes and unlocks it, and **Home** brings you back from any app, including CLI and Python. Type on your computer's keyboard as on the device's own; an on-screen copy of the device keyboard is one click away. Choose **Pixel** for an exact, sharp pixel grid or **Smooth** for an upscaled picture that fills the window.

![The Cardputer window with keyboard input](docs/media/cardputer.webp)

### Linux desktop

The device's graphical Linux desktop in a window. On a Linux computer this needs a wlroots Wayland session (labwc, sway, Wayfire…) with `wayvnc` and `wlr-randr` installed; GNOME and KDE Plasma sessions are not supported yet.

![Linux desktop](docs/media/linux.webp)

### Other apps

Apps you install on the CardputerZero (from its App Store or as `.deb` files) appear in **Apps**:

- Apps that come with a ZeroDesk window open as normal windows, like the built-in apps (below: Level, an example app).
- Other apps run on your computer in a window that shows their screen; use your keyboard, mouse wheel and, where the app supports it, the mouse. Choose **Open on Zero** to run them on the device instead.

![Level and IR Remote running in windows](docs/media/apps.webp)

## What you need

- **CardputerZero:** its standard system (the image with the APPLaunch launcher, Debian 13).
- **Linux computer (preview):** a 64-bit x86 or ARM machine with systemd (Debian, Ubuntu, Fedora, openSUSE, Arch and others; see [Install](#install)). A desktop session is optional.
- The device and the computer or phone you use it from on the same network (Wi-Fi or Ethernet).
- A current browser: Chrome, Edge, Safari or Firefox.

## Install

### CardputerZero

ZeroDesk comes in two editions built from the same source:

| | Store edition | GitHub edition |
|---|---|---|
| Where | CardputerZero Store | this repository's **Releases** page |
| File | `zerodesk-cp0_<version>-<rev>_arm64.deb` | `zerodesk-cp0_<version>-<rev>+full_arm64.deb` |
| All apps and features above | ✓ | ✓ |
| Installing packages, setting the clock by hand, ADB | asks for your password each time | asks for your password, or runs directly if your device allows `sudo` without one |
| Opening device apps that the launcher runs as administrator (from ZeroDesk's Apps) | open them from the device's launcher | ✓ when `sudo` works without a password |

**From the CardputerZero Store:** open **Store** on the device, search for **ZeroDesk for CP0** or its share code **ZDCP**, and install.

**Upgrading from 0.2.8 or earlier:** the package used to be called `zerodesk` and is now `zerodesk-cp0` (another Store app has the name `zerodesk`). Install the new package as usual; it takes over from the old one and removes it a few seconds later, and your settings, signed-in browsers and app data stay. Reload the page if it loses the connection.

**From GitHub:**

1. Download the latest `zerodesk-cp0_<version>-<rev>+full_arm64.deb` from this repository's **Releases** page.
2. Copy it to the CardputerZero, for example with `scp`, or on a USB drive.
3. On the CardputerZero (in a terminal, or over SSH), run:

   ```bash
   sudo apt install ./zerodesk-cp0_<version>-<rev>+full_arm64.deb
   ```

ZeroDesk starts right away and every time the device starts. It needs about 6 MB of memory while nobody is connected. Its entry in the device's launcher shows whether it is running and the address to open.

### Linux computer (preview)

Download the package for your distribution and processor (`amd64`/`x86_64` for most PCs, `arm64`/`aarch64` for a Raspberry Pi 4 or 5 and other ARM boards) from the **Releases** page, then:

| Distribution | Command |
|---|---|
| Debian, Ubuntu, Raspberry Pi OS | `sudo apt install ./zerodesk-linux_<version>-<rev>_<arch>.deb` |
| Fedora, RHEL, Rocky, Alma | `sudo dnf install ./zerodesk-linux-<version>-<rev>.<arch>.rpm` |
| openSUSE | `sudo zypper install --allow-unsigned-rpm ./zerodesk-linux-<version>-<rev>.<arch>.rpm` |
| Arch Linux | `sudo pacman -U ./zerodesk-linux-<version>-<rev>-<arch>.pkg.tar.zst` |
| Alpine | `sudo apk add --allow-untrusted ./zerodesk-linux_<version>-r<rev>_<arch>.apk` |
| anything else with systemd or OpenRC | unpack `zerodesk-linux-<version>-<rev>-linux-<arch>.tar.gz` and run `sudo ./install.sh` |

ZeroDesk runs as one regular user account and shows only what that account can see. The installer picks the account that ran `sudo` (or set `ZERODESK_USER=<name>` for the install command) and starts the service on port 8686; it starts again with the computer. Tested on Debian 13, Ubuntu 22.04, Fedora, AlmaLinux 9, openSUSE Tumbleweed, Arch Linux and Alpine (x86-64).

## First connection

### CardputerZero

On a phone, the quickest way: open **ZeroDesk** in the device's launcher and scan the code on its screen with your phone's camera. The code works once and changes every two minutes.

1. **Open the address.** In the browser on your computer, go to **http://zerodesk.local**. With more than one ZeroDesk on the network, only one of them has that name; the others keep their own, such as **http://cardputerzero.local**. The ZeroDesk entry in the launcher shows which address this device has. If that page does not open, use the device's IP address instead (the launcher's **IP Panel** app shows it): `http://<ip-address>`.
2. **Read the code.** The browser shows a four-digit code.

   ![The browser asks to confirm on the device](docs/media/pair-browser.jpg)

3. **Confirm on the device.** The CardputerZero shows which browser is asking. Type the four digits on its keyboard and press **OK** within 60 seconds. (If you chose **Press OK** in Settings → General → Confirm Connections, the device shows the same four digits instead; compare them and press OK.) Any other key declines.

   ![The confirmation on the CardputerZero's screen](docs/media/pair-device.png)

4. **Done.** The desktop opens. This browser stays connected until you log out (menu bar or Settings → General → Log Out).

Can't use the device's keyboard right now? Choose **Use an access token** and enter the token stored on the device in `~/.config/zerodesk/token` (for example `cat ~/.config/zerodesk/token` over SSH).

![Connecting with an access token](docs/media/pair-token.jpg)

Signed in before 0.5? Connect again once: [docs/notes/security-0.5.md](docs/notes/security-0.5.md) explains what changed.

### Linux computer

Open `http://zerodesk.local:8686` (if another ZeroDesk on the network already has that name, or the page does not open: `http://<computer-name-or-address>:8686`) and enter the access token, which is in `~/.config/zerodesk/token` of the user ZeroDesk runs as:

```bash
cat ~/.config/zerodesk/token
```

A Linux computer has no screen of its own to confirm a code on, so it does not offer pairing.

## Connect another device

1. On the device you want to add, open **Settings → Devices** and copy its **Access Token** (or read `~/.config/zerodesk/token` there).
2. On the desktop you use, open **Settings → Devices** (or **Devices → Connect a Device…** in the menu bar), enter the other device's address (`cardputerzero.local`, an IP address, or `name:port`; port 8686 is assumed) and the token, and click **Connect**.
3. Its windows are now in the **Devices** menu. Click a device in Settings → Devices to open its Finder; use the ⋯ button to rename or remove it.

The desktop you use reaches the other device itself, so the other device only needs to be reachable from that machine, not from your browser.

### On another network

A device elsewhere (a VPS, a computer at another place) can be connected in three ways:

- **Tailscale:** enter its Tailscale address (`100.x.y.z`) or MagicDNS name.
- **HTTPS:** behind a reverse proxy or Cloudflare Tunnel, enter its `https://` address. The certificate must be valid; add the name in that device's **Settings → General → Names**.
- **SSH:** choose **Connect via → SSH** and enter `user@host` (or `user@host:2222`). The desktop you use opens an SSH tunnel to that device with its own user's SSH keys and `known_hosts`, and keeps it open while the device is connected. It never asks for a password or accepts an unknown host key: connect once with `ssh user@host` in Terminal first. **ZeroDesk port** is the port ZeroDesk listens on there (8686). Leave **Access token** empty to have it read over SSH: sign in as the user ZeroDesk runs as there, and nothing has to be copied by hand. Nothing needs to be open on that device except SSH.

A plain `http://` address outside your local network, Tailscale or this machine is refused, because the access token would cross the Internet unencrypted.

## Connectors

**Settings → Connectors** links ZeroDesk to services it uses for you.

### 1Password

ZeroDesk keeps device access tokens in 1Password, so you never have to look one up on a device:

1. On each device, open **Settings → Connectors**. If the 1Password CLI is missing, click **Install** (from 1Password's own package repository: Debian, Ubuntu, Raspberry Pi OS, Fedora, RHEL, openSUSE; elsewhere **Download** opens 1Password's download page).
2. Paste a [1Password service account](https://developer.1password.com/docs/service-accounts/) token, click **Connect** and choose a vault the service account can write to.
3. The device saves its access token in that vault as a Login item, `ZeroDesk — <hostname>`, tagged `zerodesk`, with its addresses. **Sign Out All** saves the new token there.
4. On the desktop you use, **Settings → Devices → 1Password → Show Devices** lists the devices in the vault. **Connect** reads the token from 1Password on the device itself; it never reaches your browser.

The sign-in page also works with the 1Password browser extension, which can fill in the token from that item.

## Keyboard shortcuts

| Where | Keys | Action |
|---|---|---|
| Apps | type | Search |
| Apps | Return / Esc | Open the first result / close |
| Finder | ↑ ↓ | Select |
| Finder | Return | Rename |
| Finder | Space | Quick Look |
| Finder | ⌘⌫ or Delete | Move to Trash |
| Finder | ⌘↑ / ⌘↓ or ⌘O | Enclosing folder / open |
| Music | Space | Play / pause |
| Music | Return | Play the selected song |
| Music | ⌘← / ⌘→ | Previous / next song |
| Music | ⌘F | Search |
| Music | ⌘⌫ | Move the selected song to the Trash |
| Voice Memos | Space | Play / pause |
| Voice Memos | Return / ⌘⌫ | Rename / delete the selected recording |
| Piano | A S D F G H J K L ; ' | White keys (W E T Y U O P: black keys) |
| Piano | Z / X | Octave down / up |
| Piano | Tab | Sustain pedal |
| Cardputer and app windows | any key | Sent to the device (⌘ shortcuts stay with your computer) |
| Cardputer and app windows | scroll | Arrow keys, both directions |
| Menus, sheets | Esc | Close |

## Troubleshooting and FAQ

**`zerodesk.local` or `cardputerzero.local` does not open.** Make sure the computer and the CardputerZero are on the same network, then use the IP address instead. `zerodesk.local` belongs to one ZeroDesk on the network at a time: with two of them, it can lead to the other one, which then asks you to sign in. The device's own name (`cardputerzero.local`) and its IP address always lead to this device. Some networks and VPNs block device names; the IP address always works. Turn off a VPN on the computer if the IP address does not work either.

**I pressed OK but nothing happened.** The request lasts 60 seconds. Click **Connect again**, then press OK while the code is on the device's screen.

**The Cardputer window is blurry or too small.** Choose **Pixel** in the window's toolbar for a sharp pixel grid, or **Smooth** to fill the window; make the window larger for a larger picture.

**Typing in the Cardputer window does nothing.** Click the screen first; a ring around it shows that it receives your keys.

**The Linux desktop window keeps showing "Starting".** The device needs its graphical desktop running (the standard image starts it automatically). It can take several seconds on a slow network.

**Piano sounds like a simple synthesizer at first.** The first time, the device downloads the piano samples (about 6 MB); until then a built-in synthesizer plays.

**An app runs on the device instead of in a window.** Some apps need hardware access only the device can give; choose them in Apps and pick **Open on Zero**.

**ZeroDesk asks for a password.** Installing packages, setting the clock by hand and turning ADB on or off need administrator rights. Enter the device user's password (the one you use with `sudo`); it is used for that one action and not stored.

**Does ZeroDesk change how the device works on its own?** No. The launcher and its apps keep working as before.

**A connected device shows "Unreachable".** The desktop you use could not reach it: check that it is on, that ZeroDesk runs there, and that its address still works from the machine you connected it to. If someone chose **Sign Out All** on that device, its access token changed: remove it in Settings → Devices and connect it again with the new token.

**On a Linux computer, an app from Apps does not open.** Desktop apps open in the computer's graphical session; a server without one cannot show them. The message in ZeroDesk says which is the case.

## Security and privacy

- **What is on the network:** ZeroDesk answers HTTP on ports 80 and 8686 of the CardputerZero, and on port 8686 of a Linux computer. While no other ZeroDesk on the network has it, it announces the name `zerodesk.local` over mDNS (through avahi when it runs, else on port 5353 itself); start it with `-lan-name=` to turn that off. Every page and command except the login screen needs a signed-in browser.
- **How signing in works:** a browser gets in only after someone presses OK on the device itself, scans the one-time code shown on the device's screen, or enters the device's access token. The browser then keeps a session cookie that scripts cannot read and that is never sent to other sites. Log out to remove it.
- **Encryption:** the connection is plain HTTP, like most devices on a home network. Use ZeroDesk on networks you trust.
- **Connected devices:** the desktop you sign in to keeps the access tokens of the devices you connect (in `~/.config/zerodesk/peers.json`, readable only by its user) and talks to them for you; the tokens never reach the browser. Anyone signed in to that desktop can use the connected devices, so connect only devices you would let that desktop's users into. **Sign Out All** on a device replaces its token and cuts every desktop that connected with the old one.
- **1Password:** the service account token is kept in `~/.config/zerodesk/connectors/1password.json`, readable only by the device's user, and is never sent to a browser. Tokens go to the 1Password CLI through its environment and input, never its command line. Anyone signed in to the device can use what the service account can reach, so give it access to the ZeroDesk vault only.
- **Privileges:** ZeroDesk runs as the device's normal user, never as root. Actions that need administrator rights ask for your password each time (GitHub edition: unless the device allows `sudo` without one); the password is used once and not stored.
- **Apps with their own windows** run in an isolated frame: they cannot read your session or call ZeroDesk's functions except through the permissions they declare.
- **Your data stays on the device.** ZeroDesk sends nothing about you anywhere. Outside requests: the App Store reads the official CardputerZero Store catalogue, icons, screenshots and packages from GitHub or the Store's China mirror (chosen with a country lookup at ipinfo.io, as the device's own Store does), and checks every package against the Store's checksum; on a Linux computer the App Store reads Flathub's catalogue and images from flathub.org and installs from Flathub with `flatpak`; the first use of Piano downloads the piano samples from a public sample library.

## Update

On a CardputerZero, open **App Store → Updates** in ZeroDesk, or the Store on the device: both update ZeroDesk like any other app. For the GitHub edition, and on a Linux computer, download the newer package and install it the same way. Your settings, connected browsers, connected devices and app data are kept.

## Uninstall

CardputerZero:

```bash
sudo apt remove zerodesk-cp0
```

Linux computer: remove the package `zerodesk-linux` with your package manager (`sudo apt remove zerodesk-linux`, `sudo dnf remove zerodesk-linux`, …), or run `sudo /usr/local/lib/zerodesk/uninstall.sh` after a `.tar.gz` install.

To also remove the access token, connected devices and app data: `rm -rf ~/.config/zerodesk ~/.local/share/zerodesk`.

## For developers

**Give your CardputerZero app a ZeroDesk window.** People who open ZeroDesk on a computer or phone then get your app as a real window, with mouse, keyboard, light and dark appearance and phone layout, instead of a 320×170 picture of the device screen. A web page, a `manifest.webmanifest` and the ZeroDesk SDK are all it takes; hardware apps add a small backend that runs as the device's user. Ship the window inside your normal CardputerZero `.deb` (its files under `/usr/share/<your-package>/`, one `X-ZeroDesk-Web=` line in your launcher entry) and ZeroDesk picks it up; on devices without ZeroDesk nothing changes.

- [docs/APP-SPEC.md](docs/APP-SPEC.md): give a CardputerZero app its own ZeroDesk window (manifest, sandbox, JavaScript SDK), with the example in [examples/level](examples/level).
- [docs/DEVELOPMENT.md](docs/DEVELOPMENT.md): architecture, building, packaging and deploying ZeroDesk.
- [docs/HARDWARE-APPS.md](docs/HARDWARE-APPS.md): the native windows for Compass, Camera, Keyboard Guide, IR, LoRa, GPS, NFC and SubG Chat, and how they share hardware and files with the original apps.

## Contributing

Contributions are welcome, from a typo fix to a new window for someone's app. Small fixes can go straight to a pull request; for bigger changes, open an issue first so we can agree on the approach before you put time into it.

**Report a bug or suggest something.** Open an [issue](https://github.com/richardhxwang/ZeroDesk/issues) and say what you did, what you expected and what happened instead, with the ZeroDesk version (**About This Device**, or `zerodesk-cp0 -version` / `zerodesk -version`) and your browser. A screenshot or short recording helps a lot. Leave out your access token, the sign-in QR code and your network addresses.

**Send a pull request.**

1. Fork the repository and create a branch from `main`.
2. Run the UI from your computer against your own device: `cd ui && pnpm install && ZERODESK_DEVICE=http://<device-host>:8686 pnpm dev`. To install your build on the device, run `./deploy.sh pi@<device-host>`. [docs/DEVELOPMENT.md](docs/DEVELOPMENT.md) explains the layout, the build and the UI rules.
3. Before you send it, run `pnpm check` in `ui/` and `go test ./...` in `agent/`, and look at your change in light and dark, in a wide window and at phone width.
4. Keep one change per pull request, and describe what it changes and how you tried it on a device.

Issues, pull requests and commit messages can be in any language you're comfortable with; English and Chinese are both fine.

**Other ways to help.** Translate ZeroDesk into your language (one file per language in [ui/src/state/i18n/](ui/src/state/i18n/)), give your own CardputerZero app a ZeroDesk window (see [For developers](#for-developers)), or try ZeroDesk on a device and tell us what felt wrong.

## Acknowledgements

Inspired by [macOS Web](https://github.com/PuruVJ/macos-web) by PuruVJ. ZeroDesk builds on [Svelte](https://svelte.dev), [neodrag](https://github.com/PuruVJ/neodrag), [wavesurfer.js](https://wavesurfer.xyz), [smplr](https://github.com/danigb/smplr) with the public-domain Splendid Grand Piano samples, [Framework7 Icons](https://framework7.io/icons/), [xterm.js](https://xtermjs.org), [noVNC](https://novnc.com), [WebSR](https://github.com/sb2702/websr), [popmotion](https://popmotion.io), [coder/websocket](https://github.com/coder/websocket), [creack/pty](https://github.com/creack/pty) and Go's x/image and x/text, and is packaged with [nfpm](https://nfpm.goreleaser.com). Their licences and copyright notices are in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).

## License

ZeroDesk is released under the MIT License; see [LICENSE](LICENSE).
