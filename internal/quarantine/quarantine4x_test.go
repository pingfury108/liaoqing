package quarantine

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/pingfury108/liaoqing/internal/index"
	"github.com/pingfury108/liaoqing/internal/wx"
)

func TestQuarantine4xMoveRestoreAndWhitelist(t *testing.T) {
	base := t.TempDir()
	acct := filepath.Join(base, "xwechat_files", "wxid_4x")
	write4x := func(rel, content string) string {
		p := filepath.Join(acct, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	write4x("db_storage/message/message_0.db", "protected-db")
	video := write4x("msg/video/2026-12/v.mp4", "video-data")
	cache := write4x("cache/c.bin", "cache-data")
	write4x("config/a.cfg", "cfg")
	root, err := wx.Validate(acct)
	if err != nil {
		t.Fatal(err)
	}
	snap, err := index.Scan(context.Background(), root, nil)
	if err != nil {
		t.Fatal(err)
	}
	// 只要可清理候选（db_storage/config 不进入快照）
	if len(snap.Files) != 2 {
		t.Fatalf("files = %d, want 2", len(snap.Files))
	}
	m := New(filepath.Join(base, "quarantine"), nil)

	// 白名单外路径拒绝
	bad := index.File{ID: "bad", Session: wx.SessionUnassignedCache, Rel: "db_storage/message/message_0.db", Name: "x"}
	if _, err := m.Move(context.Background(), root, []index.File{bad}); err == nil {
		t.Fatal("db_storage must be rejected")
	}
	escape := index.File{ID: "esc", Session: "s", Rel: "../outside", Name: "x"}
	if _, err := m.Move(context.Background(), root, []index.File{escape}); err == nil {
		t.Fatal("path escape must be rejected")
	}

	moved, err := m.Move(context.Background(), root, snap.Files)
	if err != nil {
		t.Fatal(err)
	}
	if len(moved.Result.Succeeded) != 2 || len(moved.Result.Failed) != 0 {
		t.Fatalf("move result = %+v", moved.Result)
	}
	man, err := readManifest(m.manifestPath(moved.Batch.ID))
	if err != nil {
		t.Fatal(err)
	}
	if man.Layout != "4x" {
		t.Errorf("manifest layout = %q, want 4x", man.Layout)
	}
	for _, p := range []string{video, cache} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Errorf("source still exists: %s", p)
		}
	}
	// 受保护文件未被触碰
	if data, err := os.ReadFile(filepath.Join(acct, "db_storage", "message", "message_0.db")); err != nil || string(data) != "protected-db" {
		t.Errorf("db_storage touched: %v %q", err, data)
	}
	restored, err := m.Restore(context.Background(), moved.Batch.ID, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(restored.Succeeded) != 2 || len(restored.Failed) != 0 {
		t.Fatalf("restore = %+v", restored)
	}
	if data, _ := os.ReadFile(video); string(data) != "video-data" {
		t.Errorf("video content after restore = %q", data)
	}
	if data, _ := os.ReadFile(cache); string(data) != "cache-data" {
		t.Errorf("cache content after restore = %q", data)
	}
}
