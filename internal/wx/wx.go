// Package wx 定位并校验微信 3.8.x 的本地附件存储，提供类型分类与路径围栏。
package wx

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
)

var (
	ErrNoData       = errors.New("没有找到微信数据")
	ErrUnsupported  = errors.New("不支持的微信版本")
	ErrNoPermission = errors.New("没有读取微信数据的权限")
	ErrInvalidRoot  = errors.New("不是有效的微信数据目录")
)

// Root 描述一个微信 3.8.x 账号的数据根。
type Root struct {
	AccountDir  string // .../<version>/<md5(wxid)>
	MessageTemp string // AccountDir/Message/MessageTemp
	AvatarDir   string // AccountDir/Avatar（可能不存在）
	AccountHash string // 账号目录名
}

// Category 是附件类型，按 MessageTemp/<session>/ 下的一级目录归类。
type Category uint8

const (
	CatVideo Category = iota
	CatImage
	CatFile
	CatOpenData
	CatAudio
	CatHistory
	CatGroupNotice
	CatOther
	CatCount
)

var catNames = [CatCount]string{"视频", "图片", "文件", "OpenData", "音频", "History", "GroupNotice", "其他"}

func (c Category) String() string {
	if int(c) < len(catNames) {
		return catNames[c]
	}
	return "其他"
}

// ParseCategory 把一级目录名映射为类型；未识别的目录归 CatOther。
func ParseCategory(dir string) Category {
	switch dir {
	case "Video":
		return CatVideo
	case "Image":
		return CatImage
	case "File":
		return CatFile
	case "OpenData":
		return CatOpenData
	case "Audio":
		return CatAudio
	case "History":
		return CatHistory
	case "GroupNotice":
		return CatGroupNotice
	default:
		return CatOther
	}
}

// 文件标记。
const (
	FlagRawVideo uint16 = 1 << iota
	FlagThumbnail
	FlagShared
	FlagExternalLink
	FlagUnknownCategory
)

// ClassifyFile 根据目录与文件名给出类型与标记。
func ClassifyFile(dir, name string) (Category, uint16) {
	cat := ParseCategory(dir)
	var flags uint16
	if cat == CatOther && dir != "" && dir != "." {
		flags |= FlagUnknownCategory
	}
	lower := strings.ToLower(name)
	if strings.HasSuffix(lower, "_raw.mp4") {
		flags |= FlagRawVideo
	}
	if isThumbName(lower) {
		flags |= FlagThumbnail
	}
	return cat, flags
}

func isThumbName(lower string) bool {
	for _, suffix := range []string{"_thumb.jpg", "_thumb.jpeg", "_thumb.png", "_thumb.webp", "_thumb.gif"} {
		if strings.HasSuffix(lower, suffix) {
			return true
		}
	}
	return false
}

// DiscoverAccounts 在默认位置查找所有微信 3.8.x 账号，按最近修改时间降序
// （最近活跃的账号在前）。没有任何账号时返回 ErrNoData；此时若发现 4.x
// 的 xwechat_files 目录，返回 ErrUnsupported；权限不足返回 ErrNoPermission。
func DiscoverAccounts() ([]Root, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	return discoverIn(home)
}

// Discover 返回最近活跃的一个账号（兼容单账号场景）。
func Discover() (Root, error) {
	rs, err := DiscoverAccounts()
	if err != nil {
		return Root{}, err
	}
	if len(rs) == 0 {
		return Root{}, fmt.Errorf("%w: 未找到微信 3.8.x 账号数据", ErrNoData)
	}
	return rs[0], nil
}

// discoverIn 便于测试时注入 home，返回所有合法账号。
func discoverIn(home string) ([]Root, error) {
	base := filepath.Join(home, "Library", "Containers", "com.tencent.xinWeChat",
		"Data", "Library", "Application Support", "com.tencent.xinWeChat")
	entries, err := os.ReadDir(base)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			if has4x(home) {
				return nil, fmt.Errorf("%w: 检测到微信 4.x 的 xwechat_files 目录", ErrUnsupported)
			}
			return nil, fmt.Errorf("%w: 未找到微信数据目录", ErrNoData)
		}
		if errors.Is(err, os.ErrPermission) {
			return nil, fmt.Errorf("%w: %v", ErrNoPermission, err)
		}
		return nil, err
	}

	// 3.8.x 结构：<base>/<版本目录>/<账号哈希>/Message/MessageTemp
	var candidates []Root
	seen := map[string]bool{}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		verDir := filepath.Join(base, e.Name())
		accts, err := os.ReadDir(verDir)
		if err != nil {
			if errors.Is(err, os.ErrPermission) {
				return nil, fmt.Errorf("%w: %v", ErrNoPermission, err)
			}
			continue
		}
		for _, a := range accts {
			if !a.IsDir() {
				continue
			}
			if r, err := Validate(filepath.Join(verDir, a.Name())); err == nil {
				abs := filepath.Clean(r.AccountDir)
				if !seen[abs] {
					seen[abs] = true
					candidates = append(candidates, r)
				}
			} else if errors.Is(err, ErrNoPermission) {
				return nil, err
			}
		}
	}
	if len(candidates) == 0 {
		// 只有没有任何 3.8.x 账号时，才把 4.x 目录当作错误报告。
		if has4x(home) {
			return nil, fmt.Errorf("%w: 检测到微信 4.x 的 xwechat_files 目录", ErrUnsupported)
		}
		return nil, fmt.Errorf("%w: 未找到微信 3.8.x 账号数据", ErrNoData)
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		ti, tj := dirModTime(candidates[i].AccountDir), dirModTime(candidates[j].AccountDir)
		if ti != tj {
			return ti > tj
		}
		return candidates[i].AccountDir < candidates[j].AccountDir
	})
	return candidates, nil
}

