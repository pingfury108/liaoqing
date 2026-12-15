// 聊轻（LiaoQing）：给电脑版微信的聊天存储做一次体检。
//
//	go tool mygo dev    # 开发运行
//	go tool mygo build  # 打包
package main

import (
	"errors"
	"log"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
	"github.com/egoist/mygo/ui"
	"github.com/pingfury108/liaoqing/internal/app"
	"github.com/pingfury108/liaoqing/internal/wx"
)

// newApp 定位所有微信账号并创建应用状态。找不到数据或版本不支持时，
// 窗口仍会打开并显示对应的状态页。
func newApp() *app.App {
	roots, err := wx.DiscoverAccounts()
	if err == nil && len(roots) > 0 {
		return app.New(roots)
	}
	if err == nil {
		err = wx.ErrNoData
	}
	a := app.New(nil)
	a.ErrText.Set(err.Error())
	switch {
	case errors.Is(err, wx.ErrNoPermission):
		a.Status.Set(int(app.StatusNoPermission))
	case errors.Is(err, wx.ErrUnsupported):
		a.Status.Set(int(app.StatusUnsupported))
	case errors.Is(err, wx.ErrNoData), errors.Is(err, wx.ErrInvalidRoot):
		a.Status.Set(int(app.StatusNoData))
	default:
		a.Status.Set(int(app.StatusError))
	}
	return a
}

func main() {
	// MyGo 自带更新插件：启动 10 秒后后台检查，之后每天检查一次；
	// 新版本显示更新窗口，下载校验签名并重启安装。开发构建不会检查。
	mygo.Use(updater.Plugin)
	mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{
		{Label: "聊轻", Submenu: []*mygo.MenuItem{
			{Role: mygo.RoleAbout},
			updater.MenuItem(),
			mygo.Separator(),
			{Role: mygo.RoleHide},
			{Role: mygo.RoleHideOthers},
			{Role: mygo.RoleUnhide},
			mygo.Separator(),
			{Role: mygo.RoleQuit},
		}},
		{Role: mygo.RoleEditMenu},
		{Role: mygo.RoleWindowMenu},
	}))
	a := newApp()
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title:     "聊轻",
			Width:     1100,
			Height:    720,
			MinWidth:  860,
			MinHeight: 560,
			// 下次打开回到上次的位置与大小。
			StateKey: "main",
			// 隐藏系统标题栏，保留红绿灯；内容区顶栏成为统一标题栏（可拖拽）。
			TitleBarStyle: mygo.TitleBarHiddenInset,
			// 原生 UI：由 MyGo 自己绘制，不启动 WebView。
			Content: ui.View(a.View),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
