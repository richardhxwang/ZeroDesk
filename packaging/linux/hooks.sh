# Shared install/remove logic for the zerodesk-linux packages and the tarball
# installer. POSIX sh: it runs under dash (Debian), bash (Fedora, Arch) and
# busybox ash (Alpine).
#
# build-linux.sh turns it into each package's maintainer scripts by appending
# one call, e.g. `zd_hook deb-postinst "$@"`; install.sh and uninstall.sh in
# the tarball source it. Arch Linux wraps every script in a shell function
# (.INSTALL), so nothing here may call `exit`.
#
# ZeroDesk runs as one regular user: it serves that user's home in Finder,
# opens that user's shell and keeps its access token in
# ~/.config/zerodesk/token. The user is picked at install time and written to
#   systemd: /etc/systemd/system/zerodesk.service.d/user.conf
#   OpenRC:  /etc/conf.d/zerodesk
# Neither file belongs to the package; both are removed with it. The user's
# ~/.config/zerodesk is never touched.

ZD_UNIT=zerodesk.service
ZD_DROPIN_DIR=/etc/systemd/system/zerodesk.service.d
ZD_DROPIN=$ZD_DROPIN_DIR/user.conf
ZD_CONFD=/etc/conf.d/zerodesk
ZD_BIN=${ZD_BIN:-/usr/bin/zerodesk}
# needrestart (Ubuntu, Debian) would restart the service straight after the
# package manager, possibly from inside it; zd_deferred_restart does that
ZD_NEEDRESTART=/etc/needrestart/conf.d/zerodesk-linux.conf

zd_log() { echo "zerodesk: $*" >&2; }

zd_has_systemd() { [ -d /run/systemd/system ] && command -v systemctl >/dev/null 2>&1; }
zd_has_openrc() { command -v rc-service >/dev/null 2>&1 && [ -x /etc/init.d/zerodesk ]; }

# zd_passwd <user> <field>: a field of the passwd entry (6 = home, 7 = shell)
zd_passwd() {
	if command -v getent >/dev/null 2>&1; then
		getent passwd "$1" | cut -d: -f"$2"
	else
		awk -F: -v u="$1" -v f="$2" '$1 == u { print $f; exit }' /etc/passwd
	fi
}

# zd_regular <user>: a real login account (uid 1000-59999, a shell, a home)
zd_regular() {
	[ -n "$1" ] || return 1
	uid=$(id -u "$1" 2>/dev/null) || return 1
	[ "$uid" -ge 1000 ] && [ "$uid" -lt 60000 ] || return 1
	case "$(zd_passwd "$1" 7)" in
		""|*/nologin|*/false|*/sync) return 1 ;;
	esac
	home=$(zd_passwd "$1" 6)
	[ -n "$home" ] && [ -d "$home" ]
}

# zd_pick_user: ZERODESK_USER if set, else the account that ran sudo, else
# an account with a login session, else the regular account with the lowest
# uid. Prints nothing when there is no regular account.
zd_pick_user() {
	if [ -n "${ZERODESK_USER:-}" ]; then
		if zd_regular "$ZERODESK_USER"; then echo "$ZERODESK_USER"; return 0; fi
		zd_log "ZERODESK_USER=$ZERODESK_USER is not a regular account (uid 1000-59999 with a shell and a home); ignoring it"
	fi
	if [ -n "${SUDO_USER:-}" ] && zd_regular "$SUDO_USER"; then
		echo "$SUDO_USER"; return 0
	fi
	if command -v loginctl >/dev/null 2>&1; then
		for u in $(loginctl list-sessions --no-legend 2>/dev/null | awk '{ print $3 }' | sort -u); do
			if zd_regular "$u"; then echo "$u"; return 0; fi
		done
	fi
	for u in $(awk -F: '$3 >= 1000 && $3 < 60000 { print $3 ":" $1 }' /etc/passwd | sort -n | cut -d: -f2); do
		if zd_regular "$u"; then echo "$u"; return 0; fi
	done
	return 0
}

