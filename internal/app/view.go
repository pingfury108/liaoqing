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

// ---------- 颜色与样式 ----------

func categoryColor(c wx.Category) s.Color {
	switch c {
	case wx.CatVideo:
		return s.LightDark(s.Hex("#4f7cff"), s.Hex("#6b95ff"))
	case wx.CatImage:
		return s.LightDark(s.Hex("#27b37f"), s.Hex("#3ecc97"))
	case wx.CatFile:
		return s.LightDark(s.Hex("#d99a2b"), s.Hex("#eab14c"))
	case wx.CatOpenData:
		return s.LightDark(s.Hex("#9070e0"), s.Hex("#a98cf0"))
	case wx.CatAudio:
		return s.LightDark(s.Hex("#e06b80"), s.Hex("#f08597"))
	default:
		return s.LightDark(s.Hex("#9aa0a6"), s.Hex("#a8adb5"))
	}
}

var (
	colSidebar      = s.LightDark(s.Hex("#f5f5f7"), s.Hex("#25262a"))
	colRowSel       = s.LightDark(s.RGBA(0, 122, 255, 0.11), s.RGBA(10, 132, 255, 0.22))
	colCard         = s.LightDark(s.Hex("#ffffff"), s.Hex("#1e1f22"))
	colBadgeBlueBG  = s.LightDark(s.RGBA(0, 122, 255, 0.12), s.RGBA(10, 132, 255, 0.20))
	colBadgeBlueFG  = s.LightDark(s.Hex("#0066d6"), s.Hex("#7ab8ff"))
	colBadgeAmberBG = s.LightDark(s.RGBA(224, 161, 60, 0.20), s.RGBA(255, 194, 102, 0.16))
	colBadgeAmberFG = s.LightDark(s.Hex("#8a5500"), s.Hex("#ffc266"))
	colBadgeGrayBG  = s.LightDark(s.RGBA(0, 0, 0, 0.06), s.RGBA(255, 255, 255, 0.09))
	colBadgeGrayFG  = s.Palette.TextMuted
	colBadgeRedBG   = s.LightDark(s.RGBA(217, 44, 32, 0.10), s.RGBA(255, 91, 82, 0.16))
	colBadgeRedFG   = s.Palette.Danger
	colWarn         = s.LightDark(s.Hex("#9a5b00"), s.Hex("#ffc266"))

	rootStyle = s.Of(
		s.Width(s.Fill), s.Height(s.Fill),
		s.Direction(s.Vertical),
		s.Background(s.Palette.Background),
	)
	titleStyle = s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(10),
		s.Background(colSidebar),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border),
	)
	appNameStyle = s.Of(s.FontSize(15), s.FontWeight(s.Bold), s.LetterSpacing(0.2))
	sidebarStyle = s.Of(
		s.Width(s.Fill), s.Height(s.Fill),
		s.Direction(s.Vertical),
		s.Background(colSidebar),
	)
	summaryStyle = s.Of(s.Direction(s.Vertical), s.Padding(10, 16, 8, 16), s.Gap(1))
	labelStyle   = s.Of(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted))
	bigStyle     = s.Of(s.FontSize(21), s.FontWeight(s.Bold))
	mutedStyle   = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	TinyMuted    = s.Of(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
	monoIDStyle  = s.Of(s.Font("monospace"), s.FontSize(12.5), s.FontWeight(s.Semibold))
	sizeBold     = s.Of(s.FontSize(12.5), s.FontWeight(s.Semibold))
	rowBase      = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(10), s.Padding(0, 12), s.Width(s.Fill))
	rowSelected  = s.Of(s.Background(colRowSel))
	mainStyle    = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Direction(s.Vertical), s.Background(s.Palette.Background))
	emptyHint    = s.Of(s.Padding(28), s.FontSize(12.5), s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center))
	pageStyle    = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(8), s.Padding(36))
	pageTitle    = s.Of(s.FontSize(17), s.FontWeight(s.Bold))
	pageDesc     = s.Of(s.FontSize(12.5), s.TextColor(s.Palette.TextMuted), s.MaxWidth(440), s.TextAlign(s.Center), s.LineHeight(1.65))
	headRowStyle = s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(10),
		s.Height(28), s.Padding(0, 16),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border),
	)
	headCell  = s.Of(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
	fileRow   = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(10), s.Padding(0, 16), s.Width(s.Fill))
	fileName  = s.Of(s.FontSize(12.5), s.FontWeight(s.Medium), s.SingleLine(true))
	filePath  = s.Of(s.Font("monospace"), s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
	cellSize  = s.Of(s.FontSize(12.5), s.FontWeight(s.Semibold))
	cellTime  = s.Of(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
	statusBar = s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(12),
		s.MinHeight(48), s.Padding(7, 16, 7, 18), s.Background(colSidebar),
		s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border),
	)
	statusMain = s.Of(s.FontSize(12.5), s.SingleLine(true))
	hintStyle  = s.Of(s.FontSize(11.5), s.TextColor(colWarn), s.SingleLine(true))
)

