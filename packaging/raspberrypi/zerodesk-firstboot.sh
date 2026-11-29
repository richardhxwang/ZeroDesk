#!/bin/sh
# First boot of a Raspberry Pi card prepared on one computer: Raspberry Pi
# Imager wrote Raspberry Pi OS (user and Wi-Fi from its OS customisation),
# and zerodesk.cc's "Add a device" gave a zerodesk.txt that was copied onto
# the boot partition. This reads it, deletes it straight away, waits for the
# network and installs ZeroDesk with those values. The zerodesk.cc tab that
# made the file signs in by itself once the device posts its claim.
#
# zerodesk.txt: key=value lines, '#' comments. Keys (all optional):
#   claim, tailscale_authkey, cloudflare_tunnel_token,
#   https (zerodesk|off|domain|server), domain, cloudflare_dns_token, cert_server,
#   user (the account ZeroDesk runs as; default: the one Imager created)
# Values never reach a command line or the log.
#
# Run by cloud-init (vendor-data next to Imager's user-data) or by hand:
#   sudo sh zerodesk-firstboot.sh
set -u
ZD_RELEASES=${ZD_RELEASE_URL:-https://github.com/richardhxwang/ZeroDesk/releases/latest/download}
LOG=${ZD_FIRSTBOOT_LOG:-/var/log/zerodesk-firstboot.log}
log() { echo "zerodesk-firstboot: $*" | tee -a "$LOG" >&2; }

txt=""
for f in ${ZD_BOOT_TXT:-/boot/firmware/zerodesk.txt /boot/zerodesk.txt}; do
	[ -f "$f" ] && { txt=$f; break; }
done
[ -n "$txt" ] || { log "no zerodesk.txt on the boot partition; nothing to do"; exit 0; }

opts=$(mktemp "${TMPDIR:-/tmp}/zerodesk-opts.XXXXXX") || exit 1
chmod 0600 "$opts"
trap 'rm -f "$opts"' EXIT
user=""
# only the known keys, without CR (the file may come from Windows)
tr -d '\r' < "$txt" | while IFS= read -r line; do
	case "$line" in
		''|'#'*) continue ;;
	esac
	k=${line%%=*}; v=${line#*=}
	k=$(echo "$k" | tr -d ' \t' | tr A-Z a-z)
	case "$k" in
		claim|tailscale_authkey|cloudflare_tunnel_token|https|domain|cloudflare_dns_token|cert_server|user)
			printf '%s=%s\n' "$k" "$v" >> "$opts" ;;
	esac
done
# the secrets are in the 0600 file now; the copy on the FAT boot partition
# (readable by anyone with the card) goes
rm -f "$txt"
sync
log "read and removed $txt"
user=$(sed -n 's/^user=//p' "$opts" | tail -n 1)
sed -i '/^user=/d' "$opts" 2>/dev/null || { grep -v '^user=' "$opts" > "$opts.x"; mv "$opts.x" "$opts"; chmod 0600 "$opts"; }

# the network (Wi-Fi from Imager) may take a while on the first boot
i=0
until curl -fsS -o /dev/null --max-time 10 "$ZD_RELEASES/install.sh" 2>/dev/null; do
	i=$((i + 1))
	[ "$i" -ge 60 ] && { log "no network after 10 minutes; run this script again later"; exit 1; }
	sleep 10
done
inst=$(mktemp "${TMPDIR:-/tmp}/zerodesk-install.XXXXXX") || exit 1
curl -fsSL --retry 3 -o "$inst" "$ZD_RELEASES/install.sh" || { log "download failed"; exit 1; }
sh "$inst" --yes --options-file "$opts" ${user:+--user "$user"} >> "$LOG" 2>&1
rc=$?
rm -f "$inst"
log "install finished with status $rc (see $LOG)"
exit "$rc"
