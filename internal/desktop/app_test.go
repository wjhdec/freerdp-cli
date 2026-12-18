package desktop

import (
	"fmt"
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/wjhdec/freerdp-cli/internal/api"
	"github.com/wjhdec/freerdp-cli/internal/model"
	"github.com/wjhdec/freerdp-cli/internal/platform"
	"github.com/wjhdec/freerdp-cli/internal/secret"
	"github.com/wjhdec/freerdp-cli/internal/store"
)

func newTestApp(t *testing.T) (*App, *api.Service) {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	svc := api.New(api.Deps{
		Store:   st,
		Secrets: secret.NewVaultOnly("freerdp-cli-test", filepath.Join(dir, "vault.json")),
		Paths: platform.Paths{
			DataDir:   dir,
			DBPath:    ":memory:",
			VaultPath: filepath.Join(dir, "vault.json"),
			LogDir:    dir,
		},
		Logger: logger,
		Close:  st.Close,
	})
	// A missing client keeps the tests independent of the machine's FreeRDP.
	if err := svc.SaveAppSettings(api.AppSettings{ClientPath: "/nonexistent/xfreerdp", Theme: "dark", Language: "zh-CN"}); err != nil {
		t.Fatalf("save settings: %v", err)
	}

	app := New(svc, logger)
	boot, err := svc.Bootstrap()
	if err != nil {
		t.Fatalf("bootstrap: %v", err)
	}
	app.applyBootstrap(boot, nil)
	return app, svc
}

// newTester builds a Tester and checks, at the end of the test, that the
// view made no untracked signal reads, static effects or owned writes.
func newTester(t *testing.T, view func()) *ui.Tester {
	t.Helper()
	tt := ui.NewTester(view, 1200, 800)
	t.Cleanup(func() {
		if u := tt.Untracked(); len(u) > 0 {
			t.Errorf("untracked signal reads: %v", u)
		}
		if s := tt.StaticEffects(); len(s) > 0 {
			t.Errorf("static effects: %v", s)
		}
		if w := tt.OwnedWrites(); len(w) > 0 {
			t.Errorf("owned writes: %v", w)
		}
	})
	return tt
}

func TestWorkspaceRenders(t *testing.T) {
	app, _ := newTestApp(t)
	tt := newTester(t, app.View)
	if !tt.HasText("FreeRDP CLI") {
		t.Fatalf("app name missing; texts: %q", tt.Texts())
	}
	if !tt.HasText("全局默认") {
		t.Fatalf("workspace missing; texts: %q", tt.Texts())
	}
	if !tt.HasText("环境配置") {
		t.Fatalf("environment section missing; texts: %q", tt.Texts())
	}
}

func TestCreateConnectionFromSidebar(t *testing.T) {
	app, svc := newTestApp(t)
	tt := newTester(t, app.View)
	if err := tt.Click("+ 新建连接"); err != nil {
		t.Fatalf("click: %v", err)
	}
	boot, err := svc.Bootstrap()
	if err != nil {
		t.Fatal(err)
	}
	if len(boot.Connections) != 1 {
		t.Fatalf("connections = %d", len(boot.Connections))
	}
	if app.sel.kind != selConnection || app.sel.id != boot.Connections[0].ID {
		t.Fatalf("selection = %+v", app.sel)
	}
	if !tt.HasText("凭据") {
		t.Fatalf("connection editor missing; texts: %q", tt.Texts())
	}
}

func TestInheritedValueShown(t *testing.T) {
	app, svc := newTestApp(t)
	username := "alice"
	if err := svc.SaveWorkspaceSettings(model.Settings{Username: &username}); err != nil {
		t.Fatal(err)
	}
	group, err := svc.CreateGroup(api.GroupInput{Name: "生产"})
	if err != nil {
		t.Fatal(err)
	}
	conn, err := svc.CreateConnection(api.ConnectionInput{GroupID: group.ID, Name: "db-01", Host: "10.0.0.5"})
	if err != nil {
		t.Fatal(err)
	}
	app.refresh()
	app.loadConnection(conn.ID)

	tt := newTester(t, app.View)
	if !tt.HasText("alice") {
		t.Fatalf("inherited username missing; texts: %q", tt.Texts())
	}
	if !tt.HasText("继承自 全局默认") {
		t.Fatalf("provenance badge missing; texts: %q", tt.Texts())
	}
}

func TestSwitchLanguage(t *testing.T) {
	app, _ := newTestApp(t)
	app.settings.Language = "en"
	tt := newTester(t, app.View)
	if !tt.HasText("Workspace") || !tt.HasText("Environment") {
		t.Fatalf("english texts missing; texts: %q", tt.Texts())
	}
}

