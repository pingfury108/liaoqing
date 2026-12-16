package wx

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"unicode/utf16"
)

const maxConfigFileBytes = 64 * 1024

var (
	winPathRE   = regexp.MustCompile(`(?i)[A-Za-z]:[\\/][^\r\n\x00-\x1f"'<>|]*`)
	envPathRE   = regexp.MustCompile(`(?i)%[A-Za-z0-9_()]+%[\\/][^\r\n\x00-\x1f"'<>|]*`)
	bareDriveRE = regexp.MustCompile(`^[A-Za-z]:$`)
)

// discoverySpec 汇总 Windows 4.x 账号发现所需的所有候选来源。
// 所有来源的结果取并集，不会因为先找到一个目录而提前停止。
type discoverySpec struct {
	home       string
	documents  string
	extraBases []string
	configDirs []string
	getenv     func(string) string
}

// collectAll4x 从 home、文档目录、配置文件路径、注册表路径等所有来源
// 收集 4.x 账号。每个来源都会扫描，并按账号目录去重。
func collectAll4x(spec discoverySpec) ([]Root, error) {
	getenv := spec.getenv
	if getenv == nil {
		getenv = os.Getenv
	}

	var bases []string
	if spec.home != "" {
		bases = append(bases, spec.home, filepath.Join(spec.home, "Documents"))
	}
	if spec.documents != "" {
		bases = append(bases, spec.documents)
	}
	bases = append(bases, spec.extraBases...)
	bases = append(bases, readConfigBasesFromDirs(spec.configDirs, getenv)...)

	parents := candidate4xParents(bases, getenv)
	seen := make(map[string]bool)
	var roots []Root
	add := func(r Root) {
		key := pathKey(r.AccountDir)
		if seen[key] {
			return
		}
		seen[key] = true
		roots = append(roots, r)
	}

	var permErr error
	onPerm := func(err error) {
		if permErr == nil && errors.Is(err, os.ErrPermission) {
			permErr = err
		}
	}
	for _, parent := range parents {
		scan4xAccountParent(parent, add, onPerm)
	}

	if len(roots) == 0 {
		if permErr != nil {
			return nil, fmt.Errorf("%w: %v", ErrNoPermission, permErr)
		}
		return nil, fmt.Errorf("%w: 未找到微信账号数据", ErrNoData)
	}
	sort.SliceStable(roots, func(i, j int) bool {
		ti, tj := dirModTime(roots[i].AccountDir), dirModTime(roots[j].AccountDir)
		if ti != tj {
			return ti > tj
		}
		return roots[i].AccountDir < roots[j].AccountDir
	})
	return roots, nil
}

// candidate4xParents 把每个来源路径扩展为可能包含账号目录的父目录：
// 既检查 base 本身（兼容配置直接指向账号父目录），也检查 base/xwechat_files。
func candidate4xParents(bases []string, getenv func(string) string) []string {
	var out []string
	seen := make(map[string]bool)
	add := func(p string) {
		p = normalizeCandidatePath(p, getenv)
		if p == "" {
			return
		}
		key := pathKey(p)
		if seen[key] {
			return
		}
		seen[key] = true
		out = append(out, p)
	}
	for _, raw := range bases {
		base := normalizeCandidatePath(raw, getenv)
		if base == "" {
			continue
		}
		add(base)
		if !strings.EqualFold(filepath.Base(base), "xwechat_files") {
			add(filepath.Join(base, "xwechat_files"))
		}
	}
	return out
}

func scan4xAccountParent(dir string, add func(Root), onPerm func(error)) {
	st, err := os.Stat(dir)
	if err != nil {
		if onPerm != nil && errors.Is(err, os.ErrPermission) {
			onPerm(err)
		}
		return
	}
	if !st.IsDir() {
		return
	}

	if db, err := os.Stat(filepath.Join(dir, "db_storage")); err == nil && db.IsDir() {
		if r, err := build4xRoot(dir); err == nil {
			add(r)
		} else if onPerm != nil && errors.Is(err, ErrNoPermission) {
			onPerm(err)
		}
	} else if onPerm != nil && errors.Is(err, os.ErrPermission) {
		onPerm(err)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		if onPerm != nil && errors.Is(err, os.ErrPermission) {
			onPerm(err)
		}
		return
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		acct := filepath.Join(dir, e.Name())
		if st, err := os.Stat(filepath.Join(acct, "db_storage")); err != nil || !st.IsDir() {
			if onPerm != nil && errors.Is(err, os.ErrPermission) {
				onPerm(err)
			}
			continue
		}
		if r, err := build4xRoot(acct); err == nil {
			add(r)
		} else if onPerm != nil && errors.Is(err, ErrNoPermission) {
			onPerm(err)
		}
	}
}

func readConfigBasesFromDirs(dirs []string, getenv func(string) string) []string {
	var out []string
	seen := make(map[string]bool)
	add := func(p string) {
		p = normalizeCandidatePath(p, getenv)
		if p == "" {
			return
		}
		key := pathKey(p)
		if seen[key] {
			return
		}
		seen[key] = true
		out = append(out, p)
	}

	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			f, err := os.Open(filepath.Join(dir, e.Name()))
			if err != nil {
				continue
			}
			data, readErr := io.ReadAll(io.LimitReader(f, maxConfigFileBytes))
			_ = f.Close()
			if readErr != nil && len(data) == 0 {
				continue
			}
			text := decodeConfigText(data)
			for _, p := range extractConfigPaths(text) {
				add(p)
			}
		}
	}
	return out
}

