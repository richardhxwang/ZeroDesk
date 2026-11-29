#!/bin/sh
# Install ZeroDesk on a Linux machine without a package for it.
#
#   curl -fsSL https://github.com/richardhxwang/ZeroDesk/releases/download/v0.5.0-beta/install.sh | sudo sh -s -- [options]
#   curl -fsSL https://zerodesk.cc/install | sudo sh -s -- [options]   (a redirect to the line above)
#   sudo ./install.sh [options] [user]                                  (from an unpacked release tarball)
#
# Piped, it downloads the release tarball for this device's architecture
# from GitHub and runs the install.sh inside it.
#
# Options (all optional; a value can follow the flag or come after '='):
#   --user <account>                 the account ZeroDesk runs as (default: the
#                                    account that ran sudo, then one with a login
#                                    session, then the lowest regular uid)
#   --https zerodesk|off|domain|server   secure address mode (default zerodesk)
#   --domain <zone>                  with --https=domain: the zone on Cloudflare
#   --cloudflare-dns-token <token>   with --https=domain: token for that zone (DNS:Edit)
#   --cert-server <https url>        with --https=server: your own issuing service
#   --claim <code>                   claim code from zerodesk.cc's "Add a device"
#   --tailscale-authkey <key>        join your tailnet during the install
#   --cloudflare-tunnel-token <tok>  run your Cloudflare Tunnel
#   --no-firewall                    leave ufw / firewalld alone
#   --yes                            accepted for scripts; the installer never asks anything
# For zerodesk-firstboot.sh (and the piped bootstrap below):
#   --options-file <file>            the values as key=value lines instead of
#                                    the flags above; read once, at the start
#                                    (a file that cannot be read, or an empty
#                                    path: exit 2)
# A flag that takes a value and is given an empty one (--https= ) is refused
# with exit 2, never taken as left out.
#   --result-file <file>             also write the result there, without the
#                                    sign-in link and code: ZERODESK_STATUS,
#                                    ZERODESK_REACHABLE, ZERODESK_ERROR and
#                                    ZERODESK_STORED=<the option keys stored
#                                    for the account, e.g. claim https>
#   --start                          start the service also when ZeroDesk is
#                                    installed already (a run again after a
#                                    failure)
#
# Values are read from the command line once, moved into 0600 files of the
# ZeroDesk user, and never printed or logged. It never prompts, with or
# without a terminal.
#
# Exit status (also in ZERODESK_ERROR on the last lines):
#   0 running, sign-in printed           5 the service did not start
#   1 not run as root                    6 running, but the certificate was not
#   2 bad flags, or the account named      ready in time (an HTTP link is printed)
#     cannot be used                     7 running, but no sign-in link could be
#   3 no regular account to run as         made
#   4 download or install failed         8 the values given could not be stored
#                                          for the account; not started
#                                        9 running (sign-in printed), but
#                                          cloudflared, needed for
#                                          --cloudflare-tunnel-token, could not
#                                          be installed
# The last lines on stdout are always, in this order:
#   ZERODESK_STATUS=ok|error
#   ZERODESK_SIGNIN_URL=<one-time sign-in link, or empty>
#   ZERODESK_CODE=<XXXX-XXXX for zerodesk.cc, or empty>
#   ZERODESK_REACHABLE=yes|no|unknown
#   ZERODESK_ERROR=<empty, or one of: not_root bad_flags bad_user no_user
#                   download_failed package_installed service_failed cert_timeout
#                   signin_failed options_failed tunnel_failed>
# ZERODESK_STATUS=ok only with exit status 0, which needs the sign-in link.
set -e
ZD_RELEASES=${ZD_RELEASE_URL:-https://github.com/richardhxwang/ZeroDesk/releases/download/v0.5.0-beta}

# release_dir: the unpacked release this script is the install.sh of, or
# nothing when it was piped into a shell ($0 is then the shell, and the
# current folder, whatever is in it, is not a release)
release_dir() {
	case "$0" in */install.sh|install.sh) ;; *) return 0 ;; esac
	[ -f "$0" ] || return 0
	d=$(cd "$(dirname "$0")" 2>/dev/null && pwd) || return 0
	[ -f "$d/zerodesk" ] && [ -f "$d/hooks.sh" ] && echo "$d"
	return 0
}

