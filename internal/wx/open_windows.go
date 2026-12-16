//go:build windows

package wx

import "golang.org/x/sys/windows"

// shellExecute 作为变量便于 Windows 单测替换。
var shellExecute = windows.ShellExecute

func openWithDefaultApp(path string) error {
	verb, err := windows.UTF16PtrFromString("open")
	if err != nil {
		return err
	}
	file, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	// 使用 ShellExecuteW 直接调用系统文件关联，不经过 cmd.exe，因此不会弹出终端窗口。
	return shellExecute(0, verb, file, nil, nil, windows.SW_SHOWNORMAL)
}
