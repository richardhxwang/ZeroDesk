#!/bin/sh
# First boot of a Raspberry Pi card prepared on one computer: Raspberry Pi
# Imager wrote Raspberry Pi OS (user and Wi-Fi from its OS customisation),
# and zerodesk.cc's "Add a device" gave a zerodesk.txt and a vendor-data
# that were copied onto the boot partition. This moves the values of
# zerodesk.txt into a folder only root can read, deletes zerodesk.txt, waits
# for the network and installs ZeroDesk with those values. The zerodesk.cc
# tab that made the file signs in by itself once the device posts its claim.
#
# vendor-data carries this script (packaging/raspberrypi/make-vendor-data.sh
# puts it there): cloud-init writes it to /var/lib/zerodesk-firstboot before
# anything needs the network, then runs it once. So it is there to run
# again also when the first boot had no network at all.
#
# zerodesk.txt: key=value lines, '#' comments. Keys (all optional):
#   claim, tailscale_authkey, cloudflare_tunnel_token,
#   https (zerodesk|off|domain|server), domain, cloudflare_dns_token, cert_server,
#   user (the account ZeroDesk runs as; default: the one Imager created)
# Values never reach a command line or the log. The log gets install.sh's
# own messages ("zerodesk: …" lines on its standard error, which never carry
# a value) and, from its result file, only its status, error and
# reachability: never the one-time sign-in link or code.
#
# When the install does not finish (no network yet, say), what is left to do
# stays in /var/lib/zerodesk-firstboot (0700, root's) and running it again
# does that, and only that:
#   sudo sh /var/lib/zerodesk-firstboot/zerodesk-firstboot.sh
#   options  the values not stored for the account yet: a value install.sh
#            stored is taken out, so it is never stored twice (a claim the
#            zerodesk.cc tab has used is never armed again)
#   stage    "cloudflared" once everything but cloudflared (for the
#            Cloudflare Tunnel) is installed: a run again only installs it
#   inflight there while install.sh runs; found at the start, the run before
#            stopped part-way (a power cut), so the claim may be stored and
#            used already and is not passed again
# The folder is deleted once nothing is left to do.
#
# Run by cloud-init (vendor-data) or by hand: sudo sh zerodesk-firstboot.sh
# (ZD_BOOT_TXT, ZD_FIRSTBOOT_LOG, ZD_FIRSTBOOT_STATE, ZD_FIRSTBOOT_TRIES,
# ZD_FIRSTBOOT_BIN and ZD_RELEASE_URL only exist for
# packaging/linux/tests/hooks_test.sh.)
set -u
umask 077
ZD_RELEASES=${ZD_RELEASE_URL:-https://github.com/richardhxwang/ZeroDesk/releases/latest/download}
LOG=${ZD_FIRSTBOOT_LOG:-/var/log/zerodesk-firstboot.log}
STATE=${ZD_FIRSTBOOT_STATE:-/var/lib/zerodesk-firstboot}
TRIES=${ZD_FIRSTBOOT_TRIES:-60}
log() { echo "zerodesk-firstboot: $*" | tee -a "$LOG" >&2; }
again="run it again later: sudo sh $STATE/zerodesk-firstboot.sh"
KEYS="claim tailscale_authkey cloudflare_tunnel_token https domain cloudflare_dns_token cert_server"

txt=""
for f in ${ZD_BOOT_TXT:-/boot/firmware/zerodesk.txt /boot/zerodesk.txt}; do
	[ -f "$f" ] && { txt=$f; break; }
done

opts=$STATE/options
mkdir -p "$STATE" && chmod 0700 "$STATE" || { log "cannot create $STATE"; exit 1; }
if [ -n "$txt" ]; then
	# only the known keys, without CR (the file may come from Windows)
	new=$(mktemp "$STATE/options.XXXXXX") || { log "cannot write in $STATE"; exit 1; }
	tr -d '\r' < "$txt" | while IFS= read -r line; do
		case "$line" in
			''|'#'*) continue ;;
		esac
		k=${line%%=*}; v=${line#*=}
		k=$(echo "$k" | tr -d ' \t' | tr A-Z a-z)
		case " $KEYS user " in
			*" $k "*) printf '%s=%s\n' "$k" "$v" >> "$new" ;;
		esac
	done
	mv -f "$new" "$opts" || { rm -f "$new"; log "cannot write $opts"; exit 1; }
	# a new zerodesk.txt starts over
	rm -f "$STATE/stage" "$STATE/inflight"
	# the values are in root's folder now; the copy on the FAT boot partition
	# (readable by anyone with the card) goes
	rm -f "$txt"
	sync
	log "moved the values of $txt to $STATE and removed it"
elif [ -f "$opts" ]; then
	log "using the values kept in $STATE from an earlier run"
else
	log "no zerodesk.txt on the boot partition; nothing to do"
	exit 0
fi
# this script next to them, for running it again (vendor-data put it there
# already; a copy run by hand puts itself there)
if [ -f "$0" ] && [ "$0" != "$STATE/zerodesk-firstboot.sh" ]; then
	cp "$0" "$STATE/zerodesk-firstboot.sh" 2>/dev/null
fi

