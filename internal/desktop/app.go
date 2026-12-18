// Package desktop is the native MyGo interface of FreeRDP CLI. It holds the
// state of the window and builds its view; the api package does the work.
package desktop

import (
	"encoding/json"
	"log/slog"
	"strings"
	"sync"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/wjhdec/freerdp-cli/internal/api"
	"github.com/wjhdec/freerdp-cli/internal/model"
)

type selKind int

const (
	selWorkspace selKind = iota
	selGroup
	selConnection
	selSettings
)

// Tabs of the settings page.
const (
	settingsTabGeneral = iota
	settingsTabProxies
)

type selection struct {
	kind selKind
	id   string
}

type toastMsg struct {
	title string
	typ   string
}

// App is the state of the window. All fields are read and written on the
// UI thread, except the toast queue, which has its own mutex.
type App struct {
	svc *api.Service
	log *slog.Logger
	win *mygo.Window

	darkTheme   *ui.Theme
	lightTheme  *ui.Theme
	themeKind   string
	lastTheme   *ui.Theme
	systemDark  bool
	systemKnown bool

	// fontFamilies is the system font list, fetched once at startup; the
	// settings form offers it without querying the platform every frame.
	fontFamilies    []string
	defaultFontSize float32

	mu             sync.Mutex
	toasts         []toastMsg
	pendingConnect string

	// version drives the 1.0 view: the body is wrapped in ui.DynamicOn keyed
	// on it, and every state change bumps it to rebuild the affected subtree.
	version *ui.Signal[int]

	// sigs holds the signals bound to input controls. They live across view
	// rebuilds so typing does not lose focus when version changes.
	sigs map[string]any

	loaded   bool
	loadErr  string
	boot     api.Bootstrap
	settings api.AppSettings
	sessions []model.Session

	sel      selection
	search   string
	expanded map[string]bool

	settingsTab int

	ws       model.Settings
	wsView   api.EffectiveView
	wsLoaded bool
	wsDirty  bool

	group      model.Group
	groupView  api.EffectiveView
	groupDirty bool

	conn            model.Connection
	connView        api.EffectiveView
	connDirty       bool
	connPassword    string
	connHasPassword bool
	connShowArgs    bool
	resolvePending  bool

	argsText string
	envText  string

	proxyDraft    model.Proxy
	proxyPassword string
	proxyTarget   string
	proxyResult   string
	proxyOK       bool
	proxyTesting  bool

	masterPassword string
	busy           bool

	sessionsOpen bool
	connecting   bool

	logOpen      bool
	logTitle     string
	logText      string
	logSession   model.Session
	logIsSession bool
	logPath      string
	logRunning   bool

	connectOpen     bool
	connectConn     model.Connection
	connectPassword string
	connectRemember bool

	shortcutOpen     bool
	shortcutConn     model.Connection
	shortcutName     string
	shortcutLocation string
	shortcutBusy     bool

	confirmOpen    bool
	confirmTitle   string
	confirmMessage string
	confirmButton  string
	confirmAction  func()
}

// New builds the window state. Call Attach once the window exists.
func New(svc *api.Service, log *slog.Logger) *App {
	dark := darkTheme()
	families := ui.FontFamilies()
	names := make([]string, 0, len(families))
	for _, f := range families {
		names = append(names, f.Name)
	}
	return &App{
		svc:             svc,
		log:             log,
		darkTheme:       dark,
		lightTheme:      lightTheme(),
		fontFamilies:    names,
		defaultFontSize: dark.FontSize,
		expanded:        map[string]bool{},
		settings:        api.AppSettings{Theme: "system", Language: "zh-CN"},
		proxyTarget:     "example.com:443",
		connectRemember: true,
		version:         ui.NewSignal(0),
		sigs:            map[string]any{},
	}
}

// bump marks the view state as changed so the DynamicOn body runs again.
func (a *App) bump() {
	if a.version != nil {
		a.version.Update(func(n int) int { return n + 1 })
	}
}

// markDirty flags the current draft as edited. The header's Save button reads
// the dirty signal, not the bool on App, so both must be updated together.
func (a *App) markDirty(dirty *ui.Signal[bool], flag *bool) {
	*flag = true
	a.resolvePending = true
	dirty.Set(true)
}

