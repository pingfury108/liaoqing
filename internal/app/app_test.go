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
	// 清理后缓存同步更新（不含已移入隔离区的文件）
	if cached, ok := index.LoadCache(filepath.Join(filepath.Dir(env.qdir), "cache"), env.root); !ok {
		t.Errorf("cache should be saved after move")
	} else if _, ok := cached.FileByID("aaaa1111bbbb2222/File/doc.pdf"); ok {
		t.Errorf("cache still contains moved file")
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

func TestWeChatRunningAllowsCleanupWithChoice(t *testing.T) {
	env := newTestEnv(t)
	env.app.SyncOps = true
	env.app.checkRunning = func() bool { return true }
	tt := ui.NewTester(env.app.View, 1100, 720)
	docPath := filepath.Join(env.mt, "aaaa1111bbbb2222", "File", "doc.pdf")
	mustClick(t, tt, "选择 doc.pdf")
	mustClick(t, tt, "清理…")
	txt := allText(tt)
	if !strings.Contains(txt, "微信正在运行") || !strings.Contains(txt, "仍要移入隔离区") {
		t.Fatalf("dialog should warn and allow continuing while WeChat runs:\n%s", txt)
	}
	// 用户选择继续：允许移入隔离区
	mustClick(t, tt, "移入隔离区")
	if _, err := os.Stat(docPath); !os.IsNotExist(err) {
		t.Fatalf("file should be moved even while WeChat is running")
	}
	if len(env.app.Batches.Peek()) != 1 {
		t.Fatalf("expected one batch after move")
	}
	// 隔离区还原同样不被强制拦截，仅显示提示
	mustClick(t, tt, "隔离区")
	tt.Frame()
	if !strings.Contains(allText(tt), "微信正在运行") {
		t.Fatalf("quarantine page should warn while WeChat runs:\n%s", allText(tt))
	}
	mustClick(t, tt, "还原此批")
	if _, err := os.Stat(docPath); err != nil {
		t.Fatalf("restore should succeed while WeChat is running: %v", err)
	}
	if len(env.app.Batches.Peek()) != 0 {
		t.Fatalf("quarantine should be empty after restore")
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

func addSecondAccount(t *testing.T, a *App) (wx.Root, *index.Snapshot, string) {
	t.Helper()
	acct := filepath.Join(t.TempDir(), "acct2")
	mt := filepath.Join(acct, "Message", "MessageTemp")
	sess := "bbbb5555cccc6666"
	writeTestFile(t, filepath.Join(mt, sess, "File", "note.txt"), 640)
	root := wx.Root{AccountDir: acct, MessageTemp: mt, AccountHash: "acct2"}
	snap, err := index.Scan(context.Background(), root, nil)
	if err != nil {
		t.Fatal(err)
	}
	m := a.addAccount(root)
	m.Snap = snap
	m.Status = int(StatusReady)
	m.Session = sess
	return root, snap, sess
}

func TestMultiAccountSwitchKeepsScopedSelection(t *testing.T) {
	env := newTestEnv(t)
	addSecondAccount(t, env.app)
	tt := ui.NewTester(env.app.View, 1100, 720)

	// 账号 1 勾选 doc.pdf
	mustClick(t, tt, "选择 doc.pdf")
	if v := env.app.Sel.Peek(); v == nil || v.Count != 1 {
		t.Fatalf("account1 selection = %+v", v)
	}
	// 打开账号菜单并切到账号 2
	mustClick(t, tt, "切换账号")
	if !strings.Contains(allText(tt), "账号 acct2") {
		t.Fatalf("account menu missing account 2:\n%s", allText(tt))
	}
	mustClick(t, tt, "账号 acct2")
	if !tt.HasText("note.txt") {
		t.Fatalf("account2 files not shown:\n%s", allText(tt))
	}
	if v := env.app.Sel.Peek(); v == nil || v.Count != 0 {
		t.Fatalf("selection should be scoped to account2, got %+v", v)
	}
	// 账号 2 勾选自己的文件
	mustClick(t, tt, "选择 note.txt")
	if v := env.app.Sel.Peek(); v == nil || v.Count != 1 || v.Logical != 640 {
		t.Fatalf("account2 selection = %+v", v)
	}
	// 切回账号 1，选区恢复
	mustClick(t, tt, "切换账号")
	mustClick(t, tt, "账号 acct")
	if v := env.app.Sel.Peek(); v == nil || v.Count != 1 || v.Logical != 300 {
		t.Fatalf("account1 selection after switch back = %+v", v)
	}
	if !tt.HasText("doc.pdf") {
		t.Fatalf("account1 files not restored:\n%s", allText(tt))
	}
}

func TestMultiAccountQuarantineRestoreToOwner(t *testing.T) {
	env := newTestEnv(t)
	root2, _, _ := addSecondAccount(t, env.app)
	tt := ui.NewTester(env.app.View, 1100, 720)

	// 账号 1 移入隔离区
	docPath := filepath.Join(env.mt, "aaaa1111bbbb2222", "File", "doc.pdf")
	mustClick(t, tt, "选择 doc.pdf")
	mustClick(t, tt, "清理…")
	mustClick(t, tt, "移入隔离区")
	batches := env.app.Batches.Peek()
	if len(batches) != 1 || batches[0].AccountDir != env.root.AccountDir {
		t.Fatalf("batch account = %+v", batches)
	}
	if _, err := os.Stat(docPath); !os.IsNotExist(err) {
		t.Fatalf("doc.pdf should be moved")
	}

	// 切到账号 2，再从隔离区还原：文件应回到账号 1，而不是当前账号 2
	mustClick(t, tt, "切换账号")
	mustClick(t, tt, "账号 acct2")
	mustClick(t, tt, "隔离区")
	if !strings.Contains(allText(tt), "账号 acct") {
		t.Fatalf("batch card should show owner account:\n%s", allText(tt))
	}
	// 账号筛选：筛选 acct2 时应提示没有批次
	mustClick(t, tt, "acct2")
	if !tt.HasText("这个账号下没有隔离批次") {
		t.Fatalf("filter should hide account1 batches:\n%s", allText(tt))
	}
	mustClick(t, tt, "全部账号")
	mustClick(t, tt, "还原此批")
	if _, err := os.Stat(docPath); err != nil {
		t.Fatalf("doc.pdf should be restored to owner account: %v", err)
	}
	if strings.Contains(allText(tt), "隔离区是空的") == false {
		t.Fatalf("quarantine should be empty after restore:\n%s", allText(tt))
	}
	// 账号 2 文件未受影响
	note2 := filepath.Join(root2.MessageTemp, "bbbb5555cccc6666", "File", "note.txt")
	if _, err := os.Stat(note2); err != nil {
		t.Fatalf("account2 file should be untouched: %v", err)
	}
	// 切回账号 1，还原后的文件出现在列表与快照中
	mustClick(t, tt, "切换账号")
	mustClick(t, tt, "账号 acct")
	if !tt.HasText("doc.pdf") {
		t.Fatalf("restored file not shown in account1 after switching back:\n%s", allText(tt))
	}
	if _, ok := env.app.Snap.Peek().FileByID("aaaa1111bbbb2222/File/doc.pdf"); !ok {
		t.Errorf("account1 snapshot missing restored file")
	}
}

func TestStartupDoesNotAutoScan(t *testing.T) {
	base := t.TempDir()
	acct := filepath.Join(base, "acct")
	mt := filepath.Join(acct, "Message", "MessageTemp")
	writeTestFile(t, filepath.Join(mt, "sess1", "File", "a.pdf"), 128)
	root := wx.Root{AccountDir: acct, MessageTemp: mt, AccountHash: "acct"}
	a := newAppWithDataDir([]wx.Root{root}, t.TempDir())
	if a.Status.Peek() != int(StatusIdle) {
		t.Fatalf("startup status = %d, want Idle", a.Status.Peek())
	}
	tt := ui.NewTester(a.View, 1100, 720)
	txt := allText(tt)
	for _, want := range []string{"开始体检", "开始扫描", "未扫描"} {
		if !strings.Contains(txt, want) {
			t.Errorf("startup page missing %q:\n%s", want, txt)
		}
	}
	// 未点击开始前，状态保持 Idle，不产生扫描快照
	tt.Frame()
	if a.Status.Peek() != int(StatusIdle) || a.Snap.Peek() != nil {
		t.Fatalf("app auto started scanning: status=%d snap=%v", a.Status.Peek(), a.Snap.Peek())
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
}

func TestPreviewOpensWithSystemDefault(t *testing.T) {
	env := newTestEnv(t)
	var opened []string
	env.app.openFn = func(path string) error {
		opened = append(opened, path)
		return nil
	}
	tt := ui.NewTester(env.app.View, 1100, 720)
	mustClick(t, tt, "预览 347_1796819165_raw.mp4")
	want := filepath.Join(env.mt, "aaaa1111bbbb2222", "Video", "347_1796819165_raw.mp4")
	if len(opened) != 1 || opened[0] != want {
		t.Fatalf("opened = %v, want %q", opened, want)
	}
	if v := env.app.Sel.Peek(); v == nil || v.Count != 0 {
		t.Fatalf("preview must not change selection: %+v", v)
	}
	// 文件已不存在时显示原因，不静默失败
	if err := os.Remove(want); err != nil {
		t.Fatal(err)
	}
	mustClick(t, tt, "预览 347_1796819165_raw.mp4")
	if !tt.HasText("无法预览") {
		t.Fatalf("missing file should show result dialog:\n%s", allText(tt))
	}
	if !strings.Contains(allText(tt), "文件已不存在") {
		t.Fatalf("result dialog should explain missing file:\n%s", allText(tt))
	}
}

func TestTreemapViewDrillDownSelectPreview(t *testing.T) {
	env := newTestEnv(t)
	var opened []string
	env.app.openFn = func(path string) error {
		opened = append(opened, path)
		return nil
	}
	tt := ui.NewTester(env.app.View, 1100, 720)

	mustClick(t, tt, "方块")
	txt := allText(tt)
	for _, want := range []string{"全部会话 · 按占用大小", "会话方块 aaaa1111bbbb2222"} {
		if !strings.Contains(txt, want) {
			t.Errorf("session treemap missing %q:\n%s", want, txt)
		}
	}
	// 点击会话方块进入文件级树图
	mustClick(t, tt, "会话方块 aaaa1111bbbb2222")
	txt = allText(tt)
	for _, want := range []string{"返回所有会话", "347_1796819165_raw.mp4", "doc.pdf"} {
		if !strings.Contains(txt, want) {
			t.Errorf("file treemap missing %q:\n%s", want, txt)
		}
	}
	// 勾选文件（只切换一次）
	mustClick(t, tt, "选择 doc.pdf")
	if v := env.app.Sel.Peek(); v == nil || v.Count != 1 || v.Logical != 300 {
		t.Fatalf("selection after treemap checkbox = %+v", v)
	}
	// 预览按钮不改变选区
	mustClick(t, tt, "预览 doc.pdf")
	if len(opened) != 1 || !strings.HasSuffix(opened[0], filepath.Join("aaaa1111bbbb2222", "File", "doc.pdf")) {
		t.Fatalf("opened = %v", opened)
	}
	if v := env.app.Sel.Peek(); v == nil || v.Count != 1 {
		t.Fatalf("preview changed selection: %+v", v)
	}
	// 返回会话级并切回列表
	mustClick(t, tt, "返回所有会话")
	if !strings.Contains(allText(tt), "会话方块 aaaa1111bbbb2222") {
		t.Fatalf("back to session treemap failed:\n%s", allText(tt))
	}
	mustClick(t, tt, "列表")
	if !strings.Contains(allText(tt), "文件列表") {
		t.Fatalf("switch back to list failed:\n%s", allText(tt))
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
}

func TestTreemapAggregatesManyFiles(t *testing.T) {
	files := make([]index.File, 0, 150)
	for i := 0; i < 150; i++ {
		name := "f" + pad5(i) + ".bin"
		files = append(files, index.File{
			ID: index.FileID("sess", "File/"+name), Session: "sess",
			Category: wx.CatFile, Dir: "File", Rel: "File/" + name, Name: name,
			Size: int64(150 - i), ModTime: time.Now().UnixNano(), Group: -1,
		})
	}
	root := wx.Root{AccountDir: "/tmp/acct", MessageTemp: "/tmp/mt", AccountHash: "acct"}
	snap := index.Rebuild(root, files, nil, time.Now(), nil)
	a := NewWithSnapshot(root, snap, t.TempDir())
	tt := ui.NewTester(a.View, 1100, 720)
	mustClick(t, tt, "方块")
	mustClick(t, tt, "会话方块 sess")
	txt := allText(tt)
	if !strings.Contains(txt, "其余 30 个文件") {
		t.Fatalf("treemap should aggregate files beyond cap:\n%s", txt)
	}
	if strings.Contains(txt, "f00149.bin") {
		t.Errorf("aggregated file should not be rendered as its own block")
	}
	// 底部提示条说明其余文件；点「列表查看全部」切回列表
	if !strings.Contains(allText(tt), "仅显示最大的 120 个文件") {
		t.Fatalf("treemap footer missing:\n%s", allText(tt))
	}
	mustClick(t, tt, "列表查看全部")
	if !strings.Contains(allText(tt), "文件列表") {
		t.Fatalf("footer button should switch to list view")
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
}

func TestSessionAliasRenamePersistClear(t *testing.T) {
	env := newTestEnv(t)
	tt := ui.NewTester(env.app.View, 1100, 720)

	mustClick(t, tt, "重命名会话")
	if !tt.HasText("给会话起个名字") {
		t.Fatalf("alias dialog not open:\n%s", allText(tt))
	}
	mustClick(t, tt, "会话别名")
	tt.Type("家人群")
	mustClick(t, tt, "保存")
	if !tt.HasText("家人群") || !strings.Contains(allText(tt), "家人群") {
		t.Fatalf("alias not shown after save:\n%s", allText(tt))
	}
	if _, err := os.Stat(env.app.aliasPath); err != nil {
		t.Fatalf("aliases.json not written: %v", err)
	}
	// 重新创建应用（同一数据目录）应能读回别名
	a2 := NewWithSnapshot(env.root, env.snap, env.qdir)
	if got := a2.aliasSignal(accountHashForRoot(env.root), "aaaa1111bbbb2222").Peek(); got != "家人群" {
		t.Fatalf("alias after reload = %q", got)
	}
	// 清除别名
	mustClick(t, tt, "重命名会话")
	mustClick(t, tt, "清除别名")
	if strings.Contains(allText(tt), "家人群") {
		t.Fatalf("alias still shown after clear:\n%s", allText(tt))
	}
	if got := env.app.aliasSignal(accountHashForRoot(env.root), "aaaa1111bbbb2222").Peek(); got != "" {
		t.Fatalf("alias signal after clear = %q", got)
	}
}

func TestFileFiltersSelectAllAndTreemap(t *testing.T) {
	env := newTestEnv(t)
	tt := ui.NewTester(env.app.View, 1100, 720)

	// 按类型筛选：打开筛选弹出层选择视频，再关闭弹出层
	mustClick(t, tt, "筛选")
	mustClick(t, tt, "视频")
	mustClick(t, tt, "筛选")
	txt := allText(tt)
	if !strings.Contains(txt, "347_1796819165_raw.mp4") || strings.Contains(txt, "doc.pdf") {
		t.Fatalf("type filter failed:\n%s", txt)
	}
	if !strings.Contains(txt, "移除筛选 视频") {
		t.Fatalf("active filter chip missing:\n%s", txt)
	}
	mustClick(t, tt, "全选筛选结果")
	if v := env.app.Sel.Peek(); v == nil || v.Count != 1 || v.Logical != 800 {
		t.Fatalf("select filtered = %+v", v)
	}
	mustClick(t, tt, "清空已选")
	if v := env.app.Sel.Peek(); v == nil || v.Count != 0 {
		t.Fatalf("clear selection = %+v", v)
	}
	// 点击条件芯片移除筛选
	mustClick(t, tt, "移除筛选 视频")
	if !strings.Contains(allText(tt), "doc.pdf") {
		t.Fatalf("removing filter chip should restore files")
	}
	// 按文件名筛选
	mustClick(t, tt, "筛选文件名")
	tt.Type("doc")
	txt = allText(tt)
	if !strings.Contains(txt, "doc.pdf") || strings.Contains(txt, "347_1796819165_raw.mp4") {
		t.Fatalf("name filter failed:\n%s", txt)
	}
	mustClick(t, tt, "全选筛选结果")
	if v := env.app.Sel.Peek(); v == nil || v.Count != 1 || v.Logical != 300 {
		t.Fatalf("select name filter = %+v", v)
	}
	// 筛选在方块文件级同样生效
	mustClick(t, tt, "方块")
	mustClick(t, tt, "会话方块 aaaa1111bbbb2222")
	txt = allText(tt)
	if !strings.Contains(txt, "doc.pdf") || strings.Contains(txt, "347_1796819165_raw.mp4") {
		t.Fatalf("treemap filter failed:\n%s", txt)
	}
}

func TestStartupLoadsCacheWithoutScanning(t *testing.T) {
	base := t.TempDir()
	acct := filepath.Join(base, "acct")
	mt := filepath.Join(acct, "Message", "MessageTemp")
	writeTestFile(t, filepath.Join(mt, "sess1", "File", "cached.pdf"), 256)
	root := wx.Root{AccountDir: acct, MessageTemp: mt, AccountHash: "acct"}
	snap, err := index.Scan(context.Background(), root, nil)
	if err != nil {
		t.Fatal(err)
	}
	dataDir := filepath.Join(t.TempDir(), "data")
	if err := index.SaveCache(filepath.Join(dataDir, "cache"), snap); err != nil {
		t.Fatal(err)
	}
	a := newAppWithDataDir([]wx.Root{root}, dataDir)
	if a.Status.Peek() != int(StatusReady) || a.Snap.Peek() == nil {
		t.Fatalf("cache should load as Ready: status=%d", a.Status.Peek())
	}
	if _, ok := a.Snap.Peek().FileByID(index.FileID("sess1", "File/cached.pdf")); !ok {
		t.Fatal("cached file missing")
	}
	tt := ui.NewTester(a.View, 1100, 720)
	if !tt.HasText("cached.pdf") {
		t.Fatalf("cached snapshot not shown:\n%s", allText(tt))
	}
	if strings.Contains(allText(tt), "开始扫描") {
		t.Fatalf("should show cached data, not start page")
	}
	if strings.Contains(allText(tt), "上次扫描 ") || strings.Contains(allText(tt), "去重后 ") {
		t.Fatalf("secondary summary should be hidden until hover:\n%s", allText(tt))
	}
	if err := tt.Hover("总占用"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(700 * time.Millisecond)
	if !strings.Contains(allText(tt), "上次扫描 ") || !strings.Contains(allText(tt), "去重后 ") {
		t.Fatalf("cache details missing from tooltip:\n%s", allText(tt))
	}
	if strings.Contains(allText(tt), "数据较旧") {
		t.Fatalf("fresh cache should not show stale hint:\n%s", allText(tt))
	}
}
