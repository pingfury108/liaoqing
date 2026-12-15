package wx

import (
	"os"
	"path/filepath"
	"strings"
)

// SameVolume 报告两个路径是否位于同一磁盘卷（隔离区同卷校验用）。
func SameVolume(a, b string) (bool, error) {
	sa, err := os.Stat(a)
	if err != nil {
		return false, err
	}
	sb, err := os.Stat(b)
	if err != nil {
		return false, err
	}
	if same, known := sameVolumeInfo(sa, sb); known {
		return same, nil
	}
	return sameVolumeByPath(a, b), nil
}

// sameVolumeByPath 是 Windows / 无法读取设备号时的回退：比较盘符或根路径。
func sameVolumeByPath(a, b string) bool {
	va := strings.ToLower(filepath.VolumeName(a))
	vb := strings.ToLower(filepath.VolumeName(b))
	if va != "" || vb != "" {
		return va == vb
	}
	return filepath.VolumeName(filepath.Clean(a)) == filepath.VolumeName(filepath.Clean(b))
}
