# ZeroDesk

**English** | [简体中文](README.zh-CN.md)

<!-- #region intro -->

**A desktop for any Linux computer or server, in your computer's or phone's browser.**

ZeroDesk runs on a Linux computer, a cloud server (VPS) or a Raspberry Pi, and on the M5Stack CardputerZero. You use it from the browser of any computer or phone: directly on the same network, at a cloud server's internet address, or from elsewhere through port forwarding, Tailscale or Cloudflare Tunnel; zerodesk.cc gives each device an HTTPS address that browsers trust. On a computer it is a full desktop with windows and a Dock; on a phone it is a home screen of apps. Manage the device's files in Finder, run a Terminal, open its installed desktop apps and its Linux desktop, install apps from Flathub in the App Store, play music and the piano, record voice memos and change settings. Connect several devices and use their windows side by side on one desktop. On a CardputerZero, ZeroDesk also brings its own Store, its screen and its hardware into windows; see [CardputerZero](#cardputerzero). Nothing to install on the computer or phone you open it from, unless you use Tailscale, which runs on both ends.

![ZeroDesk on a Linux server: Finder on the home folder, a Terminal, then Apps](docs/media/linux-hero.webp)

<!-- #endregion intro -->

## Contents

- [Features](#features)
  - [Desktop, Dock and appearance](#desktop-dock-and-appearance) · [Finder](#finder) · [Terminal](#terminal) · [Apps](#apps) · [Linux desktop](#linux-desktop) · [App Store](#app-store) · [Install apps like on a Mac](#install-apps-like-on-a-mac) · [Music](#music) · [Piano](#piano) · [Voice Memos](#voice-memos) · [Settings](#settings) · [Several devices on one desktop](#several-devices-on-one-desktop) · [On your phone](#on-your-phone)
- [What you need](#what-you-need)
- [Install](#install)
  - [Why start at zerodesk.cc](#why-start-at-zerodeskcc) · [Add a device through zerodesk.cc](#add-a-device-through-zerodeskcc) · [Install without zerodesk.cc](#install-without-zerodeskcc) · [Changing the mode later](#changing-the-mode-later)
- [Sign in on the local network](#sign-in-on-the-local-network)
- [Connect another device](#connect-another-device)
- [Connectors](#connectors)
- [CardputerZero](#cardputerzero)
  - [Install on the CardputerZero](#install-on-the-cardputerzero) · [Store edition and GitHub edition](#store-edition-and-github-edition) · [Sign in on the CardputerZero](#sign-in-on-the-cardputerzero) · [The CardputerZero Store](#the-cardputerzero-store) · [Hardware in windows](#hardware-in-windows) · [The CardputerZero's screen](#the-cardputerzeros-screen) · [Launcher apps](#launcher-apps) · [Also on the CardputerZero](#also-on-the-cardputerzero)
- [Tested systems](#tested-systems)
- [Keyboard shortcuts](#keyboard-shortcuts)
- [Troubleshooting and FAQ](#troubleshooting-and-faq)
- [Security and privacy](#security-and-privacy)
- [Update](#update)
- [Uninstall](#uninstall)
- [For developers](#for-developers)
- [Contributing](#contributing)
- [Acknowledgements](#acknowledgements)
- [License](#license)

<!-- #region features -->

## Features

Everything in this section works on a Linux device and on a CardputerZero. What only a CardputerZero has is in [CardputerZero](#cardputerzero).

### Desktop, Dock and appearance

Windows with the familiar traffic lights, resizable from every edge and corner. The Dock works like a Mac's: Finder on the left, then the apps you keep there, then the apps that are open, then the Trash. Drag an icon to move it, drag an app in from Apps or Finder to keep it, drag it out (or right-click **Remove from Dock**) to let it go. The icons magnify under the pointer and shrink to fit a smaller screen. Light and dark appearance, or automatic by time of day, in English or Chinese.

![Dock, Settings and switching to dark appearance](docs/media/desktop.webp)

| Light | Dark |
|---|---|
| ![Desktop, light](docs/media/desktop-light.jpg) | ![Desktop, dark](docs/media/desktop-dark.jpg) |

### Finder

Browse the device's files as the account ZeroDesk runs as, upload by dragging files from your computer into a window, download, rename, move to the Trash, preview with Space, and install `.deb` packages with a double-click where the device installs them (see [Install apps like on a Mac](#install-apps-like-on-a-mac)).

![Finder on a Linux home folder: opening a folder and previewing a file](docs/media/linux-finder.webp)

### Terminal

A full shell on the device, as the account ZeroDesk runs as, with tabs and splits, find, clickable links, inline images, copy from the shell (OSC 52), and files dropped onto the window uploaded to `~/Downloads` with their paths typed in.

Colour schemes that follow light and dark appearance, fonts (including Nerd Fonts for Powerline prompts, or any font installed on your computer) and shell add-ons such as Oh My Zsh, Powerlevel10k, Starship, fzf and zoxide are in **Settings → Terminal**. Nothing is bundled: each one is downloaded when you pick it and checked against a checksum pinned in ZeroDesk.

![Terminal on Linux running uname, ls and df](docs/media/linux-terminal.webp)

### Apps

The apps installed on the device, sorted by category, with search. Type to filter, press Return to open. On a Linux computer these are its installed desktop apps (those in its application menu, Flathub apps from the App Store among them); each opens in the computer's graphical session, when there is one. A server without a graphical session cannot show them. On a CardputerZero, Apps lists the apps of its launcher; see [Launcher apps](#launcher-apps).

![Apps on a Linux computer: its installed desktop apps, and opening one](docs/media/linux-apps.webp)

### Linux desktop

The device's graphical Linux desktop in a window, used with your mouse and keyboard. On a Linux computer this needs a wlroots Wayland session (labwc, sway, Wayfire…) running for the account ZeroDesk runs as, with `wayvnc` and `wlr-randr` installed; GNOME and KDE Plasma sessions are not supported yet. ZeroDesk starts `wayvnc` only while the window is open, listening on the device itself only (127.0.0.1), and passes it through the signed-in connection.

![The Linux desktop window: labwc with an app and keyboard input](docs/media/linux-desktop.webp)

### App Store

Laid out like the Mac App Store: Discover, Categories, search and Updates (with a badge when an update is waiting), and a page for each app. On a Linux computer the App Store shows the apps of [Flathub](https://flathub.org) and installs them with `flatpak` for the account ZeroDesk runs as, with no administrator rights, except once to install `flatpak` itself with **Install Flatpak**. Installed apps can be updated and uninstalled, and appear in **Apps**. The first app may take a while: it also downloads the shared runtime it needs, which can be several hundred MB. Installs run on the device: closing the window does not stop them, and the window shows their progress again when it opens. With several devices connected, pick a device at the top of the sidebar to see its store. On a CardputerZero the App Store shows the CardputerZero Store instead; see [The CardputerZero Store](#the-cardputerzero-store).

![App Store with Flathub: Discover, an app page, Get, installing and opening it](docs/media/linux-appstore.webp)

### Install apps like on a Mac

Drop a `.deb` from your computer anywhere on ZeroDesk, or double-click one in Finder. It opens like a disk image: the app on the left, Applications on the right. Drag the app onto Applications, enter your password, and it is installed, with its dependencies. An installed version is replaced only after you confirm. This works on a Linux computer that installs `.deb` packages with dpkg and apt (Debian, Ubuntu and their relatives), and on a CardputerZero.

![Dropping a .deb on ZeroDesk and dragging it to Applications](docs/media/install.webp)

### Music

Plays the songs in the device's `~/Music` folder: a library with search, a player bar with shuffle and repeat, and drag-and-drop to add songs.

![Music](docs/media/music.webp)

### Piano

An 88-key piano with real grand-piano samples. Play with the mouse (slide across the keys for a glissando) or with the keyboard; sustain pedal and octave controls in the toolbar.

![Piano](docs/media/piano.webp)

### Voice Memos

Records with the device's microphone: a Linux computer's sound card, or the CardputerZero's built-in microphone. Voice Memos appears on a device that has one. Scrub through the waveform, skip 15 seconds, rename and delete recordings. At a plain `http://` address browsers turn the microphone off; see [Why start at zerodesk.cc](#why-start-at-zerodeskcc).

![Voice Memos](docs/media/voicememos.webp)

### Settings

On a Linux computer: Network, Devices, Connectors, General (names, signed-in browsers, Secure Address), Appearance (light and dark, wallpaper: built-in pictures with light and dark versions or your own photo, language), Terminal, and Date & Time. A CardputerZero has more panes for its hardware; see [Also on the CardputerZero](#also-on-the-cardputerzero).

![Settings on Linux: General › Secure Address, Network and About This Device](docs/media/linux-settings.webp)

### Several devices on one desktop

Connect your ZeroDesk devices to each other in **Settings → Devices**, for example two Linux servers, or a Linux PC and a CardputerZero, and use them side by side in one desktop: every device is listed alike, in **Settings → Devices** and in the **Devices** menu, with its windows (Finder, Terminal, Settings, About…, and the Linux desktop, the App Store and a CardputerZero's screen where the device has them). With several devices, every window has its device's name in the title and its device's icon on its Dock icon. When the device whose address you opened has no window of a kind, for example no CardputerZero screen or no Linux desktop, its Dock icon opens that window of a connected device that has one. See [Connect another device](#connect-another-device).

![Two Linux devices on one desktop: a window of each, and the Devices menu](docs/media/linux-devices.webp)

### On your phone

On a phone ZeroDesk becomes an iPhone-style home screen: pages of app icons, a widget with the device's name, system, address and free space (and its battery and temperature when it has them), a Dock, and apps that open full screen. At an HTTPS address, add it to your home screen for a full-screen app. To sign in on the phone, open the one-time sign-in link from the device or enter a sign-in code on zerodesk.cc (see [Sign in on the local network](#sign-in-on-the-local-network)); a CardputerZero also shows a code on its screen to scan with the phone's camera.

![ZeroDesk on a phone, connected to a CardputerZero: home screen, App Store and Compass](docs/media/phone.webp)

<!-- #endregion features -->

<!-- #region install -->

## What you need

This page uses two words for two kinds of machine:

- **Device:** a machine with ZeroDesk installed, such as a cloud server (VPS), a Linux computer at home, a Raspberry Pi or a CardputerZero.
- **Computer:** the machine you open ZeroDesk from. It only needs a browser; nothing gets installed on it. A phone works too.

Devices:

- **Linux device:** a 64-bit x86 or ARM machine with systemd or OpenRC (Debian, Ubuntu, Fedora, openSUSE, Arch, Alpine and others). A graphical desktop is optional. To open the device's desktop apps from **Apps**, it needs a graphical session and `gio` or `gtk-launch`; most desktop installs have them, and on a minimal Debian or Ubuntu, for example, `sudo apt install libglib2.0-bin` adds `gio`. Without either, opening an app says the device has no desktop launcher. Linux devices are new in 0.5.0, which is a pre-release (0.5.0-beta) for now; [Tested systems](#tested-systems) lists what has been tested and what has not yet.
- **CardputerZero:** its standard system (the image with the APPLaunch launcher, Debian 13); see [CardputerZero](#cardputerzero).
- **Network:** the device and the computer on the same network; or, for a device elsewhere, a cloud server's internet address, or Tailscale, port forwarding or Cloudflare Tunnel from [Connectors](#connectors).

On the computer, any current Chrome, Edge, Safari or Firefox.

## Install

There are two ways:

- **Through zerodesk.cc (recommended):** the device gets an HTTPS address that browsers trust, and your browser signs in by itself when the install finishes. One computer is all you need.
- **Without zerodesk.cc:** the device contacts no ZeroDesk service; you use its local address or your own domain. See [Install without zerodesk.cc](#install-without-zerodeskcc).

### Why start at zerodesk.cc

zerodesk.cc solves three things a device cannot solve on its own:

1. **HTTPS.** Browsers only trust certificates for public domain names, issued by a public certificate authority. A device on a local network, or a freshly installed server, has no such name and is left with HTTP. Over HTTP, anyone on the same network can capture your access token, and browsers turn off the microphone (used by Voice Memos), the clipboard and "Add to Home Screen". zerodesk.cc gives every device a name, for example `192-168-1-23.k3x9m2q7p4ab.zerodesk.cc`, and gets a certificate for it. The certificate's private key is made on the device and stays there.
2. **The first sign-in.** A new device often has no screen or keyboard, and you need neither its address nor its access token: zerodesk.cc makes an install command with a claim key in your browser, the device reports back once it is installed, and your browser signs in.
3. **One place to start.** Devices you add appear in **Your devices** on zerodesk.cc; open one with a click next time.

zerodesk.cc has no accounts and collects no personal information. For each device it keeps a random ID, a hash of the device's secret, the dates the device registered and last made contact, its DNS records (that is, its addresses) and its newest certificate. For a "Your devices" list synced with an account key, it keeps the encrypted list, a hash of its access value, its version and the date it was last used, and for each passkey its public key with the data used to check it, the account key wrapped by it and the date it was added. What it sees, how long it keeps it and how to check this yourself: [docs/PRIVACY.md](docs/PRIVACY.md). If zerodesk.cc is down, certificates already issued keep working and devices stay reachable over HTTP.

### Add a device through zerodesk.cc

Do these steps on your computer. The claim keys, sign-in codes, device IDs and IP addresses below are examples; yours will differ.

#### Linux device or cloud server

![zerodesk.cc/add: choosing Linux / VPS, copying the install command, and the Options](docs/media/linux-add.webp)

1. In your computer's browser, open <https://zerodesk.cc/add> and choose **Linux / VPS**.
2. The page shows an install command. Click **Copy**. It looks like this:

   ```bash
   curl -fsSL https://zerodesk.cc/install | sudo sh -s -- --claim K7M2-Q9PX-4TB8-W3NA
   ```

   What follows `--claim` is the claim key for this device (for example the one above). Your browser made it just now, and it signs in one browser. Do not share it. Paste the command once. After copying, the page shows **Waiting for your device**. **Keep this page open.** The page can wait for the device for 24 hours from when it made the key, and the device accepts the key for 24 hours from when the install stored it; [docs/PRIVACY.md](docs/PRIVACY.md#signing-in-with-a-code) has each limit.

   Under **Options** on that page you can also add a Tailscale auth key or a Cloudflare Tunnel token (see [Connectors](#connectors)). The page puts them into the command; it does not send them to zerodesk.cc or keep them in the browser's storage. Like the claim key, they stay in the shell history of the terminal you paste the command into; [Connectors](#connectors) says how to delete that line, or how to enter them on the device afterwards instead.

3. In your computer's terminal, log in to the device, for example:

   ```bash
   ssh root@203.0.113.10
   ```

   Your provider's web console works too. Paste the command you copied and press Return. If the device has no `curl` (Kali, Alpine and other minimal images), install it first: `sudo apt install -y curl` (Debian, Ubuntu, Kali), `sudo dnf install -y curl` (Fedora, RHEL), `sudo apk add curl` (Alpine), `sudo pacman -S curl` (Arch), `sudo zypper install curl` (openSUSE).

4. Wait a minute or two (mostly for the certificate, usually about 30 seconds). When the install finishes, the terminal shows something like:

   ```text
   zerodesk: downloading https://github.com/richardhxwang/ZeroDesk/releases/download/v0.5.0-beta/zerodesk-linux-amd64.tar.gz
   zerodesk: runs as 'alice' (change it in /etc/systemd/system/zerodesk.service.d/user.conf)
   zerodesk: stored for 'alice': claim
   zerodesk: running as 'alice'
   zerodesk: open http://zerodesk.local:8686 (if another ZeroDesk on this network has that name: http://my-server:8686); the access token is in /home/alice/.config/zerodesk/token
   The zerodesk.cc tab that made the install command signs in by itself.
   Open zerodesk.cc and enter 5XEG-2FE0
   Or open this one-time sign-in link (10 minutes, works once): https://k3x9m2q7p4ab.zerodesk.cc:8686/q/…
   installed /usr/local/bin/zerodesk 0.5.0-beta; remove with: sudo /usr/local/lib/zerodesk/uninstall.sh
   ZERODESK_STATUS=ok
   ZERODESK_SIGNIN_URL=https://k3x9m2q7p4ab.zerodesk.cc:8686/q/…
   ZERODESK_CODE=5XEG-2FE0
   ZERODESK_REACHABLE=yes
   ZERODESK_ERROR=
   ```

   Lines starting with `zerodesk:` record the install, always in English; the other messages follow the device's system language. The last five lines are for scripts and AI agents. `ZERODESK_REACHABLE` says whether the device can be reached from the internet: `yes` or `no` on a cloud server, `unknown` for a device at home or on a local network.

5. Back in the browser, the waiting page opens the device's ZeroDesk desktop, signed in.

**The terminal says port 8686 can't be reached from the internet** (`ZERODESK_REACHABLE=no`): your provider's firewall (security group) blocks the port. In the provider's console, add an inbound rule for TCP 8686 to this server's security group, then run `sudo zerodesk -signin-link` on the device and open the new link it prints. The installer opens the port in the device's own firewall (ufw, firewalld) by itself.

**Which account ZeroDesk runs as:** the account that ran `sudo`; it sees only that account's files and apps. When you are logged in as root, the installer picks a regular account with a login session, or else the one with the lowest number. Running the install command again on the same device keeps the account it already runs as. To choose one, add `--user <name>` to the end of the command, for example `--user alice`.

#### Raspberry Pi

> The packaging and first-boot script for this path are done, but it has not been run on a real Raspberry Pi yet.

1. On <https://zerodesk.cc/add>, choose **Raspberry Pi** and click **Download zerodesk.txt** and **Download vendor-data**. Keep the page open.
2. Install and open [Raspberry Pi Imager](https://www.raspberrypi.com/software/) on your computer. Choose your Raspberry Pi model, **Raspberry Pi OS Lite (64-bit)** and your card. In **OS customisation**, enter your Wi-Fi name and password and set a user name and password, then write the card.
3. Put the card back into your computer, open the partition called `bootfs`, copy both `zerodesk.txt` and `vendor-data` into it, and eject the card.
4. Put the card into the Raspberry Pi and switch it on. On its first start it moves the values of `zerodesk.txt` into a folder only root can read and deletes the file, connects to the network, installs ZeroDesk with the same install command as above and reports back. This usually takes 3 to 5 minutes.
5. The waiting page on your computer opens the Raspberry Pi's desktop, at an address like `https://192-168-1-23.k3x9m2q7p4ab.zerodesk.cc:8686`.

The Raspberry Pi looks for the network for about 20 minutes after it starts. If the page is still waiting after that, check the Wi-Fi name and password, and that the Raspberry Pi and your computer are on the same network. Connect a display, or log in with `ssh <user>@<pi-address>`, and look at `/var/log/zerodesk-firstboot.log`. Once the Pi has network, run `sudo sh /var/lib/zerodesk-firstboot/zerodesk-firstboot.sh` on it. It does only what is left of the install (with a Cloudflare Tunnel token, that includes `cloudflared` until it is installed, also without GitHub) and never stores a claim key a second time; if the waiting page then does not open the desktop by itself, run `sudo zerodesk -signin-link` on the Pi and open the link it prints.

#### CardputerZero device

On <https://zerodesk.cc/add>, the **CardputerZero** choice shows its two steps: install ZeroDesk from the device's Store, then enter the sign-in code on its screen. They are described in [Install on the CardputerZero](#install-on-the-cardputerzero).

#### Let an AI agent install it

If you use an AI agent such as Claude Code or Codex on your computer, it can install ZeroDesk on a Linux device for you over SSH:

1. On <https://zerodesk.cc/add>, choose **Linux / VPS** and enter the device's login under **Device SSH address**, for example `root@203.0.113.10`.
2. Click **Copy prompt for an AI agent** and paste it to your agent as it is. It reads like:

   ```text
   Install ZeroDesk on the server root@203.0.113.10 for me. First run `curl -fsSL https://zerodesk.cc/install/agent.md` and follow what it prints exactly. Log in to that server over SSH to install; do not install on the computer you are running on. The claim key is K7M2-Q9PX-4TB8-W3NA. When done, tell me ZERODESK_SIGNIN_URL and whether the port is reachable from the internet.
   ```

3. The agent reads the [install instructions](https://zerodesk.cc/install/agent.md) with `curl` (the repository copy is [docs/AGENT-SETUP.md](docs/AGENT-SETUP.md)), installs on the device over SSH, and tells you the sign-in link and whether the port can be reached. The instructions forbid it to print or store the claim key and tokens, to turn off a firewall, or to restart the device. If the device's SSH needs a password, the agent hands the install command to you to run.

#### Opening your devices later

On any computer, open <https://zerodesk.cc>. **Your devices** lists the devices you added; click **Open** to go in.

The list is kept in this browser only. To use it in other browsers, open **Account**:

- **Create an account key:** the page shows the key once. Save it in your password manager or print it. In another browser, choose **Use my account key** and enter it to get the list back.
- **Add a passkey:** after creating an account key you can add a passkey, and use your fingerprint, face or device password instead of typing the key.

This browser keeps the list, with each device's name, addresses and access token, in its local storage, not encrypted; once you created or entered an account key, the key is kept there too. Use it only in your own browser profile. The copy synced to zerodesk.cc is encrypted in your browser before upload and the account key is never sent, so the service cannot read the list. Everything the page keeps in the browser is listed in [docs/PRIVACY.md](docs/PRIVACY.md#what-the-zerodeskcc-page-keeps-in-your-browser).

### Install without zerodesk.cc

On a Linux device, download the installer from GitHub instead:

```bash
curl -fsSL https://github.com/richardhxwang/ZeroDesk/releases/download/v0.5.0-beta/install.sh | sudo sh -s -- <options>
```

When it finishes, the terminal prints a one-time sign-in link (10 minutes, works once). Open it in your computer's browser to sign in without looking up the access token.

A CardputerZero is installed from its Store or with the GitHub edition's package (see [CardputerZero](#cardputerzero)); switch its mode afterwards with the commands in [Changing the mode later](#changing-the-mode-later).

#### HTTP only

Option: `--https=off`. The device contacts no ZeroDesk service from then on (a device that had an HTTPS address before only finishes removing its old names). The terminal ends with:

```text
Open this one-time sign-in link (10 minutes, works once): http://192.168.1.50:8686/q/…
installed /usr/local/bin/zerodesk 0.5.0-beta; remove with: sudo /usr/local/lib/zerodesk/uninstall.sh
ZERODESK_STATUS=ok
ZERODESK_SIGNIN_URL=http://192.168.1.50:8686/q/…
ZERODESK_CODE=
ZERODESK_REACHABLE=unknown
ZERODESK_ERROR=
```

Later, on the same network, open `http://zerodesk.local:8686` or the device's IP address; see [Sign in on the local network](#sign-in-on-the-local-network).

A claim key does nothing in this mode: the device stores one given with `--claim`, but never posts it, so a zerodesk.cc page waiting for it keeps waiting. Leave `--claim` out, and sign in with the link above.

This suits devices on your local network. On a cloud server the link crosses the internet unencrypted, and the terminal suggests an SSH tunnel through the address and port ZeroDesk listens on, for example: on your computer run `ssh -o ExitOnForwardFailure=yes -o ClearAllForwardings=no -L '127.0.0.1:8686:127.0.0.1:8686' root@203.0.113.10`, keep it running, and open `http://127.0.0.1:8686/q/…` (the same link with `127.0.0.1:8686` as the address). Copy the command the terminal prints: it names the address ZeroDesk listens on (for example `[::1]` when it listens only there), the quotes keep zsh from misreading it, and for a port below 1024 it uses port 8686 on your computer. If ssh exits because the local port is already in use, do not open the link: something else holds that port, often another tunnel, and the browser may still keep that device's sign-in for this address, in this window or another. Find what holds it (for example `lsof -nP -iTCP:8686 -sTCP:LISTEN` on macOS or `ss -ltnp 'sport = :8686'` on Linux). If it is another tunnel, close every page opened through it and close the tunnel; otherwise stop that program if you can. Then run the command again, and open the link in a browser profile that has never opened `127.0.0.1`, or in a new private window after closing every private window already open.

#### Your own domain

For a domain you host on Cloudflare. The device gets its own certificate from Let's Encrypt and writes its own DNS records under your domain; zerodesk.cc is not involved.

1. In the Cloudflare dashboard, open **My Profile → API Tokens → Create Token**, use the **Edit zone DNS** template, choose only your domain (for example `example.com`) under **Zone Resources**, create the token and copy it.
2. Add these options to the install command (with your domain and token):

   ```bash
   … | sudo sh -s -- --https=domain --domain example.com --cloudflare-dns-token <your token>
   ```

3. The sign-in link at the end looks like `https://k3x9m2q7p4ab.example.com:8686/q/…`.

Each address of the device gets a name under `k3x9m2q7p4ab.example.com`, for example `192-168-1-23.k3x9m2q7p4ab.example.com`. `k3x9m2q7p4ab.example.com` itself points at the device's public addresses: its own (for example a public IPv6 address) and, while port forwarding is on, the router's internet address. When the router forwards a different port than the one ZeroDesk listens on, it points only at the device's own public addresses, if it has any.

The token is kept only on the device, in a file readable by its account alone (mode 0600), and is never printed or logged.

#### Your own issuing server

For giving many devices certificates under your own domain from one place:

1. Run the issuing service on your server as described in [services/cert/README.md](services/cert/README.md), including the Cloudflare token's permissions and a systemd unit.
2. Install each device with (your server's address):

   ```bash
   … | sudo sh -s -- --https=server --cert-server https://cert.example.com
   ```

Everything else works as in the default mode, with names and certificates from your own service.

#### Install a package by hand

Download the package for your distribution and processor (`amd64`/`x86_64` for most PCs, `arm64`/`aarch64` for a Raspberry Pi 4 or 5 and other ARM boards) from the **Releases** page, then:

| Distribution | Command |
|---|---|
| Debian, Ubuntu, Raspberry Pi OS | `sudo apt install ./zerodesk-linux_<version>-<rev>_<arch>.deb` |
| Fedora, RHEL, Rocky, Alma | `sudo dnf install ./zerodesk-linux-<version>-<rev>.<arch>.rpm` |
| openSUSE | `sudo zypper install --allow-unsigned-rpm ./zerodesk-linux-<version>-<rev>.<arch>.rpm` |
| Arch Linux | `sudo pacman -U ./zerodesk-linux-<version>-<rev>-<arch>.pkg.tar.zst` |
| Alpine | `sudo apk add --allow-untrusted ./zerodesk-linux_<version>-r<rev>_<arch>.apk` |
| anything else with systemd or OpenRC | unpack `zerodesk-linux-<version>-<rev>-linux-<arch>.tar.gz` and run `sudo ./install.sh` |

ZeroDesk runs as the account that ran `sudo`, starts on port 8686, and starts again with the device. A package install uses zerodesk.cc's HTTPS address by default; run `sudo zerodesk -signin-code` afterwards for a sign-in code or a one-time link, or change the mode with the commands in the next section. A package installed over an install made with the install command takes its place and keeps its account setting.

### Changing the mode later

- **Signed in:** in **Settings › General › Secure Address**, choose ZeroDesk, Own Domain, Own Issuing Server or Off under **Certificate**. If this page is open at an HTTPS address that the new mode no longer serves, it moves to the device's plain address and stays signed in. When that address is on the internet, the card asks first, with an **Open** button, because the connection there is not encrypted. When the device cannot tell which other address of it this browser reaches, the card asks before anything changes: **Cancel** leaves the mode as it is; **Change Anyway** makes the change, and the page then says to open the device at its local address on the same network.
- **Can't sign in:** run one of these in the device's terminal; it takes effect within 30 seconds:

  ```bash
  sudo zerodesk -https off
  sudo zerodesk -https zerodesk
  sudo zerodesk -https domain -domain example.com -cloudflare-dns-token -   # reads the token from standard input
  sudo zerodesk -https server -cert-server https://cert.example.com
  ```

  Each command says what it removed from the old service or domain. Its exit status: 0 the mode is in force and nothing is left to remove; 3 the mode is in force, but removing the old names is still to do or could not be confirmed (see [Uninstall](#uninstall)); 4 the mode is not in force, because another change was saved after it or applying it failed (run the command again); 1 the setting could not be stored; 2 wrong options. Switching from Off back to ZeroDesk gives the device a new name, so earlier addresses and links stop working; the certificate is usually ready within a minute.

- **A new sign-in link or code:** `sudo zerodesk -signin-link` prints a one-time sign-in link; `sudo zerodesk -signin-code` prints a sign-in code for zerodesk.cc and a one-time link.

On a CardputerZero the command is `zerodesk-cp0`.

<!-- #endregion install -->

<!-- #region signin -->

## Sign in on the local network

Without a sign-in code from zerodesk.cc, you can sign in directly on the same network.

The simplest way: run `sudo zerodesk -signin-link` in the device's terminal and open the link it prints in your computer's or phone's browser.

Or open `http://zerodesk.local:8686`, which moves to the device's own address (if another ZeroDesk on the network already has that name, or the page does not open: `http://<device-name-or-address>:8686`) and enter the access token. It is in `~/.config/zerodesk/token` of the account ZeroDesk runs as; on the device, as that account, run:

```bash
cat ~/.config/zerodesk/token
```

A Linux device has no screen of its own to confirm a code on, so it does not offer four-digit pairing. A CardputerZero does, and also shows a code to scan with a phone: see [Sign in on the CardputerZero](#sign-in-on-the-cardputerzero).

<!-- #endregion signin -->

<!-- #region connect -->

## Connect another device

Once connected, the other device's windows appear in the **Devices** menu in the menu bar of the desktop you use. The device you are using reaches the other one itself, so the other device only needs to be reachable from that device, not from your browser.

**On the same network:** open **Settings → Devices**. **Found on This Network** lists the other ZeroDesks on the network. Click **Connect**; if asked, enter a sign-in code from that device (from `sudo zerodesk -signin-code` on a Linux device, or the one on a CardputerZero's screen).

**Through zerodesk.cc:** with two or more devices in **Your devices**, click **Connect them**. zerodesk.cc only sets up directions that work: devices on the same network connect both ways; a device at home can connect to a cloud server, but the server cannot reach your home unless both use Tailscale.

**By hand:**

1. On the device you want to add, open **Settings → Devices** and copy its **Access Token** (or read `~/.config/zerodesk/token` there).
2. On the desktop you use, open **Settings → Devices** (or **Devices → Connect a Device…** in the menu bar), enter the other device's address (for example `192.168.1.50`, `my-server` or `cardputerzero.local`, or `name:port`; port 8686 is assumed) and the token, and click **Connect**.
3. Its windows are now in the **Devices** menu. Click a device in Settings → Devices to open its Finder; use the ⋯ button to rename or remove it.

### On another network

A device elsewhere (a cloud server, a computer at another place) can be connected in four ways:

- **Tailscale:** install Tailscale on both devices and sign in to the same account (see [Connectors](#tailscale)), then enter the other device's Tailscale address (`100.x.y.z`) or MagicDNS name.
- **HTTPS address:** when the other device has an HTTPS address from zerodesk.cc or your own domain, or sits behind Cloudflare Tunnel or a reverse proxy, enter its `https://` address.
- **SSH:** choose **Connect via → SSH** and enter `user@host` (or `user@host:2222`). The device you use opens an SSH tunnel to the other one with its own account's SSH keys and `known_hosts`, and keeps it open while connected. It never asks for a password or accepts an unknown host key, so connect once with `ssh user@host` in this device's terminal first. **ZeroDesk port** is the port ZeroDesk listens on there (8686). Leave **Access token** empty to have it read over SSH: log in as the account ZeroDesk runs as there, and nothing has to be copied by hand. Nothing needs to be open on the other device except SSH.
- **Connect them** on zerodesk.cc, as above.

A plain `http://` address outside your local network, Tailscale or this device is refused, because the access token would cross the internet unencrypted.

<!-- #endregion connect -->

<!-- #region connectors -->

## Connectors

**Settings → Connectors** links ZeroDesk to services it uses for you. Installing software asks for the device account's password (the one you use with `sudo`), unless the device allows `sudo` without one; packages come from each vendor's own repository, and the signing key is checked against the vendor's published fingerprint first. Keys and tokens are kept on the device in files readable by its account alone (mode 0600), never logged or sent to the browser. ZeroDesk hands them to other programs through their environment, their standard input or a 0600 file, never as command-line arguments.

**Values in the install command.** A claim key, Tailscale auth key, Cloudflare Tunnel token or Cloudflare DNS token given to the installer is part of the one command you paste. The installer reads each value once and moves it into a 0600 file of the account ZeroDesk runs as. It cannot remove the command from the shell history of the terminal you pasted it into: on the device when you pasted it into an SSH session or web console, or on your computer when you ran it there. To delete that line in bash, `history | tail` shows the line's number, `history -d <number>` deletes it, and `history -w` saves the change; in zsh, delete the line from `~/.zsh_history`. To keep a key or token out of the history altogether, leave it out of the command and enter it on the device afterwards, where the table below says.

| Value | Where you enter it | Where the device keeps it |
|---|---|---|
| Claim key | Made by <https://zerodesk.cc/add> in your browser. It goes in the install command (`--claim`) or, for a Raspberry Pi, in `zerodesk.txt` | `~/.config/zerodesk/https/claim.json`, deleted once a browser has signed in with it. The device accepts it for 24 hours after the install stored it; after that it is deleted the next time the device reads it ([details](docs/PRIVACY.md#signing-in-with-a-code)) |
| Cloudflare DNS token (own domain) | `--cloudflare-dns-token`; or **Settings › General › Secure Address**, **Own Domain**, field **Cloudflare Token**; or `sudo zerodesk -https domain -domain example.com -cloudflare-dns-token -`, which reads it from standard input | `~/.config/zerodesk/https/cloudflare-token`; once it has worked for the domain, also in `~/.config/zerodesk/https/device.json`, with the ID of the zone the records were written to, so the device's records can still be removed after a switch to another domain |
| Cloudflare Tunnel token | `--cloudflare-tunnel-token`; **Options** on zerodesk.cc/add; or **Settings → Connectors → Cloudflare Tunnel**, field **Tunnel token** | `~/.config/zerodesk/connectors/cloudflare-tunnel.json` |
| Tailscale auth key | `--tailscale-authkey`; **Options** on zerodesk.cc/add; or **Settings → Connectors → Tailscale**, field **Auth key** | From the install: `~/.config/zerodesk/connectors/tailscale.json`, until the device has joined. Pasted in Settings: only for the sign-in, in a temporary 0600 file |

For a Raspberry Pi, the `zerodesk.txt` you downloaded holds the same values. The Pi deletes the copy on the card; delete the one in your computer's downloads folder yourself.

### 1Password

ZeroDesk keeps device access tokens in 1Password, so you never have to look one up on a device:

1. On each device, open **Settings → Connectors**. If the 1Password CLI is missing, click **Install** (from 1Password's own package repository: Debian, Ubuntu, Raspberry Pi OS, Fedora, RHEL, openSUSE; elsewhere **Download** opens 1Password's download page).
2. Paste a [1Password service account](https://developer.1password.com/docs/service-accounts/) token, click **Connect** and choose a vault the service account can write to.
3. The device saves its access token in that vault as a Login item, `ZeroDesk — <hostname>`, tagged `zerodesk` and with a tag for its device ID (so two devices with the same name never overwrite each other), with the addresses it can be reached at (its HTTPS addresses, and its local IPv4 and IPv6 addresses); they are updated when they change. **Sign Out All** saves the new token there.
4. On the desktop you use, **Settings → Devices → 1Password → Show Devices** lists the devices in the vault. **Connect** reads the token from 1Password on the device itself; it never reaches your browser.

The sign-in page also works with the 1Password browser extension, which can fill in the token from that item.

### Tailscale

Makes a device reachable from any network without opening a port. Your computer needs Tailscale too, signed in to the same account.

**During the install:** in the Tailscale admin console, open **Settings → Keys** and click **Generate auth key**. One-off (Reusable off) and Pre-approved are recommended. Copy the key, which starts with `tskey-`. On zerodesk.cc, put it in **Options → Tailscale auth key** when adding the device; without zerodesk.cc, add `--tailscale-authkey <your key>` to the install command.

**Afterwards:** in **Settings → Connectors → Tailscale**, click **Install** and enter the device account's password. Then either:

- click **Sign In**, then the **Sign-in link** that appears, and sign in to Tailscale in your computer's browser. The card shows **Waiting for sign-in in the browser** and updates by itself; or
- paste a key under **Auth key** and click **Sign In**.

The card shows **Account** (signed in or not) and **Connection** (Connected, Starting or Stopped) on separate rows; when it is stopped, click **Connect** to bring it back. When connected, it also shows the tailnet, the device's `100.x.y.z` address and its MagicDNS name; use that address to open ZeroDesk from anywhere. With zerodesk.cc's HTTPS addresses, it also gets an HTTPS name, for example `https://100-64-1-2.k3x9m2q7p4ab.zerodesk.cc:8686`.

### Port forwarding

Makes a device at home reachable from the internet directly. In **Settings → Connectors → Port forwarding**, turn on **Internet access**. ZeroDesk asks your router, over UPnP or NAT-PMP, to forward port 8686 to this device, renews the lease, and removes the forwarding when you turn it off or ZeroDesk exits. The card shows the router's internet address and **Reachability**.

- If the router offers neither UPnP nor NAT-PMP, the card shows the manual steps: in the router's admin page, under Port Forwarding or Virtual Server, forward TCP 8686 to this device's local IP address.
- If it reports carrier-grade NAT, your connection shares its address with other customers and port forwarding cannot make the device reachable; use Tailscale instead.

### Cloudflare Tunnel

Publishes ZeroDesk under your own domain on Cloudflare, with no port opened.

1. In the Cloudflare dashboard, open **Zero Trust → Networks → Tunnels**, click **Create a tunnel**, choose **Cloudflared**, name it, and copy the token from the install command on that page (the part starting with `eyJ`).
2. On the device: in **Settings → Connectors → Cloudflare Tunnel**, click **Install**, paste the token under **Tunnel token** and click **Connect**. You can also add `--cloudflare-tunnel-token <your token>` to the ZeroDesk install command, or put it in **Options** on zerodesk.cc.
3. Back in Cloudflare, under the tunnel's **Published application routes** (**Public Hostname** in older dashboards), add a hostname (for example `desk.example.com`) with the service shown on the card under **Service** (`http://localhost:8686`).
4. Enter the same hostname under **Public hostname** on the card and save it, so ZeroDesk accepts that address. Then open `https://desk.example.com`. Cloudflare serves that address over HTTPS and passes it through the tunnel to `http://localhost:8686` on the device, whichever mode is set under Secure Address.

<!-- #endregion connectors -->

<!-- #region cardputerzero -->

## CardputerZero

ZeroDesk for CP0 runs on the M5Stack CardputerZero with its standard system (the image with the APPLaunch launcher, Debian 13). Everything in [Features](#features) works there too. This section is what is specific to it: installing from its Store, its two editions, signing in on the device, the CardputerZero Store, its hardware in windows, its own screen and its launcher apps.

![ZeroDesk on a CardputerZero: opening Finder and Piano from the Dock and Apps](docs/media/hero.webp)

### Install on the CardputerZero

1. On the CardputerZero, open **Store**, search for **ZeroDesk for CP0** or its share code **ZDCP**, install it, and open **ZeroDesk** from the launcher.
2. The screen shows a sign-in code, for example:

   ```text
   zerodesk.cc · 7K3M-Q2PX
   ```

3. On your computer, open <https://zerodesk.cc>, click **Sign-in code** and enter the 8 characters from the screen; the dash is optional. The browser opens the CardputerZero's desktop.

A sign-in code works once, for 10 minutes; the screen shows a new one when it expires. With a phone at hand, you can also scan the QR code on the screen.

ZeroDesk starts right away and every time the device starts. It needs about 6 MB of memory while nobody is connected. Its entry in the device's launcher shows whether it is running and the address to open.

### Store edition and GitHub edition

<a id="cardputerzero-github-edition"></a>

ZeroDesk for CP0 comes in two editions built from the same source:

| | Store edition | GitHub edition |
|---|---|---|
| Where | CardputerZero Store | this repository's **Releases** page |
| File | `zerodesk-cp0_<version>-<rev>_arm64.deb` | `zerodesk-cp0_<version>-<rev>+full_arm64.deb` |
| All apps and features in this README | ✓ | ✓ |
| Installing packages, setting the clock by hand, ADB | asks for your password each time | asks for your password, or runs directly if your device allows `sudo` without one |
| Opening device apps that the launcher runs as administrator (from ZeroDesk's Apps) | open them from the device's launcher | ✓ when `sudo` works without a password |

To install the GitHub edition, download the latest `zerodesk-cp0_<version>-<rev>+full_arm64.deb` from the **Releases** page, copy it to the CardputerZero with `scp` or a USB drive, and run in its terminal:

```bash
sudo apt install ./zerodesk-cp0_<version>-<rev>+full_arm64.deb
```

**Upgrading from 0.2.8 or earlier:** the package used to be called `zerodesk` and is now `zerodesk-cp0` (another Store app has the name `zerodesk`). Install the new package as usual; it takes over from the old one and removes it a few seconds later, and your settings, signed-in browsers and app data stay. Reload the page if it loses the connection.

### Sign in on the CardputerZero

Besides a sign-in code from zerodesk.cc and the commands in [Sign in on the local network](#sign-in-on-the-local-network) (with `zerodesk-cp0` in place of `zerodesk`), a CardputerZero confirms a browser on its own screen.

On a phone, the quickest way: open **ZeroDesk** in the device's launcher and scan the code on its screen with your phone's camera. The code works once and changes every two minutes.

1. **Open the address.** In the browser on your computer, go to **http://zerodesk.local** (a CardputerZero also answers on port 80). With more than one ZeroDesk on the network, only one of them has that name; the others keep their own, such as **http://cardputerzero.local**. The page first moves to the device's own address (for example `http://192.168.1.23`) and signs in there, never on the shared name `zerodesk.local`. The ZeroDesk entry in the launcher shows which address this device has. If that page does not open, use the device's IP address instead (the launcher's **IP Panel** app shows it): `http://<ip-address>`.
2. **Read the code.** The browser shows a four-digit code.

   ![The browser asks to confirm on the device](docs/media/pair-browser.jpg)

3. **Confirm on the device.** The CardputerZero shows which browser is asking. Type the four digits on its keyboard and press **OK** within 60 seconds. (If you chose **Press OK** in Settings → General → Confirm Connections, the device shows the same four digits instead; compare them and press OK.) Any other key declines.

   ![The confirmation on the CardputerZero's screen](docs/media/pair-device.png)

4. **Done.** The desktop opens. This browser stays connected until you log out (menu bar or Settings → General → Log Out).

Can't use the device's keyboard right now? Choose **Use an access token** and enter the token stored on the device in `~/.config/zerodesk/token` (for example `cat ~/.config/zerodesk/token` over SSH).

![Connecting with an access token](docs/media/pair-token.jpg)

Signed in before 0.5? Connect again once: [docs/notes/security-0.5.md](docs/notes/security-0.5.md) explains what changed.

### The CardputerZero Store

On a CardputerZero, the App Store shows every app in the CardputerZero Store, laid out like the Mac App Store: Discover, Categories, search and Updates (with a badge when an update is waiting). Each app has its page with screenshots, permissions, size and source code link. **Get** downloads the package on the device, checks it against the Store's checksum and installs it together with what it depends on; the button turns into a progress ring and then into **Open**. Works on the computer and on the phone. On a desktop connected to a CardputerZero, pick it at the top of the App Store's sidebar.

![App Store on a CardputerZero: Discover, an app page, Categories and Updates](docs/media/appstore.webp)

### Hardware in windows

The CardputerZero's hardware apps run as native windows with real controls: Camera, Compass, Keyboard Guide, IR Remote, IR Chat, and the LoRa, GPS, NFC and SubG Chat caps. They talk to the same chips and use the same radio formats and files as the original apps, so a ZeroDesk window can chat with someone using the device's own app. See [docs/HARDWARE-APPS.md](docs/HARDWARE-APPS.md).

![Compass and Keyboard Guide in windows](docs/media/hardware.webp)

### The CardputerZero's screen

The **Cardputer** window shows the device's own screen live, and you use it like a phone: on the home screen, click an app to open it and click the arrows to page; swipe or scroll to move; right-click to go back. A click on the dark or locked screen wakes and unlocks it, and **Home** brings you back from any app, including CLI and Python. Type on your computer's keyboard as on the device's own; an on-screen copy of the device keyboard is one click away. Choose **Pixel** for an exact, sharp pixel grid or **Smooth** for an upscaled picture that fills the window.

![The Cardputer window with keyboard input](docs/media/cardputer.webp)

### Launcher apps

On a CardputerZero, **Apps** lists every app of its launcher, sorted by category, with search. Apps you install on it (from its Store or as `.deb` files) appear there too:

- Apps that come with a ZeroDesk window open as normal windows, like the built-in apps (below: Level, an example app).
- Other apps run on your computer in a window that shows their screen; use your keyboard, mouse wheel and, where the app supports it, the mouse. Choose **Open on Zero** to run them on the device instead.

![Apps on a CardputerZero: categories and search](docs/media/launchpad.webp)

| Light | Dark |
|---|---|
| ![Apps, light](docs/media/apps-light.jpg) | ![Apps, dark](docs/media/apps-dark.jpg) |

![Level and IR Remote running in windows](docs/media/apps.webp)

### Also on the CardputerZero

- **Settings** adds Wi-Fi, Battery, Displays (brightness and sleep), Sound and Expansion Ports (power for the caps); **General** adds ADB Debugging, the web address on port 80, Open Cardputer at Sign-In, Confirm Connections and Restart.
- **Linux desktop** shows the device's own graphical desktop, which the standard image starts by itself.
- **Voice Memos** records with its built-in microphone.
- **Network:** ZeroDesk also answers on port 80, so `http://zerodesk.local` and `http://cardputerzero.local` work without a port number.
- **Commands** are named `zerodesk-cp0`, for example `sudo zerodesk-cp0 -signin-code`.

<!-- #endregion cardputerzero -->

<!-- #region tested -->

## Tested systems

Results in x86-64 (amd64) test containers. Each run covers install, service start, start at boot, upgrade, removal, and the sign-in endpoints answering.

| System | Package | Result |
|---|---|---|
| Debian 13 | `.deb` | pass |
| Ubuntu 22.04 | `.deb`, and the `.tar.gz` installer | pass |
| Fedora 45 | `.rpm` (dnf5) | pass |
| AlmaLinux 9 | `.rpm` (dnf4) | pass |
| openSUSE Tumbleweed | `.rpm` (zypper) | pass |
| Arch Linux | `.pkg.tar.zst` (pacman) | pass |
| Alpine 3.24 (OpenRC) | `.apk`, and the `.tar.gz` installer | pass |
| Kali Rolling 2026.3 | `.deb` | pass |
| CardputerZero (arm64) | Store `.deb` | 0.4.3 passed on the device; 0.5.0 still to be checked on the device |

Not verified yet: the Debian 12 and Ubuntu 24.04 packages (only runtime tests on those); Rocky Linux and openSUSE Leap; the Linux packages and first boot on a Raspberry Pi or other arm64 computer; SELinux in enforcing mode; port forwarding on a real router, a real Cloudflare Tunnel connection and a full Tailscale sign-in; opening desktop apps and the Linux desktop window with a real graphical session. If something goes wrong on a system not listed, please open an issue with the output of `sudo journalctl -u zerodesk -n 100`.

<!-- #endregion tested -->

<!-- #region shortcuts -->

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
| Cardputer and app windows (CardputerZero) | any key | Sent to the device (⌘ shortcuts stay with your computer) |
| Cardputer and app windows (CardputerZero) | scroll | Arrow keys, both directions |
| Menus, sheets | Esc | Close |

<!-- #endregion shortcuts -->

<!-- #region troubleshooting -->

## Troubleshooting and FAQ

**The zerodesk.cc page keeps saying "Waiting for your device".** Check `ZERODESK_STATUS` and `ZERODESK_ERROR` at the end of the device's terminal output. If the install worked, run `sudo zerodesk -signin-link` on the device and sign in with the link it prints. `sudo journalctl -u zerodesk -n 50` shows errors.

**The page says the sign-in code is wrong.** A sign-in code works once, for 10 minutes. On a Linux device, run `sudo zerodesk -signin-code` for a new one; a CardputerZero shows a new one on its screen.

**`http://zerodesk.local` opens, but the HTTPS address does not.** Some routers block public names that point to local addresses (DNS rebinding protection). ZeroDesk then stays on HTTP. Turn that protection off for `zerodesk.cc` in the router's settings, or keep using `http://zerodesk.local`.

**The terminal says port 8686 can't be reached from the internet.** Your provider's firewall (security group) blocks the port; see [Linux device or cloud server](#linux-device-or-cloud-server). For a device at home, use [port forwarding](#port-forwarding) or [Tailscale](#tailscale).

**In another browser, "Your devices" is empty.** On zerodesk.cc, open **Account** and choose **Use a passkey** or **Use my account key**. If you never set either up, run `sudo zerodesk -signin-code` on the device and sign in with that code again; the device itself is unaffected.

**`zerodesk.local` or the device's name does not open.** Make sure the computer and the device are on the same network, then use the IP address instead. `zerodesk.local` belongs to one ZeroDesk on the network at a time: with two of them, it can lead to the other one, which then asks you to sign in. The device's own name (for example `my-server` or `cardputerzero.local`) and its IP address always lead to this device. Some networks and VPNs block device names; the IP address always works. Turn off a VPN on the computer if the IP address does not work either.

**The Linux desktop window keeps showing "Starting".** The device needs its graphical desktop running: on a Linux computer, a wlroots Wayland session (labwc, sway, Wayfire…) for the account ZeroDesk runs as, with `wayvnc` and `wlr-randr` installed; a CardputerZero's standard image starts its desktop by itself. It can take several seconds on a slow network.

**On a Linux device, an app from Apps does not open.** Desktop apps open in the device's graphical session; a server without one cannot show them. The message in ZeroDesk says which is the case.

**Piano sounds like a simple synthesizer at first.** The first time, the device downloads the piano samples (about 6 MB); until then a built-in synthesizer plays.

**ZeroDesk asks for a password.** Installing packages, setting the clock by hand and installing connectors need administrator rights, and so does turning ADB on or off on a CardputerZero. Enter the device account's password (the one you use with `sudo`); it is used for that one action and not stored. A Linux device and the CardputerZero GitHub edition do not ask when the device allows `sudo` without a password; the Store edition always asks.

**Does ZeroDesk change how the device works on its own?** No. On a Linux device, the installer adds the `zerodesk` service and opens port 8686 in ufw or firewalld (not with `--no-firewall`); nothing else of the system changes. On a CardputerZero, the launcher and its apps keep working as before.

**A connected device shows "Unreachable".** The desktop you use could not reach it: check that it is on, that ZeroDesk runs there, and that its address still works from the device you connected it to. If someone chose **Sign Out All** on that device, its access token changed: remove it in Settings → Devices and connect it again with the new token.

**On a CardputerZero:**

- **I pressed OK but nothing happened.** The request lasts 60 seconds. Click **Connect again**, then press OK while the code is on the device's screen.
- **The Cardputer window is blurry or too small.** Choose **Pixel** in the window's toolbar for a sharp pixel grid, or **Smooth** to fill the window; make the window larger for a larger picture.
- **Typing in the Cardputer window does nothing.** Click the screen first; a ring around it shows that it receives your keys.
- **An app runs on the device instead of in a window.** Some launcher apps need hardware access only the device can give; choose them in Apps and pick **Open on Zero**.

<!-- #endregion troubleshooting -->

<!-- #region security -->

## Security and privacy

The full privacy notes (what the service sees, how long it keeps it, what is public, and how to check it yourself) are in [docs/PRIVACY.md](docs/PRIVACY.md).

- **What is on the network:** ZeroDesk answers on port 8686, and on a CardputerZero also on port 80. Port 8686 takes HTTP, and also HTTPS once the device has a certificate (see **Encryption**); port 80 takes HTTP only. While no other ZeroDesk on the network has it, it announces the name `zerodesk.local` over mDNS, and announces itself as `_zerodesk._tcp` so other ZeroDesks on the network can find it (through avahi when it runs, else on port 5353 itself); start it with `-lan-name=` to stop announcing the name, or with `-lan-name=<name>.local` to announce another one. No browser signs in at such a shared name: a page opened there goes on to the device's own address first.
- **What needs a sign-in:** without one, a browser or script reaches only the files of ZeroDesk's pages (the sign-in page among them), `/api/hello` (which says the kind of device and whether it offers pairing), the sign-in requests themselves (pairing, the access token, one-time links and codes, and **Connect them**, which carries the device's access token), and app windows under `/p/` and `/x/`, whose address holds a capability that ZeroDesk hands out when the window opens. Everything else needs a signed-in browser, or a script that sends the device's access token in the `X-ZeroDesk-Token` header. Such a script can do what a signed-in browser can, except show the access token, open windows of connected devices, move a browser to the HTTPS address or add the device to Your devices. **Sign Out All** in Settings signs out every other browser and keeps the one you use; sent by a script, it signs out every browser. Either way it replaces the access token.
- **How signing in works:** a browser gets in only after someone enters the device's access token, enters a sign-in code the device made, opens a one-time link the device printed, or, on a CardputerZero, presses OK on the device or scans the one-time code on its screen. The browser then keeps a session cookie that scripts cannot read and that is never sent to other sites. Log out to remove it; logging out at the device's plain or HTTPS address also signs the same browser out at the other one.
- **Encryption:** whether a connection is encrypted depends on three things.
  - **What the device serves.** With zerodesk.cc, your own domain or your own issuing server, port 8686 takes HTTPS once the certificate is there, and HTTP as well; the certificate's private key stays on the device. With **Off** there is no certificate, so only HTTP works.
  - **The address this browser tab uses.** Choosing a mode does not move a tab to HTTPS by itself. A browser signed in at an `http://` address moves to the HTTPS name with a one-time key once that name answers from this browser. If it keeps not answering (some routers block public names that point to local addresses), the tab stays on HTTP, and reloading the page checks again. The address bar shows which it is: only an `https://` address is encrypted.
  - **A tunnel or proxy in between.** With Cloudflare Tunnel, or a reverse proxy that serves HTTPS, the browser's connection is encrypted up to Cloudflare or the proxy, in every mode, **Off** included. Cloudflare or the proxy decrypts it and passes it on to the device (Cloudflare Tunnel through its tunnel to `http://localhost:8686`).

  Over plain HTTP, anyone on the network between the browser and the device can read the traffic, so use it on networks you trust. When connecting devices, a plain `http://` address across the internet is refused.
- **Connected devices:** the desktop you sign in to keeps the access tokens of the devices you connect (in `~/.config/zerodesk/peers.json`, readable only by its account) and talks to them for you; it never sends those tokens to a browser. (**Connect them** on zerodesk.cc hands each device the others' tokens from the list in your browser.) Anyone signed in to that desktop can use the connected devices, so connect only devices you would let that desktop's users into. **Sign Out All** on a device replaces its token and cuts every desktop that connected with the old one.
- **Connectors:** the 1Password service account token, Tailscale auth key and Cloudflare tokens are kept under `~/.config/zerodesk/` in files readable only by the device's account, are never sent to a browser, and reach other programs through their environment, standard input or a 0600 file, never as command-line arguments. Values you put in the install command stay in that terminal's shell history until you delete the line; see [Connectors](#connectors). The Tailscale auth key is deleted once the device has joined. Anyone signed in to the device can use what a connector can reach, so give the 1Password service account access to the ZeroDesk vault only.
- **Privileges:** ZeroDesk runs as the device's normal account, never as root. Actions that need administrator rights ask for your password each time, unless the device allows `sudo` without one (a Linux device, or the CardputerZero GitHub edition; the Store edition always asks); the password is used once and not stored.
- **Apps with their own windows** run in an isolated frame: they cannot read your session or call ZeroDesk's functions except through the permissions they declare.

<!-- #endregion security -->

<!-- #region update -->

## Update

Every way of updating below keeps your settings, signed-in browsers, connected devices and app data. To see which version a device runs, open **About This Device**, or run `zerodesk -version` (on a CardputerZero `zerodesk-cp0 -version`).

ZeroDesk 0.5.0 is a pre-release for now (0.5.0-beta, on GitHub only). It is the first version for Linux devices.

**Linux device installed with the install command** (through zerodesk.cc or from GitHub, and a Raspberry Pi set up with `zerodesk.txt`): run the install command again on the device, without `--claim` or other values:

```bash
curl -fsSL https://zerodesk.cc/install | sudo sh
```

`https://zerodesk.cc/install` redirects to the installer of the current release, today `https://github.com/richardhxwang/ZeroDesk/releases/download/v0.5.0-beta/install.sh`; that GitHub address always installs 0.5.0-beta. Running the command again:

- replaces the program and the service file, and keeps the account ZeroDesk runs as (`--user <name>` changes it);
- keeps the Secure Address mode and everything stored before; you do not need to repeat `--https`, `--domain`, `--cert-server` or the tokens, and a value you do give replaces the stored one;
- needs no claim key: browsers already signed in stay signed in;
- restarts a running ZeroDesk on the new version once it has finished, and prints a new one-time sign-in link (and a sign-in code, as at the first install) and the `ZERODESK_*` lines. A ZeroDesk that was stopped stays stopped, and the command ends with `ZERODESK_ERROR=service_failed`; add `--start` to start it.

If ZeroDesk was installed from a package, the command stops with `ZERODESK_ERROR=package_installed` and changes nothing: update the package instead.

**Linux device installed from a package:** download the newer package from the **Releases** page and install it with the same command as the first time:

| Distribution | Command |
|---|---|
| Debian, Ubuntu, Raspberry Pi OS | `sudo apt install ./zerodesk-linux_<version>-<rev>_<arch>.deb` |
| Fedora, RHEL, Rocky, Alma | `sudo dnf install ./zerodesk-linux-<version>-<rev>.<arch>.rpm` |
| openSUSE | `sudo zypper install --allow-unsigned-rpm ./zerodesk-linux-<version>-<rev>.<arch>.rpm` |
| Arch Linux | `sudo pacman -U ./zerodesk-linux-<version>-<rev>-<arch>.pkg.tar.zst` |
| Alpine | `sudo apk add --allow-untrusted ./zerodesk-linux_<version>-r<rev>_<arch>.apk` |

The package keeps the account and the Secure Address mode, and restarts a running ZeroDesk on the new version once the package manager has finished. It prints no sign-in link; run `sudo zerodesk -signin-link` when you need one.

**CardputerZero, Store edition:** the CardputerZero Store offers 0.4.3 until 0.5.0 is final; the 0.5.0 beta is not in the Store. When the Store has a newer version than the one installed, update it in ZeroDesk's **App Store → Updates** or in the Store on the device, like any other app.

**CardputerZero, GitHub edition:** download the newer `zerodesk-cp0_<version>-<rev>+full_arm64.deb` from the **Releases** page (for 0.5.0-beta, `zerodesk-cp0_0.5.0-beta-1+full_arm64.deb`), copy it to the device and run `sudo apt install ./zerodesk-cp0_<version>-<rev>+full_arm64.deb` in its terminal. The Store edition can replace it: App Store → Updates offers the Store's version when it is newer than the installed one, and installing it there switches the device to the Store edition.

<!-- #endregion update -->

<!-- #region uninstall -->

## Uninstall

With an HTTPS address from zerodesk.cc, your own domain or your own issuing server, run this in the device's terminal **before** uninstalling:

- Linux device: `sudo zerodesk -https off`
- CardputerZero: `sudo zerodesk-cp0 -https off`

It asks the running ZeroDesk to remove this device's names and DNS records and says what was removed. If something is not removed yet, it lists what is left and exits with status 3; run it again to retry. Status 4 means Off is not in force yet (another change was saved after it, or applying it failed): run it again. While it runs, ZeroDesk also retries by itself, at first after a minute and then at most an hour apart, for up to 7 days. A removal that failed for 7 days, or that the service refused because it does not accept the device's secret, is no longer retried by itself; it stays listed, and running the command again tries it once more. A listed removal goes only once it works; an entry this version cannot read is listed and never tried. To drop one, for example after deleting the records yourself, delete its entry from `~/.config/zerodesk/https/cleanup.json` as the account ZeroDesk runs as. Stop ZeroDesk before you edit the file, or it may write the file again and put the entry back: `sudo systemctl stop zerodesk` (on Alpine `sudo rc-service zerodesk stop`; on a CardputerZero `sudo systemctl stop zerodesk-cp0`), edit, then start it with the same command and `start`.

Without this step, zerodesk.cc removes its records once the device has been out of contact for 180 days. Records under your own domain are not part of that cleanup: if the command still lists them, delete the device's records (for example `k3x9m2q7p4ab.example.com` and the names under it) in the Cloudflare dashboard.

Linux device:

- Installed with the install command or a `.tar.gz`: `sudo /usr/local/lib/zerodesk/uninstall.sh`
- Installed from a package: remove `zerodesk-linux` with your package manager, for example `sudo apt remove zerodesk-linux` or `sudo dnf remove zerodesk-linux`.

CardputerZero:

```bash
sudo apt remove zerodesk-cp0
```

To also remove the access token, certificate, connected devices and app data, run as the account ZeroDesk runs as: `rm -rf ~/.config/zerodesk ~/.local/share/zerodesk`.

<!-- #endregion uninstall -->

<!-- #region developers -->

## For developers

**Give your CardputerZero app a ZeroDesk window.** People who open ZeroDesk on a computer or phone then get your app as a real window, with mouse, keyboard, light and dark appearance and phone layout, instead of a 320×170 picture of the device screen. A web page, a `manifest.webmanifest` and the ZeroDesk SDK are all it takes; hardware apps add a small backend that runs as the device's user. Ship the window inside your normal CardputerZero `.deb` (its files under `/usr/share/<your-package>/`, one `X-ZeroDesk-Web=` line in your launcher entry) and ZeroDesk picks it up; on devices without ZeroDesk nothing changes.

- [docs/APP-SPEC.md](docs/APP-SPEC.md): give a CardputerZero app its own ZeroDesk window (manifest, sandbox, JavaScript SDK), with the example in [examples/level](examples/level).
- [docs/DEVELOPMENT.md](docs/DEVELOPMENT.md): architecture, building, packaging and deploying ZeroDesk.
- [docs/HARDWARE-APPS.md](docs/HARDWARE-APPS.md): the native windows for Compass, Camera, Keyboard Guide, IR, LoRa, GPS, NFC and SubG Chat, and how they share hardware and files with the original apps.

<!-- #endregion developers -->

## Contributing

Contributions are welcome, from a typo fix to a new window for someone's app. Small fixes can go straight to a pull request; for bigger changes, open an issue first so we can agree on the approach before you put time into it.

**Report a bug or suggest something.** Open an [issue](https://github.com/richardhxwang/ZeroDesk/issues) and say what you did, what you expected and what happened instead, with the ZeroDesk version (**About This Device**, or `zerodesk -version` / `zerodesk-cp0 -version`) and your browser. A screenshot or short recording helps a lot. Leave out your access token, the sign-in QR code and your network addresses.

**Send a pull request.**

1. Fork the repository and create a branch from `main`.
2. Run the UI from your computer against your own device: `cd ui && pnpm install && ZERODESK_DEVICE=http://<device-host>:8686 pnpm dev`. To install your build on a CardputerZero, run `./deploy.sh pi@<device-host>`. [docs/DEVELOPMENT.md](docs/DEVELOPMENT.md) explains the layout, the build and the UI rules.
3. Before you send it, run `pnpm check` in `ui/` and `go test ./...` in `agent/`, and look at your change in light and dark, in a wide window and at phone width.
4. Keep one change per pull request, and describe what it changes and how you tried it on a device.

Issues, pull requests and commit messages can be in any language you're comfortable with; English and Chinese are both fine.

**Other ways to help.** Translate ZeroDesk into your language (one file per language in [ui/src/state/i18n/](ui/src/state/i18n/)), give your own CardputerZero app a ZeroDesk window (see [For developers](#for-developers)), or try ZeroDesk on a device and tell us what felt wrong.

## Acknowledgements

Inspired by [macOS Web](https://github.com/PuruVJ/macos-web) by PuruVJ. ZeroDesk builds on [Svelte](https://svelte.dev), [neodrag](https://github.com/PuruVJ/neodrag), [wavesurfer.js](https://wavesurfer.xyz), [smplr](https://github.com/danigb/smplr) with the public-domain Splendid Grand Piano samples, [Framework7 Icons](https://framework7.io/icons/), [xterm.js](https://xtermjs.org), [noVNC](https://novnc.com), [WebSR](https://github.com/sb2702/websr), [popmotion](https://popmotion.io), [coder/websocket](https://github.com/coder/websocket), [creack/pty](https://github.com/creack/pty) and Go's x/image and x/text, and is packaged with [nfpm](https://nfpm.goreleaser.com). Their licences and copyright notices are in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).

## License

ZeroDesk is released under the MIT License; see [LICENSE](LICENSE).
