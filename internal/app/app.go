// Package app 是聊轻的应用状态层与 MyGo 原生 UI 视图。
package app

import (
	"context"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/pingfury108/liaoqing/internal/index"
	"github.com/pingfury108/liaoqing/internal/quarantine"
	"github.com/pingfury108/liaoqing/internal/wx"
)

// Status 是应用级状态。
type Status int

const (
	StatusScanning Status = iota
	StatusReady
	StatusNoPermission
	StatusUnsupported
	StatusNoData
	StatusError
	StatusIdle // 扫描被取消/未开始
)

// SelView 是选择状态的不可变快照，供视图绑定读取。
type SelView struct {
	Count      int
	Logical    int64
	Releasable int64
	Incomplete []int32
	External   int
}

// App 持有窗口状态；所有字段信号只在主线程写入（worker 通过 Context.Post）。
type App struct {
	Root wx.Root

	Status  *ui.Signal[int]
	ErrText *ui.Signal[string]
	Snap    *ui.Signal[*index.Snapshot]
	Prog    *ui.Signal[index.Progress]

	Query        *ui.Signal[string]
	Session      *ui.Signal[string]
	Sort         *ui.Signal[int]
	SidebarWidth *ui.Signal[float32]
	Sel          *ui.Signal[*SelView]
	IssuesOpen   *ui.Signal[bool]

	// 清理闭环
	Q             *quarantine.Manager
	Batches       *ui.Signal[[]quarantine.Batch]
	Page          *ui.Signal[int] // 0 会话详情；1 隔离区
	CleanupOpen   *ui.Signal[bool]
	Cleanup       *ui.Signal[*CleanupView]
	PurgeOpen     *ui.Signal[bool]
	PurgeBatchID  *ui.Signal[string]
	ResultOpen    *ui.Signal[bool]
	ResultTitle   *ui.Signal[string]
	ResultLines   *ui.Signal[[]string]
	WeChatRunning *ui.Signal[bool]
	Busy          *ui.Signal[bool]

	AutoStart bool
	SyncOps   bool // 测试用：同步执行清理操作

	sel          map[string]bool
	rowSigs      map[string]*ui.Signal[bool]
	avatars      map[string]*ui.Signal[*ui.Bitmap]
	ctx          *ui.Context
	cancel       context.CancelFunc
	started      bool
	checkRunning func() bool
}

// CleanupView 是清理确认弹窗所需的选择快照。
type CleanupView struct {
	Files []index.File
	Sum   index.SelectionSummary
}

// New 创建连接真实磁盘的应用。
func New(root wx.Root, autoStart bool) *App {
	a := newBase(root)
	a.AutoStart = autoStart
	a.checkRunning = wx.DefaultProcessChecker{}.WeChatRunning
	a.initQuarantine("")
	a.Status.Set(int(StatusScanning))
	return a
}

// NewWithSnapshot 用已完成的扫描结果创建应用（测试与演示用）。
// qdir 可指定隔离区目录；不指定时使用默认目录。
func NewWithSnapshot(root wx.Root, snap *index.Snapshot, qdir ...string) *App {
	a := newBase(root)
	a.checkRunning = func() bool { return false }
	a.Snap.Set(snap)
	a.Status.Set(int(StatusReady))
	dir := ""
	if len(qdir) > 0 {
		dir = qdir[0]
	}
	a.initQuarantine(dir)
	if snap != nil {
		if len(snap.Sessions) > 0 {
			a.Session.Set(snap.Sessions[0].Session)
		}
		a.refreshSel()
	}
	a.loadBatches()
	return a
}

