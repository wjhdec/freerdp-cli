// Package secret stores credentials.
//
// Two backends are supported:
//
//   - The operating system keychain (Windows Credential Manager, macOS
//     Keychain, Linux Secret Service) when available.
//   - A local vault file encrypted with a master password, used when no
//     keychain is available.
//
// Secrets are never written to the database or to the command line.
package secret

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/zalando/go-keyring"
	"golang.org/x/crypto/scrypt"
)

var (
	// ErrLocked is returned when the vault has not been unlocked yet.
	ErrLocked = errors.New("密码库未解锁")
	// ErrNoMasterPassword is returned when the vault has no master password set.
	ErrNoMasterPassword = errors.New("尚未设置主密码")
	// ErrNotFound is returned when a secret does not exist.
	ErrNotFound = errors.New("凭据不存在")
)

// Status describes the credential backend state.
type Status struct {
	Keyring     bool   `json:"keyring"`
	VaultExists bool   `json:"vaultExists"`
	Unlocked    bool   `json:"unlocked"`
	NeedsSetup  bool   `json:"needsSetup"`
	NeedsUnlock bool   `json:"needsUnlock"`
	Backend     string `json:"backend"` // "keyring" | "vault"
}

type vaultFile struct {
	Version int               `json:"version"`
	Salt    string            `json:"salt"`
	N       int               `json:"n"`
	R       int               `json:"r"`
	P       int               `json:"p"`
	Nonce   string            `json:"nonce"`
	DEK     string            `json:"dek"`
	Entries map[string]string `json:"entries"`
}

// Manager resolves credentials from the keychain or the encrypted vault.
type Manager struct {
	service   string
	vaultPath string

	mu        sync.Mutex
	keyringOK bool
	checked   bool
	dek       []byte
	vault     *vaultFile
}

// New creates a manager. service is the keychain namespace, vaultPath is where
// the fallback vault lives.
func New(service, vaultPath string) *Manager {
	return &Manager{service: service, vaultPath: vaultPath}
}

// NewVaultOnly creates a manager that always uses the encrypted vault. It is
// used when the user disables the keychain or when no keychain is available.
func NewVaultOnly(service, vaultPath string) *Manager {
	return &Manager{service: service, vaultPath: vaultPath, checked: true, keyringOK: false}
}

// KeyringAvailable probes the OS keychain once and caches the result.
func (m *Manager) KeyringAvailable() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.checked {
		return m.keyringOK
	}
	m.checked = true
	m.keyringOK = probeKeyring(m.service)
	return m.keyringOK
}

func probeKeyring(service string) bool {
	done := make(chan bool, 1)
	go func() {
		const probeKey = "__rdp_cli_probe__"
		if err := keyring.Set(service, probeKey, "1"); err != nil {
			done <- false
			return
		}
		v, err := keyring.Get(service, probeKey)
		_ = keyring.Delete(service, probeKey)
		done <- err == nil && v == "1"
	}()
	select {
	case ok := <-done:
		return ok
	case <-time.After(2 * time.Second):
		return false
	}
}

// Status reports the current backend state.
func (m *Manager) Status() Status {
	st := Status{Keyring: m.KeyringAvailable(), Backend: "vault"}
	if st.Keyring {
		st.Backend = "keyring"
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, err := os.Stat(m.vaultPath); err == nil {
		st.VaultExists = true
	}
	st.Unlocked = m.dek != nil
	st.NeedsSetup = !st.Keyring && !st.VaultExists
	st.NeedsUnlock = !st.Keyring && st.VaultExists && !st.Unlocked
	return st
}

// SetMasterPassword creates a new vault protected by pw. It fails if a vault
// already exists.
func (m *Manager) SetMasterPassword(pw string) error {
	if len(pw) < 6 {
		return errors.New("主密码至少 6 位")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, err := os.Stat(m.vaultPath); err == nil {
		return errors.New("主密码已设置，请使用解锁")
	}
	dek := make([]byte, 32)
	if _, err := rand.Read(dek); err != nil {
		return err
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return err
	}
	const n, r, p = 1 << 15, 8, 1
	kek, err := scrypt.Key([]byte(pw), salt, n, r, p, 32)
	if err != nil {
		return err
	}
	block, err := aes.NewCipher(kek)
	if err != nil {
		return err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return err
	}
	wrapped := gcm.Seal(nil, nonce, dek, nil)

	m.vault = &vaultFile{
		Version: 1,
		Salt:    base64.StdEncoding.EncodeToString(salt),
		N:       n, R: r, P: p,
		Nonce:   base64.StdEncoding.EncodeToString(nonce),
		DEK:     base64.StdEncoding.EncodeToString(wrapped),
		Entries: map[string]string{},
	}
	m.dek = dek
	return m.saveVaultLocked()
}

// Unlock decrypts the vault data key with the master password.
func (m *Manager) Unlock(pw string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.dek != nil {
		return nil
	}
	v, err := m.loadVaultLocked()
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return ErrNoMasterPassword
		}
		return err
	}
	salt, err := base64.StdEncoding.DecodeString(v.Salt)
	if err != nil {
		return fmt.Errorf("密码库损坏: %w", err)
	}
	nonce, err := base64.StdEncoding.DecodeString(v.Nonce)
	if err != nil {
		return fmt.Errorf("密码库损坏: %w", err)
	}
	wrapped, err := base64.StdEncoding.DecodeString(v.DEK)
	if err != nil {
		return fmt.Errorf("密码库损坏: %w", err)
	}
	kek, err := scrypt.Key([]byte(pw), salt, v.N, v.R, v.P, 32)
	if err != nil {
		return err
	}
	block, err := aes.NewCipher(kek)
	if err != nil {
		return err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return err
	}
	dek, err := gcm.Open(nil, nonce, wrapped, nil)
	if err != nil {
		return errors.New("主密码错误")
	}
	m.vault = v
	m.dek = dek
	return nil
}

