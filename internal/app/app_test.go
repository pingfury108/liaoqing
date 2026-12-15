package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/pingfury108/liaoqing/internal/index"
	"github.com/pingfury108/liaoqing/internal/wx"
)

type testEnv struct {
	root    wx.Root
	snap    *index.Snapshot
	app     *App
	qdir    string
	mt      string
	cleanup func()
}

func writeTestFile(t *testing.T, path string, size int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, make([]byte, size), 0o644); err != nil {
		t.Fatal(err)
	}
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	base := t.TempDir()
	acct := filepath.Join(base, "acct")
	mt := filepath.Join(acct, "Message", "MessageTemp")
	s1 := "aaaa1111bbbb2222"
	s2 := "cccc3333dddd4444"
	writeTestFile(t, filepath.Join(mt, s1, "Video", "347_1796819165_raw.mp4"), 800)
	writeTestFile(t, filepath.Join(mt, s1, "File", "doc.pdf"), 300)
	writeTestFile(t, filepath.Join(mt, s1, "Image", "pic.pic_thumb.jpg"), 50)
	writeTestFile(t, filepath.Join(mt, s1, "Attach", "unknown.bin"), 10)
	// 跨会话硬链接
	if err := os.MkdirAll(filepath.Join(mt, s2, "Video"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(filepath.Join(mt, s1, "Video", "347_1796819165_raw.mp4"), filepath.Join(mt, s2, "Video", "shared.mp4")); err != nil {
		t.Fatal(err)
	}
	// 外部硬链接（另一处链接在 MessageTemp 之外）
	ext := filepath.Join(base, "ext.jpg")
	writeTestFile(t, ext, 90)
	if err := os.MkdirAll(filepath.Join(mt, s2, "Image"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(ext, filepath.Join(mt, s2, "Image", "external.jpg")); err != nil {
		t.Fatal(err)
	}
	root := wx.Root{AccountDir: acct, MessageTemp: mt, AccountHash: "acct"}
	snap, err := index.Scan(context.Background(), root, nil)
	if err != nil {
		t.Fatal(err)
	}
	qdir := filepath.Join(base, "quarantine")
	a := NewWithSnapshot(root, snap, qdir)
	a.SyncOps = true
	return &testEnv{root: root, snap: snap, app: a, qdir: qdir, mt: mt}
}

func allText(tt *ui.Tester) string {
	return strings.Join(tt.Texts(), "\n")
}

func mustClick(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatalf("Click(%q): %v\ntexts:\n%s", label, err, allText(tt))
	}
}

func TestReadOnlySessionsAndDetail(t *testing.T) {
	env := newTestEnv(t)
	tt := ui.NewTester(env.app.View, 1100, 720)
	txt := allText(tt)
	for _, want := range []string{"聊轻", "aaaa1111", "cccc3333", "文件列表", "347_1796819165_raw.mp4"} {
		if !strings.Contains(txt, want) {
			t.Errorf("initial UI missing %q\n%s", want, txt)
		}
	}
	// 点击第二个会话（List 行按 RowLabel 完整会话 id）
	mustClick(t, tt, "cccc3333")
	if !tt.HasText("cccc3333dddd4444") {
		t.Errorf("header should show session 2")
	}
	if !strings.Contains(allText(tt), "external.jpg") {
		t.Errorf("session 2 detail missing external.jpg:\n%s", allText(tt))
	}
	// 排序切换仍正常
	mustClick(t, tt, "名称")
	if !strings.Contains(allText(tt), "external.jpg") {
		t.Errorf("after sort by name file list broken")
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
}

func TestSelectionHardlinkHintAndSelectAllLinks(t *testing.T) {
	env := newTestEnv(t)
	tt := ui.NewTester(env.app.View, 1100, 720)
	mustClick(t, tt, "选择 347_1796819165_raw.mp4")
	v := env.app.Sel.Peek()
	if v == nil || v.Count != 1 || v.Logical != 800 || v.Releasable != 0 || len(v.Incomplete) != 1 {
		t.Fatalf("single link selection = %+v", v)
	}
	if !strings.Contains(allText(tt), "未全选的共享文件") {
		t.Errorf("missing hardlink hint:\n%s", allText(tt))
	}
	mustClick(t, tt, "选择全部链接")
	v = env.app.Sel.Peek()
	if v.Count != 2 || v.Releasable != 800 {
		t.Fatalf("after select all links = %+v", v)
	}
	if strings.Contains(allText(tt), "未全选的共享文件") {
		t.Errorf("hint should disappear after all links selected")
	}
}

func TestCleanupMoveRestoreAndPurge(t *testing.T) {
	env := newTestEnv(t)
	tt := ui.NewTester(env.app.View, 1100, 720)
	docPath := filepath.Join(env.mt, "aaaa1111bbbb2222", "File", "doc.pdf")
	mustClick(t, tt, "选择 doc.pdf")
	if !strings.Contains(allText(tt), "已选 1 项 · 逻辑 300 B · 预计可释放 300 B") {
		t.Errorf("summary wrong:\n%s", allText(tt))
	}
	mustClick(t, tt, "清理…")
	if !tt.HasText("移入隔离区？") {
		t.Fatalf("cleanup dialog did not open")
	}
	if !tt.Focused("取消") {
		t.Errorf("default focus should be on 取消")
	}
	mustClick(t, tt, "移入隔离区")
	if _, err := os.Stat(docPath); !os.IsNotExist(err) {
		t.Fatalf("file should be moved out of MessageTemp")
	}
	if len(env.app.Batches.Peek()) != 1 {
		t.Fatalf("expected 1 batch, got %+v", env.app.Batches.Peek())
	}
	if !strings.Contains(allText(tt), "可在隔离区还原") {
		t.Errorf("missing move toast:\n%s", allText(tt))
	}
	if _, ok := env.app.Snap.Peek().FileByID("aaaa1111bbbb2222/File/doc.pdf"); ok {
		t.Errorf("snapshot should no longer contain moved file")
	}

	// 进入隔离区并还原
	mustClick(t, tt, "隔离区")
	if !tt.HasText("隔离区是空的") && !strings.Contains(allText(tt), env.app.Batches.Peek()[0].ID) {
		t.Errorf("quarantine page not shown:\n%s", allText(tt))
	}
	mustClick(t, tt, "还原此批")
	if _, err := os.Stat(docPath); err != nil {
		t.Fatalf("file should be restored: %v", err)
	}
	if _, ok := env.app.Snap.Peek().FileByID("aaaa1111bbbb2222/File/doc.pdf"); !ok {
		t.Errorf("snapshot should contain restored file")
	}
	if len(env.app.Batches.Peek()) != 0 {
		t.Errorf("quarantine should be empty after restore")
	}

	// 再次移动并永久删除
	mustClick(t, tt, "aaaa1111")
	tt.Frame()
	mustClick(t, tt, "选择 doc.pdf")
	mustClick(t, tt, "清理…")
	mustClick(t, tt, "移入隔离区")
	mustClick(t, tt, "隔离区")
	tt.Frame()
	mustClick(t, tt, "永久删除…")
	if !tt.HasText("永久删除 1 项？") {
		t.Fatalf("purge confirm not open:\n%s", allText(tt))
	}
	// 取消后文件仍在隔离区
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	if len(env.app.Batches.Peek()) != 1 {
		t.Fatalf("cancel purge should keep batch")
	}
	mustClick(t, tt, "永久删除…")
	mustClick(t, tt, "永久删除")
	if len(env.app.Batches.Peek()) != 0 {
		t.Errorf("batch should be deleted after purge, got %+v", env.app.Batches.Peek())
	}
	if _, err := os.Stat(docPath); !os.IsNotExist(err) {
		t.Errorf("doc.pdf should not exist after purge")
	}
	if !strings.Contains(allText(tt), "已永久删除") {
		t.Errorf("missing purge toast:\n%s", allText(tt))
	}
}

func TestWeChatRunningBlocksCleanup(t *testing.T) {
	env := newTestEnv(t)
	env.app.SyncOps = true
	env.app.checkRunning = func() bool { return true }
	tt := ui.NewTester(env.app.View, 1100, 720)
	docPath := filepath.Join(env.mt, "aaaa1111bbbb2222", "File", "doc.pdf")
	mustClick(t, tt, "选择 doc.pdf")
	mustClick(t, tt, "清理…")
	if !strings.Contains(allText(tt), "微信正在运行") {
		t.Fatalf("dialog should warn WeChat running:\n%s", allText(tt))
	}
	// 确认按钮应被禁用：点击无效，文件仍在原处
	_ = tt.Click("移入隔离区")
	if _, err := os.Stat(docPath); err != nil {
		t.Fatalf("file must remain when WeChat is running")
	}
	// 隔离区还原也被拒绝
	env.app.CleanupOpen.Set(false)
	env.app.checkRunning = func() bool { return false }
	env.app.openCleanup()
	env.app.confirmCleanup()
	if len(env.app.Batches.Peek()) != 1 {
		t.Fatalf("move should succeed when WeChat is quit")
	}
	env.app.checkRunning = func() bool { return true }
	env.app.Page.Set(1)
	tt.Frame()
	mustClick(t, tt, "还原此批")
	if !tt.HasText("无法还原") {
		t.Errorf("restore while running should show result dialog:\n%s", allText(tt))
	}
}

func TestScanningStateAndCancel(t *testing.T) {
	env := newTestEnv(t)
	env.app.Status.Set(int(StatusScanning))
	env.app.Prog.Set(index.Progress{SessionsDone: 12, SessionsTotal: 491, FilesDone: 1700})
	tt := ui.NewTester(env.app.View, 1100, 720)
	txt := allText(tt)
	for _, want := range []string{"正在扫描微信附件…", "12 / 491 个会话", "取消扫描"} {
		if !strings.Contains(txt, want) {
			t.Errorf("scanning UI missing %q\n%s", want, txt)
		}
	}
}

func TestHugeFileListVirtualized(t *testing.T) {
	const n = 14000
	files := make([]index.File, 0, n)
	for i := 0; i < n; i++ {
		name := "f" + pad5(i) + ".bin"
		files = append(files, index.File{
			ID:       index.FileID("sess", "File/"+name),
			Session:  "sess",
			Category: wx.CatFile,
			Dir:      "File",
			Rel:      "File/" + name,
			Name:     name,
			Size:     int64(n - i),
			ModTime:  time.Now().UnixNano(),
			Group:    -1,
		})
	}
	root := wx.Root{AccountDir: "/tmp/acct", MessageTemp: "/tmp/mt", AccountHash: "acct"}
	snap := index.Rebuild(root, files, nil, time.Now(), nil)
	a := NewWithSnapshot(root, snap, t.TempDir())
	tt := ui.NewTester(a.View, 1100, 720)
	txt := allText(tt)
	// 默认按大小降序，前几个文件可见；末尾文件不应被创建
	if !strings.Contains(txt, "f00000.bin") {
		t.Errorf("first file should be visible")
	}
	if strings.Contains(txt, "f13999.bin") {
		t.Errorf("last file should not be built in a virtualized list")
	}
	// 取消勾选可见项
	mustClick(t, tt, "选择 f00000.bin")
	if v := a.Sel.Peek(); v == nil || v.Count != 1 {
		t.Errorf("selection = %+v", v)
	}
}

func pad5(i int) string {
	s := "00000" + itoa(i)
	return s[len(s)-5:]
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	var b [12]byte
	p := len(b)
	for i > 0 {
		p--
		b[p] = byte('0' + i%10)
		i /= 10
	}
	return string(b[p:])
}
