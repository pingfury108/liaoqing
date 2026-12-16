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
	"path/filepath"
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

// AccountModel 保存一个微信账号的扫描结果与界面状态（非信号，主线程访问）。
type AccountModel struct {
	Root    wx.Root
	Snap    *index.Snapshot
	Status  int
	ErrText string
	Prog    index.Progress
	Query   string
	Session string
	Sort    int

	Sel     map[string]bool
	RowSigs map[string]*ui.Signal[bool]
	Avatars map[string]*ui.Signal[*ui.Bitmap]

	// 文件筛选
	FilterCat  int
	FilterSize int
	FilterTime int
	FilterName string
	OnlyRaw    bool
	OnlyThumb  bool

	cancel   context.CancelFunc
	gen      int
	scanning bool
}

// App 持有窗口状态。View 层信号始终代表“当前账号”，切换账号时整体换入。
type App struct {
	Root wx.Root // 当前账号根（视图使用）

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

	// 文件筛选（当前账号）
	FilterCat  *ui.Signal[int]
	FilterSize *ui.Signal[int]
	FilterTime *ui.Signal[int]
	FilterName *ui.Signal[string]
	OnlyRaw    *ui.Signal[bool]
	OnlyThumb  *ui.Signal[bool]
	FilterOpen *ui.Signal[bool]

	// 会话别名
	AliasOpen  *ui.Signal[bool]
	AliasDraft *ui.Signal[string]

	// 多账号
	accounts        []*AccountModel
	cur             *AccountModel
	Current         *ui.Signal[string] // 当前账号目录
	AccountMenuOpen *ui.Signal[bool]
	ViewMode        *ui.Signal[int] // 0 列表；1 矩形树图（方块）
	TreemapScope    *ui.Signal[int] // 0 会话级；1 当前会话文件级
	BigKind         *ui.Signal[int] // 大文件页：0 全部，1 原始视频，2 缩略图
	BigMode         *ui.Signal[int] // 大文件页：0 列表，1 方块

	// 清理闭环（隔离区跨账号共享）
	Q             *quarantine.Manager
	Batches       *ui.Signal[[]quarantine.Batch]
	QFilter       *ui.Signal[string] // ""=全部账号，否则账号 hash
	Page          *ui.Signal[int]    // 0 会话详情；1 隔离区
	CleanupOpen   *ui.Signal[bool]
	Cleanup       *ui.Signal[*CleanupView]
	PurgeOpen     *ui.Signal[bool]
	PurgeBatchID  *ui.Signal[string]
	ResultOpen    *ui.Signal[bool]
	ResultTitle   *ui.Signal[string]
	ResultLines   *ui.Signal[[]string]
	WeChatRunning *ui.Signal[bool]
	Busy          *ui.Signal[bool]

	SyncOps bool // 测试用：同步执行清理操作

	dataDir   string
	cacheDir  string
	aliasPath string
	aliases   map[string]string
	aliasSigs map[string]*ui.Signal[string]

	sel          map[string]bool
	rowSigs      map[string]*ui.Signal[bool]
	avatars      map[string]*ui.Signal[*ui.Bitmap]
	ctx          *ui.Context
	started      bool
	checkRunning func() bool
	openFn       func(string) error
	pickDirFn    func() (string, error)
	thumbs       map[string]*ui.Signal[*ui.Bitmap]
	recovered    bool
}

// CleanupView 是清理确认弹窗所需的选择快照。
type CleanupView struct {
	Files []index.File
	Sum   index.SelectionSummary
}

func defaultDataDir() string {
	cfg, err := os.UserConfigDir()
	if err != nil {
		return "LiaoQing"
	}
	return filepath.Join(cfg, "LiaoQing")
}

// New 创建连接真实磁盘的应用；roots 为发现的所有账号（最近活跃在前）。
// 启动时不会自动扫描：有缓存则先展示上次结果，否则等待用户点击「开始扫描」。
func New(roots []wx.Root) *App {
	return newAppWithDataDir(roots, defaultDataDir())
}

