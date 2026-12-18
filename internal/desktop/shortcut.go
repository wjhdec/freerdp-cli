package desktop

import (
	"errors"
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/wjhdec/freerdp-cli/internal/api"
	"github.com/wjhdec/freerdp-cli/internal/model"
)

// QueueConnect opens a connection as soon as the catalog is loaded, or right
// away when it already is. It is safe to call from any goroutine and is used
// by --connect and by the second instance of the app.
func (a *App) QueueConnect(id string) {
	id = strings.TrimSpace(id)
	if id == "" {
		return
	}
	if win := a.window(); win != nil {
		win.Update(func() { a.openConnection(id) })
		return
	}
	a.setPendingConnect(id)
}

func (a *App) setPendingConnect(id string) {
	a.mu.Lock()
	a.pendingConnect = id
	a.mu.Unlock()
}

func (a *App) takePendingConnect() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	id := a.pendingConnect
	a.pendingConnect = ""
	return id
}

// openConnection selects a connection and starts it, or reports that the
// shortcut points at a connection that no longer exists.
func (a *App) openConnection(id string) {
	if !a.loaded {
		a.setPendingConnect(id)
		return
	}
	found := a.findConnection(id)
	if !found.found() {
		a.notify(a.t("connectionMissing")+" "+id, "error")
		return
	}
	a.loadConnection(id)
	a.startConnect(found.value)
}

func (a *App) openShortcutDialog(conn model.Connection) {
	a.shortcutConn = conn
	a.shortcutName = conn.Name
	a.shortcutLocation = "desktop"
	a.shortcutBusy = false
	a.shortcutOpen = true
	a.bump()
}

func (a *App) shortcutLocationLabel() string {
	if a.shortcutLocation == "menu" {
		return a.t("shortcutMenu")
	}
	return a.t("shortcutDesktop")
}

func (a *App) shortcutDialog() {
	open := ui.NewSignal(a.shortcutOpen)
	ui.Dialog(open, func(panel ui.Element) {
		ui.Column().Style(s.Gap(12), s.MinWidth(360)).Children(func() {
			ui.Text(a.t("shortcutTitle")).Style(s.FontSize(16), s.FontWeight(s.Bold))
			ui.Textf("%s · %s:%d", a.shortcutConn.Name, a.shortcutConn.Host, portOr(a.shortcutConn.Port)).
				Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
			name := ui.NewSignal(a.shortcutName)
			ui.Field(a.t("shortcutName"), func() {
				ui.TextInput(name).AutoFocus().OnChange(func() { a.shortcutName = name.Peek() })
			})
			ui.Field(a.t("shortcutLocation"), func() {
				a.picker(a.shortcutLocationLabel(), []pickOption{
					{id: "desktop", label: a.t("shortcutDesktop")},
					{id: "menu", label: a.t("shortcutMenu")},
				}, func(id string) {
					a.shortcutLocation = id
					a.bump()
				})
			})
			ui.Text(a.t("shortcutHint")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
				ui.Button(a.t("cancel")).OnClick(func() {
					a.shortcutOpen = false
					a.bump()
				})
				label := a.t("createShortcut")
				if a.shortcutBusy {
					label = a.t("shortcutCreating")
				}
				button := ui.PrimaryButton(label).Disabled(a.shortcutBusy || strings.TrimSpace(a.shortcutName) == "")
				button.OnClick(func() {
					a.createShortcut(false)
				})
			})
		})
	})
}

func (a *App) createShortcut(overwrite bool) {
	if a.shortcutBusy {
		return
	}
	conn := a.shortcutConn
	req := api.ShortcutRequest{
		ConnectionID: conn.ID,
		Name:         strings.TrimSpace(a.shortcutName),
		Comment:      fmt.Sprintf("%s · %s:%d", conn.Name, conn.Host, portOr(conn.Port)),
		Location:     a.shortcutLocation,
		Overwrite:    overwrite,
	}
	a.shortcutBusy = true
	a.bump()
	win := a.window()
	go func() {
		res, err := a.svc.CreateShortcut(req)
		if win == nil {
			return
		}
		win.Update(func() {
			a.shortcutBusy = false
			defer a.bump()
			if errors.Is(err, api.ErrShortcutExists) {
				// Close this dialog before the confirmation, so only one
				// modal is on screen.
				a.shortcutOpen = false
				a.confirm(a.t("overwriteShortcut"), a.t("overwriteShortcutMessage"), a.t("overwrite"), func() {
					a.createShortcut(true)
				})
				return
			}
			if err != nil {
				a.notify(err.Error(), "error")
				return
			}
			a.shortcutOpen = false
			message := a.t("shortcutCreated") + " " + res.Path
			if res.Warning != "" {
				a.notify(message+" · "+res.Warning, "warning")
				return
			}
			a.notify(message, "success")
		})
	}()
}
