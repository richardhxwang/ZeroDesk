# Shared install/remove logic for the zerodesk-linux packages and the tarball
# installer. POSIX sh: it runs under dash (Debian), bash (Fedora, Arch) and
# busybox ash (Alpine).
#
# build-linux.sh turns it into each package's maintainer scripts by setting
# ZD_INIT (the init system that package ships a service for) and appending one
# call, e.g. `zd_hook deb-postinst "$@"`; install.sh and uninstall.sh in the
# tarball source it. Arch Linux wraps every script in a shell function
# (.INSTALL), so nothing here may call `exit`.
#
# ZeroDesk runs as one regular user: it serves that user's home in Finder,
# opens that user's shell and keeps its access token in
# ~/.config/zerodesk/token. The user is picked at install time and written to
#   systemd: /etc/systemd/system/zerodesk.service.d/user.conf
#   OpenRC:  /etc/conf.d/zerodesk
# Only the file for ZD_INIT counts. Neither belongs to the package; both are
# removed with it. Other files an administrator puts in zerodesk.service.d
# stay. The user's ~/.config/zerodesk is never touched.
#
# Return codes of zd_setup: 0 configured and running (or set to start at
# boot), 1 the service could not be enabled or started, 2 the account in
# ZERODESK_USER cannot be used, 3 there is no regular account, 4 the install
# options (ZD_OPTS, install.sh only) could not be stored, so it was not
# started. Package scripts
# report these and still succeed (a failing maintainer script would leave the
# package half-configured while its files are fine); install.sh exits with it.
#
# ZD_ROOT (default empty) and ZD_PASSWD only exist for the shell tests
# (packaging/linux/tests/hooks_test.sh).

ZD_ROOT=${ZD_ROOT:-}
ZD_PASSWD=${ZD_PASSWD:-$ZD_ROOT/etc/passwd}
ZD_INIT=${ZD_INIT:-}
ZD_UNIT=zerodesk.service
ZD_UNITDIR=$ZD_ROOT/etc/systemd/system
ZD_DROPIN_DIR=$ZD_UNITDIR/zerodesk.service.d
ZD_DROPIN=$ZD_DROPIN_DIR/user.conf
ZD_CONFD=$ZD_ROOT/etc/conf.d/zerodesk
ZD_BIN=${ZD_BIN:-/usr/bin/zerodesk}
# what the tarball installer (install.sh) puts on a machine
ZD_TAR_BIN=$ZD_ROOT/usr/local/bin/zerodesk
ZD_TAR_LIB=$ZD_ROOT/usr/local/lib/zerodesk
ZD_TAR_UNIT=$ZD_UNITDIR/zerodesk.service
ZD_TAR_INITD=$ZD_ROOT/etc/init.d/zerodesk
ZD_TAR_MARK="installed by the ZeroDesk tarball (install.sh)"
# install.sh's copy of the service file it wrote (ZD_TAR_UNIT or ZD_TAR_INITD)
ZD_TAR_COPY=$ZD_TAR_LIB/service-as-installed
# needrestart (Ubuntu, Debian) would restart the service straight after the
# package manager, possibly from inside it; zd_deferred_restart does that
ZD_NEEDRESTART=$ZD_ROOT/etc/needrestart/conf.d/zerodesk-linux.conf

zd_log() { echo "zerodesk: $*" >&2; }

# the init system is running now (not a chroot or an image being built)
zd_systemd_running() { [ -d "$ZD_ROOT/run/systemd/system" ] && command -v systemctl >/dev/null 2>&1; }
zd_openrc_running() { [ -e "$ZD_ROOT/run/openrc/softlevel" ] && command -v rc-service >/dev/null 2>&1; }

# zd_init: the init system whose configuration counts. Packages set ZD_INIT;
# otherwise (tarball) whichever service file is installed.
zd_init() {
	if [ -n "$ZD_INIT" ]; then echo "$ZD_INIT"; return 0; fi
	if [ -f "$ZD_TAR_UNIT" ] || [ -f "$ZD_ROOT/usr/lib/systemd/system/zerodesk.service" ]; then echo systemd
	elif [ -f "$ZD_TAR_INITD" ]; then echo openrc
	else echo none
	fi
}
zd_config_file() { if [ "$(zd_init)" = openrc ]; then echo "$ZD_CONFD"; else echo "$ZD_DROPIN"; fi; }

# zd_passwd <user> <field>: a field of the passwd entry (6 = home, 7 = shell)
zd_passwd() {
	if [ -z "$ZD_ROOT" ] && command -v getent >/dev/null 2>&1; then
		getent passwd "$1" | cut -d: -f"$2"
	else
		awk -F: -v u="$1" -v f="$2" '$1 == u { print $f; exit }' "$ZD_PASSWD"
	fi
}
zd_uid() { zd_passwd "$1" 3; }
zd_group() {
	g=""
	[ -z "$ZD_ROOT" ] && g=$(id -gn "$1" 2>/dev/null)
	echo "${g:-$1}"
}

# zd_user_problem <user>: why it cannot run ZeroDesk; prints nothing if it can
# (a regular login account: uid 1000-59999, a login shell, an existing home)
zd_user_problem() {
	uid=$(zd_uid "$1")
	if [ -z "$uid" ]; then echo "there is no account called '$1'"; return 0; fi
	if [ "$uid" -lt 1000 ] || [ "$uid" -ge 60000 ]; then
		echo "'$1' has uid $uid; ZeroDesk runs only as a regular account (uid 1000-59999)"; return 0
	fi
	sh=$(zd_passwd "$1" 7)
	case "$sh" in
		""|*/nologin|*/false|*/sync) echo "'$1' cannot log in (shell '${sh:-none}')"; return 0 ;;
	esac
	home=$(zd_passwd "$1" 6)
	if [ -z "$home" ] || [ ! -d "$ZD_ROOT$home" ]; then echo "the home folder of '$1' ('$home') does not exist"; return 0; fi
	return 0
}
zd_regular() { [ -n "$1" ] && [ -z "$(zd_user_problem "$1")" ]; }

# zd_pick_user: when ZERODESK_USER is not given: the account that ran sudo,
# else one with a login session, else the regular account with the lowest uid.
# Prints nothing when there is no regular account.
zd_pick_user() {
	if [ -n "${SUDO_USER:-}" ] && zd_regular "$SUDO_USER"; then
		echo "$SUDO_USER"; return 0
	fi
	if [ -z "$ZD_ROOT" ] && command -v loginctl >/dev/null 2>&1; then
		for u in $(loginctl list-sessions --no-legend 2>/dev/null | awk '{ print $3 }' | sort -u); do
			if zd_regular "$u"; then echo "$u"; return 0; fi
		done
	fi
	for u in $(awk -F: '$3 >= 1000 && $3 < 60000 { print $3 ":" $1 }' "$ZD_PASSWD" | sort -n | cut -d: -f2); do
		if zd_regular "$u"; then echo "$u"; return 0; fi
	done
	return 0
}

