package wx

import (
	"os/exec"
	"path/filepath"
	"runtime"
)

// OpenWithDefaultApp 用系统默认应用打开文件（只读预览：视频、图片、PDF 等）。
// 在 macOS 上等价于 `open <path>`，Linux 用 xdg-open，Windows 用 Shell start。
func OpenWithDefaultApp(path string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", path)
	case "windows":
		cmd = exec.Command("cmd", "/c", "start", "", path)
	default:
		cmd = exec.Command("xdg-open", path)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

// RevealInFileManager 在系统文件管理器中显示该文件（macOS Finder / Windows 资源管理器 / Linux 打开所在目录）。
func RevealInFileManager(path string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", "-R", path)
	case "windows":
		cmd = exec.Command("explorer", "/select,"+path)
	default:
		cmd = exec.Command("xdg-open", filepath.Dir(path))
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
