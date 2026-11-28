#!/bin/sh
# Remove what install.sh installed. The ZeroDesk user's ~/.config/zerodesk
# (access token, signed-in browsers) is kept.
# Usage: sudo ./uninstall.sh   (or sudo /usr/local/lib/zerodesk/uninstall.sh)
set -e
here=$(cd "$(dirname "$0")" && pwd)
ZD_BIN=/usr/local/bin/zerodesk
. "$here/hooks.sh"

[ "$(id -u)" = 0 ] || { echo "run it as root: sudo $0" >&2; exit 1; }
if [ -e /usr/bin/zerodesk ]; then
	echo "this ZeroDesk came from the zerodesk-linux package; remove the package instead" >&2
	exit 1
fi

zd_stop
rm -f /etc/systemd/system/zerodesk.service /etc/init.d/zerodesk
rm -f "$ZD_BIN"
rm -f /usr/local/lib/zerodesk/hooks.sh /usr/local/lib/zerodesk/uninstall.sh
rmdir /usr/local/lib/zerodesk 2>/dev/null || true
zd_cleanup
echo "ZeroDesk removed (the user's ~/.config/zerodesk is kept)"
