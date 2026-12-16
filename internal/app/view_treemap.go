package app

import (
	"fmt"
	"sort"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/pingfury108/liaoqing/internal/index"
	"github.com/pingfury108/liaoqing/internal/treemap"
	"github.com/pingfury108/liaoqing/internal/wx"
)

const (
	tmW         = 1000.0
	tmH         = 760.0
	tmMaxBlocks = 120
	tmGap       = 1.6
)

var (
	tmBorderStyle = s.LightDark(s.RGBA(0, 0, 0, 0.08), s.RGBA(255, 255, 255, 0.10))
	tmAreaStyle   = s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Position(s.Relative), s.Overflow(s.Clip))
)

func tmBlockBG(c wx.Category) s.Color {
	switch c {
	case wx.CatVideo:
		return s.LightDark(s.Hex("#E7EEFF"), s.Hex("#21304E"))
	case wx.CatImage:
		return s.LightDark(s.Hex("#E3F7EF"), s.Hex("#1D3A31"))
	case wx.CatFile:
		return s.LightDark(s.Hex("#FBF1DF"), s.Hex("#3A2F1B"))
	case wx.CatOpenData:
		return s.LightDark(s.Hex("#F0EBFD"), s.Hex("#2C2747"))
	case wx.CatAudio:
		return s.LightDark(s.Hex("#FCEAEE"), s.Hex("#3C242A"))
	default:
		return s.LightDark(s.Hex("#EDEFF2"), s.Hex("#2D2F34"))
	}
}

// tmBlockStyle 把 treemap 矩形坐标转换为绝对定位（百分比）样式。
func tmBlockStyle(r treemap.Rect, bg s.Color, extra ...s.Attr) s.Attr {
	x, y := r.X+tmGap, r.Y+tmGap
	w, h := r.W-2*tmGap, r.H-2*tmGap
	if w < 0.8 {
		w = 0.8
	}
	if h < 0.8 {
		h = 0.8
	}
	attrs := []s.Attr{
		s.Position(s.Absolute),
		s.Left(s.Percent(float32(x / tmW * 100))),
		s.Top(s.Percent(float32(y / tmH * 100))),
		s.Width(s.Percent(float32(w / tmW * 100))),
		s.Height(s.Percent(float32(h / tmH * 100))),
		s.Overflow(s.Clip),
		s.Radius(6),
		s.Padding(6),
		s.BorderWidth(1),
		s.BorderColor(tmBorderStyle),
		s.Background(bg),
		s.Hover(s.BorderColor(s.Palette.BorderStrong)),
	}
	attrs = append(attrs, extra...)
	return s.Of(attrs...)
}

func topCategoryKey(st index.SessionStats) wx.Category {
	best := wx.CatOther
	var bestV int64 = -1
	for c := wx.Category(0); c < wx.CatCount; c++ {
		if v := st.ByCategory[c]; v > bestV {
			bestV, best = v, c
		}
	}
	if bestV <= 0 {
		return wx.CatOther
	}
	return best
}

type tmSessionEntry struct {
	st index.SessionStats
}

// sessionTreemapPage 是会话级方块页：顶部工具栏 + 矩形树图。
func (a *App) sessionTreemapPage() {
	a.treemapToolbar()
	a.sessionTreemapView()
}

