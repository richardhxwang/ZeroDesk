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
for c in systemctl systemd-run rc-service rc-update loginctl hostname sleep pidof setsid logger ufw firewall-cmd runuser su; do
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
		show) # MainPID: the service's process; STUB_FLAP: a new one each time
			if [ "$(cat "$state" 2>/dev/null)" != active ]; then echo MainPID=0
			elif [ -n "$STUB_FLAP" ]; then n=$(cat "$R/flap" 2>/dev/null || echo 100); echo $((n + 1)) > "$R/flap"; echo "MainPID=$n"
			else echo MainPID=4242; fi ;;
	esac; exit 0 ;;
systemd-run) [ -z "$STUB_RUN_FAIL" ] || exit 1; exit 0 ;;
rc-service)
	case "$*" in
		*status*) [ "$(cat "$state" 2>/dev/null)" = active ]; exit $? ;;
		*start*) [ -n "$STUB_DIES" ] || { echo active > "$state"; mkdir -p "$R/run/openrc/options/zerodesk"; echo 4242 > "$R/run/openrc/options/zerodesk/child_pid"; }; exit 0 ;;
		*stop*) echo inactive > "$state"; exit 0 ;;
	esac ;;
hostname) echo testhost ;;
pidof) echo 4242 ;; # not to be asked: any account can run a program called zerodesk
sleep) # OpenRC's supervise-daemon respawning: a new child each second
	if [ -n "$STUB_FLAP" ] && [ -f "$R/run/openrc/options/zerodesk/child_pid" ]; then
		n=$(cat "$R/run/openrc/options/zerodesk/child_pid"); echo $((n + 1)) > "$R/run/openrc/options/zerodesk/child_pid"
	fi ;;
setsid) exit 0 ;;
ufw) [ "$1" = status ] && { if [ -n "$STUB_UFW" ]; then echo "Status: active"; else echo "Status: inactive"; fi; }; exit 0 ;;
firewall-cmd) [ "$1" = --state ] && { [ -n "$STUB_FIREWALLD" ] && echo running || echo "not running"; }; exit 0 ;;
runuser|su)
	case "$*" in *-signin-code*) ;; *)
		# anything else runs, as this user: runuser -u <user> -- <command>;
		# su -s <shell> <user> -c <script> <args>
		[ -z "$STUB_AS_USER_FAIL" ] || exit 1
		if [ "$name" = runuser ]; then shift 3; exec "$@"; fi
		# su sets HOME to the account's (never the caller's: the tests must
		# not write into the HOME of whoever runs them)
		HOME=$R$(awk -F: -v u="$3" '$1 == u { print $6 }' "$R/etc/passwd"); export HOME
		sh=$2; shift 3; exec "$sh" "$@" ;;
	esac
	[ -z "$STUB_SIGNIN_MODE" ] || ls -l "$R"/run/zerodesk-signin.* 2>/dev/null | cut -c1-10 > "$R/signin-mode"
	if [ -n "$STUB_SIGNIN_NOLINK" ]; then
		echo "zerodesk: sign-in link: no space left on device" >&2
		printf 'ZERODESK_SIGNIN_URL=\nZERODESK_CODE=\nZERODESK_REACHABLE=unknown\nZERODESK_HTTPS=not_ready\n'
		exit 1
	elif [ -n "$STUB_SIGNIN_NOTREADY" ]; then
		echo "HTTPS is not ready yet."
		echo "Open this one-time sign-in link (10 minutes, works once): http://192.168.1.5:8686/q/abcdefghijklmnopqrstuvwx"
		printf 'ZERODESK_SIGNIN_URL=http://192.168.1.5:8686/q/abcdefghijklmnopqrstuvwx\nZERODESK_CODE=\nZERODESK_REACHABLE=unknown\nZERODESK_HTTPS=not_ready\n'
	else
		echo "Open zerodesk.cc and enter ABCD-EFGH"
		echo "Or open this one-time sign-in link (10 minutes, works once): https://192-168-1-5.abcdefghijkl.zerodesk.cc:8686/q/abcdefghijklmnopqrstuvwx"
		printf 'ZERODESK_SIGNIN_URL=https://192-168-1-5.abcdefghijkl.zerodesk.cc:8686/q/abcdefghijklmnopqrstuvwx\nZERODESK_CODE=ABCD-EFGH\nZERODESK_REACHABLE=yes\nZERODESK_HTTPS=ready\n'
	fi
	exit 0 ;;
esac
exit 0
EOF
	chmod +x "$stubs/$c"
done
# the agent (ZD_BIN in run): `zerodesk -https <mode> [-domain d
# -cloudflare-dns-token - | -cert-server u]` as the agent saves it (the DNS
# token read from standard input, into $R/agent-stdin too); STUB_HTTPS_RC
# makes it fail, STUB_HTTPS_NOFILES saves nothing. `zerodesk -claim` writes
# claim.json from standard input (into $R/claim-stdin too; STUB_CLAIM_RC: it
# fails). `zerodesk -check-token <kind>` writes "<kind> <value>" to
# $R/check-stdin and refuses the kinds in STUB_REFUSE (STUB_CHECK_RC: any
# other status). The real agent's answers are checked with ZD_TEST_AGENT.
cat > "$stubs/zerodesk" <<'EOF'
#!/bin/sh
echo "zerodesk $*" >> "$R/calls"
case "$1" in
	-claim)
		c=$(cat); printf '%s\n' "$c" >> "$R/claim-stdin"
		[ -z "$STUB_CLAIM_RC" ] || { echo "zerodesk: claim.lock: no locks available" >&2; exit "$STUB_CLAIM_RC"; }
		d=$HOME/.config/zerodesk/https
		mkdir -p "$d" 2>/dev/null && [ -d "$d" ] || { echo "zerodesk: mkdir $d: not a directory" >&2; exit 1; }
		printf '{"code":"%s","created":"%s"}\n' "$(printf '%s' "$c" | tr -d ' -' | tr a-z A-Z)" "$(date -u +%Y-%m-%dT%H:%M:%SZ)" > "$d/claim.json"
		chmod 0600 "$d/claim.json"; exit 0 ;;
	-check-token)
		v=$(cat); printf '%s %s\n' "$2" "$v" >> "$R/check-stdin"
		case " ${STUB_REFUSE:-} " in *" $2 "*) exit 1 ;; esac
		exit "${STUB_CHECK_RC:-0}" ;;
esac
[ "$1" = -https ] || exit 0
mode=$2; shift 2
dom="" tok="" srv=""
while [ $# -gt 0 ]; do
	case "$1" in
		-domain) dom=$2 ;; -cloudflare-dns-token) tok=$2 ;; -cert-server) srv=$2 ;; *) exit 2 ;;
	esac
	shift 2
done
[ "$tok" = - ] && { tok=$(cat); printf '%s\n' "$tok" > "$R/agent-stdin"; }
[ -z "$STUB_HTTPS_RC" ] || { echo "zerodesk: cannot save the settings" >&2; exit "$STUB_HTTPS_RC"; }
[ -z "$STUB_HTTPS_NOFILES" ] || exit 0
d=$HOME/.config/zerodesk/https
mkdir -p "$d" 2>/dev/null && [ -d "$d" ] || { echo "zerodesk: mkdir $d: not a directory" >&2; exit 1; }
case "$mode" in
	domain) printf '%s\n' "$tok" > "$d/cloudflare-token"; printf '{"mode":"domain","domain":"%s"}\n' "$dom" > "$d/settings.json" ;;
	server) printf '{"mode":"server","server":"%s"}\n' "$srv" > "$d/settings.json" ;;
	*) printf '{"mode":"%s"}\n' "$mode" > "$d/settings.json" ;;
