//go:build windows

package wx

import (
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// discoverPlatformAccounts 在 Windows 上汇总所有可能的数据目录来源：
// 当前用户 home、真实文档目录、微信配置文件中的自定义路径、注册表路径。
// 所有来源都会参与扫描，不因任一来源命中而提前停止。
func discoverPlatformAccounts(home string) ([]Root, error) {
	if home == "" {
		home = windowsHomeDir()
	}
	spec := discoverySpec{
		home:       home,
		documents:  documentsDir(),
		configDirs: windowsConfigDirs(),
		extraBases: windowsRegistryBases(),
		getenv:     os.Getenv,
	}
	return collectAll4x(spec)
}

func platformHome() (string, error) {
	return windowsHomeDir(), nil
}

func windowsHomeDir() string {
	if h, err := os.UserHomeDir(); err == nil && h != "" {
		return h
	}
	if p := os.Getenv("USERPROFILE"); p != "" {
		return p
	}
	drive, path := os.Getenv("HOMEDRIVE"), os.Getenv("HOMEPATH")
	if drive != "" && path != "" {
		return drive + path
	}
	return ""
}

func documentsDir() string {
	if p, err := windows.KnownFolderPath(windows.FOLDERID_Documents, 0); err == nil && p != "" {
		return p
	}
	if home := windowsHomeDir(); home != "" {
		return filepath.Join(home, "Documents")
	}
	return ""
}

func windowsConfigDirs() []string {
	var dirs []string
	seen := make(map[string]bool)
	add := func(p string) {
		p = filepath.Clean(p)
		key := strings.ToLower(p)
		if seen[key] {
			return
		}
		seen[key] = true
		dirs = append(dirs, p)
	}
	for _, env := range []string{"APPDATA", "LOCALAPPDATA"} {
		base := os.Getenv(env)
		if base == "" {
			continue
		}
		add(filepath.Join(base, "Tencent", "xwechat", "config"))
		add(filepath.Join(base, "Tencent", "xwechat"))
		add(filepath.Join(base, "Tencent", "WeChat", "All Users", "config"))
	}
	return dirs
}

func windowsRegistryBases() []string {
	var out []string
	seen := make(map[string]bool)
	for _, subkey := range []string{
		`Software\Tencent\xwechat`,
		`Software\Tencent\xwechat\config`,
		`Software\Tencent\Weixin`,
		`Software\Tencent\WeChat`,
	} {
		for _, p := range registryPaths(subkey) {
			key := strings.ToLower(p)
			if seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, p)
		}
	}
	return out
}

func registryPaths(subkey string) []string {
	k, err := registry.OpenKey(registry.CURRENT_USER, subkey, registry.QUERY_VALUE)
	if err != nil {
		return nil
	}
	defer k.Close()

	names, err := k.ReadValueNames(-1)
	if err != nil {
		return nil
	}
	var out []string
	for _, name := range names {
		low := strings.ToLower(name)
		if low != "filesavepath" &&
			!strings.Contains(low, "path") &&
			!strings.Contains(low, "dir") &&
			!strings.Contains(low, "save") {
			continue
		}
		val, _, err := k.GetStringValue(name)
		if err != nil {
			continue
		}
		val = strings.TrimSpace(val)
		if val == "" || strings.EqualFold(val, "MyDocument:") {
			continue
		}
		out = append(out, extractConfigPaths(val)...)
	}
	return out
}
