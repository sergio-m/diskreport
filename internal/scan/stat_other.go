//go:build !unix

package scan

import (
	"io/fs"

	"github.com/sergio-m/diskreport/internal/model"
)

func diskUsage(info fs.FileInfo) int64 { return info.Size() }

func devOf(string) (uint64, bool) { return 0, false }

func linkInfo(fs.FileInfo) (fileID, uint64, bool) { return fileID{}, 0, false }

func volumeOf(string) (*model.Volume, bool) { return nil, false }