// newAppWithDataDir 便于测试注入数据目录（隔离区/缓存/别名）。
func newAppWithDataDir(roots []wx.Root, dataDir string) *App {
	a := newAppBase()
	a.checkRunning = wx.DefaultProcessChecker{}.WeChatRunning
	a.setupDataDirs(dataDir, "")
	for _, r := range roots {
		m := a.addAccount(r)
		a.loadCacheFor(m)
	}
	if len(a.accounts) > 0 {
		a.loadModel(a.accounts[0])
	}
	return a
}

// NewWithSnapshot 用已完成的扫描结果创建应用（测试与演示用）。
// qdir 可指定隔离区目录；不指定时使用默认目录。
func NewWithSnapshot(root wx.Root, snap *index.Snapshot, qdir ...string) *App {
	a := newAppBase()
	a.checkRunning = func() bool { return false }
	dir := ""
	dataDir := defaultDataDir()
	if len(qdir) > 0 {
		dir = qdir[0]
		if dir != "" {
			dataDir = filepath.Dir(filepath.Clean(dir))
		}
	}
	a.setupDataDirs(dataDir, dir)
	m := a.addAccount(root)
	if snap != nil {
		m.Snap = snap
		m.Status = int(StatusReady)
		if len(snap.Sessions) > 0 {
			m.Session = snap.Sessions[0].Session
		}
	}
	a.loadModel(m)
	a.loadBatches()
	return a
}

// setupDataDirs 配置隔离区、缓存与别名的位置。
func (a *App) setupDataDirs(dataDir, quarantineDir string) {
	a.dataDir = dataDir
	a.cacheDir = filepath.Join(dataDir, "cache")
	a.aliasPath = filepath.Join(dataDir, "aliases.json")
	a.initQuarantine(quarantineDir)
	a.loadAliases()
}

func newAppBase() *App {
	return &App{
		Status:          ui.NewSignal(int(StatusIdle)),
		ErrText:         ui.NewSignal(""),
		Snap:            ui.NewSignal[*index.Snapshot](nil),
		Prog:            ui.NewSignal(index.Progress{}),
		Query:           ui.NewSignal(""),
		Session:         ui.NewSignal(""),
		Sort:            ui.NewSignal(0),
		SidebarWidth:    ui.NewSignal[float32](320),
		Sel:             ui.NewSignal[*SelView](nil),
		IssuesOpen:      ui.NewSignal(false),
		Current:         ui.NewSignal(""),
		AccountMenuOpen: ui.NewSignal(false),
		ViewMode:        ui.NewSignal(0),
		TreemapScope:    ui.NewSignal(0),
		BigKind:         ui.NewSignal(0),
		BigMode:         ui.NewSignal(0),
		Batches:         ui.NewSignalFunc([]quarantine.Batch(nil), nil),
		QFilter:         ui.NewSignal(""),
		Page:            ui.NewSignal(0),
		CleanupOpen:     ui.NewSignal(false),
		Cleanup:         ui.NewSignal[*CleanupView](nil),
		PurgeOpen:       ui.NewSignal(false),
		PurgeBatchID:    ui.NewSignal(""),
		ResultOpen:      ui.NewSignal(false),
		ResultTitle:     ui.NewSignal(""),
		ResultLines:     ui.NewSignalFunc([]string(nil), nil),
		WeChatRunning:   ui.NewSignal(false),
		Busy:            ui.NewSignal(false),
		FilterCat:       ui.NewSignal(0),
		FilterSize:      ui.NewSignal(0),
		FilterTime:      ui.NewSignal(0),
		FilterName:      ui.NewSignal(""),
		OnlyRaw:         ui.NewSignal(false),
		OnlyThumb:       ui.NewSignal(false),
		FilterOpen:      ui.NewSignal(false),
		AliasOpen:       ui.NewSignal(false),
		AliasDraft:      ui.NewSignal(""),
		aliases:         map[string]string{},
		aliasSigs:       map[string]*ui.Signal[string]{},
		thumbs:          map[string]*ui.Signal[*ui.Bitmap]{},
		pickDirFn:       defaultPickDir,
		sel:             map[string]bool{},
		rowSigs:         map[string]*ui.Signal[bool]{},
		avatars:         map[string]*ui.Signal[*ui.Bitmap]{},
		openFn:          wx.OpenWithDefaultApp,
	}
}

