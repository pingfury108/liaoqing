package quarantine

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/pingfury108/liaoqing/internal/index"
	"github.com/pingfury108/liaoqing/internal/wx"
)

func setup(t *testing.T) (*Manager, wx.Root, *index.Snapshot) {
	t.Helper()
	acct := filepath.Join(t.TempDir(), "acct")
	mt := filepath.Join(acct, "Message", "MessageTemp")
	if err := os.MkdirAll(mt, 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(rel, content string) {
		p := filepath.Join(mt, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("s1/Video/a_raw.mp4", "video-content-123")
	write("s1/File/report.pdf", "report-content")
	root := wx.Root{AccountDir: acct, MessageTemp: mt, AccountHash: "acct"}
	snap, err := index.Scan(context.Background(), root, nil)
	if err != nil {
		t.Fatal(err)
	}
	m := New(filepath.Join(t.TempDir(), "quarantine"), func() bool { return false })
	return m, root, snap
}

func filesOf(t *testing.T, snap *index.Snapshot, session string) []index.File {
	t.Helper()
	var out []index.File
	for _, f := range snap.Files {
		if f.Session == session {
			out = append(out, f)
		}
	}
	return out
}

func TestMoveRestorePreservesContentAndIdentity(t *testing.T) {
	m, root, snap := setup(t)
	files := filesOf(t, snap, "s1")
	res, err := m.Move(context.Background(), root, files)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Result.Succeeded) != 2 || len(res.Result.Failed) != 0 {
		t.Fatalf("move result = %+v", res.Result)
	}
	if res.Batch.ID == "" || len(res.Batch.Items) != 2 {
		t.Fatalf("batch = %+v", res.Batch)
	}
	for _, f := range files {
		if _, err := os.Lstat(filepath.Join(root.MessageTemp, f.Session, filepath.FromSlash(f.Rel))); !os.IsNotExist(err) {
			t.Errorf("source still exists: %s", f.Rel)
		}
	}
	// 隔离区清单
	batches, err := m.List()
	if err != nil || len(batches) != 1 || len(batches[0].Items) != 2 {
		t.Fatalf("list = %+v, err=%v", batches, err)
	}
	// 还原
	rr, err := m.Restore(context.Background(), res.Batch.ID, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(rr.Succeeded) != 2 || len(rr.Failed) != 0 {
		t.Fatalf("restore result = %+v", rr)
	}
	for _, f := range files {
		p := filepath.Join(root.MessageTemp, f.Session, filepath.FromSlash(f.Rel))
		st, err := os.Lstat(p)
		if err != nil {
			t.Fatalf("restored file missing: %v", err)
		}
		if st.Size() != f.Size || st.ModTime().UnixNano() != f.ModTime {
			t.Errorf("restored metadata differs for %s", f.Rel)
		}
	}
	// 还原后隔离区为空
	batches, _ = m.List()
	if len(batches) != 0 {
		t.Errorf("quarantine should be empty after restore: %+v", batches)
	}
	// 内容核对
	data, _ := os.ReadFile(filepath.Join(root.MessageTemp, "s1", "Video", "a_raw.mp4"))
	if string(data) != "video-content-123" {
		t.Errorf("content changed: %q", data)
	}
}

func TestPurgeDeletesFromQuarantine(t *testing.T) {
	m, root, snap := setup(t)
	files := filesOf(t, snap, "s1")
	moved, err := m.Move(context.Background(), root, files)
	if err != nil {
		t.Fatal(err)
	}
	pr, err := m.Purge(context.Background(), moved.Batch.ID, nil)
	if err != nil || len(pr.Succeeded) != 2 {
		t.Fatalf("purge = %+v, err=%v", pr, err)
	}
	batches, _ := m.List()
	if len(batches) != 0 {
		t.Errorf("batches after purge = %+v", batches)
	}
	if _, err := os.Stat(filepath.Join(root.MessageTemp, "s1", "Video", "a_raw.mp4")); !os.IsNotExist(err) {
		t.Errorf("original should remain gone")
	}
	if _, err := os.Stat(m.dataDir(moved.Batch.ID)); !os.IsNotExist(err) {
		t.Errorf("batch dir should be removed after purge")
	}
}

func TestPreflightBlocksStaleAndSymlink(t *testing.T) {
	m, root, snap := setup(t)
	files := filesOf(t, snap, "s1")
	// 文件大小变化
	target := filepath.Join(root.MessageTemp, "s1", "File", "report.pdf")
	if err := os.WriteFile(target, []byte("changed-size"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := m.Move(context.Background(), root, files)
	if err == nil {
		t.Fatal("move should fail preflight")
	}
	if _, statErr := os.Stat(target); statErr != nil {
		t.Fatalf("preflight failure must not move files: %v", statErr)
	}
	// 符号链接
	root2 := wx.Root{AccountDir: root.AccountDir, MessageTemp: filepath.Join(t.TempDir(), "mt"), AccountHash: "acct"}
	if err := os.MkdirAll(filepath.Join(root2.MessageTemp, "s1", "File"), 0o755); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "outside.pdf")
	_ = os.WriteFile(out, []byte("out"), 0o644)
	if err := os.Symlink(out, filepath.Join(root2.MessageTemp, "s1", "File", "link.pdf")); err != nil {
		t.Fatal(err)
	}
	m2 := New(filepath.Join(t.TempDir(), "q"), nil)
	st, err := os.Lstat(filepath.Join(root2.MessageTemp, "s1", "File", "link.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	f := index.File{ID: index.FileID("s1", "File/link.pdf"), Session: "s1", Rel: "File/link.pdf", Name: "link.pdf", Size: st.Size(), ModTime: st.ModTime().UnixNano()}
	_, err = m2.Move(context.Background(), root2, []index.File{f})
	if err == nil {
		t.Fatal("symlink should be rejected")
	}
}

func TestPathEscapeAndWhitelist(t *testing.T) {
	m, root, _ := setup(t)
	cases := []index.File{
		{ID: "x", Session: "s1", Rel: "Video/../../etc/passwd", Name: "passwd"},
		{ID: "y", Session: "../s2", Rel: "Video/a.mp4", Name: "a.mp4"},
		{ID: "z", Session: "s1", Rel: "Video/a.mp4", Name: "../evil"},
		{ID: "w", Session: "s1", Rel: "Contact/a.jpg", Name: "a.jpg"},
		{ID: "v", Session: "s1", Rel: "Authorization/key.dat", Name: "key.dat"},
	}
	for _, f := range cases {
		_, err := m.Move(context.Background(), root, []index.File{f})
		if err == nil {
			t.Errorf("move(%+v) should fail", f)
		}
	}
}

func TestMoveRestoreWhileWeChatRunningAllowed(t *testing.T) {
	m, root, snap := setup(t)
	files := filesOf(t, snap, "s1")
	m.Running = func() bool { return true }
	// 清理不再强制要求退出微信，由上层 UI 提示并让用户选择。
	moved, err := m.Move(context.Background(), root, files)
	if err != nil {
		t.Fatalf("move while running should be allowed: %v", err)
	}
	if len(moved.Result.Succeeded) != len(files) {
		t.Fatalf("moved = %+v", moved.Result)
	}
	if _, err := m.Restore(context.Background(), moved.Batch.ID, nil); err != nil {
		t.Fatalf("restore while running should be allowed: %v", err)
	}
	// 隔离区永久删除同样不受微信运行影响
	moved, err = m.Move(context.Background(), root, files)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.Purge(context.Background(), moved.Batch.ID, nil); err != nil {
		t.Errorf("purge while running: %v", err)
	}
}

func TestRestoreConflictKeepsQuarantine(t *testing.T) {
	m, root, snap := setup(t)
	files := filesOf(t, snap, "s1")
	moved, err := m.Move(context.Background(), root, files)
	if err != nil {
		t.Fatal(err)
	}
	// 微信重新生成同名文件
	p := filepath.Join(root.MessageTemp, "s1", "File", "report.pdf")
	if err := os.WriteFile(p, []byte("new-file"), 0o644); err != nil {
		t.Fatal(err)
	}
	rr, err := m.Restore(context.Background(), moved.Batch.ID, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(rr.Failed) != 1 || len(rr.Succeeded) != 1 {
		t.Fatalf("restore result = %+v", rr)
	}
	if data, _ := os.ReadFile(p); string(data) != "new-file" {
		t.Errorf("existing file overwritten: %q", data)
	}
	batches, _ := m.List()
	if len(batches) != 1 || len(batches[0].Items) != 1 {
		t.Fatalf("conflict item should stay in quarantine: %+v", batches)
	}
}

func TestCrashRecovery(t *testing.T) {
	m, root, snap := setup(t)
	files := filesOf(t, snap, "s1")
	// 手工制造崩溃现场：manifest 停在 preparing，item1 已移入隔离区，item2 仍在原处。
	id := "20261215-190000-test"
	if err := os.MkdirAll(m.dataDir(id), 0o700); err != nil {
		t.Fatal(err)
	}
	it1 := Item{ID: files[0].ID, Session: files[0].Session, Category: files[0].Category, Dir: files[0].Dir, Rel: files[0].Rel, Name: files[0].Name, Size: files[0].Size, ModTime: files[0].ModTime, Dev: files[0].Dev, Ino: files[0].Ino, Nlink: files[0].Nlink, State: StatePending}
	it2 := Item{ID: files[1].ID, Session: files[1].Session, Category: files[1].Category, Dir: files[1].Dir, Rel: files[1].Rel, Name: files[1].Name, Size: files[1].Size, ModTime: files[1].ModTime, Dev: files[1].Dev, Ino: files[1].Ino, Nlink: files[1].Nlink, State: StatePending}
	man := &Manifest{Version: ManifestVersion, BatchID: id, Account: accountRefOf(root), State: "preparing", Items: []Item{it1, it2}}
	if err := writeManifest(m.manifestPath(id), man); err != nil {
		t.Fatal(err)
	}
	if err := appendJournal(m.journalPath(id), journalEntry{Op: "intent", Items: []string{it1.ID, it2.ID}}); err != nil {
		t.Fatal(err)
	}
	dst, err := m.dstPath(id, it1.Session, it1.Rel)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(root.MessageTemp, it1.Session, filepath.FromSlash(it1.Rel)), dst); err != nil {
		t.Fatal(err)
	}

	probs, err := m.Recover()
	if err != nil {
		t.Fatal(err)
	}
	if len(probs) != 1 {
		t.Fatalf("problems = %+v, want 1 (the unmoved file)", probs)
	}
	man2, err := readManifest(m.manifestPath(id))
	if err != nil {
		t.Fatal(err)
	}
	if man2.Items[0].State != StateMoved || man2.Items[1].State != StateFailed {
		t.Fatalf("recovered states = %s, %s", man2.Items[0].State, man2.Items[1].State)
	}
	batches, err := m.List()
	if err != nil || len(batches) != 1 || len(batches[0].Items) != 1 {
		t.Fatalf("batches = %+v, err=%v", batches, err)
	}
	// 未移动的文件应仍在原处
	if _, err := os.Stat(filepath.Join(root.MessageTemp, files[1].Session, filepath.FromSlash(files[1].Rel))); err != nil {
		t.Errorf("unmoved file missing: %v", err)
	}
}
