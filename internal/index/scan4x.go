package index

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/pingfury108/liaoqing/internal/wx"
)

// scan4x 只读扫描微信 4.x 账号目录（无密钥、仅文件系统元数据）。
// 白名单外目录（db_storage/config/resource/未识别目录等）只累计大小，不进入候选。
func scan4x(ctx context.Context, root wx.Root, onProgress func(Progress)) (*Snapshot, error) {
	snap := &Snapshot{
		Root:      root,
		ScannedAt: time.Now(),
	}
	if root.AccountDir == "" {
		return nil, wx.ErrInvalidRoot
	}
	if st, err := os.Stat(root.AccountDir); err != nil {
		return nil, classifyFSError(err)
	} else if !st.IsDir() {
		return nil, wx.ErrInvalidRoot
	}
	issueSeen := map[string]bool{}
	addIssue := func(p, reason string) {
		if issueSeen[p] {
			return
		}
		issueSeen[p] = true
		snap.Issues = append(snap.Issues, Issue{Path: p, Reason: reason})
	}
	report := func(done int, current string) {
		if onProgress == nil {
			return
		}
		onProgress(Progress{SessionsDone: done, SessionsTotal: 1, FilesDone: len(snap.Files), Current: current})
	}
	report(0, "")
	walkErr := filepath.WalkDir(root.AccountDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			rel := relOrName(root.AccountDir, p)
			reason := err.Error()
			if os.IsPermission(err) {
				reason = "无权限读取"
			}
			if p == root.AccountDir {
				return classifyFSError(err)
			}
			addIssue(filepath.ToSlash(rel), reason)
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if p == root.AccountDir {
			return nil
		}
		if d.Type()&fs.ModeSymlink != 0 {
			addIssue(filepath.ToSlash(relOrName(root.AccountDir, p)), "符号链接已跳过")
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			addIssue(filepath.ToSlash(relOrName(root.AccountDir, p)), err.Error())
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		rel := filepath.ToSlash(relOrName(root.AccountDir, p))
		if !wx.Cleanable4xRel(rel) {
			snap.ProtectedBytes += info.Size()
			// 说明未识别目录；受保护的 db_storage/config/resource 无需逐文件报错。
			segs := strings.Split(rel, "/")
			top := strings.ToLower(segs[0])
			switch top {
			case "db_storage", "config", "resource", "apm_record":
			default:
				key := segs[0]
				if top == "msg" && len(segs) > 1 {
					key = "msg/" + segs[1]
				}
				addIssue(key, "受保护或未识别目录：仅统计，不参与清理")
			}
			return nil
		}
		cls, ok := wx.Classify4x(rel)
		if !ok {
			snap.ProtectedBytes += info.Size()
			return nil
		}
		f := File{
			ID:       FileID(cls.Session, rel),
			Session:  cls.Session,
			Category: cls.Category,
			Dir:      cls.Dir,
			Rel:      rel,
			Name:     filepath.Base(rel),
			Size:     info.Size(),
			ModTime:  info.ModTime().UnixNano(),
			Group:    -1,
			Flags:    cls.Flags,
		}
		if dev, ino, nlink, ok := wx.FileStat(info); ok {
			f.Dev = dev
			f.Ino = ino
			f.Nlink = nlink
		}
		snap.Files = append(snap.Files, f)
		if len(snap.Files)%256 == 0 {
			report(0, filepath.Base(rel))
		}
		return nil
	})
	if walkErr != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, walkErr
	}
	buildGroupsAndTotals(snap)
	snap.recomputeSessions(nil)
	report(1, "")
	return snap, nil
}
