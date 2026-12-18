package desktop

import (
	"fmt"
	"sort"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/wjhdec/freerdp-cli/internal/model"
)

type treeNode struct {
	group       model.Group
	children    []*treeNode
	connections []model.Connection
}

func (a *App) sidebar() {
	ui.Column().Style(style.Width(280), style.NoShrink(true), style.Background(style.Palette.Surface), style.BorderColor(style.Palette.
		Border), style.BorderWidth(0, 1, 0, 0)).Children(func() {
		// Brand and client state.
		ui.Row().Style(style.Padding(12, 12, 8), style.Gap(9), style.Align(style.Center)).Children(func() {
			ui.Row().Style(style.Width(30), style.Height(30), style.Radius(8), style.Background(style.Palette.Accent), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
				ui.Text("R").Style(style.FontSize(15), style.FontWeight(style.Bold), style.TextColor(style.Palette.AccentText))
			})
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
				ui.Text(a.t("appName")).Style(style.FontSize(13), style.FontWeight(style.Bold), style.SingleLine(true))
				if a.clientReady() {
					ui.Text(a.boot.Client.Version).Style(style.FontSize(10), style.TextColor(style.Palette.TextMuted), style.SingleLine(true))
				} else {
					ui.Text(a.t("clientMissing")).Style(style.FontSize(10), style.TextColor(style.Palette.Danger), style.SingleLine(true))
				}
			})
			if a.clientReady() {
				a.pill("RDP", "ok")
			} else {
				a.pill("!", "danger")
			}
		})

		search := a.sigString("sidebar.search", a.search)
		ui.Row().Style(style.Padding(10, 10, 4)).Children(func() {
			ui.TextInput(search).Placeholder(a.t("search")).Style(style.Width(style.Fill)).
				OnChange(func() { a.search = search.Peek() })
		})
		ui.Row().Style(style.Padding(10, 10, 8), style.Gap(6)).Children(func() {
			ui.Button("+ " + a.t("newConnection")).Style(style.Grow(1)).OnClick(func() {
				a.createConnection(a.currentGroupID())
			})
			ui.Button("+ " + a.t("newGroup")).Style(style.Grow(1)).OnClick(func() {
				a.createGroup(a.currentGroupID())
			})
		})

		ui.ScrollView().Style(style.Grow(1), style.Padding(6, 6, 10)).Children(func() {
			ui.DynamicOn(search.Get, func(string) {
				a.navWorkspace(0)

				q := strings.ToLower(strings.TrimSpace(a.search))
				if q != "" {
					count := 0
					for _, conn := range a.boot.Connections {
						if !strings.Contains(strings.ToLower(conn.Name), q) &&
							!strings.Contains(strings.ToLower(conn.Host), q) {
							continue
						}
						count++
						a.navConnection(conn, 0, true)
					}
					if count == 0 {
						ui.Text(a.t("searchEmpty")).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.Padding(8, 8))
					}
					return
				}

				for _, n := range a.buildTree() {
					a.navGroup(n, 0)
				}
				for _, conn := range a.boot.Connections {
					if conn.GroupID == "" {
						a.navConnection(conn, 0, false)
					}
				}
				if len(a.boot.Groups) == 0 && len(a.boot.Connections) == 0 {
					ui.Text(a.t("emptyTree")).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.Padding(8, 12))
				}
			})
		})

		ui.Column().Style(style.BorderColor(style.Palette.Border), style.Padding(6), style.BorderWidth(1, 0, 0, 0)).Children(func() {
			a.navUtility("⚙", a.t("settings"), a.selectSettings)
		})
	})
}

func (a *App) navWorkspace(indent int) {
	active := a.sel.kind == selWorkspace
	attrs := []style.Attr{style.Height(30), style.Padding(0, 8), style.PaddingStart(float32(8 + indent*14)), style.Radius(6), style.Align(style.Center), style.Cursor(style.CursorPointer)}
	if active {
		attrs = append(attrs, style.Background(style.Palette.Selection))
	} else {
		attrs = append(attrs, style.Hover(style.Background(style.Palette.SurfaceHover)))
	}
	row := ui.Row().Key("nav:workspace").Style(attrs...)
	row.OnClick(func() { a.selectWorkspace(); a.bump() })
	row.Children(func() {
		ui.Text("◎").Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.Width(14))
		ui.Text(a.t("workspace")).Style(style.FontSize(12), style.Grow(1), style.SingleLine(true))
	})
}

func (a *App) navGroup(n *treeNode, depth int) {
	g := n.group
	active := a.sel.kind == selGroup && a.sel.id == g.ID
	open := a.expanded[g.ID]
	attrs := []style.Attr{style.Height(30), style.Padding(0, 8), style.PaddingStart(float32(6 + depth*14)), style.Radius(6), style.Align(style.Center), style.Cursor(style.CursorPointer)}
	if active {
		attrs = append(attrs, style.Background(style.Palette.Selection))
	} else {
		attrs = append(attrs, style.Hover(style.Background(style.Palette.SurfaceHover)))
	}
	row := ui.Row().Key("nav:group:" + g.ID).Style(attrs...)
	row.OnClick(func() { a.loadGroup(g.ID) })
	row.ContextMenu(func(m *ui.Menu) {
		m.Item(a.t("newConnection")).OnClick(func() {
			a.createConnection(g.ID)
		})
		m.Item(a.t("newGroup")).OnClick(func() {
			a.createGroup(g.ID)
		})
		m.Separator()
		m.Item(a.t("remove")).OnClick(func() {
			a.confirmDeleteGroup(g)
		})
	})
	row.Children(func() {
		arrow := "▶"
		if open {
			arrow = "▼"
		}
		ui.Button(arrow).Style(style.Padding(0), style.Width(18), style.Height(20), style.FontSize(9)).OnClick(func() {
			a.expanded[g.ID] = !open
			a.bump()
		})
		ui.Text("▤").Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
		ui.Text(g.Name).Style(style.FontSize(12), style.Grow(1), style.SingleLine(true))
		if n := countConnections(n); n > 0 {
			ui.Text(fmt.Sprint(n)).Style(style.FontSize(10), style.TextColor(style.Palette.TextMuted))
		}
	})

	if !open {
		return
	}
	for _, child := range n.children {
		a.navGroup(child, depth+1)
	}
	for _, conn := range n.connections {
		a.navConnection(conn, depth+1, false)
	}
}

