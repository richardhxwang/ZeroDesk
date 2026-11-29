#!/bin/sh
# Shell tests for packaging/linux/hooks.sh with stubbed systemctl,
# systemd-run, rc-service and friends in a scratch root (ZD_ROOT).
# Usage: sh packaging/linux/tests/hooks_test.sh
# Runs under dash, bash and busybox ash. The last test (the restart waits for
# a held dpkg lock) runs only as root on Linux and is skipped elsewhere.
here=$(cd "$(dirname "$0")" && pwd)
hooks=$here/../hooks.sh
pass=0; fail=0
tmp=$(mktemp -d "${TMPDIR:-/tmp}/zd-hooks-test.XXXXXX")
trap 'rm -rf "$tmp"' EXIT

ok() { pass=$((pass + 1)); echo "ok   - $1"; }
bad() { fail=$((fail + 1)); echo "FAIL - $1"; [ -n "${2:-}" ] && printf '%s\n' "$2" | sed 's/^/       /'; }
check() { # check <name> <shell test...>
	n=$1; shift
	if "$@"; then ok "$n"; else bad "$n" "$(cat "$R/out" 2>/dev/null; echo '-- calls:'; cat "$R/calls" 2>/dev/null)"; fi
}
has() { grep -q -- "$2" "$1" 2>/dev/null; }
hasnt() { ! grep -q -- "$2" "$1" 2>/dev/null; }

# stub commands: each logs "name args" to $R/calls; behaviour from STUB_* vars
stubs=$tmp/bin
mkdir -p "$stubs"
for c in systemctl systemd-run rc-service rc-update loginctl hostname sleep pidof setsid logger; do
	cat > "$stubs/$c" <<'EOF'
#!/bin/sh
name=$(basename "$0")
echo "$name $*" >> "$R/calls"
state=$R/state
case "$name" in
systemctl)
	case "$1" in
		is-enabled) echo "${STUB_ENABLED:-enabled}"; exit 0 ;;
		is-active) s=$(cat "$state" 2>/dev/null || echo inactive); echo "$s"; [ "$s" = active ]; exit $? ;;
		enable) [ -z "$STUB_ENABLE_FAIL" ] || { echo "Failed to enable unit: $STUB_ENABLE_FAIL" >&2; exit 1; } ;;
		start) [ -z "$STUB_START_FAIL" ] || { echo "Job failed: $STUB_START_FAIL" >&2; exit 1; }
			[ -n "$STUB_DIES" ] || echo active > "$state" ;;
		disable) echo inactive > "$state" ;;
	esac; exit 0 ;;
systemd-run) [ -z "$STUB_RUN_FAIL" ] || exit 1; exit 0 ;;
rc-service)
	case "$*" in
		*status*) [ "$(cat "$state" 2>/dev/null)" = active ]; exit $? ;;
		*start*) [ -n "$STUB_DIES" ] || echo active > "$state"; exit 0 ;;
		*stop*) echo inactive > "$state"; exit 0 ;;
	esac ;;
hostname) echo testhost ;;
pidof) [ "$(cat "$state" 2>/dev/null)" = active ] || exit 1
	if [ -n "$STUB_FLAP" ]; then n=$(cat "$R/flap" 2>/dev/null || echo 100); echo $((n + 1)) > "$R/flap"; echo "$n"; else echo 4242; fi ;;
setsid) exit 0 ;;
esac
exit 0
EOF
	chmod +x "$stubs/$c"
done

# fresh scratch root: alice (1000) and bob (1001) are regular, daemon is a
# system account, nolog cannot log in, ghost has no home
newroot() {
	R=$tmp/r$((pass + fail))
	rm -rf "$R"; mkdir -p "$R/etc" "$R/run/systemd/system" "$R/home/alice" "$R/home/bob" "$R/home/nolog"
	cat > "$R/etc/passwd" <<'EOF'
root:x:0:0:root:/root:/bin/sh
daemon:x:1:1:daemon:/usr/sbin:/bin/sh
alice:x:1000:1000::/home/alice:/bin/bash
bob:x:1001:1001::/home/bob:/bin/bash
nolog:x:1002:1002::/home/nolog:/usr/sbin/nologin
ghost:x:1003:1003::/home/ghost:/bin/bash
EOF
	: > "$R/calls"
	export R
}
# run <shell code>: in a subshell with the stubs and hooks.sh loaded
run() {
	( PATH=$stubs:$PATH ZD_ROOT=$R; export ZD_ROOT
	  . "$hooks"
	  eval "$1"
	  echo "rc=$?" ) > "$R/out" 2>&1
}
rc_is() { grep -q "^rc=$1\$" "$R/out"; }

