package secret

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func newVault(t *testing.T) (*Manager, string) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "vault.json")
	return NewVaultOnly("rdp-cli-test", path), path
}

func TestVaultLifecycle(t *testing.T) {
	m, path := newVault(t)

	if _, err := m.Get("conn:1"); !errors.Is(err, ErrLocked) {
		t.Fatalf("expected ErrLocked before unlock, got %v", err)
	}
	if err := m.SetMasterPassword("hunter2"); err != nil {
		t.Fatalf("set master password: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("vault file not created: %v", err)
	}
	if err := m.Set("conn:1", "s3cret"); err != nil {
		t.Fatalf("set secret: %v", err)
	}
	got, err := m.Get("conn:1")
	if err != nil || got != "s3cret" {
		t.Fatalf("get = %q, err = %v", got, err)
	}

	// A second manager must unlock before reading.
	m2 := NewVaultOnly("rdp-cli-test", path)
	if _, err := m2.Get("conn:1"); !errors.Is(err, ErrLocked) {
		t.Fatalf("expected ErrLocked, got %v", err)
	}
	if err := m2.Unlock("wrong"); err == nil {
		t.Fatal("wrong master password should fail")
	}
	if err := m2.Unlock("hunter2"); err != nil {
		t.Fatalf("unlock: %v", err)
	}
	if v, err := m2.Get("conn:1"); err != nil || v != "s3cret" {
		t.Fatalf("after unlock get = %q, err = %v", v, err)
	}
}

func TestVaultDeleteAndLock(t *testing.T) {
	m, _ := newVault(t)
	if err := m.SetMasterPassword("hunter2"); err != nil {
		t.Fatal(err)
	}
	if err := m.Set("proxy:1", "pw"); err != nil {
		t.Fatal(err)
	}
	if !m.Has("proxy:1") {
		t.Fatal("Has should be true")
	}
	if err := m.Delete("proxy:1"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := m.Get("proxy:1"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
	if err := m.Delete("proxy:1"); err != nil {
		t.Fatalf("deleting a missing secret must not fail: %v", err)
	}
	m.Lock()
	if _, err := m.Get("proxy:1"); !errors.Is(err, ErrLocked) {
		t.Fatalf("expected ErrLocked after Lock, got %v", err)
	}
}

func TestVaultRequiresMasterPassword(t *testing.T) {
	dir := t.TempDir()
	m := NewVaultOnly("rdp-cli-test", filepath.Join(dir, "v.json"))
	if err := m.Set("conn:1", "x"); !errors.Is(err, ErrLocked) {
		t.Fatalf("expected ErrLocked, got %v", err)
	}
	if err := m.Unlock("whatever"); !errors.Is(err, ErrNoMasterPassword) {
		t.Fatalf("expected ErrNoMasterPassword, got %v", err)
	}
	if err := m.SetMasterPassword("short"); err == nil {
		t.Fatal("short master password should be rejected")
	}
}

func TestVaultRejectsDuplicateSetup(t *testing.T) {
	m, _ := newVault(t)
	if err := m.SetMasterPassword("hunter2"); err != nil {
		t.Fatal(err)
	}
	if err := m.SetMasterPassword("another"); err == nil {
		t.Fatal("second setup should fail")
	}
}

func TestStatus(t *testing.T) {
	m, path := newVault(t)
	st := m.Status()
	if st.Keyring {
		t.Fatal("vault-only manager must not report keyring")
	}
	if !st.NeedsSetup || st.NeedsUnlock {
		t.Fatalf("status = %+v", st)
	}
	if err := m.SetMasterPassword("hunter2"); err != nil {
		t.Fatal(err)
	}
	st = m.Status()
	if !st.VaultExists || !st.Unlocked || st.NeedsSetup || st.NeedsUnlock {
		t.Fatalf("status = %+v", st)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
}
