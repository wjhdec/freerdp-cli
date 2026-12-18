package desktop

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/wjhdec/freerdp-cli/internal/config"
	"github.com/wjhdec/freerdp-cli/internal/model"
)

type settingsForm struct {
	a       *App
	s       *model.Settings
	eff     config.Effective
	prov    config.Provenance
	plain   bool
	hide    map[string]bool
	changed func()
}

// settingsEditor renders one layer of settings. plain edits every field
// directly, as the workspace defaults do; otherwise every field can inherit
// from the layers above it. Keys in hide are left to the caller.
func (a *App) settingsEditor(s *model.Settings, eff config.Effective, prov config.Provenance, plain bool, changed func(), hide ...string) {
	f := &settingsForm{a: a, s: s, eff: eff, prov: prov, plain: plain, changed: changed, hide: map[string]bool{}}
	for _, k := range hide {
		f.hide[k] = true
	}
	if plain {
		ensurePlainSettings(s, eff)
		f.plainGrid()
		return
	}
	ui.Box().Style(style.Columns(style.Repeat(2, style.Fr(1))), style.GapX(16), style.GapY(14)).Children(func() {
		f.proxy()
		f.str("username", config.FieldUsername, &s.Username, eff.Username)
		f.str("domain", config.FieldDomain, &s.Domain, eff.Domain)
		f.integer("port", config.FieldPort, &s.Port, eff.Port, 1, 65535, 1)
		f.resolution()
		f.integer("colorDepth", config.FieldColorDepth, &s.ColorDepth, eff.ColorDepth, 8, 64, 8)
		f.enum("security", config.FieldSecurity, &s.Security, eff.Security,
			[]string{string(model.SecurityAuto), string(model.SecurityNLA), string(model.SecurityTLS), string(model.SecurityRDP), string(model.SecurityExt)})
		f.enum("certPolicy", config.FieldCertPolicy, &s.CertPolicy, eff.CertPolicy,
			[]string{string(model.CertTOFU), string(model.CertIgnore), string(model.CertDeny)})
		f.enum("clipboard", config.FieldClipboard, &s.Clipboard, eff.Clipboard,
			[]string{string(model.ClipboardBoth), string(model.ClipboardToRemote), string(model.ClipboardFromRemote), string(model.ClipboardOff)})
		f.enum("audio", config.FieldAudio, &s.Audio, eff.Audio,
			[]string{string(model.AudioLocal), string(model.AudioOff)})
		f.boolean("multiMonitor", config.FieldMultiMonitor, &s.MultiMonitor, eff.MultiMonitor)
		f.smartSizing()
		f.boolean("dynamicResize", config.FieldDynamicResize, &s.DynamicResize, eff.DynamicResize)
		f.boolean("autoReconnect", config.FieldAutoReconnect, &s.AutoReconnect, eff.AutoReconnect)
		f.autoEnglishIME()
		f.boolean("adminSession", config.FieldAdminSession, &s.AdminSession, eff.AdminSession)
		f.integer("timeout", config.FieldTimeoutMS, &s.TimeoutMS, eff.TimeoutMS, 0, 600000, 1000)
		f.networkType()

		ui.Column().Style(style.ColumnSpan(2)).Children(func() { f.gateway() })
		ui.Column().Style(style.ColumnSpan(2)).Children(func() { f.drives() })
		ui.Column().Style(style.ColumnSpan(2)).Children(func() { f.extraArgs() })
		ui.Column().Style(style.ColumnSpan(2)).Children(func() { f.env() })
	})
}

