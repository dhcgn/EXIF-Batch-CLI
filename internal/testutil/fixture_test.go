package testutil

import (
	"os"
	"path/filepath"
	"testing"
)

func TestBuildFixture_CreatesFilesAndDirs(t *testing.T) {
	listing := filepath.Join(t.TempDir(), "listing.txt")
	content := "2019-03-01 Lakeside/\n" +
		"2019-03-01 Lakeside/VID_20190301_192045.mp4\n" +
		"empty-folder/\n" +
		"top-level.jpg\n"
	if err := os.WriteFile(listing, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	root := BuildFixture(t, listing)

	assertFile(t, filepath.Join(root, "2019-03-01 Lakeside", "VID_20190301_192045.mp4"))
	assertDir(t, filepath.Join(root, "2019-03-01 Lakeside"))
	assertDir(t, filepath.Join(root, "empty-folder"))
	assertFile(t, filepath.Join(root, "top-level.jpg"))
}

func TestBuildFixture_SkipsWhenListingMissing(t *testing.T) {
	skipped := false
	ok := t.Run("sub", func(t *testing.T) {
		// t.Skipf calls runtime.Goexit(), which unwinds the goroutine but
		// still runs deferred calls — that's the only point after Skipf
		// where t.Skipped() can be observed.
		defer func() { skipped = t.Skipped() }()
		BuildFixture(t, filepath.Join(t.TempDir(), "does-not-exist.txt"))
	})
	if !ok {
		t.Fatal("subtest should not have failed")
	}
	if !skipped {
		t.Error("expected BuildFixture to call t.Skip() for a missing listing file")
	}
}

func assertFile(t *testing.T, path string) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("expected file %s to exist: %v", path, err)
	}
	if info.IsDir() {
		t.Errorf("expected %s to be a file, got a directory", path)
	}
}

func assertDir(t *testing.T, path string) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("expected dir %s to exist: %v", path, err)
	}
	if !info.IsDir() {
		t.Errorf("expected %s to be a directory", path)
	}
}
