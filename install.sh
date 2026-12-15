#!/bin/sh
# curl -fsSL https://raw.githubusercontent.com/71zone/herdr-hive/main/install.sh | sh
# curl -fsSL https://raw.githubusercontent.com/71zone/herdr-hive/main/install.sh | sh -s -- --skill omp
# Options: --skill omp|claude|DIR, -h, --help
# HIVE_VERSION: release tag (default: latest)
# HIVE_INSTALL_DIR: destination (default: ~/.local/bin)
# HIVE_REPO: repository (default: 71zone/herdr-hive)
# HIVE_DOWNLOAD_BASE: trusted mirror root (default: https://github.com)
set -eu

die() { echo "install.sh: $*" >&2; exit 1; }
skill=
while [ "$#" -gt 0 ]; do
	case $1 in
	--skill) skill=${2:?--skill needs omp, claude or a directory}; shift 2 ;;
	-h|--help) echo 'Usage: sh install.sh [--skill omp|claude|DIR]'; exit 0 ;;
	*) die "unknown argument $1" ;;
	esac
done

case $(uname -s) in
Darwin) os=darwin ;;
Linux) os=linux ;;
*) die "unsupported OS $(uname -s): hive runs on macOS and Linux" ;;
esac
case $(uname -m) in
arm64|aarch64) arch=arm64 ;;
x86_64|amd64) arch=amd64 ;;
*) die "unsupported CPU $(uname -m)" ;;
esac

command -v curl >/dev/null || die 'curl is required'
command -v tar >/dev/null || die 'tar is required'
if command -v sha256sum >/dev/null; then
	sha256() { sha256sum "$1"; }
elif command -v shasum >/dev/null; then
	sha256() { shasum -a 256 "$1"; }
else
	die 'sha256sum or shasum is required'
fi

base=${HIVE_DOWNLOAD_BASE:-https://github.com}
releases="${base%/}/${HIVE_REPO:-71zone/herdr-hive}/releases"
tag=${HIVE_VERSION:-}
if [ -z "$tag" ]; then
	latest=$(curl -qfsLI -o /dev/null -w '%{url_effective}' "$releases/latest") || die "cannot read $releases/latest"
	# GitHub redirects latest to the tag page.
	case $latest in
	*/releases/tag/*) tag=${latest##*/releases/tag/} ;;
	*) die 'latest release has no tag' ;;
	esac
fi
case $tag in ''|.|..|*[!a-zA-Z0-9._+-]*) die "invalid release tag: $tag" ;; esac

name="hive_${tag#v}_${os}_${arch}.tar.gz"
dir=${HIVE_INSTALL_DIR:-$HOME/.local/bin}
mkdir -p "$dir"
# Stage beside the destination so the final rename stays on one filesystem.
tmp=$(mktemp -d "$dir/.hive.XXXXXXXX")
trap 'rm -rf "$tmp"' EXIT
trap 'exit 1' INT TERM HUP
fetch() {
	url="$releases/download/$tag/$1"
	status=$(curl -qfsL -o "$tmp/$1" -w '%{http_code}' "$url") || {
		[ "$status" != 404 ] || die "release $tag has no $1 (the release may still be building; try again in a few minutes)"
		die "cannot download $url"
	}
}

echo "installing hive $tag ($os/$arch)"
fetch "$name"
fetch checksums.txt
want=$(awk -v n="$name" '$2 == n || $2 == "*" n { print $1 }' "$tmp/checksums.txt")
[ -n "$want" ] || die "checksums.txt has no entry for $name"
sum=$(sha256 "$tmp/$name")
[ "${sum%% *}" = "$want" ] || die "checksum mismatch for $name: refusing to install"

tar -xzf "$tmp/$name" -C "$tmp" hive
chmod 0755 "$tmp/hive"
mv -f "$tmp/hive" "$dir/hive"
echo "installed $dir/hive"
case ":$PATH:" in
*":$dir:"*) ;;
*) echo "note: $dir is not in your PATH. Add this to your shell profile:  export PATH=\"$dir:\$PATH\"" ;;
esac
if [ -n "$skill" ]; then "$dir/hive" skill install --to "$skill"; fi
