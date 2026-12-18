package desktop

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/wjhdec/freerdp-cli/internal/config"
	"github.com/wjhdec/freerdp-cli/internal/model"
)

func (a *App) connectionView() {
	title := a.conn.Name
	if title == "" {
		title = a.conn.Host
	}
	port := a.conn.Port
	if port == 0 {
		port = 3389
	}

	dirty := a.sigBool("conn.dirty", a.connDirty)
	a.pageHeader(title, fmt.Sprintf("%s:%d", a.conn.Host, port), func() {
		ui.Show(dirty.Get, func() { a.pill(a.t("unsaved"), "warn") })
		if a.connectionRunning(a.conn.ID) {
			a.pill(a.t("running"), "ok")
		}
		ui.Button(a.t("duplicate")).OnClick(func() {
			a.duplicateConnection(a.conn.ID)
		})
		ui.Button(a.t("shortcut")).OnClick(func() {
			a.openShortcutDialog(a.conn)
		})
		ui.Button(a.t("remove")).Style(s.TextColor(s.Palette.Danger)).OnClick(func() {
			a.confirmDeleteConnection(a.conn)
		})
		ui.Button(a.t("save")).Disabled(func() bool { return !dirty.Get() }).OnClick(func() {
			a.saveConnection()
		})
		ui.PrimaryButton(a.t("connect")).Disabled(a.connecting).OnClick(func() {
			a.startConnect(a.conn)
		})
	})

	ui.ScrollView().Style(s.Grow(1), s.Padding(16)).Children(func() {
		ui.Column().Style(s.MaxWidth(980), s.Width(s.Fill), s.AlignSelf(s.Center), s.Gap(12)).Children(func() {
			if len(a.connView.Warnings) > 0 {
				a.section(a.t("warnings"), func() {
					for _, w := range a.connView.Warnings {
						ui.Text("• "+w).Style(s.FontSize(11), s.TextColor(s.Palette.Warning)).Selectable()
					}
				})
			}

			a.section(a.t("basic"), func() {
				ui.Box().Style(s.Columns(s.Repeat(2, s.Fr(1))), s.GapX(16), s.GapY(12)).Children(func() {
					a.drawField(fieldRow{label: a.t("name"), plain: true}, func() {
						name := ui.NewSignal(a.conn.Name)
						ui.TextInput(name).OnChange(func() {
							a.conn.Name = name.Peek()
							a.connDirty = true
							dirty.Set(true)
						})
					})
					a.drawField(fieldRow{label: a.t("host"), plain: true}, func() {
						host := ui.NewSignal(a.conn.Host)
						ui.TextInput(host).OnChange(func() {
							a.conn.Host = host.Peek()
							a.connDirty = true
							a.resolvePending = true
							dirty.Set(true)
						})
					})
					a.drawField(fieldRow{label: a.t("port"), plain: true}, func() {
						v := ui.NewSignal(float64(port))
						ui.NumberInput(v, 1, 65535, 1).OnChange(func() {
							a.conn.Port = int(v.Peek())
							a.connDirty = true
							a.resolvePending = true
							dirty.Set(true)
						})
					})
					a.drawField(fieldRow{label: a.t("moveTo"), plain: true}, func() {
						a.picker(a.groupName(a.conn.GroupID), a.groupOptions(""), func(id string) {
							a.conn.GroupID = id
							a.connDirty = true
							a.resolvePending = true
							dirty.Set(true)
							a.bump()
						})
					})
				})
			})

			a.section(a.t("credentials"), func() {
				form := &settingsForm{a: a, prov: a.connView.Provenance, changed: func() {
					a.markDirty(dirty, &a.connDirty)
				}}
				ui.Box().Style(s.Columns(s.Repeat(2, s.Fr(1))), s.GapX(16), s.GapY(12)).Children(func() {
					form.str("username", config.FieldUsername, &a.conn.Settings.Username, a.connView.Effective.Username)
					form.str("domain", config.FieldDomain, &a.conn.Settings.Domain, a.connView.Effective.Domain)
				})
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					if a.connHasPassword {
						a.pill(a.t("passwordStored"), "ok")
					} else {
						a.pill(a.t("passwordNotStored"), "warn")
					}
					ui.Spacer()
					if a.connHasPassword {
						ui.Button(a.t("clearPassword")).OnClick(func() {
							if err := a.svc.ClearConnectionPassword(a.conn.ID); err != nil {
								a.notify(err.Error(), "error")
							} else {
								a.setSigString("conn.password", "")
								a.resolveConnection()
								a.notify(a.t("deleted"), "success")
							}
						})
					}
				})
				ui.Row().Style(s.Gap(8)).Children(func() {
					pw := a.sigString("conn.password", a.connPassword)
					ui.TextInput(pw).Password(true).
						Placeholder(a.t("passwordPlaceholder")).
						OnChange(func() { a.connPassword = pw.Peek() }).Style(s.Grow(1))
					ui.Button(a.t("savePassword")).Disabled(func() bool { return pw.Get() == "" }).OnClick(func() {
						if err := a.svc.SaveConnectionPassword(a.conn.ID, a.connPassword); err != nil {
							a.notify(err.Error(), "error")
						} else {
							a.connPassword = ""
							a.setSigString("conn.password", "")
							a.resolveConnection()
							a.notify(a.t("saved"), "success")
						}
					})
				})
			})

			a.section(a.t("environment"), func() {
				ui.Text(a.t("connectionHint")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
				a.settingsEditor(&a.conn.Settings, a.connView.Effective, a.connView.Provenance, false, func() {
					a.markDirty(dirty, &a.connDirty)
				}, config.FieldPort, config.FieldUsername, config.FieldDomain)
			})

			a.section(a.t("preview"), func() {
				ui.Box().Style(s.Columns(s.Repeat(3, s.Fr(1))), s.GapX(12), s.GapY(4)).Children(func() {
					a.info(a.t("username"), optString(a.connView.Effective.Username))
					a.info(a.t("domain"), optString(a.connView.Effective.Domain))
					a.info(a.t("port"), fmtInt(a.connView.Effective.Port))
					a.info(a.t("proxyMode"), a.describeProxyRef(a.connView.Effective.Proxy, a.boot.Proxies))
					a.info(a.t("resolution"), a.describeResolution(a.connView.Effective.Resolution))
					a.info(a.t("clipboard"), string(a.connView.Effective.Clipboard))
				})
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Text(a.t("clientArgs")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
					ui.Spacer()
					label := a.t("expand")
					if a.connShowArgs {
						label = a.t("collapse")
					}
					ui.Button(label).Style(s.Padding(1, 7), s.Radius(5), s.FontSize(10)).OnClick(func() {
						a.connShowArgs = !a.connShowArgs
						a.bump()
					})
				})
				if a.connShowArgs {
					args := joinArgs(a.connView.Args)
					ui.Row().Style(s.Padding(8), s.Radius(6), s.Background(s.Palette.SurfacePressed), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Children(func() {
						ui.Text(args).Style(s.Font("monospace"), s.FontSize(10), s.TextColor(s.Palette.Text)).Selectable()
					})
				}
			})
		})
	})
}

