//go:build !windows

package wx

import (
	"os"
	"syscall"
)

// FileStat 从 FileInfo 提取 dev/ino/nlink（Unix）。
func FileStat(info os.FileInfo) (dev, ino uint64, nlink uint32, ok bool) {
	if info == nil {
		return 0, 0, 1, false
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, 0, 1, false
	}
	return uint64(st.Dev), uint64(st.Ino), uint32(st.Nlink), true
}

// sameVolumeInfo 比较两个文件是否在同一磁盘卷。
func sameVolumeInfo(a, b os.FileInfo) (same bool, known bool) {
	da, oka := a.Sys().(*syscall.Stat_t)
	db, okb := b.Sys().(*syscall.Stat_t)
	if !oka || !okb {
		return false, false
	}
	return da.Dev == db.Dev, true
}