esac
echo "The running ZeroDesk service did not confirm the change (it may not be running); this command switched it itself."
exit 0
EOF
chmod +x "$stubs/zerodesk"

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
	( PATH=$stubs:$PATH ZD_ROOT=$R ZD_BIN=$stubs/zerodesk; export ZD_ROOT ZD_BIN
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
# the report after the restart: the service manager's PID, nothing executed
# (pidof would find another account's "zerodesk" first here)
for main in 777 4242; do
	newroot
	mkdir -p "$R/sb"
	printf '#!/bin/sh\ntouch "$R/pwned"\n' > "$R/evil"; chmod +x "$R/evil"
	printf '#!/bin/sh\necho "systemctl $*" >> "$R/calls"\n[ "$1" = show ] && echo MainPID=%s\nexit 0\n' "$main" > "$R/sb/systemctl"
	printf '#!/bin/sh\necho 4242\n' > "$R/sb/pidof"
	printf '#!/bin/sh\ncase "$1" in /proc/4242/exe) echo "$R/evil" ;; /proc/777/exe) echo /usr/bin/zerodesk ;; *) exit 1 ;; esac\n' > "$R/sb/readlink"
	printf '#!/bin/sh\nexit 1\n' > "$R/sb/pgrep"
	printf '#!/bin/sh\nexit 0\n' > "$R/sb/sleep"
	chmod +x "$R"/sb/*
	( . "$hooks"; zd_restart_script "$R/s.sh" )
	PATH=$R/sb:$PATH sh "$R/s.sh" systemd /usr/bin/zerodesk > "$R/out" 2>&1
	if [ "$main" = 777 ]; then
		check "restart report: the service's own process (MainPID), runs the installed binary; nothing executed" \
			eval '[ ! -e "$R/pwned" ] && has "$R/out" "running /usr/bin/zerodesk" && has "$R/calls" "show -p MainPID"'
	else
		check "restart report: the service runs another binary: said so, that binary not executed" \
			eval '[ ! -e "$R/pwned" ] && has "$R/out" "runs $R/evil, not /usr/bin/zerodesk"'
	fi
done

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

# --- 20: install options (install.sh flags, zerodesk.txt): into the user's 0600 files, never printed
SECRET_CLAIM=7K3MQ2PX7K3MQ2PX SECRET_TS=tskey-auth-kSECRETtsSECRET SECRET_CF=eyJSECRETcfTUNNEL SECRET_DNS=SECRETdnsTOKEN123
newroot
printf 'claim=%s\ntailscale_authkey=%s\ncloudflare_tunnel_token=%s\nhttps=domain\ndomain=Home.Example.com\ncloudflare_dns_token=%s\n' \
	"$SECRET_CLAIM" "$SECRET_TS" "$SECRET_CF" "$SECRET_DNS" > "$R/opts"
run "export ZD_INIT=systemd ZERODESK_USER=alice ZD_OPTS=\$R/opts; zd_validate_options && zd_setup install"
cfg=$R/home/alice/.config/zerodesk
mode600() { [ "$(ls -l "$1" 2>/dev/null | cut -c1-10)" = "-rw-------" ]; }
mode700() { [ "$(ls -ld "$1" 2>/dev/null | cut -c1-10)" = "drwx------" ]; }
check "options: claim stored 0600 in https/claim.json" eval 'mode600 "$cfg/https/claim.json" && has "$cfg/https/claim.json" "\"code\":\"$SECRET_CLAIM\"" && has "$cfg/https/claim.json" "\"created\":\"20"'
check "options: Tailscale and Cloudflare Tunnel files for the connectors, 0600" \
	eval 'mode600 "$cfg/connectors/tailscale.json" && has "$cfg/connectors/tailscale.json" "{\"auth_key\":\"$SECRET_TS\"}" && mode600 "$cfg/connectors/cloudflare-tunnel.json" && has "$cfg/connectors/cloudflare-tunnel.json" "{\"token\":\"$SECRET_CF\"}"'
check "options: own domain mode through the agent (zerodesk -https domain, as the user), the DNS token on its standard input; directories 0700" \
	eval 'has "$R/calls" "runuser -u alice -- env HOME=$R/home/alice /bin/sh -c exec \"\$@\" sh $stubs/zerodesk -https domain -domain Home.Example.com -cloudflare-dns-token -" && [ "$(cat "$R/agent-stdin")" = "$SECRET_DNS" ] && has "$cfg/https/cloudflare-token" "$SECRET_DNS" && mode700 "$cfg/connectors"'
check "options: no secret in the output or in any command line" \
	eval 'rc_is 0 && hasnt "$R/out" "$SECRET_CLAIM" && hasnt "$R/out" "$SECRET_TS" && hasnt "$R/out" "$SECRET_CF" && hasnt "$R/out" "$SECRET_DNS" && hasnt "$R/calls" "SECRET" && has "$R/out" "stored for .alice.: claim tailscale-authkey cloudflare-tunnel-token https=domain"'
newroot
printf 'claim=short\ncloudflare_tunnel_token=%s\n' "bad token with spaces $SECRET_CF" > "$R/opts"
run "export ZD_OPTS=\$R/opts; zd_validate_options"
check "options: an unusable value names the flag, not the value, rc 2" \
	eval 'rc_is 2 && has "$R/out" "--claim has a value" && has "$R/out" "--cloudflare-tunnel-token has a value" && hasnt "$R/out" "$SECRET_CF" && hasnt "$R/out" short'
newroot
SECRET_TSOPT='tskey-client-kSECRETtsSECRET-x?ephemeral=true&preauthorized=true'
printf 'tailscale_authkey=%s\n' "$SECRET_TSOPT" > "$R/opts"
run "export ZD_INIT=systemd ZERODESK_USER=alice ZD_OPTS=\$R/opts; zd_validate_options && zd_setup install"
check "options: a Tailscale key with ?options (as the device and zerodesk.cc accept it) is taken and stored as given" \
	eval 'rc_is 0 && has "$R/home/alice/.config/zerodesk/connectors/tailscale.json" "{\"auth_key\":\"$SECRET_TSOPT\"}"'
for c in 'tskey-auth-kQw8cZ9CNTRL?a=1?b=2' 'TSKEY-auth-kQw8cZ9CNTRL-AbCdEf' 'tskey-ab12'; do
	newroot
	printf 'tailscale_authkey=%s\n' "$c" > "$R/opts"
	run "export ZD_OPTS=\$R/opts; zd_validate_options"
	check "options: Tailscale key refused like the device refuses it ($c)" eval 'rc_is 2 && has "$R/out" "--tailscale-authkey has a value"'
done
for c in "https=domain|--https=domain needs" "https=server|--https=server needs" "cert_server=https://c.example.com|--cert-server goes with" "https=bogus|--https has a value"; do
	newroot
	echo "${c%%|*}" > "$R/opts"
	run "export ZD_OPTS=\$R/opts; zd_validate_options"
	check "options: ${c%%|*} refused (${c#*|})" eval 'rc_is 2 && has "$R/out" "${c#*|}"'
done
newroot
printf 'https=server\ncert_server=https://cert.example.com/\n' > "$R/opts"
run "export ZD_INIT=systemd ZERODESK_USER=alice ZD_OPTS=\$R/opts; zd_validate_options && zd_setup install"
check "options: own issuing server mode, through the agent" eval 'rc_is 0 && has "$R/calls" "zerodesk -https server -cert-server https://cert.example.com/" && has "$R/home/alice/.config/zerodesk/https/settings.json" "{\"mode\":\"server\",\"server\":\"https://cert.example.com/\"}"'
newroot
printf 'https=off\n' > "$R/opts"
run "export ZD_INIT=systemd ZERODESK_USER=alice ZD_OPTS=\$R/opts; zd_setup install"
check "options: off mode, through the agent; its 'not confirmed' remark not shown on a new install" eval 'rc_is 0 && has "$R/calls" "zerodesk -https off" && has "$R/home/alice/.config/zerodesk/https/settings.json" "{\"mode\":\"off\"}" && hasnt "$R/out" "did not confirm"'
# r5-16 (installer half): own domain A -> B: the installer never writes the
# token or settings itself (the agent records A's removal with A's token
# before B's replaces it, agent/https.go saveHTTPSSettings)
newroot
cfg=$R/home/alice/.config/zerodesk
mkdir -p "$cfg/https"; printf 'TOKEN-A-old\n' > "$cfg/https/cloudflare-token"; printf '{"mode":"domain","domain":"a.example.com"}\n' > "$cfg/https/settings.json"
printf 'https=domain\ndomain=b.example.com\ncloudflare_dns_token=%s\n' "$SECRET_DNS" > "$R/opts"
run "export ZD_INIT=systemd ZERODESK_USER=alice ZD_OPTS=\$R/opts STUB_HTTPS_NOFILES=1; zd_setup install"
check "options: own domain A -> B: A's token and the settings are left to the agent, which gets B's token on standard input only" \
	eval 'rc_is 0 && [ "$(cat "$cfg/https/cloudflare-token")" = TOKEN-A-old ] && has "$cfg/https/settings.json" a.example.com && [ "$(cat "$R/agent-stdin")" = "$SECRET_DNS" ] && hasnt "$R/calls" "$SECRET_DNS"'
newroot
printf 'https=off\nclaim=%s\n' "$SECRET_CLAIM" > "$R/opts"
run "export ZD_INIT=systemd ZERODESK_USER=alice ZD_OPTS=\$R/opts STUB_HTTPS_RC=1; zd_setup install"
check "options: the agent does not save the mode: rc 4, not started, its message shown" \
	eval 'rc_is 4 && has "$R/out" "could not store for .alice.: https=off" && has "$R/out" "zerodesk: cannot save the settings" && hasnt "$R/calls" "systemctl start"'
newroot
printf 'https=off\n' > "$R/opts"
run "export ZD_INIT=systemd ZERODESK_USER=alice ZD_OPTS=\$R/opts STUB_HTTPS_RC=3; zd_setup install"
check "options: the agent saved the mode but an earlier name is not removed yet (3): stored, started, said so" \
	eval 'rc_is 0 && has "$R/out" "stored for .alice.: https=off" && has "$R/calls" "systemctl start"'
if [ -n "${ZD_TEST_AGENT:-}" ] && [ "$(id -u)" != 0 ]; then
	# the real agent (ZD_TEST_AGENT=<a built agent/zerodesk>): A's removal is
	# recorded with A's token. HTTPS_PROXY to a closed port: nothing leaves
	# this machine, so the removal stays pending (status 3). The agent's
	# messages follow the locale: it is pinned to C for the run, and only
	# the files and the status (hooks.sh's own line) are checked
	newroot
	cfg=$R/home/alice/.config/zerodesk
	mkdir -p "$cfg/https"; chmod -R 0700 "$cfg"
	printf 'TOKEN-A-old\n' > "$cfg/https/cloudflare-token"
	printf '{"mode":"domain","domain":"a.example.com"}\n' > "$cfg/https/settings.json"
	printf '{"id":"abcdefgh2345","domain":"a.example.com"}\n' > "$cfg/https/device.json"
	printf 'https=domain\ndomain=b.example.com\ncloudflare_dns_token=TOKEN-B-new\n' > "$R/opts"
	run "export ZD_INIT=systemd ZERODESK_USER=alice ZD_OPTS=\$R/opts ZD_BIN=$ZD_TEST_AGENT HTTPS_PROXY=http://127.0.0.1:9 https_proxy=http://127.0.0.1:9 LC_ALL=C LC_MESSAGES=C LANG=C LANGUAGE=; zd_apply_options alice"
	check "options (real agent): own domain A -> B: A's removal recorded with A's token, B's token saved, the removal left (status 3)" \
		eval 'rc_is 0 && [ "$(tr -d " \n" < "$cfg/https/cleanup.json" | grep -o "\"kind\":\"domain\",\"id\":\"abcdefgh2345\",\"domain\":\"a.example.com\",\"token\":\"TOKEN-A-old\"")" != "" ] && [ "$(cat "$cfg/https/cloudflare-token")" = TOKEN-B-new ] && has "$cfg/https/settings.json" b.example.com && has "$R/out" "in force; removing an earlier name is left to ZeroDesk (status 3)"'
else
	echo "skip - own domain A -> B with the real agent (set ZD_TEST_AGENT to a built agent binary; not as root)"
fi

# --- 21: the sign-in lines after a new install, and the firewall
newroot
run "export ZD_INIT=systemd ZERODESK_USER=alice ZD_SIGNIN_OUT=\$R/signin; zd_setup install"
check "new install: the agent prints the code and the link as the user; ZERODESK_ lines kept off the screen" \
	eval 'rc_is 0 && has "$R/calls" "runuser -u alice -- env HOME=$R/home/alice $stubs/zerodesk -signin-code -wait 15s -machine" && has "$R/out" "Open zerodesk.cc and enter ABCD-EFGH" && hasnt "$R/out" "ZERODESK_" && has "$R/signin" "ZERODESK_CODE=ABCD-EFGH"'
newroot
run "export ZD_INIT=systemd ZERODESK_USER=alice; zd_setup install >/dev/null 2>&1; : > \$R/calls; zd_setup upgrade"
check "package upgrade: no sign-in lines" eval 'hasnt "$R/calls" "runuser" && hasnt "$R/out" "enter ABCD"'
newroot
run "export STUB_UFW=1; zd_open_port"
check "ufw active: TCP 8686 opened" eval 'has "$R/calls" "ufw allow 8686/tcp" && has "$R/out" "opened TCP 8686 in ufw"'
newroot
run "export STUB_FIREWALLD=1; zd_open_port"
check "firewalld running: TCP 8686 opened permanently" eval 'has "$R/calls" "firewall-cmd --quiet --permanent --add-port=8686/tcp" && has "$R/calls" "firewall-cmd --quiet --reload"'
newroot
run "zd_open_port"
check "no active firewall: nothing changed" eval 'hasnt "$R/calls" "ufw allow" && hasnt "$R/calls" "add-port"'

# --- 22: the machine-readable last lines (install.sh; zerodesk.cc's /agent.md)
lines_are() { # lines_are <status> <url-prefix> <code> <reachable> <error>
	grep -v "^rc=" "$R/out" | tail -n 5 > "$R/last"
	[ "$(sed -n 1p "$R/last")" = "ZERODESK_STATUS=$1" ] && case "$(sed -n 2p "$R/last")" in "ZERODESK_SIGNIN_URL=$2"*) true ;; *) false ;; esac &&
	[ "$(sed -n 3p "$R/last")" = "ZERODESK_CODE=$3" ] && [ "$(sed -n 4p "$R/last")" = "ZERODESK_REACHABLE=$4" ] && [ "$(sed -n 5p "$R/last")" = "ZERODESK_ERROR=$5" ]
}
newroot
run "export ZD_INIT=systemd ZERODESK_USER=alice ZD_SIGNIN_OUT=\$R/signin; zd_setup install; zd_outcome \$? \$R/signin"
check "outcome: ok, link, code, reachable, no error, exit 0" eval 'rc_is 0 && lines_are ok https://192-168-1-5. ABCD-EFGH yes ""'
newroot
run "export ZD_INIT=systemd ZERODESK_USER=alice ZD_SIGNIN_OUT=\$R/signin STUB_SIGNIN_NOTREADY=1; zd_setup install; zd_outcome \$? \$R/signin"
check "outcome: certificate not ready in time: exit 6, HTTP link still given" eval 'rc_is 6 && lines_are error http://192.168.1.5:8686/q/ "" unknown cert_timeout'
newroot
run "export ZD_INIT=systemd STUB_START_FAIL=boom ZERODESK_USER=alice ZD_SIGNIN_OUT=\$R/signin; zd_setup install; zd_outcome \$? \$R/signin"
check "outcome: service did not start: exit 5" eval 'rc_is 5 && lines_are error "" "" unknown service_failed'
newroot
run "export ZD_INIT=systemd ZERODESK_USER=nobody-here ZD_SIGNIN_OUT=\$R/signin; zd_setup install; zd_outcome \$? \$R/signin"
check "outcome: account cannot be used: exit 2" eval 'rc_is 2 && lines_are error "" "" unknown bad_user'
inst=$here/../install.sh
newroot
( cd "$R" && sh "$inst" --claim </dev/null ) > "$R/out" 2>&1; echo "rc=$?" > "$R/rc"
check "install.sh: a flag without its value: exit 2, bad_flags, never prompts" eval 'grep -q "^rc=2$" "$R/rc" && lines_are error "" "" unknown bad_flags && has "$R/out" "--claim needs a value"'
newroot
( cd "$R" && sh "$inst" --bogus=$SECRET_TS </dev/null ) > "$R/out" 2>&1; echo "rc=$?" > "$R/rc"
check "install.sh: unknown flag: exit 2, the value not shown" eval 'grep -q "^rc=2$" "$R/rc" && lines_are error "" "" unknown bad_flags && hasnt "$R/out" "$SECRET_TS"'
newroot
( cd "$R" && sh "$inst" --bogus </dev/null ) > "$R/out" 2>&1; echo "rc=$?" > "$R/rc"
check "install.sh: unknown flag without a value: called unknown" eval 'grep -q "^rc=2$" "$R/rc" && lines_are error "" "" unknown bad_flags && has "$R/out" "unknown option --bogus"'
newroot
( cd "$R" && sh "$inst" -x </dev/null ) > "$R/out" 2>&1; echo "rc=$?" > "$R/rc"
check "install.sh: a dash word is not taken as the account" eval 'grep -q "^rc=2$" "$R/rc" && lines_are error "" "" unknown bad_flags && has "$R/out" "unknown option -x"'
newroot
( cd "$R" && sh -s -- --help < "$inst" ) > "$R/out" 2>&1; echo "rc=$?" > "$R/rc"
check "install.sh piped: --help prints the options" eval 'grep -q "^rc=0$" "$R/rc" && has "$R/out" "--tailscale-authkey"'
if [ "$(id -u)" != 0 ]; then
	newroot
	( cd "$R" && sh "$inst" --claim "$SECRET_CLAIM" </dev/null ) > "$R/out" 2>&1; echo "rc=$?" > "$R/rc"
	check "install.sh: not root: exit 1, not_root" eval 'grep -q "^rc=1$" "$R/rc" && lines_are error "" "" unknown not_root && hasnt "$R/out" "$SECRET_CLAIM"'
fi
# piped: the release is downloaded and its install.sh gets the values in a 0600 file
newroot
mkdir -p "$R/rel/zerodesk-linux-9.9.9-1-linux-x"
printf '#!/bin/sh\n' > "$R/rel/zerodesk-linux-9.9.9-1-linux-x/zerodesk"
cat > "$R/rel/zerodesk-linux-9.9.9-1-linux-x/install.sh" <<'INNER'
#!/bin/sh
[ "$1" = --options-file ] || exit 9
ls -l "$2" | cut -c1-10 > "$R/inner-mode"; cat "$2" > "$R/inner-opts"; echo "$*" > "$R/inner-args"
printf 'ZERODESK_STATUS=ok\nZERODESK_SIGNIN_URL=https://x/q/k\nZERODESK_CODE=ABCD-EFGH\nZERODESK_REACHABLE=no\nZERODESK_ERROR=\n'
exit 0
INNER
arch=$(uname -m); case "$arch" in x86_64|amd64) arch=amd64 ;; aarch64|arm64) arch=arm64 ;; esac
( cd "$R/rel" && tar -czf "$R/rel/zerodesk-linux-$arch.tar.gz" zerodesk-linux-9.9.9-1-linux-x )
( cd "$R" && ZD_ASSUME_ROOT=1 ZD_ROOT=$R ZD_RELEASE_URL="file://$R/rel" sh -s -- --claim "$SECRET_CLAIM" --tailscale-authkey "$SECRET_TS" --user bob --yes < "$inst" ) > "$R/out" 2>&1; echo "rc=$?" > "$R/rc"
check "piped install: downloads the release, passes the values in a 0600 file, not on a command line" \
	eval 'grep -q "^rc=0$" "$R/rc" && [ "$(cat "$R/inner-mode")" = "-rw-------" ] && has "$R/inner-opts" "claim=$SECRET_CLAIM" && has "$R/inner-opts" "tailscale_authkey=$SECRET_TS" && hasnt "$R/inner-args" "$SECRET_CLAIM" && has "$R/inner-args" "--user bob" && lines_are ok https://x/q/k ABCD-EFGH no "" && hasnt "$R/out" "$SECRET_TS"'
check "piped install: the options file is gone afterwards" eval '! ls "${TMPDIR:-/tmp}"/zerodesk-opts.* 2>/dev/null | grep -q .'
: > "$R/inner-args"
( cd "$R" && ZD_ASSUME_ROOT=1 ZD_ROOT=$R ZD_RELEASE_URL="file://$R/rel" sh -s -- --result-file "$R/res" --start --yes < "$inst" ) > "$R/out" 2>&1; echo "rc=$?" > "$R/rc"
check "piped install: --result-file and --start are passed on to the release's install.sh" \
	eval 'grep -q "^rc=0$" "$R/rc" && has "$R/inner-args" "--result-file $R/res" && has "$R/inner-args" "--start"'
newroot
( cd "$R" && ZD_ASSUME_ROOT=1 ZD_RELEASE_URL="file://$R/missing" sh -s -- --yes < "$inst" ) > "$R/out" 2>&1; echo "rc=$?" > "$R/rc"
check "piped install: download fails: exit 4, download_failed" eval 'grep -q "^rc=4$" "$R/rc" && lines_are error "" "" unknown download_failed'

# --- r5-2: the options are written as the ZeroDesk user, never by root
# through a link the user planted
newroot
cfg=$R/home/alice/.config/zerodesk
mkdir -p "$cfg/https"
echo "victim" > "$R/victim"; chmod 0644 "$R/victim"
ln -s "$R/victim" "$cfg/https/claim.json.tmp"
printf 'claim=%s\nhttps=off\n' "$SECRET_CLAIM" > "$R/opts"
run "export ZD_INIT=systemd ZERODESK_USER=alice ZD_OPTS=\$R/opts; zd_setup install"
check "options: written by the user (runuser), through a private temp file: a planted claim.json.tmp link leads nowhere" \
	eval 'rc_is 0 && has "$R/calls" "runuser -u alice -- env HOME=$R/home/alice /bin/sh -c" && [ "$(cat "$R/victim")" = victim ] && [ "$(ls -l "$R/victim" | cut -c1-10)" = "-rw-r--r--" ] && has "$cfg/https/claim.json" "$SECRET_CLAIM"'
newroot
mkdir -p "$R/home/alice/.config/zerodesk"; : > "$R/home/alice/.config/zerodesk/https"
printf 'claim=%s\n' "$SECRET_CLAIM" > "$R/opts"
run "export ZD_INIT=systemd ZERODESK_USER=alice ZD_OPTS=\$R/opts; zd_setup install"
check "options: https/ is not a folder: the agent cannot store the claim: refused, its message shown, not started (rc 4)" \
	eval 'rc_is 4 && has "$R/out" "https: not a directory" && has "$R/out" "could not store for .alice.: claim" && hasnt "$R/calls" "systemctl start"'
newroot
mkdir -p "$R/home/alice/dotfiles/config"; ln -s "$R/home/alice/dotfiles/config" "$R/home/alice/.config"
printf 'https=off\n' > "$R/opts"
run "export ZD_INIT=systemd ZERODESK_USER=alice ZD_OPTS=\$R/opts; zd_setup install"
check "options: a ~/.config that links to the user's own folder is fine" \
	eval 'rc_is 0 && has "$R/home/alice/dotfiles/config/zerodesk/https/settings.json" "{\"mode\":\"off\"}"'
newroot
cfg=$R/home/alice/.config/zerodesk
mkdir -p "$cfg/connectors"; echo x > "$R/victim"
ln -s "$R/victim" "$cfg/connectors/tailscale.json"
printf 'tailscale_authkey=%s\n' "$SECRET_TS" > "$R/opts"
run "export ZD_INIT=systemd ZERODESK_USER=alice ZD_OPTS=\$R/opts; zd_setup install"
check "options: the file itself is a link: refused, the target untouched" \
	eval 'rc_is 4 && [ "$(cat "$R/victim")" = x ] && has "$R/out" "not a regular file" && hasnt "$R/out" "$SECRET_TS"'
if ! PATH=$tmp/nobin:/usr/bin:/bin command -v runuser >/dev/null 2>&1; then
	newroot
	mkdir -p "$tmp/bin-su"; for c in "$stubs"/*; do [ "${c##*/}" = runuser ] || cp "$c" "$tmp/bin-su/"; done
	printf 'claim=%s\ntailscale_authkey=%s\nhttps=off\n' "$SECRET_CLAIM" "$SECRET_TS" > "$R/opts"
	( PATH=$tmp/bin-su:/usr/bin:/bin ZD_ROOT=$R ZD_BIN=$tmp/bin-su/zerodesk; export ZD_ROOT ZD_BIN; . "$hooks"
	  export ZD_INIT=systemd ZERODESK_USER=alice ZD_OPTS=$R/opts; zd_setup install; echo "rc=$?" ) > "$R/out" 2>&1
	# a stub su that runs the command as the caller: this checks the command
	# line only; the uid it runs with is checked below, with a real BusyBox
	check "options without runuser: the writer and the agent go through 'su -s /bin/sh <user> -c <script> sh <args>' (command shape; stub su)" \
		eval 'rc_is 0 && has "$R/calls" "su -s /bin/sh alice -c umask 077" && has "$R/calls" "su -s /bin/sh alice -c exec \"\$@\" sh $tmp/bin-su/zerodesk -claim" && has "$R/calls" "su -s /bin/sh alice -c exec \"\$@\" sh $tmp/bin-su/zerodesk -https off" && has "$R/home/alice/.config/zerodesk/https/claim.json" "$SECRET_CLAIM"'
