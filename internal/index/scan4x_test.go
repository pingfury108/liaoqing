package index

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/pingfury108/liaoqing/internal/wx"
)

func TestScan4xNoKey(t *testing.T) {
	acct := filepath.Join(t.TempDir(), "xwechat_files", "wxid_4x_test")
	writeFile(t, filepath.Join(acct, "db_storage", "message", "message_0.db"), 600)
	writeFile(t, filepath.Join(acct, "config", "a.cfg"), 100)
	writeFile(t, filepath.Join(acct, "msg", "attach", "abcdef0123456789", "2026-12", "Img", "a.dat"), 1000)
	writeFile(t, filepath.Join(acct, "msg", "attach", "abcdef0123456789", "2026-12", "Img", "a_t.dat"), 50)
	writeFile(t, filepath.Join(acct, "msg", "video", "2026-12", "vid.mp4"), 2000)
	writeFile(t, filepath.Join(acct, "msg", "video", "2026-12", "vid_thumb.jpg"), 80)
	writeFile(t, filepath.Join(acct, "msg", "file", "2026-12", "doc.pdf"), 300)
	writeFile(t, filepath.Join(acct, "cache", "c.bin"), 400)
	writeFile(t, filepath.Join(acct, "unknown_dir", "foo.bin"), 70)

	root, err := wx.Validate(acct)
	if err != nil {
		t.Fatal(err)
	}
	if root.Layout != wx.Layout4x {
		t.Fatalf("layout = %v, want 4x", root.Layout)
	}
	snap, err := Scan(context.Background(), root, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Files) != 6 {
		t.Fatalf("files = %d, want 6", len(snap.Files))
	}
	if snap.ProtectedBytes != 770 {
		t.Errorf("protected bytes = %d, want 770", snap.ProtectedBytes)
	}
	if len(snap.Sessions) != 4 {
		t.Fatalf("sessions = %+v", snap.Sessions)
	}
	byID := map[string]File{}
	for _, f := range snap.Files {
		byID[f.ID] = f
	}
	attach := byID[FileID("abcdef0123456789", "msg/attach/abcdef0123456789/2026-12/Img/a.dat")]
	if attach.Category != wx.CatImage || attach.Flags&wx.FlagThumbnail != 0 {
		t.Errorf("attach a.dat = %+v", attach)
	}
	thumb := byID[FileID("abcdef0123456789", "msg/attach/abcdef0123456789/2026-12/Img/a_t.dat")]
	if thumb.Flags&wx.FlagThumbnail == 0 {
		t.Errorf("attach thumb missing FlagThumbnail: %+v", thumb)
	}
	video := byID[FileID(wx.SessionUnassignedVideo, "msg/video/2026-12/vid.mp4")]
	if video.Category != wx.CatVideo {
		t.Errorf("video category = %v", video.Category)
	}
	vthumb := byID[FileID(wx.SessionUnassignedVideo, "msg/video/2026-12/vid_thumb.jpg")]
	if vthumb.Category != wx.CatImage || vthumb.Flags&wx.FlagThumbnail == 0 {
		t.Errorf("video thumb = %+v", vthumb)
	}
	file := byID[FileID(wx.SessionUnassignedFile, "msg/file/2026-12/doc.pdf")]
	if file.Category != wx.CatFile {
		t.Errorf("file category = %v", file.Category)
	}
	cache := byID[FileID(wx.SessionUnassignedCache, "cache/c.bin")]
	if cache.Category != wx.CatOther {
		t.Errorf("cache category = %v", cache.Category)
	}
	if len(snap.Issues) == 0 {
		t.Error("unknown top-level dir should be reported in issues")
	}
	// 逻辑总量 = 候选文件合计 3830
	if snap.LogicalBytes != 3830 {
		t.Errorf("logical = %d, want 3830", snap.LogicalBytes)
	}
	// 4.x 会话统计：视频伪会话最大
	if snap.Sessions[0].Session != wx.SessionUnassignedVideo {
		t.Errorf("top session = %s", snap.Sessions[0].Session)
	}
	sum := snap.Summarize(map[string]bool{video.ID: true})
	if sum.Count != 1 || sum.ReleasableBytes != 2000 {
		t.Errorf("summarize 4x = %+v", sum)
	}
}