const (
	colBadgesW = float32(132)
	colSizeW   = float32(76)
	colTimeW   = float32(104)
	colOpenW   = float32(48)
)

func rightCell(w float32) s.Attr {
	return s.Of(s.Direction(s.Horizontal), s.Width(w), s.Justify(s.End), s.MinWidth(0))
}

func badgeStyle(bg, fg s.Color) s.Attr {
	return s.Of(
		s.FontSize(10.5), s.FontWeight(s.Semibold),
		s.Padding(1, 6), s.Radius(5),
		s.Background(bg), s.TextColor(fg),
		s.SingleLine(true),
	)
}

// View 是 MyGo 窗口的视图入口。
func (a *App) View() {
	c := ui.Current()
	a.ctx = c
	if !a.started {
		a.started = true
		// 启动只核对隔离区记录，不自动扫描微信数据。
		c.After(10*time.Millisecond, func() { a.startupQuarantine() })
	}
	ui.Column().Style(rootStyle).Children(func() {
		a.titlebar()
		ui.Split(a.SidebarWidth, a.sidebar, a.main).Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0))
		a.statusbar()
	})
	a.dialogs()
}

func (a *App) titlebar() {
	bar := ui.Current().TitleBar()
	ui.Row().DragWindow().Style(titleStyle, s.Dynamic(func() s.Attr {
		b := bar.Get()
		h := b.Height
		if h < 44 {
			h = 44
		}
		return s.Of(s.Height(h), s.Padding(0, 12+b.Right, 0, 12+b.Left))
	})).Children(func() {
		ui.Text("聊轻").Style(appNameStyle).Tooltip("只读扫描微信附件，不读取消息内容，也不写入微信目录")
		ui.Spacer()
		a.accountSelector()
		ui.Button("大文件").Label("大文件").OnClick(func() { a.Page.Set(2) })
		ui.Button(func() string {
			if n := len(a.Batches.Get()); n > 0 {
				return fmt.Sprintf("隔离区 · %d", n)
			}
			return "隔离区"
		}).Label("隔离区").OnClick(func() { a.Page.Set(1) })
		ui.Button(func() string {
			switch Status(a.Status.Get()) {
			case StatusIdle:
				return "扫描"
			case StatusScanning:
				return "扫描中"
			default:
				return "重扫"
			}
		}).Label("扫描").Disabled(func() bool { return a.Status.Get() == int(StatusScanning) }).OnClick(func() { a.startScan() })
	})
}

// currentAccountHash 读取当前账号 hash（在绑定中调用会跟踪 Current 信号）。
func (a *App) currentAccountHash() string {
	m := a.modelByDir(a.Current.Get())
	if m == nil {
		return ""
	}
	return m.Root.AccountHash
}

