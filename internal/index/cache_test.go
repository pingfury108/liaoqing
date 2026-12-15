package index

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCacheRoundTrip(t *testing.T) {
	fx := newFixture(t)
	raw := filepath.Join(fx.mt, "s1", "Video", "347_1796819165_raw.mp4")
	writeFile(t, raw, 1234)
	writeFile(t, filepath.Join(fx.mt, "s1", "File", "a.pdf"), 500)
	if err := os.MkdirAll(filepath.Join(fx.mt, "s2", "Video"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(raw, filepath.Join(fx.mt, "s2", "Video", "shared.mp4")); err != nil {
		t.Fatal(err)
	}
	snap, err := Scan(t.Context(), fx.root, nil)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "cache")
	if err := SaveCache(dir, snap); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(CachePath(dir, fx.root))
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("cache mode = %o, want 600", perm)
	}
	got, ok := LoadCache(dir, fx.root)
	if !ok {
		t.Fatal("LoadCache failed")
	}
	if got.LogicalBytes != snap.LogicalBytes || got.DedupBytes != snap.DedupBytes || len(got.Files) != len(snap.Files) || len(got.Sessions) != len(snap.Sessions) {
		t.Fatalf("loaded snapshot differs: %+v vs %+v", got, snap)
	}
	if _, ok := got.FileByID(FileID("s1", filepath.FromSlash("Video/347_1796819165_raw.mp4"))); !ok {
		t.Error("index map not rebuilt")
	}
	// 选择汇总在缓存结果上同样可用
	sum := snap.Summarize(map[string]bool{FileID("s1", filepath.FromSlash("Video/347_1796819165_raw.mp4")): true})
	if sum.ReleasableBytes != 0 || len(sum.IncompleteGroups) != 1 {
		t.Errorf("selection summary after reload = %+v", sum)
	}
}

func TestLoadCacheRejectsCorruptAndWrongRoot(t *testing.T) {
	fx := newFixture(t)
	writeFile(t, filepath.Join(fx.mt, "s1", "File", "a.pdf"), 10)
	snap, err := Scan(t.Context(), fx.root, nil)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := SaveCache(dir, snap); err != nil {
		t.Fatal(err)
	}
	if _, ok := LoadCache(dir, fx.root); !ok {
		t.Fatal("valid cache not loaded")
	}
	// 损坏文件
	if err := os.WriteFile(CachePath(dir, fx.root), []byte("not gob"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, ok := LoadCache(dir, fx.root); ok {
		t.Error("corrupt cache should be rejected")
	}
	// 另一账号路径
	if err := SaveCache(dir, snap); err != nil {
		t.Fatal(err)
	}
	other := fx.root
	other.AccountDir = fx.account + "-other"
	if _, ok := LoadCache(dir, other); ok {
		t.Error("cache for another account should not load")
	}
}
