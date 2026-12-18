//go:build linux

package shortcut

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func withDestination(t *testing.T, dir string) {
	t.Helper()
	old := destination
	destination = func(Location) (string, error) { return dir, nil }
	t.Cleanup(func() { destination = old })
}

func TestCreateDesktopEntry(t *testing.T) {
	dir := t.TempDir()
	withDestination(t, dir)
	oldTrust := trustDesktop
	trustDesktop = func(string) error { return nil }
	t.Cleanup(func() { trustDesktop = oldTrust })

	exe := filepath.Join(dir, "freerdp-cli")
	if err := os.WriteFile(exe, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	icon := filepath.Join(dir, "freerdp-cli.png")
	if err := os.WriteFile(icon, []byte("png"), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := Create(Options{
		Name:         "办公室: 生产/测试",
		Comment:      "10.0.0.1:3389",
		ConnectionID: "conn_abc",
		Location:     Desktop,
		Executable:   exe,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(res.Path, ".desktop") {
		t.Fatalf("path = %q", res.Path)
	}
	data, err := os.ReadFile(res.Path)
	if err != nil {
		t.Fatal(err)
	}
	content := string(data)
	for _, want := range []string{
		"Name=办公室: 生产/测试",
		`Exec="` + exe + `" --connect "conn_abc"`,
		"Icon=" + icon,
		"Terminal=false",
	} {
		if !strings.Contains(content, want) {
			t.Errorf("entry missing %q:\n%s", want, content)
		}
	}
	info, err := os.Stat(res.Path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&0o100 == 0 {
		t.Fatalf("desktop entry is not executable: %v", info.Mode())
	}

	if _, err := Create(Options{Name: "办公室: 生产/测试", ConnectionID: "conn_abc", Location: Desktop, Executable: exe}); !errors.Is(err, ErrExists) {
		t.Fatalf("second create = %v, want ErrExists", err)
	}
	if _, err := Create(Options{Name: "办公室: 生产/测试", ConnectionID: "conn_abc", Location: Desktop, Executable: exe, Overwrite: true}); err != nil {
		t.Fatalf("overwrite: %v", err)
	}
}

func TestCreateWarnsWhenTrustFails(t *testing.T) {
	dir := t.TempDir()
	withDestination(t, dir)
	oldTrust := trustDesktop
	trustDesktop = func(string) error { return errors.New("no gio") }
	t.Cleanup(func() { trustDesktop = oldTrust })

	exe := filepath.Join(dir, "freerdp-cli")
	if err := os.WriteFile(exe, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	res, err := Create(Options{Name: "lab", ConnectionID: "conn_abc", Location: Desktop, Executable: exe})
	if err != nil {
		t.Fatal(err)
	}
	if res.Warning == "" {
		t.Fatal("expected a trust warning")
	}
}

func TestPlatformDestination(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, "data"))
	config := filepath.Join(home, "config")
	t.Setenv("XDG_CONFIG_HOME", config)
	if err := os.MkdirAll(config, 0o755); err != nil {
		t.Fatal(err)
	}
	desktop := filepath.Join(home, "桌面")
	if err := os.WriteFile(filepath.Join(config, "user-dirs.dirs"), []byte(`XDG_DESKTOP_DIR="$HOME/桌面"`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := platformDestination(Desktop)
	if err != nil || got != desktop {
		t.Fatalf("desktop = %q, %v; want %q", got, err, desktop)
	}
	got, err = platformDestination(Menu)
	if err != nil || got != filepath.Join(home, "data", "applications") {
		t.Fatalf("menu = %q, %v", got, err)
	}
}
