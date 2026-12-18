package desktop

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/wjhdec/freerdp-cli/internal/api"
	"github.com/wjhdec/freerdp-cli/internal/model"
)

func (a *App) startConnect(conn model.Connection) {
	view, err := a.svc.EffectiveFor(conn.ID)
	if err != nil {
		a.notify(err.Error(), "error")
		return
	}
	if !view.HasPassword {
		a.connectConn = conn
		a.connectPassword = ""
		a.connectRemember = true
		a.connectOpen = true
		a.bump()
		return
	}
	a.doConnect(conn, "", false)
}

func (a *App) doConnect(conn model.Connection, password string, remember bool) {
	a.connecting = true
	win := a.window()
	go func() {
		res, err := a.svc.Connect(api.ConnectRequest{
			ConnectionID: conn.ID,
			Password:     password,
			Remember:     remember,
		})
		if win == nil {
			return
		}
		win.Update(func() {
			a.connecting = false
			if err != nil {
				a.notify(err.Error(), "error")
				return
			}
			// Session state comes from SessionUpdated: Connect returns the
			// start snapshot, which may be stale by the time we are back on
			// the UI thread. Merging it here can undo an exit event.
			if res.Warning != "" {
				a.notify(res.Warning, "warning")
			} else {
				a.notify(a.t("sessionStarted")+conn.Name, "success")
			}
		})
	}()
}

func (a *App) connectDialog() {
	open := ui.NewSignal(a.connectOpen)
	ui.Dialog(open, func(panel ui.Element) {
		ui.Column().Style(s.Gap(12), s.MinWidth(360)).Children(func() {
			ui.Text(a.t("connectTitle")+" "+a.connectConn.Name).Style(s.FontSize(16), s.FontWeight(s.Bold))
			ui.Textf("%s:%d · %s", a.connectConn.Host, portOr(a.connectConn.Port), a.t("connectHint")).
				Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			password := ui.NewSignal(a.connectPassword)
			remember := ui.NewSignal(a.connectRemember)
			submit := func() {
				pw, rem := password.Peek(), remember.Peek()
				a.connectOpen = false
				a.connectPassword = ""
				a.connectRemember = rem
				a.bump()
				a.doConnect(a.connectConn, pw, rem)
			}
			ui.Field(a.t("password"), func() {
				ui.TextInput(password).Password(true).
					Placeholder(a.t("passwordPlaceholder")).OnSubmit(submit).AutoFocus()
			})
			ui.Checkbox(remember, a.t("rememberPassword"))
			ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
				ui.Button(a.t("cancel")).OnClick(func() {
					a.connectOpen = false
					a.connectPassword = ""
					a.bump()
				})
				label := a.t("justConnect")
				if a.connectRemember {
					label = a.t("connectAndRemember")
				}
				ui.PrimaryButton(label).OnClick(submit)
			})
		})
	})
}

func (a *App) confirmDialog() {
	open := ui.NewSignal(a.confirmOpen)
	ui.AlertDialog(open, a.confirmTitle, a.confirmMessage,
		ui.AlertButton{Label: a.confirmButton, OnClick: func() {
			action := a.confirmAction
			a.confirmAction = nil
			a.confirmOpen = false
			if action != nil {
				action()
			}
			a.bump()
		}},
		ui.AlertButton{Label: a.t("cancel")},
	)
}

func portOr(p int) int {
	if p == 0 {
		return 3389
	}
	return p
}