func TestSystemThemeFollowsDesktop(t *testing.T) {
	app, _ := newTestApp(t)
	app.settings.Theme = "system"
	tt := newTester(t, app.View)

	tt.SetDark(true)
	app.bump()
	tt.Frame()
	dark := tt.Image().RGBAAt(5, 5)

	tt.SetDark(false)
	app.bump()
	tt.Frame()
	light := tt.Image().RGBAAt(5, 5)

	if dark.R > 100 || dark.G > 100 || dark.B > 100 {
		t.Fatalf("dark appearance rendered light: %v", dark)
	}
	if light.R < 200 || light.G < 200 || light.B < 200 {
		t.Fatalf("light appearance rendered dark: %v", light)
	}
}

func TestLightThemeSelector(t *testing.T) {
	app, _ := newTestApp(t)
	app.selectSettings()
	app.settings.Theme = "light"
	tt := newTester(t, app.View)
	tt.Frame()
	if !tt.HasText("浅色") {
		t.Fatalf("theme selector should show 浅色; texts: %q", tt.Texts())
	}
}

func TestGroupEditor(t *testing.T) {
	app, svc := newTestApp(t)
	g, err := svc.CreateGroup(api.GroupInput{Name: "客户A"})
	if err != nil {
		t.Fatal(err)
	}
	app.refresh()
	app.loadGroup(g.ID)
	tt := newTester(t, app.View)
	if !tt.HasText("客户A") {
		t.Fatalf("group name missing; texts: %q", tt.Texts())
	}
	if !tt.HasText("父分组") {
		t.Fatalf("parent picker missing; texts: %q", tt.Texts())
	}
}

func TestProxiesViewRenders(t *testing.T) {
	app, svc := newTestApp(t)
	if _, err := svc.SaveProxy(api.ProxyInput{Name: "office", Type: "socks5", Host: "10.0.0.2", Port: 1080}); err != nil {
		t.Fatal(err)
	}
	app.refresh()
	app.selectProxiesTab()
	tt := newTester(t, app.View)
	if !tt.HasText("代理列表") || !tt.HasText("office") {
		t.Fatalf("proxies tab missing; texts: %q", tt.Texts())
	}
}

func TestSettingsTabs(t *testing.T) {
	app, svc := newTestApp(t)
	if _, err := svc.SaveProxy(api.ProxyInput{Name: "office", Type: "socks5", Host: "10.0.0.2", Port: 1080}); err != nil {
		t.Fatal(err)
	}
	app.refresh()
	app.selectSettings()
	tt := newTester(t, app.View)
	if !tt.HasText("常规") || !tt.HasText("代理") {
		t.Fatalf("settings tabs missing; texts: %q", tt.Texts())
	}
	if !tt.HasText("RDP 客户端") {
		t.Fatalf("general tab missing; texts: %q", tt.Texts())
	}
	if err := tt.Click("代理"); err != nil {
		t.Fatalf("click proxies tab: %v", err)
	}
	if app.settingsTab != settingsTabProxies || !tt.HasText("代理列表") {
		t.Fatalf("proxies tab not shown; tab = %d, texts: %q", app.settingsTab, tt.Texts())
	}
	if err := tt.Click("常规"); err != nil {
		t.Fatalf("click general tab: %v", err)
	}
	if app.settingsTab != settingsTabGeneral || !tt.HasText("RDP 客户端") {
		t.Fatalf("general tab not shown; tab = %d, texts: %q", app.settingsTab, tt.Texts())
	}
}

func TestSettingsViewRenders(t *testing.T) {
	app, _ := newTestApp(t)
	app.selectSettings()
	tt := newTester(t, app.View)
	for _, want := range []string{"设置", "RDP 客户端", "导入 / 导出", "数据目录"} {
		if !tt.HasText(want) {
			t.Fatalf("%q missing; texts: %q", want, tt.Texts())
		}
	}
}

func TestSessionsPanel(t *testing.T) {
	app, _ := newTestApp(t)
	app.sessionsOpen = true
	tt := newTester(t, app.View)
	if !tt.HasText("暂无会话") {
		t.Fatalf("empty sessions missing; texts: %q", tt.Texts())
	}
}

func TestSessionsClearButton(t *testing.T) {
	app, _ := newTestApp(t)
	app.sessions = []model.Session{{
		ID: "s1", Connection: "db-01", State: model.SessionExited,
		StartedAt: 1000, EndedAt: 2000,
	}}
	app.sessionsOpen = true
	tt := newTester(t, app.View)
	if !tt.HasText("清理已结束") {
		t.Fatalf("clear button missing; texts: %q", tt.Texts())
	}
}