fi
# the same with a real BusyBox su (Alpine): the script really runs with the
# account's uid. Needs root, BusyBox with su, and a regular account.
bb=$(command -v busybox 2>/dev/null)
acct=$(awk -F: '$3 >= 1000 && $3 < 60000 { print $1 ":" $3; exit }' /etc/passwd 2>/dev/null)
if [ "$(id -u)" = 0 ] && [ -n "$bb" ] && "$bb" --list 2>/dev/null | grep -qx su && [ -n "$acct" ]; then
	newroot
	mkdir -p "$tmp/bb-su"; ln -sf "$bb" "$tmp/bb-su/su"
	if PATH=$tmp/bb-su:/usr/bin:/bin command -v runuser >/dev/null 2>&1; then
		echo "skip - BusyBox su as the account (runuser is installed here, so it would be used instead)"
	else
		w=$(mktemp -d /tmp/zd-bbsu.XXXXXX); chmod 1777 "$w"
		( PATH=$tmp/bb-su:/usr/bin:/bin; . "$hooks"; zd_as_user_sh "${acct%%:*}" 'id -u > "$1/uid" && : > "$1/owned"' "$w" ) > "$R/out" 2>&1
		check "options without runuser, real BusyBox su: the writer runs with the account's uid (${acct#*:}), not root's" \
			eval '[ "$(cat "$w/uid" 2>/dev/null)" = "${acct#*:}" ] && [ "$(ls -ln "$w/owned" | awk "{ print \$3 }")" = "${acct#*:}" ]'
		rm -rf "$w"
	fi