# Only what this run created is removed at the end, never a path from the
# environment or the command line: these start empty.
own_opts="" work="" own_signin="" ext_opts="" ext_set="" nofw="" finished="" result="" start=""
unset ZD_SIGNIN_OUT ZD_OPTS zd_stored

# write_result <status> <error> <reachable>: the result for --result-file
# (zerodesk-firstboot.sh): what may go into a log, and the option keys
# stored so far (zd_stored, hooks.sh)
write_result() {
	[ -n "$result" ] || return 0
	( umask 077
	  printf 'ZERODESK_STATUS=%s\nZERODESK_REACHABLE=%s\nZERODESK_ERROR=%s\nZERODESK_STORED=%s\n' \
		"$1" "$3" "$2" "$(echo ${zd_stored:-})" > "$result" ) 2>/dev/null || echo "zerodesk: cannot write $result" >&2
	return 0
}

finish() { # finish <exit status> <error code>: the last lines (before hooks.sh's zd_outcome)
	finished=1
	if [ "$1" = 0 ]; then status=ok; else status=error; fi
	printf 'ZERODESK_STATUS=%s\nZERODESK_SIGNIN_URL=\nZERODESK_CODE=\nZERODESK_REACHABLE=unknown\nZERODESK_ERROR=%s\n' "$status" "$2"
	write_result "$status" "$2" unknown
	exit "$1"
}
die() { # die <status> <error code> <message>
	echo "zerodesk: $3" >&2
	finish "$1" "$2"
}

new_opts() {
	[ -n "$own_opts" ] && return 0
	own_opts=$(mktemp "${TMPDIR:-/tmp}/zerodesk-opts.XXXXXX") || die 4 download_failed "cannot create a temporary file"
	chmod 0600 "$own_opts" || die 4 download_failed "cannot create a temporary file"
}
setopt() { new_opts; printf '%s=%s\n' "$1" "$2" >> "$own_opts" || die 4 download_failed "cannot write a temporary file"; }
cleanup() {
	rc=$?
	[ -n "$own_opts" ] && rm -f "$own_opts"
	[ -n "$work" ] && rm -rf "$work"
	[ -n "$own_signin" ] && rm -f "$own_signin"
	# a step that stopped the script (set -e, a signal) still ends with the lines
	if [ -z "$finished" ]; then
		finished=1
		[ "$rc" = 0 ] && rc=4
		echo "zerodesk: the install stopped (status $rc)" >&2
		printf 'ZERODESK_STATUS=error\nZERODESK_SIGNIN_URL=\nZERODESK_CODE=\nZERODESK_REACHABLE=unknown\nZERODESK_ERROR=download_failed\n'
		write_result error download_failed unknown
		exit 4
	fi
	return 0
}
trap cleanup EXIT
trap 'exit 4' HUP INT TERM

while [ $# -gt 0 ]; do
	a=$1; shift
	case "$a" in
		--*=*) k=${a%%=*}; v=${a#*=} ;;
		--yes|-y|--no-firewall|--start|--help|-h) k=$a; v="" ;;
		--claim|--tailscale-authkey|--cloudflare-tunnel-token|--https|--domain|--cloudflare-dns-token|--cert-server|--user|--options-file|--result-file)
			k=$a
			[ $# -gt 0 ] || die 2 bad_flags "$k needs a value"
			v=$1; shift ;;
		-*) die 2 bad_flags "unknown option $a" ;;
		*) k=--user; v=$a ;; # sudo ./install.sh [options] [user]
	esac
	# a flag that takes a value was given one: an empty one (--https="$mode"
	# with nothing in $mode) is a mistake, never the same as leaving the flag
	# out (that would install with the defaults)
	case "$k" in
		--claim|--tailscale-authkey|--cloudflare-tunnel-token|--https|--domain|--cloudflare-dns-token|--cert-server|--user|--options-file|--result-file)
			[ -n "$v" ] || die 2 bad_flags "$k was given an empty value" ;;
	esac
	case "$k" in
		--claim) setopt claim "$v" ;;
		--tailscale-authkey) setopt tailscale_authkey "$v" ;;
		--cloudflare-tunnel-token) setopt cloudflare_tunnel_token "$v" ;;
		--https) setopt https "$v" ;;
		--domain) setopt domain "$v" ;;
		--cloudflare-dns-token) setopt cloudflare_dns_token "$v" ;;
		--cert-server) setopt cert_server "$v" ;;
		--user) ZERODESK_USER=$v ;;
		--options-file) ext_opts=$v ext_set=1 ;; # from the piped bootstrap below (or zerodesk-firstboot.sh)
		--result-file) result=$v ;;
		--start) start=1 ;;
		--no-firewall) nofw=1 ;;
		--yes|-y) ;;
		--help|-h)
			finished=1
			if [ -n "$(release_dir)" ]; then
				sed -n '/^set -e$/q; 2,$p' "$0" | sed 's/^# \{0,1\}//'
			else # piped: $0 is the shell, so the header above cannot be read
				echo "Options: --https zerodesk|off|domain|server  --domain <zone>  --cloudflare-dns-token <token>"
				echo "         --cert-server <https url>  --claim <code>  --tailscale-authkey <key>"
				echo "         --cloudflare-tunnel-token <token>  --user <account>  --no-firewall  --yes"
				echo "Details: https://zerodesk.cc/install/agent.md"
			fi
			exit 0 ;;
		*) die 2 bad_flags "unknown option $k" ;;
	esac
