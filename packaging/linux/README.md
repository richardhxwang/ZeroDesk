# ZeroDesk for Linux

ZeroDesk serves a macOS-style desktop for this machine on port 8686: windows,
a Dock, Finder on your home folder, a Terminal and your desktop apps, in any
browser on your network. It runs as one regular user account, picked at
install time, and only ever shows what that account can see.

## Install

Packages (they set everything up and start the service):

| Distribution | Command |
|---|---|
| Debian, Ubuntu | `sudo apt install ./zerodesk-linux_<version>_<arch>.deb` |
| Fedora, RHEL, Rocky, Alma | `sudo dnf install ./zerodesk-linux-<version>.<arch>.rpm` |
| openSUSE | `sudo zypper install --allow-unsigned-rpm ./zerodesk-linux-<version>.<arch>.rpm` |
| Arch Linux | `sudo pacman -U ./zerodesk-linux-<version>-<arch>.pkg.tar.zst` |
| Alpine | `sudo apk add --allow-untrusted ./zerodesk-linux_<version>_<arch>.apk` |

Anything else with systemd or OpenRC: unpack the `.tar.gz` and run
`sudo ./install.sh` (binary in `/usr/local/bin`, removed again by
`sudo ./uninstall.sh` or `sudo /usr/local/lib/zerodesk/uninstall.sh`).
`install.sh` exits non-zero when ZeroDesk does not end up running.

Installing a package over a tarball install replaces it: the tarball's unit
or OpenRC script, `/usr/local/bin/zerodesk` and `/usr/local/lib/zerodesk` go,
its account setting and any other drop-ins stay. A unit or OpenRC script that
is not byte for byte as `install.sh` wrote it is not deleted but moved aside
to `<file>.zerodesk-tarball` (`.2`, `.3`, … when that name is taken; its
permissions kept, an OpenRC script no longer executable); carry such changes
over as a drop-in. When it cannot be moved aside, the tarball install is left
as it is and keeps running. The tarball's
`uninstall.sh`, run with the package installed, only removes what is left of
the tarball install.

Installing into a system that is not running (a chroot, an image) writes the
account setting for the init system the package is built for and enables the
service for the next boot.

Or in one line, on any of them (it downloads the release tarball for this
device and runs its `install.sh`; it never asks anything, so a script or an
AI agent can run it):

    curl -fsSL https://github.com/richardhxwang/ZeroDesk/releases/download/v0.5.0-beta/install.sh | sudo sh -s -- [options]

`https://zerodesk.cc/install` redirects to the same file. Options:

| Option | |
|---|---|
| `--user <account>` | the account ZeroDesk runs as (see below) |
| `--https zerodesk\|off\|domain\|server` | secure address mode, default `zerodesk` (names under zerodesk.cc) |
| `--domain <zone>` `--cloudflare-dns-token <token>` | with `--https=domain`: your zone on Cloudflare and a token limited to it (DNS:Edit) |
| `--cert-server <https url>` | with `--https=server`: your own issuing service (`services/cert`) |
| `--claim <code>` | the claim code from zerodesk.cc's "Add a device": that tab signs in by itself. Only with `--https zerodesk` or `server`: in the other modes the device stores it but never posts it |
| `--tailscale-authkey <key>` | join your tailnet during the install |
| `--cloudflare-tunnel-token <token>` | run your Cloudflare Tunnel; `cloudflared` is installed if missing, from Cloudflare's package repository with its signing key checked (Alpine: the release binary checked against its SHA-256) |
| `--no-firewall` | leave ufw and firewalld alone (otherwise TCP 8686 is opened when one is active) |
| `--yes` | accepted for scripts; nothing is ever asked |

Values are read once from the command line, moved into 0600 files of the
ZeroDesk user and never printed or logged. Paste such a command once; do not
keep it in your shell history. A flag given an empty value (`--https=`) is a
bad flag (exit 2), never the same as leaving it out. The Tailscale key and the
tunnel token are checked with the device's own parsers before anything is
stored; the claim and the secure address mode are stored by the agent itself
(`zerodesk -claim`, `zerodesk -https`), as the ZeroDesk user. Exit statuses
of these entries, which the installer reads: `zerodesk -check-token
cloudflare-tunnel|tailscale` (the value on standard input) 0 accepted, 1
refused, 2 unknown kind; `zerodesk -claim` (the code on standard input) 0
stored, 1 not stored, 2 not a claim code; `zerodesk -https` 0 in force and
nothing left to remove, 3 in force with the removal of old names left or
unconfirmed, 4 not in force (another saved change replaced it, or applying
it failed), 1 could not be stored, 2 bad flags. The installer takes 0 and 3
from `-https` as stored and anything else as exit 8.

The install ends with how to sign in, from the agent itself: `Open zerodesk.cc
and enter XXXX-XXXX` when the secure address is ready, and always a one-time
sign-in link to the device (10 minutes, works once). A plain-HTTP link to a
public address comes with a warning to use it through `ssh -L`. `zerodesk
-signin-link`, run as the ZeroDesk user, prints a new link at any time;
`zerodesk -https <mode> [-domain … -cloudflare-dns-token -|… -cert-server …]`
changes the secure address mode, as Settings › General does.

