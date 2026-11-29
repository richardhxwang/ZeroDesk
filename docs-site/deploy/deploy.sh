#!/bin/sh
# Builds the site and publishes it as a new release on the server.
#   deploy/deploy.sh <ssh-target>          build, upload, switch to it
#   deploy/deploy.sh <ssh-target> --rollback   switch back to the previous release
# The server keeps the last 5 releases in /srv/zerodesk-docs/releases.
set -eu
target=${1:?usage: deploy/deploy.sh <ssh-target> [--rollback]}
ssh_opts="-o ConnectTimeout=10 -o ServerAliveInterval=5 -o ServerAliveCountMax=3"
root=/srv/zerodesk-docs
cd "$(dirname "$0")/.."

if [ "${2:-}" = "--rollback" ]; then
  ssh $ssh_opts "$target" "set -eu
    cur=\$(readlink $root/current)
    prev=\$(ls -1d $root/releases/* | grep -vx \"\$cur\" | awk -v c=\"\$cur\" '\$0 < c' | tail -1)
    [ -n \"\$prev\" ] || { echo 'no earlier release' >&2; exit 1; }
    ln -sfn \"\$prev\" $root/current.new && mv -T $root/current.new $root/current
    echo \"now serving \$prev\""
  exit 0
fi

npm ci --no-audit --no-fund
npx vitepress build
release=$root/releases/$(date -u +%Y%m%dT%H%M%SZ)-$(git rev-parse --short HEAD)
ssh $ssh_opts "$target" "mkdir -p $release"
rsync -a --delete -e "ssh $ssh_opts" .vitepress/dist/ "$target:$release/"
ssh $ssh_opts "$target" "set -eu
  chmod -R a+rX $release
  ln -sfn $release $root/current.new && mv -T $root/current.new $root/current
  ls -1d $root/releases/* | head -n -5 | xargs -r rm -rf
  echo \"now serving $release\""
