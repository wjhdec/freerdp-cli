package desktop

import (
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/wjhdec/freerdp-cli/internal/model"
)

func (a *App) settingsView() {
	a.pageHeader(a.t("settings"), a.t("dataDir")+": "+a.boot.Paths.DataDir, func() {
		if a.settingsTab == settingsTabProxies {
			ui.PrimaryButton("+ " + a.t("addProxy")).OnClick(func() {
				a.selectProxy(model.Proxy{Type: "socks5", Port: 1080})
			})
		} else {
			ui.Button(a.t("refresh")).OnClick(func() { a.detectClient() })
		}
	})
	tab := a.sigInt("settings.tab", a.settingsTab)
	ui.Row().Style(s.Padding(0, 16, 10)).Children(func() {
		ui.Tabs(tab, a.t("general"), a.t("proxies")).OnChange(func() {
			a.settingsTab = tab.Peek()
			a.bump()
		})
	})
	if a.settingsTab == settingsTabProxies {
		a.proxiesTab()
		return
	}
	ui.ScrollView().Style(s.Grow(1), s.Padding(16)).Children(func() {
		ui.Column().Style(s.MaxWidth(860), s.Width(s.Fill), s.AlignSelf(s.Center), s.Gap(12)).Children(func() {
			a.section(a.t("engine"), func() {
				ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
					if a.boot.Client.Path != "" {
						a.pill(a.t("clientReady"), "ok")
					} else {
						a.pill(a.t("clientMissing"), "danger")
					}
					if a.boot.Client.Kind != "" {
						a.pill(a.boot.Client.Kind, "")
					}
					if a.boot.Client.Version != "" {
						a.pill(a.boot.Client.Version, "")
					}
					if a.boot.Client.SupportsProxy {
						a.pill("proxy ✓", "ok")
					} else {
						a.pill("proxy ✕", "warn")
					}
					if a.boot.Client.SupportsStdinArg {
						a.pill("stdin-args ✓", "ok")
					}
				})
				ui.Row().Style(s.Gap(8)).Children(func() {
					clientPath := a.sigString("settings.clientPath", a.settings.ClientPath)
					ui.TextInput(clientPath).Placeholder("/usr/bin/xfreerdp3").
						OnChange(func() { a.settings.ClientPath = clientPath.Peek() }).Style(s.Grow(1))
					ui.Button(a.t("save")).OnClick(func() {
						a.saveAppSettings(true)
					})
					ui.Button(a.t("refresh")).OnClick(func() {
						a.detectClient()
					})
				})
				if a.boot.Client.Warning != "" {
					ui.Text(a.boot.Client.Warning).Style(s.FontSize(11), s.TextColor(s.Palette.Warning)).Selectable()
				}
				if a.boot.ClientError != "" {
					ui.Text(a.boot.ClientError).Style(s.FontSize(11), s.TextColor(s.Palette.Danger)).Selectable()
				}
				ui.Text(a.t("freeRDPHint")).
					Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
			})

			a.section(a.t("language"), func() {
				ui.Box().Style(s.Columns(s.Repeat(2, s.Fr(1))), s.GapX(16), s.GapY(12)).Children(func() {
					a.drawField(fieldRow{label: a.t("language"), plain: true}, func() {
						v := ui.NewSignal(a.settings.Language)
						ui.Select(v, []string{"zh-CN", "en"}).OnChange(func() {
							a.settings.Language = v.Peek()
							a.saveAppSettings(false)
						})
					})
					a.drawField(fieldRow{label: a.t("theme"), plain: true}, func() {
						a.picker(a.themeLabel(a.settings.Theme), []pickOption{
							{id: "system", label: a.t("themeSystem")},
							{id: "light", label: a.t("themeLight")},
							{id: "dark", label: a.t("themeDark")},
						}, func(id string) {
							a.settings.Theme = id
							a.saveAppSettings(true)
						})
					})
				})
			})

			a.section(a.t("appearance"), func() {
				ui.Box().Style(s.Columns(s.Repeat(2, s.Fr(1))), s.GapX(16), s.GapY(12)).Children(func() {
					a.drawField(fieldRow{label: a.t("font"), plain: true}, func() {
						current := a.settings.FontFamily
						selected := current
						if selected == "" {
							selected = a.t("fontSystem")
						}
						opts := a.fontOptions(current)
						v := ui.NewSignal(selected)
						ui.Select(v, opts).OnChange(func() {
							if v.Peek() == a.t("fontSystem") {
								a.settings.FontFamily = ""
							} else {
								a.settings.FontFamily = v.Peek()
							}
							a.saveAppSettings(false)
						})
					})
					a.drawField(fieldRow{label: a.t("fontSize"), plain: true}, func() {
						v := float64(a.settings.FontSize)
						if v <= 0 {
							v = float64(a.defaultFontSize)
						}
						sv := ui.NewSignal(v)
						ui.NumberInput(sv, 10, 28, 1).OnChange(func() {
							a.settings.FontSize = float32(sv.Peek())
							a.saveAppSettings(false)
						})
					})
					a.drawField(fieldRow{label: a.t("zoom"), plain: true}, func() {
						pct := float64(a.settings.Zoom * 100)
						if pct <= 0 {
							pct = 100
						}
						ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
							sv := ui.NewSignal(pct)
							ui.NumberInput(sv, 75, 200, 5).OnChange(func() {
								a.settings.Zoom = float32(sv.Peek()) / 100
								a.saveAppSettings(false)
							})
							ui.Text("%").Style(s.TextColor(s.Palette.TextMuted))
						})
					})
					ui.Column().Style(s.ColumnSpan(2), s.Gap(4)).Children(func() {
						ui.Text(a.t("fontHint")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
						ui.Text(a.t("zoomHint")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
						name := a.sigString("settings.fontFamily", a.settings.FontFamily)
						ui.TextInput(name).Placeholder(a.t("fontSystem")).
							OnChange(func() { a.settings.FontFamily = name.Peek() }).
							OnSubmit(func() { a.saveAppSettings(false) })
					})
				})
			})

			a.section(a.t("vault"), func() {
				ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
					switch {
					case a.boot.Secret.Keyring:
						a.pill(a.t("keyringReady"), "ok")
					case a.boot.Secret.Unlocked:
						a.pill(a.t("vaultUnlocked"), "ok")
					case a.boot.Secret.NeedsSetup:
						a.pill(a.t("vaultSetup"), "warn")
					default:
						a.pill(a.t("vaultLocked"), "warn")
					}
					ui.Spacer()
					if a.boot.Secret.Unlocked && !a.boot.Secret.Keyring {
						ui.Button(a.t("lock")).OnClick(func() {
							a.svc.LockVault()
							a.refresh()
						})
					}
				})
				if !a.boot.Secret.Keyring {
					ui.Row().Style(s.Gap(8)).Children(func() {
						pw := a.sigString("settings.masterPassword", a.masterPassword)
						ui.TextInput(pw).Password(true).
							Placeholder(a.t("masterPassword")).Style(s.Grow(1))
						label := a.t("unlock")
						if a.boot.Secret.NeedsSetup {
							label = a.t("vaultSetup")
						}
						busy := a.sigBool("settings.busy", a.busy)
						ui.PrimaryButton(label).
							Disabled(func() bool { return busy.Get() || len(pw.Get()) < 6 }).OnClick(func() {
							a.submitMasterPassword()
						})
					})
					ui.Text(a.t("masterPasswordHint")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
				}
			})

			a.section(a.t("importExport"), func() {
				ui.Row().Style(s.Gap(8)).Children(func() {
					ui.Button(a.t("importFile")).OnClick(func() {
						a.importFile()
					})
					ui.Button(a.t("exportBackup")).OnClick(func() {
						a.exportBackup()
					})
				})
				ui.Text(a.t("exportNoSecrets")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
			})

			a.section(a.t("dataDir"), func() {
				ui.Box().Style(s.Columns(s.Repeat(2, s.Fr(1))), s.GapX(16), s.GapY(4)).Children(func() {
					a.info(a.t("dataDir"), a.boot.Paths.DataDir)
					a.info(a.t("database"), a.boot.Paths.DBPath)
					a.info(a.t("logDir"), a.boot.Paths.LogDir)
				})
				ui.Row().Style(s.Gap(8)).Children(func() {
					ui.Button(a.t("viewAppLog")).OnClick(func() {
						a.openAppLog()
					})
					ui.Button(a.t("openLogDir")).OnClick(func() {
						if err := mygo.Shell.OpenPath(a.boot.Paths.LogDir); err != nil {
							a.notify(err.Error(), "error")
						}
					})
				})
			})
		})
	})
}