# zd_configured_user: the account named in the setting for this package's
# init system (written at an earlier install, by hand, or before installing
# on Alpine, whose apk does not pass the environment to package scripts). An
# upgrade keeps it; zd_setup refuses it, rather than picking another, when
# that account cannot be used.
zd_configured_user() {
	u=""
	f=$(zd_config_file)
	if [ -f "$f" ]; then
		if [ "$f" = "$ZD_DROPIN" ]; then
			u=$(sed -n 's/^[[:space:]]*User=//p' "$f" | tail -n 1)
		else
			u=$(sed -n 's/^ZERODESK_USER="\{0,1\}\([^"]*\)"\{0,1\}$/\1/p' "$f" | tail -n 1)
		fi
	fi
	[ -n "$u" ] && echo "$u"
	return 0
}

zd_write_user() {
	user=$1
	group=$(zd_group "$user")
	home=$(zd_passwd "$user" 6)
	if [ "$(zd_init)" = openrc ]; then
		mkdir -p "$(dirname "$ZD_CONFD")" && {
			echo "# Written when zerodesk-linux was installed: the account ZeroDesk runs as."
			echo "# Change it here, then: rc-service zerodesk restart"
			echo "ZERODESK_USER=\"$user\""
			echo "ZERODESK_GROUP=\"$group\""
			echo "ZERODESK_HOME=\"$home\""
		} > "$ZD_CONFD"
	else
		mkdir -p "$ZD_DROPIN_DIR" && {
			echo "# Written when zerodesk-linux was installed: the account ZeroDesk runs as."
			echo "# Change it here, then: systemctl daemon-reload && systemctl restart zerodesk"
			echo "[Service]"
			echo "User=$user"
			echo "Group=$group"
			echo "Environment=HOME=$home"
		} > "$ZD_DROPIN"
	fi
}

zd_set_user_help() {
	if [ "$(zd_init)" = openrc ]; then
		zd_log "to run ZeroDesk as <user>, write $ZD_CONFD with ZERODESK_USER=<user>,"
		zd_log "then: rc-update add zerodesk default && rc-service zerodesk start"
	else
		zd_log "to run ZeroDesk as <user>, write $ZD_DROPIN with:"
		zd_log "  [Service]  User=<user>  Group=<group>  Environment=HOME=<home>"
		zd_log "then: systemctl daemon-reload && systemctl enable --now zerodesk"
	fi
	zd_log "(or install again with --user <user>; for a package: sudo ZERODESK_USER=<user> <package manager> install …)"
}

# zd_disable: leave the service off (an explicit account that cannot be used)
zd_disable() {
	if [ "$(zd_init)" = openrc ]; then
		zd_openrc_running && rc-service zerodesk stop >/dev/null 2>&1
		command -v rc-update >/dev/null 2>&1 && rc-update del zerodesk >/dev/null 2>&1
	elif command -v systemctl >/dev/null 2>&1; then
		if zd_systemd_running; then
			systemctl disable --now "$ZD_UNIT" >/dev/null 2>&1
		else
			systemctl disable "$ZD_UNIT" >/dev/null 2>&1
		fi
	fi
	return 0
}

# zd_service_pid <init>: the PID of the service's main process as the
# service manager knows it (empty when it is not running). Never by process
# name: any account can run a program called zerodesk.
zd_service_pid() {
	p=""
	if [ "$1" = openrc ]; then
		# supervise-daemon records its child; else the process running ZD_BIN
		f=$ZD_ROOT/run/openrc/options/zerodesk/child_pid
		if [ -f "$f" ]; then
			p=$(cat "$f" 2>/dev/null)
		else
			for d in "$ZD_ROOT"/proc/[0-9]*; do
				case "$(readlink "$d/exe" 2>/dev/null)" in
					"$ZD_BIN"|"$ZD_BIN (deleted)") p=${d##*/}; break ;;
				esac
			done
		fi
	else
		p=$(systemctl show -p MainPID "$ZD_UNIT" 2>/dev/null | sed -n 's/^MainPID=//p')
	fi
	case "$p" in ''|0|*[!0-9]*) p="" ;; esac
	echo "$p"
}

# zd_restart_script <file>: the script that waits until no package
# transaction is running, then restarts ZeroDesk if it is running; run as
# `sh <file> <init> <binary>`. It never restarts during a transaction: after
# 6 hours of waiting it gives up and only logs. Afterwards it only reports
# whether the service's process (from the service manager) runs <binary>;
# it executes nothing it finds.
zd_restart_script() {
	cat > "$1" <<'ZDEOF' || return 1
#!/bin/sh
# Written by the zerodesk-linux package to restart ZeroDesk after an upgrade,
# once the package transaction is over; removes itself.
init=$1 bin=$2
# A transaction holds one of these open (dpkg, rpm and apk lock with fcntl on
# a file that stays; pacman's lock is the file itself).
busy() {
	for l in /var/lib/dpkg/lock-frontend /var/lib/dpkg/lock /var/lib/rpm/.rpm.lock \
		/usr/lib/sysimage/rpm/.rpm.lock /lib/apk/db/lock /var/lib/zypp/zypp.pid; do
		[ -e "$l" ] || continue
		ls -l /proc/[0-9]*/fd 2>/dev/null | grep -qF -- "-> $l" && return 0
	done
	[ -e /var/lib/pacman/db.lck ] && return 0
	for p in dpkg apt apt-get aptitude unattended-upgr rpm dnf dnf5 yum zypper pacman apk; do
		pgrep -x "$p" >/dev/null 2>&1 && return 0
	done
	return 1
}
say() {
	if command -v logger >/dev/null 2>&1; then logger -t zerodesk "$*"; fi
	echo "zerodesk: $*"
}
sleep 3
n=0
while busy; do
	n=$((n + 1))
	if [ "$n" -ge 10800 ]; then
		say "a package transaction is still running after 6 hours; not restarting. Restart ZeroDesk by hand once it is done."
		rm -f "$0"
		exit 1
	fi
	sleep 2
done
if [ "$init" = openrc ]; then
	if rc-service -q zerodesk status >/dev/null 2>&1; then
		rc-service zerodesk restart >/dev/null 2>&1 || say "restart after the upgrade failed: rc-service zerodesk restart"
	fi
else
	systemctl reset-failed zerodesk.service >/dev/null 2>&1
	systemctl try-restart zerodesk.service || say "restart after the upgrade failed; see: systemctl status zerodesk"
fi
sleep 2
# the service's own process, from the service manager, not by name
if [ "$init" = openrc ]; then
	pid=$(cat /run/openrc/options/zerodesk/child_pid 2>/dev/null)
else
	pid=$(systemctl show -p MainPID zerodesk.service 2>/dev/null | sed -n 's/^MainPID=//p')
fi
case "$pid" in ''|0|*[!0-9]*) pid="" ;; esac
exe=""
[ -n "$pid" ] && exe=$(readlink "/proc/$pid/exe" 2>/dev/null)
if [ -n "$exe" ] && [ "$exe" = "$bin" ]; then
	say "restarted after the upgrade; running $bin"
