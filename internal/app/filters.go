package app

import (
	"fmt"
	"sort"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/pingfury108/liaoqing/internal/index"
	"github.com/pingfury108/liaoqing/internal/wx"
)

type fileFilterState struct {
	cat       int
	size      int
	timeMode  int
	name      string
	onlyRaw   bool
	onlyThumb bool
}

// readFileFilter 读取筛选信号（在 memo/Dynamic 中调用会被跟踪）。
func (a *App) readFileFilter() fileFilterState {
	return fileFilterState{
		cat:       a.FilterCat.Get(),
		size:      a.FilterSize.Get(),
		timeMode:  a.FilterTime.Get(),
		name:      trimQuery(a.FilterName.Get()),
		onlyRaw:   a.OnlyRaw.Get(),
		onlyThumb: a.OnlyThumb.Get(),
	}
}

func (ff fileFilterState) active() bool {
	return ff.cat != 0 || ff.size != 0 || ff.timeMode != 0 || ff.name != "" || ff.onlyRaw || ff.onlyThumb
}

func (ff fileFilterState) match(f index.File, now time.Time) bool {
	if ff.onlyRaw && f.Flags&wx.FlagRawVideo == 0 {
		return false
	}
	if ff.onlyThumb && f.Flags&wx.FlagThumbnail == 0 {
		return false
	}
	switch ff.cat {
	case 1:
		if f.Category != wx.CatVideo {
			return false
		}
	case 2:
		if f.Category != wx.CatImage {
			return false
		}
	case 3:
		if f.Category != wx.CatFile {
			return false
		}
	case 4:
		if f.Category != wx.CatOpenData {
			return false
		}
	case 5:
		if f.Category != wx.CatAudio {
			return false
		}
	case 6:
		switch f.Category {
		case wx.CatVideo, wx.CatImage, wx.CatFile, wx.CatOpenData, wx.CatAudio:
			return false
		}
	}
	switch ff.size {
	case 1:
		if f.Size < 10<<20 {
			return false
		}
	case 2:
		if f.Size < 100<<20 {
			return false
		}
	case 3:
		if f.Size < 1<<30 {
			return false
		}
	}
	yearAgo := now.Add(-365 * 24 * time.Hour).UnixNano()
	switch ff.timeMode {
	case 1:
		if f.ModTime < now.Add(-30*24*time.Hour).UnixNano() {
			return false
		}
	case 2:
		if f.ModTime < yearAgo {
			return false
		}
	case 3:
		if f.ModTime >= yearAgo {
			return false
		}
	}
	if ff.name != "" {
		if !strings.Contains(strings.ToLower(f.Name), ff.name) &&
			!strings.Contains(strings.ToLower(f.Rel), ff.name) {
			return false
		}
	}
	return true
}

// sessionFilesMemo 返回当前会话经过筛选并按 a.Sort 排序的文件列表。
// 依赖快照、会话、排序与筛选信号，任何一项变化都会重算。
func (a *App) sessionFilesMemo(sid string) *ui.Memo[[]index.File] {
	return ui.NewMemoFunc(func() []index.File {
		snap := a.Snap.Get()
		if snap == nil {
			return nil
		}
		ff := a.readFileFilter()
		now := time.Now()
		out := make([]index.File, 0, 128)
		for _, f := range snap.Files {
			if f.Session != sid {
				continue
			}
			if !ff.match(f, now) {
				continue
			}
			out = append(out, f)
		}
		a.sortFiles(out, a.Sort.Get())
		return out
	}, nil)
}

func (a *App) sortFiles(out []index.File, mode int) {
	switch mode {
	case 0:
		sort.SliceStable(out, func(i, j int) bool {
			if out[i].Size != out[j].Size {
				return out[i].Size > out[j].Size
			}
			return out[i].ID < out[j].ID
		})
	case 1:
		sort.SliceStable(out, func(i, j int) bool {
			if out[i].ModTime != out[j].ModTime {
				return out[i].ModTime > out[j].ModTime
			}
			return out[i].ID < out[j].ID
		})
	default:
		sort.SliceStable(out, func(i, j int) bool {
			x := strings.ToLower(out[i].Name)
			y := strings.ToLower(out[j].Name)
			if x != y {
				return x < y
			}
			return out[i].ID < out[j].ID
		})
	}
}