// accountSelector 顶栏账号切换器：单账号也可点开查看状态/重新扫描。
func (a *App) accountSelector() {
	anchor := ui.Button(func() string {
		m := a.modelByDir(a.Current.Get())
		if m == nil {
			return "账号 ▾"
		}
		return shortID(m.Root.AccountHash) + " ▾"
	}).Label("切换账号").Tooltip("切换微信账号")
	anchor.OnClick(func() { a.AccountMenuOpen.Set(!a.AccountMenuOpen.Peek()) })

	ui.Popover(anchor, a.AccountMenuOpen, func(panel ui.Element) {
		panel.Label("账号列表")
		panel.Style(s.Of(s.Width(310), s.Padding(6), s.Radius(10)))
		ui.Column().Style(s.Of(s.Direction(s.Vertical), s.Gap(2))).Children(func() {
			for _, m := range a.accountList() {
				m := m
				cur := a.cur == m
				row := s.Of(
					s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
					s.Padding(8), s.Radius(8),
					s.Hover(s.Background(s.Palette.SurfaceHover)),
				)
				ui.Row().Style(row, s.When(cur, s.Of(s.Background(colRowSel)))).
					Label("账号 " + shortID(m.Root.AccountHash)).
					OnClick(func() { a.switchAccount(m.Root.AccountDir) }).
					Children(func() {
						ui.Avatar(shortID(m.Root.AccountHash), nil).Style(s.Of(s.Width(30), s.Height(30)))
						ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
							ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6))).Children(func() {
								ui.Text(shortID(m.Root.AccountHash)).Style(monoIDStyle)
								if cur {
									ui.Text("当前").Style(badgeStyle(colBadgeBlueBG, colBadgeBlueFG))
								}
							})
							ui.Text(accountSummary(m)).Style(s.Of(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted), s.SingleLine(true)))
						})
					})
			}
			ui.Box().Style(s.Of(s.Height(1), s.Background(s.Palette.Border), s.Margin(4, 0)))
			ui.Button(func() string {
				if a.Status.Get() == int(StatusIdle) {
					return "扫描当前账号"
				}
				return "重新扫描当前账号"
			}).Style(s.Of(s.Width(s.Fill), s.Justify(s.Start))).OnClick(func() {
				a.AccountMenuOpen.Set(false)
				a.startScan()
			})
			ui.Button("选择其他微信目录…").Label("选择其他微信目录").Style(s.Of(s.Width(s.Fill), s.Justify(s.Start))).OnClick(func() {
				a.chooseAccountDir()
			})
		})
	})
}

func accountSummary(m *AccountModel) string {
	if m.scanning || Status(m.Status) == StatusScanning {
		if m.Prog.SessionsTotal > 0 {
			return fmt.Sprintf("扫描中… %d / %d 个会话", m.Prog.SessionsDone, m.Prog.SessionsTotal)
		}
		return "扫描中…"
	}
	if m.Snap != nil {
		return fmt.Sprintf("%s · %d 个会话", formatBytes(m.Snap.LogicalBytes), len(m.Snap.Sessions))
	}
	switch Status(m.Status) {
	case StatusNoPermission:
		return "无权读取"
	case StatusUnsupported:
		return "不支持的版本"
	case StatusNoData:
		return "未找到数据"
	case StatusError:
		return "扫描失败"
	case StatusReady:
		return "没有附件"
	default:
		return "未扫描"
	}
}

// ---------- 侧栏 ----------

const summaryStaleAfter = 7 * 24 * time.Hour

func (a *App) summaryTooltip() string {
	snap := a.Snap.Get()
	if snap == nil {
		return "尚未扫描"
	}
	lines := []string{
		fmt.Sprintf("去重后 %s · %d 个会话", formatBytes(snap.DedupBytes), len(snap.Sessions)),
	}
	if !snap.ScannedAt.IsZero() {
		lines = append(lines, "上次扫描 "+snap.ScannedAt.Local().Format("01-02 15:04"))
	}
	if snap.ProtectedBytes > 0 {
		lines = append(lines, "受保护目录 "+formatBytes(snap.ProtectedBytes)+"（仅统计，未计入上方占用）")
	}
	if m := a.modelByDir(a.Current.Get()); m != nil && m.Root.Is4x() {
		lines = append(lines, "微信 4.x · 无密钥文件分析模式")
	}
	return strings.Join(lines, "\n")
}

