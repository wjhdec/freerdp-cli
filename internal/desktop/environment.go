package desktop

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) workspaceView() {
	dirty := a.sigBool("ws.dirty", a.wsDirty)
	a.pageHeader(a.t("workspace"), a.t("workspaceHint"), func() {
		ui.Show(dirty.Get, func() { a.pill(a.t("unsaved"), "warn") })
		ui.PrimaryButton(a.t("save")).Disabled(func() bool { return !dirty.Get() }).OnClick(func() {
			a.saveWorkspace()
		})
	})
	ui.ScrollView().Style(s.Grow(1), s.Padding(16)).Children(func() {
		ui.Column().Style(s.MaxWidth(980), s.Width(s.Fill), s.AlignSelf(s.Center), s.Gap(12)).Children(func() {
			a.section(a.t("environment"), func() {
				a.settingsEditor(&a.ws, a.wsView.Effective, a.wsView.Provenance, true, func() {
					a.markDirty(dirty, &a.wsDirty)
				})
			})
			a.section("", func() {
				ui.Text(a.t("workspaceHint")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			})
		})
	})
}

func (a *App) groupViewUI() {
	dirty := a.sigBool("group.dirty", a.groupDirty)
	a.pageHeader(a.group.Name, a.t("groupHint"), func() {
		ui.Show(dirty.Get, func() { a.pill(a.t("unsaved"), "warn") })
		ui.Button("+ " + a.t("newConnection")).OnClick(func() {
			a.createConnection(a.group.ID)
		})
		ui.Button("+ " + a.t("newGroup")).OnClick(func() {
			a.createGroup(a.group.ID)
		})
		ui.Button(a.t("remove")).Style(s.TextColor(s.Palette.Danger)).OnClick(func() {
			a.confirmDeleteGroup(a.group)
		})
		ui.PrimaryButton(a.t("save")).Disabled(func() bool { return !dirty.Get() }).OnClick(func() {
			a.saveGroup()
		})
	})
	ui.ScrollView().Style(s.Grow(1), s.Padding(16)).Children(func() {
		ui.Column().Style(s.MaxWidth(980), s.Width(s.Fill), s.AlignSelf(s.Center), s.Gap(12)).Children(func() {
			a.section(a.t("basic"), func() {
				ui.Box().Style(s.Columns(s.Repeat(2, s.Fr(1))), s.GapX(16), s.GapY(12)).Children(func() {
					a.drawField(fieldRow{label: a.t("name"), plain: true}, func() {
						name := ui.NewSignal(a.group.Name)
						ui.TextInput(name).OnChange(func() {
							a.group.Name = name.Peek()
							a.groupDirty = true
							dirty.Set(true)
						})
					})
					a.drawField(fieldRow{label: a.t("groupParent"), plain: true}, func() {
						a.picker(a.groupName(a.group.ParentID), a.groupOptions(a.group.ID), func(id string) {
							a.group.ParentID = id
							a.groupDirty = true
							a.resolvePending = true
							dirty.Set(true)
							a.bump()
						})
					})
				})
			})
			a.section(a.t("environment"), func() {
				a.settingsEditor(&a.group.Settings, a.groupView.Effective, a.groupView.Provenance, false, func() {
					a.markDirty(dirty, &a.groupDirty)
				})
			})
		})
	})
}