// loadCacheFor 启动时读取上次扫描缓存（不触发扫描）。
func (a *App) loadCacheFor(m *AccountModel) {
	if m == nil {
		return
	}
	if snap, ok := index.LoadCache(a.cacheDir, m.Root); ok {
		m.Snap = snap
		m.Status = int(StatusReady)
		m.ErrText = ""
		if len(snap.Sessions) > 0 {
			m.Session = snap.Sessions[0].Session
		}
	}
}

// saveCacheFor 写入当前账号的扫描结果缓存（只含元数据）。
func (a *App) saveCacheFor(m *AccountModel) {
	if m == nil || m.Snap == nil || a.cacheDir == "" {
		return
	}
	_ = index.SaveCache(a.cacheDir, m.Snap)
}

// addAccount 注册一个账号模型（按账号目录去重）。
func (a *App) addAccount(root wx.Root) *AccountModel {
	for _, m := range a.accounts {
		if filepath.Clean(m.Root.AccountDir) == filepath.Clean(root.AccountDir) {
			return m
		}
	}
	m := &AccountModel{
		Root:    root,
		Status:  int(StatusIdle),
		Sel:     map[string]bool{},
		RowSigs: map[string]*ui.Signal[bool]{},
		Avatars: map[string]*ui.Signal[*ui.Bitmap]{},
	}
	a.accounts = append(a.accounts, m)
	return m
}

func (a *App) modelByDir(dir string) *AccountModel {
	dir = filepath.Clean(dir)
	for _, m := range a.accounts {
		if filepath.Clean(m.Root.AccountDir) == dir {
			return m
		}
	}
	return nil
}

func (a *App) accountList() []*AccountModel { return a.accounts }

// saveCurrent 把界面上的当前账号状态存回模型（切换账号或重新扫描前）。
func (a *App) saveCurrent() {
	m := a.cur
	if m == nil {
		return
	}
	m.Snap = a.Snap.Peek()
	m.Status = a.Status.Peek()
	m.ErrText = a.ErrText.Peek()
	m.Prog = a.Prog.Peek()
	m.Query = a.Query.Peek()
	m.Session = a.Session.Peek()
	m.Sort = a.Sort.Peek()
	m.FilterCat = a.FilterCat.Peek()
	m.FilterSize = a.FilterSize.Peek()
	m.FilterTime = a.FilterTime.Peek()
	m.FilterName = a.FilterName.Peek()
	m.OnlyRaw = a.OnlyRaw.Peek()
	m.OnlyThumb = a.OnlyThumb.Peek()
	m.Sel = a.sel
	m.RowSigs = a.rowSigs
	m.Avatars = a.avatars
}

// loadModel 把指定账号的状态装入界面信号。
func (a *App) loadModel(m *AccountModel) {
	if m == nil {
		return
	}
	if a.cur != nil && a.cur != m {
		a.saveCurrent()
	}
	a.cur = m
	a.Root = m.Root
	a.Snap.Set(m.Snap)
	a.Status.Set(m.Status)
	a.ErrText.Set(m.ErrText)
	a.Prog.Set(m.Prog)
	a.Query.Set(m.Query)
	a.Session.Set(m.Session)
	a.Sort.Set(m.Sort)
	a.FilterCat.Set(m.FilterCat)
	a.FilterSize.Set(m.FilterSize)
	a.FilterTime.Set(m.FilterTime)
	a.FilterName.Set(m.FilterName)
	a.OnlyRaw.Set(m.OnlyRaw)
	a.OnlyThumb.Set(m.OnlyThumb)
	a.sel = m.Sel
	a.rowSigs = m.RowSigs
	a.avatars = m.Avatars
	a.Current.Set(m.Root.AccountDir)
	a.refreshSel()
}

