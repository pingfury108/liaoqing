// Package quarantine 实现可逆的移入隔离区、还原与永久删除。
// 不跨卷拷贝；移动用同卷 rename，路径必须位于白名单内且不含符号链接。
package quarantine

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/pingfury108/liaoqing/internal/index"
	"github.com/pingfury108/liaoqing/internal/wx"
)

var (
	ErrWeChatRunning = errors.New("微信正在运行")
	ErrNoSelection   = errors.New("没有选择文件")
	ErrCrossVolume   = errors.New("隔离区与微信数据不在同一磁盘卷")
	ErrBatchNotFound = errors.New("隔离批次不存在")
	ErrInvalidItem   = errors.New("文件不在允许清理的范围内")
)

// ManifestVersion 是 manifest.json 的格式版本。
const ManifestVersion = 1

// Item 状态。
const (
	StatePending  = "pending"
	StateMoved    = "moved"
	StateRestored = "restored"
	StatePurged   = "purged"
	StateFailed   = "failed"
	StateConflict = "conflict"
)

// Item 是隔离区中的一个文件。
type Item struct {
	ID       string      `json:"id"`
	Session  string      `json:"session"`
	Category wx.Category `json:"category"`
	Dir      string      `json:"dir"`
	Rel      string      `json:"rel"` // 相对 MessageTemp/<session>，使用 /
	Name     string      `json:"name"`
	Size     int64       `json:"size"`
	ModTime  int64       `json:"modTime"`
	Dev      uint64      `json:"dev"`
	Ino      uint64      `json:"ino"`
	Nlink    uint32      `json:"nlink"`
	Group    int32       `json:"group"`
	Flags    uint16      `json:"flags"`
	State    string      `json:"state"`
	Reason   string      `json:"reason,omitempty"`
}

// AccountRef 记录批次归属的微信账号，还原时据此定位原账号目录。
type AccountRef struct {
	Hash        string `json:"hash"`
	AccountDir  string `json:"accountDir"`
	MessageTemp string `json:"messageTemp"`
}

func accountRefOf(root wx.Root) AccountRef {
	hash := root.AccountHash
	if hash == "" {
		hash = filepath.Base(root.AccountDir)
	}
	return AccountRef{Hash: hash, AccountDir: root.AccountDir, MessageTemp: root.MessageTemp}
}

func (r AccountRef) root() (wx.Root, error) {
	if r.AccountDir == "" {
		return wx.Root{}, fmt.Errorf("%w: 批次缺少账号目录", ErrInvalidItem)
	}
	mt := r.MessageTemp
	if mt == "" {
		mt = filepath.Join(r.AccountDir, "Message", "MessageTemp")
	}
	hash := r.Hash
	if hash == "" {
		hash = filepath.Base(r.AccountDir)
	}
	return wx.Root{AccountDir: r.AccountDir, MessageTemp: mt, AccountHash: hash}, nil
}

// Manifest 是一个批次的状态。
type Manifest struct {
	Version   int        `json:"version"`
	BatchID   string     `json:"batchId"`
	CreatedAt time.Time  `json:"createdAt"`
	Account   AccountRef `json:"account"`
	Layout    string     `json:"layout,omitempty"` // "38"（缺省）或 "4x"
	State     string     `json:"state"`            // preparing / sealed
	Items     []Item     `json:"items"`
}

// Batch 是隔离区页展示的一个批次。
type Batch struct {
	ID          string
	CreatedAt   time.Time
	AccountHash string
	AccountDir  string
	State       string
	Items       []Item // 仅包含仍在隔离区中的条目（state=moved）
	Bytes       int64
	Pending     int // preparing 或 conflict 等需要展示原因的条目数
}

// Failure 是单条文件操作失败的原因。
type Failure struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

// Result 是一次移动/还原/删除的结果。
type Result struct {
	Succeeded []string  `json:"succeeded"`
	Failed    []Failure `json:"failed"`
	Items     []Item    `json:"-"` // Restore 时带回被还原条目的元数据
}

// BatchResult 是 Move 的返回。
type BatchResult struct {
	Batch  Batch
	Result Result
}

// Manager 管理一个隔离区目录；每个批次自带归属账号，可服务多个微信账号。
type Manager struct {
	Dir     string
	Running func() bool
	Now     func() time.Time
}