// plainGrid is the workspace form: no inheritance controls.
func (f *settingsForm) plainGrid() {
	ui.Box().Style(style.Columns(style.Repeat(2, style.Fr(1))), style.GapX(16), style.GapY(14)).Children(func() {
		f.str("username", "", &f.s.Username, f.eff.Username)
		f.str("domain", "", &f.s.Domain, f.eff.Domain)
		f.integer("port", "", &f.s.Port, f.eff.Port, 1, 65535, 1)
		f.resolution()
		f.integer("colorDepth", "", &f.s.ColorDepth, f.eff.ColorDepth, 8, 64, 8)
		f.enum("security", "", &f.s.Security, f.eff.Security,
			[]string{string(model.SecurityAuto), string(model.SecurityNLA), string(model.SecurityTLS), string(model.SecurityRDP), string(model.SecurityExt)})
		f.enum("certPolicy", "", &f.s.CertPolicy, f.eff.CertPolicy,
			[]string{string(model.CertTOFU), string(model.CertIgnore), string(model.CertDeny)})
		f.enum("clipboard", "", &f.s.Clipboard, f.eff.Clipboard,
			[]string{string(model.ClipboardBoth), string(model.ClipboardToRemote), string(model.ClipboardFromRemote), string(model.ClipboardOff)})
		f.enum("audio", "", &f.s.Audio, f.eff.Audio,
			[]string{string(model.AudioLocal), string(model.AudioOff)})
		f.boolean("multiMonitor", "", &f.s.MultiMonitor, f.eff.MultiMonitor)
		f.smartSizing()
		f.boolean("dynamicResize", "", &f.s.DynamicResize, f.eff.DynamicResize)
		f.boolean("autoReconnect", "", &f.s.AutoReconnect, f.eff.AutoReconnect)
		f.autoEnglishIME()
		f.boolean("adminSession", "", &f.s.AdminSession, f.eff.AdminSession)
		f.integer("timeout", "", &f.s.TimeoutMS, f.eff.TimeoutMS, 0, 600000, 1000)
		f.networkType()
		ui.Column().Style(style.ColumnSpan(2)).Children(func() { f.proxy() })
		ui.Column().Style(style.ColumnSpan(2)).Children(func() { f.gateway() })
		ui.Column().Style(style.ColumnSpan(2)).Children(func() { f.drives() })
		ui.Column().Style(style.ColumnSpan(2)).Children(func() { f.extraArgs() })
		ui.Column().Style(style.ColumnSpan(2)).Children(func() { f.env() })
	})
}

func (f *settingsForm) source(key string) string {
	if key == "" {
		return ""
	}
	return f.prov[key]
}

func (f *settingsForm) row(label, key, inherited string, overridden bool, onOverride, onReset func(), control func()) {
	if f.hide[key] {
		return
	}
	f.a.drawField(fieldRow{
		label:      f.a.t(label),
		source:     f.source(key),
		inherited:  inherited,
		overridden: overridden || f.plain,
		plain:      f.plain,
		onOverride: onOverride,
		onReset:    onReset,
	}, control)
}

func (f *settingsForm) str(label, key string, p **string, eff string) {
	overridden := *p != nil
	f.row(label, key, optString(eff), overridden, func() {
		v := eff
		*p = &v
		f.changed()
	}, func() {
		*p = nil
		f.changed()
	}, func() {
		if *p == nil {
			return
		}
		v := ui.NewSignal(**p)
		ui.TextInput(v).OnChange(func() {
			**p = v.Peek()
			f.changed()
		})
	})
}

func (f *settingsForm) integer(label, key string, p **int, eff int, lo, hi, step float64) {
	overridden := *p != nil
	f.row(label, key, fmtInt(eff), overridden, func() {
		v := eff
		*p = &v
		f.changed()
	}, func() {
		*p = nil
		f.changed()
	}, func() {
		if *p == nil {
			return
		}
		v := ui.NewSignal(float64(**p))
		ui.NumberInput(v, lo, hi, step).OnChange(func() {
			**p = int(math.Round(v.Peek()))
			f.changed()
		})
	})
}

func (f *settingsForm) boolean(label, key string, p **bool, eff bool) {
	overridden := *p != nil
	f.row(label, key, f.a.onOff(eff), overridden, func() {
		v := eff
		*p = &v
		f.changed()
	}, func() {
		*p = nil
		f.changed()
	}, func() {
		if *p == nil {
			return
		}
		v := ui.NewSignal(**p)
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			ui.Switch(v, "").OnChange(func() {
				**p = v.Peek()
				f.changed()
			})
			ui.Text(func() string { return f.a.onOff(v.Get()) }).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
		})
	})
}

