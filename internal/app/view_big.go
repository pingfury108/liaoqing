package app

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/pingfury108/liaoqing/internal/index"
	"github.com/pingfury108/liaoqing/internal/treemap"
	"github.com/pingfury108/liaoqing/internal/wx"
)

// bigFilesMemo 返回跨会话的大文件列表（按大小降序）。
func (a *App) bigFilesMemo() *ui.Memo[[]index.File] {
	return ui.NewMemoFunc(func() []index.File {
		snap := a.Snap.Get()
		if snap == nil {
			return nil
		}
		kind := a.BigKind.Get()
		out := make([]index.File, 0, 256)
		for _, f := range snap.Files {
			if f.Size <= 0 {
				continue
			}
			switch kind {
			case 1:
				if f.Flags&wx.FlagRawVideo == 0 {
					continue
				}
			case 2:
				if f.Flags&wx.FlagThumbnail == 0 {
					continue
				}
			}
			out = append(out, f)
		}
		a.sortFiles(out, 0)
		return out
	}, nil)
}

// bigFilesPage 是跨会话的大文件 / 原始视频 / 缩略图入口。
func (a *App) bigFilesPage() {
	files := a.bigFilesMemo()
	ui.Row().Style(toolbarRowStyle).Children(func() {
		ui.Text("跨会话大文件").Style(s.Of(s.FontSize(13), s.FontWeight(s.Semibold)))
		ui.Segmented(a.BigKind, "全部", "原始视频", "缩略图").Label("大文件类型")
		ui.Text(func() string {
			return fmt.Sprintf("按大小排序 · 共 %d 项", len(files.Get()))
		}).Style(TinyMuted)
		ui.Spacer()
		ui.Segmented(a.BigMode, "列表", "方块").Label("大文件视图切换")
		ui.Button("← 会话").Label("返回会话").Style(s.Of(s.FontSize(11.5), s.Padding(2, 8), s.Height(26))).
			OnClick(func() { a.Page.Set(0) })
	})
	ui.DynamicOn(a.BigMode.Get, func(mode int) {
		if mode == 1 {
			a.bigFilesTreemap(files)
			return
		}
		a.fileTableHeader()
		ui.List(files, func(f index.File) string { return f.ID }, func(f index.File, r ui.ListRow) {
			a.bigFileRow(f)
		}).RowHeight(42).Label("大文件列表").Style(s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(44, 20), s.Align(s.Center), s.Gap(4))).Children(func() {
				ui.Text("没有符合条件的文件").Style(s.Of(s.FontSize(13), s.FontWeight(s.Semibold)))
				ui.Text("尝试切换上面的类型。").Style(mutedStyle)
			})
		})
	})
}

// bigFilesTreemap 以大文件列表绘制跨会话矩形树图：面积 ∝ 文件大小。
// 只绘制最大的 tmMaxBlocks 个文件；其余文件在底部提示条说明，不参与面积。
func (a *App) bigFilesTreemap(files *ui.Memo[[]index.File]) {
	ui.Dynamic(func() {
		list := files.Get()
		if len(list) == 0 {
			ui.Column().Style(pageStyle).Children(func() {
				ui.Text("没有符合条件的文件").Style(mutedStyle)
			})
			return
		}
		data := list
		if len(data) > tmMaxBlocks {
			data = data[:tmMaxBlocks]
		}
		var restCount int
		var restBytes int64
		if len(list) > tmMaxBlocks {
			for _, f := range list[tmMaxBlocks:] {
				restCount++
				restBytes += f.Size
			}
		}
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Direction(s.Vertical))).Children(func() {
			ui.Box().Style(tmAreaStyle).Children(func() {
				values := make([]float64, 0, len(data))
				for _, f := range data {
					values = append(values, float64(f.Size))
				}
				rects := treemap.Squarify(values, tmW, tmH)
				snap := a.Snap.Get()
				for i, f := range data {
					a.fileBlock(f, snap, rects[i], true)
				}
			})
			if restCount > 0 {
				a.treemapFooter(fmt.Sprintf("仅显示最大的 %d 个文件", len(data)),
					fmt.Sprintf("其余 %d 个文件 · %s", restCount, formatBytes(restBytes)),
					func() { a.BigMode.Set(0) })
			}
		})
	})
}

func (a *App) bigFileRow(f index.File) {
	sig := a.rowSig(f.ID)
	row := ui.Row().Style(fileRow, s.When(sig, rowSelected)).ContextMenu(a.fileContextMenu(f))
	row.Children(func() {
		ui.Checkbox(sig, "").Label("选择 " + f.Name).
			OnChange(func() { a.onCheckboxChange(f.ID) }).
			Style(s.Of(s.Width(22)))
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(1))).Children(func() {
			ui.Text(f.Name).Style(fileName).OnClick(func() { a.toggleFile(f.ID) })
			ui.Text(func() string {
				name := a.aliasSignal(accountHashForRoot(a.Root), f.Session).Get()
				if name == "" {
					name = a.sessionLabel(f.Session)
				}
				return name + " · " + f.Dir + "/"
			}).Style(s.Of(s.Font("monospace"), s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true)))
		})
		a.fileBadgesRow(f, colBadgesW)
		ui.Box().Style(rightCell(colSizeW)).Children(func() {
			ui.Text(formatBytes(f.Size)).Style(cellSize)
		})
		ui.Box().Style(rightCell(colTimeW)).Children(func() {
			ui.Text(formatTime(f.ModTime)).Style(cellTime)
		})
		ui.Box().Style(rightCell(colOpenW)).Children(func() {
			ui.Button("预览").Label("预览 " + f.Name).Tooltip("用系统默认应用打开").
				Style(s.Of(s.FontSize(11.5), s.Padding(2, 8), s.Height(24))).
				OnClick(func() { a.openFile(f) })
		})
	})
}