// darkTheme is the app's palette on a dark appearance.
func darkTheme() *ui.Theme {
	t := ui.DarkTheme()
	t.Background = style.Hex("#0d0f14")
	t.Surface = style.Hex("#141821")
	t.SurfaceHover = style.Hex("#1b2130")
	t.SurfacePressed = style.Hex("#232a3a")
	t.Border = style.Hex("#242b3a")
	t.Text = style.Hex("#e6e9ef")
	t.TextMuted = style.Hex("#8b95a8")
	t.Accent = style.Hex("#4f8cff")
	t.AccentHover = style.Hex("#6c9dff")
	t.AccentPressed = style.Hex("#3f7bef")
	t.AccentText = style.Hex("#ffffff")
	t.Danger = style.Hex("#f85149")
	t.Warning = style.Hex("#d29922")
	t.Success = style.Hex("#3fb950")
	t.Selection = style.Hex("#1d2b47")
	t.Focus = style.Hex("#4f8cff")
	t.Inverse = style.Hex("#e6e9ef")
	t.InverseText = style.Hex("#0d0f14")
	t.Scrollbar = style.Hex("#2c3446")
	t.Radius = 8
	t.Spacing = 4
	return t
}

// lightTheme is the app's palette on a light appearance.
func lightTheme() *ui.Theme {
	t := ui.LightTheme()
	t.Background = style.Hex("#f4f6fa")
	t.Surface = style.Hex("#ffffff")
	t.SurfaceHover = style.Hex("#eef2f8")
	t.SurfacePressed = style.Hex("#e2e8f2")
	t.Border = style.Hex("#d7dee9")
	t.Text = style.Hex("#161a22")
	t.TextMuted = style.Hex("#687184")
	t.Accent = style.Hex("#2563eb")
	t.AccentHover = style.Hex("#1d4ed8")
	t.AccentPressed = style.Hex("#1e40af")
	t.AccentText = style.Hex("#ffffff")
	t.Danger = style.Hex("#c62828")
	t.Warning = style.Hex("#8a6100")
	t.Success = style.Hex("#1a7f37")
	t.Selection = style.Hex("#dbe7ff")
	t.Focus = style.Hex("#2563eb")
	t.Inverse = style.Hex("#161a22")
	t.InverseText = style.Hex("#ffffff")
	t.Scrollbar = style.Hex("#b8c1d0")
	t.Radius = 8
	t.Spacing = 4
	return t
}

// Attach gives the app its window and loads the catalog.
func (a *App) Attach(win *mygo.Window) {
	a.setWindow(win)
	go func() {
		b, err := a.svc.Bootstrap()
		win.Update(func() { a.applyBootstrap(b, err) })
	}()
}

// setWindow is safe to call before the UI starts.
func (a *App) setWindow(win *mygo.Window) {
	a.mu.Lock()
	a.win = win
	a.mu.Unlock()
}

// window is safe to call from any goroutine.
func (a *App) window() *mygo.Window {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.win
}

// applyTheme sets the palette of the frame. "system" follows the desktop's
// appearance. The engine replaces the theme it gives the view when the system
// appearance changes, so a theme that is not the one this view set means the
// desktop reported a new appearance: remember it before choosing again.
func (a *App) applyTheme() *ui.Theme {
	c := ui.Current()
	// Theme.Font/FontSize are inherited by the root text style, so the whole
	// interface follows the user's preferences without touching each widget.
	for _, t := range []*ui.Theme{a.lightTheme, a.darkTheme} {
		t.Font = a.settings.FontFamily
		if a.settings.FontSize > 0 {
			t.FontSize = a.settings.FontSize
		} else {
			t.FontSize = a.defaultFontSize
		}
	}

	var chosen *ui.Theme
	switch a.settings.Theme {
	case "light":
		chosen = a.lightTheme
		c.SetTheme(chosen)
	case "dark":
		chosen = a.darkTheme
		c.SetTheme(chosen)
	default:
		// SetThemes lets the engine follow the desktop's appearance; SetTheme
		// would pin one and stop system changes from reaching the window.
		c.SetThemes(a.lightTheme, a.darkTheme)
		chosen = ui.Untrack(func() *ui.Theme { return c.Theme() })
	}

	kind := "system"
	if chosen != nil && chosen.Dark {
		kind = "dark"
	}
	if !a.systemKnown || chosen != a.lastTheme {
		a.systemDark = chosen != nil && chosen.Dark
		a.systemKnown = true
		a.lastTheme = chosen
	}
	if kind != a.themeKind || a.settings.Theme != "system" {
		a.themeKind = kind
		bg := "#0d0f14"
		if kind != "dark" {
			bg = "#f4f6fa"
		}
		if win := a.window(); win != nil {
			_ = win.SetBackgroundColor(bg)
		}
	}
	return chosen
}

