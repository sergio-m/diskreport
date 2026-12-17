package compare

import (
	"testing"
	"time"

	"github.com/sergio-m/diskreport/internal/model"
)

func snap(root string, disk int64, tree *model.Node) *model.Snapshot {
	return &model.Snapshot{
		Version: model.FormatVersion,
		Root:    root,
		Created: time.Now(),
		Totals:  model.Totals{Disk: disk},
		Tree:    tree,
	}
}

func dir(name string, disk int64, kids ...*model.Node) *model.Node {
	return &model.Node{Name: name, Dir: true, Disk: disk, Children: kids}
}

func file(name string, disk int64) *model.Node {
	return &model.Node{Name: name, Disk: disk, Files: 1}
}

func TestDiffFreedGrownNewRemoved(t *testing.T) {
	before := snap("/x", 1000, dir("x", 1000,
		dir("cache", 600, file("a.bin", 600)),
		file("keep.txt", 400),
	))
	after := snap("/x", 700, dir("x", 700,
		dir("cache", 100, file("a.bin", 100)),
		file("keep.txt", 400),
		file("new.log", 200),
	))

	r := Diff(before, after)
	if r.Delta != -300 {
		t.Errorf("delta = %d, want -300", r.Delta)
	}
	if r.Freed != 500 {
		t.Errorf("freed = %d, want 500", r.Freed)
	}
	if r.Added != 200 {
		t.Errorf("added = %d, want 200", r.Added)
	}
	if r.NewPaths != 1 {
		t.Errorf("new paths = %d, want 1", r.NewPaths)
	}
	if r.RemovedPaths != 0 {
		t.Errorf("removed paths = %d, want 0", r.RemovedPaths)
	}

	freed := r.TopFreed(5)
	if len(freed) != 1 || freed[0].Path != "cache" {
		t.Fatalf("top freed = %+v, want cache only", freed)
	}
	if freed[0].Delta != -500 {
		t.Errorf("cache delta = %d, want -500", freed[0].Delta)
	}

	grown := r.TopGrown(5)
	if len(grown) != 1 || grown[0].Path != "new.log" {
		t.Fatalf("top grown = %+v, want new.log", grown)
	}
}

func TestDiffRemovedSubtree(t *testing.T) {
	before := snap("/x", 900, dir("x", 900,
		dir("gone", 900, file("big.iso", 900)),
	))
	after := snap("/x", 0, dir("x", 0))

	r := Diff(before, after)
	if r.RemovedPaths != 2 {
		t.Errorf("removed paths = %d, want 2", r.RemovedPaths)
	}
	freed := r.TopFreed(5)
	if len(freed) != 1 || freed[0].Path != "gone" {
		t.Fatalf("top freed = %+v, want only gone (child suppressed)", freed)
	}
	if freed[0].Kind != "removed" {
		t.Errorf("kind = %q, want removed", freed[0].Kind)
	}
}

func TestDiffIdentical(t *testing.T) {
	tree := func() *model.Node {
		return dir("x", 100, file("a", 100))
	}
	r := Diff(snap("/x", 100, tree()), snap("/x", 100, tree()))
	if r.Delta != 0 || len(r.Changes) != 0 {
		t.Errorf("expected no changes, got delta %d and %d changes", r.Delta, len(r.Changes))
	}
	if len(r.TopFreed(5)) != 0 || len(r.TopGrown(5)) != 0 {
		t.Error("expected empty top lists")
	}
}
