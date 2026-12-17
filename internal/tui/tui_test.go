package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/sergio-m/diskreport/internal/model"
)

func testSnap() *model.Snapshot {
	return &model.Snapshot{
		Root:   "/x",
		Totals: model.Totals{Disk: 1000, Files: 3, Dirs: 2},
		Tree: &model.Node{Name: "x", Dir: true, Disk: 1000, Dirs: 2, Files: 3, Children: []*model.Node{
			{Name: "alpha", Dir: true, Disk: 600, Dirs: 1, Files: 1, Children: []*model.Node{
				{Name: "inner.bin", Disk: 600, Files: 1},
			}},
			{Name: "beta.txt", Disk: 400, Files: 1},
		}},
	}
}

func sized(m Model) Model {
	next, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 20})
	return next.(Model)
}

func key(m Model, k tea.KeyType) Model {
	next, _ := m.Update(tea.KeyMsg{Type: k})
	return next.(Model)
}

func runes(m Model, s string) Model {
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)})
	return next.(Model)
}

func TestViewShowsRootChildren(t *testing.T) {
	m := sized(New(Options{Snapshot: testSnap()}))
	v := m.View()
	for _, want := range []string{"alpha", "beta.txt", "/x"} {
		if !strings.Contains(v, want) {
			t.Errorf("view missing %q:\n%s", want, v)
		}
	}
	if strings.Contains(v, "inner.bin") {
		t.Errorf("collapsed child should be hidden:\n%s", v)
	}
}

func TestExpandAndCollapse(t *testing.T) {
	m := sized(New(Options{Snapshot: testSnap()}))
	m = key(m, tea.KeyRight)
	if m.cursor != 1 {
		t.Fatalf("cursor = %d, want 1 after stepping into root", m.cursor)
	}
	m = key(m, tea.KeyRight)
	if !strings.Contains(m.View(), "inner.bin") {
		t.Fatalf("expanded alpha should show inner.bin:\n%s", m.View())
	}
	m = key(m, tea.KeyLeft)
	if strings.Contains(m.View(), "inner.bin") {
		t.Fatalf("collapsed alpha should hide inner.bin:\n%s", m.View())
	}
}

func TestExpandAllAndCollapseAll(t *testing.T) {
	m := sized(New(Options{Snapshot: testSnap()}))
	m = runes(m, "E")
	if len(m.rows) != 4 {
		t.Fatalf("rows = %d, want 4 after expand all", len(m.rows))
	}
	m = runes(m, "C")
	if len(m.rows) != 3 {
		t.Fatalf("rows = %d, want 3 after collapse all", len(m.rows))
	}
}

func TestFilter(t *testing.T) {
	m := sized(New(Options{Snapshot: testSnap()}))
	m = runes(m, "/")
	m = runes(m, "inn")
	v := m.View()
	if !strings.Contains(v, "inner.bin") {
		t.Fatalf("filter should reveal inner.bin:\n%s", v)
	}
	if strings.Contains(v, "beta.txt") {
		t.Fatalf("filter should hide beta.txt:\n%s", v)
	}
	m = key(m, tea.KeyEsc)
	if !strings.Contains(m.View(), "beta.txt") {
		t.Fatalf("clearing filter should restore beta.txt:\n%s", m.View())
	}
}

func TestMinSizeHidesSmallEntries(t *testing.T) {
	m := sized(New(Options{Snapshot: testSnap(), MinSize: 500}))
	m = runes(m, "E")
	v := m.View()
	if strings.Contains(v, "beta.txt") {
		t.Fatalf("min size should hide beta.txt:\n%s", v)
	}
	if !strings.Contains(v, "inner.bin") {
		t.Fatalf("min size should keep inner.bin:\n%s", v)
	}
}

func TestLinesFitWidth(t *testing.T) {
	m := sized(New(Options{Snapshot: testSnap()}))
	m = runes(m, "E")
	for _, line := range strings.Split(m.View(), "\n") {
		if w := lipgloss.Width(line); w > 100 {
			t.Errorf("line width %d exceeds 100: %q", w, line)
		}
	}
}

func TestSortCycle(t *testing.T) {
	m := sized(New(Options{Snapshot: testSnap()}))
	if m.sort != model.SortSize {
		t.Fatalf("initial sort = %v", m.sort)
	}
	m = runes(m, "s")
	if m.sort != model.SortName {
		t.Fatalf("sort after s = %v, want name", m.sort)
	}
	if m.rows[1].node.Name != "alpha" {
		t.Errorf("name sort first child = %q", m.rows[1].node.Name)
	}
}