elif [ -n "$exe" ]; then
	say "restarted after the upgrade, but the service runs $exe, not $bin"
fi
rm -f "$0"
ZDEOF
}

# zd_deferred_restart: restart once the package manager has finished, from
# outside zerodesk.service: ZeroDesk can run a package install itself
# (Finder), and restarting the service from inside that install would kill the
# package manager halfway. If the restart cannot be scheduled it is not done
# at all (returns 1 and says so).
zd_deferred_restart() {
	init=$(zd_init)
	f=$ZD_ROOT/run/zerodesk-restart-$$.sh
	if ! zd_restart_script "$f"; then
		zd_log "cannot write $f; ZeroDesk keeps running the old version until it is restarted"
		return 1
	fi
	if [ "$init" = openrc ]; then
		if command -v setsid >/dev/null 2>&1; then
			setsid /bin/sh "$f" openrc "$ZD_BIN" </dev/null >/dev/null 2>&1 &
			return 0
		fi
	elif command -v systemd-run >/dev/null 2>&1 && \
		systemd-run --quiet --collect --no-block --unit="zerodesk-restart-$$" /bin/sh "$f" systemd "$ZD_BIN" 2>/dev/null; then
		# a service of its own, not a timer (timers fire up to a minute late);
		# the steps are in a file: older systemd-run (v252, EL9) mangles a
		# command line with ';' or '$' in it
		return 0
	fi
	rm -f "$f"
	zd_log "could not schedule the restart; ZeroDesk keeps running the old version. Once the install is done:"
	if [ "$init" = openrc ]; then zd_log "  rc-service zerodesk restart"; else zd_log "  systemctl restart zerodesk"; fi
	return 1
}

# zd_is_tar_file <file>: written by the tarball installer (any version)
zd_is_tar_file() {
	[ -f "$1" ] && grep -qE "$ZD_TAR_MARK|^(ExecStart|command)=/usr/local/bin/zerodesk" "$1"
}

# The service files written by the versions of install.sh that kept no copy
# (ZD_TAR_COPY), byte for byte: SHA-256 of the whole file. Those versions
# rendered the systemd unit without and with the marker line, and the OpenRC
# script before and after its SHELL= change; nothing else was ever written.
ZD_TAR_KNOWN_UNIT="ea73fbc48a8b33c97f3a80583576841c0d8e72d174c27378a93248c3f7aada7c 59a861733837797c55fe30c894a8c6fb747e8769379e4f97d252d6bd2e4352c9"
ZD_TAR_KNOWN_INITD="460fa66739af582560237d23efdd8c42fcbca85e4c3582e63cb950db22168cbd f33655e731b4d4cd87dacd50279e9dd701b6ff2b085b4a0b0ff02d1f74707ebd"

# zd_tar_unchanged <file>: the tarball's service file exactly as install.sh
# wrote it: the same bytes as its copy (ZD_TAR_COPY), or, from an install.sh
# without that copy, the same bytes as one of the files those versions wrote.
# Any change, a comment or a Documentation= line included, or no way to
# tell (no sha256sum), makes it differ.
zd_tar_unchanged() {
	if [ -f "$ZD_TAR_COPY" ]; then
		cmp -s "$1" "$ZD_TAR_COPY"; return
	fi
	if [ "$1" = "$ZD_TAR_UNIT" ]; then zd_known=$ZD_TAR_KNOWN_UNIT; else zd_known=$ZD_TAR_KNOWN_INITD; fi
	command -v sha256sum >/dev/null 2>&1 || return 1
	zd_sum=$(sha256sum < "$1" 2>/dev/null | cut -d' ' -f1)
	[ -n "$zd_sum" ] || return 1
	case " $zd_known " in *" $zd_sum "*) return 0 ;; esac
	return 1
}

# zd_retire_tar_file <file>: removes the tarball's service file, or, when it
# was changed (zd_tar_unchanged), keeps it under a name of its own
# (<file>.zerodesk-tarball, .2, .3, … : an earlier backup is never
# replaced) with its permissions, less the execute bits (OpenRC would take a
# script in init.d for a service). It must go from its place: it would
# otherwise win over the package's and run the /usr/local binary that goes
# now. 1 when it could not be kept that way; it then stays where it is.
zd_retire_tar_file() {
	if zd_tar_unchanged "$1"; then
		rm -f "$1" && return 0
		zd_log "could not remove $1; the tarball's service stays in use"
		return 1
	fi
	zd_b=$1.zerodesk-tarball zd_n=1
	while [ -e "$zd_b" ] || [ -L "$zd_b" ]; do
		zd_n=$((zd_n + 1)); zd_b=$1.zerodesk-tarball.$zd_n
	done
	# a hard link: the same file and permissions under the new name, and it
	# never replaces one that appeared meanwhile
	if ! ln "$1" "$zd_b" 2>/dev/null; then
		zd_log "could not keep the changed $1 as $zd_b; nothing was changed, so the tarball's service stays in use"
		return 1
	fi
	if ! rm -f "$1"; then
		rm -f "$zd_b"
		zd_log "could not move the changed $1 aside; nothing was changed, so the tarball's service stays in use"
		return 1
	fi
	if [ "$1" = "$ZD_TAR_INITD" ] && ! chmod a-x "$zd_b"; then
		ln "$zd_b" "$1" 2>/dev/null && rm -f "$zd_b"
		zd_log "could not make $zd_b non-executable; the tarball's service stays in use"
		return 1
	fi
	zd_log "$1 is not what install.sh wrote (or that cannot be told), so it is kept as $zd_b;"
	zd_log "  the package's service is used now: carry any changes of yours over (a drop-in, or /etc/conf.d/zerodesk)"
	return 0
}

