// Package scan walks a directory tree and measures how much space it uses.
package scan

import (
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sergio-m/diskreport/internal/model"
)

// Options controls a scan.
type Options struct {
	// Apparent measures files by their length instead of the blocks they
	// actually occupy on the volume.
	Apparent bool
	// OneFS skips directories that live on a different filesystem than the
	// scan root (mount points, network shares, disk images).
	OneFS bool
	// Excludes are glob patterns matched against entry names, e.g. ".git",
	// "node_modules", "*.iso".
	Excludes []string
	// Workers bounds how many directories are walked concurrently.
	Workers int
	// Progress, when set, is called periodically with running totals.
	Progress func(Stats)
	// ProgressInterval defaults to 200ms.
	ProgressInterval time.Duration
}

// Stats are the running counters reported during a scan.
type Stats struct {
	Dirs  int64
	Files int64
	Bytes int64
}

type fileID struct {
	dev uint64
	ino uint64
}

type scanner struct {
	opt     Options
	rootDev uint64
	sem     chan struct{}
	seen    map[fileID]struct{}
	mu      sync.Mutex
	dirs    atomic.Int64
	files   atomic.Int64
	bytes   atomic.Int64
	errs    atomic.Int64
}

// Run scans root and returns a snapshot ready to be written as JSON.
func Run(root string, opt Options) (*model.Snapshot, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return nil, err
	}
	if opt.Workers <= 0 {
		opt.Workers = runtime.GOMAXPROCS(0) * 4
	}
	if opt.ProgressInterval <= 0 {
		opt.ProgressInterval = 200 * time.Millisecond
	}

	s := &scanner{
		opt:  opt,
		sem:  make(chan struct{}, opt.Workers),
		seen: make(map[fileID]struct{}),
	}
	if dev, ok := devOf(abs); ok {
		s.rootDev = dev
	}

	start := time.Now()
	stop := make(chan struct{})
	var ticker sync.WaitGroup
	if opt.Progress != nil {
		ticker.Add(1)
		go func() {
			defer ticker.Done()
			t := time.NewTicker(opt.ProgressInterval)
			defer t.Stop()
			for {
				select {
				case <-stop:
					return
				case <-t.C:
					opt.Progress(s.stats())
				}
			}
		}()
	}

	rootNode := &model.Node{Name: filepath.Base(abs), Dir: info.IsDir()}
	if info.IsDir() {
		s.dirs.Add(1)
		s.fillDir(rootNode, abs)
	} else {
		s.addFile(rootNode, abs, info)
	}
	close(stop)
	ticker.Wait()

	elapsed := time.Since(start)
	snap := &model.Snapshot{
		Version:   model.FormatVersion,
		Tool:      model.ToolName,
		Root:      abs,
		Created:   time.Now(),
		ElapsedMS: elapsed.Milliseconds(),
		Totals: model.Totals{
			Size:   rootNode.Size,
			Disk:   rootNode.Disk,
			Files:  rootNode.Files,
			Dirs:   rootNode.Dirs,
			Errors: s.errs.Load(),
		},
		Tree: rootNode,
	}
	if host, err := os.Hostname(); err == nil {
		snap.Hostname = host
	}
	if vol, ok := volumeOf(abs); ok {
		snap.Volume = vol
	}
	rootNode.Sort(model.SortSize, true)
	return snap, nil
}

func (s *scanner) stats() Stats {
	return Stats{Dirs: s.dirs.Load(), Files: s.files.Load(), Bytes: s.bytes.Load()}
}

func (s *scanner) excluded(name string) bool {
	for _, pat := range s.opt.Excludes {
		if ok, err := filepath.Match(pat, name); err == nil && ok {
			return true
		}
	}
	return false
}

// fillDir walks one directory, fanning subdirectories out to goroutines while
// a semaphore is available and falling back to inline walking when it is not,
// so a deep tree can never deadlock waiting on itself.
func (s *scanner) fillDir(n *model.Node, path string) {
	n.Dirs = 1
	entries, err := os.ReadDir(path)
	if err != nil {
		n.Err = err.Error()
		s.errs.Add(1)
		return
	}

	var wg sync.WaitGroup
	for _, e := range entries {
		name := e.Name()
		if s.excluded(name) {
			continue
		}
		full := filepath.Join(path, name)

		if e.IsDir() {
			if s.opt.OneFS {
				if dev, ok := devOf(full); ok && dev != s.rootDev {
					continue
				}
			}
			child := &model.Node{Name: name, Dir: true}
			n.Children = append(n.Children, child)
			s.dirs.Add(1)
			if s.tryAcquire() {
				wg.Add(1)
				go func(c *model.Node, p string) {
					defer wg.Done()
					defer s.release()
					s.fillDir(c, p)
				}(child, full)
			} else {
				s.fillDir(child, full)
			}
			continue
		}

		info, err := e.Info()
		if err != nil {
			s.errs.Add(1)
			continue
		}
		if !info.Mode().IsRegular() && info.Mode()&fs.ModeSymlink == 0 {
			continue
		}
		if s.isDuplicate(info) {
			continue
		}
		child := &model.Node{Name: name}
		s.addFile(child, full, info)
		n.Children = append(n.Children, child)
	}
	wg.Wait()

	for _, c := range n.Children {
		n.Size += c.Size
		n.Disk += c.Disk
		n.Files += c.Files
		n.Dirs += c.Dirs
	}
}

func (s *scanner) addFile(n *model.Node, path string, info fs.FileInfo) {
	size := info.Size()
	disk := diskUsage(info)
	if s.opt.Apparent {
		disk = size
	}
	n.Size = size
	n.Disk = disk
	n.Files = 1
	s.files.Add(1)
	s.bytes.Add(disk)
}

// isDuplicate reports whether this file is a further hardlink to data already
// counted, so the same blocks are not charged twice.
func (s *scanner) isDuplicate(info fs.FileInfo) bool {
	id, nlink, ok := linkInfo(info)
	if !ok || nlink <= 1 {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, dup := s.seen[id]; dup {
		return true
	}
	s.seen[id] = struct{}{}
	return false
}

func (s *scanner) tryAcquire() bool {
	select {
	case s.sem <- struct{}{}:
		return true
	default:
		return false
	}
}

func (s *scanner) release() { <-s.sem }