# drop <key>: takes a value out of the kept ones
drop() {
	d=$(mktemp "$STATE/options.XXXXXX") || return 1
	grep -v "^$1=" "$opts" > "$d"
	mv -f "$d" "$opts" || { rm -f "$d"; return 1; }
}
# keep_log <file>: the lines of install.sh's (or the agent's) standard error
# that are its own messages, into the log; any /q/ link in them removed
keep_log() {
	grep '^zerodesk: ' "$1" 2>/dev/null | sed -e 's#/q/[A-Za-z0-9_-]*#/q/(removed)#g' >> "$LOG"
}

inst="" run="" err="" res=""
trap 'rm -f "$inst" "$run" "$err" "$res"' EXIT

if [ -f "$STATE/inflight" ]; then
	if grep -q '^claim=' "$opts"; then
		drop claim
		log "the run before stopped part-way, so the claim may be in use already and is not stored again; the zerodesk.cc tab may not sign in by itself: sign in with sudo zerodesk -signin-link"
	fi
	rm -f "$STATE/inflight"
fi
stage=install
[ "$(cat "$STATE/stage" 2>/dev/null)" = cloudflared ] && stage=cloudflared

# the network (Wi-Fi from Imager) may take a while on the first boot
i=0
until curl -fsS -o /dev/null --max-time 10 "$ZD_RELEASES/install.sh" 2>/dev/null; do
	i=$((i + 1))
	[ "$i" -ge "$TRIES" ] && { log "no network after $((TRIES * 10 / 60)) minutes; $again"; exit 1; }
	sleep 10
done
err=$(mktemp "$STATE/err.XXXXXX") || exit 1

if [ "$stage" = cloudflared ]; then
	# ZeroDesk is installed and running; the agent installs cloudflared (as
	# root), and starts the tunnel by itself once it is there
	bin=${ZD_FIRSTBOOT_BIN:-}
	[ -n "$bin" ] || for b in /usr/local/bin/zerodesk /usr/bin/zerodesk; do [ -x "$b" ] && { bin=$b; break; }; done
	[ -n "$bin" ] || { log "ZeroDesk is not installed any more; remove $STATE/stage to install it again"; exit 1; }
	log "installing cloudflared for the Cloudflare Tunnel (everything else is installed)"
	"$bin" -install-cloudflared > "$err" 2>&1
	rc=$?
	keep_log "$err"
	if [ "$rc" = 0 ]; then
		rm -rf "$STATE"
		log "cloudflared is installed; the Cloudflare Tunnel starts within a few minutes"
		exit 0
	fi
	log "cloudflared could not be installed (status $rc); $again"
	exit 9
fi

# install.sh gets the values except user= (a flag of its own) in a file of its own
user=$(sed -n 's/^user=//p' "$opts" | tail -n 1)
run=$(mktemp "$STATE/run.XXXXXX") && grep -v '^user=' "$opts" > "$run"
[ -n "$run" ] && [ -f "$run" ] || { log "cannot write in $STATE"; exit 1; }
res=$(mktemp "$STATE/result.XXXXXX") || exit 1
inst=$(mktemp "${TMPDIR:-/tmp}/zerodesk-install.XXXXXX") || exit 1
curl -fsSL --retry 3 -o "$inst" "$ZD_RELEASES/install.sh" || { log "download failed; $again"; exit 1; }
: > "$STATE/inflight"
# its standard output (the sign-in lines, which sign in) goes nowhere
sh "$inst" --yes --start --options-file "$run" --result-file "$res" ${user:+--user "$user"} > /dev/null 2> "$err"
rc=$?
keep_log "$err"
r_get() { sed -n "s/^$1=//p" "$res" | tail -n 1; }
status=$(r_get ZERODESK_STATUS) code=$(r_get ZERODESK_ERROR) reach=$(r_get ZERODESK_REACHABLE) stored=$(r_get ZERODESK_STORED)
case "$status" in ok|error) ;; *) status="" ;; esac
case "$code" in *[!a-z_]*) code=other ;; esac
case "$reach" in yes|no|unknown) ;; *) reach=unknown ;; esac
if [ -n "$status" ]; then
	log "install.sh: status=$status error=${code:-none} reachable=$reach"
	for k in $stored; do
		case " $KEYS " in *" $k "*) drop "$k" ;; esac
	done
	rm -f "$STATE/inflight"
elif [ "$rc" = 1 ] || [ "$rc" = 2 ] || [ "$rc" = 3 ]; then
	# no result, from a step before anything is stored
	rm -f "$STATE/inflight"
fi
# (no result otherwise: inflight stays, and the claim is not passed again)

case "$rc" in
	0|6)
		# installed and running (6: HTTPS came later than the install waited)
		rm -rf "$STATE"
		log "install finished with status $rc (see $LOG)" ;;
	7)
		# running with the values; only the one-time link, never shown here, is missing
		rm -rf "$STATE"
		log "install finished with status 7: ZeroDesk runs, but made no sign-in link; the zerodesk.cc tab signs in with the claim, or: sudo zerodesk -signin-link" ;;
	9)
		echo cloudflared > "$STATE/stage"
		log "install finished with status 9: ZeroDesk runs, only cloudflared for the Cloudflare Tunnel is not installed yet; $again" ;;
	*)
		log "install finished with status $rc (see $LOG); what is left stays in $STATE: $again" ;;
esac
exit "$rc"