# --- 12: an explicit account that cannot be used stops the configuration
for case in "nobody-here:there is no account" "daemon:uid 1" "nolog:cannot log in" "ghost:does not exist"; do
	u=${case%%:*}; why=${case#*:}
	newroot
	run "export ZD_INIT=systemd ZERODESK_USER=$u; zd_setup install"
	check "ZERODESK_USER=$u: refused with reason '$why', rc 2" eval 'rc_is 2 && has "$R/out" "$why"'
	check "ZERODESK_USER=$u: no other account configured, service disabled, not started" \
		eval '[ ! -e "$R/etc/systemd/system/zerodesk.service.d/user.conf" ] && has "$R/calls" "systemctl disable" && hasnt "$R/calls" "systemctl enable" && hasnt "$R/calls" "systemctl start"'
done
for u in nobody-here daemon; do
	newroot
	mkdir -p "$R/etc/systemd/system/zerodesk.service.d"
	printf '[Service]\nUser=%s\n' "$u" > "$R/etc/systemd/system/zerodesk.service.d/user.conf"
	run "export ZD_INIT=systemd; zd_setup upgrade"
	check "user.conf names '$u': refused, file untouched, disabled, no fallback" \
		eval 'rc_is 2 && has "$R/out" "cannot be used" && has "$R/etc/systemd/system/zerodesk.service.d/user.conf" "User=$u" && has "$R/calls" "systemctl disable" && hasnt "$R/calls" "systemctl start" && hasnt "$R/calls" "systemd-run"'
done
newroot
mkdir -p "$R/etc/conf.d"; printf 'ZERODESK_USER="nobody-here"\n' > "$R/etc/conf.d/zerodesk"
rm -rf "$R/run/systemd"; mkdir -p "$R/run/openrc"; : > "$R/run/openrc/softlevel"
run "export ZD_INIT=openrc; zd_setup install"
check "conf.d names a missing account (Alpine, set before install): refused, no fallback" \
	eval 'rc_is 2 && has "$R/etc/conf.d/zerodesk" nobody-here && hasnt "$R/calls" "rc-service zerodesk start" && has "$R/calls" "rc-update del"'
newroot
run "export ZD_INIT=systemd ZERODESK_USER=bob; zd_setup install"
check "ZERODESK_USER=bob (valid) is used" eval 'rc_is 0 && has "$R/etc/systemd/system/zerodesk.service.d/user.conf" "User=bob"'
newroot
run "export ZD_INIT=systemd; zd_setup install"
check "no ZERODESK_USER: lowest regular uid (alice)" eval 'has "$R/etc/systemd/system/zerodesk.service.d/user.conf" "User=alice"'
newroot
run "export ZD_INIT=systemd SUDO_USER=bob; zd_setup install"
check "no ZERODESK_USER: the sudo user (bob)" eval 'has "$R/etc/systemd/system/zerodesk.service.d/user.conf" "User=bob"'

# --- 15: start failures are reported, no URL, non-zero
newroot
run "export ZD_INIT=systemd STUB_ENABLED=masked; zd_setup install"
check "masked unit: rc 1, reported, no URL" eval 'rc_is 1 && has "$R/out" "masked" && has "$R/out" "NOT running" && hasnt "$R/out" "open http"'
newroot
run "export ZD_INIT=systemd STUB_ENABLE_FAIL=nope; zd_setup install"
check "enable fails: rc 1, reported" eval 'rc_is 1 && has "$R/out" "cannot enable it" && hasnt "$R/out" "open http"'
newroot
run "export ZD_INIT=systemd STUB_START_FAIL=boom; zd_setup install"
check "start fails: rc 1, reported" eval 'rc_is 1 && has "$R/out" "Job failed: boom" && hasnt "$R/out" "open http"'
newroot
run "export ZD_INIT=systemd STUB_DIES=1; zd_setup install"
check "starts then dies: rc 1, reported" eval 'rc_is 1 && has "$R/out" "stopped right after starting"'
newroot
run "export ZD_INIT=systemd; zd_setup install"
check "normal install: started, rc 0, URL shown" eval 'rc_is 0 && has "$R/calls" "systemctl start zerodesk.service" && has "$R/out" "open http://zerodesk.local:8686" && has "$R/out" "name: http://testhost:8686"'
newroot
run "export ZD_INIT=systemd STUB_ENABLED=masked; zd_hook deb-postinst configure"
check "package script still exits 0 when the service fails" eval 'rc_is 0 && has "$R/out" "only its service needs attention"'

# --- 13: upgrade restarts later, never at once
newroot
echo active > "$R/state"
run "export ZD_INIT=systemd ZERODESK_USER=alice; zd_setup install >/dev/null 2>&1; : > \$R/calls; zd_setup upgrade"
check "upgrade while running: restart scheduled with systemd-run, not done now" \
	eval 'rc_is 0 && has "$R/calls" "systemd-run" && hasnt "$R/calls" "systemctl restart" && hasnt "$R/calls" "try-restart" && ls "$R"/run/zerodesk-restart-*.sh >/dev/null 2>&1'
newroot
echo active > "$R/state"
run "export ZD_INIT=systemd ZERODESK_USER=alice; zd_setup install >/dev/null 2>&1; : > \$R/calls; export STUB_RUN_FAIL=1; zd_setup upgrade"
check "scheduling fails: no immediate restart, rc 1, told how" \
	eval 'rc_is 1 && hasnt "$R/calls" "systemctl try-restart" && hasnt "$R/calls" "systemctl restart" && has "$R/out" "could not schedule" && ! ls "$R"/run/zerodesk-restart-*.sh >/dev/null 2>&1'
newroot
run "export ZD_INIT=systemd ZERODESK_USER=alice; zd_setup install >/dev/null 2>&1; systemctl disable zerodesk; : > \$R/calls; zd_setup upgrade"
check "upgrade while stopped: left stopped" eval 'rc_is 0 && hasnt "$R/calls" "systemctl start" && hasnt "$R/calls" "systemd-run"'
newroot
run "zd_restart_script \$R/s.sh && cat \$R/s.sh"
check "restart script has no forced restart after its timeout" \
	eval 'has "$R/out" "not restarting" && has "$R/out" "while busy" && hasnt "$R/out" "seq 60"'

# --- 16: offline (chroot, image build) installs
newroot
rm -rf "$R/run/systemd"
run "export ZD_INIT=systemd; zd_setup install"
check "chroot, systemd package: drop-in written, not conf.d" \
	eval 'has "$R/etc/systemd/system/zerodesk.service.d/user.conf" "User=alice" && [ ! -e "$R/etc/conf.d/zerodesk" ]'
check "chroot, systemd package: enabled for boot, not started, rc 0" \
	eval 'rc_is 0 && has "$R/calls" "systemctl enable" && hasnt "$R/calls" "systemctl start" && has "$R/out" "start at boot"'
newroot
mkdir -p "$R/etc/conf.d"
printf 'ZERODESK_USER="bob"\n' > "$R/etc/conf.d/zerodesk"
run "export ZD_INIT=systemd; zd_setup install"
check "systemd package ignores a stale OpenRC conf.d" eval 'has "$R/etc/systemd/system/zerodesk.service.d/user.conf" "User=alice"'
newroot
rm -rf "$R/run/systemd"
run "export ZD_INIT=openrc; zd_setup install"
check "chroot, OpenRC package: conf.d written, no drop-in, added to runlevel, not started" \
	eval 'has "$R/etc/conf.d/zerodesk" "ZERODESK_USER=\"alice\"" && [ ! -e "$R/etc/systemd/system/zerodesk.service.d" ] && has "$R/calls" "rc-update add zerodesk default" && hasnt "$R/calls" "rc-service zerodesk start" && rc_is 0'
newroot
rm -rf "$R/run/systemd"; mkdir -p "$R/run/openrc"; : > "$R/run/openrc/softlevel"
run "export ZD_INIT=openrc; zd_setup install"
check "OpenRC running: started and checked" eval 'rc_is 0 && has "$R/calls" "rc-service zerodesk start" && has "$R/out" "open http"'
newroot
rm -rf "$R/run/systemd"; mkdir -p "$R/run/openrc"; : > "$R/run/openrc/softlevel"
run "export ZD_INIT=openrc STUB_FLAP=1; zd_setup install"
check "OpenRC: 'started' but the process keeps respawning: rc 1, reported" eval 'rc_is 1 && has "$R/out" "NOT running" && hasnt "$R/out" "open http"'
newroot
run "export ZD_INIT=systemd STUB_FLAP=1; zd_setup install"
check "systemd: active but the process keeps restarting: rc 1, reported" eval 'rc_is 1 && has "$R/out" "NOT running"'

# --- 14: a package replaces a tarball install
newroot
mkdir -p "$R/etc/systemd/system/multi-user.target.wants" "$R/etc/systemd/system/zerodesk.service.d" "$R/usr/local/bin" "$R/usr/local/lib/zerodesk"
printf '# installed by the ZeroDesk tarball (install.sh); a zerodesk-linux package replaces it\n[Service]\nExecStart=/usr/local/bin/zerodesk -platform generic\n' > "$R/etc/systemd/system/zerodesk.service"
ln -s /etc/systemd/system/zerodesk.service "$R/etc/systemd/system/multi-user.target.wants/zerodesk.service"
printf '[Service]\nUser=bob\n' > "$R/etc/systemd/system/zerodesk.service.d/user.conf"
printf '[Service]\nEnvironment=FOO=1\n' > "$R/etc/systemd/system/zerodesk.service.d/admin.conf"
: > "$R/usr/local/bin/zerodesk"; : > "$R/usr/local/lib/zerodesk/hooks.sh"; : > "$R/usr/local/lib/zerodesk/uninstall.sh"
echo active > "$R/state"
run "export ZD_INIT=systemd; zd_hook deb-postinst configure"
check "migration: tarball unit, its enable link, binary and lib removed" \
	eval '[ ! -e "$R/etc/systemd/system/zerodesk.service" ] && [ ! -L "$R/etc/systemd/system/multi-user.target.wants/zerodesk.service" ] && [ ! -e "$R/usr/local/bin/zerodesk" ] && [ ! -d "$R/usr/local/lib/zerodesk" ]'
check "migration: admin drop-in and account kept, package unit enabled, restart deferred" \
	eval 'has "$R/etc/systemd/system/zerodesk.service.d/admin.conf" FOO && has "$R/etc/systemd/system/zerodesk.service.d/user.conf" "User=bob" && has "$R/calls" "systemctl enable" && has "$R/calls" "systemd-run" && hasnt "$R/calls" "systemctl start"'
newroot
mkdir -p "$R/usr/local/bin"; echo mine > "$R/usr/local/bin/zerodesk"
run "export ZD_INIT=systemd; zd_migrate_tarball"
check "migration leaves a /usr/local/bin/zerodesk that is not the tarball's" eval 'has "$R/usr/local/bin/zerodesk" mine'

# --- 17: cleanup never aborts and removes only its own files
newroot
run "set -e; zd_cleanup; echo reached"
check "cleanup under set -e without a drop-in directory" eval 'has "$R/out" reached'
newroot
mkdir -p "$R/etc/systemd/system/zerodesk.service.d"
: > "$R/etc/systemd/system/zerodesk.service.d/user.conf"; : > "$R/etc/systemd/system/zerodesk.service.d/admin.conf"
run "set -e; zd_cleanup; echo reached"
check "cleanup under set -e with an admin drop-in: user.conf gone, admin.conf kept" \
	eval 'has "$R/out" reached && [ ! -e "$R/etc/systemd/system/zerodesk.service.d/user.conf" ] && [ -e "$R/etc/systemd/system/zerodesk.service.d/admin.conf" ]'

# --- 13 (live): the generated restart script waits for a held dpkg lock
if [ "$(id -u)" = 0 ] && [ -d /proc/self/fd ] && [ -d /var/lib/dpkg ]; then
	R=$tmp/live; mkdir -p "$R/bin"; export R
	printf '#!/bin/sh\necho "$(date +%%s) systemctl $*" >> "$R/calls"\n' > "$R/bin/systemctl"; chmod +x "$R/bin/systemctl"
	( . "$hooks"; zd_restart_script "$R/s.sh" )
	touch /var/lib/dpkg/lock
	sh -c 'exec 9</var/lib/dpkg/lock; sleep 5' &
	holder=$!
	t0=$(date +%s)
	PATH=$R/bin:$PATH sh "$R/s.sh" systemd >/dev/null 2>&1
	wait "$holder" 2>/dev/null
	t=$(awk '/try-restart/ { print $1; exit }' "$R/calls")
	if [ -n "$t" ] && [ $((t - t0)) -ge 4 ] && [ ! -e "$R/s.sh" ]; then ok "restart script waited $((t - t0))s for the dpkg lock, then restarted"
	else bad "restart script did not wait for the dpkg lock" "$(cat "$R/calls")"; fi
else
	echo "skip - restart script against a held dpkg lock (needs root on a dpkg system)"
fi

echo "$pass passed, $fail failed"
[ "$fail" = 0 ]
