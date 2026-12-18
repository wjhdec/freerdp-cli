// Package shortcut creates platform shortcuts that open a connection in the
// manager. The shortcut only carries the connection ID: passwords stay in the
// keychain or vault and never reach a file on disk.
package shortcut

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// Location is where the shortcut is placed.
type Location string

// Shortcut locations. Destination directories differ per platform.
const (
	Desktop Location = "desktop"
	Menu    Location = "menu"
)

// Options describes one shortcut to create.
type Options struct {
	// Name is the visible shortcut name, without its extension.
	Name string
	// Comment is the tooltip/description, usually "name · host:port".
	Comment string
	// ConnectionID is the ID passed to --connect. It is validated because it
	// ends up in a generated command.
	ConnectionID string
	Location     Location
	// Overwrite replaces a shortcut of the same name. The UI asks first.
	Overwrite bool
	// Executable overrides the running executable; tests use it.
	Executable string
}

// Result reports where the shortcut was written.
type Result struct {
	Path string
	// Warning is shown when the platform needs a manual step, such as
	// allowing a .desktop file to launch on GNOME.
	Warning string
}

// ErrExists means a shortcut of the same name is already there.
var ErrExists = errors.New("快捷方式已存在")

// destination resolves the directory of a location. It is a variable so tests
// can point Create at a temporary directory.
var destination = platformDestination

// Create writes the shortcut for the current platform.
func Create(opts Options) (Result, error) {
	if err := validate(opts); err != nil {
		return Result{}, err
	}
	dir, err := destination(opts.Location)
	if err != nil {
		return Result{}, err
	}
	exe := opts.Executable
	if exe == "" {
		exe, err = executable()
		if err != nil {
			return Result{}, err
		}
	}
	return create(opts, dir, exe)
}

func validate(opts Options) error {
	if strings.TrimSpace(opts.Name) == "" {
		return fmt.Errorf("快捷方式名称不能为空")
	}
	if !validConnectionID(opts.ConnectionID) {
		return fmt.Errorf("连接 ID 无效: %q", opts.ConnectionID)
	}
	switch opts.Location {
	case Desktop, Menu:
		return nil
	default:
		return fmt.Errorf("快捷方式位置无效: %q", opts.Location)
	}
}

// validConnectionID keeps the ID safe for a generated command line.
func validConnectionID(id string) bool {
	if id == "" || len(id) > 128 {
		return false
	}
	for _, r := range id {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-' {
			continue
		}
		return false
	}
	return true
}

// safeFileName turns a display name into a file name on every platform. It
// removes path separators, characters Windows rejects, control characters and
// names Windows reserves.
func safeFileName(name string) string {
	name = strings.TrimSpace(name)
	var b strings.Builder
	for _, r := range name {
		switch {
		case r < 0x20 || r == 0x7f:
			b.WriteRune('-')
		case strings.ContainsRune(`/\<>:"|?*`, r):
			b.WriteRune('-')
		default:
			b.WriteRune(r)
		}
	}
	out := strings.Join(strings.Fields(b.String()), " ")
	out = strings.Trim(out, " .")
	if out == "" {
		out = "RDP"
	}
	if utf8.RuneCountInString(out) > 80 {
		out = string([]rune(out)[:80])
	}
	if windowsReserved(out) {
		out = "RDP " + out
	}
	return out
}

func windowsReserved(name string) bool {
	base := strings.ToUpper(strings.TrimSuffix(name, filepath.Ext(name)))
	switch base {
	case "CON", "PRN", "AUX", "NUL":
		return true
	}
	if len(base) == 4 {
		prefix := base[:3]
		if (prefix == "COM" || prefix == "LPT") && base[3] >= '1' && base[3] <= '9' {
			return true
		}
	}
	return false
}

func executable() (string, error) {
	path, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("无法确定程序路径: %w", err)
	}
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("无法确定程序路径: %w", err)
	}
	return abs, nil
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func ensureDirectory(loc Location, dir string) error {
	if loc == Menu {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("无法创建快捷方式目录: %w", err)
		}
		return nil
	}
	info, err := os.Stat(dir)
	if err != nil {
		return fmt.Errorf("快捷方式目录不存在: %s", dir)
	}
	if !info.IsDir() {
		return fmt.Errorf("快捷方式路径不是目录: %s", dir)
	}
	return nil
}