func (a *App) info(label, value string) {
	ui.Row().Style(s.Padding(2, 6), s.Radius(4), s.Background(s.Palette.SurfaceHover), s.Gap(6)).Children(func() {
		ui.Text(label).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
		ui.Text(value).Style(s.FontSize(10), s.TextColor(s.Palette.Text), s.SingleLine(true), s.Grow(1))
	})
}

// groupOptions lists the root and every group, indented by depth, for the
// group picker. skip is left out, so that a group may not become its own
// parent.
func (a *App) groupOptions(skip string) []pickOption {
	opts := []pickOption{{id: "", label: a.t("rootGroup")}}
	var walk func(parent string, depth int)
	walk = func(parent string, depth int) {
		var children []model.Group
		for _, g := range a.boot.Groups {
			if g.ParentID == parent && g.ID != skip {
				children = append(children, g)
			}
		}
		for i := 0; i < len(children); i++ {
			for j := i + 1; j < len(children); j++ {
				if children[j].Sort < children[i].Sort ||
					(children[j].Sort == children[i].Sort && children[j].Name < children[i].Name) {
					children[i], children[j] = children[j], children[i]
				}
			}
		}
		for _, g := range children {
			opts = append(opts, pickOption{
				id:    g.ID,
				label: strings.Repeat("　", depth) + g.Name,
			})
			walk(g.ID, depth+1)
		}
	}
	walk("", 0)
	return opts
}
