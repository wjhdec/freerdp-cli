package desktop

import (
	"testing"

	"github.com/wjhdec/freerdp-cli/internal/api"
)

func TestShortcutDialogFromSidebar(t *testing.T) {
	app, svc := newTestApp(t)
	conn, err := svc.CreateConnection(api.ConnectionInput{Name: "db-01", Host: "10.0.0.5"})
	if err != nil {
		t.Fatal(err)
	}
	app.refresh()

	tt := newTester(t, app.View)
	if err := tt.RightClick("db-01"); err != nil {
		t.Fatalf("right click: %v", err)
	}
	found := false
	for _, item := range tt.Menu() {
		if item == "创建快捷方式" {
			found = true
		}
	}
	if !found {
		t.Fatalf("menu = %q", tt.Menu())
	}
	if err := tt.ChooseMenuItem("创建快捷方式"); err != nil {
		t.Fatalf("choose menu item: %v", err)
	}
	for _, want := range []string{
		"创建快捷方式",
		"双击快捷方式会打开 FreeRDP CLI 并直接连接；快捷方式不保存密码。",
		"桌面",
	} {
		if !tt.HasText(want) {
			t.Fatalf("%q missing; texts: %q", want, tt.Texts())
		}
	}
	if app.shortcutConn.ID != conn.ID || app.shortcutName != "db-01" || app.shortcutLocation != "desktop" {
		t.Fatalf("dialog state = %+v", app)
	}
}

func TestQueueConnectAfterLoad(t *testing.T) {
	app, svc := newTestApp(t)
	conn, err := svc.CreateConnection(api.ConnectionInput{Name: "db-01", Host: "10.0.0.5"})
	if err != nil {
		t.Fatal(err)
	}

	// The window does not exist in this test, which is the initial launch
	// path: the ID waits for the next bootstrap and then opens the editor.
	app.QueueConnect(conn.ID)
	app.refresh()

	if app.sel.kind != selConnection || app.sel.id != conn.ID {
		t.Fatalf("selection = %+v", app.sel)
	}
	if !app.connectOpen {
		t.Fatal("a connection without a saved password should ask for one")
	}
}

func TestQueueConnectMissing(t *testing.T) {
	app, _ := newTestApp(t)
	app.QueueConnect("conn_missing")
	app.refresh()
	if app.sel.kind != selWorkspace {
		t.Fatalf("selection = %+v", app.sel)
	}
}
