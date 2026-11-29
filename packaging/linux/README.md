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
its account setting and any other drop-ins stay. The tarball's
`uninstall.sh`, run with the package installed, only removes what is left of
the tarball install.

Installing into a system that is not running (a chroot, an image) writes the
account setting for the init system the package is built for and enables the
service for the next boot.

Then open `http://<this machine>:8686`. The sign-in page asks for the access
token, which is in `~/.config/zerodesk/token` of the account ZeroDesk runs as.

## Which account it runs as

In this order: `ZERODESK_USER` from the environment of the install
(`sudo ZERODESK_USER=alice apt install ...`, `sudo ./install.sh alice`), the
account that ran `sudo`, an account with a login session, else the regular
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
