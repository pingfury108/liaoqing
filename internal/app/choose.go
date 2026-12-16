package app

import (
	"errors"

	"github.com/egoist/mygo"
	"github.com/pingfury108/liaoqing/internal/wx"
)

// defaultPickDir 打开系统目录选择器，选择微信账号目录或 MessageTemp 目录。
func defaultPickDir() (string, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Title:       "选择微信数据目录",
		Message:     "请选择微信账号目录：3.8.x 的账号目录（含 Message/MessageTemp）或 MessageTemp；4.x 的 xwechat_files 下具体账号目录（含 db_storage）",
		ButtonLabel: "选择",
		Directory:   true,
	})
	if err != nil {
		return "", err
	}
	if len(paths) == 0 {
		return "", nil // 用户取消
	}
	return paths[0], nil
}

// chooseAccountDir 让用户手动选择微信目录并加入账号列表。
func (a *App) chooseAccountDir() {
	a.AccountMenuOpen.Set(false)
	pick := a.pickDirFn
	if pick == nil {
		pick = defaultPickDir
	}
	if a.SyncOps {
		path, err := pick()
		a.finishChooseDir(path, err)
		return
	}
	c := a.ctx
	go func() {
		path, err := pick()
		if c != nil {
			c.Post(func() { a.finishChooseDir(path, err) })
		} else {
			a.finishChooseDir(path, err)
		}
	}()
}

func (a *App) finishChooseDir(path string, pickErr error) {
	if pickErr != nil {
		a.showResult("无法选择目录", []string{pickErr.Error()})
		return
	}
	if path == "" {
		return // 用户取消
	}
	root, err := wx.Validate(path)
	if err != nil {
		title := "不是有效的微信数据目录"
		if errors.Is(err, wx.ErrUnsupported) {
			title = "不支持的数据结构"
		}
		a.showResult(title, []string{err.Error()})
		return
	}
	m := a.addAccount(root)
	a.loadCacheFor(m)
	a.Page.Set(0)
	a.TreemapScope.Set(0)
	a.loadModel(m)
	a.refreshRunning()
	// 手动选择的目录同样不自动扫描，停在开始页，由用户点击「开始扫描」。
}