// SessionUpdated is the api observer for session state changes.
func (a *App) SessionUpdated(s model.Session) {
	if win := a.window(); win != nil {
		win.Update(func() { a.mergeSession(s) })
	}
}

// CatalogChanged is the api observer for catalog mutations.
func (a *App) CatalogChanged(string) {
	if win := a.window(); win != nil {
		win.Update(a.refresh)
	}
}

// View builds the window's interface. It runs on the UI thread. In 1.0 the
// body runs once and is rebuilt only when a.version changes.
func (a *App) View() {
	ui.DynamicOn(a.version.Get, func(int) { a.view() })
}

func (a *App) view() {
	// Zoom scales the whole view, including the hardcoded font sizes and
	// control dimensions that the theme's font size does not reach.
	c := ui.Current()
	zoom := a.settings.Zoom
	if zoom <= 0 {
		zoom = 1
	}
	c.SetZoom(zoom)
	t := a.applyTheme()

	if !a.loaded {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Gap(10)).Children(func() {
			if a.loadErr == "" {
				ui.Spinner()
				ui.Text(a.t("loading")).Style(style.TextColor(t.TextMuted))
				return
			}
			ui.Text(a.t("loadFailed")).Style(style.FontSize(18), style.FontWeight(style.Bold))
			ui.Text(a.loadErr).Style(style.TextColor(t.Danger)).Selectable()
			ui.Button(a.t("refresh")).OnClick(func() {
				a.refresh()
			})
		})
		a.drainToasts()
		return
	}

	ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Stretch)).Children(func() {
		if a.resolvePending {
			a.resolvePending = false
			switch a.sel.kind {
			case selConnection:
				a.resolveConnection()
			case selGroup:
				a.resolveGroup()
			case selWorkspace:
				a.resolveWorkspace()
			}
		}
		a.sidebar()
		ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
			switch a.sel.kind {
			case selGroup:
				a.groupViewUI()
			case selConnection:
				a.connectionView()
			case selSettings:
				a.settingsView()
			default:
				a.workspaceView()
			}
			a.sessionsBar()
		})
	})

	a.connectDialog()
	a.shortcutDialog()
	a.sessionLogDialog()
	a.confirmDialog()
	a.drainToasts()

	ui.Shortcut(ui.Cmd, ui.KeyN, func() {
		a.createConnection(a.currentGroupID())
	})
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyN, func() {
		a.createGroup(a.currentGroupID())
	})
	ui.Shortcut(ui.Cmd, ui.KeyComma, func() {
		a.selectSettings()
	})
	ui.Shortcut(ui.Cmd, ui.KeyR, func() {
		a.refresh()
	})
}

// --- loading and refreshing ---

func (a *App) applyBootstrap(b api.Bootstrap, err error) {
	if err != nil {
		a.loadErr = err.Error()
		a.loaded = true
		a.bump()
		return
	}
	a.boot = b
	a.settings = b.App
	if a.settings.Theme == "" {
		a.settings.Theme = "system"
	}
	if a.settings.Language == "" {
		a.settings.Language = "zh-CN"
	}
	a.sessions = b.Sessions
	a.loadErr = ""
	a.loaded = true
	for _, g := range b.Groups {
		if _, ok := a.expanded[g.ID]; !ok {
			a.expanded[g.ID] = true
		}
	}

	if !a.wsLoaded {
		a.loadWorkspace()
	}

	switch a.sel.kind {
	case selConnection:
		if !a.findConnection(a.sel.id).found() {
			a.loadWorkspace()
		}
	case selGroup:
		if !a.findGroup(a.sel.id).found() {
			a.loadWorkspace()
		}
	}
	if a.settingsTab == settingsTabProxies && !a.findProxy(a.proxyDraft.ID).found() {
		if len(b.Proxies) > 0 {
			a.selectProxy(b.Proxies[0])
		} else {
			a.selectProxy(model.Proxy{Type: "socks5", Port: 1080})
		}
	}
	if id := a.takePendingConnect(); id != "" {
		a.openConnection(id)
	}
	a.bump()
}

