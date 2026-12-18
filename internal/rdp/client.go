package rdp

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/wjhdec/freerdp-cli/internal/model"
)

// Capabilities describes what a detected RDP client binary can do.
type Capabilities struct {
	Path               string
	Kind               string // "freerdp" or "mstsc"
	Version            string
	Major              int
	SupportsProxy      bool
	SupportsStdinArgs  bool
	SupportsArgsFile   bool
	SupportsServerName bool
	Platform           string
	Warning            string
}

// Info converts capabilities to the DTO exposed to the UI.
func (c Capabilities) Info(source string) model.ClientInfo {
	return model.ClientInfo{
		Path:             c.Path,
		Kind:             c.Kind,
		Version:          c.Version,
		SupportsProxy:    c.SupportsProxy,
		SupportsStdinArg: c.SupportsStdinArgs,
		SupportsServerNm: c.SupportsServerName,
		Platform:         c.Platform,
		Source:           source,
		Warning:          c.Warning,
	}
}

var detectMu sync.Mutex

// Detect finds a usable RDP client. If configured is non-empty it is used
// first. Results are cached per call site; the caller decides about caching.
func Detect(configured string) (Capabilities, error) {
	detectMu.Lock()
	defer detectMu.Unlock()

	var candidates []string
	if configured != "" {
		candidates = append(candidates, configured)
	}
	candidates = append(candidates, defaultCandidates()...)

	candidates = append(candidates, discoverFreeRDP()...)

	seen := map[string]bool{}
	var lastErr error
	for _, c := range candidates {
		path, err := resolveBinary(c)
		if err != nil {
			lastErr = err
			continue
		}
		if seen[path] {
			continue
		}
		seen[path] = true
		// A configured path may be a wrapper script whose name says
		// nothing; accept it without proof. Everything found by name must
		// look like FreeRDP when probed.
		caps := probe(path, configured == "" || c != configured)
		if caps.Kind == "" {
			lastErr = fmt.Errorf("无法识别的 RDP 客户端: %s", path)
			continue
		}
		return caps, nil
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("未找到 RDP 客户端")
	}
	return Capabilities{}, lastErr
}

func defaultCandidates() []string {
	switch runtime.GOOS {
	case "windows":
		return []string{
			"wfreerdp.exe", "wfreerdp3.exe", "wfreerdp", "wfreerdp3",
			"sdl-freerdp3.exe", "sdl-freerdp.exe", "sdl-freerdp3", "sdl-freerdp",
			"mstsc.exe", "mstsc",
		}
	case "darwin":
		return []string{
			"/opt/homebrew/bin/sdl-freerdp3",
			"/usr/local/bin/sdl-freerdp3",
			"sdl-freerdp3",
			"/opt/homebrew/bin/sdl-freerdp",
			"/usr/local/bin/sdl-freerdp",
			"sdl-freerdp",
			"/opt/homebrew/bin/xfreerdp3",
			"xfreerdp3",
			"xfreerdp",
			"mstsc",
		}
	default:
		if waylandSession() {
			return []string{"wlfreerdp3", "sdl-freerdp3", "xfreerdp3", "wlfreerdp", "sdl-freerdp", "xfreerdp"}
		}
		return []string{"xfreerdp3", "sdl-freerdp3", "wlfreerdp3", "xfreerdp", "sdl-freerdp", "wlfreerdp"}
	}
}

// waylandSession reports whether the desktop runs on Wayland, where the
// Wayland and SDL clients fit better than the X11 one.
func waylandSession() bool {
	return os.Getenv("WAYLAND_DISPLAY") != "" ||
		strings.EqualFold(os.Getenv("XDG_SESSION_TYPE"), "wayland")
}

// freeRDPPrefixes are the client binaries FreeRDP installs, with or without
// a major version suffix: xfreerdp, sdl-freerdp, wlfreerdp, wfreerdp.
var freeRDPPrefixes = []string{"xfreerdp", "sdl-freerdp", "wlfreerdp", "wfreerdp"}

// isFreeRDPBinary reports whether name looks like one of FreeRDP's clients.
// It does not match servers and tools such as freerdp-proxy or
// freerdp-shadow-cli, whose command lines are not the client's.
func isFreeRDPBinary(name string) bool {
	n := strings.TrimSuffix(strings.ToLower(name), ".exe")
	for _, p := range freeRDPPrefixes {
		if n == p {
			return true
		}
		if strings.HasPrefix(n, p) && digitsOnly(n[len(p):]) {
			return true
		}
	}
	return false
}