# zd_configured_user: the user already written at an earlier install, if it
# still exists. An upgrade keeps it, so does a hand-edited User=.
zd_configured_user() {
	u=""
	if [ -f "$ZD_DROPIN" ]; then
		u=$(sed -n 's/^[[:space:]]*User=//p' "$ZD_DROPIN" | tail -n 1)
	elif [ -f "$ZD_CONFD" ]; then
		u=$(sed -n 's/^ZERODESK_USER="\{0,1\}\([^"]*\)"\{0,1\}$/\1/p' "$ZD_CONFD" | tail -n 1)
	fi
	if [ -n "$u" ] && id "$u" >/dev/null 2>&1; then echo "$u"; fi
	return 0
}

zd_write_user() {
	user=$1
	group=$(id -gn "$user" 2>/dev/null || echo "$user")
	home=$(zd_passwd "$user" 6)
	if zd_has_systemd; then
		mkdir -p "$ZD_DROPIN_DIR" && {
			echo "# Written when zerodesk-linux was installed: the account ZeroDesk runs as."
			echo "# Change it here, then: systemctl daemon-reload && systemctl restart zerodesk"
			echo "[Service]"
			echo "User=$user"
			echo "Group=$group"
			echo "Environment=HOME=$home"
		} > "$ZD_DROPIN"
	else
		mkdir -p "$(dirname "$ZD_CONFD")" && {
			echo "# Written when zerodesk-linux was installed: the account ZeroDesk runs as."
			echo "# Change it here, then: rc-service zerodesk restart"
			echo "ZERODESK_USER=\"$user\""
			echo "ZERODESK_GROUP=\"$group\""
			echo "ZERODESK_HOME=\"$home\""
		} > "$ZD_CONFD"
	fi
}

zd_no_user_help() {
	zd_log "no regular user account found, so the service is left disabled."
	if zd_has_systemd; then
		zd_log "to run ZeroDesk as <user>, write $ZD_DROPIN with:"
		zd_log "  [Service]  User=<user>  Group=<group>  Environment=HOME=<home>"
		zd_log "then: systemctl daemon-reload && systemctl enable --now zerodesk"
	else
		zd_log "to run ZeroDesk as <user>, write $ZD_CONFD with ZERODESK_USER=<user>,"
		zd_log "then: rc-update add zerodesk default && rc-service zerodesk start"
	fi
	zd_log "(or reinstall with ZERODESK_USER=<user> in the environment)"
}

# Restart a few seconds after the package manager has exited, from a unit
# outside zerodesk.service's cgroup: ZeroDesk can start a package install
# itself (Finder), and restarting the service from inside that install would
# kill the package manager halfway.
zd_deferred_restart() {
	# the steps go in a file: older systemd-run (v252, EL9) mangles a command
	# line with ';' or '$' in it
	f=/run/zerodesk-restart.sh
	if command -v systemd-run >/dev/null 2>&1 && cat > "$f" <<'ZDEOF'
#!/bin/sh
# written by the zerodesk-linux package; removes itself
for i in $(seq 60); do
	busy=""
	for p in dpkg apt apt-get rpm dnf dnf5 yum zypper pacman; do
		pgrep -x "$p" >/dev/null 2>&1 && busy=1
	done
	[ -z "$busy" ] && break
	sleep 1
done
systemctl reset-failed zerodesk.service
systemctl try-restart zerodesk.service
rm -f /run/zerodesk-restart.sh
ZDEOF
	then
		if systemd-run --quiet --collect --on-active=3 --unit="zerodesk-restart-$$" /bin/sh "$f" 2>/dev/null; then
			return 0
		fi
		rm -f "$f"
	fi
	systemctl try-restart "$ZD_UNIT" >/dev/null 2>&1 || true
}

