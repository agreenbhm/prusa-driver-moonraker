#!/bin/sh
# usage: pack-module.sh <version> <bundle-dir> <out-dir>
#
# Lays the Moonraker driver module out as a release and packs it: module.yaml
# (module/driver.yaml) at the root, a binary per platform named
# moonraker_<GOOS>_<GOARCH>, the settings page under ui/, and checksums.txt over
# all of them. That directory is what `prusa-connect module add -from` and
# `core.modules_local` read, and the .tar.gz of it is what
# POST /api/v1/modules installs from a URL with its sha256.
#
# <bundle-dir> is a built module/ui/dist. Its module.yaml is the page's own
# manifest, so the driver's replaces it.
#
# Writes <out-dir>/moonraker/ and
# <out-dir>/moonraker-driver-module_<version>.tar.gz,
# and prints the archive's sha256 last.
#
# Env overrides:
#   PLATFORMS   default "linux_amd64 linux_arm64"
set -eu

[ "$#" -eq 3 ] || {
	echo "usage: $0 <version> <bundle-dir> <out-dir>" >&2
	exit 2
}

version=$1
bundle=$2
out=$3
platforms=${PLATFORMS:-linux_amd64 linux_arm64}
root=$(cd "$(dirname "$0")/.." && pwd)

[ -f "$bundle/ui/index.js" ] || {
	echo "pack-module: $bundle/ui/index.js is missing; build module/ui first" >&2
	exit 1
}

manifest_version=$(sed -n 's/^version:[[:space:]]*//p' "$root/module/driver.yaml" | head -n 1 | sed 's/[[:space:]]*$//; s/^"//; s/"$//')
[ "$manifest_version" = "$version" ] || {
	echo "pack-module: the version is $version but module/driver.yaml says ${manifest_version:-nothing}" >&2
	exit 1
}

mkdir -p "$out"
out=$(cd "$out" && pwd)
release=$out/moonraker
rm -rf "$release"
mkdir -p "$release"

cp -R "$bundle"/. "$release"/
cp "$root/module/driver.yaml" "$release/module.yaml"

for platform in $platforms; do
	goos=${platform%_*}
	goarch=${platform#*_}
	binary=$release/moonraker_$platform
	(cd "$root" && CGO_ENABLED=0 GOOS=$goos GOARCH=$goarch go build -trimpath \
		-ldflags "-s -w -X main.version=$version" -o "$binary" ./driver/cmd/moonraker-module)
	# The host launches this file, so it keeps its executable bit in the archive.
	chmod +x "$binary"
done

sh "$root/prusa-connect/extensions/scripts/write-checksums.sh" "$release"

archive=$out/moonraker-driver-module_$version.tar.gz
# Packed by entry name, like the page's own archive: no "./" entries.
(cd "$release" && tar -czf "$archive" -- *)

if command -v sha256sum >/dev/null 2>&1; then
	sha256sum "$archive" | awk '{print $1}'
else
	shasum -a 256 "$archive" | awk '{print $1}'
fi
