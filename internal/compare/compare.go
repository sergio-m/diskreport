// Package compare diffs two snapshots taken before and after a cleanup.
package compare

import (
	"sort"
	"strings"
	"time"

	"github.com/sergio-m/diskreport/internal/model"
)

// Change is the size difference for one path between two snapshots.
type Change struct {
	Path   string `json:"path"`
	Dir    bool   `json:"dir,omitempty"`
	Before int64  `json:"before"`
	After  int64  `json:"after"`
	Delta  int64  `json:"delta"`
	Kind   string `json:"kind"`
}

// Result is the full diff of two snapshots.
type Result struct {
	BeforeRoot    string    `json:"before_root"`
	AfterRoot     string    `json:"after_root"`
	BeforeCreated time.Time `json:"before_created"`
	AfterCreated  time.Time `json:"after_created"`
	BeforeTotal   int64     `json:"before_total"`
	AfterTotal    int64     `json:"after_total"`
	Delta         int64     `json:"delta"`
	Freed         int64     `json:"freed"`
	Added         int64     `json:"added"`
	NewPaths      int       `json:"new_paths"`
	RemovedPaths  int       `json:"removed_paths"`
	Changes       []Change  `json:"changes"`
}

// Diff compares two snapshots by path. Sizes are allocated disk space.
func Diff(before, after *model.Snapshot) *Result {
	b := before.Flatten()
	a := after.Flatten()

	r := &Result{
		BeforeRoot:    before.Root,
		AfterRoot:     after.Root,
		BeforeCreated: before.Created,
		AfterCreated:  after.Created,
		BeforeTotal:   before.Totals.Disk,
		AfterTotal:    after.Totals.Disk,
		Delta:         after.Totals.Disk - before.Totals.Disk,
	}

	seen := make(map[string]struct{}, len(a))
	for path, ae := range a {
		seen[path] = struct{}{}
		be, ok := b[path]
		if !ok {
			r.NewPaths++
			r.Changes = append(r.Changes, Change{
				Path: path, Dir: ae.Dir, After: ae.Disk, Delta: ae.Disk, Kind: "new",
			})
			continue
		}
		d := ae.Disk - be.Disk
		if d == 0 {
			continue
		}
		kind := "grown"
		if d < 0 {
			kind = "freed"
		}
		r.Changes = append(r.Changes, Change{
			Path: path, Dir: ae.Dir, Before: be.Disk, After: ae.Disk, Delta: d, Kind: kind,
		})
	}
	for path, be := range b {
		if _, ok := seen[path]; ok {
			continue
		}
		r.RemovedPaths++
		r.Changes = append(r.Changes, Change{
			Path: path, Dir: be.Dir, Before: be.Disk, Delta: -be.Disk, Kind: "removed",
		})
	}

	// Gross freed/added are summed over top-level entries only, so nested
	// paths are not counted twice and Freed-Added always equals -Delta.
	for _, c := range r.Changes {
		if c.Path == "" || strings.Contains(c.Path, "/") {
			continue
		}
		if c.Delta < 0 {
			r.Freed += -c.Delta
		} else {
			r.Added += c.Delta
		}
	}

	sort.Slice(r.Changes, func(i, j int) bool {
		if r.Changes[i].Delta != r.Changes[j].Delta {
			return r.Changes[i].Delta < r.Changes[j].Delta
		}
		return r.Changes[i].Path < r.Changes[j].Path
	})
	return r
}

// TopFreed returns the n paths that shrank the most, skipping a path whose
// ancestor is already listed with the same delta (so a whole removed directory
// is reported once, not once per file inside it).
func (r *Result) TopFreed(n int) []Change {
	return r.top(n, func(c Change) bool { return c.Delta < 0 })
}

// TopGrown returns the n paths that grew the most.
func (r *Result) TopGrown(n int) []Change {
	return r.top(n, func(c Change) bool { return c.Delta > 0 })
}

// TopKind returns the n largest changes of one kind: new, removed, freed, grown.
func (r *Result) TopKind(kind string, n int) []Change {
	return r.top(n, func(c Change) bool { return c.Kind == kind })
}

func (r *Result) top(n int, keep func(Change) bool) []Change {
	cands := make([]Change, 0, len(r.Changes))
	for _, c := range r.Changes {
		if c.Path == "" {
			continue
		}
		if keep(c) {
			cands = append(cands, c)
		}
	}
	sort.SliceStable(cands, func(i, j int) bool {
		di, dj := cands[i].Delta, cands[j].Delta
		if di < 0 {
			di = -di
		}
		if dj < 0 {
			dj = -dj
		}
		if di != dj {
			return di > dj
		}
		return cands[i].Path < cands[j].Path
	})

	out := make([]Change, 0, n)
	chosen := make(map[string]struct{}, n)
	for _, c := range cands {
		if len(out) >= n {
			break
		}
		if hasChosenAncestor(chosen, c.Path) {
			continue
		}
		out = append(out, c)
		chosen[c.Path] = struct{}{}
	}
	return out
}

func hasChosenAncestor(chosen map[string]struct{}, path string) bool {
	for p := path; p != ""; {
		i := strings.LastIndex(p, "/")
		if i < 0 {
			p = ""
		} else {
			p = p[:i]
		}
		if _, ok := chosen[p]; ok {
			return true
		}
	}
	return false
}