done
set -- # the values live only in the 0600 file from here on
if [ -n "$ext_set" ] && [ -n "$own_opts" ]; then
	die 2 bad_flags "--options-file cannot be combined with other values"
fi

# (ZD_ASSUME_ROOT only exists for packaging/linux/tests/hooks_test.sh)
[ "$(id -u)" = 0 ] || [ -n "${ZD_ASSUME_ROOT:-}" ] || die 1 not_root "run it as root (sudo)"

# the caller's options file, read once into a private copy of this run's:
# one that cannot be read in full stops the install here (it never goes on
# with the defaults, an https=off in it ignored)
if [ -n "$ext_set" ]; then
	new_opts
	{ [ -f "$ext_opts" ] && cat "$ext_opts" > "$own_opts"; } 2>/dev/null ||
		die 2 bad_flags "the options file given with --options-file cannot be read"
fi
opts=$own_opts

here=$(release_dir)
if [ -z "$here" ]; then
	# piped: fetch the release for this device and run its installer
	case "$(uname -m)" in
		x86_64|amd64) arch=amd64 ;;
		aarch64|arm64) arch=arm64 ;;
		*) die 4 download_failed "there is no ZeroDesk build for $(uname -m)" ;;
	esac
	work=$(mktemp -d "${TMPDIR:-/tmp}/zerodesk-install.XXXXXX") || die 4 download_failed "cannot create a temporary folder"
	url=$ZD_RELEASES/zerodesk-linux-$arch.tar.gz
	echo "zerodesk: downloading $url" >&2
	if command -v curl >/dev/null 2>&1; then
		curl -fsSL --retry 3 -o "$work/zerodesk.tar.gz" "$url" || die 4 download_failed "download failed: $url"
	elif command -v wget >/dev/null 2>&1; then
		wget -q -O "$work/zerodesk.tar.gz" "$url" || die 4 download_failed "download failed: $url"
	else
		die 4 download_failed "needs curl or wget"
	fi
	tar -xzf "$work/zerodesk.tar.gz" -C "$work" || die 4 download_failed "the download is not a ZeroDesk release"
	inner=$(ls -d "$work"/zerodesk-linux-*/ 2>/dev/null | head -n 1)
	[ -n "$inner" ] && [ -f "$inner/install.sh" ] && [ -f "$inner/zerodesk" ] || die 4 download_failed "the download is not a ZeroDesk release"
	[ -n "$opts" ] || { new_opts; opts=$own_opts; }
	set +e
	sh "$inner/install.sh" --options-file "$opts" ${result:+--result-file "$result"} ${ZERODESK_USER:+--user "$ZERODESK_USER"} ${nofw:+--no-firewall} ${start:+--start}
	rc=$?
	finished=1
	exit "$rc" # its last lines are the ZERODESK_* lines
fi

ZD_BIN=/usr/local/bin/zerodesk
. "$here/hooks.sh"
[ -n "$opts" ] && ZD_OPTS=$opts && export ZD_OPTS
zd_validate_options || die 2 bad_flags "see above"