// fontOptions lists the system families with "system default" first. A font
// typed by the user is kept in the list so the picker shows the current value.
func (a *App) fontOptions(current string) []string {
	opts := make([]string, 0, len(a.fontFamilies)+2)
	opts = append(opts, a.t("fontSystem"))
	opts = append(opts, a.fontFamilies...)
	if current != "" {
		found := false
		for _, o := range opts {
			if o == current {
				found = true
				break
			}
		}
		if !found {
			opts = append(opts, current)
		}
	}
	return opts
}

func (a *App) themeLabel(id string) string {
	switch id {
	case "light":
		return a.t("themeLight")
	case "dark":
		return a.t("themeDark")
	default:
		return a.t("themeSystem")
	}
}

func (a *App) saveAppSettings(toast bool) {
	if a.settings.Theme == "" {
		a.settings.Theme = "system"
	}
	if a.settings.Language == "" {
		a.settings.Language = "zh-CN"
	}
	if err := a.svc.SaveAppSettings(a.settings); err != nil {
		a.notify(err.Error(), "error")
		return
	}
	a.refresh()
	a.selectSettings()
	if toast {
		a.notify(a.t("saved"), "success")
	}
}

func (a *App) detectClient() {
	a.busy = true
	a.setSigBool("settings.busy", true)
	a.bump()
	win := a.window()
	go func() {
		_, err := a.svc.ClientInfo(true)
		if win == nil {
			return
		}
		win.Update(func() {
			a.busy = false
			a.setSigBool("settings.busy", false)
			defer a.bump()
			if err != nil {
				a.notify(err.Error(), "error")
				return
			}
			a.refresh()
		})
	}()
}