else
	echo "skip - BusyBox su as the account (needs root, BusyBox with su and an account with uid 1000-59999)"
fi

# --- r5-5: an option that cannot be stored keeps the service from starting
newroot
mkdir -p "$R/home/alice/.config/zerodesk"; : > "$R/home/alice/.config/zerodesk/https"
printf 'https=off\n' > "$R/opts"
run "export ZD_INIT=systemd ZERODESK_USER=alice ZD_OPTS=\$R/opts ZD_SIGNIN_OUT=\$R/signin; zd_setup install; zd_outcome \$? \$R/signin"
check "options: --https=off not stored: not enabled or started, exit 8 options_failed" \
	eval 'rc_is 8 && lines_are error "" "" unknown options_failed && has "$R/out" "could not store for .alice.: https=off" && hasnt "$R/calls" "systemctl start" && hasnt "$R/calls" "systemctl enable"'
newroot
printf 'claim=%s\n' "$SECRET_CLAIM" > "$R/opts"
run "export ZD_INIT=systemd ZERODESK_USER=alice ZD_OPTS=\$R/opts STUB_AS_USER_FAIL=1; zd_setup install"
check "options: the writer fails: rc 4, named without the value" \
	eval 'rc_is 4 && has "$R/out" "could not store for .alice.: claim" && hasnt "$R/out" "$SECRET_CLAIM" && hasnt "$R/calls" "systemctl start"'

# --- r6 (r5-5): a named options file that cannot be read stops the install
newroot
run "export ZD_INIT=systemd ZERODESK_USER=alice ZD_OPTS=\$R/missing ZD_SIGNIN_OUT=\$R/signin; zd_validate_options; echo v=\$?; zd_setup install; zd_outcome \$? \$R/signin"
check "options: a named options file that is not there: refused by the check (2) and by setup (exit 8), not enabled or started" \
	eval 'has "$R/out" "^v=2$" && rc_is 8 && lines_are error "" "" unknown options_failed && has "$R/out" "cannot be read" && hasnt "$R/calls" "systemctl start" && hasnt "$R/calls" "systemctl enable"'
newroot
mkdir -p "$R/rel4"; : > "$R/rel4/zerodesk"; printf 'touch "%s/sourced"\n' "$R" > "$R/rel4/hooks.sh"; cp "$inst" "$R/rel4/install.sh"
( cd "$R" && ZD_ASSUME_ROOT=1 sh "$R/rel4/install.sh" --result-file "$R/res" --options-file "$R/missing" </dev/null ) > "$R/out" 2>&1; echo "rc=$?" > "$R/rc"
check "install.sh: --options-file that cannot be read: exit 2 bad_flags, before anything else runs; the result file says so" \
	eval 'grep -q "^rc=2$" "$R/rc" && lines_are error "" "" unknown bad_flags && [ ! -e "$R/sourced" ] && has "$R/out" "cannot be read" && has "$R/res" "^ZERODESK_ERROR=bad_flags$" && has "$R/res" "^ZERODESK_STORED=$"'
newroot
mkdir -p "$R/rel4"; : > "$R/rel4/zerodesk"; printf 'touch "%s/sourced"\nfalse\n' "$R" > "$R/rel4/hooks.sh"; cp "$inst" "$R/rel4/install.sh"
printf 'https=off\n' > "$R/theirs"
( cd "$R" && ZD_ASSUME_ROOT=1 sh "$R/rel4/install.sh" --options-file "$R/theirs" --result-file "$R/res" </dev/null ) > "$R/out" 2>&1; echo "rc=$?" > "$R/rc"
check "install.sh: a readable --options-file is read, the caller's file kept; a step that stops it still writes the result, never a link or code" \
	eval 'grep -q "^rc=4$" "$R/rc" && [ -e "$R/sourced" ] && [ "$(cat "$R/theirs")" = "https=off" ] && has "$R/res" "^ZERODESK_STATUS=error$" && has "$R/res" "^ZERODESK_ERROR=download_failed$" && hasnt "$R/res" SIGNIN_URL && hasnt "$R/res" ZERODESK_CODE'

# --- r5-6: "ok" only with a running service and a sign-in link
newroot
run "zd_outcome 0 /dev/null"
check "outcome: zd_setup 0 but nothing started and no link: not ok" eval 'rc_is 5 && lines_are error "" "" unknown service_failed'
newroot
rm -rf "$R/run/systemd"
run "export ZD_INIT=systemd ZERODESK_USER=alice ZD_SIGNIN_OUT=\$R/signin; zd_setup install; zd_outcome \$? \$R/signin"
check "outcome: set up for the next boot only (systemd not running): exit 5, not ok" eval 'rc_is 5 && lines_are error "" "" unknown service_failed'
newroot
run "export ZD_INIT=systemd ZERODESK_USER=alice ZD_SIGNIN_OUT=\$R/signin STUB_SIGNIN_NOLINK=1; zd_setup install; zd_outcome \$? \$R/signin"
check "outcome: running, but the agent made no link: exit 7 signin_failed, said so" \
	eval 'rc_is 7 && lines_are error "" "" unknown signin_failed && has "$R/out" "could not make a sign-in link"'
newroot
mkdir -p "$R/rel3"; : > "$R/rel3/zerodesk"; echo false > "$R/rel3/hooks.sh"; cp "$inst" "$R/rel3/install.sh"
( cd "$R" && ZD_ASSUME_ROOT=1 sh "$R/rel3/install.sh" --yes </dev/null ) > "$R/out" 2>&1; echo "rc=$?" > "$R/rc"
check "install.sh: a step that stops the script (set -e) still ends with the five lines" \
	eval 'grep -q "^rc=4$" "$R/rc" && lines_are error "" "" unknown download_failed'

# --- r5-8: no usable sign-in link in a file others can read
newroot
run "export ZD_INIT=systemd ZERODESK_USER=alice STUB_SIGNIN_MODE=1; umask 022; zd_setup install"
check "package install: the agent's sign-in lines go to a 0600 file, removed afterwards" \
	eval 'rc_is 0 && [ "$(cat "$R/signin-mode")" = "-rw-------" ] && ! ls "$R"/run/zerodesk-signin.* >/dev/null 2>&1'

# --- r5-3, r5-4: the piped installer and what it removes
newroot
mkdir -p "$R/old"; : > "$R/old/zerodesk"; printf 'touch "%s/pwned"\n' "$R" > "$R/old/hooks.sh"
mkdir -p "$R/rel/zerodesk-linux-9.9.9-1-linux-x"
printf '#!/bin/sh\n' > "$R/rel/zerodesk-linux-9.9.9-1-linux-x/zerodesk"
printf '#!/bin/sh\necho "$*" > "$R/inner-args"\nprintf "ZERODESK_STATUS=ok\\nZERODESK_SIGNIN_URL=https://x/q/k\\nZERODESK_CODE=\\nZERODESK_REACHABLE=unknown\\nZERODESK_ERROR=\\n"\n' > "$R/rel/zerodesk-linux-9.9.9-1-linux-x/install.sh"
( cd "$R/rel" && tar -czf "$R/rel/zerodesk-linux-$arch.tar.gz" zerodesk-linux-9.9.9-1-linux-x )
( cd "$R/old" && ZD_ASSUME_ROOT=1 ZD_RELEASE_URL="file://$R/rel" sh -s -- --yes < "$inst" ) > "$R/out" 2>&1; echo "rc=$?" > "$R/rc"
check "piped install from an old release folder: downloads, never loads ./hooks.sh" \
	eval 'grep -q "^rc=0$" "$R/rc" && [ ! -e "$R/pwned" ] && has "$R/inner-args" "--options-file"'
newroot
mkdir -p "$R/keepdir"; : > "$R/keepdir/f"; : > "$R/keepfile"
( cd "$R" && work=$R/keepdir ZD_SIGNIN_OUT=$R/keepfile sh "$inst" --bogus </dev/null ) > "$R/out" 2>&1; echo "rc=$?" > "$R/rc"
check "install.sh: work and ZD_SIGNIN_OUT from the environment are not removed" \
	eval 'grep -q "^rc=2$" "$R/rc" && [ -f "$R/keepdir/f" ] && [ -f "$R/keepfile" ]'
newroot
echo "https=off" > "$R/theirs"
( cd "$R" && sh "$inst" --claim "$SECRET_CLAIM" --options-file "$R/theirs" </dev/null ) > "$R/out" 2>&1; echo "rc=$?" > "$R/rc"
check "install.sh: --options-file with other values: bad_flags, the caller's file kept" \
	eval 'grep -q "^rc=2$" "$R/rc" && lines_are error "" "" unknown bad_flags && [ "$(cat "$R/theirs")" = "https=off" ]'
newroot
echo "https=off" > "$R/theirs"
( cd "$R" && sh "$inst" --options-file "$R/theirs" --claim "$SECRET_CLAIM" </dev/null ) > "$R/out" 2>&1; echo "rc=$?" > "$R/rc"
check "install.sh: values after --options-file are not added to the caller's file" \
	eval 'grep -q "^rc=2$" "$R/rc" && [ "$(cat "$R/theirs")" = "https=off" ]'

# --- r5-10, r6-7: a package replacing a tarball install removes the
# tarball's service file only when it is exactly what an install.sh wrote,
# and keeps any other under a name of its own with its permissions
mark="# installed by the ZeroDesk tarball (install.sh); a zerodesk-linux package replaces it"
unit_tar() { # unit_tar [nocopy|nomark]: the unit as install.sh writes it (and wrote it: the unit never changed), and its copy
	mkdir -p "$R/etc/systemd/system/multi-user.target.wants" "$R/usr/lib/systemd/system" "$R/usr/local/bin" "$R/usr/local/lib/zerodesk"
	sed -e 's#/usr/bin/zerodesk#/usr/local/bin/zerodesk#' "$here/../zerodesk.service" > "$R/usr/lib/systemd/system/zerodesk.service"
	{ [ "$1" = nomark ] || echo "$mark"
	  sed -e 's#/usr/bin/zerodesk#/usr/local/bin/zerodesk#' -e 's#^Documentation=.*#Documentation=https://github.com/richardhxwang/ZeroDesk#' "$here/../zerodesk.service"; } > "$R/etc/systemd/system/zerodesk.service"
	chmod 0644 "$R/etc/systemd/system/zerodesk.service"
	ln -s /etc/systemd/system/zerodesk.service "$R/etc/systemd/system/multi-user.target.wants/zerodesk.service"
	[ "$1" = nocopy ] || [ "$1" = nomark ] || cp "$R/etc/systemd/system/zerodesk.service" "$R/usr/local/lib/zerodesk/service-as-installed"
	: > "$R/usr/local/bin/zerodesk"; : > "$R/usr/local/lib/zerodesk/uninstall.sh"
}
initd_tar() { # initd_tar [<openrc script>]: the OpenRC script as install.sh wrote it, without a copy
	mkdir -p "$R/etc/init.d" "$R/etc/runlevels/default" "$R/usr/local/bin" "$R/usr/local/lib/zerodesk"
	src=${1:-$here/../zerodesk.openrc}
	{ head -n 1 "$src"; echo "$mark"; tail -n +2 "$src" | sed -e 's#^command=/usr/bin/zerodesk#command=/usr/local/bin/zerodesk#'; } > "$R/etc/init.d/zerodesk"
	chmod 0755 "$R/etc/init.d/zerodesk"
	: > "$R/usr/local/bin/zerodesk"; : > "$R/usr/local/lib/zerodesk/uninstall.sh"
}
U=etc/systemd/system/zerodesk.service
W=etc/systemd/system/multi-user.target.wants/zerodesk.service
newroot; unit_tar
run "export ZD_INIT=systemd; zd_migrate_tarball"
check "migration: the tarball's unit as written (its copy): removed" eval '[ ! -e "$R/$U" ] && [ ! -e "$R/$U.zerodesk-tarball" ] && [ ! -d "$R/usr/local/lib/zerodesk" ] && [ ! -L "$R/$W" ]'
newroot; unit_tar
echo "ExecStartPre=/usr/local/sbin/mount-data" >> "$R/$U"
run "export ZD_INIT=systemd; zd_migrate_tarball"
check "migration: an administrator's changes to the tarball's unit: moved aside, kept, said so" \
	eval '[ ! -e "$R/$U" ] && has "$R/$U.zerodesk-tarball" mount-data && has "$R/out" "kept as" && [ ! -e "$R/usr/local/bin/zerodesk" ]'