func digitsOnly(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// discoverFreeRDP scans PATH for FreeRDP clients whose names the fixed list
// does not know, such as a build named sdl-freerdp2.
func discoverFreeRDP() []string {
	dirs := filepath.SplitList(os.Getenv("PATH"))
	var out []string
	seen := map[string]bool{}
	for _, dir := range dirs {
		if dir == "" {
			continue
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() || !isFreeRDPBinary(e.Name()) {
				continue
			}
			path := filepath.Join(dir, e.Name())
			if seen[path] {
				continue
			}
			if info, err := e.Info(); err == nil && runtime.GOOS != "windows" && info.Mode()&0o111 == 0 {
				continue
			}
			seen[path] = true
			out = append(out, path)
		}
	}
	return out
}

func resolveBinary(name string) (string, error) {
	if strings.ContainsRune(name, os.PathSeparator) {
		if st, err := os.Stat(name); err == nil && !st.IsDir() {
			return name, nil
		}
		return "", fmt.Errorf("文件不存在: %s", name)
	}
	return exec.LookPath(name)
}

func probe(path string, strict bool) Capabilities {
	caps := Capabilities{Path: path, Platform: runtime.GOOS}
	base := strings.ToLower(filepath.Base(path))

	if strings.HasPrefix(base, "mstsc") {
		caps.Kind = "mstsc"
		caps.Version = "Windows 内置"
		caps.Warning = "mstsc 不支持 SOCKS5/HTTP 代理，代理配置将被忽略"
		return caps
	}

	out := runVersion(path)
	if strict && !strings.Contains(base, "freerdp") && !strings.Contains(strings.ToLower(out), "freerdp") {
		return Capabilities{}
	}
	caps.Kind = "freerdp"

	caps.Version = parseVersion(out)
	caps.Major = parseMajor(caps.Version)

	// FreeRDP 3.x is the baseline for native proxy, /args-from and
	// /server-name. Older 2.x builds get a reduced feature set.
	caps.SupportsProxy = caps.Major >= 3
	caps.SupportsStdinArgs = caps.Major >= 3
	caps.SupportsArgsFile = caps.Major >= 2
	caps.SupportsServerName = caps.Major >= 3
	var warnings []string
	if caps.Major == 0 {
		warnings = append(warnings, "无法解析 FreeRDP 版本，按最保守的能力处理")
	}
	if !caps.SupportsProxy {
		warnings = append(warnings, "当前 FreeRDP 版本不支持原生代理，将使用本地转发兜底")
	}
	if w := clipboardWarning(path, caps.Version); w != "" {
		warnings = append(warnings, w)
	}
	caps.Warning = strings.Join(warnings, "；")
	return caps
}

// clipboardWarning flags clients whose clipboard bridge is known to be broken
// on Wayland. The SDL client only moved its clipboard reads onto the SDL main
// thread in 3.33.1; older builds race the compositor's selection offer, so
// copy/paste silently loses or reorders data.
func clipboardWarning(path, version string) string {
	if !waylandSession() {
		return ""
	}
	base := strings.ToLower(filepath.Base(path))
	if !strings.HasPrefix(base, "sdl-freerdp") {
		return ""
	}
	if versionAtLeast(version, 3, 33, 1) {
		return ""
	}
	if version == "" {
		version = "未知版本"
	}
	return "Wayland 下的 SDL 客户端 " + version +
		" 剪贴板有已知缺陷（复制/粘贴可能丢失或串台），建议升级 FreeRDP ≥ 3.33.1，或在「客户端路径」改用 xfreerdp"
}

// versionAtLeast reports whether v >= major.minor.patch. Unknown or
// unparsable versions are not considered new enough.
func versionAtLeast(v string, major, minor, patch int) bool {
	parts := strings.Split(v, ".")
	if len(parts) < 2 {
		return false
	}
	want := [3]int{major, minor, patch}
	for i := 0; i < len(want); i++ {
		n := 0
		if i < len(parts) {
			parsed, err := strconv.Atoi(strings.TrimFunc(parts[i], func(r rune) bool { return r < '0' || r > '9' }))
			if err != nil {
				return false
			}
			n = parsed
		}
		switch {
		case n > want[i]:
			return true
		case n < want[i]:
			return false
		}
	}
	return true
}

func runVersion(path string) string {
	for _, flag := range []string{"--version", "/version"} {
		cmd := exec.Command(path, flag)
		cmd.Env = os.Environ()
		done := make(chan struct{})
		var out []byte
		var err error
		go func() {
			out, err = cmd.CombinedOutput()
			close(done)
		}()
		select {
		case <-done:
			if err == nil && len(out) > 0 {
				return string(out)
			}
		case <-time.After(3 * time.Second):
			_ = cmd.Process.Kill()
		}
	}
	return ""
}

func parseVersion(out string) string {
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		lower := strings.ToLower(line)
		if !strings.Contains(lower, "version") {
			continue
		}
		fields := strings.Fields(line)
		for _, f := range fields {
			if v := trimVersion(f); v != "" {
				return v
			}
		}
	}
	return ""
}

func trimVersion(tok string) string {
	tok = strings.Trim(tok, "vV,;:()")
	// Keep only the leading dotted numeric part. FreeRDP dev builds report
	// versions such as "3.34.2-dev0" and release candidates "3.33.0-rc1";
	// a trailing suffix must not hide the major version, otherwise a current
	// client gets treated as an unknown 0.x build and loses features like
	// native proxy support.
	end := 0
	for end < len(tok) {
		c := tok[end]
		if (c < '0' || c > '9') && c != '.' {
			break
		}
		end++
	}
	tok = strings.TrimSuffix(tok[:end], ".")
	parts := strings.Split(tok, ".")
	if len(parts) < 2 {
		return ""
	}
	for _, p := range parts {
		if p == "" {
			return ""
		}
	}
	return tok
}

func parseMajor(v string) int {
	if v == "" {
		return 0
	}
	parts := strings.Split(v, ".")
	n, err := strconv.Atoi(strings.TrimFunc(parts[0], func(r rune) bool { return r < '0' || r > '9' }))
	if err != nil {
		return 0
	}
	return n
}