// sessionTreemapView 显示会话级矩形树图：面积 ∝ 会话占用。
func (a *App) sessionTreemapView() {
	ui.Dynamic(func() {
		snap := a.Snap.Get()
		if snap == nil {
			ui.Column().Style(pageStyle).Children(func() {
				ui.Text("没有可显示的会话").Style(mutedStyle)
			})
			return
		}
		var entries []tmSessionEntry
		var restCount int
		var restBytes int64
		for _, st := range snap.Sessions {
			if st.LogicalBytes <= 0 {
				continue
			}
			if len(entries) < tmMaxBlocks {
				entries = append(entries, tmSessionEntry{st: st})
			} else {
				restCount++
				restBytes += st.LogicalBytes
			}
		}
		if len(entries) == 0 {
			ui.Column().Style(pageStyle).Children(func() {
				ui.Text("没有可显示的会话").Style(mutedStyle)
			})
			return
		}
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Direction(s.Vertical))).Children(func() {
			ui.Box().Style(tmAreaStyle).Children(func() {
				values := make([]float64, 0, len(entries))
				for _, e := range entries {
					values = append(values, float64(e.st.LogicalBytes))
				}
				rects := treemap.Squarify(values, tmW, tmH)
				for i, e := range entries {
					a.sessionBlock(e.st, rects[i])
				}
			})
			if restCount > 0 {
				a.treemapFooter(fmt.Sprintf("仅显示最大的 %d 个会话", len(entries)),
					fmt.Sprintf("其余 %d 个会话 · %s", restCount, formatBytes(restBytes)),
					func() { a.ViewMode.Set(0) })
			}
		})
	})
}

func (a *App) sessionBlock(st index.SessionStats, r treemap.Rect) {
	cat := topCategoryKey(st)
	w, h := r.W, r.H
	block := ui.Box().Style(tmBlockStyle(r, tmBlockBG(cat))).
		Label("会话方块 " + st.Session).
		Tooltip(fmt.Sprintf("%s\n%s · %d 项", st.Session, formatBytes(st.LogicalBytes), st.Files))
	block.OnClick(func() {
		a.Session.Set(st.Session)
		a.TreemapScope.Set(1)
	})
	block.Children(func() {
		if w < 62 || h < 24 {
			return
		}
		showAvatar := w >= 96 && h >= 52
		if showAvatar {
			avatarSize := float32(24)
			if w >= 180 && h >= 100 {
				avatarSize = 34
			}
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Width(s.Fill))).Children(func() {
				a.sessionAvatarView(st, avatarSize)
				ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(1))).Children(func() {
					if _, pseudo := wx.PseudoSessionLabel(st.Session); pseudo {
						ui.Text(a.sessionLabel(st.Session)).Style(s.Of(s.FontSize(12.5), s.FontWeight(s.Semibold), s.SingleLine(true)))
					} else {
						ui.Text(shortID(st.Session)).Style(s.Of(
							s.Font("monospace"), s.FontSize(12), s.FontWeight(s.Semibold),
							s.SingleLine(true),
						))
					}
					if w >= 118 && h >= 74 {
						ui.Text(formatBytes(st.LogicalBytes)).Style(s.Of(s.FontSize(12), s.FontWeight(s.Bold), s.SingleLine(true)))
					}
				})
			})
			if w >= 118 && h >= 86 {
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.Width(s.Fill))).Children(func() {
					ui.Box().Style(s.Of(s.Width(8), s.Height(8), s.Radius(2), s.Background(categoryColor(cat))))
					ui.Text(fmt.Sprintf("%d 项 · %s", st.Files, cat.String())).Style(s.Of(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Grow(1), s.MinWidth(0)))
				})
			}
			return
		}
		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.Width(s.Fill))).Children(func() {
			if w >= 84 {
				ui.Box().Style(s.Of(s.Width(8), s.Height(8), s.Radius(2), s.Background(categoryColor(cat))))
			}
			nameSig := a.aliasSignal(accountHashForRoot(a.Root), st.Session)
			ui.Dynamic(func() {
				if n := nameSig.Get(); n != "" {
					ui.Text(n).Style(s.Of(s.FontSize(12.5), s.FontWeight(s.Semibold), s.SingleLine(true), s.Grow(1), s.MinWidth(0)))
				} else if _, pseudo := wx.PseudoSessionLabel(st.Session); pseudo {
					ui.Text(a.sessionLabel(st.Session)).Style(s.Of(s.FontSize(12.5), s.FontWeight(s.Semibold), s.SingleLine(true), s.Grow(1), s.MinWidth(0)))
				} else {
					ui.Text(shortID(st.Session)).Style(s.Of(
						s.Font("monospace"), s.FontSize(12), s.FontWeight(s.Semibold),
						s.SingleLine(true), s.Grow(1), s.MinWidth(0),
					))
				}
			})
		})
		if w >= 72 && h >= 44 {
			ui.Text(formatBytes(st.LogicalBytes)).Style(s.Of(s.FontSize(12), s.FontWeight(s.Bold), s.SingleLine(true)))
		}
		if w >= 104 && h >= 68 {
			ui.Text(fmt.Sprintf("%d 项 · %s", st.Files, cat.String())).Style(s.Of(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true)))
		}
	})
}

