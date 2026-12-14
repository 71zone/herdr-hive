package main

import (
	"os"
	"testing"
)

// mustWriteFile and mustMkdirAll fail the test on a broken fixture, so a
// setup error does not show up later as a confusing assertion failure.
func mustWriteFile(t testing.TB, path string, data []byte, perm os.FileMode) {
	t.Helper()
	if err := os.WriteFile(path, data, perm); err != nil {
		t.Fatal(err)
	}
}

func mustMkdirAll(t testing.TB, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
}