// New 创建 Manager；running 为 nil 时视为微信未运行。
func New(dir string, running func() bool) *Manager {
	return &Manager{Dir: dir, Running: running, Now: time.Now}
}

// DefaultDir 返回默认隔离区：~/Library/Application Support/LiaoQing/quarantine。
func DefaultDir() (string, error) {
	cfg, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(cfg, "LiaoQing", "quarantine"), nil
}

func (m *Manager) now() time.Time {
	if m.Now != nil {
		return m.Now()
	}
	return time.Now()
}

func (m *Manager) wechatRunning() bool {
	return m.Running != nil && m.Running()
}

func (m *Manager) batchDir(id string) string { return filepath.Join(m.Dir, id) }
func (m *Manager) dataDir(id string) string  { return filepath.Join(m.batchDir(id), "data") }
func (m *Manager) manifestPath(id string) string {
	return filepath.Join(m.batchDir(id), "manifest.json")
}
func (m *Manager) journalPath(id string) string {
	return filepath.Join(m.batchDir(id), "journal.ndjson")
}

func validSession(session string) error {
	if session == "" || session == "." || session == ".." ||
		strings.ContainsAny(session, `/\`) || filepath.Base(session) != session {
		return fmt.Errorf("%w: 非法会话标识 %q", ErrInvalidItem, session)
	}
	return nil
}

func (m *Manager) srcPath(root wx.Root, session, rel string) (string, error) {
	if err := validSession(session); err != nil {
		return "", err
	}
	if root.Layout == wx.Layout4x {
		return wx.Fence(root.AccountDir, filepath.ToSlash(rel))
	}
	combined := session + "/" + filepath.ToSlash(rel)
	return wx.Fence(root.MessageTemp, combined)
}

func (m *Manager) dstPath(batchID, session, rel string) (string, error) {
	if err := validSession(session); err != nil {
		return "", err
	}
	combined := session + "/" + filepath.ToSlash(rel)
	return wx.Fence(m.dataDir(batchID), combined)
}

func sameVolume(a, b string) (bool, error) {
	return wx.SameVolume(a, b)
}

// Preflight 校验全局前置条件与每个文件的身份；不修改磁盘。
// files 必须属于 root 对应的账号。
func (m *Manager) Preflight(root wx.Root, files []index.File) ([]Failure, error) {
	if len(files) == 0 {
		return nil, ErrNoSelection
	}
	base := root.BaseDir()
	if base == "" {
		return nil, fmt.Errorf("%w: 缺少微信数据目录", ErrInvalidItem)
	}
	if err := os.MkdirAll(m.Dir, 0o700); err != nil {
		return nil, err
	}
	ok, err := sameVolume(base, m.Dir)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrCrossVolume
	}
	var fails []Failure
	for _, f := range files {
		if err := m.checkFile(root, f, true); err != nil {
			fails = append(fails, Failure{ID: f.ID, Name: f.Name, Reason: err.Error()})
		}
	}
	return fails, nil
}

// checkFile 校验路径围栏、符号链接、白名单与身份（ino/size/mtime）。
func (m *Manager) checkFile(root wx.Root, f index.File, requireStat bool) error {
	if f.Session == "" || f.Rel == "" {
		return fmt.Errorf("%w: 缺少会话或相对路径", ErrInvalidItem)
	}
	relForCheck := filepath.ToSlash(f.Rel)
	if root.Layout == wx.Layout4x {
		if !wx.Cleanable4xRel(f.Rel) {
			return fmt.Errorf("%w: %s 不在 4.x 清理白名单内", ErrInvalidItem, f.Rel)
		}
	} else {
		// 3.8.x：只允许附件白名单目录：禁止数据库、配置、密钥。
		first := strings.Split(relForCheck, "/")[0]
		switch first {
		case "Contact", "Session", "Group", "Account", "Authorization", "KeyValue", "MMappedKV":
			return fmt.Errorf("%w: %s 不属于附件白名单", ErrInvalidItem, first)
		}
		relForCheck = f.Session + "/" + relForCheck
	}
	src, err := m.srcPath(root, f.Session, f.Rel)
	if err != nil {
		return err
	}
	target, err := wx.CheckNoSymlink(root.BaseDir(), relForCheck)
	if err != nil {
		if os.IsNotExist(err) {
			if requireStat {
				return fmt.Errorf("文件已不存在")
			}
			return nil
		}
		return err
	}
	if target != src {
		return fmt.Errorf("%w: 路径不一致", ErrInvalidItem)
	}
	if !requireStat {
		return nil
	}
	st, err := os.Lstat(src)
	if err != nil {
		return err
	}
	if !st.Mode().IsRegular() {
		return fmt.Errorf("%w: 不是常规文件", ErrInvalidItem)
	}
	if st.Size() != f.Size {
		return fmt.Errorf("文件大小已变化（扫描时 %d，现在 %d）", f.Size, st.Size())
	}
	if st.ModTime().UnixNano() != f.ModTime {
		return fmt.Errorf("文件修改时间已变化")
	}
	if dev, ino, _, ok := wx.FileStat(st); ok && f.Ino != 0 {
		if ino != f.Ino || dev != f.Dev {
			return fmt.Errorf("文件已被替换（inode 变化）")
		}
	}
	return nil
}

func newBatchID(t time.Time) string {
	var b [3]byte
	if _, err := rand.Read(b[:]); err != nil {
		return t.Format("20060102-150405") + "-" + fmt.Sprintf("%03d", t.Nanosecond()/1e6)
	}
	return t.Format("20060102-150405") + "-" + hex.EncodeToString(b[:])
}

type journalEntry struct {
	Op    string   `json:"op"` // intent / done / failed / sealed / restored / purged
	Items []string `json:"items,omitempty"`
	ID    string   `json:"id,omitempty"`
	Error string   `json:"error,omitempty"`
	Time  int64    `json:"time"`
}

func appendJournal(path string, entries ...journalEntry) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	enc := json.NewEncoder(f)
	for _, e := range entries {
		if e.Time == 0 {
			e.Time = time.Now().UnixNano()
		}
		if err := enc.Encode(e); err != nil {
			return err
		}
	}
	return f.Sync()
}

func writeManifest(path string, man *Manifest) error {
	data, err := json.MarshalIndent(man, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		return err
	}
	if d, err := os.Open(filepath.Dir(path)); err == nil {
		_ = d.Sync()
		_ = d.Close()
	}
	return nil
}

func readManifest(path string) (*Manifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var man Manifest
	if err := json.Unmarshal(data, &man); err != nil {
		return nil, fmt.Errorf("manifest 损坏: %w", err)
	}
	if man.Version != ManifestVersion {
		return nil, fmt.Errorf("manifest 版本不支持: %d", man.Version)
	}
	return &man, nil
}

func (m *Manager) recoverBatch(batchDir string) (*Manifest, []Failure, error) {
	id := filepath.Base(batchDir)
	man, err := readManifest(filepath.Join(batchDir, "manifest.json"))
	if err != nil {
		return nil, nil, err
	}
	if man.State == "sealed" {
		// 已封存：仍检查状态异常的条目（pending 残留由恢复逻辑处理）
		hasPending := false
		for _, it := range man.Items {
			if it.State == StatePending {
				hasPending = true
				break
			}
		}
		if !hasPending {
			return man, nil, nil
		}
	}
	var problems []Failure
	active := 0
	root, rootErr := man.Account.root()
	layout := wx.ParseLayout(man.Layout)
	if rootErr == nil {
		root.Layout = layout
	}
	for i := range man.Items {
		it := &man.Items[i]
		if it.State != StatePending {
			if it.State == StateMoved {
				active++
			}
			continue
		}
		if rootErr != nil {
			it.State = StateFailed
			it.Reason = rootErr.Error()
			problems = append(problems, Failure{ID: it.ID, Name: it.Name, Reason: it.Reason})
			continue
		}
		src, srcErr := m.srcPath(root, it.Session, it.Rel)
		dst, dstErr := m.dstPath(id, it.Session, it.Rel)
		if srcErr != nil || dstErr != nil {
			it.State = StateFailed
			it.Reason = "路径无效"
			problems = append(problems, Failure{ID: it.ID, Name: it.Name, Reason: it.Reason})
			continue
		}
		_, srcStat := os.Lstat(src)
		_, dstStat := os.Lstat(dst)
		srcExists := srcStat == nil
		dstExists := dstStat == nil
		switch {
		case dstExists && !srcExists:
			it.State = StateMoved
			active++
		case srcExists && !dstExists:
			it.State = StateFailed
			it.Reason = "中断前未完成移动"
			problems = append(problems, Failure{ID: it.ID, Name: it.Name, Reason: it.Reason})
		case srcExists && dstExists:
			it.State = StateConflict
			it.Reason = "源路径与隔离区同时存在，未自动处理"
			problems = append(problems, Failure{ID: it.ID, Name: it.Name, Reason: it.Reason})
		default:
			it.State = StateFailed
			it.Reason = "源文件与隔离文件都不存在"
			problems = append(problems, Failure{ID: it.ID, Name: it.Name, Reason: it.Reason})
		}
	}
	man.State = "sealed"
	if err := writeManifest(filepath.Join(batchDir, "manifest.json"), man); err != nil {
		return man, problems, err
	}
	if active == 0 {
		// 没有实际移入的文件，移除空批次。
		_ = os.RemoveAll(batchDir)
		return man, problems, nil
	}
	return man, problems, nil
}

// Recover 在启动时核对所有批次的中断操作，返回需要提示的问题。
func (m *Manager) Recover() ([]Failure, error) {
	entries, err := os.ReadDir(m.Dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var problems []Failure
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		bd := filepath.Join(m.Dir, e.Name())
		if _, err := os.Stat(filepath.Join(bd, "manifest.json")); err != nil {
			continue
		}
		_, probs, err := m.recoverBatch(bd)
		if err != nil {
			problems = append(problems, Failure{ID: e.Name(), Name: e.Name(), Reason: err.Error()})
			continue
		}
		problems = append(problems, probs...)
	}
	return problems, nil
}

// Move 把 root 账号下选中的文件移入隔离区并返回批次结果。
func (m *Manager) Move(ctx context.Context, root wx.Root, files []index.File) (BatchResult, error) {
	var out BatchResult
	fails, err := m.Preflight(root, files)
	if err != nil {
		return out, err
	}
	if len(fails) > 0 {
		out.Result.Failed = fails
		return out, fmt.Errorf("有 %d 个文件未通过清理前校验，未移动任何文件", len(fails))
	}
	now := m.now()
	id := newBatchID(now)
	for {
		if _, err := os.Stat(m.batchDir(id)); os.IsNotExist(err) {
			break
		}
		id = newBatchID(m.now().Add(time.Second))
	}
	if err := os.MkdirAll(m.dataDir(id), 0o700); err != nil {
		return out, err
	}
	man := &Manifest{Version: ManifestVersion, BatchID: id, CreatedAt: now, Account: accountRefOf(root), Layout: root.Layout.String(), State: "preparing"}
	man.Items = make([]Item, 0, len(files))
	intentIDs := make([]string, 0, len(files))
	for _, f := range files {
		it := Item{
			ID: f.ID, Session: f.Session, Category: f.Category, Dir: f.Dir, Rel: filepath.ToSlash(f.Rel), Name: f.Name,
			Size: f.Size, ModTime: f.ModTime, Dev: f.Dev, Ino: f.Ino, Nlink: f.Nlink,
			Group: f.Group, Flags: f.Flags, State: StatePending,
		}
		man.Items = append(man.Items, it)
		intentIDs = append(intentIDs, it.ID)
	}
	mpath := m.manifestPath(id)
	jpath := m.journalPath(id)
	if err := appendJournal(jpath, journalEntry{Op: "intent", Items: intentIDs}); err != nil {
		return out, err
	}
	if err := writeManifest(mpath, man); err != nil {
		return out, err
	}

	var done []journalEntry
	for i := range man.Items {
		it := &man.Items[i]
		if err := ctx.Err(); err != nil {
			out.Result.Failed = append(out.Result.Failed, Failure{ID: it.ID, Name: it.Name, Reason: "操作已取消"})
			continue
		}
		src, err := m.srcPath(root, it.Session, it.Rel)
		if err != nil {
			it.State = StateFailed
			it.Reason = err.Error()
			out.Result.Failed = append(out.Result.Failed, Failure{ID: it.ID, Name: it.Name, Reason: it.Reason})
			continue
		}
		dst, err := m.dstPath(id, it.Session, it.Rel)
		if err != nil {
			it.State = StateFailed
			it.Reason = err.Error()
			out.Result.Failed = append(out.Result.Failed, Failure{ID: it.ID, Name: it.Name, Reason: it.Reason})
			continue
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
			it.State = StateFailed
			it.Reason = err.Error()
			out.Result.Failed = append(out.Result.Failed, Failure{ID: it.ID, Name: it.Name, Reason: it.Reason})
			continue
		}
		if err := os.Rename(src, dst); err != nil {
			it.State = StateFailed
			it.Reason = err.Error()
			out.Result.Failed = append(out.Result.Failed, Failure{ID: it.ID, Name: it.Name, Reason: it.Reason})
			done = append(done, journalEntry{Op: "failed", ID: it.ID, Error: it.Reason})
			continue
		}
		it.State = StateMoved
		out.Result.Succeeded = append(out.Result.Succeeded, it.ID)
		done = append(done, journalEntry{Op: "done", ID: it.ID})
		if len(done) >= 32 {
			_ = appendJournal(jpath, done...)
			done = done[:0]
		}
	}
	if len(done) > 0 {
		_ = appendJournal(jpath, done...)
	}
	man.State = "sealed"
	if err := writeManifest(mpath, man); err != nil {
		return out, err
	}
	_ = appendJournal(jpath, journalEntry{Op: "sealed"})
	out.Batch = batchFromManifest(man)
	return out, nil
}

func batchFromManifest(man *Manifest) Batch {
	b := Batch{ID: man.BatchID, CreatedAt: man.CreatedAt, AccountHash: man.Account.Hash, AccountDir: man.Account.AccountDir, State: man.State}
	for _, it := range man.Items {
		if it.State == StateMoved {
			b.Items = append(b.Items, it)
			b.Bytes += it.Size
		} else if it.State == StateConflict || it.State == StateFailed {
			b.Pending++
		}
	}
	return b
}

// List 列出隔离区中的批次（新到旧），只含仍可还原/删除的条目。
func (m *Manager) List() ([]Batch, error) {
	entries, err := os.ReadDir(m.Dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var batches []Batch
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		man, err := readManifest(filepath.Join(m.Dir, e.Name(), "manifest.json"))
		if err != nil {
			continue
		}
		b := batchFromManifest(man)
		if len(b.Items) == 0 && b.Pending == 0 {
			continue
		}
		batches = append(batches, b)
	}
	sort.SliceStable(batches, func(i, j int) bool {
		if !batches[i].CreatedAt.Equal(batches[j].CreatedAt) {
			return batches[i].CreatedAt.After(batches[j].CreatedAt)
		}
		return batches[i].ID > batches[j].ID
	})
	return batches, nil
}

// selectItems 选出要操作的条目；ids 为空表示全部可操作条目。
func selectItems(man *Manifest, ids []string, allowedState string) map[int]bool {
	want := map[string]bool{}
	for _, id := range ids {
		want[id] = true
	}
	pick := map[int]bool{}
	for i, it := range man.Items {
		if it.State != allowedState {
			continue
		}
		if len(want) == 0 || want[it.ID] {
			pick[i] = true
		}
	}
	return pick
}

// Restore 把批次中的文件移回原路径；ids 为空则还原整批。
func (m *Manager) Restore(ctx context.Context, batchID string, ids []string) (Result, error) {
	var res Result
	bd := m.batchDir(batchID)
	man, err := readManifest(m.manifestPath(batchID))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return res, ErrBatchNotFound
		}
		return res, err
	}
	pick := selectItems(man, ids, StateMoved)
	if len(pick) == 0 {
		return res, nil
	}
	root, err := man.Account.root()
	if err != nil {
		return res, err
	}
	root.Layout = wx.ParseLayout(man.Layout)
	// 先检查原父目录不经过符号链接
	for i := range man.Items {
		if !pick[i] {
			continue
		}
		it := &man.Items[i]
		if err := ctx.Err(); err != nil {
			res.Failed = append(res.Failed, Failure{ID: it.ID, Name: it.Name, Reason: "操作已取消"})
			continue
		}
		dst, err := m.dstPath(batchID, it.Session, it.Rel)
		if err != nil {
			res.Failed = append(res.Failed, Failure{ID: it.ID, Name: it.Name, Reason: err.Error()})
			continue
		}
		src, err := m.srcPath(root, it.Session, it.Rel)
		if err != nil {
			res.Failed = append(res.Failed, Failure{ID: it.ID, Name: it.Name, Reason: err.Error()})
			continue
		}
		// 隔离文件身份校验
		dstInfo, err := os.Lstat(dst)
		if err != nil {
			res.Failed = append(res.Failed, Failure{ID: it.ID, Name: it.Name, Reason: "隔离文件不存在"})
			continue
		}
		if !dstInfo.Mode().IsRegular() || dstInfo.Size() != it.Size || dstInfo.ModTime().UnixNano() != it.ModTime {
			res.Failed = append(res.Failed, Failure{ID: it.ID, Name: it.Name, Reason: "隔离文件内容已变化，拒绝还原"})
			continue
		}
		if _, err := os.Lstat(src); err == nil {
			res.Failed = append(res.Failed, Failure{ID: it.ID, Name: it.Name, Reason: "原路径已被占用"})
			continue
		}
		// 校验原路径的父目录链无符号链接（最后一级 src 允许不存在）
		var parentErr error
		if root.Layout == wx.Layout4x {
			parentErr = checkRestoreParents4x(root.AccountDir, it.Rel)
		} else {
			parentErr = checkRestoreParents(root.MessageTemp, it.Session, it.Rel)
		}
		if parentErr != nil {
			res.Failed = append(res.Failed, Failure{ID: it.ID, Name: it.Name, Reason: parentErr.Error()})
			continue
		}
		if err := os.MkdirAll(filepath.Dir(src), 0o755); err != nil {
			res.Failed = append(res.Failed, Failure{ID: it.ID, Name: it.Name, Reason: err.Error()})
			continue
		}
		if err := os.Rename(dst, src); err != nil {
			res.Failed = append(res.Failed, Failure{ID: it.ID, Name: it.Name, Reason: err.Error()})
			continue
		}
		it.State = StateRestored
		res.Succeeded = append(res.Succeeded, it.ID)
		res.Items = append(res.Items, *it)
		_ = appendJournal(m.journalPath(batchID), journalEntry{Op: "restored", ID: it.ID})
	}
	if err := writeManifest(m.manifestPath(batchID), man); err != nil {
		return res, err
	}
	// 若没有剩余隔离条目，清理批次目录
	remain := 0
	for _, it := range man.Items {
		if it.State == StateMoved || it.State == StatePending || it.State == StateConflict {
			remain++
		}
	}
	if remain == 0 {
		_ = os.RemoveAll(bd)
	}
	return res, nil
}

func checkRestoreParents(messageTemp, session, rel string) error {
	if err := validSession(session); err != nil {
		return err
	}
	if _, err := wx.Fence(messageTemp, session+"/"+filepath.ToSlash(rel)); err != nil {
		return err
	}
	// MessageTemp 本身必须是目录且不是符号链接
	if st, err := os.Lstat(messageTemp); err != nil {
		return err
	} else if st.Mode()&os.ModeSymlink != 0 || !st.IsDir() {
		return fmt.Errorf("%w: MessageTemp 不是普通目录", ErrInvalidItem)
	}
	checkDir := func(p string) (stop bool, err error) {
		st, err := os.Lstat(p)
		if err != nil {
			if os.IsNotExist(err) {
				return true, nil // 更深处目录稍后 MkdirAll 创建
			}
			return false, err
		}
		if st.Mode()&os.ModeSymlink != 0 {
			return false, fmt.Errorf("%w: %s 是符号链接", ErrInvalidItem, p)
		}
		if !st.IsDir() {
			return false, fmt.Errorf("%w: %s 不是目录", ErrInvalidItem, p)
		}
		return false, nil
	}
	cur := messageTemp
	// session 目录与 rel 的父目录逐级检查；最后一级是文件，允许不存在
	if stop, err := checkDir(filepath.Join(cur, session)); err != nil || stop {
		return err
	}
	cur = filepath.Join(cur, session)
	parts := strings.Split(filepath.ToSlash(rel), "/")
	for i, p := range parts {
		if p == "" || p == "." {
			continue
		}
		if i == len(parts)-1 {
			break
		}
		cur = filepath.Join(cur, p)
		if stop, err := checkDir(cur); err != nil || stop {
			return err
		}
	}
	return nil
}

// Purge 永久删除隔离区中的文件；ids 为空则删除整批。删除后才真正释放磁盘空间。
func (m *Manager) Purge(ctx context.Context, batchID string, ids []string) (Result, error) {
	var res Result
	bd := m.batchDir(batchID)
	man, err := readManifest(m.manifestPath(batchID))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return res, ErrBatchNotFound
		}
		return res, err
	}
	pick := selectItems(man, ids, StateMoved)
	if len(pick) == 0 {
		return res, nil
	}
	for i := range man.Items {
		if !pick[i] {
			continue
		}
		it := &man.Items[i]
		if err := ctx.Err(); err != nil {
			res.Failed = append(res.Failed, Failure{ID: it.ID, Name: it.Name, Reason: "操作已取消"})
			continue
		}
		dst, err := m.dstPath(batchID, it.Session, it.Rel)
		if err != nil {
			res.Failed = append(res.Failed, Failure{ID: it.ID, Name: it.Name, Reason: err.Error()})
			continue
		}
		if err := purgeFile(m.dataDir(batchID), it.Session, it.Rel, dst); err != nil {
			res.Failed = append(res.Failed, Failure{ID: it.ID, Name: it.Name, Reason: err.Error()})
			continue
		}
		it.State = StatePurged
		res.Succeeded = append(res.Succeeded, it.ID)
		_ = appendJournal(m.journalPath(batchID), journalEntry{Op: "purged", ID: it.ID})
	}
	if err := writeManifest(m.manifestPath(batchID), man); err != nil {
		return res, err
	}
	remain := 0
	for _, it := range man.Items {
		if it.State == StateMoved || it.State == StatePending || it.State == StateConflict {
			remain++
		}
	}
	if remain == 0 {
		// 只清理隔离区内的批次目录；拒绝符号链接路径
		if ok, err := filepath.Abs(bd); err == nil && wx.IsWithin(m.Dir, ok) {
			_ = os.RemoveAll(bd)
		}
	}
	return res, nil
}

func purgeFile(dataDir, session, rel, dst string) error {
	if err := validSession(session); err != nil {
		return err
	}
	combined := session + "/" + filepath.ToSlash(rel)
	target, err := wx.Fence(dataDir, combined)
	if err != nil {
		return err
	}
	if target != dst {
		return fmt.Errorf("%w: 隔离区路径不一致", ErrInvalidItem)
	}
	st, err := os.Lstat(dst)
	if err != nil {
		if os.IsNotExist(err) {
			return nil // 已不存在，视为已删除
		}
		return err
	}
	if st.Mode()&os.ModeSymlink != 0 || !st.Mode().IsRegular() {
		return fmt.Errorf("%w: 隔离区文件不是常规文件", ErrInvalidItem)
	}
	return os.Remove(dst)
}

// ReadJournal 读取一个批次的 journal，用于审计与测试。
func (m *Manager) ReadJournal(batchID string) ([]journalEntry, error) {
	f, err := os.Open(m.journalPath(batchID))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []journalEntry
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var e journalEntry
		if err := json.Unmarshal(sc.Bytes(), &e); err != nil {
			continue
		}
		out = append(out, e)
	}
	return out, sc.Err()
}

func checkRestoreParents4x(accountDir, rel string) error {
	if _, err := wx.Fence(accountDir, filepath.ToSlash(rel)); err != nil {
		return err
	}
	if !wx.Cleanable4xRel(rel) {
		return fmt.Errorf("%w: %s 不在 4.x 清理白名单内", ErrInvalidItem, rel)
	}
	st, err := os.Lstat(accountDir)
	if err != nil {
		return err
	}
	if st.Mode()&os.ModeSymlink != 0 || !st.IsDir() {
		return fmt.Errorf("%w: 账号目录不是普通目录", ErrInvalidItem)
	}
	parts := strings.Split(filepath.ToSlash(rel), "/")
	cur := accountDir
	for i, p := range parts {
		if p == "" || p == "." {
			continue
		}
		if i == len(parts)-1 {
			break // 最后一级是文件，允许不存在
		}
		cur = filepath.Join(cur, p)
		st, err := os.Lstat(cur)
		if err != nil {
			if os.IsNotExist(err) {
				break
			}
			return err
		}
		if st.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%w: %s 是符号链接", ErrInvalidItem, cur)
		}
		if !st.IsDir() {
			return fmt.Errorf("%w: %s 不是目录", ErrInvalidItem, cur)
		}
	}
	return nil
}
