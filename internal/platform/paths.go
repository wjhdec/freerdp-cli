// Package platform resolves per-user directories for the application.
package platform

import (
	"os"
	"path/filepath"
)

// Paths holds every filesystem location the app writes to.
type Paths struct {
	DataDir   string `json:"dataDir"`
	DBPath    string `json:"dbPath"`
	VaultPath string `json:"vaultPath"`
	LogDir    string `json:"logDir"`
}

// Resolve computes the paths, honouring RDP_CLI_HOME for development and
// tests.
func Resolve() (Paths, error) {
	base := os.Getenv("FREERDP_CLI_HOME")
	if base == "" {
		dir, err := os.UserConfigDir()
		if err != nil {
			return Paths{}, err
		}
		base = filepath.Join(dir, "freerdp-cli")
	}
	if err := os.MkdirAll(base, 0o700); err != nil {
		return Paths{}, err
	}
	logDir := filepath.Join(base, "logs")
	if err := os.MkdirAll(logDir, 0o700); err != nil {
		return Paths{}, err
	}
	return Paths{
		DataDir:   base,
		DBPath:    filepath.Join(base, "freerdp.db"),
		VaultPath: filepath.Join(base, "vault.json"),
		LogDir:    logDir,
	}, nil
}
