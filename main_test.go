package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/pingfury108/liaoqing/internal/app"
	"github.com/pingfury108/liaoqing/internal/index"
	"github.com/pingfury108/liaoqing/internal/wx"
)

// 主窗口视图能在无窗口环境下挂载并展示品牌与空会话。
func TestMainView(t *testing.T) {
	root := wx.Root{AccountDir: "/tmp/acct", MessageTemp: "/tmp/mt", AccountHash: "acct"}
	snap := index.Rebuild(root, []index.File{{
		ID: index.FileID("sess", "File/a.pdf"), Session: "sess",
		Category: wx.CatFile, Dir: "File", Rel: "File/a.pdf", Name: "a.pdf",
		Size: 1024, ModTime: time.Now().UnixNano(), Group: -1,
	}}, nil, time.Now(), nil)
	a := app.NewWithSnapshot(root, snap, t.TempDir())
	tt := ui.NewTester(a.View, 1100, 720)
	for _, want := range []string{"聊轻", "会话列表", "a.pdf"} {
		if !tt.HasText(want) {
			t.Errorf("main view missing %q; texts: %v", want, tt.Texts())
		}
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
}
