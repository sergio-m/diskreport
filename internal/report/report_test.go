package report

import (
	"strings"
	"testing"

	"github.com/sergio-m/diskreport/internal/model"
)

func node(name string, disk int64, dir bool, kids ...*model.Node) *model.Node {
	return &model.Node{Name: name, Disk: disk, Dir: dir, Children: kids}
}

func testSnap() *model.Snapshot {
	return &model.Snapshot{
		Root:   "/x",
		Totals: model.Totals{Disk: 1000},
		Tree: node("x", 1000, true,
			node("Caches", 400, true,
				node("blob.bin", 400, false),
			),
			node("media", 300, true,
				node("movie.mov", 300, false),
			),
			node("tmp", 200, true,
				node("scratch.tmp", 200, false),
			),
			node("notes.txt", 100, false),
		),
	}
}

func TestCleanupCandidatesRankedAndDeduped(t *testing.T) {
	got := CleanupCandidates(testSnap())
	if len(got) != 2 {
		t.Fatalf("candidates = %d, want 2: %+v", len(got), got)
	}
	if got[0].Path != "Caches" || got[0].Disk != 400 {
		t.Errorf("first = %+v, want Caches/400", got[0])
	}
	if got[1].Path != "tmp" || got[1].Disk != 200 {
		t.Errorf("second = %+v, want tmp/200", got[1])
	}
	for _, c := range got {
		if strings.Contains(c.Path, "/") {
			t.Errorf("nested match not suppressed: %+v", c)
		}
	}
}

func TestCleanupKind(t *testing.T) {
	cases := []struct {
		name string
		dir  bool
		want bool
	}{
		{"Caches", true, true},
		{"node_modules", true, true},
		{"DerivedData", true, true},
		{"media", true, false},
		{"notes.txt", false, false},
		{"old.log", false, true},
		{"setup.dmg", false, true},
		{"archive.zip", false, false},
	}
	for _, c := range cases {
		if _, ok := cleanupKind(c.name, c.dir); ok != c.want {
			t.Errorf("cleanupKind(%q, dir=%v) = %v, want %v", c.name, c.dir, ok, c.want)
		}
	}
}

func TestPrintSections(t *testing.T) {
	out := Tree(testSnap(), Options{Depth: 1, Top: 10})
	for _, want := range []string{
		"largest folders",
		"largest files",
		"cleanup candidates",
		"media/",
		"movie.mov",
		"Caches/",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("report missing %q:\n%s", want, out)
		}
	}
}

func TestPrintRespectsTop(t *testing.T) {
	out := Tree(testSnap(), Options{Depth: 1, Top: 1})
	if strings.Count(out, " 1. ") != 3 {
		t.Errorf("expected one entry per section with --top 1:\n%s", out)
	}
	if strings.Contains(out, " 2. ") {
		t.Errorf("--top 1 should not print a second entry:\n%s", out)
	}
}