func (a *App) sidebar() {
	ui.Column().Style(sidebarStyle).Children(func() {
		ui.Column().Style(summaryStyle).Children(func() {
			ui.Text("总占用").Style(labelStyle).Tooltip(a.summaryTooltip)
			ui.Text(func() string {
				snap := a.Snap.Get()
				if snap == nil {
					return "—"
				}
				return formatBytes(snap.LogicalBytes)
			}).Style(bigStyle).Tooltip(a.summaryTooltip)
			ui.Show(func() bool {
				snap := a.Snap.Get()
				if snap == nil {
					return true
				}
				return !snap.ScannedAt.IsZero() && time.Since(snap.ScannedAt) > summaryStaleAfter
			}, func() {
				ui.Text(func() string {
					snap := a.Snap.Get()
					if snap == nil {
						switch Status(a.Status.Get()) {
						case StatusNoPermission:
							return "无权读取"
						case StatusUnsupported:
							return "不支持的微信版本"
						case StatusNoData:
							return "未找到数据"
						default:
							return "未扫描"
						}
					}
					if !snap.ScannedAt.IsZero() {
						return "数据较旧"
					}
					return ""
				}).Style(TinyMuted)
			})
		})

		ui.Box().Style(s.Of(s.Padding(0, 12, 8, 12))).Children(func() {
			ui.SearchField(a.Query).Placeholder("搜索会话名称或标识…").Label("搜索会话名称或标识").Style(s.Width(s.Fill))
		})

		sessions := ui.NewMemoFunc(func() []index.SessionStats {
			snap := a.Snap.Get()
			if snap == nil {
				return nil
			}
			q := trimQuery(a.Query.Get())
			acct := accountHashForRoot(a.Root)
			out := make([]index.SessionStats, 0, len(snap.Sessions))
			for _, st := range snap.Sessions {
				if q != "" {
					alias := strings.ToLower(a.aliasSignal(acct, st.Session).Get())
					label := strings.ToLower(a.sessionLabel(st.Session))
					if !strings.Contains(strings.ToLower(st.Session), q) && !strings.Contains(alias, q) && !strings.Contains(label, q) {
						continue
					}
				}
				out = append(out, st)
			}
			return out
		}, nil)

		ui.List(sessions, func(st index.SessionStats) string { return st.Session }, func(st index.SessionStats, r ui.ListRow) {
			a.sessionRow(st)
		}).Select(a.Session).KeepAccent().
			SelectionColor(colRowSel).SelectionTextColor(s.Palette.Text).
			RowHeight(56).
			RowLabel(func(st index.SessionStats) string { return st.Session }).
			Label("会话列表").
			Style(s.Grow(1), s.MinHeight(0)).
			Children(func() {
				ui.Box().Style(emptyHint).Children(func() {
					ui.Text("没有可显示的会话").Style(emptyHint)
				})
			}).OnChange(func() { a.Page.Set(0) })

		ui.Show(func() bool {
			snap := a.Snap.Get()
			return snap != nil && len(snap.Issues) > 0
		}, func() {
			ui.Divider()
			ui.Button(func() string {
				snap := a.Snap.Get()
				return fmt.Sprintf("扫描问题 %d 项", len(snap.Issues))
			}).Style(s.Of(s.Width(s.Fill), s.Justify(s.Start), s.BorderWidth(0), s.Background(s.Palette.Background), s.TextColor(s.Palette.TextMuted))).
				OnClick(func() { a.IssuesOpen.Set(true) })
		})
	})
}

func (a *App) sessionRow(st index.SessionStats) {
	ui.Row().Style(rowBase).OnClick(func() {
		a.Session.Set(st.Session)
		a.Page.Set(0)
		if a.ViewMode.Peek() == 1 {
			a.TreemapScope.Set(1)
		}
	}).Children(func() {
		a.sessionAvatarView(st, 32)
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8))).Children(func() {
				nameSig := a.aliasSignal(accountHashForRoot(a.Root), st.Session)
				ui.Dynamic(func() {
					if n := nameSig.Get(); n != "" {
						ui.Text(n).Style(s.Of(s.FontSize(13), s.FontWeight(s.Semibold), s.SingleLine(true), s.Grow(1), s.MinWidth(0)))
					} else if _, pseudo := wx.PseudoSessionLabel(st.Session); pseudo {
						ui.Text(a.sessionLabel(st.Session)).Style(s.Of(s.FontSize(12.5), s.FontWeight(s.Semibold), s.Grow(1), s.MinWidth(0), s.SingleLine(true)))
					} else {
						ui.Text(shortID(st.Session)).Style(s.Of(s.Font("monospace"), s.FontSize(12.5), s.FontWeight(s.Semibold), s.Grow(1), s.MinWidth(0), s.SingleLine(true)))
					}
				})
				ui.Text(formatBytes(st.LogicalBytes)).Style(sizeBold)
			})
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(7))).Children(func() {
				ui.Textf("%s 项", formatInt(st.Files)).Style(TinyMuted)
				ui.Row().Style(s.Of(s.Width(58), s.Height(5), s.Radius(3), s.Overflow(s.Clip), s.Background(s.Palette.Border))).
					Children(func() {
						var total int64
						for _, v := range st.ByCategory {
							total += v
						}
						if total == 0 {
							return
						}
						for c := wx.Category(0); c < wx.CatCount; c++ {
							v := st.ByCategory[c]
							if v == 0 {
								continue
							}
							pct := float32(v) * 100 / float32(total)
							ui.Box().Style(s.Of(s.Height(5), s.Width(s.Percent(pct)), s.Background(categoryColor(c))))
						}
					})
				ui.Text(topCategory(st)).Style(s.Of(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true)))
			})
		})
	})
}

