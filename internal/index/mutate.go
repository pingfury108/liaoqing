package index

import (
	"sort"
	"time"

	"github.com/pingfury108/liaoqing/internal/wx"
)

// Rebuild 用文件列表重建统计、硬链接组与会话汇总。
func Rebuild(root wx.Root, files []File, issues []Issue, scannedAt time.Time, keepSessions []SessionStats) *Snapshot {
	snap := &Snapshot{
		Root:      root,
		ScannedAt: scannedAt,
		Files:     files,
		Issues:    issues,
	}
	buildGroupsAndTotals(snap)
	snap.recomputeSessions(keepSessions)
	return snap
}

func (s *Snapshot) recomputeSessions(keep []SessionStats) {
	avatars := map[string]string{}
	for _, st := range keep {
		avatars[st.Session] = st.Avatar
	}
	bySess := map[string]*SessionStats{}
	var order []string
	ensure := func(id string) *SessionStats {
		if st, ok := bySess[id]; ok {
			return st
		}
		st := &SessionStats{Session: id, Avatar: avatars[id]}
		if st.Avatar == "" && s.Root.AvatarDir != "" {
			st.Avatar = s.Root.SessionAvatar(id)
		}
		bySess[id] = st
		order = append(order, id)
		return st
	}
	for _, st := range keep {
		ensure(st.Session)
	}
	for i := range s.Files {
		f := &s.Files[i]
		st := ensure(f.Session)
		st.Files++
		st.LogicalBytes += f.Size
		st.ByCategory[f.Category] += f.Size
	}
	sess := make([]SessionStats, 0, len(order))
	for _, id := range order {
		sess = append(sess, *bySess[id])
	}
	sort.SliceStable(sess, func(i, j int) bool {
		if sess[i].LogicalBytes != sess[j].LogicalBytes {
			return sess[i].LogicalBytes > sess[j].LogicalBytes
		}
		return sess[i].Session < sess[j].Session
	})
	s.Sessions = sess
}

// RemoveFiles 返回移除指定文件后的新快照（清理移出后使用）。
// 对同 inode 的剩余文件减少 Nlink 计数，保持硬链接可释放口径正确。
func (s *Snapshot) RemoveFiles(ids map[string]bool) *Snapshot {
	if len(ids) == 0 {
		return s
	}
	type key struct {
		dev, ino uint64
	}
	removedInodes := map[key]uint32{}
	files := make([]File, 0, len(s.Files))
	for _, f := range s.Files {
		if ids[f.ID] {
			removedInodes[key{f.Dev, f.Ino}]++
			continue
		}
		files = append(files, f)
	}
	for i := range files {
		f := &files[i]
		if n := removedInodes[key{f.Dev, f.Ino}]; n > 0 && f.Nlink > 0 {
			if f.Nlink > n {
				f.Nlink -= n
			} else {
				f.Nlink = 1
			}
		}
	}
	out := Rebuild(s.Root, files, s.Issues, s.ScannedAt, s.Sessions)
	out.ProtectedBytes = s.ProtectedBytes
	return out
}

// AddFiles 返回还原文件后的新快照（还原到微信目录后使用）。
func (s *Snapshot) AddFiles(added []File) *Snapshot {
	if len(added) == 0 {
		return s
	}
	type key struct {
		dev, ino uint64
	}
	addedInodes := map[key]uint32{}
	for _, f := range added {
		addedInodes[key{f.Dev, f.Ino}]++
	}
	files := make([]File, 0, len(s.Files)+len(added))
	for _, f := range s.Files {
		if n := addedInodes[key{f.Dev, f.Ino}]; n > 0 {
			f.Nlink += n
		}
		files = append(files, f)
	}
	for _, f := range added {
		f.Group = -1
		f.Flags &^= wx.FlagShared | wx.FlagExternalLink
		files = append(files, f)
	}
	out := Rebuild(s.Root, files, s.Issues, s.ScannedAt, s.Sessions)
	out.ProtectedBytes = s.ProtectedBytes
	return out
}