for form in nocopy nomark; do
	newroot; unit_tar $form
	run "export ZD_INIT=systemd; zd_migrate_tarball"
	check "migration: an older tarball unit without a copy, exactly as that install.sh wrote it ($form): removed" eval '[ ! -e "$R/$U" ] && [ ! -e "$R/$U.zerodesk-tarball" ] && [ ! -e "$R/usr/local/bin/zerodesk" ]'
done
for change in "its Documentation= URL|s#^Documentation=.*#Documentation=https://wiki.example.com/zerodesk#" 'a comment|1a\
# ours: keep' 'a setting|$a\
LimitNOFILE=65536'; do
	newroot; unit_tar nocopy
	sed -e "${change#*|}" "$R/$U" > "$R/u.new" && cat "$R/u.new" > "$R/$U"
	run "export ZD_INIT=systemd; zd_migrate_tarball"
	check "migration: an older tarball unit without a copy, only ${change%%|*} changed: kept aside, not deleted" \
		eval '[ ! -e "$R/$U" ] && cmp -s "$R/u.new" "$R/$U.zerodesk-tarball" && has "$R/out" "kept as"'
done
newroot; initd_tar
rm -rf "$R/run/systemd"; ln -s /etc/init.d/zerodesk "$R/etc/runlevels/default/zerodesk"
run "export ZD_INIT=openrc; zd_migrate_tarball; echo migrated=\$zd_migrated"
check "migration: the tarball's OpenRC script as an older install.sh wrote it: removed, its runlevel noted" \
	eval '[ ! -e "$R/etc/init.d/zerodesk" ] && ! ls "$R"/etc/init.d/zerodesk.zerodesk-tarball* >/dev/null 2>&1 && has "$R/out" "migrated=1"'
if git -C "$here" cat-file -e 18414c5:packaging/linux/zerodesk.openrc 2>/dev/null; then
	newroot
	git -C "$here" show 18414c5:packaging/linux/zerodesk.openrc > "$R/old.openrc"
	mkdir -p "$R/etc/init.d" "$R/usr/local/bin"
	sed -e 's#^command=/usr/bin/zerodesk#command=/usr/local/bin/zerodesk#' "$R/old.openrc" > "$R/etc/init.d/zerodesk"; : > "$R/usr/local/bin/zerodesk"
	run "export ZD_INIT=openrc; zd_migrate_tarball"
	check "migration: the OpenRC script of the first install.sh (no marker, before SHELL=): removed" eval '[ ! -e "$R/etc/init.d/zerodesk" ] && ! ls "$R"/etc/init.d/zerodesk.zerodesk-tarball* >/dev/null 2>&1'
fi
newroot; initd_tar
printf '\n# rc_need="localmount"\n' >> "$R/etc/init.d/zerodesk"; chmod 0700 "$R/etc/init.d/zerodesk"
run "export ZD_INIT=openrc; zd_migrate_tarball"
check "migration: a changed OpenRC script: kept aside with its read permissions (0700 -> 0600), not executable" \
	eval '[ ! -e "$R/etc/init.d/zerodesk" ] && has "$R/etc/init.d/zerodesk.zerodesk-tarball" localmount && [ "$(ls -l "$R/etc/init.d/zerodesk.zerodesk-tarball" | cut -c1-10)" = "-rw-------" ]'
newroot; unit_tar nocopy
echo "Environment=API_KEY=s3cret" >> "$R/$U"; chmod 0600 "$R/$U"
echo "an earlier backup" > "$R/$U.zerodesk-tarball"
run "export ZD_INIT=systemd; zd_migrate_tarball"
check "migration: a changed 0600 unit: kept 0600 under a new name; an earlier backup is not replaced" \
	eval '[ ! -e "$R/$U" ] && [ "$(cat "$R/$U.zerodesk-tarball")" = "an earlier backup" ] && has "$R/$U.zerodesk-tarball.2" API_KEY && [ "$(ls -l "$R/$U.zerodesk-tarball.2" | cut -c1-10)" = "-rw-------" ] && has "$R/out" "kept as $R/$U.zerodesk-tarball.2"'
newroot; unit_tar nocopy
echo "LimitNOFILE=65536" >> "$R/$U"
mkdir -p "$R/sb"; printf '#!/bin/sh\necho "ln: cannot link" >&2; exit 1\n' > "$R/sb/ln"; chmod +x "$R/sb/ln"
run "export ZD_INIT=systemd PATH=\$R/sb:\$PATH; zd_migrate_tarball"
check "migration: the changed unit cannot be kept aside: migration stops: unit, enable link and binary stay, rc 1, said so" \
	eval 'rc_is 1 && has "$R/$U" LimitNOFILE && [ -L "$R/$W" ] && [ -e "$R/usr/local/bin/zerodesk" ] && [ -e "$R/usr/local/lib/zerodesk/uninstall.sh" ] && has "$R/out" "left as it is"'
newroot; unit_tar nocopy
echo "LimitNOFILE=65536" >> "$R/$U"
run "export ZD_INIT=systemd STUB_ENABLED=enabled PATH=\$R/sb:\$PATH; mkdir -p \$R/sb; printf '#!/bin/sh\\nexit 1\\n' > \$R/sb/ln; chmod +x \$R/sb/ln; zd_hook deb-postinst configure"
check "migration fails inside the package script: still exits 0, the tarball's service is left running as it was" \
	eval 'rc_is 0 && has "$R/$U" LimitNOFILE && [ -e "$R/usr/local/bin/zerodesk" ]'

# --- r5-25: --cloudflare-tunnel-token installs cloudflared before the service starts
if ! PATH=$stubs:/usr/bin:/bin command -v cloudflared >/dev/null 2>&1; then
	for cf in ok fail; do
		newroot
		printf '#!/bin/sh\necho "zerodesk $*" >> "$R/calls"\n[ "$1" = -check-token ] && { cat > /dev/null; exit 0; }\n[ -z "$STUB_CF_FAIL" ] || { echo "zerodesk: cloudflared (apt): no network" >&2; exit 1; }\n' > "$R/zerodesk"; chmod +x "$R/zerodesk"
		printf 'cloudflare_tunnel_token=%s\n' "$SECRET_CF" > "$R/opts"
		f=""; [ "$cf" = fail ] && f=1
		run "PATH=\$PATH:/usr/bin:/bin; export PATH=$stubs:/usr/bin:/bin ZD_BIN=\$R/zerodesk ZD_INIT=systemd ZERODESK_USER=alice ZD_OPTS=\$R/opts ZD_SIGNIN_OUT=\$R/signin STUB_CF_FAIL=$f; zd_setup install; zd_outcome \$? \$R/signin"
		first=$(grep -n -e '-install-cloudflared' -e 'systemctl start' "$R/calls" | head -n 1)
		if [ "$cf" = ok ]; then
			check "tunnel token: cloudflared installed by the agent, as root, before the service starts; ok" \
				eval 'rc_is 0 && case "$first" in *-install-cloudflared*) true ;; *) false ;; esac && has "$R/calls" "systemctl start" && lines_are ok https:// ABCD-EFGH yes "" && hasnt "$R/calls" "$SECRET_CF"'
		else
			check "tunnel token: cloudflared cannot be installed: still started and signed in, exit 9 tunnel_failed, what to do" \
				eval 'rc_is 9 && has "$R/calls" "systemctl start" && lines_are error https:// ABCD-EFGH yes tunnel_failed && has "$R/out" "pkg.cloudflare.com"'
		fi
	done
	newroot
	printf '#!/bin/sh\necho "zerodesk $*" >> "$R/calls"\n' > "$R/zerodesk"; chmod +x "$R/zerodesk"
	printf 'https=off\n' > "$R/opts"
	run "export PATH=$stubs:/usr/bin:/bin ZD_BIN=\$R/zerodesk ZD_INIT=systemd ZERODESK_USER=alice ZD_OPTS=\$R/opts; zd_setup install"
	check "no tunnel token: cloudflared not installed" eval 'rc_is 0 && hasnt "$R/calls" "install-cloudflared"'
else
	echo "skip - cloudflared install at install time (cloudflared is on this machine's PATH)"
fi

# --- r5-8, r5-9, r6-5, r6-6: Raspberry Pi first boot
fb=$here/../../raspberrypi/zerodesk-firstboot.sh
# grep and sed that write their arguments down: no value may be one
mkdir -p "$tmp/bin-fb"
for c in grep sed; do
	real=$(command -v $c)
	printf '#!/bin/sh\necho "%s $*" >> "$R/argv"\nexec %s "$@"\n' "$c" "$real" > "$tmp/bin-fb/$c"; chmod +x "$tmp/bin-fb/$c"
done
fbrel() { # fbrel <exit status> <stored keys> [interrupted]: a release whose install.sh prints sign-in lines and writes its result
	mkdir -p "$R/fbrel"
	case "$1" in 0) st=ok er="" ;; 5) st=error er=service_failed ;; 7) st=error er=signin_failed ;; 9) st=error er=tunnel_failed ;; *) st=error er=other ;; esac
	cat > "$R/fbrel/install.sh" <<FBEOF
#!/bin/sh
echo "\$*" >> "$R/fb-args"; echo run >> "$R/fb-runs"
res=""
while [ \$# -gt 0 ]; do
	case "\$1" in
		--options-file) cat "\$2" > "$R/fb-opts"; ls -l "\$2" | cut -c1-10 > "$R/fb-mode"; shift ;;
		--result-file) res=\$2; shift ;;
	esac
	shift