# zd_migrate_tarball: a package replaces a tarball install. Its unit in
# /etc/systemd/system (which would win over the package's) or its OpenRC
# script, the /usr/local binary and /usr/local/lib/zerodesk go; drop-ins,
# including user.conf, and /etc/conf.d/zerodesk stay. Sets zd_migrated=1 when
# the tarball's service was enabled, so the package's is enabled instead.
# When its service file can be neither removed nor kept aside
# (zd_retire_tar_file), it stops there: the binary and the enable links stay
# with it, and it returns 1.
zd_migrate_tarball() {
	zd_migrated=""
	found=""
	if zd_is_tar_file "$ZD_TAR_UNIT"; then
		found=1
		if ! zd_retire_tar_file "$ZD_TAR_UNIT"; then
			zd_log "the tarball install (/usr/local/bin/zerodesk) is left as it is"
			return 1
		fi
		# its enable links point at it, not at the package's unit
		for l in "$ZD_UNITDIR"/*.wants/zerodesk.service; do
			[ -L "$l" ] || continue
			case "$(readlink "$l")" in
				/etc/systemd/system/zerodesk.service|"$ZD_TAR_UNIT") zd_migrated=1; rm -f "$l" ;;
			esac
		done
	fi
	if [ "${ZD_INIT:-}" = openrc ] && zd_is_tar_file "$ZD_TAR_INITD"; then
		found=1
		# its runlevel links, noted while the script they point at is there
		# (BusyBox ls fails on a link that leads nowhere)
		zd_rl=""
		for l in "$ZD_ROOT"/etc/runlevels/*/zerodesk; do
			{ [ -L "$l" ] || [ -e "$l" ]; } && zd_rl=1
		done
		if ! zd_retire_tar_file "$ZD_TAR_INITD"; then
			zd_log "the tarball install (/usr/local/bin/zerodesk) is left as it is"
			return 1
		fi
		[ -n "$zd_rl" ] && zd_migrated=1
	fi
	# the binary only when the tarball's uninstaller or service shows it is theirs
	if [ -f "$ZD_TAR_LIB/uninstall.sh" ] || [ -n "$found" ]; then
		found=1
		rm -f "$ZD_TAR_BIN" "$ZD_TAR_LIB/hooks.sh" "$ZD_TAR_LIB/uninstall.sh" "$ZD_TAR_COPY"
		rmdir "$ZD_TAR_LIB" 2>/dev/null || true
	fi
	[ -n "$found" ] && zd_log "replaced the tarball install (/usr/local/bin/zerodesk); its account setting and any drop-ins are kept"
	return 0
}

# zd_check_running <init>: wait a moment, then say whether it is up and which
# binary runs; 1 if it is not running
# (the same process on two checks a second apart: supervise-daemon and
# Restart= report a crash loop as started)
zd_check_running() {
	i=0; prev=""
	while [ $i -lt 8 ]; do
		sleep 1
		i=$((i + 1))
		if [ "$1" = openrc ]; then
			rc-service -q zerodesk status >/dev/null 2>&1 || { prev=""; continue; }
		else
			[ "$(systemctl is-active "$ZD_UNIT" 2>/dev/null)" = active ] || { prev=""; continue; }
		fi
		pid=$(zd_service_pid "$1")
		if [ -z "$pid" ] || [ "$pid" != "$prev" ]; then prev=$pid; continue; fi
		exe=$(readlink "$ZD_ROOT/proc/$pid/exe" 2>/dev/null)
		[ -n "$exe" ] && [ "$exe" != "$ZD_BIN" ] && zd_log "warning: the running process is $exe, not $ZD_BIN"
		return 0
	done
	return 1
}

zd_start_failed() {
	zd_log "ERROR: the package is installed, but the service is NOT running: $*"
	if [ "$(zd_init)" = openrc ]; then zd_log "  see: rc-service zerodesk status; /var/log/zerodesk.log"
	else zd_log "  see: systemctl status zerodesk; journalctl -u zerodesk"; fi
	return 1
}

# zd_activate <install|upgrade> <user> <newly-configured>
zd_activate() {
	mode=$1; user=$2; fresh=$3
	home=$(zd_passwd "$user" 6)
	init=$(zd_init)
	want=""
	{ [ -n "$fresh" ] || [ "$mode" = install ] || [ -n "${zd_migrated:-}" ]; } && want=1
	if [ "$init" = systemd ]; then
		if ! command -v systemctl >/dev/null 2>&1; then
			zd_start_failed "systemctl not found"; return 1
		fi
		if [ -d "$(dirname "$ZD_NEEDRESTART")" ]; then
			echo '$nrconf{override_rc}{qr(^zerodesk(\.service)?$)} = 0; # zerodesk-linux restarts itself after an upgrade' \
				> "$ZD_NEEDRESTART" 2>/dev/null || true
		fi
		if ! zd_systemd_running; then
			# a chroot or an image: enable for the next boot, nothing to start
			if [ -n "$want" ] && ! out=$(systemctl enable "$ZD_UNIT" 2>&1); then
				zd_start_failed "cannot enable it: $out"; return 1
			fi
			zd_log "set up to start at boot as '$user' (systemd is not running here)"
			return 0
		fi
		systemctl daemon-reload >/dev/null 2>&1
		case "$(systemctl is-enabled "$ZD_UNIT" 2>/dev/null)" in masked*)
			zd_start_failed "zerodesk.service is masked (systemctl unmask zerodesk)"; return 1 ;;
		esac
		if [ -n "$want" ] && ! out=$(systemctl enable "$ZD_UNIT" 2>&1); then
			zd_start_failed "cannot enable it: $out"; return 1
		fi
		if [ "$(systemctl is-active "$ZD_UNIT" 2>/dev/null)" = active ]; then
			zd_deferred_restart || return 1
			zd_log "running as '$user'; restarts on the new version once the package manager has finished"
		elif [ -n "$want" ]; then
			systemctl reset-failed "$ZD_UNIT" >/dev/null 2>&1
			if ! out=$(systemctl start "$ZD_UNIT" 2>&1); then
				zd_start_failed "$out"; return 1
			fi
			zd_check_running systemd || { zd_start_failed "it stopped right after starting"; return 1; }
			zd_log "running as '$user'"
		else
			zd_log "the service was not running before the upgrade and is left stopped"
			return 0
		fi
	elif [ "$init" = openrc ]; then
		if [ -n "$want" ] && ! out=$(rc-update add zerodesk default 2>&1); then
			zd_start_failed "cannot add it to the default runlevel: $out"; return 1
		fi
		if ! zd_openrc_running; then
			zd_log "set up to start at boot as '$user' (OpenRC is not running here)"
			return 0
		fi
		if rc-service -q zerodesk status >/dev/null 2>&1; then
			zd_deferred_restart || return 1
			zd_log "running as '$user'; restarts on the new version once the package manager has finished"
		elif [ -n "$want" ]; then
			if ! out=$(rc-service zerodesk start 2>&1); then
				zd_start_failed "$out"; return 1
			fi
			zd_check_running openrc || { zd_start_failed "it stopped right after starting"; return 1; }
			zd_log "running as '$user'"
		else
			zd_log "the service was not running before the upgrade and is left stopped"
			return 0
		fi
	else
		zd_log "no systemd or OpenRC service file installed; start it by hand as $user: $ZD_BIN -platform generic -also="
		return 1
	fi
	zd_started=1
	# zerodesk.local: ZeroDesk publishes it over mDNS while no other ZeroDesk on
	# the network does (agent/lanname.go); the host name always works
	zd_log "open http://zerodesk.local:8686 (if another ZeroDesk on this network has that name: http://$(hostname 2>/dev/null || echo localhost):8686); the access token is in $home/.config/zerodesk/token"
	return 0
}

