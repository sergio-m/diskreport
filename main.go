// Command diskreport measures where disk space goes and compares snapshots
// taken before and after a cleanup.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/sergio-m/diskreport/internal/compare"
	"github.com/sergio-m/diskreport/internal/format"
	"github.com/sergio-m/diskreport/internal/model"
	"github.com/sergio-m/diskreport/internal/report"
	"github.com/sergio-m/diskreport/internal/scan"
	"github.com/sergio-m/diskreport/internal/tui"
)

const version = "0.3.0"

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "scan":
		err = cmdScan(os.Args[2:])
	case "tree":
		err = cmdTree(os.Args[2:])
	case "report":
		err = cmdReport(os.Args[2:])
	case "compare":
		err = cmdCompare(os.Args[2:])
	case "version", "-v", "--version":
		fmt.Printf("diskreport %s (snapshot format v%d)\n", version, model.FormatVersion)
	case "help", "-h", "--help":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n", os.Args[1])
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error: "+err.Error())
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `diskreport — find out where disk space went

usage:
  diskreport scan    [flags] <path>              measure a tree, write a JSON snapshot
  diskreport tree    [flags] [path]              interactive expandable tree view
  diskreport report  [flags] <snapshot.json>     print a saved snapshot as a tree
  diskreport compare [flags] <before> <after>    diff two snapshots
  diskreport version

scan flags:
  -o, --out <file>   snapshot path ("-" for stdout, default auto-named in cwd)
      --no-save      do not write a snapshot
      --apparent     measure file length instead of allocated blocks
      --one-fs       stay on the filesystem of the scan root
      --exclude <g>  skip entries matching glob g (repeatable, e.g. .git)
      --workers <n>  concurrent directory walkers (default 4x CPUs)
      --quiet        no progress output

tree flags:
      --from <file>  view a saved snapshot instead of scanning
      --min <size>   hide entries below this size (e.g. 10MB)
      --sort <key>   size | name | count (default size)
      --depth <n>    depth used when output is not a terminal (default 3)
      --apparent, --one-fs, --exclude, --workers as for scan

report flags:
      --depth <n>    how deep to print (default 3)
      --min <size>   hide entries below this size
      --top <n>      entries per ranked section (default 10)

compare flags:
      --top <n>      entries to list per section (default 15)
      --json         emit the diff as JSON
`)
}

type stringList []string

func (s *stringList) String() string { return strings.Join(*s, ",") }

func (s *stringList) Set(v string) error {
	*s = append(*s, v)
	return nil
}

// reorderArgs moves flags ahead of positional arguments so that
// "scan /path -o out.json" parses like "scan -o out.json /path".
func reorderArgs(args []string, takesValue map[string]bool) []string {
	var flags, pos []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			pos = append(pos, args[i+1:]...)
			break
		}
		if len(a) > 1 && a[0] == '-' {
			flags = append(flags, a)
			name := strings.TrimLeft(a, "-")
			if strings.ContainsRune(name, '=') {
				continue
			}
			if takesValue[name] && i+1 < len(args) {
				i++
				flags = append(flags, args[i])
			}
			continue
		}
		pos = append(pos, a)
	}
	return append(flags, pos...)
}

var (
	scanValueFlags    = map[string]bool{"o": true, "out": true, "exclude": true, "workers": true}
	treeValueFlags    = map[string]bool{"from": true, "min": true, "sort": true, "depth": true, "exclude": true, "workers": true}
	reportValueFlags  = map[string]bool{"depth": true, "min": true, "top": true}
	compareValueFlags = map[string]bool{"top": true}
)

