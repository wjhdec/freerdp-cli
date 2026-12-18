package api

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/wjhdec/freerdp-cli/internal/model"
	"github.com/wjhdec/freerdp-cli/internal/platform"
	"github.com/wjhdec/freerdp-cli/internal/secret"
	"github.com/wjhdec/freerdp-cli/internal/store"
)

func newTestService(t *testing.T) *Service {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { st.Close() })
	sec := secret.NewVaultOnly("rdp-cli-test", filepath.Join(dir, "vault.json"))
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return New(Deps{
		Store:   st,
		Secrets: sec,
		Paths:   platform.Paths{DataDir: dir, DBPath: ":memory:", VaultPath: filepath.Join(dir, "vault.json"), LogDir: dir},
		Logger:  logger,
	})
}

func sp(s string) *string { return &s }

// Sessions left as "running" by a previous run have no client process to
// disconnect. They must be finalised when the catalog is loaded so they can
// be cleared, while sessions started by this process stay running.
func TestBootstrapReconcilesStaleSessions(t *testing.T) {
	svc := newTestService(t)
	stale := model.Session{ID: "old", ConnectionID: "c1", Connection: "db-01", State: model.SessionRunning, StartedAt: 1000}
	fresh := model.Session{ID: "new", ConnectionID: "c1", Connection: "db-01", State: model.SessionRunning, StartedAt: time.Now().UnixMilli()}
	if err := svc.store.InsertSession(stale); err != nil {
		t.Fatal(err)
	}
	if err := svc.store.InsertSession(fresh); err != nil {
		t.Fatal(err)
	}

	b, err := svc.Bootstrap()
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]model.Session{}
	for _, s := range b.Sessions {
		got[s.ID] = s
	}
	if st := got["old"].State; st != model.SessionFailed {
		t.Fatalf("stale session state = %q, want failed", st)
	}
	if st := got["new"].State; st != model.SessionRunning {
		t.Fatalf("fresh session state = %q, want running", st)
	}

	rows, err := svc.store.Sessions(10)
	if err != nil {
		t.Fatal(err)
	}
	db := map[string]model.Session{}
	for _, s := range rows {
		db[s.ID] = s
	}
	if db["old"].State != model.SessionFailed || db["old"].EndedAt == 0 {
		t.Fatalf("stale session not finalised in DB: %+v", db["old"])
	}
}

func TestNestedGroupInheritance(t *testing.T) {
	svc := newTestService(t)

	res := model.Resolution{Mode: model.ResolutionFixed, Width: 1600, Height: 900}
	proxyRef := model.ProxyRef{Mode: model.ProxyUse, ID: "pxy_1"}
	if err := svc.SaveWorkspaceSettings(model.Settings{}); err != nil {
		t.Fatal(err)
	}
	root, err := svc.CreateGroup(GroupInput{Name: "客户A"})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.UpdateGroup(model.Group{ID: root.ID, Name: root.Name, Settings: model.Settings{
		Resolution: &res,
		Proxy:      &proxyRef,
	}}); err != nil {
		t.Fatal(err)
	}
	child, err := svc.CreateGroup(GroupInput{Name: "生产", ParentID: root.ID})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.UpdateGroup(model.Group{ID: child.ID, Name: child.Name, ParentID: root.ID, Settings: model.Settings{
		Username: sp("alice"),
	}}); err != nil {
		t.Fatal(err)
	}

	conn, err := svc.CreateConnection(ConnectionInput{GroupID: child.ID, Name: "db-01", Host: "10.0.0.5"})
	if err != nil {
		t.Fatal(err)
	}

	view, err := svc.EffectiveFor(conn.ID)
	if err != nil {
		t.Fatal(err)
	}
	if view.Effective.Username != "alice" {
		t.Fatalf("username = %q", view.Effective.Username)
	}
	if view.Effective.Resolution.Width != 1600 {
		t.Fatalf("resolution = %+v", view.Effective.Resolution)
	}
	if view.Provenance["resolution"] != "客户A" {
		t.Fatalf("resolution provenance = %q", view.Provenance["resolution"])
	}
	if view.Provenance["username"] != "生产" {
		t.Fatalf("username provenance = %q", view.Provenance["username"])
	}
	if view.Effective.Proxy.Mode != model.ProxyUse {
		t.Fatalf("proxy = %+v", view.Effective.Proxy)
	}
}