// autoEnglishIME renders the input method switch with a hint. The SDL client
// cannot sync IME state with the remote side, so a local CJK IME must be
// avoided while a session runs.
func (f *settingsForm) autoEnglishIME() {
	key := ""
	if !f.plain {
		key = config.FieldAutoEnglishIME
	}
	overridden := f.s.AutoEnglishIME != nil
	f.row("autoEnglishIME", key, f.a.onOff(f.eff.AutoEnglishIME), overridden, func() {
		v := f.eff.AutoEnglishIME
		f.s.AutoEnglishIME = &v
		f.changed()
	}, func() {
		f.s.AutoEnglishIME = nil
		f.changed()
	}, func() {
		if f.s.AutoEnglishIME == nil {
			return
		}
		v := ui.NewSignal(*f.s.AutoEnglishIME)
		ui.Column().Style(style.Gap(4)).Children(func() {
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				ui.Switch(v, "").OnChange(func() {
					*f.s.AutoEnglishIME = v.Peek()
					f.changed()
				})
				ui.Text(func() string { return f.a.onOff(v.Get()) }).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			})
			ui.Text(f.a.t("autoEnglishIMEHint")).Style(style.FontSize(10), style.TextColor(style.Palette.TextMuted))
		})
	})
}

// smartSizing renders the local-scaling switch with a hint, because it is
// easy to confuse with "resize remote desktop with window": the hint explains
// that local scaling only applies to windowed fixed/percent sessions and
// wins over dynamic resolution.
func (f *settingsForm) smartSizing() {
	overridden := f.s.SmartSizing != nil
	key := ""
	if !f.plain {
		key = config.FieldSmartSizing
	}
	f.row("smartSizing", key, f.a.onOff(f.eff.SmartSizing), overridden, func() {
		v := f.eff.SmartSizing
		f.s.SmartSizing = &v
		f.changed()
	}, func() {
		f.s.SmartSizing = nil
		f.changed()
	}, func() {
		if f.s.SmartSizing == nil {
			return
		}
		v := ui.NewSignal(*f.s.SmartSizing)
		ui.Column().Style(style.Gap(4)).Children(func() {
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				ui.Switch(v, "").OnChange(func() {
					*f.s.SmartSizing = v.Peek()
					f.changed()
				})
				ui.Text(func() string { return f.a.onOff(v.Get()) }).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			})
			ui.Text(f.a.t("smartSizingHint")).Style(style.FontSize(10), style.TextColor(style.Palette.TextMuted))
		})
	})
}

func (f *settingsForm) enum[T ~string](label, key string, p **T, eff T, options []string) {
	overridden := *p != nil
	f.row(label, key, string(eff), overridden, func() {
		v := eff
		*p = &v
		f.changed()
	}, func() {
		*p = nil
		f.changed()
	}, func() {
		if *p == nil {
			return
		}
		v := ui.NewSignal(string(**p))
		ui.Select(v, options).OnChange(func() {
			**p = T(v.Peek())
			f.changed()
		})
	})
}

func (f *settingsForm) networkType() {
	overridden := f.s.NetworkType != nil
	f.row("networkType", config.FieldNetworkType, optString(f.eff.NetworkType), overridden, func() {
		v := f.eff.NetworkType
		f.s.NetworkType = &v
		f.changed()
	}, func() {
		f.s.NetworkType = nil
		f.changed()
	}, func() {
		if f.s.NetworkType == nil {
			return
		}
		v := ui.NewSignal(*f.s.NetworkType)
		ui.Select(v, []string{"auto", "lan", "broadband-high", "broadband", "wan", "modem"}).OnChange(func() {
			*f.s.NetworkType = v.Peek()
			f.changed()
		})
	})
}

func (f *settingsForm) proxy() {
	overridden := f.s.Proxy != nil
	eff := f.eff.Proxy
	f.row("proxyMode", config.FieldProxy, f.a.describeProxyRef(eff, f.a.boot.Proxies), overridden, func() {
		v := eff
		f.s.Proxy = &v
		f.changed()
	}, func() {
		f.s.Proxy = nil
		f.changed()
	}, func() {
		cur := "inherit"
		switch {
		case f.s.Proxy != nil && f.s.Proxy.Mode == model.ProxyUse:
			cur = f.s.Proxy.ID
		case f.s.Proxy != nil && f.s.Proxy.Mode == model.ProxyNone:
			cur = "none"
		}
		opts := []pickOption{{id: "inherit", label: f.a.t("proxyInherit")}, {id: "none", label: f.a.t("proxyNone")}}
		for _, p := range f.a.boot.Proxies {
			opts = append(opts, pickOption{id: p.ID, label: fmt.Sprintf("%s (%s://%s:%d)", p.Name, p.Type, p.Host, p.Port)})
		}
		f.a.picker(describeProxyChoice(cur, f.a.boot.Proxies, f.a), opts, func(id string) {
			switch id {
			case "inherit":
				f.s.Proxy = &model.ProxyRef{Mode: model.ProxyInherit}
			case "none":
				f.s.Proxy = &model.ProxyRef{Mode: model.ProxyNone}
			default:
				f.s.Proxy = &model.ProxyRef{Mode: model.ProxyUse, ID: id}
			}
			f.changed()
		})
	})
}

