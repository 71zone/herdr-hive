#!/bin/sh
# hive installer. Installs the latest release of hive (macOS and Linux).
#
#   curl -fsSL https://raw.githubusercontent.com/71zone/herdr-hive/main/install.sh | sh
#   curl -fsSL .../install.sh | sh -s -- --skill omp     # also install the agent skill
#
# GITHUB_TOKEN, GH_TOKEN or `gh auth login` are optional: they lift GitHub's
# anonymous API rate limit.
#
# Environment:
#   HIVE_VERSION      install this tag (for example v0.2.0) instead of the latest
#   HIVE_INSTALL_DIR  target directory (default: ~/.local/bin)
#   HIVE_REPO, HIVE_UPDATE_API  other repo or API root (mirrors, tests)
set -eu

REPO=${HIVE_REPO:-71zone/herdr-hive}
API=${HIVE_UPDATE_API:-https://api.github.com}
DIR=${HIVE_INSTALL_DIR:-$HOME/.local/bin}
SKILL=

while [ $# -gt 0 ]; do
	case $1 in
	--skill)
		SKILL=${2:?--skill needs omp, claude or a directory}
		shift 2
		;;
	-h | --help)
		sed -n '2,14p' "$0" 2>/dev/null || true
		exit 0
		;;
	*)
		echo "install.sh: unknown argument $1" >&2
		exit 2
		;;
	esac
done

die() {
	echo "install.sh: $*" >&2
	exit 1
}

case $(uname -s) in
Darwin) os=darwin ;;
Linux) os=linux ;;
*) die "unsupported OS $(uname -s): hive runs on macOS and Linux" ;;
esac
case $(uname -m) in
arm64 | aarch64) arch=arm64 ;;
x86_64 | amd64) arch=amd64 ;;
*) die "unsupported CPU $(uname -m)" ;;
esac

command -v curl >/dev/null 2>&1 || die "curl is required"
command -v tar >/dev/null 2>&1 || die "tar is required"
if command -v sha256sum >/dev/null 2>&1; then
	sha256() { sha256sum "$1" | cut -d' ' -f1; }
elif command -v shasum >/dev/null 2>&1; then
	sha256() { shasum -a 256 "$1" | cut -d' ' -f1; }
else
	die "sha256sum or shasum is required"
fi

TOKEN=${GITHUB_TOKEN:-${GH_TOKEN:-}}
if [ -z "$TOKEN" ] && command -v gh >/dev/null 2>&1; then
	TOKEN=$(gh auth token 2>/dev/null || true)
fi

# fetch URL ACCEPT OUTFILE
fetch() {
	if [ -n "$TOKEN" ]; then
		curl -fsSL -H "Accept: $2" -H "Authorization: Bearer $TOKEN" -o "$3" "$1"
	else
		curl -fsSL -H "Accept: $2" -o "$3" "$1"
	fi
}

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT INT TERM

if [ -n "${HIVE_VERSION:-}" ]; then
	rel_url="$API/repos/$REPO/releases/tags/$HIVE_VERSION"
else
	rel_url="$API/repos/$REPO/releases/latest"
fi
fetch "$rel_url" application/vnd.github+json "$tmp/release.json" ||
	die "cannot read $rel_url (rate limited? set GITHUB_TOKEN or run 'gh auth login')"

# One field per line, so this works for pretty and compact JSON without jq.
tr ',{}' '\n' <"$tmp/release.json" >"$tmp/release.lines"
tag=$(sed -n 's/.*"tag_name"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' "$tmp/release.lines" | head -n 1)
[ -n "$tag" ] || die "release has no tag_name"
ver=${tag#v}

# asset_url NAME: the API URL of the asset called NAME ("url" comes before "name" in each asset).
asset_url() {
	awk -v n="$1" '
		/"url"[[:space:]]*:[[:space:]]*"[^"]*\/releases\/assets\/[0-9]+"/ { match($0, /https?:[^"]*/); u = substr($0, RSTART, RLENGTH) }
		$0 ~ "\"name\"[[:space:]]*:[[:space:]]*\"" n "\"" { print u; exit }
	' "$tmp/release.lines"
}

name="hive_${ver}_${os}_${arch}.tar.gz"
url=$(asset_url "$name")
[ -n "$url" ] || die "release $tag has no build $name (the release may still be building; try again in a few minutes)"
sums_url=$(asset_url checksums.txt)
[ -n "$sums_url" ] || die "release $tag has no checksums.txt"

echo "installing hive $tag ($os/$arch)"
fetch "$sums_url" application/octet-stream "$tmp/checksums.txt"
fetch "$url" application/octet-stream "$tmp/$name"

want=$(awk -v n="$name" '$2 == n || $2 == "*" n { print $1 }' "$tmp/checksums.txt")
[ -n "$want" ] || die "checksums.txt has no entry for $name"
[ "$(sha256 "$tmp/$name")" = "$want" ] || die "checksum mismatch for $name: refusing to install"

tar -xzf "$tmp/$name" -C "$tmp" hive
mkdir -p "$DIR"
chmod 0755 "$tmp/hive"
mv -f "$tmp/hive" "$DIR/.hive.new"
mv -f "$DIR/.hive.new" "$DIR/hive"
echo "installed $DIR/hive"

case ":$PATH:" in
*":$DIR:"*) ;;
*) echo "note: $DIR is not in your PATH. Add this to your shell profile:  export PATH=\"$DIR:\$PATH\"" ;;
esac

if [ -n "$SKILL" ]; then
	"$DIR/hive" skill install --to "$SKILL"
fi
echo "update later with: hive update"
