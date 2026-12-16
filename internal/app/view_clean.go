package app

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/pingfury108/liaoqing/internal/quarantine"
)

// ---------- 清理确认弹窗 ----------

func (a *App) cleanupDialog() {
	ui.Dialog(a.CleanupOpen, func(panel ui.Element) {
		panel.Label("移入隔离区确认")
		ui.Column().Style(s.Of(s.Direction(s.Vertical), s.Gap(10), s.Width(500))).Children(func() {
			ui.Text("移入隔离区？").Style(s.Of(s.FontSize(16), s.FontWeight(s.Bold)))
			ui.Text("账号 " + shortID(a.Root.AccountHash)).Style(TinyMuted)
			ui.Show(func() bool { return a.Root.Is4x() }, func() {
				ui.Text("微信 4.x 无密钥模式：仅按文件路径分析；视频与文件未归属具体会话，清理后对应聊天中的媒体可能显示为已过期。").Style(s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.LineHeight(1.55)))
			})
			ui.Dynamic(func() {
				cv := a.Cleanup.Get()
				if cv == nil || len(cv.Files) == 0 {
					return
				}
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Baseline), s.Gap(10))).Children(func() {
					ui.Textf("%d 项 · %s", cv.Sum.Count, formatBytes(cv.Sum.LogicalBytes)).Style(s.Of(s.FontSize(18), s.FontWeight(s.Bold)))
					ui.Textf("预计可释放 %s（清空隔离区后）", formatBytes(cv.Sum.ReleasableBytes)).Style(mutedStyle)
				})

				// 按会话分组的摘要
				type groupInfo struct {
					id    string
					n     int
					bytes int64
				}
				var order []string
				groups := map[string]*groupInfo{}
				for _, f := range cv.Files {
					g, ok := groups[f.Session]
					if !ok {
						g = &groupInfo{id: f.Session}
						groups[f.Session] = g
						order = append(order, f.Session)
					}
					g.n++
					g.bytes += f.Size
				}
				ui.Column().Style(s.Of(s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(8), s.Overflow(s.Clip))).Children(func() {
					for i, sid := range order {
						g := groups[sid]
						border := s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Padding(7, 10))
						if i > 0 {
							border = s.Of(border, s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border))
						}
						ui.Row().Style(border).Children(func() {
							ui.Text(a.sessionLabel(sid)).Style(s.Of(s.Font("monospace"), s.FontSize(12), s.FontWeight(s.Semibold)))
							ui.Textf("%d 项", g.n).Style(s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted)))
							ui.Spacer()
							ui.Text(formatBytes(g.bytes)).Style(s.Of(s.FontSize(12), s.FontWeight(s.Semibold)))
						})
					}
				})

				if a.WeChatRunning.Get() {
					ui.Text("微信正在运行：你可以继续清理，但微信可能同时在读写文件，部分文件可能提示占用或稍后重新下载。建议先退出微信。").Style(s.Of(s.FontSize(12), s.TextColor(colWarn), s.Background(colBadgeAmberBG), s.Padding(8, 10), s.Radius(8), s.LineHeight(1.5)))
				}
				if len(cv.Sum.IncompleteGroups) > 0 {
					ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8))).Children(func() {
						ui.Text("其中包含未全选的共享文件：只清理一处不会释放空间，需同时选中全部链接。").Style(s.Of(s.FontSize(12), s.TextColor(colWarn), s.Grow(1), s.LineHeight(1.5)))
						ui.Button("选择全部链接").Style(s.Of(s.FontSize(11.5))).OnClick(func() { a.selectAllLinks() })
					})
				}
				if cv.Sum.ExternalSelected > 0 {
					ui.Text(fmt.Sprintf("有 %d 个文件在扫描范围外还有硬链接，清理它们不会释放磁盘空间。", cv.Sum.ExternalSelected)).Style(s.Of(s.FontSize(12), s.TextColor(colWarn), s.LineHeight(1.5)))
				}
				ui.Text("文件将移入隔离区，可随时还原。移入不会立即释放磁盘空间，永久删除隔离区文件后才会释放。").Style(mutedStyle)
			})

			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Justify(s.End), s.Gap(8), s.MarginTop(4))).Children(func() {
				cancel := ui.Button("取消").Style(s.Of(s.MinWidth(64)))
				cancel.OnClick(func() { a.CleanupOpen.Set(false) })
				cancel.Focus()
				ui.PrimaryButton(func() string {
					if a.WeChatRunning.Get() {
						return "仍要移入隔离区"
					}
					return "移入隔离区"
				}).Label("移入隔离区").Disabled(func() bool {
					return a.Busy.Get()
				}).OnClick(func() { a.confirmCleanup() })
			})
		})
	})
}