func topCategory(st index.SessionStats) string {
	var best wx.Category
	var bestV int64 = -1
	var total int64
	for c := wx.Category(0); c < wx.CatCount; c++ {
		v := st.ByCategory[c]
		total += v
		if v > bestV {
			bestV, best = v, c
		}
	}
	if bestV <= 0 || total == 0 {
		return ""
	}
	return fmt.Sprintf("%s %d%%", best.String(), int(float64(bestV)*100/float64(total)+0.5))
}

// ---------- 主区域 ----------

func (a *App) main() {
	ui.Column().Style(mainStyle).Children(func() {
		ui.Dynamic(func() {
			switch Status(a.Status.Get()) {
			case StatusReady:
				a.mainReady()
			case StatusScanning:
				a.stateScanning()
			case StatusNoPermission:
				a.statePage("没有读取微信数据的权限",
					"聊轻需要读取微信附件目录来计算占用，当前被系统拒绝访问。扫描全程只读，不会写入微信目录。请在系统设置 › 隐私与安全性 › 完全磁盘访问权限 中授权后重试。",
					[]pageBtn{{"重新检测", func() { a.startScan() }}, {"选择目录…", func() { a.chooseAccountDir() }}},
					nil)
			case StatusUnsupported:
				a.statePage("不支持的数据结构",
					"当前版本支持微信 3.8.x 的账号目录/MessageTemp，以及微信 4.x 的 xwechat_files 账号目录（无密钥文件分析模式）。",
					[]pageBtn{{"重新检测", func() { a.startScan() }}, {"选择目录…", func() { a.chooseAccountDir() }}},
					nil)
			case StatusNoData:
				a.statePage("没有找到微信数据",
					"没有在默认位置找到微信账号目录。可以手动选择 3.8.x 账号目录/MessageTemp，或 4.x 的 xwechat_files 账号目录。",
					[]pageBtn{{"选择目录…", func() { a.chooseAccountDir() }}, {"重新检测", func() { a.startScan() }}},
					nil)
			case StatusError:
				a.statePage("扫描失败",
					func() string { return a.ErrText.Get() },
					[]pageBtn{{"重试", func() { a.startScan() }}},
					nil)
			default:
				a.statePage("开始体检",
					func() string {
						hash := a.currentAccountHash()
						if hash == "" {
							return "点击开始扫描，只读统计微信附件的存储占用。"
						}
						return fmt.Sprintf("已找到 %d 个微信账号，当前为 %s。扫描只读取附件元数据、不读取消息内容，也不会写入微信目录。", len(a.accountList()), shortID(hash))
					},
					[]pageBtn{{"开始扫描", func() { a.startScan() }}},
					nil)
			}
		})
	})
}

type pageBtn struct {
	label string
	on    func()
}

func (a *App) stateScanning() {
	ui.Column().Style(pageStyle).Children(func() {
		ui.Spinner()
		ui.Text("正在扫描微信附件…").Style(pageTitle)
		ui.Text("只读统计每个会话的附件大小，不读取消息内容，也不会写入微信目录。").Style(pageDesc)
		ui.Box().Style(s.Of(s.Width(340), s.MarginTop(8))).Children(func() {
			ui.ProgressBar(func() float64 {
				p := a.Prog.Get()
				if p.SessionsTotal == 0 {
					return 0
				}
				return float64(p.SessionsDone) / float64(p.SessionsTotal)
			}).Style(s.Width(s.Fill))
			ui.Text(func() string {
				p := a.Prog.Get()
				return fmt.Sprintf("%s / %d 个会话 · %s 个文件 · %d%%",
					formatInt(p.SessionsDone), p.SessionsTotal, formatInt(p.FilesDone),
					pct(p.SessionsDone, p.SessionsTotal))
			}).Style(s.Of(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center)))
		})
		ui.Button("取消扫描").OnClick(func() { a.cancelScan() })
	})
}

func pct(a, b int) int {
	if b == 0 {
		return 0
	}
	return a * 100 / b
}

