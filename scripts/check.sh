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
gate "go vet" go vet ./...
gate "go test -race" go test -race -count=1 -p 2 ./...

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