// A Connect result carries the session snapshot taken at process start. It is
// applied on the UI thread after the process may already have exited, so a
// stale "running" snapshot must never overwrite a terminal state. Otherwise
// the sessions panel keeps showing "运行中" for a client that has ended.
func TestMergeSessionKeepsTerminalState(t *testing.T) {
	app, _ := newTestApp(t)
	running := model.Session{
		ID: "s1", ConnectionID: "c1", Connection: "db-01",
		State: model.SessionRunning, StartedAt: 1000,
	}
	app.mergeSession(running)

	ended := running
	ended.State = model.SessionExited
	ended.EndedAt = 2000
	app.mergeSession(ended)

	// Late arrival of the stale snapshot captured by Connect.
	app.mergeSession(running)

	got := app.sessions[0]
	if got.State != model.SessionExited || got.EndedAt != 2000 {
		t.Fatalf("stale running snapshot overwrote the finished session: %+v", got)
	}
	if app.connectionRunning("c1") {
		t.Fatal("ended connection is still reported as running")
	}
}

func TestSessionLogDialog(t *testing.T) {
	app, _ := newTestApp(t)
	app.sessions = []model.Session{{
		ID: "s1", Connection: "db-01", State: model.SessionExited,
		StartedAt: 1000, EndedAt: 2000,
	}}
	app.sessionsOpen = true
	tt := newTester(t, app.View)
	if err := tt.Click("日志"); err != nil {
		t.Fatalf("click log: %v", err)
	}
	if !tt.HasText("会话日志") || !tt.HasText("暂无日志输出") {
		t.Fatalf("log dialog missing; texts: %q", tt.Texts())
	}
}

// The log box must stay inside the window at any zoom: it used to be a
// fixed 760x400, which overflowed the 1200x800 window at zoom 2.
func TestSessionLogTextStaysInsideBox(t *testing.T) {
	for _, zoom := range []float32{1, 2} {
		t.Run(fmt.Sprintf("zoom%.0f", zoom), func(t *testing.T) {
			app, _ := newTestApp(t)
			app.settings.Zoom = zoom
			app.sessions = []model.Session{{
				ID: "s1", Connection: "db-01", State: model.SessionExited,
				StartedAt: 1000, EndedAt: 2000,
			}}
			app.openSessionLog(app.sessions[0])
			text := strings.Repeat("abcdefghij", 60) + "\n" + strings.Repeat("log line\n", 20)
			app.logText = text

			tt := newTester(t, app.View)
			box, ok := tt.Find("logContent")
			if !ok {
				t.Fatalf("log box not found; texts: %q", tt.Texts())
			}
			if box.X < 0 || box.X+box.W > 1200 || box.Y < 0 || box.Y+box.H > 800 {
				t.Fatalf("log box leaves the 1200x800 window: %+v", box)
			}
			tr, ok := tt.Find(text)
			if !ok {
				t.Fatalf("log text not found; texts: %q", tt.Texts())
			}
			if tr.W > box.W {
				t.Fatalf("log text %.0f wide exceeds the %.0f box: %+v", tr.W, box.W, tr)
			}
		})
	}
}

func TestAppLogButtons(t *testing.T) {
	app, _ := newTestApp(t)
	app.selectSettings()
	tt := newTester(t, app.View)
	if !tt.HasText("查看应用日志") || !tt.HasText("打开日志目录") {
		t.Fatalf("log buttons missing; texts: %q", tt.Texts())
	}
}

func TestResetInheritedFields(t *testing.T) {
	app, svc := newTestApp(t)
	res := model.Resolution{Mode: model.ResolutionFixed, Width: 1600, Height: 900}
	username := "bob"
	conn, err := svc.CreateConnection(api.ConnectionInput{
		Name: "c", Host: "10.0.0.1",
		Settings: model.Settings{Resolution: &res, Username: &username},
	})
	if err != nil {
		t.Fatal(err)
	}
	app.refresh()
	app.loadConnection(conn.ID)

	tt := newTester(t, app.View)
	if err := tt.Click("恢复继承 分辨率"); err != nil {
		t.Fatalf("reset resolution: %v", err)
	}
	if app.conn.Settings.Resolution != nil {
		t.Fatalf("resolution still overridden: %+v", app.conn.Settings.Resolution)
	}
	if err := tt.Click("恢复继承 用户名"); err != nil {
		t.Fatalf("reset username: %v", err)
	}
	if app.conn.Settings.Username != nil {
		t.Fatalf("username still overridden: %q", *app.conn.Settings.Username)
	}
	// The Save button reads the dirty signal, not the plain bool. Clicking
	// "恢复继承" must flip both, otherwise the button stays greyed out.
	if !app.sigBool("conn.dirty", false).Peek() {
		t.Fatal("dirty signal not set after reset; Save stays disabled")
	}
}

