package index

import "errors"

// ErrSessionNotFound 表示会话不存在于快照中。
var ErrSessionNotFound = errors.New("会话不存在")

// SelectionSummary 是一次勾选的结果口径。
type SelectionSummary struct {
	Count            int
	LogicalBytes     int64
	ReleasableBytes  int64 // 清空隔离区后可释放（硬链接全选且无外部链接才计入）
	IncompleteGroups []int32
	ExternalSelected int
}

// Summarize 计算已选文件的逻辑大小与预计可释放空间。
// 规则：
//   - 无硬链接组（Group<0）的文件选中即计入可释放；
//   - 内部硬链接组（!External）只有在组内全部扫描路径都被选中时才计入一次 Size；
//   - 外部硬链接组（External）始终不计入可释放。
func (s *Snapshot) Summarize(selected map[string]bool) SelectionSummary {
	var sum SelectionSummary
	if len(selected) == 0 {
		return sum
	}
	groupPicked := make(map[int32]int, 8)
	for id := range selected {
		idx, ok := s.FileIndex(id)
		if !ok {
			continue
		}
		f := &s.Files[idx]
		sum.Count++
		sum.LogicalBytes += f.Size
		if f.Group < 0 {
			sum.ReleasableBytes += f.Size
			continue
		}
		groupPicked[f.Group]++
	}
	for gid, picked := range groupPicked {
		if int(gid) >= len(s.Groups) || picked == 0 {
			continue
		}
		g := &s.Groups[gid]
		if g.External {
			sum.ExternalSelected += picked
			continue
		}
		if picked == len(g.Files) {
			sum.ReleasableBytes += g.Size
		} else {
			sum.IncompleteGroups = append(sum.IncompleteGroups, gid)
		}
	}
	// 保持顺序确定，便于测试与 UI 展示。
	for i := 1; i < len(sum.IncompleteGroups); i++ {
		for j := i; j > 0 && sum.IncompleteGroups[j] < sum.IncompleteGroups[j-1]; j-- {
			sum.IncompleteGroups[j], sum.IncompleteGroups[j-1] = sum.IncompleteGroups[j-1], sum.IncompleteGroups[j]
		}
	}
	return sum
}

// SelectAllLinks 把给定组里的全部路径加入已选集，返回新增的 FileID。
func (s *Snapshot) SelectAllLinks(selected map[string]bool, groupIDs []int32) []string {
	var added []string
	for _, gid := range groupIDs {
		if gid < 0 || int(gid) >= len(s.Groups) {
			continue
		}
		for _, idx := range s.Groups[gid].Files {
			id := s.Files[idx].ID
			if !selected[id] {
				selected[id] = true
				added = append(added, id)
			}
		}
	}
	return added
}

// SessionOf 返回文件所在会话的统计（按会话查找）。
func (s *Snapshot) SessionOf(session string) *SessionStats {
	for i := range s.Sessions {
		if s.Sessions[i].Session == session {
			return &s.Sessions[i]
		}
	}
	return nil
}

// SessionBySession 查找会话，找不到时返回错误。
func (s *Snapshot) SessionBySession(session string) (*SessionStats, error) {
	if st := s.SessionOf(session); st != nil {
		return st, nil
	}
	return nil, ErrSessionNotFound
}