# ---- install options: install.sh flags and the Raspberry Pi zerodesk.txt ----
# ZD_OPTS names a 0600 file of key=value lines (install.sh writes it from its
# flags; packaging/raspberrypi/zerodesk-firstboot.sh from zerodesk.txt):
#   claim, tailscale_authkey, cloudflare_tunnel_token, https, domain,
#   cloudflare_dns_token, cert_server
# Values are secrets or close to it: they are never printed, logged or put
# on a command line, only moved into 0600 files of the ZeroDesk user:
#   ~/.config/zerodesk/connectors/tailscale.json   {"auth_key"}
#   ~/.config/zerodesk/connectors/cloudflare-tunnel.json {"token"}
# The claim goes through the agent, `zerodesk -claim` run as the user with
# the claim on standard input (0 stored; 1 not: the lock or the write
# failed; 2 not a claim code): it writes https/claim.json under claim.lock,
# the lock the running service takes to read and consume a claim (a file
# written here could replace or lose one between the service's check and
# its use). The secure address mode (https, domain, cloudflare_dns_token,
# cert_server) goes through the agent as well, `zerodesk -https …` run as
# the user with the DNS token on standard input (zd_apply_https), as
# Settings does. Before anything is stored, the Tailscale key and the
# Cloudflare Tunnel token are checked with the device's own parsers,
# `zerodesk -check-token tailscale|cloudflare-tunnel` (zd_check_options): a
# value the device would refuse stops the install with nothing stored.
# A ZD_OPTS that is named but cannot be read stops the install
# (zd_validate_options, zd_apply_options): it never runs on defaults.

ZD_OPT_KEYS="claim tailscale_authkey cloudflare_tunnel_token https domain cloudflare_dns_token cert_server"

# zd_opt <key>: its value from ZD_OPTS (the last one wins)
zd_opt() {
	[ -n "${ZD_OPTS:-}" ] && [ -f "$ZD_OPTS" ] || return 0
	sed -n "s/^$1=//p" "$ZD_OPTS" | tail -n 1
}

# zd_opts_unreadable: ZD_OPTS names a file that is not there or cannot be
# read (says so); 1 when there is none or it can be read
zd_opts_unreadable() {
	[ -n "${ZD_OPTS:-}" ] || return 1
	[ -f "$ZD_OPTS" ] && [ -r "$ZD_OPTS" ] && return 1
	zd_log "ERROR: the install options ($ZD_OPTS) cannot be read; nothing is set up from defaults instead"
	return 0
}

# zd_opt_flag <key>: the installer flag a key comes from, for messages
zd_opt_flag() { echo "--$1" | tr _ -; }

# zd_valid <kind> <value>
zd_valid() {
	case "$1" in
		claim) printf '%s' "$2" | tr -d ' -' | grep -Eq '^[0-9A-Za-z]{16}$' ;;
		tskey) [ "${#2}" -ge 16 ] && [ "${#2}" -le 512 ] && printf '%s' "$2" | grep -Eq '^tskey-[A-Za-z0-9_-]+([?][A-Za-z0-9_=&-]*)?$' ;; # validTSKey in agent/tailscale.go
		token) [ "${#2}" -ge 8 ] && [ "${#2}" -le 4096 ] && printf '%s' "$2" | grep -Eq '^[A-Za-z0-9._=+/-]+$' ;;
		domain) printf '%s' "$2" | grep -Eq '^([A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?\.)+[A-Za-z]{2,63}\.?$' ;;
		url) printf '%s' "$2" | grep -Eq '^https://[A-Za-z0-9.-]+(:[0-9]{1,5})?(/[A-Za-z0-9._~/-]*)?$' ;;
		https) case "$2" in zerodesk|off|domain|server) return 0 ;; *) return 1 ;; esac ;;
		*) return 1 ;;
	esac
}

# zd_validate_options: 0 when every value in ZD_OPTS can be used; otherwise
# says which flag (never its value) and returns 2
zd_validate_options() {
	zd_opts_unreadable && return 2
	[ -n "${ZD_OPTS:-}" ] || return 0
	bad=""
	for k in $ZD_OPT_KEYS; do
		v=$(zd_opt "$k")
		[ -n "$v" ] || continue
		case "$k" in
			claim) kind=claim ;; tailscale_authkey) kind=tskey ;; https) kind=https ;; domain) kind=domain ;; cert_server) kind=url ;; *) kind=token ;;
		esac
		zd_valid "$kind" "$v" || { zd_log "ERROR: $(zd_opt_flag "$k") has a value that cannot be used"; bad=1; }
	done
	mode=$(zd_opt https)
	if [ "$mode" = domain ] && { [ -z "$(zd_opt domain)" ] || [ -z "$(zd_opt cloudflare_dns_token)" ]; }; then
		zd_log "ERROR: --https=domain needs --domain and --cloudflare-dns-token"; bad=1
	fi
	if [ "$mode" = server ] && [ -z "$(zd_opt cert_server)" ]; then
		zd_log "ERROR: --https=server needs --cert-server"; bad=1
	fi
	if [ "$mode" != domain ] && { [ -n "$(zd_opt domain)" ] || [ -n "$(zd_opt cloudflare_dns_token)" ]; }; then
		zd_log "ERROR: --domain and --cloudflare-dns-token go with --https=domain"; bad=1
	fi
	if [ "$mode" != server ] && [ -n "$(zd_opt cert_server)" ]; then
		zd_log "ERROR: --cert-server goes with --https=server"; bad=1
	fi
	[ -z "$bad" ] || return 2
	return 0
}

# ZD_STORE_SH: run AS the ZeroDesk user (zd_store), never as root: the
# folders are the user's, so root writing there could be led by a link the
# user planted to any file on the system. `sh -c ZD_STORE_SH sh <cfg> <file>`
# writes standard input to <file> (under <cfg>, ~/.config/zerodesk) through
# a private temporary file and a rename; refuses anything on the way that is
# not a folder (a link to one is the user's own business: ~/.config often is
# one) and a <file> that is a link or not a regular file.
ZD_STORE_SH='umask 077
cfg=$1 f=$2
dir() {
	[ -d "$1" ] && return 0
	if [ -e "$1" ] || [ -L "$1" ]; then echo "zerodesk: $1 is not a folder" >&2; exit 1; fi
	mkdir -m 0700 "$1" || exit 1
}
dir "${cfg%/*}"; dir "$cfg"; dir "${f%/*}"
chmod 0700 "$cfg" "${f%/*}" || exit 1
if [ -L "$f" ] || { [ -e "$f" ] && [ ! -f "$f" ]; }; then echo "zerodesk: $f is not a regular file" >&2; exit 1; fi
t=$(mktemp "$f.XXXXXX") || exit 1
if cat > "$t" && chmod 0600 "$t" && mv -f "$t" "$f"; then exit 0; fi
rm -f "$t"
exit 1'

# zd_store <user> <file>: standard input into ~/.config/zerodesk/<file> of
# that user, 0600 (folders 0700), written as the user; 1 if it failed
zd_store() {
	zd_cfg=$ZD_ROOT$(zd_passwd "$1" 6)/.config/zerodesk
	zd_as_user_sh "$1" "$ZD_STORE_SH" "$zd_cfg" "$zd_cfg/$2"
}

