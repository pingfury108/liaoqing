package index

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/pingfury108/liaoqing/internal/wx"
)

func writeFile(t *testing.T, path string, size int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	data := make([]byte, size)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

type fixture struct {
	root    wx.Root
	account string
	mt      string
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	account := filepath.Join(t.TempDir(), "acct")
	mt := filepath.Join(account, "Message", "MessageTemp")
	if err := os.MkdirAll(mt, 0o755); err != nil {
		t.Fatal(err)
	}
	return fixture{root: wx.Root{AccountDir: account, MessageTemp: mt, AccountHash: "acct"}, account: account, mt: mt}
}

func TestScanSessionsTypesAndHardlinks(t *testing.T) {
	fx := newFixture(t)
	// s1
	raw := filepath.Join(fx.mt, "s1", "Video", "347_1796819165_raw.mp4")
	writeFile(t, raw, 1000)
	writeFile(t, filepath.Join(fx.mt, "s1", "Image", "421740325949_.pic.jpg"), 200)
	writeFile(t, filepath.Join(fx.mt, "s1", "Image", "421740325949_.pic_thumb.jpg"), 10)
	writeFile(t, filepath.Join(fx.mt, "s1", "File", "report.pdf"), 300)
	writeFile(t, filepath.Join(fx.mt, "s1", "Attach", "migrate.bin"), 5)
	// s2：与 s1 跨会话硬链接同一 inode（1000 字节）
	if err := os.MkdirAll(filepath.Join(fx.mt, "s2", "Video"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(raw, filepath.Join(fx.mt, "s2", "Video", "shared.mp4")); err != nil {
		t.Fatal(err)
	}
	// 外部硬链接：MessageTemp 之外还有一份，扫描到的只有 1 处
	extA := filepath.Join(t.TempDir(), "ext.jpg")
	writeFile(t, extA, 400)
	if err := os.MkdirAll(filepath.Join(fx.mt, "s2", "Image"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(extA, filepath.Join(fx.mt, "s2", "Image", "external.jpg")); err != nil {
		t.Fatal(err)
	}
	// 空会话目录也应出现
	if err := os.MkdirAll(filepath.Join(fx.mt, "s3", "Audio"), 0o755); err != nil {
		t.Fatal(err)
	}

	snap, err := Scan(context.Background(), fx.root, nil)
	if err != nil {
		t.Fatal(err)
	}
	// 文件数：s1 5 个 + s2 2 个 = 7
	if len(snap.Files) != 7 {
		t.Fatalf("files = %d, want 7", len(snap.Files))
	}
	if len(snap.Sessions) != 3 {
		t.Fatalf("sessions = %d, want 3", len(snap.Sessions))
	}
	// 逻辑大小：s1 = 1515，s2 = 1000+400=1400；总 2915
	wantLogical := int64(1515 + 1400)
	if snap.LogicalBytes != wantLogical {
		t.Errorf("logical = %d, want %d", snap.LogicalBytes, wantLogical)
	}
	// 去重后：/raw 1000 + 200 + 10 + 300 + 5 + ext 400 = 1915
	if snap.DedupBytes != 1915 {
		t.Errorf("dedup = %d, want 1915", snap.DedupBytes)
	}
	// 会话排序：s1(1515) > s2(1400) > s3(0)
	if snap.Sessions[0].Session != "s1" || snap.Sessions[1].Session != "s2" || snap.Sessions[2].Session != "s3" {
		t.Errorf("sessions order = %v", []string{snap.Sessions[0].Session, snap.Sessions[1].Session, snap.Sessions[2].Session})
	}
	if snap.Sessions[0].Files != 5 || snap.Sessions[0].ByCategory[wx.CatVideo] != 1000 {
		t.Errorf("s1 stats = %+v", snap.Sessions[0])
	}

	// 标记
	byID := map[string]File{}
	for _, f := range snap.Files {
		byID[f.ID] = f
	}
	rawF := byID[FileID("s1", filepath.FromSlash("Video/347_1796819165_raw.mp4"))]
	if rawF.Flags&wx.FlagRawVideo == 0 {
		t.Error("raw video flag missing")
	}
	if rawF.Flags&wx.FlagShared == 0 || rawF.Flags&wx.FlagExternalLink != 0 {
		t.Errorf("shared internal flags = %d", rawF.Flags)
	}
	thumb := byID[FileID("s1", filepath.FromSlash("Image/421740325949_.pic_thumb.jpg"))]
	if thumb.Flags&wx.FlagThumbnail == 0 {
		t.Error("thumbnail flag missing")
	}
	unknown := byID[FileID("s1", filepath.FromSlash("Attach/migrate.bin"))]
	if unknown.Category != wx.CatOther || unknown.Flags&wx.FlagUnknownCategory == 0 || unknown.Dir != "Attach" {
		t.Errorf("unknown category file = %+v", unknown)
	}
	ext := byID[FileID("s2", filepath.FromSlash("Image/external.jpg"))]
	if ext.Group < 0 || ext.Flags&wx.FlagExternalLink == 0 {
		t.Errorf("external link flags = %+v", ext)
	}
	if !snap.Groups[ext.Group].External {
		t.Error("external group should be marked External")
	}

	// 会话选择口径
	sharedS1 := rawF.ID
	sharedS2 := FileID("s2", filepath.FromSlash("Video/shared.mp4"))
	sel := map[string]bool{sharedS1: true}
	sum := snap.Summarize(sel)
	if sum.Count != 1 || sum.LogicalBytes != 1000 || sum.ReleasableBytes != 0 || len(sum.IncompleteGroups) != 1 {
		t.Errorf("single link selection = %+v", sum)
	}
	sel[sharedS2] = true
	sum = snap.Summarize(sel)
	if sum.Count != 2 || sum.LogicalBytes != 2000 || sum.ReleasableBytes != 1000 || len(sum.IncompleteGroups) != 0 {
		t.Errorf("both links selection = %+v", sum)
	}
	// 外部链接永不释放
	sel = map[string]bool{ext.ID: true}
	sum = snap.Summarize(sel)
	if sum.ReleasableBytes != 0 || sum.ExternalSelected != 1 {
		t.Errorf("external selection = %+v", sum)
	}
	// 普通文件 + 全选硬链接
	sel = map[string]bool{sharedS1: true, sharedS2: true, thumb.ID: true}
	sum = snap.Summarize(sel)
	if sum.ReleasableBytes != 1010 || sum.Count != 3 {
		t.Errorf("mixed selection = %+v", sum)
	}
	added := snap.SelectAllLinks(map[string]bool{sharedS1: true}, sum.IncompleteGroups)
	if len(added) != 0 { // 已经没有未完成组
		t.Errorf("unexpected added: %v", added)
	}
	sel = map[string]bool{sharedS1: true}
	sum = snap.Summarize(sel)
	added = snap.SelectAllLinks(sel, sum.IncompleteGroups)
	if len(added) != 1 || added[0] != sharedS2 {
		t.Errorf("SelectAllLinks added = %v", added)
	}
}

func TestSummarizeNoSelection(t *testing.T) {
	snap := &Snapshot{}
	sum := snap.Summarize(nil)
	if sum.Count != 0 || sum.LogicalBytes != 0 || sum.ReleasableBytes != 0 {
		t.Fatalf("empty summary = %+v", sum)
	}
}

func TestScanSymlinkIssue(t *testing.T) {
	fx := newFixture(t)
	out := filepath.Join(t.TempDir(), "secret.txt")
	writeFile(t, out, 9)
	writeFile(t, filepath.Join(fx.mt, "s1", "File", "real.pdf"), 12)
	if err := os.Symlink(out, filepath.Join(fx.mt, "s1", "File", "link.pdf")); err != nil {
		t.Fatal(err)
	}
	snap, err := Scan(context.Background(), fx.root, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Files) != 1 {
		t.Fatalf("symlink should not be scanned as file, files = %d", len(snap.Files))
	}
	if len(snap.Issues) != 1 {
		t.Fatalf("issues = %+v, want 1", snap.Issues)
	}
}

func TestScanCancel(t *testing.T) {
	fx := newFixture(t)
	writeFile(t, filepath.Join(fx.mt, "s1", "File", "a.pdf"), 1)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Scan(ctx, fx.root, nil); err != context.Canceled {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
}