func TestGroupCycleRejected(t *testing.T) {
	svc := newTestService(t)
	root, _ := svc.CreateGroup(GroupInput{Name: "root"})
	child, _ := svc.CreateGroup(GroupInput{Name: "child", ParentID: root.ID})

	if err := svc.UpdateGroup(model.Group{ID: root.ID, Name: "root", ParentID: child.ID}); err == nil {
		t.Fatal("expected cycle error")
	}
	if err := svc.UpdateGroup(model.Group{ID: root.ID, Name: "root", ParentID: root.ID}); err == nil {
		t.Fatal("expected self-parent error")
	}
}

func TestResolveDraftUsesGroupChain(t *testing.T) {
	svc := newTestService(t)
	g, _ := svc.CreateGroup(GroupInput{Name: "环境"})
	port := 13389
	if err := svc.UpdateGroup(model.Group{ID: g.ID, Name: g.Name, Settings: model.Settings{Port: &port}}); err != nil {
		t.Fatal(err)
	}
	view, err := svc.ResolveDraft(model.Connection{GroupID: g.ID, Host: "h", Name: "draft"})
	if err != nil {
		t.Fatal(err)
	}
	if view.Effective.Port != 13389 {
		t.Fatalf("port = %d", view.Effective.Port)
	}
	if view.Provenance["port"] != "环境" {
		t.Fatalf("provenance = %q", view.Provenance["port"])
	}
}

func TestConnectionPasswordStoredAndDetected(t *testing.T) {
	svc := newTestService(t)
	conn, err := svc.CreateConnection(ConnectionInput{Name: "c", Host: "h"})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.SaveConnectionPassword(conn.ID, "pw"); err == nil {
		t.Fatal("saving before master password must fail")
	}
	if err := svc.SetMasterPassword("hunter2"); err != nil {
		t.Fatal(err)
	}
	if err := svc.SaveConnectionPassword(conn.ID, "pw"); err != nil {
		t.Fatal(err)
	}
	view, err := svc.EffectiveFor(conn.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !view.HasPassword {
		t.Fatal("HasPassword should be true")
	}
	if err := svc.ClearConnectionPassword(conn.ID); err != nil {
		t.Fatal(err)
	}
	view, _ = svc.EffectiveFor(conn.ID)
	if view.HasPassword {
		t.Fatal("HasPassword should be false after clearing")
	}
}

func TestParseRDPFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "office.rdp")
	content := `full address:s:rdp.example.com:3390
username:s:alice
domain:s:CORP
screen mode id:i:2
session bpp:i:24
audiomode:i:2
redirectclipboard:i:1
administrative session:i:1
gatewayhostname:s:gw.example.com
alternate shell:s:cmd.exe
`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	conn, err := ParseRDPFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if conn.Host != "rdp.example.com" || conn.Port != 3390 {
		t.Fatalf("address = %s:%d", conn.Host, conn.Port)
	}
	if conn.Name != "office" {
		t.Fatalf("name = %q", conn.Name)
	}
	st := conn.Settings
	if st.Username == nil || *st.Username != "alice" {
		t.Fatalf("username = %v", st.Username)
	}
	if st.Domain == nil || *st.Domain != "CORP" {
		t.Fatalf("domain = %v", st.Domain)
	}
	if st.Resolution == nil || st.Resolution.Mode != model.ResolutionFullscreen {
		t.Fatalf("resolution = %+v", st.Resolution)
	}
	if st.ColorDepth == nil || *st.ColorDepth != 24 {
		t.Fatalf("bpp = %v", st.ColorDepth)
	}
	if st.Audio == nil || *st.Audio != model.AudioOff {
		t.Fatalf("audio = %v", st.Audio)
	}
	if st.AdminSession == nil || !*st.AdminSession {
		t.Fatal("admin session not parsed")
	}
	if st.Gateway == nil || st.Gateway.Host != "gw.example.com" {
		t.Fatalf("gateway = %+v", st.Gateway)
	}
	if len(st.ExtraArgs) == 0 {
		t.Fatal("extra args should contain the alternate shell")
	}
}