if [ -e /usr/bin/zerodesk ]; then
	die 4 package_installed "the zerodesk-linux package is installed (/usr/bin/zerodesk); upgrade the package instead"
fi

if command -v systemctl >/dev/null 2>&1 && { [ -d /run/systemd/system ] || [ -x /usr/lib/systemd/systemd ] || [ -x /lib/systemd/systemd ]; }; then
	ZD_INIT=systemd
elif [ -x /sbin/openrc-run ] || command -v openrc-run >/dev/null 2>&1; then
	ZD_INIT=openrc
else
	die 5 service_failed "neither systemd nor OpenRC found; run it by hand as the user: $here/zerodesk -platform generic -also="
fi
mode=install
[ -x "$ZD_BIN" ] && [ -z "$start" ] && mode=upgrade

# a new binary next to the old one, then renamed over it: a running ZeroDesk
# keeps its old file until it restarts
{
	install -d /usr/local/bin /usr/local/lib/zerodesk &&
	install -m 0755 "$here/zerodesk" "$ZD_BIN.new" &&
	mv -f "$ZD_BIN.new" "$ZD_BIN" &&
	install -m 0644 "$here/hooks.sh" /usr/local/lib/zerodesk/hooks.sh &&
	install -m 0755 "$here/uninstall.sh" /usr/local/lib/zerodesk/uninstall.sh
} || die 4 download_failed "could not install the files"

# the service file, and a copy of it as written: a package that replaces
# this install deletes the file only while it is unchanged (zd_migrate_tarball)
if [ "$ZD_INIT" = systemd ]; then
	{
		echo "# $ZD_TAR_MARK; a zerodesk-linux package replaces it"
		sed -e "s#/usr/bin/zerodesk#$ZD_BIN#" \
			-e 's#^Documentation=.*#Documentation=https://github.com/richardhxwang/ZeroDesk#' \
			"$here/zerodesk.service"
	} > "$ZD_TAR_UNIT" && chmod 0644 "$ZD_TAR_UNIT" && cp "$ZD_TAR_UNIT" "$ZD_TAR_COPY" ||
		die 4 download_failed "could not write $ZD_TAR_UNIT"
else
	{
		head -n 1 "$here/zerodesk.openrc"
		echo "# $ZD_TAR_MARK; a zerodesk-linux package replaces it"
		tail -n +2 "$here/zerodesk.openrc" | sed -e "s#^command=/usr/bin/zerodesk#command=$ZD_BIN#"
	} > "$ZD_TAR_INITD" && chmod 0755 "$ZD_TAR_INITD" && cp "$ZD_TAR_INITD" "$ZD_TAR_COPY" ||
		die 4 download_failed "could not write $ZD_TAR_INITD"
fi

# before the service starts, so the issuing service's reachability check
# sees the port open
[ -n "$nofw" ] || zd_open_port

ZD_SIGNIN=1 ZD_CERT_WAIT=${ZD_CERT_WAIT:-90s}
own_signin=$(mktemp "${TMPDIR:-/tmp}/zerodesk-signin.XXXXXX") || die 4 download_failed "cannot create a temporary file"
ZD_SIGNIN_OUT=$own_signin
export ZD_SIGNIN ZD_CERT_WAIT ZD_SIGNIN_OUT
rc=0
set +e
zd_setup "$mode"
rc=$?
set -e
case "$rc" in
	0) echo "installed $ZD_BIN $("$ZD_BIN" -version 2>/dev/null); remove with: sudo /usr/local/lib/zerodesk/uninstall.sh" ;;
	2|3) echo "installed $ZD_BIN, but ZeroDesk is not running (see above)" >&2 ;;
	*) echo "installed $ZD_BIN, but ZeroDesk is not running (see above); remove with: sudo /usr/local/lib/zerodesk/uninstall.sh" >&2 ;;
esac
set +e
finished=1
lines=$(zd_outcome "$rc" "$ZD_SIGNIN_OUT")
rc=$?
printf '%s\n' "$lines"
line() { printf '%s\n' "$lines" | sed -n "s/^$1=//p"; }
write_result "$(line ZERODESK_STATUS)" "$(line ZERODESK_ERROR)" "$(line ZERODESK_REACHABLE)"
exit $rc