// selectFiles 把一组文件加入已选集。
func (a *App) selectFiles(files []index.File) {
	added := 0
	for _, f := range files {
		if a.sel[f.ID] {
			continue
		}
		a.sel[f.ID] = true
		a.rowSig(f.ID).Set(true)
		added++
	}
	a.refreshSel()
	if a.CleanupOpen.Peek() {
		a.rebuildCleanup()
	}
	if added > 0 && a.ctx != nil {
		a.ctx.Toast(fmt.Sprintf("已选中 %d 项", added))
	}
}

var (
	filterCatLabels  = []string{"全部", "视频", "图片", "文件", "OpenData", "音频", "其他"}
	filterSizeLabels = []string{"不限大小", "≥10 MB", "≥100 MB", "≥1 GB"}
	filterTimeLabels = []string{"不限时间", "近30天", "近1年", "1年前"}
	toolbarRowStyle  = s.Of(
		s.Direction(s.Horizontal), s.Wrap(true), s.Align(s.Center),
		s.GapX(12), s.GapY(6), s.Padding(8, 20),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border),
	)
	chipRowStyle = s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Wrap(true),
		s.GapX(8), s.GapY(4), s.Padding(4, 20, 8, 20),
	)
)

// activeFilterCount 返回已启用的筛选维度数量（读取信号，可在绑定中调用）。
func (a *App) activeFilterCount() int {
	n := 0
	if a.FilterCat.Get() != 0 {
		n++
	}
	if a.FilterSize.Get() != 0 {
		n++
	}
	if a.FilterTime.Get() != 0 {
		n++
	}
	if strings.TrimSpace(a.FilterName.Get()) != "" {
		n++
	}
	if a.OnlyRaw.Get() {
		n++
	}
	if a.OnlyThumb.Get() {
		n++
	}
	return n
}

func (a *App) resetFilters() {
	a.FilterCat.Set(0)
	a.FilterSize.Set(0)
	a.FilterTime.Set(0)
	a.FilterName.Set("")
	a.OnlyRaw.Set(false)
	a.OnlyThumb.Set(false)
}

// filterPanel 是「筛选」弹出层的内容。
func (a *App) filterPanel(panel ui.Element) {
	panel.Label("文件筛选")
	panel.Style(s.Of(s.Width(430), s.Padding(12), s.Radius(10)))
	label := s.Of(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted))
	section := func(title string, body func()) {
		ui.Column().Style(s.Of(s.Direction(s.Vertical), s.Gap(4))).Children(func() {
			ui.Text(title).Style(label)
			body()
		})
	}
	ui.Column().Style(s.Of(s.Direction(s.Vertical), s.Gap(10))).Children(func() {
		section("类型", func() {
			ui.Segmented(a.FilterCat, filterCatLabels...).Label("类型筛选")
		})
		section("大小", func() {
			ui.Segmented(a.FilterSize, filterSizeLabels...).Label("大小筛选")
		})
		section("时间", func() {
			ui.Segmented(a.FilterTime, filterTimeLabels...).Label("时间筛选")
		})
		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Gap(14))).Children(func() {
			ui.Checkbox(a.OnlyRaw, "只看原始视频")
			ui.Checkbox(a.OnlyThumb, "只看缩略图")
		})
		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween))).Children(func() {
			ui.Text(func() string {
				if n := a.activeFilterCount(); n > 0 {
					return fmt.Sprintf("已启用 %d 个筛选条件", n)
				}
				return "未启用筛选"
			}).Style(TinyMuted)
			ui.Button("清除筛选").Disabled(func() bool { return a.activeFilterCount() == 0 }).OnClick(func() { a.resetFilters() })
		})
	})
}

// filterAnchor 生成「筛选」按钮及其弹出层。
func (a *App) filterAnchor() ui.Element {
	anchor := ui.Button(func() string {
		if n := a.activeFilterCount(); n > 0 {
			return fmt.Sprintf("筛选 · %d", n)
		}
		return "筛选"
	}).Label("筛选").Tooltip("按类型、大小、时间或文件名筛选").
		Style(s.Of(s.FontSize(11.5), s.Padding(2, 10), s.Height(26)))
	anchor.OnClick(func() { a.FilterOpen.Set(!a.FilterOpen.Peek()) })
	ui.Popover(anchor, a.FilterOpen, a.filterPanel)
	return anchor
}

