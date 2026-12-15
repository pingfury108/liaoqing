package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/pingfury108/liaoqing/internal/wx"
)

const aliasFileVersion = 1

type aliasFile struct {
	Version  int                          `json:"version"`
	Accounts map[string]map[string]string `json:"accounts"`
}

func aliasKey(accountHash, session string) string {
	return accountHash + "\x00" + session
}

func accountHashForRoot(r wx.Root) string {
	if r.AccountHash != "" {
		return r.AccountHash
	}
	return filepath.Base(r.AccountDir)
}

func (a *App) loadAliases() {
	if a.aliasPath == "" {
		return
	}
	data, err := os.ReadFile(a.aliasPath)
	if err != nil {
		return
	}
	var f aliasFile
	if err := json.Unmarshal(data, &f); err != nil || f.Version != aliasFileVersion {
		return
	}
	for acct, sessions := range f.Accounts {
		for sess, name := range sessions {
			name = strings.TrimSpace(name)
			if name != "" {
				a.aliases[aliasKey(acct, sess)] = name
			}
		}
	}
}

func (a *App) saveAliases() error {
	f := aliasFile{Version: aliasFileVersion, Accounts: map[string]map[string]string{}}
	for key, name := range a.aliases {
		parts := strings.SplitN(key, "\x00", 2)
		if len(parts) != 2 || strings.TrimSpace(name) == "" {
			continue
		}
		if f.Accounts[parts[0]] == nil {
			f.Accounts[parts[0]] = map[string]string{}
		}
		f.Accounts[parts[0]][parts[1]] = name
	}
	data, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if err := os.MkdirAll(filepath.Dir(a.aliasPath), 0o700); err != nil {
		return err
	}
	tmp := a.aliasPath + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, a.aliasPath)
}

// aliasSignal 返回某个会话的别名信号（空串表示没有别名）。
func (a *App) aliasSignal(accountHash, session string) *ui.Signal[string] {
	key := aliasKey(accountHash, session)
	if sig, ok := a.aliasSigs[key]; ok {
		return sig
	}
	sig := ui.NewSignal(a.aliases[key])
	a.aliasSigs[key] = sig
	return sig
}

// setAlias 设置/清除别名并写入 aliases.json。
func (a *App) setAlias(accountHash, session, name string) error {
	name = strings.TrimSpace(name)
	key := aliasKey(accountHash, session)
	old, existed := a.aliases[key]
	if name == "" {
		delete(a.aliases, key)
	} else {
		a.aliases[key] = name
	}
	if err := a.saveAliases(); err != nil {
		// 落盘失败时回滚内存状态
		if existed {
			a.aliases[key] = old
		} else {
			delete(a.aliases, key)
		}
		return err
	}
	a.aliasSignal(accountHash, session).Set(name)
	return nil
}

func (a *App) openAliasDialog() {
	acct := accountHashForRoot(a.Root)
	sid := a.Session.Peek()
	if acct == "" || sid == "" {
		return
	}
	a.AliasDraft.Set(a.aliasSignal(acct, sid).Peek())
	a.AliasOpen.Set(true)
}

func (a *App) saveAliasDialog() {
	acct := accountHashForRoot(a.Root)
	sid := a.Session.Peek()
	if err := a.setAlias(acct, sid, a.AliasDraft.Peek()); err != nil {
		a.showResult("无法保存会话名称", []string{err.Error()})
		return
	}
	a.AliasOpen.Set(false)
}

// aliasDialog 是重命名会话的弹窗。
func (a *App) aliasDialog() {
	ui.Dialog(a.AliasOpen, func(panel ui.Element) {
		panel.Label("会话名称")
		ui.Column().Style(s.Of(s.Direction(s.Vertical), s.Gap(10), s.Width(400))).Children(func() {
			ui.Text("给会话起个名字").Style(s.Of(s.FontSize(16), s.FontWeight(s.Bold)))
			ui.Text("只保存在本机，不会修改微信数据；保存空名称即清除别名。").Style(mutedStyle)
			ui.TextInput(a.AliasDraft).Placeholder("例如：家人群").
				OnSubmit(a.saveAliasDialog).Label("会话别名").Focus()
			ui.Text(func() string { return "标识 " + a.Session.Get() }).Style(s.Of(s.Font("monospace"), s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true)))
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween))).Children(func() {
				ui.Button("清除别名").Disabled(func() bool { return a.AliasDraft.Get() == "" }).OnClick(func() {
					if err := a.setAlias(accountHashForRoot(a.Root), a.Session.Peek(), ""); err != nil {
						a.showResult("无法保存会话名称", []string{err.Error()})
						return
					}
					a.AliasOpen.Set(false)
				})
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Gap(8))).Children(func() {
					ui.Button("取消").OnClick(func() { a.AliasOpen.Set(false) })
					ui.PrimaryButton("保存").OnClick(a.saveAliasDialog)
				})
			})
		})
	})
}