// Lock wipes the in-memory data key.
func (m *Manager) Lock() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.dek {
		m.dek[i] = 0
	}
	m.dek = nil
	m.vault = nil
}

// Set stores a secret under ref.
func (m *Manager) Set(ref, value string) error {
	if ref == "" {
		return errors.New("凭据引用为空")
	}
	if m.KeyringAvailable() {
		if err := keyring.Set(m.service, ref, value); err != nil {
			return fmt.Errorf("写入系统钥匙串失败: %w", err)
		}
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.dek == nil {
		return ErrLocked
	}
	if m.vault == nil {
		v, err := m.loadVaultLocked()
		if err != nil {
			return err
		}
		m.vault = v
	}
	enc, err := m.encryptLocked(value)
	if err != nil {
		return err
	}
	if m.vault.Entries == nil {
		m.vault.Entries = map[string]string{}
	}
	m.vault.Entries[ref] = enc
	return m.saveVaultLocked()
}

// Get returns the secret stored under ref.
func (m *Manager) Get(ref string) (string, error) {
	if ref == "" {
		return "", ErrNotFound
	}
	if m.KeyringAvailable() {
		v, err := keyring.Get(m.service, ref)
		if errors.Is(err, keyring.ErrNotFound) {
			return "", ErrNotFound
		}
		if err != nil {
			return "", fmt.Errorf("读取系统钥匙串失败: %w", err)
		}
		return v, nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.dek == nil {
		return "", ErrLocked
	}
	if m.vault == nil {
		v, err := m.loadVaultLocked()
		if err != nil {
			return "", err
		}
		m.vault = v
	}
	enc, ok := m.vault.Entries[ref]
	if !ok {
		return "", ErrNotFound
	}
	return m.decryptLocked(enc)
}

// Delete removes a secret. Missing secrets are not an error.
func (m *Manager) Delete(ref string) error {
	if ref == "" {
		return nil
	}
	if m.KeyringAvailable() {
		err := keyring.Delete(m.service, ref)
		if err != nil && !errors.Is(err, keyring.ErrNotFound) {
			return fmt.Errorf("删除系统钥匙串凭据失败: %w", err)
		}
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.dek == nil {
		return ErrLocked
	}
	if m.vault == nil {
		v, err := m.loadVaultLocked()
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return nil
			}
			return err
		}
		m.vault = v
	}
	delete(m.vault.Entries, ref)
	return m.saveVaultLocked()
}

// Has reports whether a secret exists for ref.
func (m *Manager) Has(ref string) bool {
	if ref == "" {
		return false
	}
	_, err := m.Get(ref)
	return err == nil
}

func (m *Manager) encryptLocked(plain string) (string, error) {
	block, err := aes.NewCipher(m.dek)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	out := gcm.Seal(nonce, nonce, []byte(plain), nil)
	return base64.StdEncoding.EncodeToString(out), nil
}

func (m *Manager) decryptLocked(enc string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(enc)
	if err != nil {
		return "", fmt.Errorf("凭据损坏: %w", err)
	}
	block, err := aes.NewCipher(m.dek)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(raw) < gcm.NonceSize() {
		return "", errors.New("凭据损坏")
	}
	nonce, ciphertext := raw[:gcm.NonceSize()], raw[gcm.NonceSize():]
	plain, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", errors.New("凭据解密失败")
	}
	return string(plain), nil
}

func (m *Manager) loadVaultLocked() (*vaultFile, error) {
	data, err := os.ReadFile(m.vaultPath)
	if err != nil {
		return nil, err
	}
	var v vaultFile
	if err := json.Unmarshal(data, &v); err != nil {
		return nil, fmt.Errorf("密码库格式错误: %w", err)
	}
	if v.Entries == nil {
		v.Entries = map[string]string{}
	}
	return &v, nil
}

func (m *Manager) saveVaultLocked() error {
	if err := os.MkdirAll(filepath.Dir(m.vaultPath), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(m.vault, "", "  ")
	if err != nil {
		return err
	}
	tmp := m.vaultPath + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, m.vaultPath)
}

// ConstantTimeEqual is a helper used by tests and by callers that need to
// compare secrets without leaking timing information.
func ConstantTimeEqual(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}