func (f *settingsForm) resolution() {
	overridden := f.s.Resolution != nil
	eff := f.eff.Resolution
	f.row("resolution", config.FieldResolution, f.a.describeResolution(eff), overridden, func() {
		v := eff
		f.s.Resolution = &v
		f.changed()
	}, func() {
		f.s.Resolution = nil
		f.changed()
	}, func() {
		if f.s.Resolution == nil {
			return
		}
		r := f.s.Resolution
		ui.Column().Style(style.Gap(6)).Children(func() {
			mode := ui.NewSignal(string(r.Mode))
			ui.Select(mode, []string{
				string(model.ResolutionFixed), string(model.ResolutionDynamic),
				string(model.ResolutionPercent), string(model.ResolutionFullscreen),
			}).OnChange(func() {
				r.Mode = model.ResolutionMode(mode.Peek())
				f.s.Resolution = r
				f.changed()
				f.a.bump()
			})
			switch r.Mode {
			case model.ResolutionFixed, model.ResolutionDynamic:
				ui.Row().Style(style.Gap(6)).Children(func() {
					w := ui.NewSignal(float64(r.Width))
					h := ui.NewSignal(float64(r.Height))
					ui.NumberInput(w, 200, 16384, 1).OnChange(func() {
						r.Width = int(w.Peek())
						f.s.Resolution = r
						f.changed()
					})
					ui.Text("×").Style(style.TextColor(style.Palette.TextMuted))
					ui.NumberInput(h, 200, 16384, 1).OnChange(func() {
						r.Height = int(h.Peek())
						f.s.Resolution = r
						f.changed()
					})
				})
			case model.ResolutionPercent:
				p := ui.NewSignal(float64(r.Percent))
				ui.NumberInput(p, 10, 400, 5).OnChange(func() {
					r.Percent = int(p.Peek())
					f.s.Resolution = r
					f.changed()
				})
			}
		})
	})
}

func (f *settingsForm) gateway() {
	overridden := f.s.Gateway != nil
	inherited := f.a.t("none")
	if f.eff.Gateway != nil && f.eff.Gateway.Host != "" {
		inherited = f.eff.Gateway.Host
	}
	f.row("gateway", config.FieldGateway, inherited, overridden, func() {
		v := model.Gateway{}
		if f.eff.Gateway != nil {
			v = *f.eff.Gateway
		}
		f.s.Gateway = &v
		f.changed()
	}, func() {
		f.s.Gateway = nil
		f.changed()
	}, func() {
		if f.s.Gateway == nil {
			ui.Button(f.a.t("enableGateway")).OnClick(func() {
				f.s.Gateway = &model.Gateway{}
				f.changed()
				f.a.bump()
			})
			return
		}
		gw := f.s.Gateway
		ui.Box().Style(style.Columns(style.Repeat(2, style.Fr(1))), style.Gap(10)).Children(func() {
			f.a.drawField(fieldRow{label: f.a.t("gatewayHost"), overridden: true, plain: true}, func() {
				v := ui.NewSignal(gw.Host)
				ui.TextInput(v).OnChange(func() {
					gw.Host = v.Peek()
					f.changed()
				})
			})
			f.a.drawField(fieldRow{label: f.a.t("gatewayPort"), overridden: true, plain: true}, func() {
				v := ui.NewSignal(float64(gw.Port))
				ui.NumberInput(v, 0, 65535, 1).OnChange(func() {
					gw.Port = int(v.Peek())
					f.changed()
				})
			})
			f.a.drawField(fieldRow{label: f.a.t("gatewayUser"), overridden: true, plain: true}, func() {
				v := ui.NewSignal(gw.Username)
				ui.TextInput(v).OnChange(func() {
					gw.Username = v.Peek()
					f.changed()
				})
			})
			f.a.drawField(fieldRow{label: f.a.t("gatewayDomain"), overridden: true, plain: true}, func() {
				v := ui.NewSignal(gw.Domain)
				ui.TextInput(v).OnChange(func() {
					gw.Domain = v.Peek()
					f.changed()
				})
			})
		})
	})
}