func TestExportImportRoundTrip(t *testing.T) {
	src := newTestService(t)
	g, _ := src.CreateGroup(GroupInput{Name: "环境A"})
	_, _ = src.CreateConnection(ConnectionInput{GroupID: g.ID, Name: "c1", Host: "10.0.0.1"})
	_, _ = src.SaveProxy(ProxyInput{Name: "p", Type: "socks5", Host: "1.2.3.4", Port: 1080})

	path := filepath.Join(t.TempDir(), "backup.json")
	if err := src.ExportJSON(path); err != nil {
		t.Fatal(err)
	}

	dst := newTestService(t)
	n, err := dst.ImportJSON(path)
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("imported = %d", n)
	}
	boot, err := dst.Bootstrap()
	if err != nil {
		t.Fatal(err)
	}
	if len(boot.Groups) != 1 || len(boot.Connections) != 1 || len(boot.Proxies) != 1 {
		t.Fatalf("bootstrap = groups:%d conns:%d proxies:%d", len(boot.Groups), len(boot.Connections), len(boot.Proxies))
	}
	if boot.Connections[0].GroupID != boot.Groups[0].ID {
		t.Fatal("group relationship lost during import")
	}

	// Importing twice must not collide on IDs.
	if _, err := dst.ImportJSON(path); err != nil {
		t.Fatalf("second import: %v", err)
	}
	boot, _ = dst.Bootstrap()
	if len(boot.Connections) != 2 {
		t.Fatalf("connections after second import = %d", len(boot.Connections))
	}
}

func TestSaveProxyKeepsPassword(t *testing.T) {
	svc := newTestService(t)
	if err := svc.SetMasterPassword("hunter2"); err != nil {
		t.Fatal(err)
	}
	p, err := svc.SaveProxy(ProxyInput{Name: "p", Type: "socks5", Host: "1.2.3.4", Port: 1080, Username: "u", Password: "pw"})
	if err != nil {
		t.Fatal(err)
	}
	if p.PasswordRef != "proxy:"+p.ID {
		t.Fatalf("ref = %q", p.PasswordRef)
	}
	if _, err := svc.SaveProxy(ProxyInput{ID: p.ID, Name: "p2", Type: "socks5", Host: "1.2.3.4", Port: 1080}); err != nil {
		t.Fatal(err)
	}
	if !svc.secrets.Has("proxy:" + p.ID) {
		t.Fatal("password should survive an update without a new password")
	}
}

func TestDuplicateConnection(t *testing.T) {
	svc := newTestService(t)
	c, _ := svc.CreateConnection(ConnectionInput{Name: "c", Host: "h"})
	dup, err := svc.DuplicateConnection(c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if dup.ID == c.ID || dup.Name == c.Name {
		t.Fatalf("duplicate = %+v", dup)
	}
}

func TestAppSettingsFontRoundTrip(t *testing.T) {
	svc := newTestService(t)
	in := AppSettings{Theme: "dark", Language: "zh-CN", FontFamily: "Noto Sans CJK SC", FontSize: 16.5, Zoom: 1.25}
	if err := svc.SaveAppSettings(in); err != nil {
		t.Fatal(err)
	}
	got, err := svc.AppSettings()
	if err != nil {
		t.Fatal(err)
	}
	if got.FontFamily != in.FontFamily || got.FontSize != in.FontSize || got.Zoom != in.Zoom {
		t.Fatalf("appearance settings = %q/%v/%v, want %q/%v/%v",
			got.FontFamily, got.FontSize, got.Zoom, in.FontFamily, in.FontSize, in.Zoom)
	}

	// Out-of-range values are treated as unset rather than rendered tiny or huge.
	in.FontSize = 200
	in.Zoom = 9
	if err := svc.SaveAppSettings(in); err != nil {
		t.Fatal(err)
	}
	got, err = svc.AppSettings()
	if err != nil {
		t.Fatal(err)
	}
	if got.FontSize != 0 || got.Zoom != 0 {
		t.Fatalf("invalid font size/zoom = %v/%v, want 0/0", got.FontSize, got.Zoom)
	}
}
