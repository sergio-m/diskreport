// Package tui renders the interactive, expandable tree view.
package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/sergio-m/diskreport/internal/format"
	"github.com/sergio-m/diskreport/internal/model"
)

// Options configures the tree view.
type Options struct {
	Snapshot *model.Snapshot
	MinSize  int64
	Sort     model.SortKey
}

// maxRows caps how many rows are materialised, so "expand all" on a huge tree
// stays responsive.
const maxRows = 200000

type row struct {
	node  *model.Node
	path  string
	depth int
}

// Model is the bubbletea model for the tree view.
type Model struct {
	snap      *model.Snapshot
	rows      []row
	cursor    int
	offset    int
	expanded  map[string]bool
	width     int
	height    int
	filter    string
	typing    bool
	sort      model.SortKey
	minSize   int64
	status    string
	help      bool
	truncated bool
}

var (
	dirStyle    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("39"))
	fileStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("252"))
	selStyle    = lipgloss.NewStyle().Background(lipgloss.Color("237")).Bold(true)
	sizeStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("214"))
	dimStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("242"))
	barFull     = lipgloss.NewStyle().Foreground(lipgloss.Color("39"))
	barEmpty    = lipgloss.NewStyle().Foreground(lipgloss.Color("238"))
	headerStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("231")).Background(lipgloss.Color("24"))
	footStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("245"))
	errStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("203"))
)

// Run starts the interactive tree and blocks until the user quits.
func Run(opt Options) error {
	m := New(opt)
	p := tea.NewProgram(m, tea.WithAltScreen())
	_, err := p.Run()
	return err
}

// New builds a model with the root expanded.
func New(opt Options) Model {
	m := Model{
		snap:     opt.Snapshot,
		expanded: map[string]bool{"": true},
		sort:     opt.Sort,
		minSize:  opt.MinSize,
	}
	m.rebuild()
	return m
}

func (m Model) Init() tea.Cmd { return nil }

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.clampOffset()
		return m, nil
	case tea.KeyMsg:
		if m.typing {
			return m.updateFilter(msg)
		}
		switch msg.String() {
		case "q", "ctrl+c":
			return m, tea.Quit
		case "up", "k":
			m.move(-1)
		case "down", "j":
			m.move(1)
		case "pgup", "ctrl+u":
			m.move(-m.pageSize())
		case "pgdown", "ctrl+d":
			m.move(m.pageSize())
		case "home", "g":
			m.cursor = 0
			m.clampOffset()
		case "end", "G":
			m.cursor = len(m.rows) - 1
			m.clampOffset()
		case "right", "l", "enter", " ":
			m.expand()
		case "left", "h":
			m.collapse()
		case "E":
			m.expandAll()
		case "C":
			m.collapseAll()
		case "s":
			m.cycleSort()
		case "/":
			m.typing = true
			m.filter = ""
			m.rebuild()
		case "esc":
			m.filter = ""
			m.rebuild()
		case "?":
			m.help = !m.help
		}
		return m, nil
	}
	return m, nil
}

func (m Model) updateFilter(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.typing = false
		m.filter = ""
		m.rebuild()
	case "enter":
		m.typing = false
	case "backspace":
		if m.filter != "" {
			r := []rune(m.filter)
			m.filter = string(r[:len(r)-1])
			m.rebuild()
		}
	case "ctrl+c":
		return m, tea.Quit
	default:
		if len(msg.Runes) > 0 {
			m.filter += string(msg.Runes)
			m.rebuild()
		}
	}
	return m, nil
}