func (f *settingsForm) drives() {
	overridden := f.s.Drives != nil && len(*f.s.Drives) > 0
	inherited := f.a.describeDrives(f.eff.Drives)
	f.row("drives", config.FieldDrives, inherited, overridden, func() {
		v := append([]model.DriveMap(nil), f.eff.Drives...)
		f.s.Drives = &v
		f.changed()
	}, func() {
		f.s.Drives = nil
		f.changed()
	}, func() {
		if f.s.Drives == nil {
			return
		}
		list := *f.s.Drives
		ui.Column().Style(style.Gap(6)).Children(func() {
			for i := range list {
				idx := i
				ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
					name := ui.NewSignal(list[idx].Name)
					ui.TextInput(name).Placeholder("share").Style(style.Width(140)).OnChange(func() {
						list[idx].Name = name.Peek()
						*f.s.Drives = list
						f.changed()
					})
					path := ui.NewSignal(list[idx].Path)
					ui.TextInput(path).Placeholder("/home/user/share").Style(style.Grow(1)).OnChange(func() {
						list[idx].Path = path.Peek()
						*f.s.Drives = list
						f.changed()
					})
					ui.Button("✕").OnClick(func() {
						next := append([]model.DriveMap(nil), (*f.s.Drives)...)
						next = append(next[:idx], next[idx+1:]...)
						*f.s.Drives = next
						f.changed()
						f.a.bump()
					})
				})
			}
			ui.Button(f.a.t("addDrive")).OnClick(func() {
				*f.s.Drives = append(*f.s.Drives, model.DriveMap{})
				f.changed()
				f.a.bump()
			})
		})
	})
}

func (f *settingsForm) extraArgs() {
	overridden := len(f.s.ExtraArgs) > 0
	f.row("extraArgs", config.FieldExtraArgs, optString(strings.Join(f.eff.ExtraArgs, " ")), overridden, func() {
		f.s.ExtraArgs = append([]string(nil), f.eff.ExtraArgs...)
		f.a.argsText = strings.Join(f.s.ExtraArgs, "\n")
		f.a.setSigString("form.argsText", f.a.argsText)
		f.changed()
	}, func() {
		f.s.ExtraArgs = nil
		f.a.argsText = ""
		f.a.setSigString("form.argsText", "")
		f.changed()
	}, func() {
		text := f.a.sigString("form.argsText", f.a.argsText)
		ui.TextArea(text).Style(style.Height(72)).OnChange(func() {
			f.a.argsText = text.Peek()
			f.s.ExtraArgs = splitLines(f.a.argsText)
			f.changed()
		})
	})
}

func (f *settingsForm) env() {
	overridden := len(f.s.Env) > 0
	inherited := f.a.describeEnv(f.eff.Env)
	f.row("env", config.FieldEnv, inherited, overridden, func() {
		v := map[string]string{}
		for k, val := range f.eff.Env {
			v[k] = val
		}
		f.s.Env = v
		f.a.envText = envLines(v)
		f.a.setSigString("form.envText", f.a.envText)
		f.changed()
	}, func() {
		f.s.Env = nil
		f.a.envText = ""
		f.a.setSigString("form.envText", "")
		f.changed()
	}, func() {
		text := f.a.sigString("form.envText", f.a.envText)
		ui.TextArea(text).Style(style.Height(72)).OnChange(func() {
			f.a.envText = text.Peek()
			f.s.Env = parseEnv(f.a.envText)
			f.changed()
		})
	})
}

func splitLines(s string) []string {
	var out []string
	for _, line := range strings.Split(s, "\n") {
		if strings.TrimSpace(line) != "" {
			out = append(out, line)
		}
	}
	return out
}

func envLines(env map[string]string) string {
	var b strings.Builder
	for k, v := range env {
		fmt.Fprintf(&b, "%s=%s\n", k, v)
	}
	return b.String()
}

