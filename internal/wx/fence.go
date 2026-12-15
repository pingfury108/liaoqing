package wx

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Fence 校验 rel 是 base 内的相对路径（不含 ..、不是绝对路径），返回连接后的绝对路径。
// 它不访问文件系统；符号链接检查见 CheckNoSymlink。
func Fence(base, rel string) (string, error) {
	if base == "" {
		return "", fmt.Errorf("路径围栏：base 为空")
	}
	if rel == "" {
		return "", fmt.Errorf("路径围栏：相对路径为空")
	}
	if filepath.IsAbs(rel) {
		return "", fmt.Errorf("路径围栏：拒绝绝对路径 %q", rel)
	}
	clean := filepath.Clean(rel)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("路径围栏：拒绝越界路径 %q", rel)
	}
	if filepath.IsAbs(clean) {
		return "", fmt.Errorf("路径围栏：拒绝绝对路径 %q", rel)
	}
	target := filepath.Join(filepath.Clean(base), clean)
	relBack, err := filepath.Rel(filepath.Clean(base), target)
	if err != nil || relBack == ".." || strings.HasPrefix(relBack, ".."+string(filepath.Separator)) || filepath.IsAbs(relBack) {
		return "", fmt.Errorf("路径围栏：路径越界 %q", rel)
	}
	return target, nil
}

// CheckNoSymlink 从 base 开始逐级 Lstat 到 rel 指向的路径，任何一级为符号链接都返回错误。
func CheckNoSymlink(base, rel string) (string, error) {
	target, err := Fence(base, rel)
	if err != nil {
		return "", err
	}
	cleanBase := filepath.Clean(base)
	cleanRel := filepath.Clean(rel)
	cur := cleanBase
	parts := strings.Split(cleanRel, string(filepath.Separator))
	// base 本身也检查（防止传入的 base 是符号链接）。
	if st, err := os.Lstat(cur); err != nil {
		return "", err
	} else if st.Mode()&os.ModeSymlink != 0 {
		return "", fmt.Errorf("路径围栏：%s 是符号链接", cur)
	}
	for _, part := range parts {
		if part == "" || part == "." {
			continue
		}
		cur = filepath.Join(cur, part)
		st, err := os.Lstat(cur)
		if err != nil {
			return "", err
		}
		if st.Mode()&os.ModeSymlink != 0 {
			return "", fmt.Errorf("路径围栏：%s 是符号链接", cur)
		}
	}
	return target, nil
}

// IsWithin 报告 target 是否位于 base 之内（含 base 本身）。
func IsWithin(base, target string) bool {
	rel, err := filepath.Rel(filepath.Clean(base), filepath.Clean(target))
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel))
}