func TestSmartSizingField(t *testing.T) {
	app, svc := newTestApp(t)
	conn, err := svc.CreateConnection(api.ConnectionInput{Name: "c", Host: "10.0.0.1"})
	if err != nil {
		t.Fatal(err)
	}
	app.refresh()
	app.loadConnection(conn.ID)

	tt := newTester(t, app.View)
	if !tt.HasText("允许缩放窗口（本地缩放）") {
		t.Fatalf("smart sizing field missing; texts: %q", tt.Texts())
	}
}

func TestAutoEnglishIMEField(t *testing.T) {
	app, svc := newTestApp(t)
	conn, err := svc.CreateConnection(api.ConnectionInput{Name: "c", Host: "10.0.0.1"})
	if err != nil {
		t.Fatal(err)
	}
	app.refresh()
	app.loadConnection(conn.ID)

	tt := newTester(t, app.View)
	if !tt.HasText("连接时切换到英文输入法") {
		t.Fatalf("auto English IME field missing; texts: %q", tt.Texts())
	}
}

func TestConnectionSave(t *testing.T) {
	app, svc := newTestApp(t)
	conn, err := svc.CreateConnection(api.ConnectionInput{Name: "c", Host: "10.0.0.1", Port: 3389})
	if err != nil {
		t.Fatal(err)
	}
	app.refresh()
	app.loadConnection(conn.ID)
	app.conn.Name = "renamed"
	app.connDirty = true
	app.setSigBool("conn.dirty", true)
	app.bump()

	tt := newTester(t, app.View)
	if err := tt.Click("保存"); err != nil {
		t.Fatalf("click save: %v", err)
	}

	boot, err := svc.Bootstrap()
	if err != nil {
		t.Fatal(err)
	}
	if len(boot.Connections) != 1 || boot.Connections[0].Name != "renamed" {
		t.Fatalf("connection not saved: %+v", boot.Connections)
	}
}

func TestSettingsViewFontControls(t *testing.T) {
	app, _ := newTestApp(t)
	app.selectSettings()
	tt := newTester(t, app.View)
	for _, want := range []string{"外观", "字体", "字号", "系统默认", "界面缩放"} {
		if !tt.HasText(want) {
			t.Fatalf("%q missing; texts: %q", want, tt.Texts())
		}
	}
}

func TestFontOptionsIncludeTypedFamily(t *testing.T) {
	app, _ := newTestApp(t)
	opts := app.fontOptions("My Font")
	if len(opts) == 0 || opts[0] != app.t("fontSystem") {
		t.Fatalf("options = %q", opts)
	}
	found := false
	for _, o := range opts {
		if o == "My Font" {
			found = true
		}
	}
	if !found {
		t.Fatalf("typed family missing from options: %q", opts)
	}
}

func TestZoomAppliesToView(t *testing.T) {
	app, _ := newTestApp(t)
	app.settings.Zoom = 1.5
	var ctx *ui.Context
	tt := newTester(t, func() {
		ctx = ui.Current()
		app.View()
	})
	tt.Frame()
	if got := ctx.Zoom(); got != 1.5 {
		t.Fatalf("zoom = %v, want 1.5", got)
	}

	app.settings.Zoom = 0
	app.bump()
	tt.Frame()
	if got := ctx.Zoom(); got != 1 {
		t.Fatalf("zoom = %v, want 1", got)
	}
}

func TestFontSettingsApplyToTheme(t *testing.T) {
	app, _ := newTestApp(t)
	app.settings.FontFamily = "Sans"
	app.settings.FontSize = 20
	tt := newTester(t, app.View)
	tt.Frame()
	if got := app.darkTheme.Font; got != "Sans" {
		t.Fatalf("theme font = %q, want Sans", got)
	}
	if got := app.darkTheme.FontSize; got != 20 {
		t.Fatalf("theme font size = %v, want 20", got)
	}

	app.settings.FontFamily = ""
	app.settings.FontSize = 0
	app.bump()
	tt.Frame()
	if got := app.darkTheme.Font; got != "" {
		t.Fatalf("theme font = %q, want empty", got)
	}
	if got := app.darkTheme.FontSize; got != app.defaultFontSize {
		t.Fatalf("theme font size = %v, want default %v", got, app.defaultFontSize)
	}
}