func parseEnv(s string) map[string]string {
	out := map[string]string{}
	for _, line := range strings.Split(s, "\n") {
		k, v, ok := strings.Cut(line, "=")
		k = strings.TrimSpace(k)
		if ok && k != "" {
			out[k] = v
		}
	}
	return out
}

func setIfNil[T any](p **T, v T) {
	if *p == nil {
		*p = &v
	}
}

// ensurePlainSettings gives every optional field a value, so that the
// workspace form can edit them without inheritance. The values copied from
// the effective config become explicit overrides when saved, which is what
// the global defaults are for.
func ensurePlainSettings(s *model.Settings, eff config.Effective) {
	setIfNil(&s.Proxy, eff.Proxy)
	setIfNil(&s.Domain, eff.Domain)
	setIfNil(&s.Username, eff.Username)
	setIfNil(&s.PasswordRef, eff.PasswordRef)
	setIfNil(&s.Port, eff.Port)
	setIfNil(&s.Resolution, eff.Resolution)
	setIfNil(&s.SmartSizing, eff.SmartSizing)
	setIfNil(&s.DynamicResize, eff.DynamicResize)
	setIfNil(&s.MultiMonitor, eff.MultiMonitor)
	setIfNil(&s.Clipboard, eff.Clipboard)
	setIfNil(&s.Audio, eff.Audio)
	setIfNil(&s.ColorDepth, eff.ColorDepth)
	setIfNil(&s.Security, eff.Security)
	setIfNil(&s.CertPolicy, eff.CertPolicy)
	setIfNil(&s.TimeoutMS, eff.TimeoutMS)
	setIfNil(&s.AutoReconnect, eff.AutoReconnect)
	setIfNil(&s.AutoEnglishIME, eff.AutoEnglishIME)
	setIfNil(&s.NetworkType, eff.NetworkType)
	setIfNil(&s.AdminSession, eff.AdminSession)
	if s.Gateway == nil && eff.Gateway != nil {
		v := *eff.Gateway
		s.Gateway = &v
	}
	if s.Drives == nil {
		v := append([]model.DriveMap(nil), eff.Drives...)
		s.Drives = &v
	}
	if s.ExtraArgs == nil {
		s.ExtraArgs = append([]string(nil), eff.ExtraArgs...)
	}
	if s.Env == nil {
		s.Env = map[string]string{}
		for k, v := range eff.Env {
			s.Env[k] = v
		}
	}
}

func (a *App) describeProxyRef(ref model.ProxyRef, proxies []model.Proxy) string {
	switch ref.Mode {
	case model.ProxyNone:
		return a.t("proxyNone")
	case model.ProxyUse:
		for _, p := range proxies {
			if p.ID == ref.ID {
				return fmt.Sprintf("%s (%s://%s:%d)", p.Name, p.Type, p.Host, p.Port)
			}
		}
		return ref.ID
	default:
		return a.t("proxyInherit")
	}
}

func describeProxyChoice(id string, proxies []model.Proxy, a *App) string {
	switch id {
	case "none":
		return a.t("proxyNone")
	case "inherit":
		return a.t("proxyInherit")
	}
	for _, p := range proxies {
		if p.ID == id {
			return fmt.Sprintf("%s (%s://%s:%d)", p.Name, p.Type, p.Host, p.Port)
		}
	}
	return id
}

func (a *App) describeResolution(r model.Resolution) string {
	switch r.Mode {
	case model.ResolutionFullscreen:
		return a.t("resolutionFullscreen")
	case model.ResolutionPercent:
		return fmt.Sprintf("%d%%", r.Percent)
	case model.ResolutionDynamic:
		return fmt.Sprintf("%s %d×%d", a.t("resolutionDynamic"), r.Width, r.Height)
	default:
		return fmt.Sprintf("%d×%d", r.Width, r.Height)
	}
}

func (a *App) describeDrives(drives []model.DriveMap) string {
	if len(drives) == 0 {
		return a.t("none")
	}
	parts := make([]string, 0, len(drives))
	for _, d := range drives {
		parts = append(parts, d.Name+","+d.Path)
	}
	return strings.Join(parts, "  ")
}

func (a *App) describeEnv(env map[string]string) string {
	if len(env) == 0 {
		return "—"
	}
	keys := make([]string, 0, len(env))
	for k := range env {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+env[k])
	}
	return strings.Join(parts, "  ")
}
