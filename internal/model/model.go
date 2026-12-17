// Package model holds the tree and snapshot types shared by every command.
package model

import (
	"cmp"
	"sort"
	"strings"
	"time"
)

const (
	ToolName      = "diskreport"
	FormatVersion = 1
)

// Node is one directory or file in the scanned tree.
// Size is the apparent size (sum of file lengths); Disk is the space actually
// allocated on the volume (block count), which is what "disk full" is about.
type Node struct {
	Name     string  `json:"name"`
	Dir      bool    `json:"dir,omitempty"`
	Size     int64   `json:"size"`
	Disk     int64   `json:"disk"`
	Files    int64   `json:"files,omitempty"`
	Dirs     int64   `json:"dirs,omitempty"`
	Err      string  `json:"err,omitempty"`
	Children []*Node `json:"children,omitempty"`
}

// Totals summarises a whole scan.
type Totals struct {
	Size   int64 `json:"size"`
	Disk   int64 `json:"disk"`
	Files  int64 `json:"files"`
	Dirs   int64 `json:"dirs"`
	Errors int64 `json:"errors"`
}

// Volume describes the filesystem holding the scan root.
type Volume struct {
	Total int64 `json:"total"`
	Used  int64 `json:"used"`
	Free  int64 `json:"free"`
	Avail int64 `json:"avail"`
}

// Snapshot is the on-disk JSON document written by scan and read by
// report and compare.
type Snapshot struct {
	Version   int       `json:"version"`
	Tool      string    `json:"tool"`
	Root      string    `json:"root"`
	Created   time.Time `json:"created"`
	Hostname  string    `json:"hostname,omitempty"`
	ElapsedMS int64     `json:"elapsed_ms"`
	Volume    *Volume   `json:"volume,omitempty"`
	Totals    Totals    `json:"totals"`
	Tree      *Node     `json:"tree"`
}

// SortKey selects the order children are listed in.
type SortKey int

const (
	SortSize SortKey = iota
	SortName
	SortCount
)

func (k SortKey) String() string {
	switch k {
	case SortName:
		return "name"
	case SortCount:
		return "count"
	default:
		return "size"
	}
}

// Walk visits n and every descendant, passing the path relative to n
// ("" for n itself, "a/b" for nested entries). Returning false stops the walk.
func (n *Node) Walk(fn func(rel string, node *Node) bool) {
	var rec func(rel string, cur *Node) bool
	rec = func(rel string, cur *Node) bool {
		if !fn(rel, cur) {
			return false
		}
		for _, c := range cur.Children {
			cr := c.Name
			if rel != "" {
				cr = rel + "/" + c.Name
			}
			if !rec(cr, c) {
				return false
			}
		}
		return true
	}
	rec("", n)
}

// Sort orders the children of n and all descendants in place.
func (n *Node) Sort(key SortKey, desc bool) {
	for _, c := range n.Children {
		c.Sort(key, desc)
	}
	sort.SliceStable(n.Children, func(i, j int) bool {
		c := compareNodes(n.Children[i], n.Children[j], key)
		if desc {
			return c > 0
		}
		return c < 0
	})
}

func compareNodes(a, b *Node, key SortKey) int {
	switch key {
	case SortName:
		return strings.Compare(a.Name, b.Name)
	case SortCount:
		return cmp.Compare(a.Files+a.Dirs, b.Files+b.Dirs)
	default:
		if c := cmp.Compare(a.Disk, b.Disk); c != 0 {
			return c
		}
		return cmp.Compare(a.Size, b.Size)
	}
}

// Entry is a flattened view of one path, used for comparisons.
type Entry struct {
	Size  int64
	Disk  int64
	Files int64
	Dirs  int64
	Dir   bool
}

// Flatten indexes every node in the tree by its path relative to the root.
func (s *Snapshot) Flatten() map[string]Entry {
	out := make(map[string]Entry)
	if s.Tree == nil {
		return out
	}
	s.Tree.Walk(func(rel string, n *Node) bool {
		out[rel] = Entry{Size: n.Size, Disk: n.Disk, Files: n.Files, Dirs: n.Dirs, Dir: n.Dir}
		return true
	})
	return out
}
