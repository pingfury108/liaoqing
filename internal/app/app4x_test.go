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

func TestWeChat4xNoKeyUI(t *testing.T) {
	base := t.TempDir()
	acct := filepath.Join(base, "xwechat_files", "wxid_4x_ui")
	writeTestFile(t, filepath.Join(acct, "db_storage", "message", "message_0.db"), 400)
	writeTestFile(t, filepath.Join(acct, "msg", "attach", "abcdef0123456789", "2026-12", "Img", "a.dat"), 100)
	writeTestFile(t, filepath.Join(acct, "msg", "attach", "abcdef0123456789", "2026-12", "Img", "a_t.dat"), 10)
	writeTestFile(t, filepath.Join(acct, "msg", "video", "2026-12", "v.mp4"), 200)
	writeTestFile(t, filepath.Join(acct, "msg", "file", "2026-12", "doc.pdf"), 50)
	writeTestFile(t, filepath.Join(acct, "cache", "c.bin"), 30)
	root, err := wx.Validate(acct)
	if err != nil {
		t.Fatal(err)
	}
	if root.Layout != wx.Layout4x {
		t.Fatalf("layout = %v", root.Layout)
	}
	snap, err := index.Scan(context.Background(), root, nil)
	if err != nil {
		t.Fatal(err)
	}
	a := NewWithSnapshot(root, snap, t.TempDir())
	a.SyncOps = true
	var opened []string
	a.openFn = func(p string) error { opened = append(opened, p); return nil }
	tt := ui.NewTester(a.View, 1100, 720)

	txt := allText(tt)
	for _, want := range []string{"未归属视频", "未归属文件", "缓存与临时"} {
		if !strings.Contains(txt, want) {
			t.Fatalf("4x main UI missing %q:\n%s", want, txt)
		}
	}
	if strings.Contains(txt, "无密钥文件分析模式") || strings.Contains(txt, "受保护目录") {
		t.Fatalf("4x mode/protected info should be tucked into tooltip:\n%s", txt)
	}
	if err := tt.Hover("总占用"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(700 * time.Millisecond)
	tip := allText(tt)
	for _, want := range []string{"微信 4.x · 无密钥文件分析模式", "受保护目录 400 B", "去重后 "} {
		if !strings.Contains(tip, want) {
			t.Fatalf("4x tooltip missing %q:\n%s", want, tip)
		}
	}
	// 进入未归属视频伪会话
	mustClick(t, tt, "未归属视频")
	if !strings.Contains(allText(tt), "v.mp4") {
		t.Fatalf("unassigned video list missing v.mp4:\n%s", allText(tt))
	}
	mustClick(t, tt, "选择 v.mp4")
	if v := a.Sel.Peek(); v == nil || v.Count != 1 || v.Logical != 200 {
		t.Fatalf("4x selection = %+v", v)
	}
	// 清理确认弹窗包含 4.x 无密钥说明并可成功移入隔离区
	mustClick(t, tt, "清理…")
	if !strings.Contains(allText(tt), "4.x 无密钥模式") {
		t.Fatalf("cleanup dialog missing 4x notice:\n%s", allText(tt))
	}
	mustClick(t, tt, "移入隔离区")
	if len(a.Batches.Peek()) != 1 {
		t.Fatalf("batches = %+v", a.Batches.Peek())
	}
	vpath := filepath.Join(acct, "msg", "video", "2026-12", "v.mp4")
	if _, err := os.Stat(vpath); !os.IsNotExist(err) {
		t.Fatalf("v.mp4 should be moved")
	}
	// 受保护 db_storage 未受影响
	if _, err := os.Stat(filepath.Join(acct, "db_storage", "message", "message_0.db")); err != nil {
		t.Fatalf("db_storage must be untouched: %v", err)
	}
	// 图片 attach 会话：.dat 不调用系统打开，提示加密格式
	mustClick(t, tt, "abcdef01")
	mustClick(t, tt, "预览 a.dat")
	if len(opened) != 0 {
		t.Fatalf("4x .dat preview should not call system open: %v", opened)
	}
	if !tt.HasText("无法预览") || !strings.Contains(allText(tt), "加密格式") {
		t.Fatalf("4x .dat preview guard missing:\n%s", allText(tt))
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
}