func has4x(home string) bool {
	for _, p := range []string{
		filepath.Join(home, "Documents", "xwechat_files"),
		filepath.Join(home, "Library", "Containers", "com.tencent.xinWeChat", "Data", "Documents", "xwechat_files"),
	} {
		if st, err := os.Stat(p); err == nil && st.IsDir() {
			return true
		}
	}
	return false
}

func dirModTime(p string) int64 {
	st, err := os.Stat(p)
	if err != nil {
		return 0
	}
	return st.ModTime().UnixNano()
}

// Validate 校验用户给出的目录（账号目录或 MessageTemp 目录）是否为 3.8.x 结构。
func Validate(dir string) (Root, error) {
	if dir == "" {
		return Root{}, fmt.Errorf("%w: 空目录", ErrInvalidRoot)
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return Root{}, err
	}
	abs = filepath.Clean(abs)
	base := filepath.Base(abs)
	if base == "xwechat_files" {
		return Root{}, fmt.Errorf("%w: 检测到微信 4.x 结构", ErrUnsupported)
	}

	// 支持直接选择 MessageTemp。
	if base == "MessageTemp" {
		acct := filepath.Dir(filepath.Dir(abs))
		return buildRoot(acct, abs)
	}
	// 传入 Message 目录时回退两级。
	if base == "Message" {
		acct := filepath.Dir(abs)
		if r, err := buildRoot(acct, filepath.Join(abs, "MessageTemp")); err == nil {
			return r, nil
		}
	}
	// 4.x 结构特征。
	if st, err := os.Stat(filepath.Join(abs, "db_storage")); err == nil && st.IsDir() {
		return Root{}, fmt.Errorf("%w: 检测到微信 4.x 结构", ErrUnsupported)
	}
	return buildRoot(abs, filepath.Join(abs, "Message", "MessageTemp"))
}

func buildRoot(accountDir, messageTemp string) (Root, error) {
	accountDir = filepath.Clean(accountDir)
	messageTemp = filepath.Clean(messageTemp)
	st, err := os.Stat(messageTemp)
	if err != nil {
		if errors.Is(err, os.ErrPermission) {
			return Root{}, fmt.Errorf("%w: %v", ErrNoPermission, err)
		}
		if errors.Is(err, os.ErrNotExist) {
			return Root{}, fmt.Errorf("%w: 缺少 Message/MessageTemp", ErrInvalidRoot)
		}
		return Root{}, err
	}
	if !st.IsDir() {
		return Root{}, fmt.Errorf("%w: MessageTemp 不是目录", ErrInvalidRoot)
	}
	if _, err := os.ReadDir(messageTemp); err != nil {
		if errors.Is(err, os.ErrPermission) {
			return Root{}, fmt.Errorf("%w: %v", ErrNoPermission, err)
		}
		return Root{}, err
	}
	r := Root{
		AccountDir:  accountDir,
		MessageTemp: messageTemp,
		AccountHash: filepath.Base(accountDir),
	}
	avatar := filepath.Join(accountDir, "Avatar")
	if st, err := os.Stat(avatar); err == nil && st.IsDir() {
		r.AvatarDir = avatar
	}
	return r, nil
}

// SessionAvatar 返回会话头像路径，不存在时返回空串。
func (r Root) SessionAvatar(session string) string {
	if r.AvatarDir == "" || session == "" {
		return ""
	}
	for _, ext := range []string{".jpg", ".png"} {
		p := filepath.Join(r.AvatarDir, session+ext)
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	return ""
}

// PathError 把权限错误归为 ErrNoPermission，其余原样返回。
func wrapPathErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, os.ErrPermission) || errors.Is(err, syscall.EACCES) || errors.Is(err, syscall.EPERM) {
		return fmt.Errorf("%w: %v", ErrNoPermission, err)
	}
	return err
}
