// Package index 只读扫描 MessageTemp 下的附件元数据，按硬链接口径计算占用。
package index

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/pingfury108/liaoqing/internal/wx"
)

// File 是一个附件文件的元数据。不包含任何消息内容。
type File struct {
	ID       string
	Session  string
	Category wx.Category
	Dir      string // 一级目录原名（未知目录保留原名）
	Rel      string // 相对 MessageTemp/<session> 的路径
	Name     string
	Size     int64
	ModTime  int64 // UnixNano
	Dev      uint64
	Ino      uint64
	Nlink    uint32
	Group    int32 // 硬链接组下标，-1 表示未分组
	Flags    uint16
}

// LinkGroup 是一组指向同一 inode 的扫描路径。
type LinkGroup struct {
	Files    []int32
	Size     int64
	External bool // nlink 大于扫描到的链接份数：扫描范围外还有硬链接
}

// SessionStats 是单个会话的汇总，不含文件列表。
type SessionStats struct {
	Session      string
	Files        int
	LogicalBytes int64
	ByCategory   [wx.CatCount]int64
	Avatar       string
}

// Issue 是扫描中未静默跳过的问题（权限不足、符号链接、读取失败等）。
type Issue struct {
	Path   string
	Reason string
}

// Progress 是扫描进度快照。
type Progress struct {
	SessionsDone  int
	SessionsTotal int
	FilesDone     int
	Current       string
}

// Snapshot 是一次扫描的不可变结果。
type Snapshot struct {
	Root           wx.Root
	ScannedAt      time.Time
	Sessions       []SessionStats // 按逻辑大小降序
	Files          []File
	Groups         []LinkGroup
	Issues         []Issue
	LogicalBytes   int64
	DedupBytes     int64
	ProtectedBytes int64 // 4.x 受保护目录（db_storage/config/resource/未识别等）占用量，仅统计
	index          map[string]int32
}

// FileIndex 返回 FileID 在 Files 中的下标。
func (s *Snapshot) FileIndex(id string) (int32, bool) {
	if s.index == nil {
		s.index = make(map[string]int32, len(s.Files))
		for i := range s.Files {
			s.index[s.Files[i].ID] = int32(i)
		}
	}
	i, ok := s.index[id]
	return i, ok
}

// FileByID 返回对应的文件。
func (s *Snapshot) FileByID(id string) (File, bool) {
	i, ok := s.FileIndex(id)
	if !ok {
		return File{}, false
	}
	return s.Files[i], true
}

// FileID 生成跨会话唯一的文件标识。
func FileID(session, rel string) string {
	return session + "/" + filepath.ToSlash(rel)
}

type sessionAcc struct {
	stats SessionStats
	start int // Files 起始下标
}

