package store

import (
	"errors"
	"testing"

	"github.com/wjhdec/freerdp-cli/internal/model"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestWorkspaceRoundTrip(t *testing.T) {
	s := newTestStore(t)
	w, err := s.Workspace()
	if err != nil {
		t.Fatalf("workspace: %v", err)
	}
	if w.Settings.Port != nil {
		t.Fatalf("fresh workspace should have no overrides")
	}
	port := 13389
	if err := s.SaveWorkspaceSettings(model.Settings{Port: &port}); err != nil {
		t.Fatalf("save: %v", err)
	}
	w, _ = s.Workspace()
	if w.Settings.Port == nil || *w.Settings.Port != 13389 {
		t.Fatalf("settings not persisted: %+v", w.Settings)
	}
}

func TestGroupCRUDAndCascade(t *testing.T) {
	s := newTestStore(t)
	root := model.Group{ID: "g1", Name: "环境A"}
	child := model.Group{ID: "g2", ParentID: "g1", Name: "子环境"}
	if err := s.CreateGroup(root); err != nil {
		t.Fatalf("create root: %v", err)
	}
	if err := s.CreateGroup(child); err != nil {
		t.Fatalf("create child: %v", err)
	}
	groups, err := s.Groups()
	if err != nil || len(groups) != 2 {
		t.Fatalf("groups = %v, err = %v", groups, err)
	}
	if err := s.CreateConnection(model.Connection{ID: "c1", GroupID: "g2", Name: "host", Host: "10.0.0.1"}); err != nil {
		t.Fatalf("create conn: %v", err)
	}
	if err := s.DeleteGroup("g1"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	conns, _ := s.Connections()
	if len(conns) != 0 {
		t.Fatalf("connections should cascade delete, got %d", len(conns))
	}
	if err := s.DeleteGroup("g1"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second delete should be ErrNotFound, got %v", err)
	}
}

func TestConnectionCRUD(t *testing.T) {
	s := newTestStore(t)
	clip := model.ClipboardOff
	c := model.Connection{ID: "c1", Name: "db-01", Host: "10.0.0.5", Settings: model.Settings{Clipboard: &clip}}
	if err := s.CreateConnection(c); err != nil {
		t.Fatalf("create: %v", err)
	}
	got, err := s.Connection("c1")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.Port != 3389 {
		t.Fatalf("default port = %d", got.Port)
	}
	if got.Settings.Clipboard == nil || *got.Settings.Clipboard != model.ClipboardOff {
		t.Fatalf("settings lost: %+v", got.Settings)
	}
	got.Name = "db-02"
	if err := s.UpdateConnection(got); err != nil {
		t.Fatalf("update: %v", err)
	}
	got, _ = s.Connection("c1")
	if got.Name != "db-02" {
		t.Fatalf("name = %q", got.Name)
	}
	if err := s.DeleteConnection("c1"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := s.Connection("c1"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
}

func TestProxyCRUD(t *testing.T) {
	s := newTestStore(t)
	p := model.Proxy{ID: "p1", Name: "办公代理", Type: "socks5", Host: "1.2.3.4", Port: 1080}
	if err := s.CreateProxy(p); err != nil {
		t.Fatalf("create: %v", err)
	}
	got, err := s.Proxy("p1")
	if err != nil || got.Host != "1.2.3.4" {
		t.Fatalf("proxy = %+v, err = %v", got, err)
	}
	got.Port = 1081
	if err := s.UpdateProxy(got); err != nil {
		t.Fatalf("update: %v", err)
	}
	if err := s.DeleteProxy("p1"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := s.Proxy("p1"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
}

func TestSessions(t *testing.T) {
	s := newTestStore(t)
	sess := model.Session{ID: "s1", ConnectionID: "c1", Connection: "db-01", PID: 123, Binary: "xfreerdp", State: model.SessionRunning, StartedAt: 1000}
	if err := s.InsertSession(sess); err != nil {
		t.Fatalf("insert: %v", err)
	}
	if err := s.FinishSession("s1", 2000, 1, model.SessionExited, ""); err != nil {
		t.Fatalf("finish: %v", err)
	}
	list, err := s.Sessions(10)
	if err != nil || len(list) != 1 {
		t.Fatalf("sessions = %v, err = %v", list, err)
	}
	if list[0].State != model.SessionExited || list[0].ExitCode != 1 || list[0].EndedAt != 2000 {
		t.Fatalf("session = %+v", list[0])
	}
}

func TestDeleteFinishedSessions(t *testing.T) {
	s := newTestStore(t)
	for _, sess := range []model.Session{
		{ID: "running", Connection: "a", State: model.SessionRunning, StartedAt: 3000},
		{ID: "exited", Connection: "b", State: model.SessionExited, StartedAt: 2000},
		{ID: "failed", Connection: "c", State: model.SessionFailed, StartedAt: 1000},
	} {
		if err := s.InsertSession(sess); err != nil {
			t.Fatalf("insert %s: %v", sess.ID, err)
		}
	}

	n, err := s.DeleteFinishedSessions()
	if err != nil {
		t.Fatalf("delete: %v", err)
	}
	if n != 2 {
		t.Fatalf("deleted = %d, want 2", n)
	}
	list, err := s.Sessions(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].ID != "running" {
		t.Fatalf("remaining = %+v", list)
	}
}

func TestSessionLog(t *testing.T) {
	s := newTestStore(t)
	sess := model.Session{ID: "s1", Connection: "db-01", State: model.SessionExited, StartedAt: 1000, EndedAt: 2000}
	if err := s.InsertSession(sess); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveSessionLog("s1", "connecting...\nerror: certificate"); err != nil {
		t.Fatal(err)
	}
	out, err := s.SessionLog("s1")
	if err != nil || out != "connecting...\nerror: certificate" {
		t.Fatalf("log = %q, err = %v", out, err)
	}
	if err := s.SaveSessionLog("s1", "replaced"); err != nil {
		t.Fatal(err)
	}
	out, _ = s.SessionLog("s1")
	if out != "replaced" {
		t.Fatalf("updated log = %q", out)
	}
	if _, err := s.DeleteFinishedSessions(); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SessionLog("s1"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("log should follow its session on delete, err = %v", err)
	}
}

func TestAppSettings(t *testing.T) {
	s := newTestStore(t)
	if _, ok, err := s.GetAppSetting("missing"); ok || err != nil {
		t.Fatalf("missing key: ok=%v err=%v", ok, err)
	}
	if err := s.SetAppSetting("clientPath", "/usr/bin/xfreerdp3"); err != nil {
		t.Fatalf("set: %v", err)
	}
	if err := s.SetAppSetting("clientPath", "/usr/bin/xfreerdp"); err != nil {
		t.Fatalf("overwrite: %v", err)
	}
	v, ok, _ := s.GetAppSetting("clientPath")
	if !ok || v != "/usr/bin/xfreerdp" {
		t.Fatalf("value = %q ok = %v", v, ok)
	}
}