// switchAccount 切换当前账号；未扫描过的账号会立刻开始扫描。
func (a *App) switchAccount(dir string) {
	m := a.modelByDir(dir)
	if m == nil || m == a.cur {
		a.AccountMenuOpen.Set(false)
		return
	}
	a.loadModel(m)
	a.AccountMenuOpen.Set(false)
	a.CleanupOpen.Set(false)
	a.AliasOpen.Set(false)
	a.FilterOpen.Set(false)
	a.Page.Set(0)
	a.TreemapScope.Set(0)
	a.WeChatRunning.Set(false)
}

// startScan 重新扫描当前账号。
func (a *App) startScan() { a.startScanFor(a.cur) }

func (a *App) startScanFor(m *AccountModel) {
	if a.ctx == nil || m == nil {
		return
	}
	if m.cancel != nil {
		m.cancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.cancel = cancel
	m.gen++
	gen := m.gen
	m.scanning = true
	m.Status = int(StatusScanning)
	m.Prog = index.Progress{}

	if a.cur == m {
		a.Status.Set(m.Status)
		a.Prog.Set(m.Prog)
	}
	c := a.ctx
	root := m.Root
	go func() {
		snap, err := index.Scan(ctx, root, func(p index.Progress) {
			c.Post(func() {
				if m.gen != gen {
					return
				}
				m.Prog = p
				if a.cur == m {
					a.Prog.Set(p)
				}
			})
		})
		c.Post(func() { a.finishScanFor(m, gen, snap, err) })
	}()
}

func (a *App) cancelScan() {
	if a.cur != nil && a.cur.cancel != nil {
		a.cur.cancel()
	}
}

func newScanError(err error) (int, string) {
	if errors.Is(err, context.Canceled) {
		return int(StatusIdle), ""
	}
	switch {
	case errors.Is(err, wx.ErrNoPermission):
		return int(StatusNoPermission), err.Error()
	case errors.Is(err, wx.ErrUnsupported):
		return int(StatusUnsupported), err.Error()
	case errors.Is(err, wx.ErrNoData), errors.Is(err, wx.ErrInvalidRoot):
		return int(StatusNoData), err.Error()
	default:
		return int(StatusError), err.Error()
	}
}

func (a *App) finishScanFor(m *AccountModel, gen int, snap *index.Snapshot, err error) {
	if m.gen != gen {
		return
	}
	m.scanning = false
	m.cancel = nil
	if err != nil {
		m.Status, m.ErrText = newScanError(err)
		if a.cur == m {
			a.Status.Set(m.Status)
			a.ErrText.Set(m.ErrText)
		}
		return
	}
	m.Snap = snap
	m.Status = int(StatusReady)
	m.ErrText = ""
	a.saveCacheFor(m)
	if snap == nil {
		for id := range m.Sel {
			if sig, ok := m.RowSigs[id]; ok && sig.Peek() {
				sig.Set(false)
			}
			delete(m.Sel, id)
		}
		m.Session = ""
	} else {
		// 清理已不存在的选择与行信号
		for id := range m.Sel {
			if _, ok := snap.FileByID(id); !ok {
				delete(m.Sel, id)
			}
		}
		for id, sig := range m.RowSigs {
			if _, ok := snap.FileByID(id); !ok {
				delete(m.RowSigs, id)
				continue
			}
			if sig.Peek() != m.Sel[id] {
				sig.Set(m.Sel[id])
			}
		}
		if len(snap.Sessions) > 0 {
			if snap.SessionOf(m.Session) == nil {
				m.Session = snap.Sessions[0].Session
			}
		} else {
			m.Session = ""
		}
	}
	if a.cur == m {
		a.Snap.Set(m.Snap)
		a.Status.Set(m.Status)
		a.ErrText.Set(m.ErrText)
		a.Session.Set(m.Session)
		a.refreshSel()
	}
}

func (a *App) resetSelection() {
	for id := range a.sel {
		if sig, ok := a.rowSigs[id]; ok && sig.Peek() {
			sig.Set(false)
		}
		delete(a.sel, id)
	}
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

// filePath 返回附件在当前账号下的真实路径，校验围栏与符号链接。
func (a *App) filePath(f index.File) (string, error) {
	if f.Session == "" || f.Rel == "" {
		return "", fmt.Errorf("缺少文件路径")
	}
	return a.Root.FilePath(f.Session, f.Rel)
}

// sessionLabel 返回会话的回退显示名：4.x 伪会话显示中文名，其余为短标识。
func (a *App) sessionLabel(session string) string {
	if label, ok := wx.PseudoSessionLabel(session); ok {
		return label
	}
	return shortID(session)
}

func (a *App) filePathError(f index.File, err error) string {
	if os.IsNotExist(err) {
		return f.Name + "：文件已不存在，请重新扫描"
	}
	return f.Name + "：" + err.Error()
}

// openFile 用系统默认应用打开附件，方便快速预览以决定是否清理。
// 只允许打开当前账号白名单内、非符号链接的真实文件。
func (a *App) openFile(f index.File) {
	if a.Root.Is4x() && strings.HasSuffix(strings.ToLower(f.Name), ".dat") {
		a.showResult("无法预览", []string{f.Name + "：微信 4.x 的 .dat 图片为加密格式，未取钥模式无法直接预览"})
		return
	}
	path, err := a.filePath(f)
	if err != nil {
		a.showResult("无法预览", []string{a.filePathError(f, err)})
		return
	}
	fn := a.openFn
	if fn == nil {
		fn = wx.OpenWithDefaultApp
	}
	if err := fn(path); err != nil {
		a.showResult("无法预览", []string{f.Name + "：" + err.Error()})
	}
}

// revealFile 在系统文件管理器中显示附件。
func (a *App) revealFile(f index.File) {
	path, err := a.filePath(f)
	if err != nil {
		a.showResult("无法在访达中显示", []string{a.filePathError(f, err)})
		return
	}
	if err := wx.RevealInFileManager(path); err != nil {
		a.showResult("无法在访达中显示", []string{f.Name + "：" + err.Error()})
	}
}

func (a *App) copyText(s string) {
	if a.ctx != nil {
		a.ctx.WriteClipboard(s)
	}
}

func (a *App) copyFilePath(f index.File) {
	path, err := a.filePath(f)
	if err != nil {
		a.showResult("无法复制文件路径", []string{a.filePathError(f, err)})
		return
	}
	a.copyText(path)
	if a.ctx != nil {
		a.ctx.Toast("已复制文件路径")
	}
}

func (a *App) copySessionID(f index.File) {
	a.copyText(f.Session)
	if a.ctx != nil {
		a.ctx.Toast("已复制会话标识")
	}
}

// fileContextMenu 是文件行的右键菜单。
func (a *App) fileContextMenu(f index.File) func(m *ui.Menu) {
	return func(m *ui.Menu) {
		m.Item("用默认应用预览").OnClick(func() { a.openFile(f) })
		m.Item("在访达中显示").OnClick(func() { a.revealFile(f) })
		m.Item("复制文件路径").OnClick(func() { a.copyFilePath(f) })
		m.Item("复制会话标识").OnClick(func() { a.copySessionID(f) })
		m.Separator()
		if a.sel[f.ID] {
			m.Item("取消选中").OnClick(func() { a.toggleFile(f.ID) })
		} else {
			m.Item("选中").OnClick(func() { a.toggleFile(f.ID) })
		}
	}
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
		if v >= 999.5 {
			return fmt.Sprintf("%.1f GB", float64(n)/float64(gb))
		}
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
