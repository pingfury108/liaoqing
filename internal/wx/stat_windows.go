//go:build windows

package wx

import "os"

// FileStat 在 Windows 上暂不提取硬链接身份：全部按独立文件处理
// （逻辑大小与去重大小相同，可释放估算偏保守）。
func FileStat(info os.FileInfo) (dev, ino uint64, nlink uint32, ok bool) {
	return 0, 0, 1, false
}

// sameVolumeInfo 在 Windows 上由 SameVolume 通过盘符判断，不依赖 FileInfo。
func sameVolumeInfo(a, b os.FileInfo) (same bool, known bool) {
	return false, false
}