func (m *Model) move(delta int) {
	m.cursor += delta
	if m.cursor < 0 {
		m.cursor = 0
	}
	if m.cursor >= len(m.rows) {
		m.cursor = len(m.rows) - 1
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
	m.clampOffset()
}

func (m *Model) expand() {
	if len(m.rows) == 0 {
		return
	}
	r := m.rows[m.cursor]
	if !r.node.Dir || len(r.node.Children) == 0 {
		return
	}
	if m.expanded[r.path] {
		if m.cursor+1 < len(m.rows) && m.rows[m.cursor+1].depth > r.depth {
			m.cursor++
			m.clampOffset()
		}
		return
	}
	m.expanded[r.path] = true
	m.rebuild()
}

func (m *Model) collapse() {
	if len(m.rows) == 0 {
		return
	}
	r := m.rows[m.cursor]
	if r.node.Dir && m.expanded[r.path] {
		delete(m.expanded, r.path)
		m.rebuild()
		return
	}
	for i := m.cursor - 1; i >= 0; i-- {
		if m.rows[i].depth < r.depth {
			m.cursor = i
			m.clampOffset()
			return
		}
	}
}

func (m *Model) expandAll() {
	m.expanded = map[string]bool{"": true}
	m.snap.Tree.Walk(func(rel string, n *model.Node) bool {
		if n.Dir {
			m.expanded[rel] = true
		}
		return true
	})
	m.rebuild()
	m.status = "expanded all"
}

func (m *Model) collapseAll() {
	m.expanded = map[string]bool{"": true}
	m.rebuild()
	m.status = "collapsed all"
}

func (m *Model) cycleSort() {
	m.sort = (m.sort + 1) % 3
	m.snap.Tree.Sort(m.sort, m.sort != model.SortName)
	m.rebuild()
	m.status = "sorted by " + m.sort.String()
}

func (m *Model) rebuild() {
	m.rows = m.rows[:0]
	m.truncated = false
	full := true
	if m.filter == "" {
		m.walkVisible(m.snap.Tree, "", 0, &full)
	} else {
		keep := m.filterKeep()
		var rec func(n *model.Node, path string, depth int)
		rec = func(n *model.Node, path string, depth int) {
			if !keep[path] || len(m.rows) >= maxRows {
				if len(m.rows) >= maxRows {
					m.truncated = true
				}
				return
			}
			m.rows = append(m.rows, row{node: n, path: path, depth: depth})
			for _, c := range n.Children {
				rec(c, joinPath(path, c.Name), depth+1)
			}
		}
		rec(m.snap.Tree, "", 0)
	}
	if m.cursor >= len(m.rows) {
		m.cursor = len(m.rows) - 1
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
	m.clampOffset()
}

func (m *Model) walkVisible(n *model.Node, path string, depth int, full *bool) {
	if len(m.rows) >= maxRows {
		m.truncated = true
		*full = false
		return
	}
	m.rows = append(m.rows, row{node: n, path: path, depth: depth})
	if !m.expanded[path] {
		return
	}
	for _, c := range n.Children {
		if c.Disk < m.minSize {
			continue
		}
		m.walkVisible(c, joinPath(path, c.Name), depth+1, full)
		if !*full {
			return
		}
	}
}

func (m *Model) filterKeep() map[string]bool {
	keep := map[string]bool{}
	needle := strings.ToLower(m.filter)
	m.snap.Tree.Walk(func(rel string, n *model.Node) bool {
		if !strings.Contains(strings.ToLower(n.Name), needle) {
			return true
		}
		keep[rel] = true
		for p := rel; p != ""; {
			i := strings.LastIndex(p, "/")
			if i < 0 {
				p = ""
			} else {
				p = p[:i]
			}
			keep[p] = true
		}
		return true
	})
	return keep
}

func (m *Model) pageSize() int {
	n := m.height - 3
	if n < 1 {
		n = 1
	}
	return n
}

func (m *Model) clampOffset() {
	page := m.pageSize()
	if m.cursor < m.offset {
		m.offset = m.cursor
	}
	if m.cursor >= m.offset+page {
		m.offset = m.cursor - page + 1
	}
	if m.offset < 0 {
		m.offset = 0
	}
}

func joinPath(parent, name string) string {
	if parent == "" {
		return name
	}
	return parent + "/" + name
}

func (m Model) View() string {
	if m.width <= 0 || m.height <= 0 {
		return "measuring…"
	}
	if m.help {
		return m.helpView()
	}
	var b strings.Builder
	b.WriteString(m.headerLine())
	b.WriteString("\n")

	page := m.pageSize()
	end := m.offset + page
	if end > len(m.rows) {
		end = len(m.rows)
	}
	for i := m.offset; i < end; i++ {
		b.WriteString(m.renderRow(i))
		b.WriteString("\n")
	}
	for i := end - m.offset; i < page; i++ {
		b.WriteString("\n")
	}
	b.WriteString(m.footerLine())
	b.WriteString("\n")
	b.WriteString(m.keyLine())
	return b.String()
}

func (m Model) headerLine() string {
	t := m.snap.Totals
	left := fmt.Sprintf(" diskreport  %s ", m.snap.Root)
	right := fmt.Sprintf("%s  %s files  %s dirs  sort:%s ",
		format.Bytes(t.Disk), format.Count(t.Files), format.Count(t.Dirs), m.sort)
	gap := m.width - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 1 {
		gap = 1
	}
	line := left + strings.Repeat(" ", gap) + right
	if lipgloss.Width(line) > m.width {
		line = truncate(line, m.width)
	}
	return headerStyle.Render(line)
}

func (m Model) renderRow(i int) string {
	r := m.rows[i]
	selected := i == m.cursor
	indent := strings.Repeat("  ", r.depth)

	marker := "  "
	if r.node.Dir {
		if m.expanded[r.path] || m.filter != "" {
			marker = "▾ "
		} else {
			marker = "▸ "
		}
	}

	barW := 0
	switch {
	case m.width >= 100:
		barW = 18
	case m.width >= 80:
		barW = 12
	case m.width >= 64:
		barW = 8
	}
	sizeW := 9
	pctW := 6
	nameW := m.width - lipgloss.Width(indent) - 2 - sizeW - pctW - barW - 4
	if nameW < 8 {
		nameW = 8
	}

	name := truncate(r.node.Name, nameW)
	name += strings.Repeat(" ", nameW-lipgloss.Width(name))

	pct := 0.0
	if total := m.snap.Totals.Disk; total > 0 {
		pct = float64(r.node.Disk) / float64(total) * 100
	}
	size := fmt.Sprintf("%*s", sizeW, format.Compact(r.node.Disk))
	pctStr := fmt.Sprintf("%5.1f%%", pct)

	bar := ""
	if barW > 0 {
		filled := int(pct / 100 * float64(barW))
		if filled > barW {
			filled = barW
		}
		bar = barFull.Render(strings.Repeat("█", filled)) +
			barEmpty.Render(strings.Repeat("░", barW-filled)) + " "
	}

	plain := indent + marker + name + " " + size + " " + pctStr + " " + bar
	if lipgloss.Width(plain) > m.width {
		plain = truncate(plain, m.width)
	}
	if selected {
		return selStyle.Render(padRight(plain, m.width))
	}
	styled := indent + marker
	if r.node.Dir {
		styled += dirStyle.Render(name)
	} else {
		styled += fileStyle.Render(name)
	}
	styled += " " + sizeStyle.Render(size) + " " + dimStyle.Render(pctStr) + " " + bar
	if r.node.Err != "" {
		styled += errStyle.Render(" !")
	}
	return styled
}

func (m Model) footerLine() string {
	if m.typing {
		return footStyle.Render("filter: " + m.filter + "▏")
	}
	if len(m.rows) == 0 {
		return footStyle.Render("no entries match")
	}
	r := m.rows[m.cursor]
	full := m.snap.Root
	if r.path != "" {
		full = m.snap.Root + "/" + r.path
	}
	detail := fmt.Sprintf("%s  size %s  disk %s  files %s  dirs %s",
		full, format.Bytes(r.node.Size), format.Bytes(r.node.Disk),
		format.Count(r.node.Files), format.Count(r.node.Dirs))
	if r.node.Err != "" {
		detail += "  err: " + r.node.Err
	}
	if m.status != "" {
		detail += "  [" + m.status + "]"
	}
	if m.truncated {
		detail += "  [row limit reached]"
	}
	return footStyle.Render(truncate(detail, m.width))
}

func (m Model) keyLine() string {
	keys := "↑↓ move  →/enter expand  ← collapse  E/C all  s sort  / filter  ? help  q quit"
	return dimStyle.Render(truncate(keys, m.width))
}

func (m Model) helpView() string {
	lines := []string{
		"diskreport — tree view",
		"",
		"  ↑ / k, ↓ / j     move selection",
		"  → / l / enter    expand directory (again: step into it)",
		"  ← / h            collapse directory (again: jump to parent)",
		"  E / C            expand all / collapse all",
		"  s                cycle sort: size, name, count",
		"  /                filter by name (esc clears)",
		"  g / G            jump to top / bottom",
		"  pgup / pgdown    page up / page down",
		"  ?                close this help",
		"  q                quit",
		"",
		"  sizes are allocated disk space; percentages are of the scan root",
	}
	for i := range lines {
		lines[i] = truncate(lines[i], m.width)
	}
	return strings.Join(lines, "\n")
}

func truncate(s string, w int) string {
	if w <= 0 {
		return ""
	}
	if lipgloss.Width(s) <= w {
		return s
	}
	r := []rune(s)
	if len(r) > w-1 {
		r = r[:w-1]
	}
	return string(r) + "…"
}

func padRight(s string, w int) string {
	if d := w - lipgloss.Width(s); d > 0 {
		return s + strings.Repeat(" ", d)
	}
	return s
}
