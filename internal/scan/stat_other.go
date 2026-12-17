//go:build !unix

package scan

import "io/fs"

func diskUsage(info fs.FileInfo) int64 { return info.Size() }

func devOf(string) (uint64, bool) { return 0, false }

func linkInfo(fs.FileInfo) (fileID, uint64, bool) { return fileID{}, 0, false }
