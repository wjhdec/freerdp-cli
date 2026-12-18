//go:build linux

package api

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCreateShortcut(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, ".local", "share"))
	desktop := filepath.Join(home, "Desktop")
	if err := os.MkdirAll(desktop, 0o755); err != nil {
		t.Fatal(err)
	}

	svc := newTestService(t)
	conn, err := svc.CreateConnection(ConnectionInput{Name: "db-01", Host: "10.0.0.5"})
	if err != nil {
		t.Fatal(err)
	}

	res, err := svc.CreateShortcut(ShortcutRequest{ConnectionID: conn.ID, Location: "desktop"})
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(res.Path) != desktop {
		t.Fatalf("shortcut path = %q, want a file in %q", res.Path, desktop)
	}
	data, err := os.ReadFile(res.Path)
	if err != nil {
		t.Fatal(err)
	}
	content := string(data)
	for _, want := range []string{
		"Name=db-01",
		`--connect "` + conn.ID + `"`,
		"Comment=db-01 · 10.0.0.5:3389",
	} {
		if !strings.Contains(content, want) {
			t.Errorf("shortcut missing %q:\n%s", want, content)
		}
	}

	if _, err := svc.CreateShortcut(ShortcutRequest{ConnectionID: conn.ID}); !errors.Is(err, ErrShortcutExists) {
		t.Fatalf("duplicate create = %v, want ErrShortcutExists", err)
	}
	if _, err := svc.CreateShortcut(ShortcutRequest{ConnectionID: conn.ID, Overwrite: true}); err != nil {
		t.Fatalf("overwrite: %v", err)
	}
	if _, err := svc.CreateShortcut(ShortcutRequest{ConnectionID: "conn_missing"}); err == nil {
		t.Fatal("missing connection should fail")
	}
}
