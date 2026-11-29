#!/bin/sh
# First boot of a Raspberry Pi card prepared on one computer: Raspberry Pi
# Imager wrote Raspberry Pi OS (user and Wi-Fi from its OS customisation),
# and zerodesk.cc's "Add a device" gave a zerodesk.txt that was copied onto
# the boot partition. This moves its values into a folder only root can
# read, deletes zerodesk.txt, waits for the network and installs ZeroDesk
# with those values. The zerodesk.cc tab that made the file signs in by
# itself once the device posts its claim.
#
# zerodesk.txt: key=value lines, '#' comments. Keys (all optional):
#   claim, tailscale_authkey, cloudflare_tunnel_token,
#   https (zerodesk|off|domain|server), domain, cloudflare_dns_token, cert_server,
#   user (the account ZeroDesk runs as; default: the one Imager created)
# Values never reach a command line or the log, and neither does the
# one-time sign-in link or code the install prints.
#
# When the install fails (no network yet, say), the values and this script
# stay in /var/lib/zerodesk-firstboot (0700, root's) and running it again
# picks them up:
#   sudo sh /var/lib/zerodesk-firstboot/zerodesk-firstboot.sh
# They are deleted once the install succeeded.
#
# Run by cloud-init (vendor-data next to Imager's user-data) or by hand:
#   sudo sh zerodesk-firstboot.sh
# (ZD_BOOT_TXT, ZD_FIRSTBOOT_LOG, ZD_FIRSTBOOT_STATE, ZD_FIRSTBOOT_TRIES and
# ZD_RELEASE_URL only exist for packaging/linux/tests/hooks_test.sh.)
set -u
umask 077
ZD_RELEASES=${ZD_RELEASE_URL:-https://github.com/richardhxwang/ZeroDesk/releases/latest/download}
LOG=${ZD_FIRSTBOOT_LOG:-/var/log/zerodesk-firstboot.log}
STATE=${ZD_FIRSTBOOT_STATE:-/var/lib/zerodesk-firstboot}
TRIES=${ZD_FIRSTBOOT_TRIES:-60}
log() { echo "zerodesk-firstboot: $*" | tee -a "$LOG" >&2; }
again="run it again later: sudo sh $STATE/zerodesk-firstboot.sh"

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
		case "$k" in
			claim|tailscale_authkey|cloudflare_tunnel_token|https|domain|cloudflare_dns_token|cert_server|user)
				printf '%s=%s\n' "$k" "$v" >> "$new" ;;
		esac
	done
	mv -f "$new" "$opts" || { rm -f "$new"; log "cannot write $opts"; exit 1; }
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
# this script next to them, for running it again after a failure
if [ -f "$0" ] && [ "$0" != "$STATE/zerodesk-firstboot.sh" ]; then
	cp "$0" "$STATE/zerodesk-firstboot.sh" 2>/dev/null
fi

# install.sh gets the values except user= (a flag of its own) in a file of its own
inst="" run="" out=""
trap 'rm -f "$inst" "$run" "$out"' EXIT
user=$(sed -n 's/^user=//p' "$opts" | tail -n 1)
run=$(mktemp "$STATE/run.XXXXXX") && grep -v '^user=' "$opts" > "$run"
[ -n "$run" ] && [ -f "$run" ] || { log "cannot write in $STATE"; exit 1; }

# the network (Wi-Fi from Imager) may take a while on the first boot
i=0
until curl -fsS -o /dev/null --max-time 10 "$ZD_RELEASES/install.sh" 2>/dev/null; do
	i=$((i + 1))
	[ "$i" -ge "$TRIES" ] && { log "no network after $((TRIES * 10 / 60)) minutes; $again"; exit 1; }
	sleep 10
done
inst=$(mktemp "${TMPDIR:-/tmp}/zerodesk-install.XXXXXX") || exit 1
curl -fsSL --retry 3 -o "$inst" "$ZD_RELEASES/install.sh" || { log "download failed; $again"; exit 1; }
out=$(mktemp "$STATE/out.XXXXXX") || exit 1
sh "$inst" --yes --options-file "$run" ${user:+--user "$user"} > "$out" 2>&1
rc=$?
# into the log without what signs in: the one-time link and the code (the
# lines that carry them, whatever their language), and any /q/ link
url=$(sed -n 's/^ZERODESK_SIGNIN_URL=//p' "$out" | tail -n 1)
code=$(sed -n 's/^ZERODESK_CODE=//p' "$out" | tail -n 1)
{
	if [ -n "$url" ] && [ -n "$code" ]; then grep -vF -e "$url" -e "$code" "$out"
	elif [ -n "$url" ]; then grep -vF -e "$url" "$out"
	elif [ -n "$code" ]; then grep -vF -e "$code" "$out"
	else cat "$out"
	fi
} | sed -e 's#/q/[A-Za-z0-9_-]*#/q/(removed)#g' >> "$LOG"
[ -n "$url" ] && echo "ZERODESK_SIGNIN_URL=(removed)" >> "$LOG"
[ -n "$code" ] && echo "ZERODESK_CODE=(removed)" >> "$LOG"
if [ "$rc" = 0 ] || [ "$rc" = 6 ]; then
	# installed and running (6: HTTPS came later than the install waited)
	rm -rf "$STATE"
	log "install finished with status $rc (see $LOG)"
else
	log "install finished with status $rc (see $LOG); the values stay in $STATE: $again"
fi
exit "$rc"
