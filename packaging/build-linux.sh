#!/usr/bin/env bash
# Build ZeroDesk for generic Linux (any machine but the CardputerZero), full
# edition, amd64 and arm64, into dist/:
#   zerodesk-linux_<version>-<rev>_<arch>.deb            Debian, Ubuntu
#   zerodesk-linux-<version>-<rev>.<arch>.rpm            Fedora, RHEL family, openSUSE
#   zerodesk-linux_<version>-r<rev>_<arch>.apk           Alpine (unsigned: apk add --allow-untrusted)
#   zerodesk-linux-<version>-<rev>-<arch>.pkg.tar.zst    Arch Linux
#   zerodesk-linux-<version>-<rev>-linux-<arch>.tar.gz   anything else (install.sh)
#   SHA256SUMS-linux
#
# The UI is NOT built here: agent/web must already hold the current build
# (cd ui && pnpm install --frozen-lockfile && pnpm build). The agent is
# compiled from a snapshot of agent/ taken at the start, so a UI rebuild or an
# edit running at the same time cannot end up half in the binary.
#
# Needs: Go. nfpm (pinned below) is fetched and built with Go.
# Usage: packaging/build-linux.sh <version> [revision=1]
set -euo pipefail
cd "$(dirname "$0")/.."
root=$PWD
VERSION="${1:?usage: packaging/build-linux.sh <version> [revision]}"
REV="${2:-1}"
NFPM_VERSION=v2.41.0
ARCHES="amd64 arm64"

case "$REV" in
	''|*[!0-9]*) echo "revision must be a number (apk and pacman allow nothing else): $REV" >&2; exit 1 ;;
esac
if [ ! -f agent/web/index.html ]; then
	echo "agent/web/index.html is missing: build the UI first (cd ui && pnpm build)" >&2
	exit 1
fi
echo "UI in agent/web built $(date -r agent/web/index.html '+%Y-%m-%d %H:%M' 2>/dev/null || stat -c %y agent/web/index.html)"

pkg="$root/packaging/linux"
build="$pkg/build"
[ -n "$build" ] && [ "${build#"$root"/}" = packaging/linux/build ] && rm -rf "$build"
mkdir -p "$build/scripts" "$build/bin" dist

snap=$(mktemp -d "${TMPDIR:-/tmp}/zerodesk-agent.XXXXXX")
trap 'rm -rf "$snap"' EXIT
tar -C agent --exclude ./build -cf - . | tar -C "$snap" -xf -

for arch in $ARCHES; do
	mkdir -p "$build/$arch"
	(cd "$snap" && GOOS=linux GOARCH=$arch CGO_ENABLED=0 go build -trimpath \
		-ldflags="-s -w -X main.version=$VERSION" -o "$build/$arch/zerodesk" .)
done

# maintainer scripts: hooks.sh plus the init system the package ships a
# service for (ZD_INIT) and the one call for that format's step
sh "$pkg/gen-scripts.sh" "$build/scripts"

GOBIN="$build/bin" go install "github.com/goreleaser/nfpm/v2/cmd/nfpm@$NFPM_VERSION"
nfpm="$build/bin/nfpm"

if tar --version 2>/dev/null | grep -q GNU; then
	owner=(--owner=0 --group=0 --numeric-owner)
else
	# bsdtar (macOS): no extended attributes or AppleDouble files either
	owner=(--uid 0 --gid 0 --uname root --gname root --no-xattrs --no-mac-metadata --no-acls)
fi

for arch in $ARCHES; do
	for p in deb rpm apk archlinux; do
		(cd "$pkg" && ZERODESK_ARCH=$arch ZERODESK_VERSION=$VERSION ZERODESK_RELEASE=$REV \
			"$nfpm" package --config nfpm.yaml --packager "$p" --target "$root/dist/")
	done

	name="zerodesk-linux-$VERSION-$REV-linux-$arch"
	stage="$build/tar/$name"
	mkdir -p "$stage"
	cp "$build/$arch/zerodesk" "$stage/zerodesk"
	cp "$pkg/zerodesk.service" "$pkg/zerodesk.openrc" "$pkg/hooks.sh" "$pkg/README.md" "$stage/"
	cp "$pkg/install.sh" "$pkg/uninstall.sh" "$stage/"
	cp LICENSE THIRD_PARTY_NOTICES.md "$stage/"
	chmod 0755 "$stage/zerodesk" "$stage/install.sh" "$stage/uninstall.sh" "$stage/zerodesk.openrc"
	chmod 0644 "$stage/zerodesk.service" "$stage/hooks.sh" "$stage/README.md" "$stage/LICENSE" "$stage/THIRD_PARTY_NOTICES.md"
	COPYFILE_DISABLE=1 tar -C "$build/tar" "${owner[@]}" -czf "dist/$name.tar.gz" "$name"
	# a name without the version, for the piped installer:
	# releases/download/v0.5.0-beta/zerodesk-linux-<arch>.tar.gz
	cp "dist/$name.tar.gz" "dist/zerodesk-linux-$arch.tar.gz"
done
# releases/download/v0.5.0-beta/install.sh (curl ... | sudo sh -s -- ...), and the
# Raspberry Pi first-boot script it is fetched by
cp "$pkg/install.sh" dist/install.sh
cp "$root/packaging/raspberrypi/zerodesk-firstboot.sh" dist/zerodesk-firstboot.sh
cp "$root/packaging/raspberrypi/vendor-data" dist/vendor-data # zerodesk.cc also serves it

(cd dist && {
	{ ls | grep -E "^zerodesk-linux[-_]${VERSION//./\\.}-r?${REV}[._-]"; ls zerodesk-linux-amd64.tar.gz zerodesk-linux-arm64.tar.gz install.sh zerodesk-firstboot.sh vendor-data 2>/dev/null; } | while read -r f; do
		if command -v sha256sum >/dev/null 2>&1; then sha256sum "$f"; else shasum -a 256 "$f"; fi
	done
} > SHA256SUMS-linux)
ls -l dist/ | grep -E "zerodesk-linux|SHA256SUMS-linux"