func (a *App) refresh() {
	b, err := a.svc.Bootstrap()
	if err != nil {
		a.notify(err.Error(), "error")
		return
	}
	a.applyBootstrap(b, nil)
}

// --- selection ---

func (a *App) loadWorkspace() {
	a.sel = selection{kind: selWorkspace}
	a.ws = clone(a.boot.Workspace.Settings)
	a.wsDirty = false
	a.setSigBool("ws.dirty", false)
	a.wsLoaded = true
	a.loadTextDrafts(a.ws)
	a.resolveWorkspace()
	a.bump()
}

func (a *App) selectWorkspace() { a.loadWorkspace() }

func (a *App) selectSettings() {
	a.sel = selection{kind: selSettings}
	a.settings = a.boot.App
	if a.settings.Theme == "" {
		a.settings.Theme = "system"
	}
	if a.settings.Language == "" {
		a.settings.Language = "zh-CN"
	}
	a.bump()
}

// selectProxiesTab opens the settings page on its proxies tab.
func (a *App) selectProxiesTab() {
	a.settingsTab = settingsTabProxies
	a.selectSettings()
	if len(a.boot.Proxies) > 0 {
		a.selectProxy(a.boot.Proxies[0])
	} else {
		a.selectProxy(model.Proxy{Type: "socks5", Port: 1080})
	}
	a.bump()
}

func (a *App) selectProxy(p model.Proxy) {
	a.proxyDraft = p
	a.proxyPassword = ""
	a.setSigString("proxy.password", "")
	a.proxyResult = ""
	a.proxyOK = false
	a.setSigBool("proxy.testing", false)
	a.bump()
}

func (a *App) loadGroup(id string) {
	g := a.findGroup(id)
	if !g.found() {
		a.loadWorkspace()
		return
	}
	a.sel = selection{kind: selGroup, id: id}
	a.group = clone(g.value)
	a.groupDirty = false
	a.setSigBool("group.dirty", false)
	a.loadTextDrafts(a.group.Settings)
	a.resolveGroup()
	a.bump()
}

func (a *App) loadConnection(id string) {
	c := a.findConnection(id)
	if !c.found() {
		a.loadWorkspace()
		return
	}
	a.sel = selection{kind: selConnection, id: id}
	a.conn = clone(c.value)
	a.connDirty = false
	a.connPassword = ""
	a.connShowArgs = false
	a.setSigBool("conn.dirty", false)
	a.setSigString("conn.password", "")
	a.loadTextDrafts(a.conn.Settings)
	a.resolveConnection()
	a.bump()
}

func (a *App) loadTextDrafts(s model.Settings) {
	a.argsText = strings.Join(s.ExtraArgs, "\n")
	a.envText = envLines(s.Env)
}

func (a *App) resolveWorkspace() {
	v, err := a.svc.ResolveDraft(model.Connection{Host: "placeholder", Name: "workspace", Settings: a.ws})
	if err == nil {
		a.wsView = v
	}
}

func (a *App) resolveGroup() {
	v, err := a.svc.ResolveDraft(model.Connection{
		GroupID:  a.group.ParentID,
		Host:     "placeholder",
		Name:     "group",
		Settings: a.group.Settings,
	})
	if err == nil {
		a.groupView = v
	}
}

func (a *App) resolveConnection() {
	v, err := a.svc.ResolveDraft(a.conn)
	if err != nil {
		a.notify(err.Error(), "error")
		return
	}
	a.connView = v
	a.connHasPassword = v.HasPassword
}

// currentGroupID returns the group new items go into: the selected group, or
// the group of the selected connection.
func (a *App) currentGroupID() string {
	switch a.sel.kind {
	case selGroup:
		return a.sel.id
	case selConnection:
		return a.conn.GroupID
	}
	return ""
}

// --- catalog mutations ---

func (a *App) createGroup(parentID string) {
	g, err := a.svc.CreateGroup(api.GroupInput{Name: a.t("newGroup"), ParentID: parentID})
	if err != nil {
		a.notify(err.Error(), "error")
		return
	}
	a.refresh()
	a.loadGroup(g.ID)
}

func (a *App) createConnection(groupID string) {
	c, err := a.svc.CreateConnection(api.ConnectionInput{
		GroupID: groupID,
		Name:    a.t("newConnection"),
		Host:    "127.0.0.1",
		Port:    3389,
	})
	if err != nil {
		a.notify(err.Error(), "error")
		return
	}
	a.refresh()
	a.loadConnection(c.ID)
}

