#!/bin/sh
# Build every release asset offline: scripts/dist.sh VERSION
# Only vendor/ and the local Go toolchain are used. The network is never touched.
set -eu

VERSION=${1:?usage: scripts/dist.sh VERSION}
VERSION=${VERSION#v}
cd "$(dirname "$0")/.."

export CGO_ENABLED=0 GOFLAGS=-mod=vendor GOPROXY=off GOTOOLCHAIN=local
OUT=dist
rm -rf "$OUT"
mkdir -p "$OUT"

# Keep in sync with README.md and the asset lookup in cmd/hive/update.go and install.sh.
for target in darwin/arm64 darwin/amd64 linux/amd64 linux/arm64; do
	os=${target%/*}
	arch=${target#*/}
	stage=$(mktemp -d)
	GOOS=$os GOARCH=$arch go build -trimpath -buildvcs=false \
		-ldflags "-s -w -X main.version=$VERSION" -o "$stage/hive" ./cmd/hive
	touch -t 198001010000 "$stage/hive"
	tar -C "$stage" -cf - hive | gzip -n >"$OUT/hive_${VERSION}_${os}_${arch}.tar.gz"
	rm -rf "$stage"
done

cd "$OUT"
if command -v sha256sum >/dev/null 2>&1; then
	sha256sum ./*.tar.gz | sed 's# \./# #' >checksums.txt
else
	shasum -a 256 ./*.tar.gz | sed 's# \./# #' >checksums.txt
fi
cat checksums.txt