func (a *App) statePage(title string, desc any, buttons []pageBtn, extra func()) {
	ui.Column().Style(pageStyle).Children(func() {
		ui.Text(title).Style(pageTitle)
		ui.Text(func() string {
			switch d := desc.(type) {
			case string:
				return d
			case func() string:
				return d()
			}
			return ""
		}).Style(pageDesc)
		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Gap(8), s.MarginTop(8))).Children(func() {
			for i, b := range buttons {
				if i == 0 {
					ui.PrimaryButton(b.label).OnClick(b.on)
				} else {
					ui.Button(b.label).OnClick(b.on)
				}
			}
		})
		if extra != nil {
			extra()
		}
	})
}

func (a *App) mainReady() {
	ui.DynamicOn(a.Page.Get, func(v int) {
		if v == 1 {
			a.quarantinePage()
			return
		}
		if v == 2 {
			a.bigFilesPage()
			return
		}
		ui.DynamicOn(a.ViewMode.Get, func(mode int) {
			if mode == 1 {
				ui.DynamicOn(a.TreemapScope.Get, func(scope int) {
					if scope == 1 {
						ui.DynamicOn(a.Session.Get, func(sid string) {
							a.fileTreemapPane(sid)
						})
					} else {
						a.sessionTreemapPage()
					}
				})
				return
			}
			ui.DynamicOn(a.Session.Get, func(sid string) {
				a.sessionDetail(sid)
			})
		})
	})
}

func (a *App) sessionDetail(sid string) {
	if sid == "" {
		ui.Column().Style(pageStyle).Children(func() {
			ui.Text("选择一个会话").Style(pageTitle)
			ui.Text("从左侧会话排行中选择，查看类型占比与文件列表。").Style(pageDesc)
		})
		return
	}
	// 头部
	ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(10), s.Padding(12, 20, 6, 20))).Children(func() {
		a.sessionAvatarByID(sid, 36)
		nameSig := a.aliasSignal(accountHashForRoot(a.Root), sid)
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8))).Children(func() {
				ui.Dynamic(func() {
					if n := nameSig.Get(); n != "" {
						ui.Text(n).Style(s.Of(s.FontSize(17), s.FontWeight(s.Bold), s.SingleLine(true))).Tooltip("会话标识 " + sid)
						ui.Text(a.sessionLabel(sid)).Style(s.Of(s.Font("monospace"), s.FontSize(11.5), s.TextColor(s.Palette.TextMuted))).Tooltip("完整标识 " + sid)
					} else {
						ui.Text(a.sessionLabel(sid)).Style(s.Of(s.Font("monospace"), s.FontSize(17), s.FontWeight(s.Bold), s.SingleLine(true))).Tooltip("完整标识 " + sid)
					}
				})
			})
			ui.Text(func() string {
				snap := a.Snap.Get()
				if snap == nil {
					return ""
				}
				st := snap.SessionOf(sid)
				if st == nil {
					return "会话不存在"
				}
				return fmt.Sprintf("%s 项 · 逻辑 %s", formatInt(st.Files), formatBytes(st.LogicalBytes))
			}).Style(mutedStyle).Tooltip("逻辑大小按路径重复计算硬链接；预计可释放需同时选中所有链接")
		})
		ui.Button("重命名").Label("重命名会话").Tooltip("给这个会话起个容易认的名字").
			Style(s.Of(s.FontSize(11.5), s.Padding(2, 8), s.Height(24), s.BorderWidth(0), s.Background(s.LightDark(s.RGBA(0, 0, 0, 0.04), s.RGBA(255, 255, 255, 0.06))))).
			OnClick(func() { a.openAliasDialog() })
	})

	// 类型占比条 + 图例
	ui.Dynamic(func() {
		snap := a.Snap.Get()
		if snap == nil {
			return
		}
		st := snap.SessionOf(sid)
		if st == nil {
			return
		}
		type kv struct {
			c wx.Category
			v int64
		}
		var items []kv
		var total int64
		for c := wx.Category(0); c < wx.CatCount; c++ {
			if v := st.ByCategory[c]; v > 0 {
				items = append(items, kv{c, v})
				total += v
			}
		}
		sort.SliceStable(items, func(i, j int) bool { return items[i].v > items[j].v })
		ui.Column().Style(s.Of(s.Direction(s.Vertical), s.Gap(6), s.Padding(0, 20, 8, 20))).Children(func() {
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Height(7), s.Radius(4), s.Overflow(s.Clip), s.Background(s.Palette.Border))).Children(func() {
				if total == 0 {
					return
				}
				for _, it := range items {
					ui.Box().Style(s.Of(s.Height(7), s.Width(s.Percent(float32(it.v)*100/float32(total))), s.Background(categoryColor(it.c))))
				}
			})
			if total == 0 {
				ui.Text("该会话没有附件").Style(TinyMuted)
				return
			}
			// 紧凑图例：只显示占比 >= 1% 的前 4 类，其余合并为「其他 N 类」
			type legendItem struct {
				cat   wx.Category
				label string
				v     int64
				pct   float64
			}
			var legend []legendItem
			var restV int64
			restKinds := 0
			for _, it := range items {
				pct := float64(it.v) * 100 / float64(total)
				if pct >= 1 && len(legend) < 4 {
					legend = append(legend, legendItem{cat: it.c, label: it.c.String(), v: it.v, pct: pct})
				} else {
					restV += it.v
					restKinds++
				}
			}
			if restV > 0 {
				legend = append(legend, legendItem{cat: wx.CatOther, label: fmt.Sprintf("其他 %d 类", restKinds), v: restV, pct: float64(restV) * 100 / float64(total)})
			}
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.GapX(14), s.Align(s.Center))).Children(func() {
				for _, it := range legend {
					ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(5), s.SingleLine(true))).Children(func() {
						ui.Box().Style(s.Of(s.Width(8), s.Height(8), s.Radius(2), s.Background(categoryColor(it.cat))))
						ui.Text(fmt.Sprintf("%s %.0f%%", it.label, it.pct)).
							Style(s.Of(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted))).Tooltip(formatBytes(it.v))
					})
				}
			})
		})
	})

	files := a.sessionFilesMemo(sid)
	a.fileToolbar(sid, files, true)
	a.filterChips(files)

	a.fileTableHeader()
	a.fileList(sid, files)
}

