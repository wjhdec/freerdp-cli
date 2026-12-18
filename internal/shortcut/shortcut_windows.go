//go:build windows

package shortcut

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

func platformDestination(loc Location) (string, error) {
	var folder *windows.KNOWNFOLDERID
	switch loc {
	case Desktop:
		folder = windows.FOLDERID_Desktop
	case Menu:
		folder = windows.FOLDERID_Programs
	default:
		return "", fmt.Errorf("快捷方式位置无效: %q", loc)
	}
	dir, err := windows.KnownFolderPath(folder, windows.KF_FLAG_DEFAULT)
	if err != nil {
		return "", fmt.Errorf("无法确定快捷方式目录: %w", err)
	}
	return filepath.Clean(dir), nil
}

func create(opts Options, dir, exe string) (Result, error) {
	if err := ensureDirectory(opts.Location, dir); err != nil {
		return Result{}, err
	}
	path := filepath.Join(dir, safeFileName(opts.Name)+".lnk")
	if fileExists(path) && !opts.Overwrite {
		return Result{}, ErrExists
	}

	args := `--connect "` + opts.ConnectionID + `"`
	script := powershellShortcutScript(path, exe, args, filepath.Dir(exe), exe, opts.Comment)

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "powershell.exe",
		"-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass",
		"-EncodedCommand", encodePowerShell(script))
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}

	out, err := cmd.CombinedOutput()
	if err != nil {
		message := strings.TrimSpace(string(out))
		if message == "" {
			message = err.Error()
		}
		return Result{}, fmt.Errorf("创建快捷方式失败: %s", message)
	}
	if !fileExists(path) {
		return Result{}, fmt.Errorf("快捷方式未生成: %s", path)
	}
	return Result{Path: path}, nil
}