// ---------- 永久删除确认 ----------

func (a *App) purgeAlert() {
	ui.AlertDialog(a.PurgeOpen,
		func() string {
			b := a.batchByID(a.PurgeBatchID.Get())
			if b == nil || len(b.Items) == 0 {
				return "永久删除？"
			}
			return fmt.Sprintf("永久删除 %d 项？", len(b.Items))
		},
		func() string {
			b := a.batchByID(a.PurgeBatchID.Get())
			if b == nil {
				return "此操作不可恢复。"
			}
			return fmt.Sprintf("此操作不可恢复，将立即释放 %s 磁盘空间。批次 %s。", formatBytes(b.Bytes), b.ID)
		},
		ui.AlertButton{Label: "取消"},
		ui.AlertButton{Label: "永久删除", Destructive: true, OnClick: func() { a.confirmPurge() }},
	)
}

// ---------- 操作结果弹窗 ----------

func (a *App) resultDialog() {
	ui.Dialog(a.ResultOpen, func(panel ui.Element) {
		panel.Label("操作结果")
		ui.Column().Style(s.Of(s.Direction(s.Vertical), s.Gap(10), s.Width(500), s.MaxHeight(420))).Children(func() {
			ui.Text(func() string { return a.ResultTitle.Get() }).Style(s.Of(s.FontSize(16), s.FontWeight(s.Bold)))
			ui.ScrollView().Style(s.Of(s.MaxHeight(220), s.Grow(1))).Children(func() {
				ui.Dynamic(func() {
					for _, line := range a.ResultLines.Get() {
						ui.Text(line).Style(s.Of(s.FontSize(12.5), s.TextColor(s.Palette.TextMuted), s.LineHeight(1.55)))
					}
				})
			})
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Justify(s.End))).Children(func() {
				ui.PrimaryButton("关闭").OnClick(func() { a.ResultOpen.Set(false) })
			})
		})
	})
}

// ---------- 隔离区页 ----------

func (a *App) quarantinePage() {
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Direction(s.Vertical))).Children(func() {
		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Baseline), s.Gap(10), s.Padding(18, 20, 10, 20))).Children(func() {
			ui.Text("隔离区").Style(s.Of(s.FontSize(19), s.FontWeight(s.Bold)))
			ui.Text(func() string {
				bs := a.Batches.Get()
				if len(bs) == 0 {
					return ""
				}
				n := 0
				var bytes int64
				for _, b := range bs {
					n += len(b.Items)
					bytes += b.Bytes
				}
				return fmt.Sprintf("%d 个批次 · %d 项 · %s 待释放", len(bs), n, formatBytes(bytes))
			}).Style(mutedStyle)
		})
		ui.Box().Style(s.Of(s.Padding(0, 20, 8, 20))).Children(func() {
			ui.Text("隔离区与微信数据位于同一磁盘卷：这里的文件尚未释放磁盘空间，永久删除后才会释放；建议退出微信后再还原。").
				Style(s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Background(colBadgeBlueBG), s.Padding(8, 10), s.Radius(8), s.LineHeight(1.55)))
		})
		ui.Show(func() bool { return a.WeChatRunning.Get() }, func() {
			ui.Box().Style(s.Of(s.Padding(0, 20, 8, 20))).Children(func() {
				ui.Text("微信正在运行：仍可还原，但若微信同时生成同名文件，冲突条目会保留在隔离区。建议退出微信后再还原。").Style(s.Of(s.FontSize(12), s.TextColor(colWarn)))
			})
		})
		ui.Show(func() bool { return len(a.accountList()) > 1 }, func() {
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.Padding(0, 20, 10, 20), s.Wrap(true))).Children(func() {
				filterBtn := func(label, key string) {
					base := s.Of(s.FontSize(11.5), s.Padding(3, 10), s.Radius(7))
					ui.Button(label).Style(base, s.When(func() bool { return a.QFilter.Get() == key }, s.Of(
						s.Background(colRowSel), s.TextColor(s.Palette.Accent), s.FontWeight(s.Semibold),
					))).OnClick(func() { a.QFilter.Set(key) })
				}
				filterBtn("全部账号", "")
				for _, m := range a.accountList() {
					filterBtn(shortID(m.Root.AccountHash), m.Root.AccountHash)
				}
			})
		})
		ui.ScrollView().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Column().Style(s.Of(s.Direction(s.Vertical), s.Width(s.Fill), s.Padding(0, 20, 12, 20), s.Gap(12))).Children(func() {
				ui.Dynamic(func() {
					bs := a.Batches.Get()
					filter := a.QFilter.Get()
					shown := make([]quarantine.Batch, 0, len(bs))
					for _, b := range bs {
						if filter == "" || b.AccountHash == filter {
							shown = append(shown, b)
						}
					}
					if len(shown) == 0 {
						ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(54, 0), s.Align(s.Center), s.Gap(6))).Children(func() {
							if len(bs) == 0 {
								ui.Text("隔离区是空的").Style(s.Of(s.FontSize(14), s.FontWeight(s.Semibold)))
								ui.Text("清理的文件会先移到这里，可以还原，也可以永久删除。").Style(mutedStyle)
							} else {
								ui.Text("这个账号下没有隔离批次").Style(s.Of(s.FontSize(14), s.FontWeight(s.Semibold)))
								ui.Text("切换到「全部账号」查看其它账号的隔离文件。").Style(mutedStyle)
							}
						})
						return
					}
					for _, b := range shown {
						a.batchCard(b)
					}
				})
			})
		})
	})
}

