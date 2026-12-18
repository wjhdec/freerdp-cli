//go:build linux

package shortcut

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// trustDesktop marks a .desktop file as trusted on GNOME, which otherwise
// shows it as a plain file until the user allows it.
var trustDesktop = func(path string) error {
	gio, err := exec.LookPath("gio")
	if err != nil {
		return err
	}
	return exec.Command(gio, "set", path, "metadata::trusted", "true").Run()
}

func platformDestination(loc Location) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("无法确定用户目录: %w", err)
	}
	switch loc {
	case Desktop:
		return linuxDesktopDir(home), nil
	case Menu:
		base := os.Getenv("XDG_DATA_HOME")
		if base == "" {
			base = filepath.Join(home, ".local", "share")
		}
		return filepath.Join(base, "applications"), nil
	default:
		return "", fmt.Errorf("快捷方式位置无效: %q", loc)
	}
}

func linuxDesktopDir(home string) string {
	config, err := os.UserConfigDir()
	if err == nil {
		if f, err := os.Open(filepath.Join(config, "user-dirs.dirs")); err == nil {
			defer func() { _ = f.Close() }()
			scanner := bufio.NewScanner(f)
			for scanner.Scan() {
				key, value, ok := strings.Cut(strings.TrimSpace(scanner.Text()), "=")
				if !ok || key != "XDG_DESKTOP_DIR" {
					continue
				}
				value = strings.Trim(strings.TrimSpace(value), `"`)
				if value == "" {
					break
				}
				return strings.Replace(value, "$HOME", home, 1)
			}
		}
	}
	return filepath.Join(home, "Desktop")
}

func linuxIcon(exe string) string {
	dir := filepath.Dir(exe)
	for _, name := range []string{
		"freerdp-cli.png",
		"icon.png",
		filepath.Join("resources", "icon.png"),
		"freerdp-cli-256x256.png",
	} {
		path := filepath.Join(dir, name)
		if fileExists(path) {
			return path
		}
	}
	return "freerdp-cli"
}

func create(opts Options, dir, exe string) (Result, error) {
	if err := ensureDirectory(opts.Location, dir); err != nil {
		return Result{}, err
	}
	path := filepath.Join(dir, safeFileName(opts.Name)+".desktop")
	if fileExists(path) && !opts.Overwrite {
		return Result{}, ErrExists
	}
	content := desktopEntryContent(opts, exe, linuxIcon(exe))
	if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
		return Result{}, fmt.Errorf("写入快捷方式失败: %w", err)
	}
	if err := os.Chmod(path, 0o755); err != nil {
		return Result{}, fmt.Errorf("设置快捷方式权限失败: %w", err)
	}
	res := Result{Path: path}
	if opts.Location == Desktop {
		if err := trustDesktop(path); err != nil {
			res.Warning = "如果桌面图标无法直接启动，请右键选择「允许启动」"
		}
	}
	return res, nil
}
