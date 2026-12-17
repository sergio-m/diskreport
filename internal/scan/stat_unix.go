//go:build unix

package scan

import (
	"io/fs"
	"syscall"

	"github.com/sergio-m/diskreport/internal/model"
)

// diskUsage returns the bytes actually allocated for a file, which is what the
// volume reports as used. Sparse files and small files in large blocks differ
// from their apparent length.
func diskUsage(info fs.FileInfo) int64 {
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		return int64(st.Blocks) * 512
	}
	return info.Size()
}

func devOf(path string) (uint64, bool) {
	var st syscall.Stat_t
	if err := syscall.Stat(path, &st); err != nil {
		return 0, false
	}
	return uint64(st.Dev), true
}

func linkInfo(info fs.FileInfo) (fileID, uint64, bool) {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return fileID{}, 0, false
	}
	return fileID{dev: uint64(st.Dev), ino: uint64(st.Ino)}, uint64(st.Nlink), true
}

// volumeOf reports the size, used and free space of the filesystem holding path.
func volumeOf(path string) (*model.Volume, bool) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return nil, false
	}
	bsize := int64(st.Bsize)
	total := int64(st.Blocks) * bsize
	free := int64(st.Bfree) * bsize
	avail := int64(st.Bavail) * bsize
	return &model.Volume{
		Total: total,
		Used:  total - free,
		Free:  free,
		Avail: avail,
	}, true
}
