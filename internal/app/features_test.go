package app

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/pingfury108/liaoqing/internal/index"
	"github.com/pingfury108/liaoqing/internal/wx"
)

func TestChooseAccountDirectory(t *testing.T) {
	env := newTestEnv(t)
	env.app.SyncOps = true
	base := t.TempDir()
	acct := filepath.Join(base, "acct2")
	mt := filepath.Join(acct, "Message", "MessageTemp")
	writeTestFile(t, filepath.Join(mt, "sessX", "File", "manual.txt"), 100)
	env.app.pickDirFn = func() (string, error) { return acct, nil }
	tt := ui.NewTester(env.app.View, 1100, 720)

	mustClick(t, tt, "切换账号")
	mustClick(t, tt, "选择其他微信目录")
	txt := allText(tt)
	if !strings.Contains(txt, "开始体检") || !strings.Contains(txt, "acct2") {
		t.Fatalf("manual account not activated:\n%s", txt)
	}
	if env.app.Status.Peek() != int(StatusIdle) {
		t.Fatalf("manual account should not auto scan, status=%d", env.app.Status.Peek())
	}
	if len(env.app.accountList()) != 2 {
		t.Fatalf("accounts = %d, want 2", len(env.app.accountList()))
	}
	// 无效目录给出原因
	env.app.pickDirFn = func() (string, error) { return t.TempDir(), nil }
	mustClick(t, tt, "切换账号")
	mustClick(t, tt, "选择其他微信目录")
	if !tt.HasText("不是有效的微信数据目录") {
		t.Fatalf("invalid dir should show result dialog:\n%s", allText(tt))
	}
}

func TestBigFilesPage(t *testing.T) {
	env := newTestEnv(t)
	tt := ui.NewTester(env.app.View, 1100, 720)
	mustClick(t, tt, "大文件")
	txt := allText(tt)
	for _, want := range []string{"跨会话大文件", "347_1796819165_raw.mp4", "doc.pdf"} {
		if !strings.Contains(txt, want) {
			t.Fatalf("big files page missing %q:\n%s", want, txt)
		}
	}
	// 大文件页的方块模式
	mustClick(t, tt, "方块")
	txt = allText(tt)
	for _, want := range []string{"文件方块 347_1796819165_raw.mp4", "文件方块 doc.pdf"} {
		if !strings.Contains(txt, want) {
			t.Fatalf("big files treemap missing %q:\n%s", want, txt)
		}
	}
	mustClick(t, tt, "选择 347_1796819165_raw.mp4")
	if v := env.app.Sel.Peek(); v == nil || v.Count != 1 || v.Logical != 800 {
		t.Fatalf("big files treemap selection = %+v", v)
	}
	mustClick(t, tt, "清空已选")
	if v := env.app.Sel.Peek(); v == nil || v.Count != 0 {
		t.Fatalf("clear big files selection = %+v", v)
	}
	mustClick(t, tt, "原始视频")
	txt = allText(tt)
	if !strings.Contains(txt, "347_1796819165_raw.mp4") || strings.Contains(txt, "doc.pdf") {
		t.Fatalf("big files raw filter failed:\n%s", txt)
	}
	// 切回列表模式
	mustClick(t, tt, "列表")
	if !tt.HasText("347_1796819165_raw.mp4") {
		t.Fatalf("big files list mode missing raw file")
	}
	mustClick(t, tt, "选择 347_1796819165_raw.mp4")
	if v := env.app.Sel.Peek(); v == nil || v.Count != 1 || v.Logical != 800 {
		t.Fatalf("big files selection = %+v", v)
	}
	mustClick(t, tt, "返回会话")
	if !strings.Contains(allText(tt), "文件列表") {
		t.Fatalf("back to session failed:\n%s", allText(tt))
	}
}

func TestFileContextMenu(t *testing.T) {
	env := newTestEnv(t)
	var opened []string
	env.app.openFn = func(p string) error {
		opened = append(opened, p)
		return nil
	}
	tt := ui.NewTester(env.app.View, 1100, 720)

	if err := tt.RightClick("doc.pdf"); err != nil {
		t.Fatalf("right click: %v", err)
	}
	if err := tt.ChooseMenuItem("用默认应用预览"); err != nil {
		t.Fatalf("choose preview: %v (menu=%v)", err, tt.Menu())
	}
	if len(opened) != 1 || !strings.HasSuffix(opened[0], filepath.Join("aaaa1111bbbb2222", "File", "doc.pdf")) {
		t.Fatalf("opened = %v", opened)
	}
	if err := tt.RightClick("doc.pdf"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("复制会话标识"); err != nil {
		t.Fatalf("choose copy: %v (menu=%v)", err, tt.Menu())
	}
	if got := tt.Clipboard(); got != "aaaa1111bbbb2222" {
		t.Fatalf("clipboard = %q", got)
	}
}

func TestTreemapImageThumbnail(t *testing.T) {
	base := t.TempDir()
	acct := filepath.Join(base, "acct")
	mt := filepath.Join(acct, "Message", "MessageTemp")
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			img.Set(x, y, color.RGBA{R: 200, G: 120, B: 40, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	photo := filepath.Join(mt, "sess", "Image", "photo.png")
	if err := os.MkdirAll(filepath.Dir(photo), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(photo, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	root := wx.Root{AccountDir: acct, MessageTemp: mt, AccountHash: "acct"}
	snap, err := index.Scan(context.Background(), root, nil)
	if err != nil {
		t.Fatal(err)
	}
	a := NewWithSnapshot(root, snap, t.TempDir())
	tt := ui.NewTester(a.View, 1100, 720)
	mustClick(t, tt, "方块")
	mustClick(t, tt, "会话方块 sess")
	f := snap.Files[0]
	sig := a.thumbSignal(f)
	for i := 0; i < 20000 && sig.Peek() == nil; i++ {
		tt.Frame()
		runtime.Gosched()
	}
	if sig.Peek() == nil {
		t.Fatal("image thumbnail not loaded")
	}
	if w, h := sig.Peek().Size(); w > 160 || h > 160 {
		t.Errorf("thumbnail too large: %dx%d", w, h)
	}
}