func (a *App) batchCard(b quarantine.Batch) {
	ui.Column().Style(s.Of(
		s.Direction(s.Vertical), s.Width(s.Fill),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(10), s.Overflow(s.Clip),
		s.Background(colCard),
	)).Children(func() {
		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Padding(10, 12))).Children(func() {
			ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
				ui.Text(b.ID).Style(s.Of(s.Font("monospace"), s.FontSize(12.5), s.FontWeight(s.Semibold)))
				acct := "账号未知"
				if b.AccountHash != "" {
					acct = "账号 " + shortID(b.AccountHash)
				}
				ui.Text(fmt.Sprintf("%s · %s · %d 项 · %s · 可还原", b.CreatedAt.Local().Format("2006-01-02 15:04"), acct, len(b.Items), formatBytes(b.Bytes))).Style(TinyMuted)
			})
			ui.Button("还原此批").Disabled(func() bool { return a.Busy.Get() }).OnClick(func() { a.restoreBatch(b.ID) })
			ui.Button("永久删除…").Disabled(func() bool { return a.Busy.Get() }).OnClick(func() { a.openPurge(b.ID) })
		})
		if b.Pending > 0 {
			ui.Text(fmt.Sprintf("有 %d 个条目未完成移动或存在冲突，未计入可还原列表。", b.Pending)).Style(s.Of(s.FontSize(11.5), s.TextColor(colWarn), s.Padding(4, 12)))
		}
		if len(b.Items) == 0 {
			return
		}
		h := float32(len(b.Items)) * 30
		if h > 180 {
			h = 180
		}
		ui.List(b.Items, func(it quarantine.Item) string { return it.ID }, func(it quarantine.Item, r ui.ListRow) {
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Padding(0, 12), s.Width(s.Fill))).Children(func() {
				ui.Box().Style(s.Of(s.Width(8), s.Height(8), s.Radius(4), s.Background(categoryColor(it.Category))))
				ui.Text(it.Name).Style(s.Of(s.FontSize(12.5), s.SingleLine(true), s.Grow(1)))
				ui.Text(a.sessionLabel(it.Session) + " · " + it.Dir).Style(s.Of(s.Font("monospace"), s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true)))
				ui.Box().Style(rightCell(70)).Children(func() {
					ui.Text(formatBytes(it.Size)).Style(s.Of(s.FontSize(12), s.FontWeight(s.Semibold)))
				})
			})
		}).RowHeight(30).Style(s.Height(h), s.Width(s.Fill), s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border))
	})
}