func decodeConfigText(raw []byte) string {
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	if len(raw) >= 2 {
		if raw[0] == 0xFF && raw[1] == 0xFE {
			return decodeUTF16(raw[2:], true)
		}
		if raw[0] == 0xFE && raw[1] == 0xFF {
			return decodeUTF16(raw[2:], false)
		}
	}
	// 无 BOM 的 UTF-16LE：前几个 ASCII 字符间隔出现 NUL。
	if len(raw) >= 4 && raw[0] != 0 && raw[1] == 0 && raw[2] != 0 && raw[3] == 0 {
		return decodeUTF16(raw, true)
	}
	return string(raw)
}

func decodeUTF16(raw []byte, littleEndian bool) string {
	if len(raw) < 2 {
		return ""
	}
	n := len(raw) / 2
	u := make([]uint16, 0, n)
	for i := 0; i+1 < len(raw); i += 2 {
		var v uint16
		if littleEndian {
			v = uint16(raw[i]) | uint16(raw[i+1])<<8
		} else {
			v = uint16(raw[i])<<8 | uint16(raw[i+1])
		}
		u = append(u, v)
	}
	return string(utf16.Decode(u))
}

// extractConfigPaths 从配置文本中提取所有路径候选。
// 支持 JSON 字段值、逐行纯路径，以及任意文本中的 Windows 绝对路径；
// 所有匹配路径都会被返回，而不是只取第一个。
func extractConfigPaths(content string) []string {
	content = strings.TrimSpace(strings.TrimPrefix(content, "\ufeff"))
	if content == "" {
		return nil
	}

	var out []string
	seen := make(map[string]bool)
	add := func(p string) {
		p = trimPathValue(p)
		if p == "" {
			return
		}
		if seen[p] {
			return
		}
		seen[p] = true
		out = append(out, p)
	}

	if content[0] == '{' || content[0] == '[' {
		var v any
		if json.Unmarshal([]byte(content), &v) == nil {
			var walk func(any)
			walk = func(x any) {
				switch t := x.(type) {
				case map[string]any:
					for _, v := range t {
						walk(v)
					}
				case []any:
					for _, v := range t {
						walk(v)
					}
				case string:
					for _, p := range extractPathsFromText(t) {
						add(p)
					}
				}
			}
			walk(v)
			return out
		}
	}

	normalized := strings.ReplaceAll(content, "\r\n", "\n")
	normalized = strings.ReplaceAll(normalized, "\r", "\n")
	for _, line := range strings.Split(normalized, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, "//") {
			continue
		}
		// 纯 POSIX 绝对路径整行（便于非 Windows 环境测试与少数配置）
		if strings.HasPrefix(trimmed, "/") && !strings.HasPrefix(trimmed, "//") && !strings.ContainsAny(trimmed, "\t") {
			add(trimmed)
			continue
		}
		for _, p := range extractPathsFromText(trimmed) {
			add(p)
		}
	}
	return out
}

func extractPathsFromText(s string) []string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	if (len(s) >= 3 && bareDriveRE.MatchString(s[:2]) && (s[2] == '\\' || s[2] == '/')) ||
		(strings.HasPrefix(s, "/") && !strings.HasPrefix(s, "//") && !strings.ContainsAny(s, "\t")) ||
		envPathRE.MatchString(s) && strings.HasPrefix(s, "%") {
		if p := trimPathValue(s); p != "" {
			return []string{p}
		}
	}
	var out []string
	for _, m := range winPathRE.FindAllString(s, -1) {
		if p := trimPathValue(m); p != "" {
			out = append(out, p)
		}
	}
	for _, m := range envPathRE.FindAllString(s, -1) {
		if p := trimPathValue(m); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func trimPathValue(s string) string {
	s = strings.TrimSpace(s)
	s = strings.Trim(s, `"'`)
	s = strings.TrimRight(s, " \t;,")
	if s == "" || strings.EqualFold(s, "MyDocument:") {
		return ""
	}
	return s
}

func normalizeCandidatePath(p string, getenv func(string) string) string {
	p = trimPathValue(p)
	if p == "" {
		return ""
	}
	if getenv != nil {
		p = expandPercentEnv(p, getenv)
	}
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	if runtime.GOOS == "windows" {
		p = strings.ReplaceAll(p, "/", `\`)
		if bareDriveRE.MatchString(p) {
			p += `\`
		}
	}
	return filepath.Clean(p)
}

func expandPercentEnv(s string, getenv func(string) string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		if s[i] != '%' {
			b.WriteByte(s[i])
			i++
			continue
		}
		j := strings.IndexByte(s[i+1:], '%')
		if j <= 0 {
			b.WriteByte(s[i])
			i++
			continue
		}
		name := s[i+1 : i+1+j]
		if v := getenv(name); v != "" {
			b.WriteString(v)
			i += j + 2
			continue
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}

func pathKey(p string) string {
	p = filepath.Clean(p)
	if runtime.GOOS == "windows" {
		return strings.ToLower(p)
	}
	return p
}