func cmdScan(args []string) error {
	fs := flag.NewFlagSet("scan", flag.ExitOnError)
	out := fs.String("o", "", "snapshot path, \"-\" for stdout")
	fs.StringVar(out, "out", "", "snapshot path, \"-\" for stdout")
	noSave := fs.Bool("no-save", false, "do not write a snapshot")
	apparent := fs.Bool("apparent", false, "measure file length instead of allocated blocks")
	oneFS := fs.Bool("one-fs", false, "stay on the root filesystem")
	workers := fs.Int("workers", 0, "concurrent directory walkers")
	quiet := fs.Bool("quiet", false, "no progress output")
	var excludes stringList
	fs.Var(&excludes, "exclude", "skip entries matching glob (repeatable)")
	fs.Usage = func() { usage() }
	if err := fs.Parse(reorderArgs(args, scanValueFlags)); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return fmt.Errorf("scan needs exactly one path")
	}
	root := fs.Arg(0)

	opt := scan.Options{
		Apparent: *apparent,
		OneFS:    *oneFS,
		Excludes: excludes,
		Workers:  *workers,
	}
	if !*quiet && isTerminal(os.Stderr) {
		opt.Progress = func(s scan.Stats) {
			fmt.Fprintf(os.Stderr, "\r  scanning… %s dirs, %s files, %s",
				format.Count(s.Dirs), format.Count(s.Files), format.Bytes(s.Bytes))
		}
	}

	snap, err := scan.Run(root, opt)
	if err != nil {
		return err
	}
	if opt.Progress != nil {
		fmt.Fprint(os.Stderr, "\r\033[K")
	}

	target := *out
	if target == "" && !*noSave {
		target = defaultSnapshotName(snap.Root)
	}
	if target != "" {
		if err := model.Save(target, snap); err != nil {
			return err
		}
	}

	w := os.Stdout
	if target == "-" {
		w = os.Stderr
	}
	printScanSummary(w, snap)
	if target != "" && target != "-" {
		fmt.Fprintf(w, "\nsnapshot written to %s\n", target)
	}
	return nil
}

func printScanSummary(w *os.File, snap *model.Snapshot) {
	t := snap.Totals
	fmt.Fprintf(w, "%s\n", snap.Root)
	if v := snap.Volume; v != nil {
		pct := 0.0
		if v.Total > 0 {
			pct = float64(v.Used) / float64(v.Total) * 100
		}
		fmt.Fprintf(w, "  volume %s total   %s used (%.1f%%)   %s free\n",
			format.Bytes(v.Total), format.Bytes(v.Used), pct, format.Bytes(v.Avail))
	}
	fmt.Fprintf(w, "  disk %s   apparent %s   files %s   dirs %s   errors %d   %.2fs\n",
		format.Bytes(t.Disk), format.Bytes(t.Size), format.Count(t.Files),
		format.Count(t.Dirs), t.Errors, float64(snap.ElapsedMS)/1000)
	if snap.Tree == nil || len(snap.Tree.Children) == 0 {
		return
	}
	fmt.Fprintf(w, "\nlargest entries\n")
	kids := append([]*model.Node(nil), snap.Tree.Children...)
	for i := 0; i < len(kids) && i < 10; i++ {
		c := kids[i]
		pct := 0.0
		if t.Disk > 0 {
			pct = float64(c.Disk) / float64(t.Disk) * 100
		}
		name := c.Name
		if c.Dir {
			name += "/"
		}
		fmt.Fprintf(w, "  %9s  %5.1f%%  %s\n", format.Compact(c.Disk), pct, name)
	}
}

func defaultSnapshotName(root string) string {
	base := filepath.Base(root)
	if base == "/" || base == "." || base == "" {
		base = "root"
	}
	base = strings.Map(func(r rune) rune {
		if r == '/' || r == '\\' || r == ':' || r == ' ' {
			return '-'
		}
		return r
	}, base)
	return fmt.Sprintf("diskreport-%s-%s.json", base, time.Now().Format("20060102-150405"))
}

func cmdTree(args []string) error {
	fs := flag.NewFlagSet("tree", flag.ExitOnError)
	from := fs.String("from", "", "load a snapshot instead of scanning")
	minStr := fs.String("min", "", "hide entries below this size")
	sortStr := fs.String("sort", "size", "size | name | count")
	depth := fs.Int("depth", 3, "depth for non-interactive output")
	apparent := fs.Bool("apparent", false, "measure file length instead of allocated blocks")
	oneFS := fs.Bool("one-fs", false, "stay on the root filesystem")
	workers := fs.Int("workers", 0, "concurrent directory walkers")
	quiet := fs.Bool("quiet", false, "no progress output")
	var excludes stringList
	fs.Var(&excludes, "exclude", "skip entries matching glob (repeatable)")
	fs.Usage = func() { usage() }
	if err := fs.Parse(reorderArgs(args, treeValueFlags)); err != nil {
		return err
	}

	minSize, err := parseSizeFlag(*minStr)
	if err != nil {
		return err
	}
	key, err := parseSort(*sortStr)
	if err != nil {
		return err
	}

	var snap *model.Snapshot
	if *from != "" {
		snap, err = model.Load(*from)
		if err != nil {
			return err
		}
	} else {
		if fs.NArg() != 1 {
			return fmt.Errorf("tree needs a path, or --from <snapshot.json>")
		}
		opt := scan.Options{
			Apparent: *apparent,
			OneFS:    *oneFS,
			Excludes: excludes,
			Workers:  *workers,
		}
		if !*quiet && isTerminal(os.Stderr) {
			opt.Progress = func(s scan.Stats) {
				fmt.Fprintf(os.Stderr, "\r  scanning… %s dirs, %s files, %s",
					format.Count(s.Dirs), format.Count(s.Files), format.Bytes(s.Bytes))
			}
		}
		snap, err = scan.Run(fs.Arg(0), opt)
		if err != nil {
			return err
		}
		if opt.Progress != nil {
			fmt.Fprint(os.Stderr, "\r\033[K")
		}
	}

	if !isTerminal(os.Stdout) {
		report.Print(os.Stdout, snap, report.Options{Depth: *depth, MinSize: minSize, Top: 10})
		return nil
	}
	return tui.Run(tui.Options{Snapshot: snap, MinSize: minSize, Sort: key})
}