# zd_setup <install|upgrade>: after the files are in place
zd_setup() {
	mode=$1
	user=$(zd_configured_user)
	fresh=""
	if [ -z "$user" ]; then
		user=$(zd_pick_user)
		if [ -z "$user" ]; then
			zd_no_user_help
			zd_has_systemd && systemctl daemon-reload >/dev/null 2>&1
			return 0
		fi
		if ! zd_write_user "$user"; then
			zd_log "cannot write the user setting; see the README (Running as another user)"
			return 0
		fi
		fresh=1
		zd_log "runs as '$user' (change it in $( zd_has_systemd && echo "$ZD_DROPIN" || echo "$ZD_CONFD" ))"
	fi
	home=$(zd_passwd "$user" 6)
	if zd_has_systemd; then
		if [ -d "$(dirname "$ZD_NEEDRESTART")" ]; then
			echo '$nrconf{override_rc}{qr(^zerodesk(\.service)?$)} = 0; # zerodesk-linux restarts itself after an upgrade' \
				> "$ZD_NEEDRESTART" 2>/dev/null || true
		fi
		systemctl daemon-reload >/dev/null 2>&1 || true
		if [ -n "$fresh" ] || [ "$mode" = install ]; then
			systemctl enable "$ZD_UNIT" >/dev/null 2>&1 || true
			systemctl reset-failed "$ZD_UNIT" >/dev/null 2>&1 || true
			systemctl restart --no-block "$ZD_UNIT" >/dev/null 2>&1 || true
		else
			zd_deferred_restart
		fi
	elif zd_has_openrc; then
		if [ -n "$fresh" ] || [ "$mode" = install ]; then
			rc-update add zerodesk default >/dev/null 2>&1 || true
			rc-service zerodesk restart >/dev/null 2>&1 || true
		else
			rc-service -q zerodesk status >/dev/null 2>&1 && rc-service zerodesk restart >/dev/null 2>&1 || true
		fi
	else
		zd_log "no systemd or OpenRC found; start it by hand as $user: $ZD_BIN -platform generic -also="
		return 0
	fi
	zd_log "open http://$(hostname 2>/dev/null || echo localhost):8686 ; the access token is in $home/.config/zerodesk/token"
	return 0
}

# zd_stop: before the files go away
zd_stop() {
	if zd_has_systemd; then
		systemctl disable --now "$ZD_UNIT" >/dev/null 2>&1 || true
		# web-app backends ZeroDesk started in the user's session
		user=$(zd_configured_user)
		if [ -n "$user" ]; then
			systemctl --user -M "$user@" stop 'zerodesk-app-*.service' >/dev/null 2>&1 || true
		fi
	elif command -v rc-service >/dev/null 2>&1; then
		rc-service zerodesk stop >/dev/null 2>&1 || true
		rc-update del zerodesk >/dev/null 2>&1 || true
	fi
	return 0
}

# zd_cleanup: after the files are gone; the user's ~/.config/zerodesk stays
zd_cleanup() {
	rm -f "$ZD_DROPIN" "$ZD_CONFD" "$ZD_NEEDRESTART" 2>/dev/null
	rmdir "$ZD_DROPIN_DIR" 2>/dev/null
	rm -f /var/log/zerodesk.log 2>/dev/null
	if zd_has_systemd; then
		systemctl daemon-reload >/dev/null 2>&1 || true
		systemctl reset-failed "$ZD_UNIT" >/dev/null 2>&1 || true
	fi
	return 0
}

# zd_hook <packager-script> <args...>: the argument conventions of each format
#   deb:  postinst configure [old-version]; prerm remove|upgrade|...; postrm remove|purge|upgrade|...
#   rpm:  %post 1|2; %preun 0|1; %postun 0|1   (1 = installs left after the step)
#   apk:  post-install, post-upgrade, pre-deinstall, post-deinstall
#   arch: post_install, post_upgrade, pre_remove, post_remove
zd_hook() {
	h=$1; shift
	case "$h" in
		deb-postinst)
			[ "${1:-}" = configure ] || return 0
			if [ -n "${2:-}" ]; then zd_setup upgrade; else zd_setup install; fi ;;
		deb-prerm)
			case "${1:-}" in remove|deconfigure) zd_stop ;; esac ;;
		deb-postrm)
			case "${1:-}" in remove|purge|abort-install) zd_cleanup ;; esac ;;
		rpm-post)
			if [ "${1:-1}" -ge 2 ]; then zd_setup upgrade; else zd_setup install; fi ;;
		rpm-preun)
			[ "${1:-0}" -eq 0 ] && zd_stop ;;
		rpm-postun)
			[ "${1:-0}" -eq 0 ] && zd_cleanup ;;
		post-install) zd_setup install ;;
		post-upgrade) zd_setup upgrade ;;
		pre-remove) zd_stop ;;
		post-remove) zd_cleanup ;;
	esac
	return 0
}