// Scan 只读扫描 root.MessageTemp。它不写任何文件，也不读取消息数据库。
func Scan(ctx context.Context, root wx.Root, onProgress func(Progress)) (*Snapshot, error) {
	if root.Layout == wx.Layout4x {
		return scan4x(ctx, root, onProgress)
	}
	snap := &Snapshot{
		Root:      root,
		ScannedAt: time.Now(),
	}
	if root.MessageTemp == "" {
		return nil, wx.ErrInvalidRoot
	}
	entries, err := os.ReadDir(root.MessageTemp)
	if err != nil {
		return nil, classifyFSError(err)
	}
	sessionDirs := make([]string, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() {
			sessionDirs = append(sessionDirs, e.Name())
		} else if e.Type()&fs.ModeSymlink != 0 {
			snap.Issues = append(snap.Issues, Issue{Path: e.Name(), Reason: "符号链接已跳过"})
		}
	}
	sort.Strings(sessionDirs)
	total := len(sessionDirs)
	accs := make([]*sessionAcc, 0, total)

	report := func(done int, current string) {
		if onProgress == nil {
			return
		}
		onProgress(Progress{SessionsDone: done, SessionsTotal: total, FilesDone: len(snap.Files), Current: current})
	}
	report(0, "")

	for si, session := range sessionDirs {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		acc := &sessionAcc{
			stats: SessionStats{Session: session, Avatar: root.SessionAvatar(session)},
			start: len(snap.Files),
		}
		sessionPath := filepath.Join(root.MessageTemp, session)
		walkErr := filepath.WalkDir(sessionPath, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				rel := relOrName(sessionPath, path)
				reason := err.Error()
				if os.IsPermission(err) {
					reason = "无权限读取"
				}
				snap.Issues = append(snap.Issues, Issue{Path: filepath.Join(session, rel), Reason: reason})
				if d != nil && d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			if path == sessionPath {
				return nil
			}
			if d.Type()&fs.ModeSymlink != 0 {
				snap.Issues = append(snap.Issues, Issue{Path: filepath.Join(session, relOrName(sessionPath, path)), Reason: "符号链接已跳过"})
				if d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if d.IsDir() {
				return nil
			}
			if !d.Type().IsRegular() {
				snap.Issues = append(snap.Issues, Issue{Path: filepath.Join(session, relOrName(sessionPath, path)), Reason: "非常规文件已跳过"})
				return nil
			}
			info, err := d.Info()
			if err != nil {
				snap.Issues = append(snap.Issues, Issue{Path: filepath.Join(session, relOrName(sessionPath, path)), Reason: err.Error()})
				return nil
			}
			rel := relOrName(sessionPath, path)
			rel = filepath.ToSlash(rel)
			dir, name := splitDirName(rel)
			cat, flags := wx.ClassifyFile(dir, name)
			if dir == "." || dir == "" {
				flags |= wx.FlagUnknownCategory
				dir = "."
			}
			f := File{
				ID:       FileID(session, filepath.FromSlash(rel)),
				Session:  session,
				Category: cat,
				Dir:      dir,
				Rel:      rel,
				Name:     name,
				Size:     info.Size(),
				ModTime:  info.ModTime().UnixNano(),
				Group:    -1,
				Flags:    flags,
			}
			if dev, ino, nlink, ok := wx.FileStat(info); ok {
				f.Dev = dev
				f.Ino = ino
				f.Nlink = nlink
			}
			snap.Files = append(snap.Files, f)
			acc.stats.Files++
			acc.stats.LogicalBytes += f.Size
			acc.stats.ByCategory[cat] += f.Size
			if len(snap.Files)%256 == 0 {
				report(si, session)
			}
			return nil
		})
		if walkErr != nil && !os.IsNotExist(walkErr) {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			snap.Issues = append(snap.Issues, Issue{Path: session, Reason: walkErr.Error()})
		}
		accs = append(accs, acc)
		// 每文件夹刷新进度；大会话内部每 256 个文件在主循环回调已足够。
		report(si+1, session)
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	buildGroupsAndTotals(snap)

	// 会话统计
	for _, a := range accs {
		snap.Sessions = append(snap.Sessions, a.stats)
	}
	sort.SliceStable(snap.Sessions, func(i, j int) bool {
		if snap.Sessions[i].LogicalBytes != snap.Sessions[j].LogicalBytes {
			return snap.Sessions[i].LogicalBytes > snap.Sessions[j].LogicalBytes
		}
		return snap.Sessions[i].Session < snap.Sessions[j].Session
	})
	return snap, nil
}

func classifyFSError(err error) error {
	if err == nil {
		return nil
	}
	if os.IsPermission(err) {
		return fmt.Errorf("%w: %v", wx.ErrNoPermission, err)
	}
	return err
}

func relOrName(base, path string) string {
	rel, err := filepath.Rel(base, path)
	if err != nil {
		return filepath.Base(path)
	}
	return rel
}

// splitDirName 取第一个路径分量作为目录名。
func splitDirName(rel string) (dir, name string) {
	rel = filepath.ToSlash(rel)
	i := strings.IndexByte(rel, '/')
	if i < 0 {
		return ".", rel
	}
	dir = rel[:i]
	if j := strings.LastIndexByte(rel, '/'); j >= 0 {
		name = rel[j+1:]
	} else {
		name = rel
	}
	return dir, name
}

type devIno struct {
	Dev uint64
	Ino uint64
}

func buildGroupsAndTotals(snap *Snapshot) {
	snap.DedupBytes = 0
	for i := range snap.Files {
		f := &snap.Files[i]
		f.Group = -1
		f.Flags &^= wx.FlagShared | wx.FlagExternalLink
	}
	// 按 inode 聚合（只对 nlink>1 或重复出现过的路径建组）。
	byKey := make(map[devIno][]int32, len(snap.Files))
	seen := make(map[devIno]struct{}, len(snap.Files))
	for i := range snap.Files {
		f := &snap.Files[i]
		if f.Ino != 0 || f.Dev != 0 || f.Nlink > 1 {
			key := devIno{f.Dev, f.Ino}
			if _, ok := seen[key]; !ok {
				seen[key] = struct{}{}
				snap.DedupBytes += f.Size
			}
			snap.LogicalBytes += f.Size
			if f.Nlink > 1 {
				byKey[key] = append(byKey[key], int32(i))
			}
		} else {
			// 没有可用的 inode 信息（非 unix 或不支持的文件系统）：按单文件计。
			snap.DedupBytes += f.Size
			snap.LogicalBytes += f.Size
		}
	}
	// 注意：nlink>1 的所有路径都会先被收集，再检查是否有同一 inode 被看到多次但 nlink==1（异常情况）。
	// 正常文件系统中 nlink 与可见路径数可能不一致，这正是 External 的来源。
	for key, idxs := range byKey {
		g := LinkGroup{Size: snap.Files[idxs[0]].Size}
		// 统计每个组内所有路径（可能因底层 readdir 重名、跨会话等重复）。
		// 去重同一路径不会重复出现；只需按扫描结果计算份数。
		g.Files = idxs
		nlink := uint32(0)
		for _, idx := range idxs {
			if snap.Files[idx].Nlink > nlink {
				nlink = snap.Files[idx].Nlink
			}
		}
		g.External = uint32(len(idxs)) < nlink
		gid := int32(len(snap.Groups))
		snap.Groups = append(snap.Groups, g)
		for _, idx := range idxs {
			snap.Files[idx].Group = gid
			if g.External {
				snap.Files[idx].Flags |= wx.FlagShared | wx.FlagExternalLink
			} else if len(idxs) > 1 || nlink > 1 {
				snap.Files[idx].Flags |= wx.FlagShared
			}
		}
		_ = key
	}
	snap.index = make(map[string]int32, len(snap.Files))
	for i := range snap.Files {
		snap.index[snap.Files[i].ID] = int32(i)
	}
}