Exit status of `install.sh`: 0 running and sign-in printed; 1 not run as root;
2 bad flags, or the account named cannot be used; 3 no regular account; 4
download or install failed; 5 the service did not start; 6 running, but the
certificate was not ready within 90 seconds (an HTTP link is printed); 7
running, but no sign-in link could be made; 8 the values given could not be
stored for the account (one the device would refuse, a claim the agent could
not store, or a secure address mode that is not in force, for example because
another change replaced it), so the service was not started; 9 running and sign-in
printed, but `cloudflared` for `--cloudflare-tunnel-token` could not be
installed. The last lines on standard output are always:

    ZERODESK_STATUS=ok|error
    ZERODESK_SIGNIN_URL=<one-time sign-in link, or empty>
    ZERODESK_CODE=<XXXX-XXXX for zerodesk.cc, or empty>
    ZERODESK_REACHABLE=yes|no|unknown
    ZERODESK_ERROR=<empty, or not_root, bad_flags, bad_user, no_user, download_failed, package_installed, service_failed, cert_timeout, signin_failed, options_failed, tunnel_failed>

`ZERODESK_STATUS=ok` comes only with exit status 0.

Then open `http://<device>:8686` from your computer, or the HTTPS name the install
printed. The sign-in page also takes the access token, which is in
`~/.config/zerodesk/token` of the account ZeroDesk runs as.

### Raspberry Pi with one computer

Write Raspberry Pi OS Lite with Raspberry Pi Imager (its OS customisation sets
the user and Wi-Fi), then copy `zerodesk.txt` from zerodesk.cc's "Add a
device" onto the card's boot partition, together with `vendor-data` from
`packaging/raspberrypi/`. `vendor-data` carries `zerodesk-firstboot.sh`
itself: on first boot cloud-init writes it to
`/var/lib/zerodesk-firstboot/zerodesk-firstboot.sh` and runs it, with nothing
downloaded before. It moves the values of `zerodesk.txt` into
`/var/lib/zerodesk-firstboot` (only root can read it), deletes `zerodesk.txt`,
waits for the network (60 tries, each up to 10 seconds and 10 seconds apart:
up to about 20 minutes) and runs the installer with them
(`claim=`, `tailscale_authkey=`, `cloudflare_tunnel_token=`, `https=`,
`domain=`, `cloudflare_dns_token=`, `cert_server=`, `user=`). Its log is
`/var/log/zerodesk-firstboot.log`: the installer's own messages and its
status, never a value, the sign-in link or the code.

When the install does not finish (no network on the first boot, for example),
connect the Pi to the network and run

    sudo sh /var/lib/zerodesk-firstboot/zerodesk-firstboot.sh

It does only what is left: a value the installer already stored for the
account is not passed again (so a claim the zerodesk.cc tab has used is never
armed a second time). Once a Cloudflare Tunnel token is stored, every run
installs `cloudflared` after the rest is done, until it is installed; when
only `cloudflared` is left, a run installs just that, from Cloudflare,
without waiting for GitHub. If a run stopped part-way (a power cut, or a full
disk), the claim is not passed again either, and nothing runs while it cannot
be taken out; sign in with `sudo zerodesk -signin-link`. The folder is
deleted once nothing is left to do. A new `zerodesk.txt` on the boot
partition starts over.

`vendor-data` is made from the script by
`packaging/raspberrypi/make-vendor-data.sh`; zerodesk.cc serves the same
file.

## Which account it runs as

In this order: `ZERODESK_USER` from the environment of the install
(`sudo ZERODESK_USER=alice apt install ...`, `sudo ./install.sh alice`,
`--user alice`), the account already set for this package's init system (an
earlier install, so an upgrade keeps it; see below), the account that ran
`sudo`, an account with a login session, else the regular
account (uid 1000 or above) with the lowest uid. If there is none, the
service is installed but left off, and the install prints how to set one.
If `ZERODESK_USER`, or the setting below, names an account that cannot be
used (missing, a system account, no login shell, no home folder), nothing is
configured, the service is left off and the install says why; no other
account is used instead.

Alpine's `apk` does not pass the environment to package scripts, so
`ZERODESK_USER` has no effect there: write `ZERODESK_USER="<user>"` into
`/etc/conf.d/zerodesk` before installing, or edit it afterwards.

The package is installed even when its service cannot start (a masked unit,
a missing account); the install then says the service is not running and why.

After an upgrade the running service restarts on the new version once the
package manager has finished: it waits as long as a package transaction holds
the dpkg, rpm, pacman or apk lock (up to 6 hours, then it only logs), so an
upgrade started from ZeroDesk itself is never cut short.

The choice is kept across upgrades, in

- systemd: `/etc/systemd/system/zerodesk.service.d/user.conf`
  (`User=`, `Group=`, `Environment=HOME=`); after editing it run
  `sudo systemctl daemon-reload && sudo systemctl restart zerodesk`
- OpenRC: `/etc/conf.d/zerodesk` (`ZERODESK_USER=`, `ZERODESK_GROUP=`,
  `ZERODESK_HOME=`); then `sudo rc-service zerodesk restart`

The service never runs as root: without a user it refuses to start.

Opening desktop apps and web apps uses the account's systemd user manager,
which exists while that account is logged in (or always, after
`sudo loginctl enable-linger <user>`).

## Service

- systemd: `systemctl status zerodesk`, logs in `journalctl -u zerodesk`
- OpenRC: `rc-service zerodesk status`, logs in `/var/log/zerodesk.log`

It listens on port 8686 only. Open that port in the firewall if other
machines should reach it.

## Remove

Removing the package (or `uninstall.sh`) stops and disables the service and
deletes the user setting above. The account's `~/.config/zerodesk` (access
token, signed-in browsers) is kept; delete it by hand to start over.
