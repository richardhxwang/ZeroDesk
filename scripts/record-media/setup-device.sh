#!/bin/sh
# Prepare a fresh Debian/Ubuntu machine (for example an LXD container) for the
# Linux recordings: a user account, a headless labwc session with wayvnc and
# wlr-randr, gio (to open desktop apps), flatpak with Flathub and a few small
# GUI apps, some ordinary files in the home folder, and ZeroDesk installed
# the way users install it.
#
#   sudo sh setup-device.sh <user> [--desktop] [--apps "<flatpak id> ..."]
#
# --desktop   also install the headless Wayland session (labwc + wayvnc)
# --apps      Flathub apps to install for <user> before recording (needs --desktop)
#
# Run as root inside the machine. Only for a throwaway test machine: it
# creates the account with a random password and enables lingering for it.
set -eu

user=${1:?usage: setup-device.sh <user> [--desktop] [--apps "<ids>"]}
shift
desktop=no
apps=""
while [ $# -gt 0 ]; do
	case "$1" in
	--desktop) desktop=yes ;;
	--apps) apps=$2; shift ;;
	*) echo "unknown option $1" >&2; exit 2 ;;
	esac
	shift
done

export DEBIAN_FRONTEND=noninteractive
apt-get update -qq
apt-get install -y -qq curl ca-certificates sudo dbus-user-session locales tree git >/dev/null

# English UTF-8 locale for readable app text
sed -i 's/^# *en_US.UTF-8/en_US.UTF-8/' /etc/locale.gen 2>/dev/null || true
locale-gen en_US.UTF-8 >/dev/null 2>&1 || true
update-locale LANG=en_US.UTF-8 >/dev/null 2>&1 || true

if ! id "$user" >/dev/null 2>&1; then
	useradd -m -s /bin/bash "$user"
	echo "$user:$(head -c 18 /dev/urandom | base64)" | chpasswd
fi
usermod -aG sudo "$user"
loginctl enable-linger "$user"
uid=$(id -u "$user")
home=$(getent passwd "$user" | cut -d: -f6)

# ordinary files a person might have (no personal data)
as_user() { su - "$user" -c "$1"; }
as_user 'mkdir -p Documents Downloads Pictures Music Projects/weather-station Desktop
cat > Documents/notes.md <<EOF
# Notes

- Back up the photo library on Sunday
- Renew the domain before March
- Try the new Flathub apps
EOF
cat > Documents/shopping-list.txt <<EOF
Coffee beans
Oat milk
Batteries (AA)
Light bulbs
EOF
printf "date,temperature,humidity\n2026-11-24,18.2,61\n2026-11-25,17.6,64\n2026-11-26,16.9,70\n2026-11-27,18.8,58\n2026-11-28,19.4,55\n" > Documents/temperatures.csv
cat > Projects/weather-station/README.md <<EOF
# Weather station

Reads the temperature and humidity every ten minutes and keeps a CSV log.
EOF
cat > Projects/weather-station/main.py <<EOF
import csv, datetime, random

def read_sensor():
    return round(random.uniform(15, 22), 1), random.randint(50, 75)

with open("log.csv", "a", newline="") as f:
    t, h = read_sensor()
    csv.writer(f).writerow([datetime.date.today(), t, h])
EOF
cd Projects/weather-station && git init -q -b main && git -c user.name=Alex -c user.email=alex@example.com add . && git -c user.name=Alex -c user.email=alex@example.com commit -qm "Read the temperature"'

if [ "$desktop" = yes ]; then
	apt-get install -y -qq labwc wayvnc wlr-randr swaybg foot fonts-noto-core \
		flatpak xdg-desktop-portal-wlr libglib2.0-bin >/dev/null
	# inside the session: a plain background, apps opened maximized, a light foot
	as_user 'mkdir -p ~/.config/labwc ~/.config/systemd/user ~/.config/foot
printf "swaybg -c d9cdb8 -m solid_color >/dev/null 2>&1 &\n" > ~/.config/labwc/autostart
printf "[main]\nfont=monospace:size=11\n[colors]\nbackground=fbfaf7\nforeground=2b2b2b\n" > ~/.config/foot/foot.ini
cat > ~/.config/labwc/rc.xml <<EOF
<?xml version="1.0"?>
<labwc_config>
  <windowRules>
    <!-- apps open maximized, so they read well in a small window -->
    <windowRule identifier="*"><action name="Maximize"/></windowRule>
  </windowRules>
</labwc_config>
EOF'
	# a headless wlroots session (HEADLESS-1) that the Linux desktop window shows
	cat > "$home/.config/systemd/user/labwc-headless.service" <<EOF
[Unit]
Description=Headless labwc session for ZeroDesk's Linux desktop window

[Service]
Environment=WLR_BACKENDS=headless
Environment=WLR_RENDERER=pixman
Environment=WLR_LIBINPUT_NO_DEVICES=1
Environment=XDG_CURRENT_DESKTOP=labwc
ExecStart=/usr/bin/labwc
Restart=on-failure

[Install]
WantedBy=default.target
EOF
	# foot's client and server entries add nothing to Apps: hide them for this user
	mkdir -p "$home/.local/share/applications"
	for d in footclient foot-server; do
		[ -f "/usr/share/applications/$d.desktop" ] || continue
		sed '/^\[Desktop Entry\]/a NoDisplay=true' "/usr/share/applications/$d.desktop" > "$home/.local/share/applications/$d.desktop"
	done
	chown -R "$user:" "$home/.config" "$home/.local"
	# the user manager needs a moment after enable-linger
	for _ in 1 2 3 4 5 6 7 8 9 10; do
		[ -S "/run/user/$uid/bus" ] && break
		sleep 1
	done
	su - "$user" -c "XDG_RUNTIME_DIR=/run/user/$uid systemctl --user daemon-reload && XDG_RUNTIME_DIR=/run/user/$uid systemctl --user enable --now labwc-headless.service"
	su - "$user" -c 'flatpak remote-add --user --if-not-exists flathub https://dl.flathub.org/repo/flathub.flatpakrepo'
	for a in $apps; do
		su - "$user" -c "flatpak install --user -y --noninteractive flathub $a" >/dev/null
	done
fi

# ZeroDesk, the way the README installs it
curl -fsSL https://zerodesk.cc/install | sh -s -- --https=off --yes --user "$user" | grep '^ZERODESK_STATUS\|^ZERODESK_ERROR'
