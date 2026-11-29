#!/bin/sh
# Remove what install.sh installed. The ZeroDesk user's ~/.config/zerodesk
# (access token, signed-in browsers) is kept, and so are drop-ins an
# administrator added to /etc/systemd/system/zerodesk.service.d.
# Usage: sudo ./uninstall.sh   (or sudo /usr/local/lib/zerodesk/uninstall.sh)
# With the zerodesk-linux package installed it removes only what the tarball
# left behind and leaves the package and its service alone.
here=$(cd "$(dirname "$0")" && pwd)
ZD_BIN=/usr/local/bin/zerodesk
. "$here/hooks.sh"

[ "$(id -u)" = 0 ] || { echo "run it as root: sudo $0" >&2; exit 1; }

if [ -e /usr/bin/zerodesk ]; then
	# the package is installed: it migrated (or should have migrated) the
	# tarball install; take away what is left of it
	ZD_INIT=systemd
	[ -f /etc/init.d/zerodesk ] && ! [ -f /usr/lib/systemd/system/zerodesk.service ] && ZD_INIT=openrc
	zd_migrate_tarball
	command -v systemctl >/dev/null 2>&1 && zd_systemd_running && systemctl daemon-reload >/dev/null 2>&1
	if [ -n "${zd_migrated:-}" ]; then
		echo "the tarball's service was enabled; enabling the package's instead" >&2
		systemctl enable zerodesk.service >/dev/null 2>&1 || echo "could not enable it: systemctl enable zerodesk" >&2
	fi
	echo "the zerodesk-linux package is installed and stays (remove it with your package manager); the tarball install's files are gone"
	exit 0
fi

if zd_is_tar_file "$ZD_TAR_UNIT"; then ZD_INIT=systemd
elif zd_is_tar_file "$ZD_TAR_INITD"; then ZD_INIT=openrc
else ZD_INIT=$(zd_init)
fi
zd_stop
zd_is_tar_file "$ZD_TAR_UNIT" && rm -f "$ZD_TAR_UNIT"
zd_is_tar_file "$ZD_TAR_INITD" && rm -f "$ZD_TAR_INITD"
rm -f "$ZD_BIN" "$ZD_TAR_LIB/hooks.sh" "$ZD_TAR_LIB/uninstall.sh" "$ZD_TAR_COPY"
rmdir "$ZD_TAR_LIB" 2>/dev/null
zd_cleanup
if [ -d "$ZD_DROPIN_DIR" ]; then
	echo "ZeroDesk removed; kept $ZD_DROPIN_DIR (it holds files this installer did not write) and the user's ~/.config/zerodesk"
else
	echo "ZeroDesk removed (the user's ~/.config/zerodesk is kept)"
fi
exit 0