// sessionAvatarView 显示会话头像：有 Avatar/<hash>.jpg 时懒加载真实图片，
// 否则用 MyGo 按名称生成的字母占位头像。
func (a *App) sessionAvatarView(st index.SessionStats, size float32) {
	style := s.Of(s.Width(size), s.Height(size))
	if sig := a.avatarSignal(st); sig != nil {
		ui.Dynamic(func() {
			ui.Avatar(a.sessionLabel(st.Session), sig.Get()).Style(style)
		})
		return
	}
	ui.Avatar(a.sessionLabel(st.Session), nil).Style(style)
}

// sessionAvatarByID 按会话 ID 显示头像（详情页头部使用）。
func (a *App) sessionAvatarByID(sid string, size float32) {
	if snap := a.Snap.Peek(); snap != nil {
		if st := snap.SessionOf(sid); st != nil && st.Avatar != "" {
			a.sessionAvatarView(*st, size)
			return
		}
	}
	ui.Avatar(a.sessionLabel(sid), nil).Style(s.Of(s.Width(size), s.Height(size)))
}

// fileTreemapPane 是文件级矩形树图（含筛选栏）：面积 ∝ 文件大小。
func (a *App) fileTreemapPane(sid string) {
	memo := a.sessionFilesMemo(sid)
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0))).Children(func() {
		a.fileToolbar(sid, memo, false)
		a.filterChips(memo)
		ui.Dynamic(func() {
			list := memo.Get()
			if sid == "" {
				ui.Column().Style(pageStyle).Children(func() {
					ui.Text("选择一个会话").Style(mutedStyle)
				})
				return
			}
			files := make([]index.File, 0, len(list))
			for _, f := range list {
				if f.Size > 0 {
					files = append(files, f)
				}
			}
			if len(files) == 0 {
				ui.Column().Style(pageStyle).Children(func() {
					ui.Text("没有可显示的附件").Style(mutedStyle)
				})
				return
			}
			sort.SliceStable(files, func(i, j int) bool {
				if files[i].Size != files[j].Size {
					return files[i].Size > files[j].Size
				}
				return files[i].ID < files[j].ID
			})
			var restCount int
			var restBytes int64
			if len(files) > tmMaxBlocks {
				for _, f := range files[tmMaxBlocks:] {
					restCount++
					restBytes += f.Size
				}
				files = files[:tmMaxBlocks]
			}
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Direction(s.Vertical))).Children(func() {
				ui.Box().Style(tmAreaStyle).Children(func() {
					values := make([]float64, 0, len(files))
					for _, f := range files {
						values = append(values, float64(f.Size))
					}
					rects := treemap.Squarify(values, tmW, tmH)
					snap := a.Snap.Get()
					for i, f := range files {
						a.fileBlock(f, snap, rects[i], false)
					}
				})
				if restCount > 0 {
					a.treemapFooter(fmt.Sprintf("仅显示最大的 %d 个文件", len(files)),
						fmt.Sprintf("其余 %d 个文件 · %s", restCount, formatBytes(restBytes)),
						func() { a.ViewMode.Set(0) })
				}
			})
		})
	})
}

