#!/bin/sh
# Install ZeroDesk from this folder on a Linux machine without a package for
# it. Usage: sudo ./install.sh [user]
#   user  the account ZeroDesk runs as (default: the account that ran sudo,
#         then one with a login session, then the lowest regular uid)
# Installs /usr/local/bin/zerodesk, a systemd unit or an OpenRC script, and
# /usr/local/lib/zerodesk/ (uninstall.sh). Run it again to upgrade.
set -e
here=$(cd "$(dirname "$0")" && pwd)
ZD_BIN=/usr/local/bin/zerodesk
. "$here/hooks.sh"

[ "$(id -u)" = 0 ] || { echo "run it as root: sudo $0 $*" >&2; exit 1; }
[ -n "${1:-}" ] && ZERODESK_USER=$1
if [ -e /usr/bin/zerodesk ]; then
	echo "the zerodesk-linux package is installed (/usr/bin/zerodesk); upgrade the package instead" >&2
	exit 1
fi
mode=install
[ -x "$ZD_BIN" ] && mode=upgrade

# a new binary next to the old one, then renamed over it: a running ZeroDesk
# keeps its old file until it restarts
install -d /usr/local/bin /usr/local/lib/zerodesk
install -m 0755 "$here/zerodesk" "$ZD_BIN.new"
mv -f "$ZD_BIN.new" "$ZD_BIN"
install -m 0644 "$here/hooks.sh" /usr/local/lib/zerodesk/hooks.sh
install -m 0755 "$here/uninstall.sh" /usr/local/lib/zerodesk/uninstall.sh

if [ -d /run/systemd/system ] && command -v systemctl >/dev/null 2>&1; then
	sed -e "s#/usr/bin/zerodesk#$ZD_BIN#" \
		-e 's#^Documentation=.*#Documentation=https://github.com/richardhxwang/ZeroDesk#' \
		"$here/zerodesk.service" > /etc/systemd/system/zerodesk.service
	chmod 0644 /etc/systemd/system/zerodesk.service
elif command -v openrc-run >/dev/null 2>&1 || [ -x /sbin/openrc-run ]; then
	sed -e "s#^command=/usr/bin/zerodesk#command=$ZD_BIN#" "$here/zerodesk.openrc" > /etc/init.d/zerodesk
	chmod 0755 /etc/init.d/zerodesk
fi

zd_setup "$mode"
echo "installed $ZD_BIN $("$ZD_BIN" -version 2>/dev/null); remove with: sudo /usr/local/lib/zerodesk/uninstall.sh"