done
echo "zerodesk: runs as 'bob'" >&2
echo "zerodesk: a link that slipped through: https://x.example/q/SECRETlinkKEYstderr" >&2
echo "something else WXYZ-2345" >&2
echo "在电脑浏览器中打开 zerodesk.cc，输入登录码 WXYZ-2345"
echo "Or open this one-time sign-in link (10 minutes, works once): https://10-0-0-7.abcdefghijkl.zerodesk.cc:8686/q/SECRETlinkKEYabcdefghij"
[ "$3" = interrupted ] || printf 'ZERODESK_STATUS=$st\nZERODESK_SIGNIN_URL=https://10-0-0-7.abcdefghijkl.zerodesk.cc:8686/q/SECRETlinkKEYabcdefghij\nZERODESK_CODE=WXYZ-2345\nZERODESK_REACHABLE=yes\nZERODESK_ERROR=$er\n'
[ -z "\$res" ] || printf 'ZERODESK_STATUS=$st\nZERODESK_REACHABLE=yes\nZERODESK_ERROR=$er\nZERODESK_STORED=$2\n' > "\$res"
exit $1
FBEOF
}
fbrun() { # fbrun <release url> [<first-boot script>]
	( PATH=$tmp/bin-fb:$stubs:$PATH ZD_BOOT_TXT=$R/boot/zerodesk.txt ZD_FIRSTBOOT_LOG=$R/fb.log ZD_FIRSTBOOT_STATE=${FBSTATE:-$R/fbstate} \
	  ZD_FIRSTBOOT_TRIES=1 ZD_FIRSTBOOT_BIN=$R/agent ZD_RELEASE_URL=$1 sh "${2:-$fb}"; echo "rc=$?" ) > "$R/out" 2>&1
}
fbagent() { # fbagent <exit status>: the installed agent, for -install-cloudflared
	printf '#!/bin/sh\necho "agent $*" >> "$R/calls"\necho "zerodesk: cloudflared: installed or not"\nexit %s\n' "$1" > "$R/agent"; chmod +x "$R/agent"
}
nosecrets() { # nothing that signs in, in the log or on a grep/sed command line
	hasnt "$R/fb.log" SECRETlinkKEY && hasnt "$R/fb.log" WXYZ-2345 && hasnt "$R/fb.log" "$SECRET_CLAIM" &&
		hasnt "$R/argv" WXYZ-2345 && hasnt "$R/argv" SECRETlinkKEY && hasnt "$R/argv" "$SECRET_CLAIM"
}
newroot
mkdir -p "$R/boot"; printf 'claim=%s\r\nuser=bob\r\n' "$SECRET_CLAIM" > "$R/boot/zerodesk.txt"
fbrel 0 "claim"; fbrun "file://$R/fbrel"
check "first boot: installs with the values (user= as --user, the rest in a 0600 file), asks for a result file" \
	eval 'rc_is 0 && has "$R/fb-args" "--user bob" && has "$R/fb-args" "--result-file" && has "$R/fb-args" "--start" && has "$R/fb-opts" "claim=$SECRET_CLAIM" && hasnt "$R/fb-opts" "user=" && [ "$(cat "$R/fb-mode")" = "-rw-------" ]'
check "first boot: the log has install.sh's own messages and the allowed result fields only; zerodesk.txt and the kept values gone after success" \
	eval 'nosecrets && has "$R/fb.log" "runs as" && has "$R/fb.log" "status=ok error=none reachable=yes" && has "$R/fb.log" "/q/(removed)" && [ ! -e "$R/boot/zerodesk.txt" ] && [ ! -e "$R/fbstate" ]'
newroot
mkdir -p "$R/boot"; printf 'claim=%s\n' "$SECRET_CLAIM" > "$R/boot/zerodesk.txt"
fbrel 7 "claim" interrupted; fbrun "file://$R/fbrel"
check "first boot: install.sh printed the code but stopped before its machine lines: neither the code nor the link reaches the log or a command line" \
	eval 'rc_is 7 && nosecrets && has "$R/fb.log" "error=signin_failed" && [ ! -e "$R/fbstate" ]'
newroot
mkdir -p "$R/boot"; printf 'claim=%s\n' "$SECRET_CLAIM" > "$R/boot/zerodesk.txt"
fbrun "file://$R/nothing-here"
check "first boot without network: zerodesk.txt gone from the card, the values kept in root's folder (0700)" \
	eval 'rc_is 1 && [ ! -e "$R/boot/zerodesk.txt" ] && has "$R/fbstate/options" "claim=$SECRET_CLAIM" && [ "$(ls -ld "$R/fbstate" | cut -c1-10)" = "drwx------" ] && has "$R/out" "run it again"'
fbrel 0 "claim"; fbrun "file://$R/fbrel"
check "first boot run again: picks up the kept values, installs, then deletes them" \
	eval 'rc_is 0 && has "$R/fb-opts" "claim=$SECRET_CLAIM" && has "$R/out" "kept in" && [ ! -e "$R/fbstate" ]'
# a run again does only what is left (r6-6)
newroot
mkdir -p "$R/boot"; printf 'claim=%s\ntailscale_authkey=%s\n' "$SECRET_CLAIM" "$SECRET_TS" > "$R/boot/zerodesk.txt"
fbrel 5 "claim"; fbrun "file://$R/fbrel"
check "first boot, the service fails after the claim was stored: the claim is taken out of what is kept, the rest stays" \
	eval 'rc_is 5 && hasnt "$R/fbstate/options" "claim=" && has "$R/fbstate/options" "tailscale_authkey=$SECRET_TS"'
: > "$R/fb-opts"; fbrel 0 "tailscale_authkey"; fbrun "file://$R/fbrel"
check "first boot run again after that: install.sh starts the service, without the claim (never armed again)" \
	eval 'rc_is 0 && hasnt "$R/fb-opts" "claim=" && has "$R/fb-opts" "tailscale_authkey=" && has "$R/fb-args" "--start" && [ ! -e "$R/fbstate" ]'
newroot
mkdir -p "$R/boot"; printf 'claim=%s\ncloudflare_tunnel_token=%s\n' "$SECRET_CLAIM" "$SECRET_CF" > "$R/boot/zerodesk.txt"
fbrel 9 "claim cloudflare_tunnel_token"; fbrun "file://$R/fbrel"
check "first boot, all but cloudflared done (9): the stage is recorded, the stored values are not kept" \
	eval 'rc_is 9 && [ "$(cat "$R/fbstate/stage")" = cloudflared ] && hasnt "$R/fbstate/options" "claim=" && hasnt "$R/fbstate/options" "cloudflare_tunnel_token=" && [ "$(grep -c . "$R/fb-runs")" = 1 ]'
fbagent 1; fbrun "file://$R/fbrel"
check "first boot run again, cloudflared fails again: only the agent's cloudflared install is tried, install.sh not run, the claim not stored" \
	eval 'rc_is 9 && has "$R/calls" "agent -install-cloudflared" && [ "$(grep -c . "$R/fb-runs")" = 1 ] && [ -e "$R/fbstate/stage" ] && has "$R/fb.log" "cloudflared: installed or not"'
fbagent 0; fbrun "file://$R/fbrel"
check "first boot run again, cloudflared installs: done, nothing kept, install.sh still run only once" \
	eval 'rc_is 0 && [ "$(grep -c . "$R/fb-runs")" = 1 ] && [ ! -e "$R/fbstate" ]'
newroot
mkdir -p "$R/boot"; printf 'claim=%s\nhttps=off\n' "$SECRET_CLAIM" > "$R/boot/zerodesk.txt"
mkdir -p "$R/fbrel"; printf '#!/bin/sh\necho run >> "%s/fb-runs"\nkill -9 $$\n' "$R" > "$R/fbrel/install.sh"
fbrun "file://$R/fbrel"
check "first boot, install.sh killed half-way (no result): kept, marked as stopped part-way" eval '! rc_is 0 && [ -e "$R/fbstate/inflight" ] && has "$R/fbstate/options" "claim="'
fbrel 0 "https"; fbrun "file://$R/fbrel"
check "first boot run again after that: the claim (maybe stored and used) is not passed again; said so" \
	eval 'rc_is 0 && hasnt "$R/fb-opts" "claim=" && has "$R/fb-opts" "https=off" && has "$R/fb.log" "not stored again"'
newroot
mkdir -p "$R/boot"; printf 'claim=%s\n' "$SECRET_CLAIM" > "$R/boot/zerodesk.txt"
fbrel 5 "claim"; fbrun "file://$R/fbrel"
printf 'claim=%s\n' "$SECRET_CLAIM" > "$R/boot/zerodesk.txt"
: > "$R/fb-opts"; fbrel 0 "claim"; fbrun "file://$R/fbrel"
check "first boot: a new zerodesk.txt starts over (its claim is passed)" eval 'rc_is 0 && has "$R/fb-opts" "claim=$SECRET_CLAIM"'
newroot
mkdir -p "$R/boot"; printf 'claim=%s\n' "$SECRET_CLAIM" > "$R/boot/zerodesk.txt"
fbrel 5 "claim"; fbrun "file://$R/fbrel"
check "first boot, install fails: what is left stays for running it again" eval 'rc_is 5 && [ -f "$R/fbstate/options" ] && has "$R/out" "run it again"'

# --- r6-5: what vendor-data runs: the first-boot script is on the card, so
# a first boot with no network at all leaves a script to run again
vd=$here/../../raspberrypi/vendor-data
check "vendor-data is what make-vendor-data.sh makes from zerodesk-firstboot.sh, and the site serves the same bytes" \
	eval 'sh "$here/../../raspberrypi/make-vendor-data.sh" | cmp -s - "$vd" && cmp -s "$vd" "$here/../../../services/cert/web/vendor-data"'
vd_path=$(sed -n 's/^  - path: //p' "$vd" | sed -n 1p)
vd_once=$(sed -n 's/^  - path: //p' "$vd" | sed -n 2p)
newroot
# cloud-init's write_files: the blocks under content: |, six spaces in
vd_block() { awk -v n="$1" '/^    content: \|$/ { c++; f = (c == n); next } f && /^(  - |[^ ])/ { exit } f { sub(/^      /, ""); print }' "$vd"; }
vd_block 1 > "$R/vd-script"; vd_block 2 > "$R/vd-once"
check "vendor-data: carries zerodesk-firstboot.sh byte for byte, and cloud-init's per-once script runs that very file (nothing downloaded first, no runcmd)" \
	eval '[ "$vd_path" = /var/lib/zerodesk-firstboot/zerodesk-firstboot.sh ] && cmp -s "$R/vd-script" "$fb" && [ "$vd_once" = /var/lib/cloud/scripts/per-once/zerodesk-firstboot ] && [ "$(cat "$R/vd-once")" = "$(printf "#!/bin/sh\nexec sh %s" "$vd_path")" ] && hasnt "$vd" "^runcmd:" && hasnt "$vd" "^bootcmd:" && [ "$(grep -c "^    permissions: .0700.$" "$vd")" = 2 ]'
if command -v python3 >/dev/null 2>&1 && python3 -c 'import yaml' 2>/dev/null; then
	check "vendor-data: cloud-init's YAML gives the same script, paths and launcher" \
		python3 -c 'import sys, yaml
d = yaml.safe_load(open(sys.argv[1]))
w = d["write_files"]
ok = (set(d) == {"write_files"} and len(w) == 2 and w[0]["content"] == open(sys.argv[2]).read()
      and w[1]["path"] == "/var/lib/cloud/scripts/per-once/zerodesk-firstboot"
      and w[1]["content"] == "#!/bin/sh\nexec sh " + w[0]["path"] + "\n")
sys.exit(0 if ok else 1)' "$vd" "$fb"
else
	echo "skip - vendor-data through a YAML parser (needs python3 with PyYAML)"
fi
# write_files puts both in place; cloud-init runs the per-once script
# (its path moved under $R), offline
mkdir -p "$R$(dirname "$vd_path")" "$R$(dirname "$vd_once")"; cp "$R/vd-script" "$R$vd_path"; chmod 0700 "$R$vd_path"
sed -e "s#exec sh /#exec sh $R/#" "$R/vd-once" > "$R$vd_once"; chmod 0700 "$R$vd_once"
mkdir -p "$R/boot"; printf 'claim=%s\n' "$SECRET_CLAIM" > "$R/boot/zerodesk.txt"
FBSTATE=$R$(dirname "$vd_path"); fbrun "file://$R/no-network" "$R$vd_once"
again=$(sed -n 's/.*run it again later: sudo sh //p' "$R/out" | tail -n 1)
check "vendor-data, first boot fully offline: the command it says to run again exists, root's only" \
	eval 'rc_is 1 && [ "$again" = "$R$vd_path" ] && [ -f "$again" ] && [ "$(ls -ld "$FBSTATE" | cut -c1-10)" = "drwx------" ] && has "$FBSTATE/options" "claim=$SECRET_CLAIM"'
fbrel 0 "claim"; fbrun "file://$R/fbrel" "$again"
check "vendor-data, that command once the network is up: installs with the kept values, then nothing is left" \
	eval '[ "$again" = "$R$vd_path" ] && rc_is 0 && has "$R/fb-opts" "claim=$SECRET_CLAIM" && [ ! -e "$FBSTATE" ]'
