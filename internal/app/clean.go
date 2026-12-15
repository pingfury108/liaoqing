package app

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"time"

	"github.com/pingfury108/liaoqing/internal/index"
	"github.com/pingfury108/liaoqing/internal/quarantine"
	"github.com/pingfury108/liaoqing/internal/wx"
)

func (a *App) initQuarantine(dir string) {
	if dir == "" {
		if a.dataDir != "" {
			dir = filepath.Join(a.dataDir, "quarantine")
		} else if d, err := quarantine.DefaultDir(); err == nil {
			dir = d
		} else {
			dir = "liaoqing-quarantine"
		}
	}
	a.Q = quarantine.New(dir, func() bool {
		return a.checkRunning != nil && a.checkRunning()
	})
}

func (a *App) startupQuarantine() {
	if a.Q == nil {
		return
	}
	probs, _ := a.Q.Recover()
	a.loadBatches()
	if len(probs) > 0 {
		a.showResult("隔离区恢复提示", failureLines(probs))
	}
}

func (a *App) loadBatches() {
	if a.Q == nil {
		return
	}
	bs, err := a.Q.List()
	if err == nil {
		a.Batches.Set(bs)
	}
}

func (a *App) refreshRunning() bool {
	r := a.checkRunning != nil && a.checkRunning()
	a.WeChatRunning.Set(r)
	return r
}

func (a *App) openCleanup() {
	if a.Snap.Peek() == nil || len(a.sel) == 0 {
		return
	}
	a.refreshRunning()
	a.rebuildCleanup()
	a.CleanupOpen.Set(true)
}

func (a *App) rebuildCleanup() {
	snap := a.Snap.Peek()
	if snap == nil {
		a.Cleanup.Set(nil)
		return
	}
	files := make([]index.File, 0, len(a.sel))
	for id := range a.sel {
		if f, ok := snap.FileByID(id); ok {
			files = append(files, f)
		}
	}
	sort.SliceStable(files, func(i, j int) bool {
		if files[i].Session != files[j].Session {
			return files[i].Session < files[j].Session
		}
		return files[i].Size > files[j].Size
	})
	a.Cleanup.Set(&CleanupView{Files: files, Sum: snap.Summarize(a.sel)})
}

// runOp 在后台执行文件操作，并把结果 Post 回主线程；测试可用 SyncOps 同步执行。
func runOp[T any](a *App, work func() (T, error), done func(T, error)) {
	if a.SyncOps {
		v, err := work()
		a.Busy.Set(false)
		done(v, err)
		return
	}
	c := a.ctx
	go func() {
		v, err := work()
		if c == nil {
			return
		}
		c.Post(func() {
			a.Busy.Set(false)
			done(v, err)
		})
	}()
}

func (a *App) confirmCleanup() {
	cv := a.Cleanup.Peek()
	if cv == nil || len(cv.Files) == 0 {
		return
	}
	if a.refreshRunning() {
		a.CleanupOpen.Set(false)
		a.showResult("无法清理", []string{"微信正在运行。请先退出微信再清理，避免文件被同时写入。"})
		return
	}
	m := a.cur
	if m == nil {
		return
	}
	files := cv.Files
	root := m.Root
	a.CleanupOpen.Set(false)
	a.Busy.Set(true)
	runOp(a, func() (quarantine.BatchResult, error) {
		return a.Q.Move(context.Background(), root, files)
	}, func(res quarantine.BatchResult, err error) {
		a.finishMove(m, res, err)
	})
}

func (a *App) finishMove(m *AccountModel, res quarantine.BatchResult, err error) {
	if err != nil {
		if errors.Is(err, quarantine.ErrWeChatRunning) {
			a.WeChatRunning.Set(true)
		}
		if len(res.Result.Failed) > 0 {
			a.showResult("无法清理：未通过清理前校验", failureLines(res.Result.Failed))
			return
		}
		a.showResult("无法清理", []string{err.Error()})
		return
	}
	if len(res.Result.Succeeded) > 0 {
		ids := map[string]bool{}
		for _, id := range res.Result.Succeeded {
			ids[id] = true
			delete(m.Sel, id)
			delete(m.RowSigs, id)
		}
		if m.Snap != nil {
			m.Snap = m.Snap.RemoveFiles(ids)
			a.saveCacheFor(m)
		}
		if a.cur == m {
			a.Snap.Set(m.Snap)
			a.refreshSel()
		}
	}
	a.loadBatches()
	if len(res.Result.Failed) > 0 {
		a.showResult("部分文件未移入隔离区", failureLines(res.Result.Failed))
		return
	}
	if a.ctx != nil && len(res.Result.Succeeded) > 0 {
		a.ctx.ToastAction(fmt.Sprintf("已移入隔离区 · %d 项 · 可在隔离区还原", len(res.Result.Succeeded)), "查看隔离区", func() {
			a.Page.Set(1)
		})
	}
}