# zd_apply_https <user> <mode>: the secure address mode of ZD_OPTS, set
# through the agent's own `zerodesk -https <mode> [-domain <zone>
# -cloudflare-dns-token - | -cert-server <url>]`, run as the user, the DNS
# token on its standard input. The agent records what the device leaves
# (the names under an earlier own domain, with that zone's token) before a
# new token replaces the old one; writing the files here could not. It
# asks the running service to apply the change, and waits for it up to
# half a minute (without a running service it applies the change itself).
# Its exit status: 0 this request is in force and nothing is left to
# remove; 3 in force, removing an earlier name is left (the agent says which
# and keeps trying) or not confirmed; 4 not confirmed to be in force
# (another saved change replaced it, or applying it failed); 1 could not
# store; 2 bad flags. 0 here for 0 and 3 (stored); 1 for anything else,
# 4 included: a setting that is not in force is not stored.
zd_apply_https() {
	zh_user=$1 zh_mode=$2 zh_in=""
	case "$zh_mode" in
		domain)
			zh_in=$(zd_opt cloudflare_dns_token)
			set -- -https domain -domain "$(zd_opt domain)" -cloudflare-dns-token - ;;
		server) set -- -https server -cert-server "$(zd_opt cert_server)" ;;
		*) set -- -https "$zh_mode" ;;
	esac
	zd_log "setting the secure address mode ($zh_mode) with $ZD_BIN -https as '$zh_user' (it waits up to half a minute for a running service)"
	# its own words go to the screen only when it did not just work: on a new
	# install it says no service confirmed the change, which is expected
	zh_out=$(printf '%s\n' "$zh_in" | zd_as_user_sh "$zh_user" 'exec "$@"' "$ZD_BIN" "$@" 2>&1)
	zh_rc=$?
	zh_in=""
	[ "$zh_rc" = 0 ] && return 0
	[ -n "$zh_out" ] && printf '%s\n' "$zh_out" | sed 's/^\(zerodesk: \)\{0,1\}/zerodesk: /' >&2
	case "$zh_rc" in
		3) zd_log "the secure address mode ($zh_mode) is saved and in force; removing an earlier name is left to ZeroDesk (status 3)"; return 0 ;;
		4) zd_log "ERROR: the secure address mode ($zh_mode) is not in force: another change replaced it, or applying it failed (status 4)" ;;
		*) zd_log "ERROR: $ZD_BIN -https $zh_mode did not save the setting (status $zh_rc)" ;;
	esac
	return 1
}

# zd_agent_stdin <user> <value> <args...>: `$ZD_BIN <args...>` as that
# user, the value on its standard input (never on a command line); its
# messages are kept in zd_out. Returns its exit status.
zd_agent_stdin() {
	za_user=$1 za_in=$2; shift 2
	zd_out=$(printf '%s\n' "$za_in" | zd_as_user_sh "$za_user" 'exec "$@"' "$ZD_BIN" "$@" 2>&1)
	za_rc=$?
	za_in=""
	return $za_rc
}
zd_show_out() { [ -n "${zd_out:-}" ] && printf '%s\n' "$zd_out" | sed 's/^\(zerodesk: \)\{0,1\}/zerodesk: /' >&2; return 0; }

# zd_check_options <user>: the Tailscale key and the Cloudflare Tunnel token
# of ZD_OPTS, checked by `zerodesk -check-token tailscale|cloudflare-tunnel`
# (the device's own parsers; 0 it would take it, 1 not, 2 unknown kind),
# run as the user,
# the value on standard input. 1 (naming the flag, never the value) when
# one is refused or cannot be checked.
zd_check_options() {
	[ -n "${ZD_OPTS:-}" ] || return 0
	zc_bad=""
	for zc in tailscale_authkey:tailscale cloudflare_tunnel_token:cloudflare-tunnel; do
		zc_v=$(zd_opt "${zc%%:*}")
		[ -n "$zc_v" ] || continue
		zd_agent_stdin "$1" "$zc_v" -check-token "${zc#*:}"
		zc_rc=$?
		zc_v=""
		case "$zc_rc" in
			0) ;;
			1) zd_log "ERROR: $(zd_opt_flag "${zc%%:*}") has a value this device would not take"; zc_bad=1 ;;
			*) zd_show_out; zd_log "ERROR: $(zd_opt_flag "${zc%%:*}") could not be checked ($ZD_BIN -check-token, status $zc_rc)"; zc_bad=1 ;;
		esac
	done
	[ -z "$zc_bad" ] || { zd_log "nothing was stored"; return 1; }
	return 0
}

# zd_apply_options <user>: moves the values of ZD_OPTS into that user's
# files. 1 when any of them could not be stored (and says which, never the
# value): zd_setup then does not start the service, which would otherwise
# run with settings other than the ones asked for (--https=off ignored).
# The values go through printf, a shell builtin, so never on a command line.
# zd_stored lists the option keys (ZD_OPT_KEYS) that are stored, as each
# is (install.sh reports it to zerodesk-firstboot.sh, which never passes
# one again: a claim the website used must not be armed a second time).
# (It must not set mode: zd_setup's install|upgrade.)
zd_apply_options() {
	zd_stored=""
	zd_opts_unreadable && return 1
	[ -n "${ZD_OPTS:-}" ] || return 0
	user=$1
	zd_check_options "$user" || return 1
	stored="" failed=""
	v=$(zd_opt claim)
	if [ -n "$v" ]; then
		if zd_agent_stdin "$user" "$v" -claim; then
			stored="$stored claim"; zd_stored="$zd_stored claim"
		else
			zd_show_out; failed="$failed claim"
		fi
	fi
	v=$(zd_opt tailscale_authkey)
	if [ -n "$v" ]; then
		if printf '{"auth_key":"%s"}\n' "$v" | zd_store "$user" connectors/tailscale.json; then
			stored="$stored tailscale-authkey"; zd_stored="$zd_stored tailscale_authkey"; else failed="$failed tailscale-authkey"; fi
	fi
	v=$(zd_opt cloudflare_tunnel_token)
	if [ -n "$v" ]; then
		if printf '{"token":"%s"}\n' "$v" | zd_store "$user" connectors/cloudflare-tunnel.json; then
			stored="$stored cloudflare-tunnel-token"; zd_stored="$zd_stored cloudflare_tunnel_token"; else failed="$failed cloudflare-tunnel-token"; fi
	fi
	o_mode=$(zd_opt https)
	if [ -n "$o_mode" ]; then
		if zd_apply_https "$user" "$o_mode"; then
			stored="$stored https=$o_mode"; zd_stored="$zd_stored https"
			case "$o_mode" in
				domain) zd_stored="$zd_stored domain cloudflare_dns_token" ;;
				server) zd_stored="$zd_stored cert_server" ;;
			esac
		else
			failed="$failed https=$o_mode"
		fi
	fi
	[ -n "$stored" ] && zd_log "stored for '$user':$stored"
	if [ -n "$failed" ]; then
		zd_log "ERROR: could not store for '$user':$failed (in $ZD_ROOT$(zd_passwd "$user" 6)/.config/zerodesk)"
		return 1
	fi
	return 0
}

