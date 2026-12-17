package scan

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sergio-m/diskreport/internal/model"
)

func writeFile(t *testing.T, path string, size int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, make([]byte, size), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestRunTotals(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "a.txt"), 1000)
	writeFile(t, filepath.Join(dir, "sub", "b.txt"), 2000)
	writeFile(t, filepath.Join(dir, "sub", "deep", "c.txt"), 500)

	snap, err := Run(dir, Options{Apparent: true})
	if err != nil {
		t.Fatal(err)
	}
	if snap.Totals.Size != 3500 {
		t.Errorf("size = %d, want 3500", snap.Totals.Size)
	}
	if snap.Totals.Disk != 3500 {
		t.Errorf("disk = %d, want 3500 with --apparent", snap.Totals.Disk)
	}
	if snap.Totals.Files != 3 {
		t.Errorf("files = %d, want 3", snap.Totals.Files)
	}
	if snap.Totals.Dirs != 3 {
		t.Errorf("dirs = %d, want 3", snap.Totals.Dirs)
	}
	if snap.Tree == nil || len(snap.Tree.Children) != 2 {
		t.Fatalf("root children = %v, want 2", snap.Tree)
	}
	if snap.Tree.Children[0].Name != "sub" {
		t.Errorf("children not sorted by size: first = %q", snap.Tree.Children[0].Name)
	}
	if snap.Tree.Children[0].Size != 2500 {
		t.Errorf("sub size = %d, want 2500", snap.Tree.Children[0].Size)
	}
}

func TestHardlinksCountedOnce(t *testing.T) {
	dir := t.TempDir()
	orig := filepath.Join(dir, "orig.bin")
	writeFile(t, orig, 4096)
	if err := os.Link(orig, filepath.Join(dir, "link.bin")); err != nil {
		t.Skipf("hardlinks unsupported: %v", err)
	}

	snap, err := Run(dir, Options{Apparent: true})
	if err != nil {
		t.Fatal(err)
	}
	if snap.Totals.Size != 4096 {
		t.Errorf("size = %d, want 4096 (hardlink counted once)", snap.Totals.Size)
	}
	if snap.Totals.Files != 1 {
		t.Errorf("files = %d, want 1", snap.Totals.Files)
	}
}

func TestExcludes(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "keep.txt"), 100)
	writeFile(t, filepath.Join(dir, "node_modules", "dep.js"), 900)
	writeFile(t, filepath.Join(dir, "skip.iso"), 900)

	snap, err := Run(dir, Options{Apparent: true, Excludes: []string{"node_modules", "*.iso"}})
	if err != nil {
		t.Fatal(err)
	}
	if snap.Totals.Size != 100 {
		t.Errorf("size = %d, want 100", snap.Totals.Size)
	}
	if snap.Totals.Dirs != 1 {
		t.Errorf("dirs = %d, want 1", snap.Totals.Dirs)
	}
}

func TestSymlinksNotFollowed(t *testing.T) {
	dir := t.TempDir()
	outside := t.TempDir()
	writeFile(t, filepath.Join(outside, "big.bin"), 10000)
	writeFile(t, filepath.Join(dir, "small.txt"), 10)
	if err := os.Symlink(outside, filepath.Join(dir, "link")); err != nil {
		t.Skipf("symlinks unsupported: %v", err)
	}

	snap, err := Run(dir, Options{Apparent: true})
	if err != nil {
		t.Fatal(err)
	}
	if snap.Totals.Size > 100 {
		t.Errorf("size = %d, symlinked directory was followed", snap.Totals.Size)
	}
}

func TestVolumeReported(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "a.txt"), 10)

	snap, err := Run(dir, Options{Apparent: true})
	if err != nil {
		t.Fatal(err)
	}
	if snap.Volume == nil {
		t.Skip("volume info unavailable on this platform")
	}
	v := snap.Volume
	if v.Total <= 0 {
		t.Errorf("total = %d, want > 0", v.Total)
	}
	if v.Used < 0 || v.Free < 0 || v.Avail < 0 {
		t.Errorf("negative volume field: %+v", v)
	}
	if v.Used+v.Free != v.Total {
		t.Errorf("used %d + free %d != total %d", v.Used, v.Free, v.Total)
	}
	if v.Avail > v.Free {
		t.Errorf("avail %d exceeds free %d", v.Avail, v.Free)
	}
}

func TestSortKeys(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "b", "x"), 100)
	writeFile(t, filepath.Join(dir, "a", "x"), 300)

	snap, err := Run(dir, Options{Apparent: true})
	if err != nil {
		t.Fatal(err)
	}
	snap.Tree.Sort(model.SortName, false)
	if snap.Tree.Children[0].Name != "a" {
		t.Errorf("name sort first = %q, want a", snap.Tree.Children[0].Name)
	}
	snap.Tree.Sort(model.SortSize, true)
	if snap.Tree.Children[0].Name != "a" {
		t.Errorf("size sort first = %q, want a", snap.Tree.Children[0].Name)
	}
}