FBSTATE=""

# --- r7: install.sh: an empty value is never the same as leaving a flag out
for c in '--options-file|' '--options-file=|=' '--https=|=' '--result-file=|=' '--claim=|='; do
	newroot
	f=${c%%|*}
	if [ "${c#*|}" = = ]; then set -- "$f"; else set -- "$f" ""; fi
	( cd "$R" && ZD_ASSUME_ROOT=1 sh "$inst" --result-file "$R/res" "$@" </dev/null ) > "$R/out" 2>&1; echo "rc=$?" > "$R/rc"
	set --
	check "install.sh: $f with an empty value: exit 2 bad_flags (never the defaults), the result file says so" \
		eval 'grep -q "^rc=2$" "$R/rc" && lines_are error "" "" unknown bad_flags && has "$R/out" "empty value" && has "$R/res" "^ZERODESK_ERROR=bad_flags$"'
done
newroot
mkdir -p "$R/rel5"; : > "$R/rel5/zerodesk"; printf 'touch "%s/sourced"\n' "$R" > "$R/rel5/hooks.sh"; cp "$inst" "$R/rel5/install.sh"
empty=""
( cd "$R" && ZD_ASSUME_ROOT=1 sh "$R/rel5/install.sh" --options-file="$empty" </dev/null ) > "$R/out" 2>&1; echo "rc=$?" > "$R/rc"
check "install.sh: --options-file=\"\$path\" with \$path empty: stops before anything runs (hooks.sh not loaded)" \
	eval 'grep -q "^rc=2$" "$R/rc" && lines_are error "" "" unknown bad_flags && [ ! -e "$R/sourced" ]'

# --- r7-27: the claim goes through the agent (zerodesk -claim, as the user,
# on standard input), never written by the installer
newroot
printf 'claim=%s\n' "$SECRET_CLAIM" > "$R/opts"
run "export ZD_INIT=systemd ZERODESK_USER=alice ZD_OPTS=\$R/opts; zd_setup install"
check "options: the claim is handed to 'zerodesk -claim' as the user, on its standard input, not on a command line" \
	eval 'rc_is 0 && has "$R/calls" "runuser -u alice -- env HOME=$R/home/alice /bin/sh -c exec \"\$@\" sh $stubs/zerodesk -claim" && [ "$(cat "$R/claim-stdin")" = "$SECRET_CLAIM" ] && hasnt "$R/calls" "$SECRET_CLAIM" && hasnt "$R/out" "$SECRET_CLAIM"'
newroot
printf 'claim=%s\ntailscale_authkey=%s\n' "$SECRET_CLAIM" "$SECRET_TS" > "$R/opts"
run "export ZD_INIT=systemd ZERODESK_USER=alice ZD_OPTS=\$R/opts ZD_SIGNIN_OUT=\$R/signin STUB_CLAIM_RC=1; zd_setup install; zd_outcome \$? \$R/signin"
check "options: 'zerodesk -claim' fails (a lock or write failure): exit 8 options_failed, its message shown, no claim.json from the installer, not started" \
	eval 'rc_is 8 && lines_are error "" "" unknown options_failed && has "$R/out" "zerodesk: claim.lock: no locks available" && has "$R/out" "could not store for .alice.: claim" && [ ! -e "$R/home/alice/.config/zerodesk/https/claim.json" ] && hasnt "$R/calls" "systemctl start" && hasnt "$R/calls" "systemctl enable" && hasnt "$R/out" "$SECRET_CLAIM"'

# --- r7-42: the Tailscale key and the tunnel token are checked with the
# device's own parsers (zerodesk -check-token) before anything is stored
newroot
printf 'claim=%s\ntailscale_authkey=%s\ncloudflare_tunnel_token=%s\nhttps=off\n' "$SECRET_CLAIM" "$SECRET_TS" "$SECRET_CF" > "$R/opts"
run "export ZD_INIT=systemd ZERODESK_USER=alice ZD_OPTS=\$R/opts; zd_setup install"
check "options: both values checked by 'zerodesk -check-token <kind>' as the user, each on its standard input" \
	eval 'rc_is 0 && has "$R/check-stdin" "^tailscale $SECRET_TS\$" && has "$R/check-stdin" "^cloudflare-tunnel $SECRET_CF\$" && has "$R/calls" "runuser -u alice -- env HOME=$R/home/alice /bin/sh -c exec \"\$@\" sh $stubs/zerodesk -check-token cloudflare-tunnel" && hasnt "$R/calls" "SECRET"'