func newBase(root wx.Root) *App {
	a := &App{
		Root:          root,
		Status:        ui.NewSignal(int(StatusIdle)),
		ErrText:       ui.NewSignal(""),
		Snap:          ui.NewSignal[*index.Snapshot](nil),
		Prog:          ui.NewSignal(index.Progress{}),
		Query:         ui.NewSignal(""),
		Session:       ui.NewSignal(""),
		Sort:          ui.NewSignal(0),
		SidebarWidth:  ui.NewSignal[float32](320),
		Sel:           ui.NewSignal[*SelView](nil),
		IssuesOpen:    ui.NewSignal(false),
		Batches:       ui.NewSignalFunc([]quarantine.Batch(nil), nil),
		Page:          ui.NewSignal(0),
		CleanupOpen:   ui.NewSignal(false),
		Cleanup:       ui.NewSignal[*CleanupView](nil),
		PurgeOpen:     ui.NewSignal(false),
		PurgeBatchID:  ui.NewSignal(""),
		ResultOpen:    ui.NewSignal(false),
		ResultTitle:   ui.NewSignal(""),
		ResultLines:   ui.NewSignalFunc([]string(nil), nil),
		WeChatRunning: ui.NewSignal(false),
		Busy:          ui.NewSignal(false),
		sel:           map[string]bool{},
		rowSigs:       map[string]*ui.Signal[bool]{},
		avatars:       map[string]*ui.Signal[*ui.Bitmap]{},
	}
	return a
}

