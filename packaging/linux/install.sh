#!/bin/sh
# Install ZeroDesk from this folder on a Linux machine without a package for
# it. Usage: sudo ./install.sh [user]
#   user  the account ZeroDesk runs as (default: the account that ran sudo,
#         then one with a login session, then the lowest regular uid). An
#         account that cannot be used stops the install; no other is taken.
# Installs /usr/local/bin/zerodesk, a systemd unit or an OpenRC script, and
# /usr/local/lib/zerodesk/ (uninstall.sh). Run it again to upgrade.
# Exit status: 0 running (or set to start at boot), 1 the service could not
# be started, 2 the account cannot be used, 3 there is no regular account.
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

if command -v systemctl >/dev/null 2>&1 && { [ -d /run/systemd/system ] || [ -x /usr/lib/systemd/systemd ] || [ -x /lib/systemd/systemd ]; }; then
	ZD_INIT=systemd
elif [ -x /sbin/openrc-run ] || command -v openrc-run >/dev/null 2>&1; then
	ZD_INIT=openrc
else
	echo "neither systemd nor OpenRC found; run it by hand as the user: $here/zerodesk -platform generic -also=" >&2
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

if [ "$ZD_INIT" = systemd ]; then
	{
		echo "# $ZD_TAR_MARK; a zerodesk-linux package replaces it"
		sed -e "s#/usr/bin/zerodesk#$ZD_BIN#" \
			-e 's#^Documentation=.*#Documentation=https://github.com/richardhxwang/ZeroDesk#' \
			"$here/zerodesk.service"
	} > "$ZD_TAR_UNIT"
	chmod 0644 "$ZD_TAR_UNIT"
else
	{
		head -n 1 "$here/zerodesk.openrc"
		echo "# $ZD_TAR_MARK; a zerodesk-linux package replaces it"
		tail -n +2 "$here/zerodesk.openrc" | sed -e "s#^command=/usr/bin/zerodesk#command=$ZD_BIN#"
	} > "$ZD_TAR_INITD"
	chmod 0755 "$ZD_TAR_INITD"
fi

rc=0
zd_setup "$mode" || rc=$?
if [ "$rc" = 0 ]; then
	echo "installed $ZD_BIN $("$ZD_BIN" -version 2>/dev/null); remove with: sudo /usr/local/lib/zerodesk/uninstall.sh"
else
	echo "installed $ZD_BIN, but ZeroDesk is not running (see above); remove with: sudo /usr/local/lib/zerodesk/uninstall.sh" >&2
fi
exit "$rc"