# zd_install_cloudflared: cloudflared for --cloudflare-tunnel-token, when it
# is not installed yet. The agent installs it (as root, here): Cloudflare's
# package repository with its signing key checked against Cloudflare's
# fingerprint, or the static release binary checked against its SHA-256,
# the same path as Settings > Connectors (agent/cftunnel_install.go).
# 1 (and says what to do) when that is not possible.
zd_install_cloudflared() {
	command -v cloudflared >/dev/null 2>&1 && return 0
	zd_log "installing cloudflared for the Cloudflare Tunnel"
	"$ZD_BIN" -install-cloudflared && return 0
	zd_log "ERROR: cloudflared could not be installed, so the Cloudflare Tunnel does not run yet; everything else is set up."
	zd_log "  Install cloudflared (https://pkg.cloudflare.com, or Settings > Connectors > Cloudflare Tunnel in ZeroDesk);"
	zd_log "  ZeroDesk starts the tunnel by itself within a few minutes of it being installed."
	return 1
}

# zd_open_port: TCP 8686 in ufw or firewalld when one of them is active
# (install.sh does this unless --no-firewall)
zd_open_port() {
	port=${ZD_PORT:-8686}
	if command -v ufw >/dev/null 2>&1 && ufw status 2>/dev/null | grep -q '^Status: active'; then
		if ufw allow "$port/tcp" >/dev/null 2>&1; then zd_log "opened TCP $port in ufw"; else zd_log "could not open TCP $port in ufw"; fi
	elif command -v firewall-cmd >/dev/null 2>&1 && [ "$(firewall-cmd --state 2>/dev/null)" = running ]; then
		if firewall-cmd --quiet --permanent --add-port="$port/tcp" >/dev/null 2>&1 && firewall-cmd --quiet --reload >/dev/null 2>&1; then
			zd_log "opened TCP $port in firewalld"
		else
			zd_log "could not open TCP $port in firewalld"
		fi
	fi
	return 0
}

# zd_as_user_sh <user> <script> [args...]: `sh -c <script> sh args...` as
# that user (with that HOME); standard input is passed on
zd_as_user_sh() {
	u=$1 s=$2; shift 2
	if command -v runuser >/dev/null 2>&1; then
		runuser -u "$u" -- env HOME="$ZD_ROOT$(zd_passwd "$u" 6)" /bin/sh -c "$s" sh "$@"
	else
		# busybox and util-linux su pass the words after -c's script to it
		su -s /bin/sh "$u" -c "$s" sh "$@"
	fi
}

# zd_as_user <user> <command...>: runs it as that user, with that HOME
zd_as_user() {
	u=$1; shift
	h=$ZD_ROOT$(zd_passwd "$u" 6)
	if command -v runuser >/dev/null 2>&1; then
		runuser -u "$u" -- env HOME="$h" "$@"
	else
		# busybox su: one command string; the words here are fixed, not input
		su -s /bin/sh "$u" -c "HOME='$h' $*"
	fi
}

# zd_signin_message <user>: the sign-in lines (zerodesk.cc code and a
# one-time link to the device), printed by the agent itself, which waits up
# to ZD_CERT_WAIT for the certificate. The ZERODESK_* lines it adds go to
# ZD_SIGNIN_OUT (for install.sh's last lines), not to the screen; without
# one, to a private temporary file (the link signs in). Returns the agent's
# status: 0 code and link, 3 link only (no code service, or HTTPS not
# ready), 1 no link.
zd_signin_message() {
	if [ -n "${ZD_SIGNIN_OUT:-}" ]; then
		out=$ZD_SIGNIN_OUT
	else
		out=$(mktemp "$ZD_ROOT/run/zerodesk-signin.XXXXXX" 2>/dev/null) || out=/dev/null
	fi
	zd_as_user "$1" "$ZD_BIN" -signin-code -wait "${ZD_CERT_WAIT:-15s}" -machine > "$out" 2>/dev/null
	rc=$?
	grep -v '^ZERODESK_' "$out" 2>/dev/null
	[ -n "${ZD_SIGNIN_OUT:-}" ] || [ "$out" = /dev/null ] || rm -f "$out"
	case "$rc" in 0|3) ;; *) zd_log "ERROR: ZeroDesk is running, but it could not make a sign-in link (status $rc); try: sudo $ZD_BIN -signin-link" ;; esac
	return $rc
}

# zd_outcome <zd_setup status> <ZD_SIGNIN_OUT file>: install.sh's end, right
# after zd_setup in the same shell (it reads zd_started and zd_tunnel). Prints the ZERODESK_* lines (the contract's Device notes;
# zerodesk.cc's /agent.md documents them) and returns the exit status (the
# table in install.sh's header):
#   0 ok, 2 bad_user, 3 no_user, 5 service_failed, 6 cert_timeout,
#   7 signin_failed, 8 options_failed, 9 tunnel_failed
# "ok" needs the service running and a sign-in link from it.
zd_outcome() {
	o_rc=$1; o_file=$2
	o_get() { sed -n "s/^$1=//p" "$o_file" 2>/dev/null | tail -n 1; }
	o_url=$(o_get ZERODESK_SIGNIN_URL); o_code=$(o_get ZERODESK_CODE)
	o_reach=$(o_get ZERODESK_REACHABLE); o_https=$(o_get ZERODESK_HTTPS)
	case "$o_reach" in yes|no) ;; *) o_reach=unknown ;; esac
	case "$o_rc" in
		0)
			if [ -z "${zd_started:-}" ]; then
				# set up to start at boot only (no running init system)
				o_exit=5 o_err=service_failed
			elif [ -z "$o_url" ]; then
				o_exit=7 o_err=signin_failed
			elif [ "${zd_tunnel:-}" = failed ]; then
				o_exit=9 o_err=tunnel_failed
			elif [ "$o_https" = not_ready ]; then
				o_exit=6 o_err=cert_timeout
			else
				o_exit=0 o_err=""
			fi ;;
		2) o_exit=2 o_err=bad_user ;;
		3) o_exit=3 o_err=no_user ;;
		4) o_exit=8 o_err=options_failed ;;
		*) o_exit=5 o_err=service_failed ;;
	esac
	o_status=error
	[ "$o_exit" = 0 ] && o_status=ok
	printf 'ZERODESK_STATUS=%s\nZERODESK_SIGNIN_URL=%s\nZERODESK_CODE=%s\nZERODESK_REACHABLE=%s\nZERODESK_ERROR=%s\n' \
		"$o_status" "$o_url" "$o_code" "$o_reach" "$o_err"
	return "$o_exit"
}