func (a *App) duplicateConnection(id string) {
	c, err := a.svc.DuplicateConnection(id)
	if err != nil {
		a.notify(err.Error(), "error")
		return
	}
	a.refresh()
	a.loadConnection(c.ID)
}

func (a *App) saveConnection() {
	if err := a.svc.UpdateConnection(a.conn); err != nil {
		a.notify(err.Error(), "error")
		return
	}
	a.connDirty = false
	a.setSigBool("conn.dirty", false)
	a.refresh()
	a.resolveConnection()
	a.notify(a.t("saved"), "success")
}

func (a *App) saveGroup() {
	if err := a.svc.UpdateGroup(a.group); err != nil {
		a.notify(err.Error(), "error")
		return
	}
	a.groupDirty = false
	a.setSigBool("group.dirty", false)
	a.refresh()
	a.resolveGroup()
	a.notify(a.t("saved"), "success")
}

func (a *App) saveWorkspace() {
	if err := a.svc.SaveWorkspaceSettings(a.ws); err != nil {
		a.notify(err.Error(), "error")
		return
	}
	a.wsDirty = false
	a.setSigBool("ws.dirty", false)
	a.refresh()
	a.resolveWorkspace()
	a.notify(a.t("saved"), "success")
}

// --- sessions ---

func (a *App) mergeSession(s model.Session) {
	defer a.bump()
	for i := range a.sessions {
		if a.sessions[i].ID == s.ID {
			// Terminal states are final. Connect returns the snapshot taken
			// when the process started, which can reach the UI thread after
			// the process has already exited; never let it resurrect a
			// finished session as "running".
			ended := a.sessions[i].State == model.SessionExited || a.sessions[i].State == model.SessionFailed
			if ended && s.State.Active() {
				return
			}
			a.sessions[i] = s
			return
		}
	}
	a.sessions = append([]model.Session{s}, a.sessions...)
}

// --- toasts and confirmations ---

func (a *App) notify(title, typ string) {
	if title == "" {
		return
	}
	a.mu.Lock()
	a.toasts = append(a.toasts, toastMsg{title: title, typ: typ})
	win := a.win
	a.mu.Unlock()
	if win != nil {
		// 1.0: repaint comes from a version change, not Invalidate.
		win.Update(a.bump)
	}
}

func (a *App) drainToasts() {
	c := ui.Current()
	a.mu.Lock()
	pending := a.toasts
	a.toasts = nil
	a.mu.Unlock()
	// Adding a toast writes signals, so do it after the view body, not in it.
	c.Post(func() {
		for _, t := range pending {
			c.AddToast(ui.Toast{Title: t.title, Type: t.typ})
		}
	})
}

func (a *App) confirm(title, message, button string, action func()) {
	a.confirmOpen = true
	a.confirmTitle = title
	a.confirmMessage = message
	a.confirmButton = button
	a.confirmAction = action
	a.bump()
}

// --- small lookups ---

type found[T any] struct {
	value T
	ok    bool
}

func (f found[T]) found() bool { return f.ok }

func (a *App) findGroup(id string) found[model.Group] {
	for _, g := range a.boot.Groups {
		if g.ID == id {
			return found[model.Group]{value: g, ok: true}
		}
	}
	return found[model.Group]{}
}

func (a *App) findConnection(id string) found[model.Connection] {
	for _, c := range a.boot.Connections {
		if c.ID == id {
			return found[model.Connection]{value: c, ok: true}
		}
	}
	return found[model.Connection]{}
}

func (a *App) findProxy(id string) found[model.Proxy] {
	for _, p := range a.boot.Proxies {
		if p.ID == id {
			return found[model.Proxy]{value: p, ok: true}
		}
	}
	return found[model.Proxy]{}
}

func (a *App) groupName(id string) string {
	if id == "" {
		return a.t("rootGroup")
	}
	return a.findGroup(id).value.Name
}

// --- helpers ---

func clone[T any](v T) T {
	b, err := json.Marshal(v)
	if err != nil {
		return v
	}
	var out T
	if err := json.Unmarshal(b, &out); err != nil {
		return v
	}
	return out
}

func (a *App) clientReady() bool { return a.boot.Client.Path != "" }
