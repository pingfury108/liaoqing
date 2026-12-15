package wx

import "os/exec"

// DefaultProcessChecker 用进程名检查微信是否运行。
type DefaultProcessChecker struct{}

// WeChatRunning 报告微信客户端是否正在运行。
func (DefaultProcessChecker) WeChatRunning() bool {
	if err := exec.Command("pgrep", "-x", "WeChat").Run(); err == nil {
		return true
	}
	return false
}
