package report

import (
	"sort"
	"strings"

	"github.com/sergio-m/diskreport/internal/model"
)

// Candidate is one path whose name suggests it holds disposable data.
type Candidate struct {
	Path string
	Disk int64
	Dir  bool
	Kind string
}

// cleanupNames maps a lowercased entry name to the kind of data it usually
// holds. These are suggestions, not a delete list: a directory called "cache"
// can still contain something the user wants.
var cleanupNames = map[string]string{
	"cache":         "cache",
	"caches":        "cache",
	".cache":        "cache",
	"tmp":           "temp",
	"temp":          "temp",
	"logs":          "logs",
	"log":           "logs",
	".trash":        "trash",
	".trashes":      "trash",
	"downloads":     "downloads",
	"node_modules":  "build artifacts",
	"target":        "build artifacts",
	"build":         "build artifacts",
	"dist":          "build artifacts",
	"out":           "build artifacts",
	".gradle":       "build artifacts",
	".next":         "build artifacts",
	".nuxt":         "build artifacts",
	"__pycache__":   "build artifacts",
	".pytest_cache": "build artifacts",
	"deriveddata":   "build artifacts",
	".terraform":    "build artifacts",
	".venv":         "environment",
	"venv":          "environment",
	".npm":          "package cache",
	".yarn":         "package cache",
	".pnpm-store":   "package cache",
	".cargo":        "package cache",
	".m2":           "package cache",
}

// cleanupSuffixes are file extensions that are almost always regenerable or
// already installed elsewhere.
var cleanupSuffixes = []string{".log", ".tmp", ".temp", ".bak", ".old", ".dmg", ".iso", ".pkg"}

func cleanupKind(name string, dir bool) (string, bool) {
	lower := strings.ToLower(name)
	if kind, ok := cleanupNames[lower]; ok {
		return kind, true
	}
	if dir {
		return "", false
	}
	for _, suf := range cleanupSuffixes {
		if strings.HasSuffix(lower, suf) {
			return "disposable file", true
		}
	}
	return "", false
}

// CleanupCandidates returns matching paths ranked by disk usage, largest first.
// A match nested inside another match is dropped, so a cache directory is
// listed once instead of once per file inside it.
func CleanupCandidates(snap *model.Snapshot) []Candidate {
	if snap.Tree == nil {
		return nil
	}
	var all []Candidate
	snap.Tree.Walk(func(rel string, node *model.Node) bool {
		if rel == "" {
			return true
		}
		kind, ok := cleanupKind(node.Name, node.Dir)
		if !ok {
			return true
		}
		all = append(all, Candidate{Path: rel, Disk: node.Disk, Dir: node.Dir, Kind: kind})
		return true
	})

	sort.SliceStable(all, func(i, j int) bool {
		if all[i].Disk != all[j].Disk {
			return all[i].Disk > all[j].Disk
		}
		return all[i].Path < all[j].Path
	})

	out := all[:0]
	chosen := make(map[string]struct{}, len(all))
	for _, c := range all {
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
