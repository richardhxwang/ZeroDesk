#!/bin/sh
# Writes vendor-data, with zerodesk-firstboot.sh in it, to standard output:
#   sh packaging/raspberrypi/make-vendor-data.sh > packaging/raspberrypi/vendor-data
#   cp packaging/raspberrypi/vendor-data services/cert/web/vendor-data
# packaging/linux/tests/hooks_test.sh checks that vendor-data is what this
# makes (services/cert's tests, that the site serves the same bytes).
#
# It starts the script from cloud-init's scripts-per-once folder, not with
# runcmd: user-data's cloud-config is merged over vendor-data's, key by key,
# and Raspberry Pi Imager's user-data has a runcmd of its own (with SSH on,
# for example), which would replace this one. Imager writes no write_files.
set -e
here=$(cd "$(dirname "$0")" && pwd)
cat <<'EOF'
#cloud-config
# For the boot partition of a Raspberry Pi OS card, next to the user-data
# that Raspberry Pi Imager writes (cloud-init's NoCloud datasource reads
# both). It carries zerodesk-firstboot.sh: cloud-init writes it to
# /var/lib/zerodesk-firstboot, which needs no network, and runs it once
# (from /var/lib/cloud/scripts/per-once: Imager's user-data may have a
# runcmd of its own, which would replace one here). It reads zerodesk.txt
# from the same partition, deletes it and installs ZeroDesk; when that
# cannot finish (no network yet, for example) it says so in
# /var/log/zerodesk-firstboot.log, and this runs it again:
#   sudo sh /var/lib/zerodesk-firstboot/zerodesk-firstboot.sh
# Made by packaging/raspberrypi/make-vendor-data.sh; do not edit by hand.
write_files:
  - path: /var/lib/zerodesk-firstboot/zerodesk-firstboot.sh
    owner: root:root
    permissions: '0700'
    content: |
EOF
# a block scalar: each line indented, empty lines left empty
sed -e '/./s/^/      /' "$here/zerodesk-firstboot.sh"
cat <<'EOF'
  - path: /var/lib/cloud/scripts/per-once/zerodesk-firstboot
    owner: root:root
    permissions: '0700'
    content: |
      #!/bin/sh
      exec sh /var/lib/zerodesk-firstboot/zerodesk-firstboot.sh
EOF