// filterChips 在筛选激活时显示一行可移除的条件芯片。
func (a *App) filterChips(files *ui.Memo[[]index.File]) {
	ui.Dynamic(func() {
		if a.activeFilterCount() == 0 {
			return
		}
		ui.Row().Style(chipRowStyle).Children(func() {
			chip := func(label string, clear func()) {
				ui.Button(label + " ×").Label("移除筛选 " + label).
					Style(s.Of(s.FontSize(11), s.Padding(1, 7), s.Height(22))).OnClick(clear)
			}
			if cat := a.FilterCat.Get(); cat > 0 && cat < len(filterCatLabels) {
				label := filterCatLabels[cat]
				chip(label, func() { a.FilterCat.Set(0) })
			}
			if sz := a.FilterSize.Get(); sz > 0 && sz < len(filterSizeLabels) {
				label := filterSizeLabels[sz]
				chip(label, func() { a.FilterSize.Set(0) })
			}
			if tm := a.FilterTime.Get(); tm > 0 && tm < len(filterTimeLabels) {
				label := filterTimeLabels[tm]
				chip(label, func() { a.FilterTime.Set(0) })
			}
			if q := strings.TrimSpace(a.FilterName.Get()); q != "" {
				label := "文件名：" + q
				chip(label, func() { a.FilterName.Set("") })
			}
			if a.OnlyRaw.Get() {
				chip("只看原始视频", func() { a.OnlyRaw.Set(false) })
			}
			if a.OnlyThumb.Get() {
				chip("只看缩略图", func() { a.OnlyThumb.Set(false) })
			}
			ui.Text(func() string { return fmt.Sprintf("符合 %d 项", len(files.Get())) }).Style(TinyMuted)
		})
	})
}

func (a *App) viewSwitch() {
	ui.Segmented(a.ViewMode, "列表", "方块").Label("视图切换")
}

// fileToolbar 是列表/方块文件级的单行工具栏。
func (a *App) fileToolbar(sid string, files *ui.Memo[[]index.File], listMode bool) {
	label := s.Of(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted))
	ui.Row().Style(toolbarRowStyle).Children(func() {
		if listMode {
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6))).Children(func() {
				ui.Text("排序").Style(label)
				ui.Segmented(a.Sort, "大小", "时间", "名称").Label("文件排序")
			})
		} else {
			ui.Button("← 所有会话").Label("返回所有会话").
				Style(s.Of(s.FontSize(11.5), s.Padding(2, 8), s.Height(26))).
				OnClick(func() { a.TreemapScope.Set(0) })
			ui.Text(func() string {
				sid := a.Session.Get()
				m := a.modelByDir(a.Current.Get())
				if m != nil {
					if n := a.aliasSignal(accountHashForRoot(m.Root), sid).Get(); n != "" {
						return n
					}
				}
				return a.sessionLabel(sid)
			}).Style(TinyMuted)
		}
		ui.Box().Style(s.Of(s.Width(150))).Children(func() {
			ui.TextInput(a.FilterName).Placeholder("筛选文件名…").Label("筛选文件名").Style(s.Width(s.Fill))
		})
		a.filterAnchor()
		ui.Button(func() string {
			return fmt.Sprintf("全选 (%d)", len(files.Get()))
		}).Label("全选筛选结果").
			Disabled(func() bool { return len(files.Get()) == 0 }).
			Style(s.Of(s.FontSize(11.5), s.Padding(2, 8), s.Height(26))).
			OnClick(func() { a.selectFiles(files.Peek()) })
		ui.Spacer()
		a.viewSwitch()
	})
}

// treemapToolbar 是会话级方块视图的顶部工具栏。
func (a *App) treemapToolbar() {
	ui.Row().Style(toolbarRowStyle).Children(func() {
		ui.Text("全部会话 · 按占用大小").Style(TinyMuted)
		ui.Spacer()
		a.viewSwitch()
	})
}