func (a *App) fileTableHeader() {
	ui.Row().Style(headRowStyle).Children(func() {
		ui.Box().Style(s.Of(s.Width(22)))
		ui.Text("文件名").Style(s.Of(headCell, s.Grow(1), s.MinWidth(0), s.SingleLine(true)))
		ui.Text("标签").Style(s.Of(headCell, s.Width(colBadgesW)))
		ui.Box().Style(rightCell(colSizeW)).Children(func() {
			ui.Text("大小").Style(headCell)
		})
		ui.Box().Style(rightCell(colTimeW)).Children(func() {
			ui.Text("修改时间").Style(headCell)
		})
		ui.Box().Style(rightCell(colOpenW)).Children(func() {
			ui.Text("预览").Style(headCell)
		})
	})
}

func (a *App) fileList(sid string, files *ui.Memo[[]index.File]) {
	ui.List(files, func(f index.File) string { return f.ID }, func(f index.File, r ui.ListRow) {
		a.fileRow(f)
	}).RowHeight(42).Label("文件列表").Style(s.Grow(1), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(44, 20), s.Align(s.Center), s.Gap(4))).Children(func() {
			ui.Text("没有可显示的附件").Style(s.Of(s.FontSize(13), s.FontWeight(s.Semibold)))
			ui.Text("这个会话没有附件，或没有符合筛选条件的文件。").Style(mutedStyle)
		})
	})
}