// startScan 在主线程启动一次后台只读扫描。
func (a *App) startScan() {
	if a.ctx == nil {
		return
	}
	if a.cancel != nil {
		a.cancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.cancel = cancel
	c := a.ctx
	a.Status.Set(int(StatusScanning))
	a.Prog.Set(index.Progress{})
	go func() {
		snap, err := index.Scan(ctx, a.Root, func(p index.Progress) {
			c.Post(func() { a.Prog.Set(p) })
		})
		c.Post(func() { a.finishScan(snap, err) })
	}()
}

func (a *App) cancelScan() {
	if a.cancel != nil {
		a.cancel()
	}
}

func (a *App) finishScan(snap *index.Snapshot, err error) {
	if err != nil {
		if errors.Is(err, context.Canceled) {
			a.Status.Set(int(StatusIdle))
			return
		}
		switch {
		case errors.Is(err, wx.ErrNoPermission):
			a.Status.Set(int(StatusNoPermission))
		case errors.Is(err, wx.ErrUnsupported):
			a.Status.Set(int(StatusUnsupported))
		case errors.Is(err, wx.ErrNoData), errors.Is(err, wx.ErrInvalidRoot):
			a.Status.Set(int(StatusNoData))
		default:
			a.ErrText.Set(err.Error())
			a.Status.Set(int(StatusError))
		}
		return
	}
	a.Snap.Set(snap)
	a.Status.Set(int(StatusReady))
	// 清理已不存在的选择与行信号
	if snap == nil {
		a.resetSelection()
		a.Session.Set("")
		return
	}
	for id := range a.sel {
		if _, ok := snap.FileByID(id); !ok {
			delete(a.sel, id)
		}
	}
	for id, sig := range a.rowSigs {
		if _, ok := snap.FileByID(id); !ok {
			delete(a.rowSigs, id)
			continue
		}
		if sig.Peek() != a.sel[id] {
			sig.Set(a.sel[id])
		}
	}
	if len(snap.Sessions) > 0 {
		cur := a.Session.Peek()
		if _, err := snap.SessionBySession(cur); err != nil {
			a.Session.Set(snap.Sessions[0].Session)
		}
	} else {
		a.Session.Set("")
	}
	a.refreshSel()
}

func (a *App) resetSelection() {
	for id := range a.sel {
		if sig, ok := a.rowSigs[id]; ok && sig.Peek() {
			sig.Set(false)
		}
	}
	a.sel = map[string]bool{}
	a.refreshSel()
}

// rowSig 返回某个文件对应的勾选信号（同一个 FileID 只有一个信号）。
func (a *App) rowSig(id string) *ui.Signal[bool] {
	sig, ok := a.rowSigs[id]
	if !ok {
		sig = ui.NewSignal(a.sel[id])
		a.rowSigs[id] = sig
	}
	return sig
}

// onCheckboxChange 在用户点击复选框后同步选择集；信号本身已被 Checkbox 更新。
func (a *App) onCheckboxChange(id string) {
	sig := a.rowSigs[id]
	if sig == nil {
		return
	}
	if sig.Peek() {
		a.sel[id] = true
	} else {
		delete(a.sel, id)
	}
	a.refreshSel()
}

// toggleFile 供点击文件名时切换勾选。
func (a *App) toggleFile(id string) {
	sig := a.rowSig(id)
	sig.Set(!sig.Peek())
	a.onCheckboxChange(id)
}

func (a *App) selectAllLinks() {
	view := a.Sel.Peek()
	if view == nil || len(view.Incomplete) == 0 {
		return
	}
	snap := a.Snap.Peek()
	if snap == nil {
		return
	}
	added := snap.SelectAllLinks(a.sel, view.Incomplete)
	for _, id := range added {
		a.rowSig(id).Set(true)
	}
	a.refreshSel()
	if a.CleanupOpen.Peek() {
		a.rebuildCleanup()
	}
}

func (a *App) refreshSel() {
	var view SelView
	if snap := a.Snap.Peek(); snap != nil {
		sum := snap.Summarize(a.sel)
		view = SelView{
			Count:      sum.Count,
			Logical:    sum.LogicalBytes,
			Releasable: sum.ReleasableBytes,
			Incomplete: sum.IncompleteGroups,
			External:   sum.ExternalSelected,
		}
	}
	a.Sel.Set(&view)
}

// avatarSignal 惰性加载会话头像；没有头像文件时返回 nil。
func (a *App) avatarSignal(s index.SessionStats) *ui.Signal[*ui.Bitmap] {
	if s.Avatar == "" {
		return nil
	}
	if sig, ok := a.avatars[s.Session]; ok {
		return sig
	}
	sig := ui.NewSignal[*ui.Bitmap](nil)
	a.avatars[s.Session] = sig
	path := s.Avatar
	c := a.ctx
	go func() {
		f, err := os.Open(path)
		if err != nil {
			return
		}
		defer f.Close()
		img, _, err := image.Decode(f)
		if err != nil || img == nil {
			return
		}
		if c == nil {
			return
		}
		c.Post(func() {
			if bmp := ui.NewBitmap(img); bmp != nil {
				sig.Set(bmp)
			}
		})
	}()
	return sig
}

// ---------- 显示辅助 ----------

func formatBytes(n int64) string {
	const (
		kb = 1024
		mb = 1024 * kb
		gb = 1024 * mb
	)
	switch {
	case n <= 0:
		return "0 B"
	case n >= gb:
		return fmt.Sprintf("%.1f GB", float64(n)/float64(gb))
	case n >= mb:
		v := float64(n) / float64(mb)
		if v >= 100 {
			return fmt.Sprintf("%.0f MB", v)
		}
		return fmt.Sprintf("%.1f MB", v)
	case n >= kb:
		return fmt.Sprintf("%.0f KB", float64(n)/float64(kb))
	default:
		return fmt.Sprintf("%d B", n)
	}
}

func formatInt(n int) string {
	neg := n < 0
	if neg {
		n = -n
	}
	s := fmt.Sprintf("%d", n)
	var out []byte
	for i, c := range []byte(s) {
		if i > 0 && (len(s)-i)%3 == 0 {
			out = append(out, ',')
		}
		out = append(out, c)
	}
	if neg {
		return "-" + string(out)
	}
	return string(out)
}

func formatTime(nano int64) string {
	if nano == 0 {
		return "—"
	}
	return time.Unix(0, nano).Local().Format("2006-01-02 15:04")
}

func shortID(id string) string {
	if len(id) > 8 {
		return id[:8]
	}
	return id
}

func trimQuery(q string) string {
	return strings.ToLower(strings.TrimSpace(q))
}