func cmdReport(args []string) error {
	fs := flag.NewFlagSet("report", flag.ExitOnError)
	depth := fs.Int("depth", 3, "how deep to print")
	minStr := fs.String("min", "", "hide entries below this size")
	top := fs.Int("top", 10, "entries per ranked section")
	fs.Usage = func() { usage() }
	if err := fs.Parse(reorderArgs(args, reportValueFlags)); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return fmt.Errorf("report needs a snapshot file")
	}
	minSize, err := parseSizeFlag(*minStr)
	if err != nil {
		return err
	}
	snap, err := model.Load(fs.Arg(0))
	if err != nil {
		return err
	}
	report.Print(os.Stdout, snap, report.Options{Depth: *depth, MinSize: minSize, Top: *top})
	return nil
}

func cmdCompare(args []string) error {
	fs := flag.NewFlagSet("compare", flag.ExitOnError)
	top := fs.Int("top", 15, "entries per section")
	asJSON := fs.Bool("json", false, "emit the diff as JSON")
	fs.Usage = func() { usage() }
	if err := fs.Parse(reorderArgs(args, compareValueFlags)); err != nil {
		return err
	}
	if fs.NArg() != 2 {
		return fmt.Errorf("compare needs two snapshot files: before and after")
	}
	before, err := model.Load(fs.Arg(0))
	if err != nil {
		return err
	}
	after, err := model.Load(fs.Arg(1))
	if err != nil {
		return err
	}
	res := compare.Diff(before, after)

	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", " ")
		return enc.Encode(res)
	}
	printCompare(os.Stdout, res, *top)
	return nil
}

func printCompare(w *os.File, r *compare.Result, top int) {
	fmt.Fprintf(w, "before  %s  %s  %s\n", r.BeforeRoot, r.BeforeCreated.Format("2006-01-02 15:04"), format.Bytes(r.BeforeTotal))
	fmt.Fprintf(w, "after   %s  %s  %s\n", r.AfterRoot, r.AfterCreated.Format("2006-01-02 15:04"), format.Bytes(r.AfterTotal))
	fmt.Fprintf(w, "delta   %s  (freed %s, added %s)\n", signedBytes(r.Delta), format.Bytes(r.Freed), format.Bytes(r.Added))
	fmt.Fprintf(w, "paths   new %s, removed %s\n", format.Count(int64(r.NewPaths)), format.Count(int64(r.RemovedPaths)))

	section := func(title string, changes []compare.Change) {
		if len(changes) == 0 {
			return
		}
		fmt.Fprintf(w, "\n%s\n", title)
		for _, c := range changes {
			suffix := ""
			if c.Dir {
				suffix = "/"
			}
			fmt.Fprintf(w, "  %12s  %s%s\n", signedBytes(c.Delta), c.Path, suffix)
		}
	}
	section("freed", r.TopFreed(top))
	section("grown", r.TopGrown(top))
	section("new", r.TopKind("new", top))
	section("removed", r.TopKind("removed", top))
}

func signedBytes(d int64) string {
	switch {
	case d > 0:
		return "+" + format.Bytes(d)
	case d < 0:
		return "-" + format.Bytes(-d)
	default:
		return format.Bytes(0)
	}
}

func parseSizeFlag(s string) (int64, error) {
	if strings.TrimSpace(s) == "" {
		return 0, nil
	}
	return format.ParseSize(s)
}

func parseSort(s string) (model.SortKey, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "size":
		return model.SortSize, nil
	case "name":
		return model.SortName, nil
	case "count":
		return model.SortCount, nil
	default:
		return model.SortSize, fmt.Errorf("unknown sort %q (size, name, count)", s)
	}
}

func isTerminal(f *os.File) bool {
	info, err := f.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeCharDevice != 0
}