func (a *App) fileRow(f index.File) {
	sig := a.rowSig(f.ID)
	row := ui.Row().Style(fileRow, s.When(sig, rowSelected)).ContextMenu(a.fileContextMenu(f))
	row.Children(func() {
		ui.Checkbox(sig, "").Label("选择 " + f.Name).
			OnChange(func() { a.onCheckboxChange(f.ID) }).
			Style(s.Of(s.Width(22)))
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(1))).Children(func() {
			ui.Text(f.Name).Style(fileName).OnClick(func() { a.toggleFile(f.ID) })
			ui.Text(f.Dir + "/").Style(filePath)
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

// fileBadgesRow 在当前位置加入文件标记徽标行。
func (a *App) fileBadgesRow(f index.File, width float32) {
	ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.Width(width))).Children(func() {
		if f.Flags&wx.FlagRawVideo != 0 {
			ui.Text("原始视频").Style(badgeStyle(colBadgeBlueBG, colBadgeBlueFG))
		}
		if f.Flags&wx.FlagThumbnail != 0 {
			ui.Text("缩略图").Style(badgeStyle(colBadgeGrayBG, colBadgeGrayFG))
		}
		if f.Flags&wx.FlagUnknownCategory != 0 {
			ui.Text("未识别类型").Style(badgeStyle(colBadgeGrayBG, colBadgeGrayFG))
		}
		if f.Group >= 0 {
			if f.Flags&wx.FlagExternalLink != 0 {
				ui.Text("外部硬链接").Style(badgeStyle(colBadgeRedBG, colBadgeRedFG))
			} else {
				n := 2
				if snap := a.Snap.Peek(); snap != nil && int(f.Group) < len(snap.Groups) {
					n = len(snap.Groups[f.Group].Files)
				}
				ui.Text(fmt.Sprintf("共享 ×%d", n)).Style(badgeStyle(colBadgeAmberBG, colBadgeAmberFG))
			}
		}
	})
}

// ---------- 底部操作栏 ----------

func (a *App) statusbar() {
	ui.Row().Style(statusBar).Children(func() {
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(1))).Children(func() {
			ui.Text(func() string {
				v := a.Sel.Get()
				if v == nil || v.Count == 0 {
					return "勾选不需要的文件后，这里会显示预计可释放空间"
				}
				out := fmt.Sprintf("已选 %d 项 · 逻辑 %s · 预计可释放 %s", v.Count, formatBytes(v.Logical), formatBytes(v.Releasable))
				if v.Releasable > 0 {
					out += "（清空隔离区后）"
				}
				return out
			}).Style(statusMain, s.When(func() bool {
				v := a.Sel.Get()
				return v == nil || v.Count == 0
			}, s.TextColor(s.Palette.TextMuted)))
			ui.Dynamic(func() {
				v := a.Sel.Get()
				if v == nil || v.Count == 0 {
					return
				}
				if len(v.Incomplete) > 0 {
					ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6))).Children(func() {
						ui.Text("含未全选的共享文件：需同时选中全部链接才计入可释放空间").Style(hintStyle)
						ui.Button("选择全部链接").Style(s.Of(s.FontSize(11.5))).
							OnClick(func() { a.selectAllLinks() })
					})
					return
				}
				if v.External > 0 {
					ui.Text(fmt.Sprintf("含 %d 个外部硬链接文件，清理后不会释放空间", v.External)).Style(hintStyle)
					return
				}
				ui.Text("移入隔离区可随时还原；清空隔离区后才真正释放磁盘空间").Style(s.Of(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted), s.SingleLine(true)))
			})
		})
		ui.Show(func() bool {
			v := a.Sel.Get()
			return v != nil && v.Count > 0
		}, func() {
			ui.Button("清空已选").Label("清空已选").Style(s.Of(s.FontSize(11.5), s.Padding(2, 8), s.Height(24))).
				OnClick(func() { a.resetSelection() })
		})
		ui.PrimaryButton("清理…").Label("清理…").Disabled(func() bool {
			v := a.Sel.Get()
			return v == nil || v.Count == 0 || a.Busy.Get()
		}).OnClick(func() { a.openCleanup() })
	})
}

// ---------- 对话框 ----------

func (a *App) dialogs() {
	ui.Dialog(a.IssuesOpen, func(panel ui.Element) {
		panel.Label("扫描问题")
		ui.Column().Style(s.Of(s.Direction(s.Vertical), s.Gap(10), s.Width(520), s.MaxHeight(420))).Children(func() {
			ui.Text("扫描问题").Style(s.Of(s.FontSize(16), s.FontWeight(s.Bold)))
			ui.Text("以下内容被跳过或无法读取，没有静默忽略：").Style(mutedStyle)
			ui.ScrollView().Style(s.Of(s.MaxHeight(240), s.Grow(1))).Children(func() {
				ui.Dynamic(func() {
					snap := a.Snap.Get()
					if snap == nil {
						return
					}
					for i, is := range snap.Issues {
						if i >= 50 {
							ui.Text(fmt.Sprintf("… 还有 %d 项", len(snap.Issues)-50)).Style(TinyMuted)
							break
						}
						ui.Column().Style(s.Of(s.Direction(s.Vertical), s.Padding(4, 0))).Children(func() {
							ui.Text(is.Path).Style(s.Of(s.Font("monospace"), s.FontSize(11.5), s.SingleLine(true)))
							ui.Text(is.Reason).Style(TinyMuted)
						})
					}
				})
			})
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Justify(s.End))).Children(func() {
				ui.PrimaryButton("关闭").OnClick(func() { a.IssuesOpen.Set(false) })
			})
		})
	})
	a.cleanupDialog()
	a.purgeAlert()
	a.resultDialog()
	a.aliasDialog()
}