func (a *App) fileBlock(f index.File, snap *index.Snapshot, r treemap.Rect, showSession bool) {
	sig := a.rowSig(f.ID)
	w, h := r.W, r.H
	style := tmBlockStyle(r, tmBlockBG(f.Category),
		s.When(sig, s.Of(s.BorderColor(s.Palette.Accent), s.BorderWidth(2))),
	)
	block := ui.Box().Style(style).
		Label("文件方块 " + f.Name).
		Tooltip(fmt.Sprintf("%s\n%s · %s/%s/", f.Name, formatBytes(f.Size), a.sessionLabel(f.Session), f.Dir))
	large := w >= 100 && h >= 50
	if !large {
		block.OnClick(func() { a.toggleFile(f.ID) })
	}
	block.Children(func() {
		if w < 62 || h < 24 {
			return
		}
		if large {
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.Width(s.Fill))).Children(func() {
				ui.Checkbox(sig, "").Label("选择 " + f.Name).
					OnChange(func() { a.onCheckboxChange(f.ID) })
				ui.Text(f.Name).Style(s.Of(s.FontSize(12), s.FontWeight(s.Medium), s.SingleLine(true), s.Grow(1), s.MinWidth(0))).
					OnClick(func() { a.toggleFile(f.ID) })
			})
		} else {
			ui.Text(f.Name).Style(s.Of(s.FontSize(11.5), s.FontWeight(s.Medium), s.SingleLine(true)))
		}
		// 图片方块足够大时显示缩略图（视频/文档保留类型色块与标记）
		if f.Category == wx.CatImage && f.Flags&wx.FlagThumbnail == 0 && w >= 190 && h >= 190 {
			tsig := a.thumbSignal(f)
			ui.Dynamic(func() {
				if bmp := tsig.Get(); bmp != nil {
					ui.Box().Style(s.Of(s.Width(s.Fill), s.Height(64), s.Radius(4), s.Overflow(s.Clip))).Children(func() {
						ui.Image(bmp).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
					})
				}
			})
		}
		if w >= 90 && h >= 50 {
			ui.Text(a.fileTreemapMeta(f, snap, showSession)).Style(s.Of(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true)))
		}
		if w >= 170 && h >= 104 {
			ui.Button("预览").Label("预览 " + f.Name).Tooltip("用系统默认应用打开").
				Style(s.Of(s.FontSize(11), s.Padding(1, 8), s.Height(22), s.Width(s.Auto), s.AlignSelf(s.Start), s.MarginTop(2))).
				OnClick(func() { a.openFile(f) })
		}
	})
}

func (a *App) fileTreemapMeta(f index.File, snap *index.Snapshot, showSession bool) string {
	parts := make([]string, 0, 5)
	if showSession {
		name := a.aliases[aliasKey(accountHashForRoot(a.Root), f.Session)]
		if name == "" {
			name = a.sessionLabel(f.Session)
		}
		parts = append(parts, name)
	}
	parts = append(parts, formatBytes(f.Size))
	if f.Flags&wx.FlagRawVideo != 0 {
		parts = append(parts, "原始视频")
	}
	if f.Flags&wx.FlagThumbnail != 0 {
		parts = append(parts, "缩略图")
	}
	if f.Flags&wx.FlagUnknownCategory != 0 {
		parts = append(parts, "未识别类型")
	}
	if f.Flags&wx.FlagExternalLink != 0 {
		parts = append(parts, "外部硬链接")
	} else if f.Group >= 0 && snap != nil && int(f.Group) < len(snap.Groups) {
		if n := len(snap.Groups[f.Group].Files); n > 1 {
			parts = append(parts, fmt.Sprintf("共享 ×%d", n))
		}
	}
	return strings.Join(parts, " · ")
}

// treemapFooter 是树图底部提示条：说明只绘制前 N 项，其余项合并计数并提供切回列表的入口。
func (a *App) treemapFooter(note, detail string, onList func()) {
	ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
		s.Height(30), s.Padding(0, 20),
		s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border),
	)).Children(func() {
		ui.Text(note + " · " + detail).Style(s.Of(
			s.FontSize(11.5), s.TextColor(s.Palette.TextMuted),
			s.SingleLine(true), s.Grow(1), s.MinWidth(0),
		))
		ui.Button("列表查看全部").Label("列表查看全部").
			Style(s.Of(s.FontSize(11), s.Padding(1, 8), s.Height(22))).
			OnClick(onList)
	})
}
