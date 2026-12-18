//go:build darwin

package shortcut

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// darwinAppName returns the bundle name of the generated shortcut app.
func darwinAppName(name string) string { return safeFileName(name) + ".app" }

func platformDestination(loc Location) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("无法确定用户目录: %w", err)
	}
	switch loc {
	case Desktop:
		return filepath.Join(home, "Desktop"), nil
	case Menu:
		return filepath.Join(home, "Applications"), nil
	default:
		return "", fmt.Errorf("快捷方式位置无效: %q", loc)
	}
}

func create(opts Options, dir, exe string) (Result, error) {
	if err := ensureDirectory(opts.Location, dir); err != nil {
		return Result{}, err
	}
	app := filepath.Join(dir, darwinAppName(opts.Name))
	if _, err := os.Stat(app); err == nil && !opts.Overwrite {
		return Result{}, ErrExists
	}
	if err := safeBundlePath(dir, app); err != nil {
		return Result{}, err
	}

	tmp, err := os.MkdirTemp(dir, ".freerdp-shortcut-*")
	if err != nil {
		return Result{}, fmt.Errorf("创建快捷方式失败: %w", err)
	}
	defer func() { _ = os.RemoveAll(tmp) }()

	bundle := filepath.Join(tmp, "Shortcut.app")
	macos := filepath.Join(bundle, "Contents", "MacOS")
	resources := filepath.Join(bundle, "Contents", "Resources")
	if err := os.MkdirAll(macos, 0o755); err != nil {
		return Result{}, fmt.Errorf("创建快捷方式失败: %w", err)
	}
	if err := os.MkdirAll(resources, 0o755); err != nil {
		return Result{}, fmt.Errorf("创建快捷方式失败: %w", err)
	}

	icon := copyDarwinIcon(exe, resources)
	plist := infoPlist(opts.Name, darwinBundleID(opts.ConnectionID), icon)
	if err := os.WriteFile(filepath.Join(bundle, "Contents", "Info.plist"), []byte(plist), 0o644); err != nil {
		return Result{}, fmt.Errorf("写入快捷方式失败: %w", err)
	}
	launcher := filepath.Join(macos, "launch")
	script := darwinLaunchScript(exe, macBundlePath(exe), opts.ConnectionID)
	if err := os.WriteFile(launcher, []byte(script), 0o755); err != nil {
		return Result{}, fmt.Errorf("写入快捷方式失败: %w", err)
	}
	if err := os.Chmod(launcher, 0o755); err != nil {
		return Result{}, fmt.Errorf("设置快捷方式权限失败: %w", err)
	}

	if _, err := os.Stat(app); err == nil {
		// The path was built from safeFileName and checked above; the UI
		// asked before allowing this removal.
		if err := os.RemoveAll(app); err != nil {
			return Result{}, fmt.Errorf("覆盖快捷方式失败: %w", err)
		}
	}
	if err := os.Rename(bundle, app); err != nil {
		return Result{}, fmt.Errorf("创建快捷方式失败: %w", err)
	}
	return Result{Path: app}, nil
}

// safeBundlePath refuses to remove something that is not the .app directory
// directly inside dir, as a last guard before os.RemoveAll.
func safeBundlePath(dir, app string) error {
	if filepath.Dir(app) != dir || filepath.Base(app) == ".app" || !strings.HasSuffix(app, ".app") {
		return fmt.Errorf("拒绝覆盖非快捷方式路径: %s", app)
	}
	return nil
}

func copyDarwinIcon(exe, resources string) string {
	bundle := macBundlePath(exe)
	if bundle == "" {
		return ""
	}
	matches, err := filepath.Glob(filepath.Join(bundle, "Contents", "Resources", "*.icns"))
	if err != nil || len(matches) == 0 {
		return ""
	}
	data, err := os.ReadFile(matches[0])
	if err != nil {
		return ""
	}
	const name = "app.icns"
	if err := os.WriteFile(filepath.Join(resources, name), data, 0o644); err != nil {
		return ""
	}
	return name
}