# zd_setup <install|upgrade>: after the files are in place
zd_setup() {
	mode=$1
	zd_started="" zd_tunnel=""
	current=$(zd_configured_user)
	fresh=""
	if [ -n "${ZERODESK_USER:-}" ]; then
		why=$(zd_user_problem "$ZERODESK_USER")
		if [ -n "$why" ]; then
			zd_log "ERROR: the account '$ZERODESK_USER' cannot be used: $why."
			zd_log "ZeroDesk is not configured and its service is left disabled; no other account is used instead."
			zd_disable
			zd_set_user_help
			return 2
		fi
		user=$ZERODESK_USER
		[ "$user" != "$current" ] && fresh=1
	elif [ -n "$current" ]; then
		why=$(zd_user_problem "$current")
		if [ -n "$why" ]; then
			zd_log "ERROR: the account in $(zd_config_file), '$current', cannot be used: $why."
			zd_log "The service is left disabled; no other account is used instead. Fix or remove that setting, then reinstall."
			zd_disable
			return 2
		fi
		user=$current
	else
		user=$(zd_pick_user)
		if [ -z "$user" ]; then
			zd_log "no regular user account found, so the service is left disabled."
			zd_set_user_help
			command -v systemctl >/dev/null 2>&1 && zd_systemd_running && systemctl daemon-reload >/dev/null 2>&1
			return 3
		fi
		fresh=1
	fi
	# a value the device would refuse: nothing at all is written, the
	# account setting included
	if [ -n "${ZD_OPTS:-}" ] && ! zd_opts_unreadable && ! zd_check_options "$user"; then
		zd_log "ZeroDesk is not started: it would run without the settings given to the installer. Fix the above, then install again."
		return 4
	fi
	if [ -n "$fresh" ]; then
		if ! zd_write_user "$user"; then
			zd_log "ERROR: cannot write $(zd_config_file); the service is left as it was"
			return 1
		fi
		zd_log "runs as '$user' (change it in $(zd_config_file))"
	fi
	if ! zd_apply_options "$user"; then
		zd_log "ZeroDesk is not started: it would run without the settings given to the installer. Fix the above, then install again."
		return 4
	fi
	# before the service starts, so the tunnel comes up with it
	if [ -n "$(zd_opt cloudflare_tunnel_token)" ] && ! zd_install_cloudflared; then
		zd_tunnel=failed
	fi
	zd_activate "$mode" "$user" "$fresh" || return $?
	# a new install that is running now: how to sign in (install.sh sets
	# ZD_SIGNIN=1 for upgrades too)
	if [ -n "$zd_started" ] && { [ "$mode" = install ] || [ -n "${ZD_SIGNIN:-}" ]; }; then
		zd_signin_message "$user"
	fi
	return 0
}

# zd_stop: before the files go away
zd_stop() {
	if command -v systemctl >/dev/null 2>&1 && [ "$(zd_init)" = systemd ]; then
		if zd_systemd_running; then
			systemctl disable --now "$ZD_UNIT" >/dev/null 2>&1
			# web-app backends ZeroDesk started in the user's session
			user=$(zd_configured_user)
			if [ -n "$user" ]; then
				systemctl --user -M "$user@" stop 'zerodesk-app-*.service' >/dev/null 2>&1
			fi
		else
			systemctl disable "$ZD_UNIT" >/dev/null 2>&1
		fi
	elif command -v rc-update >/dev/null 2>&1; then
		zd_openrc_running && rc-service zerodesk stop >/dev/null 2>&1
		rc-update del zerodesk >/dev/null 2>&1
	fi
	return 0
}

# zd_cleanup: after the files are gone. Removes only files written by these
# scripts; a drop-in directory that holds anything else stays.
zd_cleanup() {
	rm -f "$ZD_DROPIN" "$ZD_CONFD" "$ZD_NEEDRESTART" 2>/dev/null
	rmdir "$ZD_DROPIN_DIR" 2>/dev/null || true
	rm -f "$ZD_ROOT/var/log/zerodesk.log" 2>/dev/null
	if command -v systemctl >/dev/null 2>&1 && zd_systemd_running; then
		systemctl daemon-reload >/dev/null 2>&1
		systemctl reset-failed "$ZD_UNIT" >/dev/null 2>&1
	fi
	return 0
}

# zd_setup_report <mode>: zd_setup for a package script, which must succeed
zd_setup_report() {
	zd_setup "$1" && return 0
	zd_log "(zerodesk-linux itself is installed; only its service needs attention)"
	return 0
}

# zd_migrate_or_keep: zd_migrate_tarball for a script after the package's
# files are in place; 1 (and says so) when the tarball install is left as it
# is, so the caller leaves the services alone: the tarball's service file
# still wins over the package's, and enabling or (re)starting now would run
# the tarball's binary under the package's name.
zd_migrate_or_keep() {
	zd_migrate_tarball && return 0
	zd_log "ERROR: the zerodesk-linux package is installed, but its service is NOT set up: the tarball install above is still the one in use."
	zd_log "  Move or remove the file named above by hand, then reinstall the package."
	return 1
}

# zd_hook <packager-script> <args...>: the argument conventions of each format
#   deb:  postinst configure [old-version]; prerm remove|upgrade|...; postrm remove|purge|upgrade|...
#   rpm:  %post 1|2; %preun 0|1; %postun 0|1   (1 = installs left after the step)
#   apk:  pre-install, post-install, post-upgrade, pre-deinstall, post-deinstall
#   arch: post_install, post_upgrade, pre_remove, post_remove
# Returns 0, except pre-install (apk): 1 when the tarball's service file can
# be neither removed nor kept aside, which stops apk before it writes the
# package's /etc/init.d/zerodesk over it.
zd_hook() {
	h=$1; shift
	case "$h" in
		deb-postinst)
			[ "${1:-}" = configure ] || return 0
			zd_migrate_or_keep || return 0
			if [ -n "${2:-}" ]; then zd_setup_report upgrade; else zd_setup_report install; fi ;;
		deb-prerm)
			case "${1:-}" in remove|deconfigure) zd_stop ;; esac ;;
		deb-postrm)
			case "${1:-}" in remove|purge|abort-install) zd_cleanup ;; esac ;;
		rpm-post)
			zd_migrate_or_keep || return 0
			if [ "${1:-1}" -ge 2 ]; then zd_setup_report upgrade; else zd_setup_report install; fi ;;
		rpm-preun)
			[ "${1:-0}" -eq 0 ] && zd_stop ;;
		rpm-postun)
			[ "${1:-0}" -eq 0 ] && zd_cleanup ;;
		pre-install)
			zd_migrate_tarball && return 0
			zd_log "ERROR: zerodesk-linux is not installed: the tarball's service file could not be moved aside. Move or remove it by hand, then install again."
			return 1 ;;
		post-install) zd_migrate_or_keep || return 0; zd_setup_report install ;;
		post-upgrade) zd_setup_report upgrade ;;
		pre-remove) zd_stop ;;
		post-remove) zd_cleanup ;;
	esac
	return 0
}
