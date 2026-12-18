package desktop

import (
	"fmt"
	"net"
	"strconv"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/wjhdec/freerdp-cli/internal/api"
	"github.com/wjhdec/freerdp-cli/internal/model"
)

// proxiesTab is the proxies tab of the settings page: a list on the left and
// an editor on the right.
func (a *App) proxiesTab() {
	ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Stretch)).Children(func() {
		// Proxy list.
		ui.Column().Style(style.Width(240), style.NoShrink(true), style.BorderColor(style.Palette.Border), style.BorderWidth(0, 1, 0, 0)).Children(func() {
			ui.Text(a.t("newProxyHint")).Style(style.FontSize(10), style.TextColor(style.Palette.TextMuted), style.Padding(6, 8, 2))
			ui.ScrollView().Style(style.Grow(1), style.Padding(6)).Children(func() {
				if len(a.boot.Proxies) == 0 {
					ui.Text(a.t("emptyProxy")).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.Padding(8, 12))
				}
				for _, p := range a.boot.Proxies {
					proxy := p
					active := a.proxyDraft.ID == proxy.ID && proxy.ID != ""
					rowAttrs := []style.Attr{style.Height(40), style.Padding(4, 8), style.Radius(6), style.Align(style.Center), style.Cursor(style.CursorPointer)}
					if active {
						rowAttrs = append(rowAttrs, style.Background(style.Palette.Selection))
					} else {
						rowAttrs = append(rowAttrs, style.Hover(style.Background(style.Palette.SurfaceHover)))
					}
					row := ui.Row().Key("proxy:" + proxy.ID).Style(rowAttrs...)
					row.OnClick(func() { a.selectProxy(proxy) })
					row.ContextMenu(func(m *ui.Menu) {
						m.Item(a.t("remove")).OnClick(func() {
							a.confirmDeleteProxy(proxy)
						})
					})
					row.Children(func() {
						ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(1)).Children(func() {
							ui.Text(proxy.Name).Style(style.FontSize(12), style.SingleLine(true))
							ui.Textf("%s://%s:%d", proxy.Type, proxy.Host, proxy.Port).
								Style(style.FontSize(10), style.TextColor(style.Palette.TextMuted), style.SingleLine(true))
						})
					})
				}
			})
		})

		// Proxy editor.
		ui.ScrollView().Style(style.Grow(1), style.Padding(16)).Children(func() {
			ui.Column().Style(style.MaxWidth(680), style.Width(style.Fill), style.AlignSelf(style.Center), style.Gap(12)).Children(func() {
				a.section(a.t("proxyList"), func() {
					ui.Box().Style(style.Columns(style.Repeat(2, style.Fr(1))), style.GapX(16), style.GapY(12)).Children(func() {
						a.drawField(fieldRow{label: a.t("name"), plain: true}, func() {
							v := ui.NewSignal(a.proxyDraft.Name)
							ui.TextInput(v).OnChange(func() { a.proxyDraft.Name = v.Peek() })
						})
						a.drawField(fieldRow{label: a.t("proxyType"), plain: true}, func() {
							v := ui.NewSignal(a.proxyDraft.Type)
							ui.Select(v, []string{"socks5", "http"}).OnChange(func() { a.proxyDraft.Type = v.Peek() })
							ui.Text("SOCKS5 / HTTP CONNECT").Style(style.FontSize(10), style.TextColor(style.Palette.TextMuted))
						})
						a.drawField(fieldRow{label: a.t("proxyHost"), plain: true}, func() {
							v := ui.NewSignal(a.proxyDraft.Host)
							ui.TextInput(v).OnChange(func() { a.proxyDraft.Host = v.Peek() })
						})
						a.drawField(fieldRow{label: a.t("proxyPort"), plain: true}, func() {
							v := ui.NewSignal(float64(a.proxyDraft.Port))
							ui.NumberInput(v, 1, 65535, 1).OnChange(func() { a.proxyDraft.Port = int(v.Peek()) })
						})
						a.drawField(fieldRow{label: a.t("proxyUser"), plain: true}, func() {
							v := ui.NewSignal(a.proxyDraft.Username)
							ui.TextInput(v).OnChange(func() { a.proxyDraft.Username = v.Peek() })
						})
						a.drawField(fieldRow{label: a.t("proxyPassword"), plain: true}, func() {
							v := a.sigString("proxy.password", a.proxyPassword)
							ui.TextInput(v).Password(true).
								Placeholder(a.passwordHint(a.proxyDraft.PasswordRef)).
								OnChange(func() { a.proxyPassword = v.Peek() })
						})
					})
					ui.Row().Style(style.Gap(8)).Children(func() {
						ui.PrimaryButton(a.t("save")).OnClick(func() {
							a.saveProxy()
						})
						if a.proxyDraft.ID != "" {
							ui.Button(a.t("remove")).Style(style.TextColor(style.Palette.Danger)).OnClick(func() {
								a.confirmDeleteProxy(a.proxyDraft)
							})
						}
					})
				})

				a.section(a.t("testTarget"), func() {
					ui.Row().Style(style.Gap(8)).Children(func() {
						target := a.sigString("proxy.target", a.proxyTarget)
						ui.TextInput(target).Placeholder("host:port").
							OnChange(func() { a.proxyTarget = target.Peek() }).Style(style.Grow(1))
						testing := a.sigBool("proxy.testing", a.proxyTesting)
						label := a.t("test")
						if a.proxyTesting {
							label = a.t("testing")
						}
						ui.Button(label).Disabled(func() bool { return testing.Get() || a.proxyDraft.ID == "" }).OnClick(func() {
							a.testProxy()
						})
					})
					if a.proxyResult != "" {
						ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
							if a.proxyOK {
								a.pill(a.t("proxyOk"), "ok")
							} else {
								a.pill(a.t("proxyFailed"), "danger")
							}
							ui.Text(a.proxyResult).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted)).Selectable()
						})
					}
				})
			})
		})
	})
}