func (a *App) navConnection(conn model.Connection, depth int, search bool) {
	active := a.sel.kind == selConnection && a.sel.id == conn.ID
	attrs := []style.Attr{style.Height(30), style.Padding(0, 8), style.PaddingStart(float32(8 + depth*14)), style.Radius(6), style.Align(style.Center), style.Cursor(style.CursorPointer)}
	if active {
		attrs = append(attrs, style.Background(style.Palette.Selection))
	} else {
		attrs = append(attrs, style.Hover(style.Background(style.Palette.SurfaceHover)))
	}
	row := ui.Row().Key("nav:conn:" + conn.ID).Style(attrs...)
	row.OnClick(func() { a.loadConnection(conn.ID) })
	row.ContextMenu(func(m *ui.Menu) {
		m.Item(a.t("connect")).OnClick(func() {
			a.startConnect(conn)
		})
		m.Separator()
		m.Item(a.t("duplicate")).OnClick(func() {
			a.duplicateConnection(conn.ID)
		})
		m.Item(a.t("createShortcut")).OnClick(func() {
			a.openShortcutDialog(conn)
		})
		m.Separator()
		m.Item(a.t("remove")).OnClick(func() {
			a.confirmDeleteConnection(conn)
		})
	})
	row.Children(func() {
		running := a.connectionRunning(conn.ID)
		color := style.Palette.TextMuted
		if running {
			color = style.Palette.Success
		}
		ui.Text("●").Style(style.FontSize(8), style.TextColor(color), style.Width(12))
		ui.Text(conn.Name).Style(style.FontSize(12), style.Grow(1), style.SingleLine(true))
		ui.Text(conn.Host).Style(style.FontSize(10), style.TextColor(style.Palette.TextMuted), style.SingleLine(true))
	})
}

func (a *App) navUtility(icon, label string, onClick func()) {
	active := a.sel.kind == selSettings
	attrs := []style.Attr{style.Height(30), style.Padding(0, 10), style.Radius(6), style.Align(style.Center), style.Cursor(style.CursorPointer)}
	if active {
		attrs = append(attrs, style.Background(style.Palette.Selection))
	} else {
		attrs = append(attrs, style.Hover(style.Background(style.Palette.SurfaceHover)))
	}
	row := ui.Row().Key("nav:util:" + label).Style(attrs...)
	row.OnClick(func() { onClick(); a.bump() })
	row.Children(func() {
		ui.Text(icon).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.Width(16))
		ui.Text(label).Style(style.FontSize(12))
	})
}

func (a *App) buildTree() []*treeNode {
	byParent := map[string][]*treeNode{}
	byID := map[string]*treeNode{}
	for _, g := range a.boot.Groups {
		n := &treeNode{group: g}
		byID[g.ID] = n
		byParent[g.ParentID] = append(byParent[g.ParentID], n)
	}
	for _, conn := range a.boot.Connections {
		if n, ok := byID[conn.GroupID]; ok && conn.GroupID != "" {
			n.connections = append(n.connections, conn)
		}
	}
	var build func(parent string) []*treeNode
	build = func(parent string) []*treeNode {
		nodes := byParent[parent]
		sort.SliceStable(nodes, func(i, j int) bool {
			if nodes[i].group.Sort != nodes[j].group.Sort {
				return nodes[i].group.Sort < nodes[j].group.Sort
			}
			return nodes[i].group.Name < nodes[j].group.Name
		})
		for _, n := range nodes {
			n.children = build(n.group.ID)
			sort.SliceStable(n.connections, func(i, j int) bool {
				if n.connections[i].Sort != n.connections[j].Sort {
					return n.connections[i].Sort < n.connections[j].Sort
				}
				return n.connections[i].Name < n.connections[j].Name
			})
		}
		return nodes
	}
	return build("")
}

func countConnections(n *treeNode) int {
	total := len(n.connections)
	for _, child := range n.children {
		total += countConnections(child)
	}
	return total
}

func (a *App) connectionRunning(id string) bool {
	for _, s := range a.sessions {
		if s.ConnectionID == id && s.State.Active() {
			return true
		}
	}
	return false
}

func (a *App) confirmDeleteConnection(conn model.Connection) {
	a.confirm(a.t("remove"), a.t("confirmDeleteConnection"), a.t("remove"), func() {
		if err := a.svc.DeleteConnection(conn.ID); err != nil {
			a.notify(err.Error(), "error")
			return
		}
		a.loadWorkspace()
		a.refresh()
		a.notify(a.t("deleted"), "success")
	})
}

func (a *App) confirmDeleteGroup(g model.Group) {
	a.confirm(a.t("remove"), a.t("confirmDeleteGroup"), a.t("remove"), func() {
		if err := a.svc.DeleteGroup(g.ID); err != nil {
			a.notify(err.Error(), "error")
			return
		}
		a.loadWorkspace()
		a.refresh()
		a.notify(a.t("deleted"), "success")
	})
}