func (a *App) submitMasterPassword() {
	pw := a.masterPassword
	needsSetup := a.boot.Secret.NeedsSetup
	a.busy = true
	a.setSigBool("settings.busy", true)
	a.bump()
	win := a.window()
	go func() {
		var err error
		if needsSetup {
			err = a.svc.SetMasterPassword(pw)
		} else {
			err = a.svc.UnlockVault(pw)
		}
		if win == nil {
			return
		}
		win.Update(func() {
			a.busy = false
			a.setSigBool("settings.busy", false)
			defer a.bump()
			if err != nil {
				a.notify(err.Error(), "error")
				return
			}
			a.masterPassword = ""
			a.setSigString("settings.masterPassword", "")
			a.refresh()
			a.notify(a.t("saved"), "success")
		})
	}()
}

func (a *App) importFile() {
	title := a.t("importFile")
	win := a.window()
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: win,
			Title:  title,
			Filters: []mygo.FileFilter{
				{Name: "RDP 文件", Extensions: []string{"rdp"}},
				{Name: "JSON 备份", Extensions: []string{"json"}},
			},
		})
		if err != nil {
			a.notify(err.Error(), "error")
			return
		}
		if len(paths) == 0 {
			return
		}
		msg, err := a.svc.ImportFile(paths[0])
		if win == nil {
			return
		}
		win.Update(func() {
			if err != nil {
				a.notify(err.Error(), "error")
				return
			}
			a.refresh()
			a.notify(msg, "success")
		})
	}()
}

func (a *App) exportBackup() {
	title := a.t("exportBackup")
	saved := a.t("saved")
	win := a.window()
	go func() {
		path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent:      win,
			Title:       title,
			DefaultPath: "freerdp-cli-backup.json",
			Filters:     []mygo.FileFilter{{Name: "JSON 备份", Extensions: []string{"json"}}},
		})
		if err != nil {
			a.notify(err.Error(), "error")
			return
		}
		if path == "" {
			return
		}
		if err := a.svc.ExportJSON(path); err != nil {
			a.notify(err.Error(), "error")
			return
		}
		a.notify(saved, "success")
	}()
}