func (a *App) passwordHint(ref string) string {
	if ref != "" {
		return a.t("proxySavedHint")
	}
	return ""
}

func (a *App) saveProxy() {
	saved, err := a.svc.SaveProxy(api.ProxyInput{
		ID:       a.proxyDraft.ID,
		Name:     a.proxyDraft.Name,
		Type:     a.proxyDraft.Type,
		Host:     a.proxyDraft.Host,
		Port:     a.proxyDraft.Port,
		Username: a.proxyDraft.Username,
		Password: a.proxyPassword,
	})
	if err != nil {
		a.notify(err.Error(), "error")
		return
	}
	a.proxyPassword = ""
	a.setSigString("proxy.password", "")
	a.refresh()
	a.selectProxy(saved)
	a.notify(a.t("saved"), "success")
}

func (a *App) confirmDeleteProxy(p model.Proxy) {
	a.confirm(a.t("remove"), a.t("confirmDeleteProxy"), a.t("remove"), func() {
		if err := a.svc.DeleteProxy(p.ID); err != nil {
			a.notify(err.Error(), "error")
			return
		}
		a.proxyDraft = model.Proxy{Type: "socks5", Port: 1080}
		a.proxyPassword = ""
		a.setSigString("proxy.password", "")
		a.refresh()
		a.selectProxiesTab()
		a.notify(a.t("deleted"), "success")
	})
}

func (a *App) testProxy() {
	id := a.proxyDraft.ID
	if id == "" {
		a.notify(a.t("saveProxyFirst"), "error")
		return
	}
	host, port := splitTarget(a.proxyTarget)
	a.proxyTesting = true
	a.setSigBool("proxy.testing", true)
	a.proxyResult = ""
	a.proxyOK = false
	a.bump()
	win := a.window()
	go func() {
		r, err := a.svc.TestProxy(id, host, port)
		if win == nil {
			return
		}
		win.Update(func() {
			a.proxyTesting = false
			a.setSigBool("proxy.testing", false)
			defer a.bump()
			if err != nil {
				a.proxyOK = false
				a.proxyResult = err.Error()
				return
			}
			a.proxyOK = r.OK
			a.proxyResult = r.Message
			if r.OK {
				a.proxyResult = fmt.Sprintf("%s (%dms)", r.Message, r.LatencyMS)
			}
		})
	}()
}

func splitTarget(s string) (string, int) {
	if host, port, err := net.SplitHostPort(s); err == nil {
		if n, err := strconv.Atoi(port); err == nil {
			return host, n
		}
	}
	return s, 443
}
