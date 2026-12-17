// Package report prints a snapshot as a static, indented tree.
package report

import (
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/sergio-m/diskreport/internal/format"
	"github.com/sergio-m/diskreport/internal/model"
)

// Options controls how much of the tree is printed.
type Options struct {
	Depth   int
	MinSize int64
	Top     int
}

const maxChildren = 30

// Print writes the snapshot tree and a largest-entries table to w.
func Print(w io.Writer, snap *model.Snapshot, opt Options) {
	if opt.Depth <= 0 {
		opt.Depth = 3
	}
	if opt.Top <= 0 {
		opt.Top = 10
	}
	total := snap.Totals.Disk

	fmt.Fprintf(w, "%s\n", snap.Root)
	fmt.Fprintf(w, "  scanned %s in %.2fs\n", snap.Created.Format("2006-01-02 15:04:05"), float64(snap.ElapsedMS)/1000)
	fmt.Fprintf(w, "  disk %s   apparent %s   files %s   dirs %s   errors %d\n",
		format.Bytes(snap.Totals.Disk), format.Bytes(snap.Totals.Size),
		format.Count(snap.Totals.Files), format.Count(snap.Totals.Dirs), snap.Totals.Errors)
	if v := snap.Volume; v != nil {
		pct := 0.0
		if v.Total > 0 {
			pct = float64(v.Used) / float64(v.Total) * 100
		}
		fmt.Fprintf(w, "  volume %s total   %s used (%.1f%%)   %s free\n",
			format.Bytes(v.Total), format.Bytes(v.Used), pct, format.Bytes(v.Avail))
	}
	fmt.Fprintln(w)

	if snap.Tree == nil {
		fmt.Fprintln(w, "  (empty snapshot)")
		return
	}
	fmt.Fprintf(w, "%s  %5.1f%%  %s\n", padSize(total), 100.0, snap.Tree.Name)
	printChildren(w, snap.Tree, "", 1, total, opt)
	fmt.Fprintln(w)

	printTop(w, snap, opt.Top)
}

func printChildren(w io.Writer, n *model.Node, prefix string, depth int, total int64, opt Options) {
	kids := make([]*model.Node, 0, len(n.Children))
	for _, c := range n.Children {
		if c.Disk < opt.MinSize {
			continue
		}
		kids = append(kids, c)
	}
	if len(kids) == 0 {
		return
	}
	hidden := 0
	if len(kids) > maxChildren {
		hidden = len(kids) - maxChildren
		kids = kids[:maxChildren]
	}
	for i, c := range kids {
		last := i == len(kids)-1 && hidden == 0
		conn, next := "├─ ", "│  "
		if last {
			conn, next = "└─ ", "   "
		}
		pct := 0.0
		if total > 0 {
			pct = float64(c.Disk) / float64(total) * 100
		}
		name := c.Name
		if c.Dir {
			name += "/"
		}
		if c.Err != "" {
			name += "  !" + c.Err
		}
		fmt.Fprintf(w, "%s%s%s  %5.1f%%  %s\n", prefix, conn, padSize(c.Disk), pct, name)
		if c.Dir && depth < opt.Depth {
			printChildren(w, c, prefix+next, depth+1, total, opt)
		}
	}
	if hidden > 0 {
		fmt.Fprintf(w, "%s└─ … %d more entries\n", prefix, hidden)
	}
}

func printTop(w io.Writer, snap *model.Snapshot, n int) {
	printRanked(w, "largest folders (includes their contents)", snap, n, true)
	fmt.Fprintln(w)
	printRanked(w, "largest files", snap, n, false)
	fmt.Fprintln(w)
	printCleanup(w, snap, n)
}

func printRanked(w io.Writer, title string, snap *model.Snapshot, n int, dirs bool) {
	type entry struct {
		path string
		disk int64
	}
	var all []entry
	snap.Tree.Walk(func(rel string, node *model.Node) bool {
		if rel == "" || node.Dir != dirs {
			return true
		}
		all = append(all, entry{path: rel, disk: node.Disk})
		return true
	})
	sort.Slice(all, func(i, j int) bool {
		if all[i].disk != all[j].disk {
			return all[i].disk > all[j].disk
		}
		return all[i].path < all[j].path
	})
	if len(all) > n {
		all = all[:n]
	}

	fmt.Fprintf(w, "%s\n", title)
	if len(all) == 0 {
		fmt.Fprintln(w, "  (none)")
		return
	}
	chosen := make(map[string]int64, len(all))
	printed := 0
	for _, e := range all {
		// A folder that is exactly as large as a folder already listed adds
		// nothing: it is that folder's whole content. Real subfolders stay.
		if dirs && sameSizeAncestor(chosen, e.path, e.disk) {
			continue
		}
		chosen[e.path] = e.disk
		printed++
		suffix := ""
		if dirs {
			suffix = "/"
		}
		fmt.Fprintf(w, "  %2d. %s  %s%s\n", printed, padSize(e.disk), shortPath(e.path, pathWidth), suffix)
	}
}

// sameSizeAncestor reports whether an already-listed ancestor holds
// essentially all of this entry's bytes, which makes the entry redundant.
func sameSizeAncestor(chosen map[string]int64, path string, disk int64) bool {
	for p := path; p != ""; {
		i := strings.LastIndex(p, "/")
		if i < 0 {
			p = ""
		} else {
			p = p[:i]
		}
		if size, ok := chosen[p]; ok {
			return disk*100 >= size*95
		}
	}
	return false
}

// pathWidth caps how much of a path is printed; long paths keep their tail,
// which is the part that identifies the entry.
const pathWidth = 96

func shortPath(p string, max int) string {
	r := []rune(p)
	if max <= 0 || len(r) <= max {
		return p
	}
	return "…" + string(r[len(r)-max+1:])
}

func printCleanup(w io.Writer, snap *model.Snapshot, n int) {
	cands := CleanupCandidates(snap)
	var total int64
	for _, c := range cands {
		total += c.Disk
	}
	fmt.Fprintf(w, "cleanup candidates — %s in %s paths (review before deleting)\n",
		format.Bytes(total), format.Count(int64(len(cands))))
	if len(cands) == 0 {
		fmt.Fprintln(w, "  (none found)")
		return
	}
	for i, c := range cands {
		if i >= n {
			break
		}
		suffix := ""
		if c.Dir {
			suffix = "/"
		}
		fmt.Fprintf(w, "  %2d. %s  %-46s %s\n", i+1, padSize(c.Disk), shortPath(c.Path+suffix, 46), c.Kind)
	}
}

func padSize(n int64) string {
	return fmt.Sprintf("%9s", format.Compact(n))
}

// Tree renders the tree as a plain string, used by tests.
func Tree(snap *model.Snapshot, opt Options) string {
	var b strings.Builder
	Print(&b, snap, opt)
	return b.String()
}
