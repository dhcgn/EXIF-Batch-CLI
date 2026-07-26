// Package testutil provides shared test helpers.
package testutil

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// BuildFixture reads a flat relative-path listing (as produced by
// scripts/Export-FolderStructure.ps1: forward-slash relative paths, one
// per line, directories suffixed with "/") and materializes it as empty
// files and directories under a fresh temp directory, returning its root.
//
// Used by tests that want realistic messy real-world filenames (for
// exercising date/pattern parsing) without any real photo content. If
// listingPath doesn't exist — e.g. the script hasn't been run in this
// checkout — the calling test is skipped rather than failed, since this is
// a supplementary realism check, not required for core coverage.
func BuildFixture(t *testing.T, listingPath string) string {
	t.Helper()

	f, err := os.Open(listingPath)
	if err != nil {
		if os.IsNotExist(err) {
			t.Skipf("fixture listing %s not found (run scripts/Export-FolderStructure.ps1 first) — skipping", listingPath)
		}
		t.Fatalf("opening %s: %v", listingPath, err)
	}
	defer f.Close()

	root := t.TempDir()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimRight(scanner.Text(), "\r")
		if line == "" {
			continue
		}

		isDir := strings.HasSuffix(line, "/")
		rel := strings.TrimSuffix(line, "/")
		rel = filepath.FromSlash(rel)
		target := filepath.Join(root, rel)

		if isDir {
			if err := os.MkdirAll(target, 0o755); err != nil {
				t.Fatalf("creating dir %s: %v", target, err)
			}
			continue
		}

		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			t.Fatalf("creating parent dir for %s: %v", target, err)
		}
		if err := os.WriteFile(target, []byte{}, 0o644); err != nil {
			t.Fatalf("creating file %s: %v", target, err)
		}
	}
	if err := scanner.Err(); err != nil {
		t.Fatalf("reading %s: %v", listingPath, err)
	}

	return root
}
