package scanner

import (
	"path/filepath"
	"testing"

	"github.com/dhcgn/EXIF-Batch-CLI/internal/testutil"
)

// TestWalk_RealisticProdDataFixture exercises the full scanner against the
// flat listing scripts/Export-FolderStructure.ps1 produced from the real
// tree.txt (prod-data/ is gitignored — this is a supplementary realism
// check, not required for core coverage, and skips itself via
// testutil.BuildFixture if the listing hasn't been generated).
func TestWalk_RealisticProdDataFixture(t *testing.T) {
	listing := filepath.Join("..", "..", "prod-data", "prod-folder-file-structure.txt")
	root := testutil.BuildFixture(t, listing)

	s := testScanner(t, nil, nil)
	folders := collect(t, s, root)

	if len(folders) == 0 {
		t.Fatal("expected at least one folder from the real fixture")
	}

	var totalFiles, datedFiles int
	for _, fc := range folders {
		if fc.Err != nil {
			t.Errorf("folder %s: unexpected read error: %v", fc.Path, fc.Err)
		}
		for _, f := range fc.Files {
			totalFiles++
			if f.ProposedDate != nil {
				datedFiles++
			}
		}
	}

	if totalFiles == 0 {
		t.Fatal("expected at least one supported file in the real fixture")
	}
	t.Logf("processed %d folders, %d files, %d with a resolved date (%.1f%%)",
		len(folders), totalFiles, datedFiles, 100*float64(datedFiles)/float64(totalFiles))

	if datedFiles == 0 {
		t.Error("expected at least some real-world files to get a resolved date")
	}
}
