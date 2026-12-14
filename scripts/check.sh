#!/bin/sh
# Run the CI quality gates locally, offline: scripts/check.sh
# CI runs this same script. Any failing gate makes it exit non-zero.
set -u
cd "$(dirname "$0")/.." || exit 1

export GOFLAGS=-mod=vendor GOPROXY=off GOTOOLCHAIN=local
fail=0

gate() {
	name=$1
	shift
	if out=$("$@" 2>&1); then
		echo "ok   $name"
	else
		echo "FAIL $name"
		printf '%s\n' "$out" | sed 's/^/     /'
		fail=1
	fi
}

# shellcheck disable=SC2046 # one argument per tracked file
unformatted=$(gofmt -l $(git ls-files '*.go' ':!:vendor/') 2>&1)
if [ -z "$unformatted" ]; then
	echo "ok   gofmt"
else
	echo "FAIL gofmt (run gofmt -w on these)"
	printf '%s\n' "$unformatted" | sed 's/^/     /'
	fail=1
fi
gate "go vet" go vet -p 2 ./...

# The tests run the way the CI runner sees them: a fresh one-commit copy of the
# files a commit would hold (no ignored or local state), an empty HOME, no git
# config or identity, no herdr/hive environment, UTC, and a PATH with only the
# Go toolchain, git and the system directories (no herdr, omp or agy). The Go
# build cache is shared only to keep the run fast; it does not change results.
# shellcheck disable=SC2329 # invoked through gate
hermetic_test() {
	tmp=$(mktemp -d) || return 1
	mkdir "$tmp/home" "$tmp/src"
	git ls-files -co --exclude-standard | while IFS= read -r f; do
		[ -e "$f" ] || continue
		mkdir -p "$tmp/src/$(dirname "$f")" && cp -p "$f" "$tmp/src/$f"
	done
	hpath="$(go env GOROOT)/bin:$(dirname "$(command -v git)"):/usr/bin:/bin"
	gocache=$(go env GOCACHE)
	(
		cd "$tmp/src" &&
			env -i PATH="$hpath" HOME="$tmp/home" GIT_CONFIG_NOSYSTEM=1 GIT_CONFIG_GLOBAL=/dev/null \
				sh -c 'git init -q && git add -A && git -c user.name=check -c user.email=check@example.com commit -q -m snapshot' &&
			env -i PATH="$hpath" HOME="$tmp/home" GOCACHE="$gocache" TZ=UTC \
				GIT_CONFIG_NOSYSTEM=1 GIT_CONFIG_GLOBAL=/dev/null \
				GOFLAGS=-mod=vendor GOPROXY=off GOTOOLCHAIN=local \
				go test -race -count=1 -p 2 ./...
	)
	rc=$?
	rm -rf "$tmp"
	return "$rc"
}
gate "go test -race (hermetic)" hermetic_test

if command -v shellcheck >/dev/null 2>&1; then
	gate shellcheck shellcheck install.sh scripts/dist.sh scripts/check.sh
else
	echo "skip shellcheck (not installed)"
fi

# golangci-lint is not vendored and CI installs nothing over the network,
# so the linter runs only where it is already installed.
if command -v golangci-lint >/dev/null 2>&1; then
	gate golangci-lint golangci-lint run
else
	echo "skip golangci-lint (not installed)"
fi

exit $fail