for c in "cloudflare-tunnel|STUB_REFUSE=cloudflare-tunnel|--cloudflare-tunnel-token has a value this device would not take" \
	"tailscale|STUB_REFUSE=tailscale|--tailscale-authkey has a value this device would not take" \
	"no answer|STUB_CHECK_RC=2|--tailscale-authkey could not be checked"; do
	newroot
	printf 'claim=%s\ntailscale_authkey=%s\ncloudflare_tunnel_token=%s\nhttps=off\n' "$SECRET_CLAIM" "$SECRET_TS" "$SECRET_CF" > "$R/opts"
	e=${c#*|}; e=${e%%|*}
	run "export ZD_INIT=systemd ZERODESK_USER=alice ZD_OPTS=\$R/opts ZD_SIGNIN_OUT=\$R/signin $e; zd_setup install; zd_outcome \$? \$R/signin"
	check "options: the device refuses the value ($c): exit 8 options_failed, nothing written (no claim, keys, mode or account setting), not started" \
		eval 'rc_is 8 && lines_are error "" "" unknown options_failed && has "$R/out" "${c##*|}" && [ ! -e "$R/home/alice/.config" ] && [ ! -e "$R/etc/systemd/system/zerodesk.service.d/user.conf" ] && hasnt "$R/calls" "zerodesk -claim" && hasnt "$R/calls" "zerodesk -https" && hasnt "$R/calls" "systemctl" && hasnt "$R/out" "SECRET"'
done
newroot
printf 'tailscale_authkey=%s\n' "$SECRET_TS" > "$R/opts"
run "export ZD_INIT=systemd ZERODESK_USER=alice ZD_OPTS=\$R/opts STUB_REFUSE=tailscale; zd_apply_options alice; r=\$?; echo stored=\$zd_stored; (exit \$r)"
check "options: zd_apply_options on its own also checks first: refused, nothing stored" \
	eval 'rc_is 1 && has "$R/out" "^stored=$" && [ ! -e "$R/home/alice/.config/zerodesk/connectors/tailscale.json" ]'

# --- r7 (new): the shared statuses of 'zerodesk -https': 0 and 3 stored, 4
# (not in force: replaced by another change) not stored
for c in "0|0|https" "3|0|https" "4|1|" "1|1|"; do
	newroot
	printf 'claim=%s\nhttps=off\n' "$SECRET_CLAIM" > "$R/opts"
	h=${c%%|*} want=${c#*|}; want=${want%%|*} key=${c##*|}
	run "export ZD_INIT=systemd ZERODESK_USER=alice ZD_OPTS=\$R/opts STUB_HTTPS_RC=$h; zd_apply_options alice; r=\$?; echo \"stored=\$zd_stored\"; (exit \$r)"
	if [ "$want" = 0 ]; then
		check "options: 'zerodesk -https off' exits $h: the mode counts as stored" eval 'rc_is 0 && has "$R/out" "^stored= claim https$"'
	else
		check "options: 'zerodesk -https off' exits $h: not stored (only the claim is), the step fails, said so" \
			eval 'rc_is 1 && has "$R/out" "^stored= claim$" && has "$R/out" "could not store for .alice.: https=off" && { [ "$h" != 4 ] || has "$R/out" "not in force"; }'
	fi
done
newroot
printf 'https=off\n' > "$R/opts"
run "export ZD_INIT=systemd ZERODESK_USER=alice ZD_OPTS=\$R/opts ZD_SIGNIN_OUT=\$R/signin STUB_HTTPS_RC=4; zd_setup install; zd_outcome \$? \$R/signin"
check "options: the requested mode was replaced before it was confirmed (4): exit 8 options_failed, not started" \
	eval 'rc_is 8 && lines_are error "" "" unknown options_failed && hasnt "$R/calls" "systemctl start" && hasnt "$R/calls" "systemctl enable"'

if [ -n "${ZD_TEST_AGENT:-}" ] && [ "$(id -u)" != 0 ]; then
	# the real agent, its messages in German on purpose: nothing below may
	# depend on the caller's language (the run itself pins C)
	export LANG=de_DE.UTF-8 LC_ALL=de_DE.UTF-8
	CF_OK=$(sed -n 's/^ *"value": "\(eyJ[^"]*=\)",$/\1/p' "$here/../../../services/cert/testdata/token-vectors.json" | head -n 1)
	# abcdefgh passes the installer's own format check (zd_validate_options);
	# the Tailscale key goes to setup unchecked, so the device's check is
	# what refuses it
	for c in "abcdefgh|cloudflare_tunnel_token|--cloudflare-tunnel-token|zd_validate_options &&" "tskey-ab12|tailscale_authkey|--tailscale-authkey|"; do
		newroot
		printf 'claim=%s\n%s=%s\nhttps=off\n' "$SECRET_CLAIM" "$(echo "$c" | cut -d'|' -f2)" "${c%%|*}" > "$R/opts"
		run "export ZD_INIT=systemd ZERODESK_USER=alice ZD_OPTS=\$R/opts ZD_BIN=$ZD_TEST_AGENT ZD_SIGNIN_OUT=\$R/signin LC_ALL=C LANG=C LANGUAGE=; $(echo "$c" | cut -d'|' -f4) zd_setup install; zd_outcome \$? \$R/signin"
		check "options (real agent): the device refuses ${c%%|*} ($(echo "$c" | cut -d'|' -f3)): exit 8 options_failed, nothing written" \
			eval 'rc_is 8 && lines_are error "" "" unknown options_failed && has "$R/out" "$(echo "$c" | cut -d"|" -f3) has a value this device would not take" && [ ! -e "$R/home/alice/.config" ]'
	done
	newroot
	printf 'claim=%s\ncloudflare_tunnel_token=%s\ntailscale_authkey=%s\n' "$SECRET_CLAIM" "$CF_OK" "$SECRET_TS" > "$R/opts"
	cfg=$R/home/alice/.config/zerodesk
	run "export ZD_INIT=systemd ZERODESK_USER=alice ZD_OPTS=\$R/opts ZD_BIN=$ZD_TEST_AGENT LC_ALL=C LANG=C LANGUAGE=; zd_apply_options alice; r=\$?; echo \"stored=\$zd_stored\"; (exit \$r)"
	check "options (real agent): a tunnel token and a key the device takes are stored; the claim is written by the agent under claim.lock, 0600" \
		eval '[ -n "$CF_OK" ] && rc_is 0 && has "$R/out" "^stored= claim tailscale_authkey cloudflare_tunnel_token$" && has "$cfg/connectors/cloudflare-tunnel.json" "$CF_OK" && has "$cfg/https/claim.json" "\"code\":\"$SECRET_CLAIM\"" && mode600 "$cfg/https/claim.json" && [ -e "$cfg/https/claim.lock" ] && mode700 "$cfg/https"'
	newroot
	cfg=$R/home/alice/.config/zerodesk
	mkdir -p "$cfg/https/claim.lock"; chmod -R 0700 "$cfg"
	printf 'claim=%s\n' "$SECRET_CLAIM" > "$R/opts"
	run "export ZD_INIT=systemd ZERODESK_USER=alice ZD_OPTS=\$R/opts ZD_BIN=$ZD_TEST_AGENT ZD_SIGNIN_OUT=\$R/signin LC_ALL=C LANG=C LANGUAGE=; zd_setup install; zd_outcome \$? \$R/signin"
	check "options (real agent): claim.lock cannot be taken: the agent stores no claim, exit 8 options_failed, not started" \
		eval 'rc_is 8 && lines_are error "" "" unknown options_failed && [ ! -e "$cfg/https/claim.json" ] && hasnt "$R/calls" "systemctl start"'
	unset LANG LC_ALL
else
	echo "skip - check-token, -claim and its lock with the real agent (set ZD_TEST_AGENT to a built agent binary; not as root)"
fi

# --- r7-B7: the package scripts as built (gen-scripts.sh): a migration that
# fails stops apk's pre-install and leaves every service alone
pkgs=$tmp/pkg-scripts
sh "$here/../gen-scripts.sh" "$pkgs"
runpkg() { # runpkg <script> <args...>: that maintainer script, as the package manager runs it
	s=$1; shift
	( PATH=$R/sb:$stubs:$PATH ZD_ROOT=$R; export ZD_ROOT; sh "$pkgs/$s" "$@"; echo "rc=$?" ) > "$R/out" 2>&1
}
noln() { mkdir -p "$R/sb"; printf '#!/bin/sh\necho "ln: cannot link" >&2; exit 1\n' > "$R/sb/ln"; chmod +x "$R/sb/ln"; }
untouched() { # no service manager call that changes anything, no account setting written
	hasnt "$R/calls" "systemctl enable" && hasnt "$R/calls" "systemctl start" && hasnt "$R/calls" "systemctl disable" &&
	hasnt "$R/calls" "daemon-reload" && hasnt "$R/calls" "systemd-run" && hasnt "$R/calls" "rc-update" &&
	hasnt "$R/calls" "rc-service zerodesk start" && hasnt "$R/calls" "rc-service zerodesk stop" &&
	[ ! -e "$R/etc/systemd/system/zerodesk.service.d/user.conf" ] && [ ! -e "$R/etc/conf.d/zerodesk" ] && [ "$(cat "$R/state")" = active ]
}
newroot; initd_tar; rm -rf "$R/run/systemd"; mkdir -p "$R/run/openrc"; : > "$R/run/openrc/softlevel"
printf '\n# rc_need="localmount"\n' >> "$R/etc/init.d/zerodesk"; noln
runpkg apk-pre-install
check "apk pre-install: the changed tarball OpenRC script cannot be kept aside: fails (apk stops before writing /etc/init.d/zerodesk), the script and binary stay" \
	eval '! rc_is 0 && grep -q "^rc=[1-9]" "$R/out" && has "$R/etc/init.d/zerodesk" localmount && [ -e "$R/usr/local/bin/zerodesk" ] && has "$R/out" "is not installed"'
newroot; initd_tar; rm -rf "$R/run/systemd"
runpkg apk-pre-install
check "apk pre-install: the tarball's OpenRC script as written: moved out, 0" eval 'rc_is 0 && [ ! -e "$R/etc/init.d/zerodesk" ] && [ ! -e "$R/usr/local/bin/zerodesk" ]'
for p in "deb-postinst configure" "rpm-post 1" "arch-post-install"; do
	newroot; unit_tar nocopy; echo "LimitNOFILE=65536" >> "$R/$U"; noln
	echo active > "$R/state"
	runpkg $p
	check "$p: the tarball's changed unit cannot be kept aside: exits 0, the services untouched (the tarball's keeps running), said so" \
		eval 'rc_is 0 && untouched && has "$R/$U" LimitNOFILE && [ -L "$R/$W" ] && [ -e "$R/usr/local/bin/zerodesk" ] && has "$R/out" "service is NOT set up"'
done
newroot; initd_tar; rm -rf "$R/run/systemd"; mkdir -p "$R/run/openrc"; : > "$R/run/openrc/softlevel"
printf '\n# rc_need="localmount"\n' >> "$R/etc/init.d/zerodesk"; noln; echo active > "$R/state"
runpkg apk-post-install
check "apk post-install: the migration fails again: exits 0, OpenRC untouched" eval 'rc_is 0 && untouched && has "$R/etc/init.d/zerodesk" localmount'
newroot; unit_tar
runpkg deb-postinst configure
check "deb postinst: a migration that works: the package's service is set up and started" eval 'rc_is 0 && has "$R/calls" "systemctl enable" && [ ! -e "$R/$U" ]'

# --- r7-B6: a run is committed only once what install.sh stored is out of
# what is kept; a failed removal (a full disk) never arms the claim again
mkdir -p "$tmp/bin-full"
realmktemp=$(command -v mktemp)
printf '#!/bin/sh\n[ -e "$R/full" ] && case "$*" in *fbstate/*) echo "mktemp: No space left on device" >&2; exit 1 ;; esac\nexec %s "$@"\n' "$realmktemp" > "$tmp/bin-full/mktemp"; chmod +x "$tmp/bin-full/mktemp"
fbfull() { # fbrun with mktemp in the state folder failing while $R/full exists
	( PATH=$tmp/bin-full:$tmp/bin-fb:$stubs:$PATH ZD_BOOT_TXT=$R/boot/zerodesk.txt ZD_FIRSTBOOT_LOG=$R/fb.log ZD_FIRSTBOOT_STATE=$R/fbstate \
	  ZD_FIRSTBOOT_TRIES=1 ZD_FIRSTBOOT_BIN=$R/agent ZD_RELEASE_URL=$1 sh "$fb"; echo "rc=$?" ) > "$R/out" 2>&1
}
newroot
mkdir -p "$R/boot"; printf 'claim=%s\ntailscale_authkey=%s\nhttps=off\n' "$SECRET_CLAIM" "$SECRET_TS" > "$R/boot/zerodesk.txt"
# (install.sh fills the disk once it has written its result)
fbrel 8 "claim tailscale_authkey"
sed -i.bak -e '$d' "$R/fbrel/install.sh"; printf 'touch "%s/full"\nexit 8\n' "$R" >> "$R/fbrel/install.sh"
fbfull "file://$R/fbrel"
check "first boot: install.sh stored the claim, then the disk is full: what is kept cannot be changed, so inflight stays (the claim is still in options)" \
	eval 'rc_is 8 && [ -e "$R/fbstate/inflight" ] && has "$R/fbstate/options" "claim=" && has "$R/fb.log" "cannot all be taken out"'
fbrel 0 "tailscale_authkey https"; fbfull "file://$R/fbrel"
check "first boot run again, disk still full: the claim cannot be taken out, so nothing runs (install.sh not run again)" \
	eval 'rc_is 1 && [ "$(grep -c . "$R/fb-runs")" = 1 ] && [ -e "$R/fbstate/inflight" ] && has "$R/fb.log" "nothing is run until it can"'
rm -f "$R/full"; : > "$R/fb-opts"; fbfull "file://$R/fbrel"
check "first boot run again with space: the claim is taken out first, install.sh gets the rest, never the claim" \
	eval 'rc_is 0 && [ "$(grep -c . "$R/fb-runs")" = 2 ] && hasnt "$R/fb-opts" "claim=" && has "$R/fb-opts" "tailscale_authkey=" && [ ! -e "$R/fbstate" ]'

# --- r7 (new): a stored tunnel token gets cloudflared, also when install.sh
# stopped before installing it, until it is installed
newroot
mkdir -p "$R/boot"; printf 'cloudflare_tunnel_token=%s\nhttps=domain\ndomain=example.com\ncloudflare_dns_token=%s\n' "$SECRET_CF" "$SECRET_DNS" > "$R/boot/zerodesk.txt"
fbrel 8 "cloudflare_tunnel_token"; fbrun "file://$R/fbrel"
check "first boot: the tunnel token is stored, the mode is not (8): the token is out of options, noted as stored" \
	eval 'rc_is 8 && hasnt "$R/fbstate/options" "cloudflare_tunnel_token=" && has "$R/fbstate/options" "https=domain" && [ -e "$R/fbstate/tunnel" ]'
fbagent 1; : > "$R/calls"; fbrel 0 "https domain cloudflare_dns_token"; fbrun "file://$R/fbrel"
check "first boot run again: install.sh (without the token) succeeds, then cloudflared is installed by the agent; it fails: 9, only cloudflared left" \
	eval 'rc_is 9 && hasnt "$R/fb-opts" "cloudflare_tunnel_token=" && has "$R/calls" "agent -install-cloudflared" && [ "$(cat "$R/fbstate/stage")" = cloudflared ] && [ -e "$R/fbstate/tunnel" ] && [ ! -e "$R/fbstate/options" ]'
fbagent 0; : > "$R/calls"; fbrun "file://$R/github-unreachable"
check "first boot run again with GitHub unreachable: only cloudflared is left, so it is installed without the GitHub check; done" \
	eval 'rc_is 0 && has "$R/calls" "agent -install-cloudflared" && [ "$(grep -c . "$R/fb-runs")" = 2 ] && [ ! -e "$R/fbstate" ]'
newroot
mkdir -p "$R/boot"; printf 'cloudflare_tunnel_token=%s\nhttps=off\n' "$SECRET_CF" > "$R/boot/zerodesk.txt"
fbrel 8 "cloudflare_tunnel_token"; fbrun "file://$R/fbrel"
fbagent 0; : > "$R/calls"; fbrel 0 "https"; fbrun "file://$R/fbrel"
check "first boot run again, cloudflared installs at once: done, nothing kept" \
	eval 'rc_is 0 && has "$R/calls" "agent -install-cloudflared" && [ ! -e "$R/fbstate" ]'
newroot
mkdir -p "$R/boot"; printf 'claim=%s\n' "$SECRET_CLAIM" > "$R/boot/zerodesk.txt"
fbagent 0; fbrel 0 "claim"; fbrun "file://$R/fbrel"
check "first boot without a tunnel token: cloudflared is not asked for" eval 'rc_is 0 && hasnt "$R/calls" "install-cloudflared" && [ ! -e "$R/fbstate" ]'
newroot
mkdir -p "$R/boot"; printf 'claim=%s\n' "$SECRET_CLAIM" > "$R/boot/zerodesk.txt"
fbrun "file://$R/no-network"
check "first boot without network: the log gives the tries and the time it waited" eval 'rc_is 1 && has "$R/fb.log" "no network after 1 tries (1 min)"'

# --- 13 (live): the generated restart script waits for a held dpkg lock
if [ "$(id -u)" = 0 ] && [ -d /proc/self/fd ] && [ -d /var/lib/dpkg ]; then
	R=$tmp/live; mkdir -p "$R/bin"; export R
	printf '#!/bin/sh\necho "$(date +%%s) systemctl $*" >> "$R/calls"\n' > "$R/bin/systemctl"; chmod +x "$R/bin/systemctl"
	( . "$hooks"; zd_restart_script "$R/s.sh" )
	touch /var/lib/dpkg/lock
	sh -c 'exec 9</var/lib/dpkg/lock; sleep 5' &
	holder=$!
	t0=$(date +%s)
	PATH=$R/bin:$PATH sh "$R/s.sh" systemd /usr/bin/zerodesk >/dev/null 2>&1
	wait "$holder" 2>/dev/null
	t=$(awk '/try-restart/ { print $1; exit }' "$R/calls")
	if [ -n "$t" ] && [ $((t - t0)) -ge 4 ] && [ ! -e "$R/s.sh" ]; then ok "restart script waited $((t - t0))s for the dpkg lock, then restarted"
	else bad "restart script did not wait for the dpkg lock" "$(cat "$R/calls")"; fi
else
	echo "skip - restart script against a held dpkg lock (needs root on a dpkg system)"
fi

echo "$pass passed, $fail failed"
[ "$fail" = 0 ]
