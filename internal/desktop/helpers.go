package desktop

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// section is a card with a title, used for every group of settings.
func (a *App) section(title string, body func()) ui.Element {
	return ui.Column().Style(s.Padding(14), s.Gap(10), s.Radius(10), s.Background(s.Palette.
		Surface), s.BorderWidth(1), s.BorderColor(s.Palette.
		Border)).Children(func() {
		if title != "" {
			ui.Text(title).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted))
		}
		body()
	})
}

// pageHeader draws the title row of a page and returns its action area.
func (a *App) pageHeader(title, subtitle string, actions func()) {
	ui.Column().Style(s.BorderColor(s.Palette.Border), s.BorderWidth(0, 0, 1, 0)).Children(func() {
		ui.Row().Style(s.Padding(12, 16), s.Gap(10), s.Align(s.Center)).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Text(title).Style(s.FontSize(16), s.FontWeight(s.Bold), s.SingleLine(true))
				if subtitle != "" {
					ui.Text(subtitle).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
				}
			})
			actions()
		})
	})
}

// pill is a small colored label.
func (a *App) pill(text, tone string) ui.Element {
	fg, bg := s.Palette.TextMuted, s.Palette.SurfaceHover
	switch tone {
	case "ok":
		fg, bg = s.Palette.Success, s.RGBA(63, 185, 80, 0.15)
	case "warn":
		fg, bg = s.Palette.Warning, s.RGBA(210, 153, 34, 0.15)
	case "danger":
		fg, bg = s.Palette.Danger, s.RGBA(248, 81, 73, 0.15)
	case "accent":
		fg, bg = s.Palette.Accent, s.RGBA(79, 140, 255, 0.15)
	}
	return ui.Row().Style(s.Padding(1, 7), s.Radius(999), s.Background(bg)).Children(func() {
		ui.Text(text).Style(s.FontSize(10), s.TextColor(fg))
	})
}

type pickOption struct {
	id    string
	label string
}

// picker is a menu button choosing one of options, for values whose label is
// not their ID, such as groups and proxies.
func (a *App) picker(current string, options []pickOption, onChoose func(string)) ui.Element {
	return ui.MenuButton(current, func(m *ui.Menu) {
		for _, o := range options {
			m.Item(o.label).Checked(o.id == current).OnClick(func() {
				onChoose(o.id)
			})
		}
	}).Style(s.MinWidth(180))
}

// fieldRow is one field of the inheritance form: its label, where the value
// comes from when not overridden, and the control or the inherited value.
type fieldRow struct {
	label      string
	source     string
	inherited  string
	overridden bool
	plain      bool
	onOverride func()
	onReset    func()
}

func (a *App) drawField(f fieldRow, control func()) {
	ui.Column().Style(s.Gap(4)).Children(func() {
		ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Height(20)).Children(func() {
			ui.Text(f.label).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted))
			if !f.plain && !f.overridden && f.source != "" {
				a.pill(a.t("inherited")+" "+f.source, "")
			}
			if !f.plain {
				if f.overridden {
					button := ui.Button(a.t("resetInherit")).
						Label(a.t("resetInherit")+" "+f.label).
						Style(s.Padding(1, 7), s.Radius(5), s.FontSize(10))
					button.OnClick(func() {
						if f.onReset != nil {
							f.onReset()
						}
						a.bump()
					})
				} else {
					button := ui.Button(a.t("override")).
						Label(a.t("override")+" "+f.label).
						Style(s.Padding(1, 7), s.Radius(5), s.FontSize(10))
					button.OnClick(func() {
						if f.onOverride != nil {
							f.onOverride()
						}
						a.bump()
					})
				}
			}
			ui.Spacer()
		})
		if f.plain || f.overridden {
			control()
			return
		}
		ui.Row().Style(s.Padding(6, 10), s.Radius(6), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.BorderStyle(s.Dashed)).Children(func() {
			text := f.inherited
			if text == "" {
				text = a.t("none")
			}
			ui.Text(text).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
		})
	})
}

func optString(v string) string {
	if v == "" {
		return "—"
	}
	return v
}

func joinArgs(args []string) string {
	if len(args) == 0 {
		return "—"
	}
	return strings.Join(args, "\n")
}

func fmtInt(v int) string { return fmt.Sprintf("%d", v) }

func (a *App) onOff(v bool) string {
	if v {
		return a.t("on")
	}
	return a.t("off")
}

// Signals bound to input controls live on App so they survive view rebuilds.
// Helpers create them once and keep the value in sync with the plain fields
// the business logic uses.
func (a *App) sigString(key, init string) *ui.Signal[string] {
	if v, ok := a.sigs[key]; ok {
		return v.(*ui.Signal[string])
	}
	s := ui.NewSignal(init)
	a.sigs[key] = s
	return s
}

func (a *App) sigBool(key string, init bool) *ui.Signal[bool] {
	if v, ok := a.sigs[key]; ok {
		return v.(*ui.Signal[bool])
	}
	s := ui.NewSignal(init)
	a.sigs[key] = s
	return s
}

func (a *App) sigInt(key string, init int) *ui.Signal[int] {
	if v, ok := a.sigs[key]; ok {
		return v.(*ui.Signal[int])
	}
	s := ui.NewSignal(init)
	a.sigs[key] = s
	return s
}

func (a *App) setSigString(key, v string)    { a.sigString(key, v).Set(v) }
func (a *App) setSigBool(key string, v bool) { a.sigBool(key, v).Set(v) }