func (a *App) restoreBatch(batchID string) {
	if a.Busy.Peek() {
		return
	}
	if a.refreshRunning() {
		a.showResult("无法还原", []string{"微信正在运行。请先退出微信再还原，避免文件被同时写入。"})
		return
	}
	var target *AccountModel
	if b := a.batchByID(batchID); b != nil {
		target = a.modelByDir(b.AccountDir)
	}
	a.Busy.Set(true)
	runOp(a, func() (quarantine.Result, error) {
		return a.Q.Restore(context.Background(), batchID, nil)
	}, func(res quarantine.Result, err error) {
		a.finishRestore(target, res, err)
	})
}

func (a *App) finishRestore(target *AccountModel, res quarantine.Result, err error) {
	if err != nil {
		if errors.Is(err, quarantine.ErrWeChatRunning) {
			a.WeChatRunning.Set(true)
		}
		a.loadBatches()
		a.showResult("无法还原", []string{err.Error()})
		return
	}
	if len(res.Items) > 0 && target != nil {
		added := make([]index.File, 0, len(res.Items))
		for _, it := range res.Items {
			added = append(added, itemToFile(it))
		}
		if target.Snap != nil {
			target.Snap = target.Snap.AddFiles(added)
		} else {
			target.Snap = index.Rebuild(target.Root, added, nil, time.Now(), nil)
		}
		if target.Status != int(StatusReady) {
			target.Status = int(StatusReady)
		}
		if target.Session == "" && len(target.Snap.Sessions) > 0 {
			target.Session = target.Snap.Sessions[0].Session
		}
		a.saveCacheFor(target)
		if a.cur == target {
			a.Snap.Set(target.Snap)
			a.Status.Set(target.Status)
			a.Session.Set(target.Session)
			a.refreshSel()
		}
	}
	a.loadBatches()
	if len(res.Failed) > 0 {
		a.showResult("部分文件未还原", failureLines(res.Failed))
		return
	}
	if a.ctx != nil && len(res.Succeeded) > 0 {
		a.ctx.Toast(fmt.Sprintf("已还原 %d 项到原路径", len(res.Succeeded)))
	}
}

func itemToFile(it quarantine.Item) index.File {
	return index.File{
		ID:       it.ID,
		Session:  it.Session,
		Category: it.Category,
		Dir:      it.Dir,
		Rel:      it.Rel,
		Name:     it.Name,
		Size:     it.Size,
		ModTime:  it.ModTime,
		Dev:      it.Dev,
		Ino:      it.Ino,
		Nlink:    it.Nlink,
		Group:    -1,
		Flags:    it.Flags &^ (wx.FlagShared | wx.FlagExternalLink),
	}
}

func (a *App) openPurge(batchID string) {
	a.PurgeBatchID.Set(batchID)
	a.PurgeOpen.Set(true)
}

func (a *App) confirmPurge() {
	batchID := a.PurgeBatchID.Peek()
	b := a.batchByID(batchID)
	if b == nil || len(b.Items) == 0 {
		return
	}
	total := len(b.Items)
	bytes := b.Bytes
	a.Busy.Set(true)
	runOp(a, func() (quarantine.Result, error) {
		return a.Q.Purge(context.Background(), batchID, nil)
	}, func(res quarantine.Result, err error) {
		a.finishPurge(res, err, total, bytes)
	})
}

func (a *App) finishPurge(res quarantine.Result, err error, total int, bytes int64) {
	if err != nil {
		a.loadBatches()
		a.showResult("无法永久删除", []string{err.Error()})
		return
	}
	a.loadBatches()
	if len(res.Failed) > 0 {
		a.showResult("部分文件未永久删除", failureLines(res.Failed))
		return
	}
	if a.ctx != nil && len(res.Succeeded) > 0 {
		freed := bytes
		if len(res.Succeeded) < total {
			freed = 0
		}
		a.ctx.Toast(fmt.Sprintf("已永久删除 %d 项 · 释放 %s", len(res.Succeeded), formatBytes(freed)))
	}
}

func (a *App) batchByID(id string) *quarantine.Batch {
	if id == "" {
		return nil
	}
	bs := a.Batches.Peek()
	for i := range bs {
		if bs[i].ID == id {
			return &bs[i]
		}
	}
	return nil
}

func (a *App) showResult(title string, lines []string) {
	a.ResultTitle.Set(title)
	a.ResultLines.Set(lines)
	a.ResultOpen.Set(true)
}

func failureLines(fs []quarantine.Failure) []string {
	out := make([]string, 0, len(fs)+1)
	for i, f := range fs {
		if i >= 50 {
			out = append(out, fmt.Sprintf("… 还有 %d 项", len(fs)-50))
			break
		}
		if f.Name != "" {
			out = append(out, fmt.Sprintf("%s：%s", f.Name, f.Reason))
		} else {
			out = append(out, f.Reason)
		}
	}
	return out
}
